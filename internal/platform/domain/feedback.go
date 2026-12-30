package domain

import "time"

const (
	FeedbackStatusPending = "pending"
	FeedbackStatusDone    = "done"

	FeedbackSenderUser  = "user"
	FeedbackSenderAdmin = "admin"

	FeedbackSourceApp = "app"
	FeedbackSourceWeb = "web"
)

type FeedbackMessage struct {
	ID         string    `json:"id" db:"id"`
	FeedbackID string    `json:"feedback_id" db:"feedback_id"`
	SenderType string    `json:"sender_type" db:"sender_type"`
	SenderID   string    `json:"sender_id" db:"sender_id"`
	SenderName string    `json:"sender_name" db:"sender_name"`
	Message    string    `json:"message" db:"message"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}

type Feedback struct {
	ID           string            `json:"id" db:"id"`
	UserID       string            `json:"user_id" db:"user_id"`
	UserName     string            `json:"user_name,omitempty" db:"user_name"`
	UserEmail    string            `json:"user_email,omitempty" db:"user_email"`
	Source       string            `json:"source" db:"source"`
	Product      string            `json:"product,omitempty" db:"product"`
	Topic        string            `json:"topic,omitempty" db:"topic"`
	ContactName  string            `json:"contact_name,omitempty" db:"contact_name"`
	ContactEmail string            `json:"contact_email,omitempty" db:"contact_email"`
	Subject      string            `json:"subject" db:"subject"`
	Status       string            `json:"status" db:"status"`
	OS           string            `json:"os" db:"os"`
	OSVersion    string            `json:"os_version" db:"os_version"`
	LinuxDistro  string            `json:"linux_distro,omitempty" db:"linux_distro"`
	HardwareInfo string            `json:"hardware_info" db:"hardware_info"`
	AppVersion   string            `json:"app_version" db:"app_version"`
	LastMessage  string            `json:"last_message,omitempty" db:"last_message"`
	MessageCount int               `json:"message_count" db:"message_count"`
	CreatedAt    time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at" db:"updated_at"`
	Messages     []FeedbackMessage `json:"messages,omitempty" db:"-"`
}

type CreateFeedbackRequest struct {
	Subject      string `json:"subject" validate:"required,min=1,max=200"`
	Message      string `json:"message" validate:"required,min=1,max=5000"`
	OS           string `json:"os"`
	OSVersion    string `json:"os_version"`
	LinuxDistro  string `json:"linux_distro"`
	HardwareInfo string `json:"hardware_info"`
	AppVersion   string `json:"app_version"`
	Product      string `json:"product"`
	Topic        string `json:"topic"`
}

type CreatePublicFeedbackRequest struct {
	Name       string `json:"name" validate:"omitempty,max=120"`
	Email      string `json:"email" validate:"required,email,max=255"`
	Product    string `json:"product" validate:"omitempty,max=50"`
	Topic      string `json:"topic" validate:"omitempty,max=80"`
	Subject    string `json:"subject" validate:"omitempty,max=200"`
	Message    string `json:"message" validate:"required,min=1,max=5000"`
	OS         string `json:"os" validate:"omitempty,max=50"`
	OSVersion  string `json:"os_version" validate:"omitempty,max=50"`
	AppVersion string `json:"app_version" validate:"omitempty,max=50"`
}

type ReplyFeedbackRequest struct {
	Message string `json:"message" validate:"required,min=1,max=5000"`
	Status  string `json:"status,omitempty" validate:"omitempty,oneof=pending done"`
}

type UpdateFeedbackStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=pending done"`
}

type FeedbackListFilter struct {
	UserID string
	Status string
	Source string
	Search string
	Page   int
	Limit  int
}

type FeedbackListResponse struct {
	Feedbacks  []Feedback `json:"feedbacks"`
	Total      int64      `json:"total"`
	Page       int        `json:"page"`
	Limit      int        `json:"limit"`
	TotalPages int        `json:"total_pages"`
}
