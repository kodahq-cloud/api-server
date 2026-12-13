package postgres

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"

	sq "github.com/Masterminds/squirrel"
	"github.com/jmoiron/sqlx"
)

type feedbackRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewFeedbackRepository(db *sqlx.DB) ports.FeedbackRepository {
	return &feedbackRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

func (r *feedbackRepository) Create(ctx context.Context, feedback *domain.Feedback, initialMessage *domain.FeedbackMessage) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	insertFeedback := `
		INSERT INTO feedbacks (id, user_id, subject, status, os, os_version, linux_distro, hardware_info, app_version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`
	if _, err := tx.ExecContext(ctx, insertFeedback,
		feedback.ID,
		feedback.UserID,
		feedback.Subject,
		feedback.Status,
		feedback.OS,
		feedback.OSVersion,
		feedback.LinuxDistro,
		feedback.HardwareInfo,
		feedback.AppVersion,
		feedback.CreatedAt,
		feedback.UpdatedAt,
	); err != nil {
		return err
	}

	insertMsg := `
		INSERT INTO feedback_messages (id, feedback_id, sender_type, sender_id, sender_name, message, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if _, err := tx.ExecContext(ctx, insertMsg,
		initialMessage.ID,
		initialMessage.FeedbackID,
		initialMessage.SenderType,
		initialMessage.SenderID,
		initialMessage.SenderName,
		initialMessage.Message,
		initialMessage.CreatedAt,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *feedbackRepository) GetByID(ctx context.Context, id string) (*domain.Feedback, error) {
	var f domain.Feedback
	query := `
		SELECT
			f.id,
			f.user_id,
			COALESCE(u.name, '') AS user_name,
			COALESCE(u.email, '') AS user_email,
			f.subject,
			f.status,
			f.os,
			f.os_version,
			f.linux_distro,
			f.hardware_info,
			f.app_version,
			COALESCE((
				SELECT fm.message FROM feedback_messages fm
				WHERE fm.feedback_id = f.id
				ORDER BY fm.created_at DESC
				LIMIT 1
			), '') AS last_message,
			(SELECT COUNT(*) FROM feedback_messages fm WHERE fm.feedback_id = f.id) AS message_count,
			f.created_at,
			f.updated_at
		FROM feedbacks f
		LEFT JOIN users u ON u.id = f.user_id
		WHERE f.id = $1
	`
	if err := r.db.GetContext(ctx, &f, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	return &f, nil
}

func (r *feedbackRepository) ListByUser(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	page, limit := normalizeFeedbackPagination(filter.Page, filter.Limit)
	offset := (page - 1) * limit

	countBuilder := r.builder.Select("COUNT(*)").From("feedbacks f").Where(sq.Eq{"f.user_id": filter.UserID})
	listBuilder := r.builder.Select(
		"f.id",
		"f.user_id",
		"COALESCE(u.name, '') AS user_name",
		"COALESCE(u.email, '') AS user_email",
		"f.subject",
		"f.status",
		"f.os",
		"f.os_version",
		"f.linux_distro",
		"f.hardware_info",
		"f.app_version",
		"COALESCE((SELECT fm.message FROM feedback_messages fm WHERE fm.feedback_id = f.id ORDER BY fm.created_at DESC LIMIT 1), '') AS last_message",
		"(SELECT COUNT(*) FROM feedback_messages fm WHERE fm.feedback_id = f.id) AS message_count",
		"f.created_at",
		"f.updated_at",
	).
		From("feedbacks f").
		LeftJoin("users u ON u.id = f.user_id").
		Where(sq.Eq{"f.user_id": filter.UserID})

	status := strings.TrimSpace(strings.ToLower(filter.Status))
	if status == domain.FeedbackStatusPending || status == domain.FeedbackStatusDone {
		countBuilder = countBuilder.Where(sq.Eq{"f.status": status})
		listBuilder = listBuilder.Where(sq.Eq{"f.status": status})
	}

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, err
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, err
	}

	listSQL, listArgs, err := listBuilder.
		OrderBy("f.updated_at DESC", "f.created_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, err
	}

	items := make([]domain.Feedback, 0)
	if err := r.db.SelectContext(ctx, &items, listSQL, listArgs...); err != nil {
		return nil, err
	}

	return &domain.FeedbackListResponse{
		Feedbacks:  items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: calcFeedbackTotalPages(total, limit),
	}, nil
}

func (r *feedbackRepository) ListAdmin(ctx context.Context, filter domain.FeedbackListFilter) (*domain.FeedbackListResponse, error) {
	page, limit := normalizeFeedbackPagination(filter.Page, filter.Limit)
	offset := (page - 1) * limit

	countBuilder := r.builder.Select("COUNT(*)").
		From("feedbacks f").
		LeftJoin("users u ON u.id = f.user_id")

	listBuilder := r.builder.Select(
		"f.id",
		"f.user_id",
		"COALESCE(u.name, '') AS user_name",
		"COALESCE(u.email, '') AS user_email",
		"f.subject",
		"f.status",
		"f.os",
		"f.os_version",
		"f.linux_distro",
		"f.hardware_info",
		"f.app_version",
		"COALESCE((SELECT fm.message FROM feedback_messages fm WHERE fm.feedback_id = f.id ORDER BY fm.created_at DESC LIMIT 1), '') AS last_message",
		"(SELECT COUNT(*) FROM feedback_messages fm WHERE fm.feedback_id = f.id) AS message_count",
		"f.created_at",
		"f.updated_at",
	).
		From("feedbacks f").
		LeftJoin("users u ON u.id = f.user_id")

	status := strings.TrimSpace(strings.ToLower(filter.Status))
	if status == "" {
		status = domain.FeedbackStatusPending
	}
	if status == domain.FeedbackStatusPending || status == domain.FeedbackStatusDone {
		countBuilder = countBuilder.Where(sq.Eq{"f.status": status})
		listBuilder = listBuilder.Where(sq.Eq{"f.status": status})
	}

	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		cond := sq.Or{
			sq.ILike{"f.subject": pattern},
			sq.ILike{"u.name": pattern},
			sq.ILike{"u.email": pattern},
		}
		countBuilder = countBuilder.Where(cond)
		listBuilder = listBuilder.Where(cond)
	}

	countSQL, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, err
	}
	var total int64
	if err := r.db.GetContext(ctx, &total, countSQL, countArgs...); err != nil {
		return nil, err
	}

	// Oldest at the top as requested ("paling atas, adalah paling lama").
	listSQL, listArgs, err := listBuilder.
		OrderBy("f.created_at ASC", "f.id ASC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, err
	}

	items := make([]domain.Feedback, 0)
	if err := r.db.SelectContext(ctx, &items, listSQL, listArgs...); err != nil {
		return nil, err
	}

	return &domain.FeedbackListResponse{
		Feedbacks:  items,
		Total:      total,
		Page:       page,
		Limit:      limit,
		TotalPages: calcFeedbackTotalPages(total, limit),
	}, nil
}

func (r *feedbackRepository) AddMessage(ctx context.Context, msg *domain.FeedbackMessage, newStatus string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	insertMsg := `
		INSERT INTO feedback_messages (id, feedback_id, sender_type, sender_id, sender_name, message, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if _, err := tx.ExecContext(ctx, insertMsg,
		msg.ID,
		msg.FeedbackID,
		msg.SenderType,
		msg.SenderID,
		msg.SenderName,
		msg.Message,
		msg.CreatedAt,
	); err != nil {
		return err
	}

	now := time.Now().UTC()
	if newStatus != "" {
		res, err := tx.ExecContext(ctx, `UPDATE feedbacks SET status = $1, updated_at = $2 WHERE id = $3`, newStatus, now, msg.FeedbackID)
		if err != nil {
			return err
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return domain.ErrNotFound
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE feedbacks SET updated_at = $1 WHERE id = $2`, now, msg.FeedbackID)
		if err != nil {
			return err
		}
		if rows, _ := res.RowsAffected(); rows == 0 {
			return domain.ErrNotFound
		}
	}

	return tx.Commit()
}

func (r *feedbackRepository) UpdateStatus(ctx context.Context, id, status string) error {
	res, err := r.db.ExecContext(ctx, `UPDATE feedbacks SET status = $1, updated_at = $2 WHERE id = $3`, status, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *feedbackRepository) ListMessages(ctx context.Context, feedbackID string) ([]domain.FeedbackMessage, error) {
	msgs := make([]domain.FeedbackMessage, 0)
	query := `
		SELECT id, feedback_id, sender_type, sender_id, sender_name, message, created_at
		FROM feedback_messages
		WHERE feedback_id = $1
		ORDER BY created_at ASC, id ASC
	`
	if err := r.db.SelectContext(ctx, &msgs, query, feedbackID); err != nil {
		return nil, err
	}
	return msgs, nil
}

func normalizeFeedbackPagination(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	if limit > 20 {
		limit = 20
	}
	return page, limit
}

func calcFeedbackTotalPages(total int64, limit int) int {
	if total == 0 || limit <= 0 {
		return 1
	}
	return int(math.Ceil(float64(total) / float64(limit)))
}
