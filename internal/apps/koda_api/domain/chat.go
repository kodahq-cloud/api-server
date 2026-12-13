package domain

import "time"

type ChatMentionType string

const (
	ChatMentionTypeUser    ChatMentionType = "user"
	ChatMentionTypeRequest ChatMentionType = "request"
	ChatMentionTypeFolder  ChatMentionType = "folder"
)

type ChatMention struct {
	ID         string          `db:"id" json:"id"`
	MessageID  string          `db:"message_id" json:"message_id"`
	Type       ChatMentionType `db:"mention_type" json:"type"`
	TargetID   string          `db:"target_id" json:"target_id"`
	TargetName string          `db:"target_name" json:"target_name"`
	Display    string          `db:"display" json:"display"`
}

type ChatMessage struct {
	ID               string         `db:"id" json:"id"`
	ProjectID        string         `db:"project_id" json:"project_id"`
	SenderID         string         `db:"sender_id" json:"sender_id"`
	SenderName       string         `db:"sender_name" json:"sender_name"`
	EncryptedContent string         `db:"encrypted_content" json:"encrypted_content"`
	Mentions         []*ChatMention `json:"mentions"`
	CreatedAt        time.Time      `db:"created_at" json:"created_at"`
}
