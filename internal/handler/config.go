package handler

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Hisaalu/rogele/internal/cache"
	"github.com/Hisaalu/rogele/internal/httputil"
)

const (
	configCacheTTL          = 5 * time.Minute
	classesCacheTTL         = 10 * time.Minute
	plansCacheTTL           = 5 * time.Minute
	configPublicCacheHeader = "public, max-age=300, stale-while-revalidate=600"
)

type PublicSettingsReader interface {
	ListPublicSettings(ctx context.Context) (map[string]string, error)
}

type publicClass struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type publicPlan struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Description  *string `json:"description,omitempty"`
	Price        float64 `json:"price"`
	DurationDays int     `json:"duration_days"`
	IsActive     bool    `json:"is_active"`
}

type ConfigHandler struct {
	repo         PublicSettingsReader
	db           *sql.DB
	log          *slog.Logger
	configCache  *cache.TTLCache[map[string]any]
	classesCache *cache.TTLCache[[]publicClass]
	plansCache   *cache.TTLCache[[]publicPlan]
}

func NewConfigHandler(repo PublicSettingsReader, db *sql.DB, log *slog.Logger) *ConfigHandler {
	return &ConfigHandler{
		repo:         repo,
		db:           db,
		log:          log,
		configCache:  cache.NewTTL[map[string]any](configCacheTTL),
		classesCache: cache.NewTTL[[]publicClass](classesCacheTTL),
		plansCache:   cache.NewTTL[[]publicPlan](plansCacheTTL),
	}
}

func (h *ConfigHandler) InvalidateConfig() {
	h.configCache.Clear()
}

func (h *ConfigHandler) InvalidateClasses() {
	h.classesCache.Clear()
}

func (h *ConfigHandler) InvalidatePlans() {
	h.plansCache.Clear()
}

func (h *ConfigHandler) PublicConfig(w http.ResponseWriter, r *http.Request) {
	if cached, ok := h.configCache.Get("public"); ok {
		w.Header().Set("Cache-Control", configPublicCacheHeader)
		httputil.JSON(w, http.StatusOK, cached)
		return
	}

	values, err := h.repo.ListPublicSettings(r.Context())
	if err != nil {
		httputil.DomainError(w, err, h.log)
		return
	}

	branding := map[string]string{
		"school_name":   values["branding.school_name"],
		"tagline":       values["branding.tagline"],
		"logo_url":      values["branding.logo_url"],
		"favicon_url":   values["branding.favicon_url"],
		"color_primary": values["branding.color_primary"],
		"color_accent":  values["branding.color_accent"],
		"support_email": values["branding.support_email"],
		"website_url":   values["branding.website_url"],
	}

	custom := make(map[string]string)
	for k, v := range values {
		if strings.HasPrefix(k, "branding.") {
			continue
		}
		lower := strings.ToLower(k)
		if strings.Contains(lower, "secret") ||
			strings.Contains(lower, "password") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "api_key") ||
			strings.Contains(lower, "apikey") {
			continue
		}
		custom[k] = v
	}

	payload := map[string]any{
		"branding": branding,
		"settings": custom,
	}
	h.configCache.Set("public", payload)

	w.Header().Set("Cache-Control", configPublicCacheHeader)
	httputil.JSON(w, http.StatusOK, payload)
}

func (h *ConfigHandler) PublicClasses(w http.ResponseWriter, r *http.Request) {
	if cached, ok := h.classesCache.Get("active"); ok {
		w.Header().Set("Cache-Control", configPublicCacheHeader)
		httputil.JSON(w, http.StatusOK, cached)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, name FROM classes
		WHERE is_active = true
		ORDER BY name ASC
	`)
	if err != nil {
		h.log.Error("query classes", "error", err)
		httputil.Error(w, http.StatusInternalServerError, "DB_ERROR", "could not fetch classes")
		return
	}
	defer rows.Close()

	classes := make([]publicClass, 0, 16)
	for rows.Next() {
		var c publicClass
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			h.log.Error("scan class", "error", err)
			httputil.Error(w, http.StatusInternalServerError, "SCAN_ERROR", "could not parse classes")
			return
		}
		classes = append(classes, c)
	}
	if err := rows.Err(); err != nil {
		h.log.Error("iterate classes", "error", err)
		httputil.Error(w, http.StatusInternalServerError, "DB_ERROR", "could not read classes")
		return
	}

	h.classesCache.Set("active", classes)
	w.Header().Set("Cache-Control", configPublicCacheHeader)
	httputil.JSON(w, http.StatusOK, classes)
}

func (h *ConfigHandler) PublicPlans(w http.ResponseWriter, r *http.Request) {
	if cached, ok := h.plansCache.Get("active"); ok {
		w.Header().Set("Cache-Control", configPublicCacheHeader)
		httputil.JSON(w, http.StatusOK, cached)
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id, name, description, price, duration_days, is_active
		FROM subscription_plans
		WHERE is_active = true
		ORDER BY price ASC
	`)
	if err != nil {
		h.log.Error("query plans", "error", err)
		httputil.Error(w, http.StatusInternalServerError, "DB_ERROR", "could not fetch plans")
		return
	}
	defer rows.Close()

	plans := make([]publicPlan, 0, 8)
	for rows.Next() {
		var p publicPlan
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.DurationDays, &p.IsActive); err != nil {
			h.log.Error("scan plan", "error", err)
			httputil.Error(w, http.StatusInternalServerError, "SCAN_ERROR", "could not parse plans")
			return
		}
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		h.log.Error("iterate plans", "error", err)
		httputil.Error(w, http.StatusInternalServerError, "DB_ERROR", "could not read plans")
		return
	}

	h.plansCache.Set("active", plans)
	w.Header().Set("Cache-Control", configPublicCacheHeader)
	httputil.JSON(w, http.StatusOK, plans)
}