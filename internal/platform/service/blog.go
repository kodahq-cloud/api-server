package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

const maxBlogMediaBytes = 5 << 20 // 5 MB

var (
	nonSlugCharsRegex = regexp.MustCompile(`[^a-z0-9]+`)
	allowedBlogMimes  = map[string]bool{
		"image/jpeg": true,
		"image/png":  true,
		"image/webp": true,
		"image/gif":  true,
	}
)

type blogService struct {
	blogRepo  ports.BlogRepository
	adminRepo ports.AdminRepository
}

func NewBlogService(blogRepo ports.BlogRepository, adminRepo ports.AdminRepository) ports.BlogService {
	return &blogService{
		blogRepo:  blogRepo,
		adminRepo: adminRepo,
	}
}

func (s *blogService) CreatePost(ctx context.Context, adminID string, req domain.CreateBlogPostRequest) (*domain.BlogPost, error) {
	admin, err := s.adminRepo.GetAdminByID(ctx, adminID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusUnauthorized, "admin account not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to load admin author", err)
	}

	authorName := strings.TrimSpace(admin.Name)
	if authorName == "" {
		authorName = admin.Email
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = domain.BlogStatusDraft
	}

	baseSlug := slugify(req.Slug)
	if baseSlug == "" {
		baseSlug = slugify(req.Title)
	}
	if baseSlug == "" {
		baseSlug = "post"
	}

	uniqueSlug, err := s.ensureUniqueSlug(ctx, baseSlug, "")
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate unique slug", err)
	}

	now := time.Now().UTC()
	var publishedAt *time.Time
	if status == domain.BlogStatusPublished {
		publishedAt = &now
	}

	post := &domain.BlogPost{
		Title:         strings.TrimSpace(req.Title),
		Slug:          uniqueSlug,
		Excerpt:       strings.TrimSpace(req.Excerpt),
		Content:       strings.TrimSpace(req.Content),
		CoverImageURL: strings.TrimSpace(req.CoverImageURL),
		Tags:          normalizeBlogTags(req.Tags),
		Status:        status,
		AuthorID:      admin.ID,
		AuthorName:    authorName,
		PublishedAt:   publishedAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if err := s.blogRepo.CreatePost(ctx, post); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "blog post slug already exists", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to create blog post", err)
	}

	return post, nil
}

func (s *blogService) UpdatePost(ctx context.Context, id string, req domain.UpdateBlogPostRequest) (*domain.BlogPost, error) {
	existing, err := s.blogRepo.GetPostByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "blog post not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to fetch blog post", err)
	}

	status := strings.TrimSpace(req.Status)
	if status == "" {
		status = existing.Status
	}

	baseSlug := slugify(req.Slug)
	if baseSlug == "" {
		baseSlug = slugify(req.Title)
	}
	if baseSlug == "" {
		baseSlug = existing.Slug
	}

	uniqueSlug := existing.Slug
	if baseSlug != existing.Slug {
		uniqueSlug, err = s.ensureUniqueSlug(ctx, baseSlug, existing.ID)
		if err != nil {
			return nil, utils.NewAppError(http.StatusInternalServerError, "failed to generate unique slug", err)
		}
	}

	now := time.Now().UTC()
	publishedAt := existing.PublishedAt
	if status == domain.BlogStatusPublished && publishedAt == nil {
		publishedAt = &now
	}

	existing.Title = strings.TrimSpace(req.Title)
	existing.Slug = uniqueSlug
	existing.Excerpt = strings.TrimSpace(req.Excerpt)
	existing.Content = strings.TrimSpace(req.Content)
	existing.CoverImageURL = strings.TrimSpace(req.CoverImageURL)
	existing.Tags = normalizeBlogTags(req.Tags)
	existing.Status = status
	existing.PublishedAt = publishedAt
	existing.UpdatedAt = now

	if err := s.blogRepo.UpdatePost(ctx, existing); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return nil, utils.NewAppError(http.StatusConflict, "blog post slug already exists", err)
		}
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "blog post not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to update blog post", err)
	}

	return existing, nil
}

func (s *blogService) DeletePost(ctx context.Context, id string) error {
	if err := s.blogRepo.DeletePost(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return utils.NewAppError(http.StatusNotFound, "blog post not found", err)
		}
		return utils.NewAppError(http.StatusInternalServerError, "failed to delete blog post", err)
	}
	return nil
}

func (s *blogService) GetPost(ctx context.Context, id string) (*domain.BlogPost, error) {
	post, err := s.blogRepo.GetPostByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "blog post not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to fetch blog post", err)
	}
	return post, nil
}

func (s *blogService) GetPublishedPostBySlug(ctx context.Context, slug string) (*domain.BlogPost, error) {
	post, err := s.blogRepo.GetPublishedPostBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "blog post not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to fetch blog post", err)
	}
	return post, nil
}

func (s *blogService) ListAdminPosts(ctx context.Context, filter domain.BlogPostListFilter) (*domain.BlogPostListResponse, error) {
	return s.listPosts(ctx, filter)
}

func (s *blogService) ListPublishedPosts(ctx context.Context, filter domain.BlogPostListFilter) (*domain.BlogPostListResponse, error) {
	filter.Status = domain.BlogStatusPublished
	return s.listPosts(ctx, filter)
}

func (s *blogService) listPosts(ctx context.Context, filter domain.BlogPostListFilter) (*domain.BlogPostListResponse, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		filter.Limit = 20
	}

	posts, total, err := s.blogRepo.ListPosts(ctx, filter)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list blog posts", err)
	}

	totalPages := int((total + int64(filter.Limit) - 1) / int64(filter.Limit))
	if totalPages == 0 {
		totalPages = 1
	}

	return &domain.BlogPostListResponse{
		Posts:      posts,
		Total:      total,
		Page:       filter.Page,
		Limit:      filter.Limit,
		TotalPages: totalPages,
	}, nil
}

func (s *blogService) ListPublishedTags(ctx context.Context) ([]domain.BlogTagCount, error) {
	tags, err := s.blogRepo.ListPublishedTags(ctx)
	if err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to list blog tags", err)
	}
	return tags, nil
}

func (s *blogService) UploadMedia(ctx context.Context, adminID string, filename string, mimeType string, data []byte) (*domain.BlogUploadResponse, error) {
	if len(data) == 0 {
		return nil, utils.NewAppError(http.StatusBadRequest, "uploaded image is empty")
	}
	if len(data) > maxBlogMediaBytes {
		return nil, utils.NewAppError(http.StatusBadRequest, "image size must be 5MB or less")
	}

	detectedMime := http.DetectContentType(data)
	if !allowedBlogMimes[detectedMime] {
		if !allowedBlogMimes[mimeType] {
			return nil, utils.NewAppError(http.StatusBadRequest, "unsupported image format (allowed: jpg, png, webp, gif)")
		}
		detectedMime = mimeType
	}

	cleanName := strings.TrimSpace(filename)
	if cleanName == "" {
		cleanName = "image"
	}

	media := &domain.BlogMedia{
		Filename:   cleanName,
		MimeType:   detectedMime,
		SizeBytes:  int64(len(data)),
		Data:       data,
		UploadedBy: adminID,
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.blogRepo.CreateMedia(ctx, media); err != nil {
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to save uploaded image", err)
	}

	return &domain.BlogUploadResponse{
		ID:        media.ID,
		URL:       fmt.Sprintf("/v1/platform/blog/media/%s", media.ID),
		Filename:  media.Filename,
		MimeType:  media.MimeType,
		SizeBytes: media.SizeBytes,
	}, nil
}

func (s *blogService) GetMedia(ctx context.Context, id string) (*domain.BlogMedia, error) {
	media, err := s.blogRepo.GetMediaByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, utils.NewAppError(http.StatusNotFound, "blog media not found", err)
		}
		return nil, utils.NewAppError(http.StatusInternalServerError, "failed to fetch blog media", err)
	}
	return media, nil
}

func (s *blogService) ensureUniqueSlug(ctx context.Context, baseSlug string, excludeID string) (string, error) {
	candidate := baseSlug
	for i := 2; i < 1000; i++ {
		exists, err := s.blogRepo.SlugExists(ctx, candidate, excludeID)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", baseSlug, i)
	}
	return fmt.Sprintf("%s-%d", baseSlug, time.Now().Unix()), nil
}

func slugify(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = nonSlugCharsRegex.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 200 {
		s = strings.TrimRight(s[:200], "-")
	}
	return s
}

func normalizeBlogTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.ToLower(strings.TrimSpace(raw))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}
