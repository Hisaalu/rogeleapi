package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Hisaalu/rogele/internal/httputil"
	"github.com/Hisaalu/rogele/internal/service"
)

type WebhookHandler struct {
	svc           *service.PaymentService
	webhookSecret string
	log           *slog.Logger
}

func NewWebhookHandler(svc *service.PaymentService, webhookSecret string, log *slog.Logger) *WebhookHandler {
	return &WebhookHandler{
		svc:           svc,
		webhookSecret: webhookSecret,
		log:           log,
	}
}

func (h *WebhookHandler) MTN(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, "mtn")
}

func (h *WebhookHandler) Airtel(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, "airtel")
}

func (h *WebhookHandler) OBPay(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "READ_ERROR", "could not read body")
		return
	}

	if h.webhookSecret != "" {
		sigHeader := strings.TrimSpace(r.Header.Get("X-ObPay-Signature"))
		sigHex := strings.TrimPrefix(strings.ToLower(sigHeader), "sha256=")

		gotBytes, err := hex.DecodeString(sigHex)
		if err != nil || len(gotBytes) == 0 {
			httputil.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "invalid webhook signature")
			return
		}

		mac := hmac.New(sha256.New, []byte(h.webhookSecret))
		_, _ = mac.Write(body)
		expectedBytes := mac.Sum(nil)

		if !hmac.Equal(gotBytes, expectedBytes) {
			httputil.Error(w, http.StatusUnauthorized, "INVALID_SIGNATURE", "signature mismatch")
			return
		}
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	if eventName, _ := payload["event"].(string); eventName == "test.ping" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	h.log.Info("obpay webhook received", "payload", payload)

	if err := h.svc.HandleWebhook(r.Context(), "obpay", payload); err != nil {
		h.log.Error("obpay webhook handling failed", "error", err)
		httputil.DomainError(w, err, h.log)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *WebhookHandler) handle(w http.ResponseWriter, r *http.Request, provider string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httputil.Error(w, http.StatusBadRequest, "READ_ERROR", "could not read body")
		return
	}

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		httputil.Error(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}

	h.log.Info("payment webhook received", "provider", provider, "payload", payload)

	if err := h.svc.HandleWebhook(r.Context(), provider, payload); err != nil {
		h.log.Error("webhook handling failed", "provider", provider, "error", err)
		httputil.DomainError(w, err, h.log)
		return
	}

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}