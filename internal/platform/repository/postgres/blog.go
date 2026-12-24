package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/lib/pq"
)

type blogRepository struct {
	db      *sqlx.DB
	builder sq.StatementBuilderType
}

func NewBlogRepository(db *sqlx.DB) ports.BlogRepository {
	return &blogRepository{
		db:      db,
		builder: sq.StatementBuilder.PlaceholderFormat(sq.Dollar),
	}
}

type blogPostRow struct {
	ID            string         `db:"id"`
	Title         string         `db:"title"`
	Slug          string         `db:"slug"`
	Excerpt       string         `db:"excerpt"`
	Content       string         `db:"content"`
	CoverImageURL string         `db:"cover_image_url"`
	Tags          pq.StringArray `db:"tags"`
	Status        string         `db:"status"`
	AuthorID      string         `db:"author_id"`
	AuthorName    string         `db:"author_name"`
	PublishedAt   sql.NullTime   `db:"published_at"`
	CreatedAt     sql.NullTime   `db:"created_at"`
	UpdatedAt     sql.NullTime   `db:"updated_at"`
}

func (row blogPostRow) toDomain() domain.BlogPost {
	tags := make([]string, len(row.Tags))
	copy(tags, row.Tags)
	post := domain.BlogPost{
		ID:            row.ID,
		Title:         row.Title,
		Slug:          row.Slug,
		Excerpt:       row.Excerpt,
		Content:       row.Content,
		CoverImageURL: row.CoverImageURL,
		Tags:          tags,
		Status:        row.Status,
		AuthorID:      row.AuthorID,
		AuthorName:    row.AuthorName,
	}
	if row.PublishedAt.Valid {
		t := row.PublishedAt.Time
		post.PublishedAt = &t
	}
	if row.CreatedAt.Valid {
		post.CreatedAt = row.CreatedAt.Time
	}
	if row.UpdatedAt.Valid {
		post.UpdatedAt = row.UpdatedAt.Time
	}
	return post
}

func newUUID() string {
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.Must(uuid.NewRandom())
	}
	return id.String()
}

func (r *blogRepository) CreatePost(ctx context.Context, post *domain.BlogPost) error {
	if post.ID == "" {
		post.ID = newUUID()
	}

	query, args, err := r.builder.
		Insert("blog_posts").
		Columns(
			"id", "title", "slug", "excerpt", "content",
			"cover_image_url", "tags", "status",
			"author_id", "author_name", "published_at",
			"created_at", "updated_at",
		).
		Values(
			post.ID, post.Title, post.Slug, post.Excerpt, post.Content,
			post.CoverImageURL, pq.Array(post.Tags), post.Status,
			post.AuthorID, post.AuthorName, post.PublishedAt,
			post.CreatedAt, post.UpdatedAt,
		).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert blog post query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to insert blog post: %w", err)
	}
	return nil
}

func (r *blogRepository) UpdatePost(ctx context.Context, post *domain.BlogPost) error {
	query, args, err := r.builder.
		Update("blog_posts").
		Set("title", post.Title).
		Set("slug", post.Slug).
		Set("excerpt", post.Excerpt).
		Set("content", post.Content).
		Set("cover_image_url", post.CoverImageURL).
		Set("tags", pq.Array(post.Tags)).
		Set("status", post.Status).
		Set("published_at", post.PublishedAt).
		Set("updated_at", post.UpdatedAt).
		Where(sq.Eq{"id": post.ID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build update blog post query: %w", err)
	}

	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			return domain.ErrConflict
		}
		return fmt.Errorf("failed to update blog post: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to inspect updated rows: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *blogRepository) DeletePost(ctx context.Context, id string) error {
	query, args, err := r.builder.
		Delete("blog_posts").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build delete blog post query: %w", err)
	}

	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("failed to delete blog post: %w", err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to inspect deleted rows: %w", err)
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *blogRepository) GetPostByID(ctx context.Context, id string) (*domain.BlogPost, error) {
	query := `
		SELECT p.id, p.title, p.slug, p.excerpt, p.content, p.cover_image_url,
		       p.tags, p.status, p.author_id, COALESCE(NULLIF(a.name, ''), p.author_name) AS author_name,
		       p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		LEFT JOIN admins a ON a.id = p.author_id
		WHERE p.id = $1
		LIMIT 1
	`
	var row blogPostRow
	if err := r.db.GetContext(ctx, &row, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get blog post by id: %w", err)
	}
	post := row.toDomain()
	return &post, nil
}

func (r *blogRepository) GetPublishedPostBySlug(ctx context.Context, slug string) (*domain.BlogPost, error) {
	query := `
		SELECT p.id, p.title, p.slug, p.excerpt, p.content, p.cover_image_url,
		       p.tags, p.status, p.author_id, COALESCE(NULLIF(a.name, ''), p.author_name) AS author_name,
		       p.published_at, p.created_at, p.updated_at
		FROM blog_posts p
		LEFT JOIN admins a ON a.id = p.author_id
		WHERE p.slug = $1 AND p.status = $2
		LIMIT 1
	`
	var row blogPostRow
	if err := r.db.GetContext(ctx, &row, query, slug, domain.BlogStatusPublished); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get blog post by slug: %w", err)
	}
	post := row.toDomain()
	return &post, nil
}

func (r *blogRepository) SlugExists(ctx context.Context, slug string, excludeID string) (bool, error) {
	var exists bool
	if excludeID != "" {
		err := r.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM blog_posts WHERE slug = $1 AND id <> $2)`, slug, excludeID)
		return exists, err
	}
	err := r.db.GetContext(ctx, &exists, `SELECT EXISTS(SELECT 1 FROM blog_posts WHERE slug = $1)`, slug)
	return exists, err
}

func (r *blogRepository) ListPosts(ctx context.Context, filter domain.BlogPostListFilter) ([]domain.BlogPost, int64, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	where := sq.And{}
	if status := strings.TrimSpace(filter.Status); status != "" {
		where = append(where, sq.Eq{"p.status": status})
	}
	if tag := strings.TrimSpace(strings.ToLower(filter.Tag)); tag != "" {
		where = append(where, sq.Expr("? = ANY(p.tags)", tag))
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		pattern := "%" + search + "%"
		where = append(where, sq.Or{
			sq.ILike{"p.title": pattern},
			sq.ILike{"p.excerpt": pattern},
			sq.ILike{"p.slug": pattern},
			sq.ILike{"p.author_name": pattern},
		})
	}

	countBuilder := r.builder.Select("COUNT(*)").From("blog_posts p").Where(where)
	countQuery, countArgs, err := countBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build blog count query: %w", err)
	}

	var total int64
	if err := r.db.GetContext(ctx, &total, countQuery, countArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to count blog posts: %w", err)
	}

	listBuilder := r.builder.
		Select(
			"p.id", "p.title", "p.slug", "p.excerpt", "p.content", "p.cover_image_url",
			"p.tags", "p.status", "p.author_id",
			"COALESCE(NULLIF(a.name, ''), p.author_name) AS author_name",
			"p.published_at", "p.created_at", "p.updated_at",
		).
		From("blog_posts p").
		LeftJoin("admins a ON a.id = p.author_id").
		Where(where).
		OrderBy("COALESCE(p.published_at, p.created_at) DESC", "p.created_at DESC").
		Limit(uint64(limit)).
		Offset(uint64(offset))

	listQuery, listArgs, err := listBuilder.ToSql()
	if err != nil {
		return nil, 0, fmt.Errorf("failed to build blog list query: %w", err)
	}

	var rows []blogPostRow
	if err := r.db.SelectContext(ctx, &rows, listQuery, listArgs...); err != nil {
		return nil, 0, fmt.Errorf("failed to list blog posts: %w", err)
	}

	posts := make([]domain.BlogPost, 0, len(rows))
	for _, row := range rows {
		posts = append(posts, row.toDomain())
	}
	return posts, total, nil
}

func (r *blogRepository) ListPublishedTags(ctx context.Context) ([]domain.BlogTagCount, error) {
	query := `
		SELECT tag, COUNT(*) AS count
		FROM blog_posts, UNNEST(tags) AS tag
		WHERE status = $1
		GROUP BY tag
		ORDER BY count DESC, tag ASC
	`
	var tags []domain.BlogTagCount
	if err := r.db.SelectContext(ctx, &tags, query, domain.BlogStatusPublished); err != nil {
		return nil, fmt.Errorf("failed to list blog tags: %w", err)
	}
	if tags == nil {
		tags = []domain.BlogTagCount{}
	}
	return tags, nil
}

func (r *blogRepository) CreateMedia(ctx context.Context, media *domain.BlogMedia) error {
	if media.ID == "" {
		media.ID = newUUID()
	}

	query, args, err := r.builder.
		Insert("blog_media").
		Columns("id", "filename", "mime_type", "size_bytes", "data", "uploaded_by", "created_at").
		Values(media.ID, media.Filename, media.MimeType, media.SizeBytes, media.Data, media.UploadedBy, media.CreatedAt).
		ToSql()
	if err != nil {
		return fmt.Errorf("failed to build insert blog media query: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("failed to insert blog media: %w", err)
	}
	return nil
}

func (r *blogRepository) GetMediaByID(ctx context.Context, id string) (*domain.BlogMedia, error) {
	query := `
		SELECT id, filename, mime_type, size_bytes, data, uploaded_by, created_at
		FROM blog_media
		WHERE id = $1
		LIMIT 1
	`
	var media domain.BlogMedia
	if err := r.db.GetContext(ctx, &media, query, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get blog media: %w", err)
	}
	return &media, nil
}
