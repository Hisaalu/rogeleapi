package domain

import "time"

type ResourceCategorySlug string

const (
	ResourceCategorySchemes     ResourceCategorySlug = "schemes"
	ResourceCategoryLessonNotes ResourceCategorySlug = "lesson_notes"
	ResourceCategoryOthers      ResourceCategorySlug = "others"
)

type ResourceOrderStatus string

const (
	ResourceOrderPending   ResourceOrderStatus = "pending"
	ResourceOrderPaid      ResourceOrderStatus = "paid"
	ResourceOrderFailed    ResourceOrderStatus = "failed"
	ResourceOrderCancelled ResourceOrderStatus = "cancelled"
	ResourceOrderExpired   ResourceOrderStatus = "expired"
)

type ResourcePaymentProvider string

const (
	ProviderMTNMoMo     ResourcePaymentProvider = "mtn_momo"
	ProviderAirtelMoney ResourcePaymentProvider = "airtel_money"
)

func (p ResourcePaymentProvider) IsValid() bool {
	return p == ProviderMTNMoMo || p == ProviderAirtelMoney
}

type AcademicTerm struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	SortOrder int        `json:"sort_order"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

type ResourceCategory struct {
	ID        int64      `json:"id"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	PriceUGX  int        `json:"price_ugx"`
	SortOrder int        `json:"sort_order"`
	IsActive  bool       `json:"is_active"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

type AcademicResource struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	Description   *string    `json:"description,omitempty"`
	CategoryID    int64      `json:"category_id"`
	ClassID       int64      `json:"class_id"`
	TermID        int64      `json:"term_id"`
	SubjectID     int64      `json:"subject_id"`
	UploadedBy    int64      `json:"uploaded_by"`
	FileKey       string     `json:"-"`
	FileName      string     `json:"file_name"`
	FileMIME      string     `json:"file_mime"`
	FileSizeBytes int64      `json:"file_size_bytes"`
	PreviewKey    *string    `json:"-"`
	IsPublished   bool       `json:"is_published"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

type AcademicResourceView struct {
	AcademicResource
	CategorySlug  string  `json:"category_slug"`
	CategoryName  string  `json:"category_name"`
	PriceUGX      int     `json:"price_ugx"`
	ClassName     string  `json:"class_name"`
	TermName      string  `json:"term_name"`
	SubjectName   string  `json:"subject_name"`
	UploaderName  *string `json:"uploader_name,omitempty"`
	HasPreview    bool    `json:"has_preview"`
	DownloadCount int     `json:"download_count,omitempty"`
}

type ResourceOrder struct {
	ID              int64                   `json:"id"`
	OrderRef        string                  `json:"order_ref"`
	UserID          *int64                  `json:"user_id,omitempty"`
	GuestName       *string                 `json:"guest_name,omitempty"`
	GuestEmail      *string                 `json:"guest_email,omitempty"`
	GuestPhone      string                  `json:"guest_phone"`
	AccessTokenHash string                  `json:"-"`
	Provider        ResourcePaymentProvider `json:"provider"`
	ProviderRef     *string                 `json:"provider_ref,omitempty"`
	TotalUGX        int                     `json:"total_ugx"`
	Status          ResourceOrderStatus     `json:"status"`
	PaidAt          *time.Time              `json:"paid_at,omitempty"`
	ExpiresAt       time.Time               `json:"expires_at"`
	CreatedAt       time.Time               `json:"created_at"`
	UpdatedAt       *time.Time              `json:"updated_at,omitempty"`
}

type ResourceOrderItem struct {
	ID           int64     `json:"id"`
	OrderID      int64     `json:"order_id"`
	ResourceID   int64     `json:"resource_id"`
	UnitPriceUGX int       `json:"unit_price_ugx"`
	CreatedAt    time.Time `json:"created_at"`
}

type ResourceOrderItemView struct {
	ResourceID   int64  `json:"resource_id"`
	Title        string `json:"title"`
	FileName     string `json:"file_name"`
	FileMIME     string `json:"file_mime"`
	CategoryName string `json:"category_name"`
	ClassName    string `json:"class_name"`
	TermName     string `json:"term_name"`
	SubjectName  string `json:"subject_name"`
	UnitPriceUGX int    `json:"unit_price_ugx"`
}

type ResourceDownloadLog struct {
	ID           int64     `json:"id"`
	OrderID      int64     `json:"order_id"`
	ResourceID   int64     `json:"resource_id"`
	UserID       *int64    `json:"user_id,omitempty"`
	DownloadedAt time.Time `json:"downloaded_at"`
}