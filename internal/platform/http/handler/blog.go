package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/internal/platform/ports"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

type BlogHandler struct {
	blogService ports.BlogService
	validate    *validator.Validate
}

func NewBlogHandler(blogService ports.BlogService, validate *validator.Validate) *BlogHandler {
	return &BlogHandler{
		blogService: blogService,
		validate:    validate,
	}
}

func (h *BlogHandler) ListPublishedPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.blogService.ListPublishedPosts(r.Context(), domain.BlogPostListFilter{
		Page:   page,
		Limit:  limit,
		Tag:    q.Get("tag"),
		Search: q.Get("search"),
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog posts retrieved successfully", res)
}

func (h *BlogHandler) GetPublishedPostBySlug(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	post, err := h.blogService.GetPublishedPostBySlug(r.Context(), slug)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog post retrieved successfully", post)
}

func (h *BlogHandler) ListPublishedTags(w http.ResponseWriter, r *http.Request) {
	tags, err := h.blogService.ListPublishedTags(r.Context())
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog tags retrieved successfully", tags)
}

func (h *BlogHandler) GetMedia(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	media, err := h.blogService.GetMedia(r.Context(), id)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", media.MimeType)
	w.Header().Set("Content-Length", strconv.FormatInt(media.SizeBytes, 10))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(media.Data)
}

func (h *BlogHandler) AdminListPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))

	res, err := h.blogService.ListAdminPosts(r.Context(), domain.BlogPostListFilter{
		Page:   page,
		Limit:  limit,
		Status: q.Get("status"),
		Tag:    q.Get("tag"),
		Search: q.Get("search"),
	})
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog posts retrieved successfully", res)
}

func (h *BlogHandler) AdminGetPost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	post, err := h.blogService.GetPost(r.Context(), id)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog post retrieved successfully", post)
}

func (h *BlogHandler) AdminCreatePost(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	var req domain.CreateBlogPostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	post, err := h.blogService.CreatePost(r.Context(), payload.UserID, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Blog post created successfully", post)
}

func (h *BlogHandler) AdminUpdatePost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req domain.UpdateBlogPostRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid json request body", err))
		return
	}

	if err := h.validate.StructCtx(r.Context(), &req); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, err.Error(), err))
		return
	}

	post, err := h.blogService.UpdatePost(r.Context(), id, req)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog post updated successfully", post)
}

func (h *BlogHandler) AdminDeletePost(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.blogService.DeletePost(r.Context(), id); err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseOK(w, r, "Blog post deleted successfully", nil)
}

func (h *BlogHandler) AdminUploadMedia(w http.ResponseWriter, r *http.Request) {
	payload, ok := domain.GetAuthPayload(r.Context())
	if !ok || payload == nil {
		ResponseError(w, r, utils.NewAppError(http.StatusUnauthorized, "unauthorized"))
		return
	}

	// Cap multipart request body at 6MB
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid multipart upload or file exceeds 5MB limit", err))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "file field is required", err))
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, (5<<20)+1))
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "failed to read uploaded file", err))
		return
	}

	res, err := h.blogService.UploadMedia(r.Context(), payload.UserID, header.Filename, header.Header.Get("Content-Type"), data)
	if err != nil {
		ResponseError(w, r, err)
		return
	}

	ResponseCreated(w, r, "Blog image uploaded successfully", res)
}
