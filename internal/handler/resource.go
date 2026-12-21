package handler

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Hisaalu/rogele/internal/domain"
	"github.com/Hisaalu/rogele/internal/dto"
	"github.com/Hisaalu/rogele/internal/httputil"
	"github.com/Hisaalu/rogele/internal/repository"
	"github.com/Hisaalu/rogele/internal/server/middleware"
	"github.com/Hisaalu/rogele/internal/service"
	"github.com/Hisaalu/rogele/internal/storage"
)

const (
	resourceMetaCacheControl    = "public, max-age=300, stale-while-revalidate=600"
	resourceCatalogCacheControl = "public, max-age=60, stale-while-revalidate=300"
)

type ResourceHandler struct {
	svc *service.ResourceService
	r2  *storage.R2Client
	log *slog.Logger
}

func NewResourceHandler(
	svc *service.ResourceService,
	r2 *storage.R2Client,
	log *slog.Logger,
) *ResourceHandler {
	return &ResourceHandler{
		svc: svc,
		r2:  r2,
		log: log,
	}
}

func (h *ResourceHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.svc.ListCategories(r.Context(), true)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	out := make([]dto.ResourceCategoryResponse, 0, len(cats))
	for _, c := range cats {
		out = append(out, dto.ResourceCategoryResponse{
			ID:        c.ID,
			Slug:      c.Slug,
			Name:      c.Name,
			PriceUGX:  c.PriceUGX,
			SortOrder: c.SortOrder,
			IsActive:  c.IsActive,
		})
	}
	w.Header().Set("Cache-Control", resourceMetaCacheControl)
	httputil.JSON(w, http.StatusOK, out)
}

func (h *ResourceHandler) ListTerms(w http.ResponseWriter, r *http.Request) {
	activeOnly := r.URL.Query().Get("all") != "true"
	terms, err := h.svc.ListTerms(r.Context(), activeOnly)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	out := make([]dto.AcademicTermResponse, 0, len(terms))
	for _, t := range terms {
		out = append(out, dto.AcademicTermResponse{
			ID:        t.ID,
			Name:      t.Name,
			SortOrder: t.SortOrder,
			IsActive:  t.IsActive,
			CreatedAt: t.CreatedAt,
		})
	}
	w.Header().Set("Cache-Control", resourceMetaCacheControl)
	httputil.JSON(w, http.StatusOK, out)
}

const (
	defaultCatalogPageSize = 12
	maxCatalogPageSize     = 100
)

func (h *ResourceHandler) Catalog(w http.ResponseWriter, r *http.Request) {
	views, err := h.svc.ListPublishedCatalog(r.Context())
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	q := r.URL.Query()
	pageStr := strings.TrimSpace(q.Get("page"))
	perPageStr := strings.TrimSpace(q.Get("per_page"))

	var classID, termID, subjectID, categoryID int64
	if v := q.Get("class_id"); v != "" {
		classID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("term_id"); v != "" {
		termID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("subject_id"); v != "" {
		subjectID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("category_id"); v != "" {
		categoryID, _ = strconv.ParseInt(v, 10, 64)
	}
	search := strings.ToLower(strings.TrimSpace(q.Get("q")))

	filtered := make([]dto.AcademicResourceResponse, 0, len(views))
	for _, v := range views {
		if classID > 0 && v.ClassID != classID {
			continue
		}
		if termID > 0 && v.TermID != termID {
			continue
		}
		if subjectID > 0 && v.SubjectID != subjectID {
			continue
		}
		if categoryID > 0 && v.CategoryID != categoryID {
			continue
		}
		if search != "" {
			titleMatch := strings.Contains(strings.ToLower(v.Title), search)
			descMatch := v.Description != nil && strings.Contains(strings.ToLower(*v.Description), search)
			if !titleMatch && !descMatch {
				continue
			}
		}
		filtered = append(filtered, dto.ResourceFromView(v))
	}

	w.Header().Set("Cache-Control", resourceCatalogCacheControl)

	if pageStr == "" && perPageStr == "" {
		httputil.JSON(w, http.StatusOK, filtered)
		return
	}

	page, err := strconv.Atoi(pageStr)
	if err != nil || page < 1 {
		page = 1
	}
	perPage, err := strconv.Atoi(perPageStr)
	if err != nil || perPage < 1 {
		perPage = defaultCatalogPageSize
	}
	if perPage > maxCatalogPageSize {
		perPage = maxCatalogPageSize
	}

	total := len(filtered)
	lastPage := 1
	if total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}

	start := (page - 1) * perPage
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}

	httputil.JSON(w, http.StatusOK, map[string]any{
		"data": filtered[start:end],
		"meta": map[string]int{
			"page":      page,
			"per_page":  perPage,
			"total":     total,
			"last_page": lastPage,
		},
	})
}

func (h *ResourceHandler) Browse(w http.ResponseWriter, r *http.Request) {
	classID, err := strconv.ParseInt(r.URL.Query().Get("class_id"), 10, 64)
	if err != nil || classID <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_INPUT", "class_id is required")
		return
	}
	termID, err := strconv.ParseInt(r.URL.Query().Get("term_id"), 10, 64)
	if err != nil || termID <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_INPUT", "term_id is required")
		return
	}
	subjectID, err := strconv.ParseInt(r.URL.Query().Get("subject_id"), 10, 64)
	if err != nil || subjectID <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_INPUT", "subject_id is required")
		return
	}

	groups, err := h.svc.BrowseGrouped(r.Context(), classID, termID, subjectID)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, groups)
}

func (h *ResourceHandler) Preview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}

	var actor *service.ActorContext
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		a := service.ActorContext{
			UserID: claims.UserID,
			Role:   claims.Role,
		}
		actor = &a
	}

	res, previewKey, err := h.svc.GetPreviewKey(r.Context(), id, actor)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	if h.r2 == nil {
		httputil.Error(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "storage is not configured")
		return
	}

	obj, err := h.r2.GetObject(r.Context(), previewKey)
	if err != nil {
		h.log.Error("failed to stream preview", "resource_id", id, "error", err)
		httputil.Error(w, http.StatusBadGateway, "PREVIEW_FAILED", "could not load preview")
		return
	}
	defer obj.Body.Close()

	contentType := res.FileMIME
	if obj.ContentType != nil && *obj.ContentType != "" {
		contentType = *obj.ContentType
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}

func (h *ResourceHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	var req dto.CheckoutRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	var actorID *int64
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		uid := claims.UserID
		actorID = &uid
	}

	resp, err := h.svc.Checkout(r.Context(), service.CheckoutInput{
		ActorUserID: actorID,
		ResourceIDs: req.ResourceIDs,
		Provider:    domain.ResourcePaymentProvider(strings.TrimSpace(req.Provider)),
		Phone:       req.Phone,
		GuestName:   req.GuestName,
		GuestEmail:  req.GuestEmail,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusCreated, resp)
}

func (h *ResourceHandler) OrderStatus(w http.ResponseWriter, r *http.Request) {
	orderRef := strings.TrimSpace(chi.URLParam(r, "orderRef"))
	if orderRef == "" {
		httputil.Error(w, http.StatusBadRequest, "INVALID_REF", "orderRef is required")
		return
	}

	var actorID *int64
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		uid := claims.UserID
		actorID = &uid
	}
	token := r.URL.Query().Get("token")

	resp, err := h.svc.RefreshAndGetOrderStatus(r.Context(), orderRef, actorID, token)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, resp)
}

func (h *ResourceHandler) RetryOrder(w http.ResponseWriter, r *http.Request) {
	orderRef := strings.TrimSpace(chi.URLParam(r, "orderRef"))
	if orderRef == "" {
		httputil.Error(w, http.StatusBadRequest, "INVALID_REF", "orderRef is required")
		return
	}

	var actorID *int64
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		uid := claims.UserID
		actorID = &uid
	}
	token := r.URL.Query().Get("token")

	resp, err := h.svc.RetryOrder(r.Context(), orderRef, actorID, token)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, resp)
}

func (h *ResourceHandler) DownloadPurchased(w http.ResponseWriter, r *http.Request) {
	orderRef := strings.TrimSpace(chi.URLParam(r, "orderRef"))
	resourceID, err := strconv.ParseInt(chi.URLParam(r, "resourceId"), 10, 64)
	if orderRef == "" || err != nil || resourceID <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_INPUT", "invalid orderRef or resourceId")
		return
	}

	var actorID *int64
	if claims, ok := middleware.ClaimsFromContext(r.Context()); ok {
		uid := claims.UserID
		actorID = &uid
	}
	token := r.URL.Query().Get("token")

	res, _, signedURL, err := h.svc.AuthorizeDownload(r.Context(), orderRef, resourceID, actorID, token)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	if signedURL != "" {
		http.Redirect(w, r, signedURL, http.StatusTemporaryRedirect)
		return
	}

	if h.r2 == nil {
		httputil.Error(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "storage is not configured")
		return
	}
	obj, err := h.r2.GetObject(r.Context(), res.FileKey)
	if err != nil {
		httputil.Error(w, http.StatusBadGateway, "DOWNLOAD_FAILED", "could not read resource")
		return
	}
	defer obj.Body.Close()

	w.Header().Set("Content-Type", res.FileMIME)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, res.FileName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, obj.Body)
}

func (h *ResourceHandler) ListMine(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	f := h.parseFilter(r)
	views, total, err := h.svc.ListManaged(r.Context(), actor, f, false)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	h.writeViews(w, views, total, f)
}

func (h *ResourceHandler) AdminListAll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if actor.Role != domain.RoleAdmin {
		httputil.Error(w, http.StatusForbidden, "FORBIDDEN", "admin access required")
		return
	}
	f := h.parseFilter(r)
	views, total, err := h.svc.ListManaged(r.Context(), actor, f, true)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	h.writeViews(w, views, total, f)
}

func (h *ResourceHandler) BulkUpload(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_MULTIPART", err.Error())
		return
	}
	if r.MultipartForm == nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_MULTIPART", "missing multipart form")
		return
	}

	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 {
		httputil.Error(w, http.StatusBadRequest, "MISSING_FILES", "files field is required")
		return
	}

	inputs := make([]service.BulkUploadFileInput, 0, len(headers))
	for i, fh := range headers {
		rawMeta := r.FormValue(fmt.Sprintf("meta_%d", i))
		if rawMeta == "" {
			httputil.Error(w, http.StatusBadRequest, "MISSING_META", fmt.Sprintf("meta_%d is required", i))
			return
		}
		var meta dto.BulkUploadItemMeta
		if err := json.Unmarshal([]byte(rawMeta), &meta); err != nil {
			httputil.Error(w, http.StatusBadRequest, "INVALID_META", fmt.Sprintf("meta_%d: %v", i, err))
			return
		}

		f, err := fh.Open()
		if err != nil {
			httputil.Error(w, http.StatusBadRequest, "FILE_OPEN_FAILED", err.Error())
			return
		}
		defer f.Close()

		contentType := fh.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/octet-stream"
		}

		inputs = append(inputs, service.BulkUploadFileInput{
			Meta:        meta,
			FileName:    fh.Filename,
			ContentType: contentType,
			Size:        fh.Size,
			Reader:      f,
		})
	}

	created, err := h.svc.BulkUpload(r.Context(), actor, inputs)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	out := make([]dto.AcademicResourceResponse, 0, len(created))
	for _, v := range created {
		out = append(out, dto.ResourceFromView(v))
	}
	httputil.JSON(w, http.StatusCreated, out)
}

func (h *ResourceHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.UpdateResourceRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	updated, err := h.svc.Update(r.Context(), actor, id, req)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.ResourceFromView(updated))
}

func (h *ResourceHandler) ReplaceFile(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}

	f, fh, err := r.FormFile("file")
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "MISSING_FILE", "file is required")
		return
	}
	defer f.Close()

	ct := fh.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	updated, err := h.svc.ReplaceFile(r.Context(), actor, id, service.BulkUploadFileInput{
		FileName:    fh.Filename,
		ContentType: ct,
		Size:        fh.Size,
		Reader:      f,
	})
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.ResourceFromView(updated))
}

func (h *ResourceHandler) SetPublish(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.PublishResourceRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	updated, err := h.svc.SetPublished(r.Context(), actor, id, req.Published)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.ResourceFromView(updated))
}

func (h *ResourceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	if err := h.svc.Delete(r.Context(), actor, id); err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.NoContent(w)
}

func (h *ResourceHandler) MyPurchases(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	orders, err := h.svc.ListOrdersByUser(r.Context(), actor.UserID)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, orders)
}

func (h *ResourceHandler) UpdateCategoryPrice(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.UpdateCategoryPriceRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	cat, err := h.svc.UpdateCategoryPrice(r.Context(), actor, id, req.PriceUGX)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.ResourceCategoryResponse{
		ID:        cat.ID,
		Slug:      cat.Slug,
		Name:      cat.Name,
		PriceUGX:  cat.PriceUGX,
		SortOrder: cat.SortOrder,
		IsActive:  cat.IsActive,
	})
}

func (h *ResourceHandler) CreateTerm(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	var req dto.CreateTermRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	t, err := h.svc.CreateTerm(r.Context(), actor, req)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusCreated, dto.AcademicTermResponse{
		ID:        t.ID,
		Name:      t.Name,
		SortOrder: t.SortOrder,
		IsActive:  t.IsActive,
		CreatedAt: t.CreatedAt,
	})
}

func (h *ResourceHandler) UpdateTerm(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httputil.Error(w, http.StatusBadRequest, "INVALID_ID", "id must be an integer")
		return
	}
	var req dto.UpdateTermRequest
	if err := httputil.DecodeJSON(r, &req); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	t, err := h.svc.UpdateTerm(r.Context(), actor, id, req)
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}
	httputil.JSON(w, http.StatusOK, dto.AcademicTermResponse{
		ID:        t.ID,
		Name:      t.Name,
		SortOrder: t.SortOrder,
		IsActive:  t.IsActive,
		CreatedAt: t.CreatedAt,
	})
}

func (h *ResourceHandler) actor(w http.ResponseWriter, r *http.Request) (service.ActorContext, bool) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok {
		httputil.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return service.ActorContext{}, false
	}
	return service.ActorContext{
		UserID: claims.UserID,
		Role:   claims.Role,
	}, true
}

func (h *ResourceHandler) parseFilter(r *http.Request) repository.ResourceFilter {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	perPage, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 20
	}
	if perPage > 100 {
		perPage = 100
	}
	f := repository.ResourceFilter{
		Search: r.URL.Query().Get("q"),
		Limit:  perPage,
		Offset: (page - 1) * perPage,
	}
	if v := r.URL.Query().Get("category_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.CategoryID = &id
		}
	}
	if v := r.URL.Query().Get("class_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.ClassID = &id
		}
	}
	if v := r.URL.Query().Get("term_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.TermID = &id
		}
	}
	if v := r.URL.Query().Get("subject_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.SubjectID = &id
		}
	}
	return f
}

func (h *ResourceHandler) writeViews(w http.ResponseWriter, views []*domain.AcademicResourceView, total int, f repository.ResourceFilter) {
	out := make([]dto.AcademicResourceResponse, 0, len(views))
	for _, v := range views {
		out = append(out, dto.ResourceFromView(v))
	}
	perPage := f.Limit
	if perPage < 1 {
		perPage = 20
	}
	page := (f.Offset / perPage) + 1
	lastPage := 1
	if total > 0 {
		lastPage = (total + perPage - 1) / perPage
	}
	httputil.JSON(w, http.StatusOK, map[string]any{
		"data": out,
		"meta": map[string]int{
			"page":      page,
			"per_page":  perPage,
			"total":     total,
			"last_page": lastPage,
		},
	})
}

func (h *ResourceHandler) ListSubjects(w http.ResponseWriter, r *http.Request) {
	classIDStr := strings.TrimSpace(r.URL.Query().Get("class_id"))
	var classID *int64
	if classIDStr != "" {
		parsed, err := strconv.ParseInt(classIDStr, 10, 64)
		if err != nil || parsed <= 0 {
			http.Error(w, `{"error":"invalid class_id"}`, http.StatusBadRequest)
			return
		}
		classID = &parsed
	}

	subjects, err := h.svc.ListSubjects(r.Context(), classID)
	if err != nil {
		h.log.Error("list subjects failed", "err", err)
		http.Error(w, `{"error":"failed to load subjects"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", resourceMetaCacheControl)
	_ = json.NewEncoder(w).Encode(subjects)
}