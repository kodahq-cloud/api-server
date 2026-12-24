package domain

import "time"

const (
	BlogStatusDraft     = "draft"
	BlogStatusPublished = "published"
)

type BlogPost struct {
	ID            string     `db:"id" json:"id"`
	Title         string     `db:"title" json:"title"`
	Slug          string     `db:"slug" json:"slug"`
	Excerpt       string     `db:"excerpt" json:"excerpt"`
	Content       string     `db:"content" json:"content"`
	CoverImageURL string     `db:"cover_image_url" json:"cover_image_url"`
	Tags          []string   `db:"tags" json:"tags"`
	Status        string     `db:"status" json:"status"`
	AuthorID      string     `db:"author_id" json:"author_id"`
	AuthorName    string     `db:"author_name" json:"author_name"`
	PublishedAt   *time.Time `db:"published_at" json:"published_at,omitempty"`
	CreatedAt     time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt     time.Time  `db:"updated_at" json:"updated_at"`
}

type BlogPostListFilter struct {
	Page   int
	Limit  int
	Status string
	Tag    string
	Search string
}

type BlogPostListResponse struct {
	Posts      []BlogPost `json:"posts"`
	Total      int64      `json:"total"`
	Page       int        `json:"page"`
	Limit      int        `json:"limit"`
	TotalPages int        `json:"total_pages"`
}

type CreateBlogPostRequest struct {
	Title         string   `json:"title" validate:"required,min=3,max=255"`
	Slug          string   `json:"slug" validate:"omitempty,max=255"`
	Excerpt       string   `json:"excerpt" validate:"omitempty,max=1000"`
	Content       string   `json:"content" validate:"required,min=1"`
	CoverImageURL string   `json:"cover_image_url" validate:"omitempty,max=2048"`
	Tags          []string `json:"tags"`
	Status        string   `json:"status" validate:"omitempty,oneof=draft published"`
}

type UpdateBlogPostRequest struct {
	Title         string   `json:"title" validate:"required,min=3,max=255"`
	Slug          string   `json:"slug" validate:"omitempty,max=255"`
	Excerpt       string   `json:"excerpt" validate:"omitempty,max=1000"`
	Content       string   `json:"content" validate:"required,min=1"`
	CoverImageURL string   `json:"cover_image_url" validate:"omitempty,max=2048"`
	Tags          []string `json:"tags"`
	Status        string   `json:"status" validate:"omitempty,oneof=draft published"`
}

type BlogTagCount struct {
	Tag   string `db:"tag" json:"tag"`
	Count int64  `db:"count" json:"count"`
}

type BlogMedia struct {
	ID         string    `db:"id" json:"id"`
	Filename   string    `db:"filename" json:"filename"`
	MimeType   string    `db:"mime_type" json:"mime_type"`
	SizeBytes  int64     `db:"size_bytes" json:"size_bytes"`
	Data       []byte    `db:"data" json:"-"`
	UploadedBy string    `db:"uploaded_by" json:"uploaded_by"`
	CreatedAt  time.Time `db:"created_at" json:"created_at"`
}

type BlogUploadResponse struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Filename  string `json:"filename"`
	MimeType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
}
