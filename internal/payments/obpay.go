package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/Hisaalu/rogele/internal/config"
)

type OBPayProvider struct {
	cfg    config.OBPayConfig
	client *http.Client
}

func NewOBPayProvider(cfg config.OBPayConfig) *OBPayProvider {
	return &OBPayProvider{
		cfg: cfg,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (p *OBPayProvider) Name() string  { return "obpay" }
func (p *OBPayProvider) Enabled() bool { return p.cfg.Enabled() }

func (p *OBPayProvider) Initiate(ctx context.Context, req InitiateRequest) (*InitiateResult, error) {
	if !p.Enabled() {
		return nil, ErrProviderNotConfigured
	}

	currency := strings.TrimSpace(req.Currency)
	if currency == "" {
		currency = p.cfg.Currency
	}

	payload := map[string]any{
		"amount":         int64(math.Round(req.Amount)),
		"currency":       currency,
		"phone_number":   req.Phone,
		"customer_name":  "ROGELE Learner",
		"customer_email": "",
		"reference":      req.ExternalID,
	}
	if p.cfg.CallbackURL != "" {
		payload["callback_url"] = p.cfg.CallbackURL
	}

	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	endpoint := strings.TrimRight(p.cfg.BaseURL, "/") + "/collect"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.SecretKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: obpay collect %s %s", ErrProviderRejected, resp.Status, string(rawBytes))
	}

	var parsed map[string]any
	_ = json.Unmarshal(rawBytes, &parsed)

	providerRef := req.ExternalID
	status := "pending"
	if parsed != nil {
		if r := extractStringField(parsed, "reference", "transaction_id", "transactionId", "id"); r != "" {
			providerRef = r
		}
		if s := extractStringField(parsed, "status", "state"); s != "" {
			status = s
		}
	}

	rawMap := map[string]any{
		"provider":  "obpay",
		"reference": providerRef,
	}
	if parsed != nil {
		rawMap["response"] = parsed
	}

	return &InitiateResult{
		ProviderReference: providerRef,
		Status:            status,
		Raw:               rawMap,
	}, nil
}

func (p *OBPayProvider) Status(ctx context.Context, providerReference string) (*StatusResult, error) {
	if !p.Enabled() {
		return nil, ErrProviderNotConfigured
	}

	endpoint := fmt.Sprintf("%s/transactions/%s", strings.TrimRight(p.cfg.BaseURL, "/"), providerReference)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.cfg.SecretKey)
	httpReq.Header.Set("Accept", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	rawBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: obpay status %s %s", ErrProviderRejected, resp.Status, string(rawBytes))
	}

	var body map[string]any
	if err := json.Unmarshal(rawBytes, &body); err != nil {
		return nil, err
	}

	status := extractStringField(body, "status", "state", "transaction_status")
	reason := extractStringField(body, "reason", "failure_reason", "message")

	return &StatusResult{
		ProviderReference: providerReference,
		Status:            status,
		Reason:            reason,
		Raw:               body,
	}, nil
}

func extractStringField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if data, ok := m["data"].(map[string]any); ok {
		return extractStringField(data, keys...)
	}
	return ""
}

var _ Provider = (*OBPayProvider)(nil)