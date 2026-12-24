package ports

import (
	"context"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
)

type BlogRepository interface {
	CreatePost(ctx context.Context, post *domain.BlogPost) error
	UpdatePost(ctx context.Context, post *domain.BlogPost) error
	DeletePost(ctx context.Context, id string) error
	GetPostByID(ctx context.Context, id string) (*domain.BlogPost, error)
	GetPublishedPostBySlug(ctx context.Context, slug string) (*domain.BlogPost, error)
	SlugExists(ctx context.Context, slug string, excludeID string) (bool, error)
	ListPosts(ctx context.Context, filter domain.BlogPostListFilter) ([]domain.BlogPost, int64, error)
	ListPublishedTags(ctx context.Context) ([]domain.BlogTagCount, error)
	CreateMedia(ctx context.Context, media *domain.BlogMedia) error
	GetMediaByID(ctx context.Context, id string) (*domain.BlogMedia, error)
}

type BlogService interface {
	CreatePost(ctx context.Context, adminID string, req domain.CreateBlogPostRequest) (*domain.BlogPost, error)
	UpdatePost(ctx context.Context, id string, req domain.UpdateBlogPostRequest) (*domain.BlogPost, error)
	DeletePost(ctx context.Context, id string) error
	GetPost(ctx context.Context, id string) (*domain.BlogPost, error)
	GetPublishedPostBySlug(ctx context.Context, slug string) (*domain.BlogPost, error)
	ListAdminPosts(ctx context.Context, filter domain.BlogPostListFilter) (*domain.BlogPostListResponse, error)
	ListPublishedPosts(ctx context.Context, filter domain.BlogPostListFilter) (*domain.BlogPostListResponse, error)
	ListPublishedTags(ctx context.Context) ([]domain.BlogTagCount, error)
	UploadMedia(ctx context.Context, adminID string, filename string, mimeType string, data []byte) (*domain.BlogUploadResponse, error)
	GetMedia(ctx context.Context, id string) (*domain.BlogMedia, error)
}
