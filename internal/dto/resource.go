package dto

import (
	"time"

	"github.com/Hisaalu/rogele/internal/domain"
)

type AcademicTermResponse struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	SortOrder int       `json:"sort_order"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateTermRequest struct {
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
	IsActive  *bool  `json:"is_active,omitempty"`
}

type UpdateTermRequest struct {
	Name      *string `json:"name,omitempty"`
	SortOrder *int    `json:"sort_order,omitempty"`
	IsActive  *bool   `json:"is_active,omitempty"`
}

type ResourceCategoryResponse struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	PriceUGX  int    `json:"price_ugx"`
	SortOrder int    `json:"sort_order"`
	IsActive  bool   `json:"is_active"`
}

type UpdateCategoryPriceRequest struct {
	PriceUGX int `json:"price_ugx"`
}

type AcademicResourceResponse struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	Description   *string    `json:"description,omitempty"`
	CategoryID    int64      `json:"category_id"`
	CategorySlug  string     `json:"category_slug"`
	CategoryName  string     `json:"category_name"`
	PriceUGX      int        `json:"price_ugx"`
	ClassID       int64      `json:"class_id"`
	ClassName     string     `json:"class_name"`
	TermID        int64      `json:"term_id"`
	TermName      string     `json:"term_name"`
	SubjectID     int64      `json:"subject_id"`
	SubjectName   string     `json:"subject_name"`
	UploadedBy    int64      `json:"uploaded_by"`
	UploaderName  *string    `json:"uploader_name,omitempty"`
	FileName      string     `json:"file_name"`
	FileMIME      string     `json:"file_mime"`
	FileSizeBytes int64      `json:"file_size_bytes"`
	HasPreview    bool       `json:"has_preview"`
	IsPublished   bool       `json:"is_published"`
	DownloadCount int        `json:"download_count,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

type CategoryGroupResponse struct {
	CategoryID   int64                        `json:"category_id"`
	CategorySlug string                       `json:"category_slug"`
	CategoryName string                       `json:"category_name"`
	PriceUGX     int                          `json:"price_ugx"`
	SortOrder    int                          `json:"sort_order"`
	Resources    []AcademicResourceResponse `json:"resources"`
}

type UpdateResourceRequest struct {
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
	CategoryID  *int64  `json:"category_id,omitempty"`
	ClassID     *int64  `json:"class_id,omitempty"`
	TermID      *int64  `json:"term_id,omitempty"`
	SubjectID   *int64  `json:"subject_id,omitempty"`
	IsPublished *bool   `json:"is_published,omitempty"`
}

type PublishResourceRequest struct {
	Published bool `json:"published"`
}

type BulkUploadItemMeta struct {
	FileIndex   int     `json:"file_index"`
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
	CategoryID  int64   `json:"category_id"`
	ClassID     int64   `json:"class_id"`
	TermID      int64   `json:"term_id"`
	SubjectID   int64   `json:"subject_id"`
	IsPublished *bool   `json:"is_published,omitempty"`
}

type CheckoutRequest struct {
	ResourceIDs []int64 `json:"resource_ids"`
	Provider    string  `json:"provider"`
	Phone       string  `json:"phone"`
	GuestName   *string `json:"guest_name,omitempty"`
	GuestEmail  *string `json:"guest_email,omitempty"`
}

type OrderItemResponse struct {
	ResourceID   int64  `json:"resource_id"`
	Title        string `json:"title"`
	FileName     string `json:"file_name"`
	FileMIME     string `json:"file_mime"`
	CategoryName string `json:"category_name"`
	ClassName    string `json:"class_name"`
	TermName     string `json:"term_name"`
	SubjectName  string `json:"subject_name"`
	UnitPriceUGX int    `json:"unit_price_ugx"`
	DownloadURL  string `json:"download_url,omitempty"`
}

type OrderStatusResponse struct {
	OrderRef    string              `json:"order_ref"`
	Provider    string              `json:"provider"`
	Status      string              `json:"status"`
	TotalUGX    int                 `json:"total_ugx"`
	AccessToken string              `json:"access_token,omitempty"`
	PaidAt      *time.Time          `json:"paid_at,omitempty"`
	ExpiresAt   time.Time           `json:"expires_at"`
	Items       []OrderItemResponse `json:"items"`
}

func ResourceFromView(v *domain.AcademicResourceView) AcademicResourceResponse {
	return AcademicResourceResponse{
		ID:            v.ID,
		Title:         v.Title,
		Description:   v.Description,
		CategoryID:    v.CategoryID,
		CategorySlug:  v.CategorySlug,
		CategoryName:  v.CategoryName,
		PriceUGX:      v.PriceUGX,
		ClassID:       v.ClassID,
		ClassName:     v.ClassName,
		TermID:        v.TermID,
		TermName:      v.TermName,
		SubjectID:     v.SubjectID,
		SubjectName:   v.SubjectName,
		UploadedBy:    v.UploadedBy,
		UploaderName:  v.UploaderName,
		FileName:      v.FileName,
		FileMIME:      v.FileMIME,
		FileSizeBytes: v.FileSizeBytes,
		HasPreview:    v.HasPreview,
		IsPublished:   v.IsPublished,
		DownloadCount: v.DownloadCount,
		CreatedAt:     v.CreatedAt,
		UpdatedAt:     v.UpdatedAt,
	}
}