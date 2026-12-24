package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/domain"
	"github.com/kodahq-cloud/api-server/internal/apps/koda_api/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

type chatRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewChatRepository(db *sqlx.DB) ports.ChatRepository {
	return &chatRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

type chatCursorPayload struct {
	Time time.Time `json:"t"`
	ID   string    `json:"id"`
}

func (r *chatRepository) CreateMessage(ctx context.Context, msg *domain.ChatMessage, mentions []*domain.ChatMention) error {
	if msg.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			id = uuid.Must(uuid.NewRandom())
		}
		msg.ID = id.String()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	insertMsgQuery, args, err := r.builder.
		Insert("api.chat_messages").
		Columns("id", "project_id", "sender_id", "sender_name", "encrypted_content", "created_at").
		Values(msg.ID, msg.ProjectID, msg.SenderID, msg.SenderName, msg.EncryptedContent, msg.CreatedAt).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert chat message query: %w", err)
	}

	if _, err := tx.ExecContext(ctx, insertMsgQuery, args...); err != nil {
		return fmt.Errorf("failed to insert chat message: %w", err)
	}

	if len(mentions) > 0 {
		insertMentionBuilder := r.builder.
			Insert("api.chat_mentions").
			Columns("id", "message_id", "mention_type", "target_id", "target_name", "display")

		for _, m := range mentions {
			if m.ID == "" {
				mid, err := uuid.NewV7()
				if err != nil {
					mid = uuid.Must(uuid.NewRandom())
				}
				m.ID = mid.String()
			}
			m.MessageID = msg.ID
			insertMentionBuilder = insertMentionBuilder.Values(m.ID, m.MessageID, m.Type, m.TargetID, m.TargetName, m.Display)
		}

		mentionQuery, mentionArgs, err := insertMentionBuilder.ToSql()
		if err != nil {
			return fmt.Errorf("failed to build insert chat mentions query: %w", err)
		}

		if _, err := tx.ExecContext(ctx, mentionQuery, mentionArgs...); err != nil {
			return fmt.Errorf("failed to insert chat mentions: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit chat message transaction: %w", err)
	}

	msg.Mentions = mentions
	return nil
}

func (r *chatRepository) GetMessages(ctx context.Context, projectID, cursor string, limit int) ([]*domain.ChatMessage, string, bool, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}

	queryBuilder := r.builder.
		Select("id", "project_id", "sender_id", "sender_name", "encrypted_content", "created_at").
		From("api.chat_messages").
		Where(sq.Eq{"project_id": projectID}).
		OrderBy("created_at DESC", "id DESC").
		Limit(uint64(limit + 1))

	if cursor != "" {
		decoded, err := base64.StdEncoding.DecodeString(cursor)
		if err == nil {
			var cp chatCursorPayload
			if err := json.Unmarshal(decoded, &cp); err == nil && !cp.Time.IsZero() && cp.ID != "" {
				queryBuilder = queryBuilder.Where(
					sq.Or{
						sq.Lt{"created_at": cp.Time},
						sq.And{
							sq.Eq{"created_at": cp.Time},
							sq.Lt{"id": cp.ID},
						},
					},
				)
			}
		}
	}

	query, args, err := queryBuilder.ToSql()
	if err != nil {
		return nil, "", false, fmt.Errorf("failed to build get chat messages query: %w", err)
	}

	var rows []*domain.ChatMessage
	if err := r.db.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, "", false, fmt.Errorf("failed to query chat messages: %w", err)
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	var nextCursor string
	if len(rows) > 0 && hasMore {
		oldest := rows[len(rows)-1]
		cp := chatCursorPayload{
			Time: oldest.CreatedAt,
			ID:   oldest.ID,
		}
		if cpBytes, err := json.Marshal(cp); err == nil {
			nextCursor = base64.StdEncoding.EncodeToString(cpBytes)
		}
	}

	// Reverse to return in chronological order (oldest to newest)
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	if len(rows) > 0 {
		msgIDs := make([]string, len(rows))
		msgMap := make(map[string]*domain.ChatMessage, len(rows))
		for i, msg := range rows {
			msgIDs[i] = msg.ID
			msg.Mentions = make([]*domain.ChatMention, 0)
			msgMap[msg.ID] = msg
		}

		mentionQuery, mentionArgs, err := r.builder.
			Select("id", "message_id", "mention_type", "target_id", "target_name", "display").
			From("api.chat_mentions").
			Where(sq.Eq{"message_id": msgIDs}).
			ToSql()

		if err == nil {
			var mentions []*domain.ChatMention
			if err := r.db.SelectContext(ctx, &mentions, mentionQuery, mentionArgs...); err == nil {
				for _, m := range mentions {
					if parentMsg, ok := msgMap[m.MessageID]; ok {
						parentMsg.Mentions = append(parentMsg.Mentions, m)
					}
				}
			}
		}
	}

	return rows, nextCursor, hasMore, nil
}
