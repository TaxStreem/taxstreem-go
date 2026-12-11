package taxstreem

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"time"
)

// Response is the API's answer as sent: "status", "data" and, for some calls, more.
type Response map[string]any

// Data is the answer's "data" field, or nil.
func (r Response) Data() any { return r["data"] }

// Query holds query parameters for a GET. Values are sent as text; nil values are left out.
type Query map[string]any

// FieldError is one field the API refused.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// APIError is an error answer from the API, or a call that could not be completed (Status 0).
type APIError struct {
	Status  int
	Message string
	// Code is a machine-readable code when the API gives one, e.g. DAILY_CAP_EXCEEDED.
	Code   string
	Errors []FieldError
	// Body is the answer as sent.
	Body []byte
}

func (e *APIError) Error() string {
	if e.Status == 0 {
		return "taxstreem: " + e.Message
	}
	return fmt.Sprintf("taxstreem: %d %s", e.Status, e.Message)
}

// RequestOption changes one call.
type RequestOption func(*requestConfig)

type requestConfig struct {
	idempotencyKey string
	query          Query
}

// WithIdempotencyKey sends your Idempotency-Key where the endpoint takes one. Reuse it only to retry the same call.
// Without it the SDK makes a new key for the call and keeps it across its own retries.
func WithIdempotencyKey(key string) RequestOption { return func(r *requestConfig) { r.idempotencyKey = key } }

// WithQuery adds query parameters to any call.
func WithQuery(q Query) RequestOption {
	return func(r *requestConfig) {
		if r.query == nil {
			r.query = Query{}
		}
		for k, v := range q {
			r.query[k] = v
		}
	}
}

type call struct {
	method      string
	path        string
	query       Query
	body        any
	idempotency string // none, optional, required
	retrySafe   bool
}

var retryStatuses = map[int]bool{429: true, 500: true, 502: true, 503: true, 504: true}

func (c *Client) do(ctx context.Context, k call, opts []RequestOption) (Response, error) {
	if c.apiKey == "" {
		return nil, &APIError{Message: "an API key is needed (txsm_test_... or txsm_live_...)"}
	}
	rc := requestConfig{}
	for _, o := range opts {
		o(&rc)
	}
	values := url.Values{}
	for _, q := range []Query{k.query, rc.query} {
		for name, v := range q {
			if v != nil {
				values.Set(name, fmt.Sprint(v))
			}
		}
	}
	target := c.baseURL + k.path
	if len(values) > 0 {
		target += "?" + values.Encode()
	}
	var payload []byte
	if k.body != nil {
		var err error
		if payload, err = json.Marshal(k.body); err != nil {
			return nil, fmt.Errorf("taxstreem: the body could not be sent as JSON: %w", err)
		}
	}
	idem := ""
	if k.idempotency != "none" {
		idem = rc.idempotencyKey
		if idem == "" {
			idem = newKey()
		}
	}
	attempts := 1
	if k.retrySafe {
		attempts += c.maxRetries
	}

	var last *APIError
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			if err := sleep(ctx, c.backoff(attempt)); err != nil {
				return nil, &APIError{Message: "the call was cancelled"}
			}
		}
		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, k.method, target, body)
		if err != nil {
			return nil, fmt.Errorf("taxstreem: %w", err)
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("x-api-key", c.apiKey)
		req.Header.Set("User-Agent", "taxstreem-go/"+Version)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if idem != "" {
			req.Header.Set("Idempotency-Key", idem)
		}
		res, err := c.httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, &APIError{Message: "the call was cancelled"}
			}
			last = &APIError{Message: "could not reach TaxStreem: " + err.Error()}
			continue
		}
		raw, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			out := Response{}
			if len(bytes.TrimSpace(raw)) > 0 {
				if err := json.Unmarshal(raw, &out); err != nil {
					return nil, &APIError{Status: res.StatusCode, Message: "the answer was not JSON", Body: raw}
				}
			}
			return out, nil
		}
		last = apiError(res.StatusCode, raw)
		if !retryStatuses[res.StatusCode] || last.Code == "DAILY_CAP_EXCEEDED" {
			return nil, last
		}
	}
	if last == nil {
		last = &APIError{Message: "the call failed"}
	}
	return nil, last
}

func apiError(status int, raw []byte) *APIError {
	e := &APIError{Status: status, Message: fmt.Sprintf("TaxStreem answered %d", status), Body: raw}
	var b struct {
		Message string       `json:"message"`
		Code    string       `json:"code"`
		Errors  []FieldError `json:"errors"`
	}
	if json.Unmarshal(raw, &b) == nil {
		if b.Message != "" {
			e.Message = b.Message
		}
		e.Code, e.Errors = b.Code, b.Errors
	}
	return e
}

// AsAPIError reports whether err is an *APIError and returns it.
func AsAPIError(err error) (*APIError, bool) {
	var e *APIError
	ok := errors.As(err, &e)
	return e, ok
}

// backoff is full jitter: a random wait up to 0.5 s, 1 s, 2 s... capped at 8 s.
func (c *Client) backoff(attempt int) time.Duration {
	limit := c.baseDelay << (attempt - 1)
	if limit > 8*time.Second {
		limit = 8 * time.Second
	}
	if limit <= 0 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(limit)))
	if err != nil {
		return limit / 2
	}
	return time.Duration(n.Int64())
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
