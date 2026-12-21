package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Hisaalu/rogele/internal/cache"
	"github.com/Hisaalu/rogele/internal/domain"
	"github.com/Hisaalu/rogele/internal/dto"
	"github.com/Hisaalu/rogele/internal/payments"
	"github.com/Hisaalu/rogele/internal/repository"
	"github.com/Hisaalu/rogele/internal/storage"
)

const (
	resourceOrderTTL        = 30 * time.Minute
	resourceDownloadPresign = 60 * time.Second

	resourceMetaCacheTTL    = 10 * time.Minute
	resourceCatalogCacheTTL = 2 * time.Minute
)

var categorySlugRegex = regexp.MustCompile(`[^a-z0-9]+`)

type BulkUploadFileInput struct {
	Meta        dto.BulkUploadItemMeta
	FileName    string
	ContentType string
	Size        int64
	Reader      io.Reader
}

type CheckoutInput struct {
	ActorUserID *int64
	ResourceIDs []int64
	Provider    domain.ResourcePaymentProvider
	Phone       string
	GuestName   *string
	GuestEmail  *string
}

type ResourceService struct {
	repo         repository.ResourceRepository
	r2           *storage.R2Client
	payments     *payments.Registry
	currency     string
	log          *slog.Logger
	termsCache   *cache.TTLCache[[]*domain.AcademicTerm]
	catsCache    *cache.TTLCache[[]*domain.ResourceCategory]
	subjCache    *cache.TTLCache[[]repository.SubjectOption]
	catalogCache *cache.TTLCache[[]*domain.AcademicResourceView]
}

func NewResourceService(
	repo repository.ResourceRepository,
	r2 *storage.R2Client,
	paymentRegistry *payments.Registry,
	currency string,
	log *slog.Logger,
) *ResourceService {
	if strings.TrimSpace(currency) == "" {
		currency = "UGX"
	}
	return &ResourceService{
		repo:         repo,
		r2:           r2,
		payments:     paymentRegistry,
		currency:     strings.TrimSpace(currency),
		log:          log,
		termsCache:   cache.NewTTL[[]*domain.AcademicTerm](resourceMetaCacheTTL),
		catsCache:    cache.NewTTL[[]*domain.ResourceCategory](resourceMetaCacheTTL),
		subjCache:    cache.NewTTL[[]repository.SubjectOption](resourceMetaCacheTTL),
		catalogCache: cache.NewTTL[[]*domain.AcademicResourceView](resourceCatalogCacheTTL),
	}
}

func (s *ResourceService) InvalidateCatalog() {
	s.catalogCache.Clear()
}

func (s *ResourceService) InvalidateMetadata() {
	s.termsCache.Clear()
	s.catsCache.Clear()
	s.subjCache.Clear()
	s.catalogCache.Clear()
}

func normalizeCategoryFolder(slug, name string) string {
	folder := strings.ToLower(strings.TrimSpace(slug))
	if folder == "" {
		folder = strings.ToLower(strings.TrimSpace(name))
	}
	folder = categorySlugRegex.ReplaceAllString(folder, "-")
	folder = strings.Trim(folder, "-")
	if folder == "" {
		return "uncategorized"
	}
	return folder
}

func buildCategoryHashR2Key(categorySlug, categoryName, fileName string, data []byte) (key string, shaHex string) {
	sum := sha256.Sum256(data)
	shaHex = hex.EncodeToString(sum[:])
	ext := strings.ToLower(path.Ext(strings.ReplaceAll(fileName, "\\", "/")))
	folder := normalizeCategoryFolder(categorySlug, categoryName)
	return path.Join("resources", folder, shaHex+ext), shaHex
}

func (s *ResourceService) ListSubjects(ctx context.Context, classID *int64) ([]repository.SubjectOption, error) {
	key := "all"
	if classID != nil {
		key = fmt.Sprintf("class:%d", *classID)
	}
	if cached, ok := s.subjCache.Get(key); ok {
		return cached, nil
	}
	out, err := s.repo.ListSubjects(ctx, classID)
	if err != nil {
		return nil, err
	}
	s.subjCache.Set(key, out)
	return out, nil
}

func (s *ResourceService) ListTerms(ctx context.Context, activeOnly bool) ([]*domain.AcademicTerm, error) {
	key := "all"
	if activeOnly {
		key = "active"
	}
	if cached, ok := s.termsCache.Get(key); ok {
		return cached, nil
	}
	out, err := s.repo.ListTerms(ctx, activeOnly)
	if err != nil {
		return nil, err
	}
	s.termsCache.Set(key, out)
	return out, nil
}

func (s *ResourceService) CreateTerm(ctx context.Context, actor ActorContext, req dto.CreateTermRequest) (*domain.AcademicTerm, error) {
	if actor.Role != domain.RoleAdmin {
		return nil, fmt.Errorf("%w: only admins can manage terms", domain.ErrForbidden)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: term name is required", domain.ErrInvalidInput)
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	created, err := s.repo.CreateTerm(ctx, &domain.AcademicTerm{
		Name:      name,
		SortOrder: req.SortOrder,
		IsActive:  active,
	})
	if err != nil {
		return nil, err
	}
	s.termsCache.Clear()
	s.catalogCache.Clear()
	return created, nil
}

func (s *ResourceService) UpdateTerm(ctx context.Context, actor ActorContext, id int64, req dto.UpdateTermRequest) (*domain.AcademicTerm, error) {
	if actor.Role != domain.RoleAdmin {
		return nil, fmt.Errorf("%w: only admins can manage terms", domain.ErrForbidden)
	}
	terms, err := s.repo.ListTerms(ctx, false)
	if err != nil {
		return nil, err
	}
	var current *domain.AcademicTerm
	for _, t := range terms {
		if t.ID == id {
			current = t
			break
		}
	}
	if current == nil {
		return nil, domain.ErrNotFound
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			return nil, fmt.Errorf("%w: term name cannot be empty", domain.ErrInvalidInput)
		}
		current.Name = trimmed
	}
	if req.SortOrder != nil {
		current.SortOrder = *req.SortOrder
	}
	if req.IsActive != nil {
		current.IsActive = *req.IsActive
	}
	if err := s.repo.UpdateTerm(ctx, current); err != nil {
		return nil, err
	}
	s.termsCache.Clear()
	s.catalogCache.Clear()
	return current, nil
}

func (s *ResourceService) ListCategories(ctx context.Context, activeOnly bool) ([]*domain.ResourceCategory, error) {
	key := "all"
	if activeOnly {
		key = "active"
	}
	if cached, ok := s.catsCache.Get(key); ok {
		return cached, nil
	}
	out, err := s.repo.ListCategories(ctx, activeOnly)
	if err != nil {
		return nil, err
	}
	s.catsCache.Set(key, out)
	return out, nil
}

func (s *ResourceService) UpdateCategoryPrice(ctx context.Context, actor ActorContext, id int64, priceUGX int) (*domain.ResourceCategory, error) {
	if actor.Role != domain.RoleAdmin {
		return nil, fmt.Errorf("%w: only admins can update category prices", domain.ErrForbidden)
	}
	if priceUGX < 0 {
		return nil, fmt.Errorf("%w: price must be zero or greater", domain.ErrInvalidInput)
	}
	cat, err := s.repo.UpdateCategoryPrice(ctx, id, priceUGX)
	if err != nil {
		return nil, err
	}
	s.catsCache.Clear()
	s.catalogCache.Clear()
	return cat, nil
}

func (s *ResourceService) ListPublishedCatalog(ctx context.Context) ([]*domain.AcademicResourceView, error) {
	const key = "published"
	if cached, ok := s.catalogCache.Get(key); ok {
		return cached, nil
	}
	out, err := s.repo.ListPublishedCatalog(ctx)
	if err != nil {
		return nil, err
	}
	s.catalogCache.Set(key, out)
	return out, nil
}

func (s *ResourceService) BrowseGrouped(ctx context.Context, classID, termID, subjectID int64) ([]dto.CategoryGroupResponse, error) {
	categories, err := s.ListCategories(ctx, true)
	if err != nil {
		return nil, err
	}
	pub := true
	views, _, err := s.repo.ListViews(ctx, repository.ResourceFilter{
		ClassID:     &classID,
		TermID:      &termID,
		SubjectID:   &subjectID,
		IsPublished: &pub,
		Limit:       200,
	})
	if err != nil {
		return nil, err
	}

	groupedMap := make(map[int64][]dto.AcademicResourceResponse, len(categories))
	for _, v := range views {
		groupedMap[v.CategoryID] = append(groupedMap[v.CategoryID], dto.ResourceFromView(v))
	}

	out := make([]dto.CategoryGroupResponse, 0, len(categories))
	for _, cat := range categories {
		items := groupedMap[cat.ID]
		if len(items) == 0 {
			continue
		}
		out = append(out, dto.CategoryGroupResponse{
			CategoryID:   cat.ID,
			CategorySlug: cat.Slug,
			CategoryName: cat.Name,
			PriceUGX:     cat.PriceUGX,
			SortOrder:    cat.SortOrder,
			Resources:    items,
		})
	}
	return out, nil
}

func (s *ResourceService) ListManaged(ctx context.Context, actor ActorContext, f repository.ResourceFilter, allPlatform bool) ([]*domain.AcademicResourceView, int, error) {
	switch actor.Role {
	case domain.RoleAdmin:
		if !allPlatform {
			uid := actor.UserID
			f.UploadedBy = &uid
		}
	case domain.RoleTeacher:
		uid := actor.UserID
		f.UploadedBy = &uid
	default:
		return nil, 0, domain.ErrForbidden
	}
	return s.repo.ListViews(ctx, f)
}

func (s *ResourceService) BulkUpload(ctx context.Context, actor ActorContext, files []BulkUploadFileInput) ([]*domain.AcademicResourceView, error) {
	if actor.Role != domain.RoleTeacher && actor.Role != domain.RoleAdmin {
		return nil, fmt.Errorf("%w: only teachers and admins can upload resources", domain.ErrForbidden)
	}
	if s.r2 == nil {
		return nil, fmt.Errorf("%w: storage is not configured", domain.ErrInternal)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%w: at least one file is required", domain.ErrInvalidInput)
	}

	categories, err := s.ListCategories(ctx, false)
	if err != nil {
		return nil, err
	}
	catByID := make(map[int64]*domain.ResourceCategory, len(categories))
	for _, c := range categories {
		catByID[c.ID] = c
	}

	createdViews := make([]*domain.AcademicResourceView, 0, len(files))
	for _, item := range files {
		if strings.TrimSpace(item.Meta.Title) == "" {
			return nil, fmt.Errorf("%w: title is required for file %s", domain.ErrInvalidInput, item.FileName)
		}
		if item.Meta.CategoryID <= 0 || item.Meta.ClassID <= 0 || item.Meta.TermID <= 0 || item.Meta.SubjectID <= 0 {
			return nil, fmt.Errorf("%w: category, class, term, and subject are required for %s", domain.ErrInvalidInput, item.FileName)
		}
		if item.Size <= 0 || item.Size > storage.MaxFileSize {
			return nil, fmt.Errorf("%w: invalid file size for %s", domain.ErrInvalidInput, item.FileName)
		}
		if !storage.IsAllowedMIME(item.ContentType) {
			return nil, fmt.Errorf("%w: unsupported file type %s", domain.ErrInvalidInput, item.ContentType)
		}

		data, err := io.ReadAll(io.LimitReader(item.Reader, storage.MaxFileSize+1))
		if err != nil {
			return nil, fmt.Errorf("read upload %s: %w", item.FileName, err)
		}
		if int64(len(data)) > storage.MaxFileSize {
			return nil, fmt.Errorf("%w: file exceeds max size", domain.ErrInvalidInput)
		}

		cat := catByID[item.Meta.CategoryID]
		var catSlug, catName string
		if cat != nil {
			catSlug = cat.Slug
			catName = cat.Name
		}

		fileKey, _ := buildCategoryHashR2Key(catSlug, catName, item.FileName, data)
		if err := s.r2.PutObject(ctx, fileKey, item.ContentType, data); err != nil {
			return nil, err
		}

		published := false
		if item.Meta.IsPublished != nil {
			published = *item.Meta.IsPublished
		}

		created, err := s.repo.Create(ctx, &domain.AcademicResource{
			Title:         strings.TrimSpace(item.Meta.Title),
			Description:   item.Meta.Description,
			CategoryID:    item.Meta.CategoryID,
			ClassID:       item.Meta.ClassID,
			TermID:        item.Meta.TermID,
			SubjectID:     item.Meta.SubjectID,
			UploadedBy:    actor.UserID,
			FileKey:       fileKey,
			FileName:      item.FileName,
			FileMIME:      item.ContentType,
			FileSizeBytes: int64(len(data)),
			PreviewKey:    nil,
			IsPublished:   published,
		})
		if err != nil {
			_ = s.r2.DeleteObject(ctx, fileKey)
			return nil, err
		}

		view, err := s.repo.GetViewByID(ctx, created.ID)
		if err != nil {
			return nil, err
		}
		createdViews = append(createdViews, view)
	}
	s.catalogCache.Clear()
	return createdViews, nil
}

func (s *ResourceService) Update(ctx context.Context, actor ActorContext, id int64, req dto.UpdateResourceRequest) (*domain.AcademicResourceView, error) {
	res, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := canManageResource(res, actor); err != nil {
		return nil, err
	}
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" {
			return nil, fmt.Errorf("%w: title cannot be empty", domain.ErrInvalidInput)
		}
		res.Title = t
	}
	if req.Description != nil {
		res.Description = req.Description
	}
	if req.CategoryID != nil {
		res.CategoryID = *req.CategoryID
	}
	if req.ClassID != nil {
		res.ClassID = *req.ClassID
	}
	if req.TermID != nil {
		res.TermID = *req.TermID
	}
	if req.SubjectID != nil {
		res.SubjectID = *req.SubjectID
	}
	if req.IsPublished != nil {
		res.IsPublished = *req.IsPublished
	}
	if err := s.repo.Update(ctx, res); err != nil {
		return nil, err
	}
	s.catalogCache.Clear()
	return s.repo.GetViewByID(ctx, id)
}

func (s *ResourceService) ReplaceFile(ctx context.Context, actor ActorContext, id int64, file BulkUploadFileInput) (*domain.AcademicResourceView, error) {
	res, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := canManageResource(res, actor); err != nil {
		return nil, err
	}
	if s.r2 == nil {
		return nil, fmt.Errorf("%w: storage is not configured", domain.ErrInternal)
	}
	if file.Size <= 0 || file.Size > storage.MaxFileSize || !storage.IsAllowedMIME(file.ContentType) {
		return nil, fmt.Errorf("%w: invalid replacement file", domain.ErrInvalidInput)
	}

	data, err := io.ReadAll(io.LimitReader(file.Reader, storage.MaxFileSize+1))
	if err != nil {
		return nil, err
	}

	categories, err := s.ListCategories(ctx, false)
	if err != nil {
		return nil, err
	}
	var catSlug, catName string
	for _, c := range categories {
		if c.ID == res.CategoryID {
			catSlug = c.Slug
			catName = c.Name
			break
		}
	}

	newKey, _ := buildCategoryHashR2Key(catSlug, catName, file.FileName, data)
	if err := s.r2.PutObject(ctx, newKey, file.ContentType, data); err != nil {
		return nil, err
	}

	if err := s.repo.ReplaceFile(ctx, id, newKey, file.FileName, file.ContentType, int64(len(data)), nil); err != nil {
		if res.FileKey != newKey {
			_ = s.r2.DeleteObject(ctx, newKey)
		}
		return nil, err
	}

	if res.FileKey != newKey {
		_ = s.r2.DeleteObject(ctx, res.FileKey)
	}
	if res.PreviewKey != nil && *res.PreviewKey != "" {
		_ = s.r2.DeleteObject(ctx, *res.PreviewKey)
	}
	s.catalogCache.Clear()
	return s.repo.GetViewByID(ctx, id)
}

func (s *ResourceService) SetPublished(ctx context.Context, actor ActorContext, id int64, published bool) (*domain.AcademicResourceView, error) {
	res, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := canManageResource(res, actor); err != nil {
		return nil, err
	}
	if err := s.repo.SetPublished(ctx, id, published); err != nil {
		return nil, err
	}
	s.catalogCache.Clear()
	return s.repo.GetViewByID(ctx, id)
}

func (s *ResourceService) Delete(ctx context.Context, actor ActorContext, id int64) error {
	res, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := canManageResource(res, actor); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.catalogCache.Clear()
	if s.r2 != nil {
		_ = s.r2.DeleteObject(ctx, res.FileKey)
		if res.PreviewKey != nil && *res.PreviewKey != "" {
			_ = s.r2.DeleteObject(ctx, *res.PreviewKey)
		}
	}
	return nil
}

func (s *ResourceService) Checkout(ctx context.Context, in CheckoutInput) (*dto.OrderStatusResponse, error) {
	if len(in.ResourceIDs) == 0 {
		return nil, fmt.Errorf("%w: select at least one resource", domain.ErrInvalidInput)
	}
	if !in.Provider.IsValid() {
		return nil, fmt.Errorf("%w: unsupported payment provider", domain.ErrInvalidInput)
	}
	phone := strings.TrimSpace(in.Phone)
	if phone == "" {
		return nil, fmt.Errorf("%w: phone number is required", domain.ErrInvalidInput)
	}

	seen := make(map[int64]struct{}, len(in.ResourceIDs))
	items := make([]domain.ResourceOrderItem, 0, len(in.ResourceIDs))
	totalUGX := 0

	for _, id := range in.ResourceIDs {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		view, err := s.repo.GetViewByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if !view.IsPublished {
			return nil, fmt.Errorf("%w: resource %d is not published", domain.ErrInvalidInput, id)
		}
		items = append(items, domain.ResourceOrderItem{
			ResourceID:   view.ID,
			UnitPriceUGX: view.PriceUGX,
		})
		totalUGX += view.PriceUGX
	}

	rawToken, tokenHash, err := generateAccessToken()
	if err != nil {
		return nil, err
	}

	orderRef := "ROG-RES-" + strings.ToUpper(strings.ReplaceAll(uuid.NewString()[:12], "-", ""))
	order, err := s.repo.CreateOrder(ctx, &domain.ResourceOrder{
		OrderRef:        orderRef,
		UserID:          in.ActorUserID,
		GuestName:       in.GuestName,
		GuestEmail:      in.GuestEmail,
		GuestPhone:      phone,
		AccessTokenHash: tokenHash,
		Provider:        in.Provider,
		TotalUGX:        totalUGX,
		Status:          domain.ResourceOrderPending,
		ExpiresAt:       time.Now().UTC().Add(resourceOrderTTL),
	}, items)
	if err != nil {
		return nil, err
	}

	if err := s.initiateProviderPayment(ctx, order); err != nil {
		_ = s.repo.UpdateOrderStatus(ctx, order.ID, domain.ResourceOrderFailed, nil, nil)
		return nil, err
	}

	return s.buildOrderStatusResponse(ctx, order, rawToken)
}

func (s *ResourceService) RefreshAndGetOrderStatus(ctx context.Context, orderRef string, actorUserID *int64, accessToken string) (*dto.OrderStatusResponse, error) {
	order, err := s.repo.GetOrderByRef(ctx, orderRef)
	if err != nil {
		return nil, err
	}
	if !s.canAccessOrder(order, actorUserID, accessToken) {
		return nil, domain.ErrForbidden
	}

	if order.Status == domain.ResourceOrderPending {
		if time.Now().UTC().After(order.ExpiresAt) {
			_ = s.repo.UpdateOrderStatus(ctx, order.ID, domain.ResourceOrderExpired, nil, nil)
			order.Status = domain.ResourceOrderExpired
		} else if order.ProviderRef != nil && *order.ProviderRef != "" && s.payments != nil {
			if prov, pErr := s.payments.Get(providerRegistryKey(order.Provider)); pErr == nil && prov.Enabled() {
				if st, stErr := prov.Status(ctx, *order.ProviderRef); stErr == nil {
					mapped := mapProviderStatus(st.Status)
					if mapped != order.Status {
						var paidAt *time.Time
						if mapped == domain.ResourceOrderPaid {
							now := time.Now().UTC()
							paidAt = &now
						}
						_ = s.repo.UpdateOrderStatus(ctx, order.ID, mapped, order.ProviderRef, paidAt)
						order.Status = mapped
						order.PaidAt = paidAt
					}
				}
			}
		}
	}

	return s.buildOrderStatusResponse(ctx, order, accessToken)
}

func (s *ResourceService) RetryOrder(ctx context.Context, orderRef string, actorUserID *int64, accessToken string) (*dto.OrderStatusResponse, error) {
	order, err := s.repo.GetOrderByRef(ctx, orderRef)
	if err != nil {
		return nil, err
	}
	if !s.canAccessOrder(order, actorUserID, accessToken) {
		return nil, domain.ErrForbidden
	}
	if order.Status == domain.ResourceOrderPaid {
		return s.buildOrderStatusResponse(ctx, order, accessToken)
	}

	order.ExpiresAt = time.Now().UTC().Add(resourceOrderTTL)
	if err := s.repo.UpdateOrderStatus(ctx, order.ID, domain.ResourceOrderPending, nil, nil); err != nil {
		return nil, err
	}
	if err := s.initiateProviderPayment(ctx, order); err != nil {
		_ = s.repo.UpdateOrderStatus(ctx, order.ID, domain.ResourceOrderFailed, nil, nil)
		return nil, err
	}
	return s.buildOrderStatusResponse(ctx, order, accessToken)
}

func (s *ResourceService) ListOrdersByUser(ctx context.Context, userID int64) ([]dto.OrderStatusResponse, error) {
	orders, err := s.repo.ListOrdersByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.OrderStatusResponse, 0, len(orders))
	for _, o := range orders {
		resp, err := s.buildOrderStatusResponse(ctx, o, "")
		if err != nil {
			return nil, err
		}
		out = append(out, *resp)
	}
	return out, nil
}

func (s *ResourceService) AuthorizeDownload(ctx context.Context, orderRef string, resourceID int64, actorUserID *int64, accessToken string) (*domain.AcademicResource, *domain.ResourceOrder, string, error) {
	order, err := s.repo.GetOrderByRef(ctx, orderRef)
	if err != nil {
		return nil, nil, "", err
	}
	if !s.canAccessOrder(order, actorUserID, accessToken) {
		return nil, nil, "", domain.ErrForbidden
	}
	if order.Status != domain.ResourceOrderPaid {
		return nil, nil, "", fmt.Errorf("%w: order is not paid", domain.ErrForbidden)
	}

	included, err := s.repo.OrderHasResource(ctx, order.ID, resourceID)
	if err != nil {
		return nil, nil, "", err
	}
	if !included {
		return nil, nil, "", domain.ErrForbidden
	}

	res, err := s.repo.GetByID(ctx, resourceID)
	if err != nil {
		return nil, nil, "", err
	}

	_ = s.repo.LogDownload(ctx, &domain.ResourceDownloadLog{
		OrderID:    order.ID,
		ResourceID: res.ID,
		UserID:     actorUserID,
	})

	if s.r2 == nil {
		return res, order, "", nil
	}
	signedURL, err := s.r2.PresignDownload(ctx, res.FileKey, res.FileName, resourceDownloadPresign)
	if err != nil {
		return nil, nil, "", err
	}
	return res, order, signedURL, nil
}

func (s *ResourceService) GetPreviewKey(ctx context.Context, resourceID int64, actor *ActorContext) (*domain.AcademicResource, string, error) {
	res, err := s.repo.GetByID(ctx, resourceID)
	if err != nil {
		return nil, "", err
	}
	if !res.IsPublished {
		if actor == nil || canManageResource(res, *actor) != nil {
			return nil, "", domain.ErrNotFound
		}
	}
	if res.PreviewKey != nil && *res.PreviewKey != "" {
		return res, *res.PreviewKey, nil
	}
	if res.FileKey == "" {
		return nil, "", domain.ErrNotFound
	}
	return res, res.FileKey, nil
}

func (s *ResourceService) initiateProviderPayment(ctx context.Context, order *domain.ResourceOrder) error {
	if s.payments == nil {
		return fmt.Errorf("%w: payments registry not configured", domain.ErrInternal)
	}
	prov, err := s.payments.Get(providerRegistryKey(order.Provider))
	if err != nil {
		return err
	}
	res, err := prov.Initiate(ctx, payments.InitiateRequest{
		Amount:     float64(order.TotalUGX),
		Currency:   s.currency,
		Phone:      order.GuestPhone,
		ExternalID: order.OrderRef,
		Reference:  order.OrderRef,
		PayerMsg:   "ROGELE Academic Resources",
		PayeeMsg:   order.OrderRef,
	})
	if err != nil {
		return err
	}
	ref := res.ProviderReference
	order.ProviderRef = &ref
	return s.repo.UpdateOrderStatus(ctx, order.ID, domain.ResourceOrderPending, &ref, nil)
}

func (s *ResourceService) buildOrderStatusResponse(ctx context.Context, order *domain.ResourceOrder, rawToken string) (*dto.OrderStatusResponse, error) {
	items, err := s.repo.ListOrderItems(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	outItems := make([]dto.OrderItemResponse, 0, len(items))
	for _, it := range items {
		dlURL := ""
		if order.Status == domain.ResourceOrderPaid {
			dlURL = fmt.Sprintf("/api/v1/resources/orders/%s/download/%d", order.OrderRef, it.ResourceID)
			if rawToken != "" {
				dlURL += "?token=" + rawToken
			}
		}
		outItems = append(outItems, dto.OrderItemResponse{
			ResourceID:   it.ResourceID,
			Title:        it.Title,
			FileName:     it.FileName,
			FileMIME:     it.FileMIME,
			CategoryName: it.CategoryName,
			ClassName:    it.ClassName,
			TermName:     it.TermName,
			SubjectName:  it.SubjectName,
			UnitPriceUGX: it.UnitPriceUGX,
			DownloadURL:  dlURL,
		})
	}
	return &dto.OrderStatusResponse{
		OrderRef:    order.OrderRef,
		Provider:    string(order.Provider),
		Status:      string(order.Status),
		TotalUGX:    order.TotalUGX,
		AccessToken: rawToken,
		PaidAt:      order.PaidAt,
		ExpiresAt:   order.ExpiresAt,
		Items:       outItems,
	}, nil
}

func (s *ResourceService) canAccessOrder(order *domain.ResourceOrder, actorUserID *int64, accessToken string) bool {
	if actorUserID != nil && order.UserID != nil && *actorUserID == *order.UserID {
		return true
	}
	if accessToken != "" && hashToken(accessToken) == order.AccessTokenHash {
		return true
	}
	return false
}

func canManageResource(res *domain.AcademicResource, actor ActorContext) error {
	if actor.Role == domain.RoleAdmin {
		return nil
	}
	if actor.Role == domain.RoleTeacher && res.UploadedBy == actor.UserID {
		return nil
	}
	return domain.ErrForbidden
}

func providerRegistryKey(p domain.ResourcePaymentProvider) string {
	switch p {
	case domain.ProviderAirtelMoney:
		return "airtel"
	default:
		return "mtn"
	}
}

func mapProviderStatus(raw string) domain.ResourceOrderStatus {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "successful", "success", "paid", "completed":
		return domain.ResourceOrderPaid
	case "cancelled", "canceled":
		return domain.ResourceOrderCancelled
	case "expired":
		return domain.ResourceOrderExpired
	case "failed", "rejected", "error":
		return domain.ResourceOrderFailed
	default:
		return domain.ResourceOrderPending
	}
}

func generateAccessToken() (raw string, hashed string, err error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}