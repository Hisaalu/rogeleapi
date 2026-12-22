package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Hisaalu/rogele/internal/dberr"
	"github.com/Hisaalu/rogele/internal/domain"
	"github.com/Hisaalu/rogele/internal/repository"
)

type ResourceRepo struct {
	db *sql.DB
}

func NewResourceRepo(db *sql.DB) *ResourceRepo {
	return &ResourceRepo{db: db}
}

func (r *ResourceRepo) ListTerms(ctx context.Context, activeOnly bool) ([]*domain.AcademicTerm, error) {
	query := `SELECT id, name, sort_order, is_active, created_at, updated_at FROM academic_terms`
	if activeOnly {
		query += ` WHERE is_active = TRUE`
	}
	query += ` ORDER BY sort_order ASC, id ASC`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list terms: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.AcademicTerm, 0, 4)
	for rows.Next() {
		var (
			t         domain.AcademicTerm
			updatedAt sql.NullTime
		)
		if err := rows.Scan(&t.ID, &t.Name, &t.SortOrder, &t.IsActive, &t.CreatedAt, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			t.UpdatedAt = &updatedAt.Time
		}
		out = append(out, &t)
	}
	return out, rows.Err()
}

func (r *ResourceRepo) CreateTerm(ctx context.Context, t *domain.AcademicTerm) (*domain.AcademicTerm, error) {
	query := `
		INSERT INTO academic_terms (name, sort_order, is_active)
		VALUES ($1, $2, $3)
		RETURNING id, name, sort_order, is_active, created_at, updated_at
	`
	var (
		out       domain.AcademicTerm
		updatedAt sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, query, t.Name, t.SortOrder, t.IsActive).Scan(
		&out.ID, &out.Name, &out.SortOrder, &out.IsActive, &out.CreatedAt, &updatedAt,
	)
	if err != nil {
		return nil, dberr.Translate(err)
	}
	if updatedAt.Valid {
		out.UpdatedAt = &updatedAt.Time
	}
	return &out, nil
}

func (r *ResourceRepo) UpdateTerm(ctx context.Context, t *domain.AcademicTerm) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE academic_terms
		SET name = $1, sort_order = $2, is_active = $3, updated_at = CURRENT_TIMESTAMP
		WHERE id = $4
	`, t.Name, t.SortOrder, t.IsActive, t.ID)
	if err != nil {
		return dberr.Translate(fmt.Errorf("update term: %w", err))
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) ListCategories(ctx context.Context, activeOnly bool) ([]*domain.ResourceCategory, error) {
	query := `SELECT id, slug, name, price_ugx, sort_order, is_active, created_at, updated_at FROM resource_categories`
	if activeOnly {
		query += ` WHERE is_active = TRUE`
	}
	query += ` ORDER BY sort_order ASC, id ASC`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list resource categories: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.ResourceCategory, 0, 3)
	for rows.Next() {
		var (
			c         domain.ResourceCategory
			updatedAt sql.NullTime
		)
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.PriceUGX, &c.SortOrder, &c.IsActive, &c.CreatedAt, &updatedAt); err != nil {
			return nil, err
		}
		if updatedAt.Valid {
			c.UpdatedAt = &updatedAt.Time
		}
		out = append(out, &c)
	}
	return out, rows.Err()
}

func (r *ResourceRepo) UpdateCategoryPrice(ctx context.Context, id int64, priceUGX int) (*domain.ResourceCategory, error) {
	query := `
		UPDATE resource_categories
		SET price_ugx = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
		RETURNING id, slug, name, price_ugx, sort_order, is_active, created_at, updated_at
	`
	var (
		c         domain.ResourceCategory
		updatedAt sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, query, priceUGX, id).Scan(
		&c.ID, &c.Slug, &c.Name, &c.PriceUGX, &c.SortOrder, &c.IsActive, &c.CreatedAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, dberr.Translate(err)
	}
	if updatedAt.Valid {
		c.UpdatedAt = &updatedAt.Time
	}
	return &c, nil
}

const resourceColumns = `
	id, title, description, category_id, class_id, term_id, subject_id,
	uploaded_by, file_key, file_name, file_mime, file_size_bytes,
	preview_key, is_published, created_at, updated_at
`

func (r *ResourceRepo) Create(ctx context.Context, res *domain.AcademicResource) (*domain.AcademicResource, error) {
	query := `
		INSERT INTO academic_resources (
			title, description, category_id, class_id, term_id, subject_id,
			uploaded_by, file_key, file_name, file_mime, file_size_bytes,
			preview_key, is_published
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING ` + resourceColumns

	row := r.db.QueryRowContext(ctx, query,
		res.Title, res.Description, res.CategoryID, res.ClassID, res.TermID, res.SubjectID,
		res.UploadedBy, res.FileKey, res.FileName, res.FileMIME, res.FileSizeBytes,
		res.PreviewKey, res.IsPublished,
	)
	out, err := scanResource(row)
	if err != nil {
		return nil, dberr.Translate(err)
	}
	return out, nil
}

func (r *ResourceRepo) GetByID(ctx context.Context, id int64) (*domain.AcademicResource, error) {
	query := `SELECT ` + resourceColumns + ` FROM academic_resources WHERE id = $1`
	return scanResource(r.db.QueryRowContext(ctx, query, id))
}

func (r *ResourceRepo) GetViewByID(ctx context.Context, id int64) (*domain.AcademicResourceView, error) {
	query := `
		SELECT
			ar.id, ar.title, ar.description, ar.category_id, ar.class_id, ar.term_id, ar.subject_id,
			ar.uploaded_by, ar.file_key, ar.file_name, ar.file_mime, ar.file_size_bytes,
			ar.preview_key, ar.is_published, ar.created_at, ar.updated_at,
			rc.slug, rc.name, rc.price_ugx,
			c.name, t.name, s.name,
			NULLIF(TRIM(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')), '') AS uploader_name,
			(SELECT COUNT(*) FROM resource_downloads rd WHERE rd.resource_id = ar.id) AS download_count
		FROM academic_resources ar
		JOIN resource_categories rc ON rc.id = ar.category_id
		JOIN classes c ON c.id = ar.class_id
		JOIN academic_terms t ON t.id = ar.term_id
		JOIN subjects s ON s.id = ar.subject_id
		JOIN users u ON u.id = ar.uploaded_by
		WHERE ar.id = $1
	`
	v, err := scanResourceView(r.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return v, err
}

func (r *ResourceRepo) Update(ctx context.Context, res *domain.AcademicResource) error {
	dbRes, err := r.db.ExecContext(ctx, `
		UPDATE academic_resources
		SET title = $1,
		    description = $2,
		    category_id = $3,
		    class_id = $4,
		    term_id = $5,
		    subject_id = $6,
		    is_published = $7,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $8
	`, res.Title, res.Description, res.CategoryID, res.ClassID, res.TermID, res.SubjectID, res.IsPublished, res.ID)
	if err != nil {
		return dberr.Translate(fmt.Errorf("update resource: %w", err))
	}
	n, _ := dbRes.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) ReplaceFile(
	ctx context.Context,
	id int64,
	fileKey, fileName, fileMIME string,
	fileSize int64,
	previewKey *string,
) error {
	dbRes, err := r.db.ExecContext(ctx, `
		UPDATE academic_resources
		SET file_key = $1,
		    file_name = $2,
		    file_mime = $3,
		    file_size_bytes = $4,
		    preview_key = $5,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $6
	`, fileKey, fileName, fileMIME, fileSize, previewKey, id)
	if err != nil {
		return dberr.Translate(fmt.Errorf("replace resource file: %w", err))
	}
	n, _ := dbRes.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) SetPublished(ctx context.Context, id int64, published bool) error {
	dbRes, err := r.db.ExecContext(ctx, `
		UPDATE academic_resources
		SET is_published = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2
	`, published, id)
	if err != nil {
		return dberr.Translate(fmt.Errorf("publish resource: %w", err))
	}
	n, _ := dbRes.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) Delete(ctx context.Context, id int64) error {
	dbRes, err := r.db.ExecContext(ctx, `DELETE FROM academic_resources WHERE id = $1`, id)
	if err != nil {
		return dberr.Translate(fmt.Errorf("delete resource: %w", err))
	}
	n, _ := dbRes.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) ListViews(ctx context.Context, f repository.ResourceFilter) ([]*domain.AcademicResourceView, int, error) {
	where, args := buildResourceWhere(f)
	i := len(args) + 1

	query := `
		SELECT
			ar.id, ar.title, ar.description, ar.category_id, ar.class_id, ar.term_id, ar.subject_id,
			ar.uploaded_by, ar.file_key, ar.file_name, ar.file_mime, ar.file_size_bytes,
			ar.preview_key, ar.is_published, ar.created_at, ar.updated_at,
			rc.slug, rc.name, rc.price_ugx,
			c.name, t.name, s.name,
			NULLIF(TRIM(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')), '') AS uploader_name,
			(SELECT COUNT(*) FROM resource_downloads rd WHERE rd.resource_id = ar.id) AS download_count,
			COUNT(*) OVER() AS total_count
		FROM academic_resources ar
		JOIN resource_categories rc ON rc.id = ar.category_id
		JOIN classes c ON c.id = ar.class_id
		JOIN academic_terms t ON t.id = ar.term_id
		JOIN subjects s ON s.id = ar.subject_id
		JOIN users u ON u.id = ar.uploaded_by
	`
	if where != "" {
		query += " WHERE " + where
	}
	query += " ORDER BY rc.sort_order ASC, ar.created_at DESC"

	if f.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", i)
		args = append(args, f.Limit)
		i++
	}
	if f.Offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", i)
		args = append(args, f.Offset)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list resources: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.AcademicResourceView, 0, 16)
	total := 0
	for rows.Next() {
		v, t, err := scanResourceViewWithTotal(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, v)
		total = t
	}
	return out, total, rows.Err()
}

func (r *ResourceRepo) ListPublishedCatalog(ctx context.Context) ([]*domain.AcademicResourceView, error) {
	const query = `
		SELECT
			ar.id, ar.title, ar.description, ar.category_id, ar.class_id, ar.term_id, ar.subject_id,
			ar.uploaded_by, ar.file_key, ar.file_name, ar.file_mime, ar.file_size_bytes,
			ar.preview_key, ar.is_published, ar.created_at, ar.updated_at,
			rc.slug, rc.name, rc.price_ugx,
			c.name, t.name, s.name,
			NULLIF(TRIM(COALESCE(u.first_name, '') || ' ' || COALESCE(u.last_name, '')), '') AS uploader_name,
			0 AS download_count
		FROM academic_resources ar
		JOIN resource_categories rc ON rc.id = ar.category_id AND rc.is_active = TRUE
		JOIN classes c ON c.id = ar.class_id AND c.is_active = TRUE
		JOIN academic_terms t ON t.id = ar.term_id AND t.is_active = TRUE
		JOIN subjects s ON s.id = ar.subject_id
		JOIN users u ON u.id = ar.uploaded_by
		WHERE ar.is_published = TRUE
		ORDER BY c.name ASC, t.sort_order ASC, rc.sort_order ASC, ar.created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list published catalog: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.AcademicResourceView, 0, 64)
	for rows.Next() {
		var (
			v            domain.AcademicResourceView
			description  sql.NullString
			previewKey   sql.NullString
			uploaderName sql.NullString
			updatedAt    sql.NullTime
		)
		if err := rows.Scan(
			&v.ID, &v.Title, &description, &v.CategoryID, &v.ClassID, &v.TermID, &v.SubjectID,
			&v.UploadedBy, &v.FileKey, &v.FileName, &v.FileMIME, &v.FileSizeBytes,
			&previewKey, &v.IsPublished, &v.CreatedAt, &updatedAt,
			&v.CategorySlug, &v.CategoryName, &v.PriceUGX,
			&v.ClassName, &v.TermName, &v.SubjectName,
			&uploaderName, &v.DownloadCount,
		); err != nil {
			return nil, err
		}
		if description.Valid {
			v.Description = &description.String
		}
		if previewKey.Valid && previewKey.String != "" {
			v.PreviewKey = &previewKey.String
			v.HasPreview = true
		}
		if uploaderName.Valid {
			v.UploaderName = &uploaderName.String
		}
		if updatedAt.Valid {
			v.UpdatedAt = &updatedAt.Time
		}
		out = append(out, &v)
	}
	return out, rows.Err()
}

func (r *ResourceRepo) CreateOrder(
	ctx context.Context,
	order *domain.ResourceOrder,
	items []domain.ResourceOrderItem,
) (*domain.ResourceOrder, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var (
		out         domain.ResourceOrder
		userID      sql.NullInt64
		guestName   sql.NullString
		guestEmail  sql.NullString
		providerRef sql.NullString
		paidAt      sql.NullTime
		updatedAt   sql.NullTime
	)

	err = tx.QueryRowContext(ctx, `
		INSERT INTO resource_orders (
			order_ref, user_id, guest_name, guest_email, guest_phone,
			access_token_hash, provider, provider_ref, total_ugx, status, expires_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, order_ref, user_id, guest_name, guest_email, guest_phone,
		          access_token_hash, provider, provider_ref, total_ugx, status,
		          paid_at, expires_at, created_at, updated_at
	`,
		order.OrderRef, order.UserID, order.GuestName, order.GuestEmail, order.GuestPhone,
		order.AccessTokenHash, order.Provider, order.ProviderRef, order.TotalUGX, order.Status, order.ExpiresAt,
	).Scan(
		&out.ID, &out.OrderRef, &userID, &guestName, &guestEmail, &out.GuestPhone,
		&out.AccessTokenHash, &out.Provider, &providerRef, &out.TotalUGX, &out.Status,
		&paidAt, &out.ExpiresAt, &out.CreatedAt, &updatedAt,
	)
	if err != nil {
		return nil, dberr.Translate(err)
	}
	if userID.Valid {
		out.UserID = &userID.Int64
	}
	if guestName.Valid {
		out.GuestName = &guestName.String
	}
	if guestEmail.Valid {
		out.GuestEmail = &guestEmail.String
	}
	if providerRef.Valid {
		out.ProviderRef = &providerRef.String
	}
	if paidAt.Valid {
		out.PaidAt = &paidAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = &updatedAt.Time
	}

	for _, item := range items {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO resource_order_items (order_id, resource_id, unit_price_ugx)
			VALUES ($1, $2, $3)
		`, out.ID, item.ResourceID, item.UnitPriceUGX)
		if err != nil {
			return nil, dberr.Translate(err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *ResourceRepo) GetOrderByRef(ctx context.Context, orderRef string) (*domain.ResourceOrder, error) {
	var (
		out         domain.ResourceOrder
		userID      sql.NullInt64
		guestName   sql.NullString
		guestEmail  sql.NullString
		providerRef sql.NullString
		paidAt      sql.NullTime
		updatedAt   sql.NullTime
	)
	err := r.db.QueryRowContext(ctx, `
		SELECT id, order_ref, user_id, guest_name, guest_email, guest_phone,
		       access_token_hash, provider, provider_ref, total_ugx, status,
		       paid_at, expires_at, created_at, updated_at
		FROM resource_orders
		WHERE order_ref = $1
	`, orderRef).Scan(
		&out.ID, &out.OrderRef, &userID, &guestName, &guestEmail, &out.GuestPhone,
		&out.AccessTokenHash, &out.Provider, &providerRef, &out.TotalUGX, &out.Status,
		&paidAt, &out.ExpiresAt, &out.CreatedAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	if userID.Valid {
		out.UserID = &userID.Int64
	}
	if guestName.Valid {
		out.GuestName = &guestName.String
	}
	if guestEmail.Valid {
		out.GuestEmail = &guestEmail.String
	}
	if providerRef.Valid {
		out.ProviderRef = &providerRef.String
	}
	if paidAt.Valid {
		out.PaidAt = &paidAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = &updatedAt.Time
	}
	return &out, nil
}

func (r *ResourceRepo) UpdateOrderStatus(
	ctx context.Context,
	id int64,
	status domain.ResourceOrderStatus,
	providerRef *string,
	paidAt *time.Time,
) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE resource_orders
		SET status = $1,
		    provider_ref = COALESCE($2, provider_ref),
		    paid_at = COALESCE($3, paid_at),
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $4
	`, status, providerRef, paidAt, id)
	if err != nil {
		return dberr.Translate(fmt.Errorf("update order status: %w", err))
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ResourceRepo) ListOrderItems(ctx context.Context, orderID int64) ([]*domain.ResourceOrderItemView, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			ar.id, ar.title, ar.file_name, ar.file_mime,
			rc.name, c.name, t.name, s.name, roi.unit_price_ugx
		FROM resource_order_items roi
		JOIN academic_resources ar ON ar.id = roi.resource_id
		JOIN resource_categories rc ON rc.id = ar.category_id
		JOIN classes c ON c.id = ar.class_id
		JOIN academic_terms t ON t.id = ar.term_id
		JOIN subjects s ON s.id = ar.subject_id
		WHERE roi.order_id = $1
		ORDER BY rc.sort_order ASC, ar.title ASC
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.ResourceOrderItemView, 0)
	for rows.Next() {
		var item domain.ResourceOrderItemView
		if err := rows.Scan(
			&item.ResourceID, &item.Title, &item.FileName, &item.FileMIME,
			&item.CategoryName, &item.ClassName, &item.TermName, &item.SubjectName, &item.UnitPriceUGX,
		); err != nil {
			return nil, err
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}

func (r *ResourceRepo) OrderHasResource(ctx context.Context, orderID, resourceID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM resource_order_items
			WHERE order_id = $1 AND resource_id = $2
		)
	`, orderID, resourceID).Scan(&exists)
	return exists, err
}

func (r *ResourceRepo) ListOrdersByUser(ctx context.Context, userID int64) ([]*domain.ResourceOrder, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, order_ref, user_id, guest_name, guest_email, guest_phone,
		       access_token_hash, provider, provider_ref, total_ugx, status,
		       paid_at, expires_at, created_at, updated_at
		FROM resource_orders
		WHERE user_id = $1
		ORDER BY created_at DESC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders by user: %w", err)
	}
	defer rows.Close()

	out := make([]*domain.ResourceOrder, 0)
	for rows.Next() {
		var (
			o           domain.ResourceOrder
			uid         sql.NullInt64
			guestName   sql.NullString
			guestEmail  sql.NullString
			providerRef sql.NullString
			paidAt      sql.NullTime
			updatedAt   sql.NullTime
		)
		if err := rows.Scan(
			&o.ID, &o.OrderRef, &uid, &guestName, &guestEmail, &o.GuestPhone,
			&o.AccessTokenHash, &o.Provider, &providerRef, &o.TotalUGX, &o.Status,
			&paidAt, &o.ExpiresAt, &o.CreatedAt, &updatedAt,
		); err != nil {
			return nil, err
		}
		if uid.Valid {
			o.UserID = &uid.Int64
		}
		if guestName.Valid {
			o.GuestName = &guestName.String
		}
		if guestEmail.Valid {
			o.GuestEmail = &guestEmail.String
		}
		if providerRef.Valid {
			o.ProviderRef = &providerRef.String
		}
		if paidAt.Valid {
			o.PaidAt = &paidAt.Time
		}
		if updatedAt.Valid {
			o.UpdatedAt = &updatedAt.Time
		}
		out = append(out, &o)
	}
	return out, rows.Err()
}

func (r *ResourceRepo) LogDownload(ctx context.Context, log *domain.ResourceDownloadLog) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO resource_downloads (order_id, resource_id, user_id)
		VALUES ($1, $2, $3)
	`, log.OrderID, log.ResourceID, log.UserID)
	return dberr.Translate(err)
}

func buildResourceWhere(f repository.ResourceFilter) (string, []any) {
	var (
		where []string
		args  []any
	)
	i := 1
	if f.CategoryID != nil {
		where = append(where, fmt.Sprintf("ar.category_id = $%d", i))
		args = append(args, *f.CategoryID)
		i++
	}
	if f.ClassID != nil {
		where = append(where, fmt.Sprintf("ar.class_id = $%d", i))
		args = append(args, *f.ClassID)
		i++
	}
	if f.TermID != nil {
		where = append(where, fmt.Sprintf("ar.term_id = $%d", i))
		args = append(args, *f.TermID)
		i++
	}
	if f.SubjectID != nil {
		where = append(where, fmt.Sprintf("ar.subject_id = $%d", i))
		args = append(args, *f.SubjectID)
		i++
	}
	if f.UploadedBy != nil {
		where = append(where, fmt.Sprintf("ar.uploaded_by = $%d", i))
		args = append(args, *f.UploadedBy)
		i++
	}
	if f.IsPublished != nil {
		where = append(where, fmt.Sprintf("ar.is_published = $%d", i))
		args = append(args, *f.IsPublished)
		i++
	}
	if strings.TrimSpace(f.Search) != "" {
		where = append(where, fmt.Sprintf("(ar.title ILIKE $%d OR ar.description ILIKE $%d)", i, i))
		args = append(args, "%"+strings.TrimSpace(f.Search)+"%")
		i++
	}
	return joinAnd(where), args
}

func scanResource(row *sql.Row) (*domain.AcademicResource, error) {
	var (
		res         domain.AcademicResource
		description sql.NullString
		previewKey  sql.NullString
		updatedAt   sql.NullTime
	)
	err := row.Scan(
		&res.ID, &res.Title, &description, &res.CategoryID, &res.ClassID, &res.TermID, &res.SubjectID,
		&res.UploadedBy, &res.FileKey, &res.FileName, &res.FileMIME, &res.FileSizeBytes,
		&previewKey, &res.IsPublished, &res.CreatedAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}
	if description.Valid {
		res.Description = &description.String
	}
	if previewKey.Valid {
		res.PreviewKey = &previewKey.String
	}
	if updatedAt.Valid {
		res.UpdatedAt = &updatedAt.Time
	}
	return &res, nil
}

func scanResourceView(row *sql.Row) (*domain.AcademicResourceView, error) {
	var (
		v            domain.AcademicResourceView
		description  sql.NullString
		previewKey   sql.NullString
		uploaderName sql.NullString
		updatedAt    sql.NullTime
	)
	err := row.Scan(
		&v.ID, &v.Title, &description, &v.CategoryID, &v.ClassID, &v.TermID, &v.SubjectID,
		&v.UploadedBy, &v.FileKey, &v.FileName, &v.FileMIME, &v.FileSizeBytes,
		&previewKey, &v.IsPublished, &v.CreatedAt, &updatedAt,
		&v.CategorySlug, &v.CategoryName, &v.PriceUGX,
		&v.ClassName, &v.TermName, &v.SubjectName,
		&uploaderName, &v.DownloadCount,
	)
	if err != nil {
		return nil, err
	}
	if description.Valid {
		v.Description = &description.String
	}
	if previewKey.Valid && previewKey.String != "" {
		v.PreviewKey = &previewKey.String
		v.HasPreview = true
	}
	if uploaderName.Valid {
		v.UploaderName = &uploaderName.String
	}
	if updatedAt.Valid {
		v.UpdatedAt = &updatedAt.Time
	}
	return &v, nil
}

func scanResourceViewWithTotal(rows *sql.Rows) (*domain.AcademicResourceView, int, error) {
	var (
		v            domain.AcademicResourceView
		description  sql.NullString
		previewKey   sql.NullString
		uploaderName sql.NullString
		updatedAt    sql.NullTime
		total        int
	)
	err := rows.Scan(
		&v.ID, &v.Title, &description, &v.CategoryID, &v.ClassID, &v.TermID, &v.SubjectID,
		&v.UploadedBy, &v.FileKey, &v.FileName, &v.FileMIME, &v.FileSizeBytes,
		&previewKey, &v.IsPublished, &v.CreatedAt, &updatedAt,
		&v.CategorySlug, &v.CategoryName, &v.PriceUGX,
		&v.ClassName, &v.TermName, &v.SubjectName,
		&uploaderName, &v.DownloadCount, &total,
	)
	if err != nil {
		return nil, 0, err
	}
	if description.Valid {
		v.Description = &description.String
	}
	if previewKey.Valid && previewKey.String != "" {
		v.PreviewKey = &previewKey.String
		v.HasPreview = true
	}
	if uploaderName.Valid {
		v.UploaderName = &uploaderName.String
	}
	if updatedAt.Valid {
		v.UpdatedAt = &updatedAt.Time
	}
	return &v, total, nil
}

func (r *ResourceRepo) ListSubjects(ctx context.Context, classID *int64) ([]repository.SubjectOption, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if classID != nil {
		const query = `
			SELECT id, name, class_id
			FROM subjects
			WHERE class_id = $1
			ORDER BY name ASC, id ASC
		`
		rows, err = r.db.QueryContext(ctx, query, *classID)
	} else {
		const query = `
			SELECT id, name, class_id
			FROM subjects
			ORDER BY name ASC, id ASC
		`
		rows, err = r.db.QueryContext(ctx, query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]repository.SubjectOption, 0)
	for rows.Next() {
		var (
			item    repository.SubjectOption
			classID sql.NullInt64
		)
		if err := rows.Scan(&item.ID, &item.Name, &classID); err != nil {
			return nil, err
		}
		if classID.Valid {
			v := classID.Int64
			item.ClassID = &v
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

var _ repository.ResourceRepository = (*ResourceRepo)(nil)