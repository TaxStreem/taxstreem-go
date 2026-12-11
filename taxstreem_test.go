package taxstreem

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sync"
	"testing"
	"time"
)

type seen struct {
	Method, Path, RawQuery, Key, Idem, ContentType string
	Body                                           []byte
}

// server answers each request with the next of answers (the last one repeats) and records what it got.
func server(t *testing.T, answers ...[2]any) (*Client, *[]seen) {
	t.Helper()
	var mu sync.Mutex
	var got []seen
	i := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, seen{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("x-api-key"), r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type"), b})
		a := answers[min(i, len(answers)-1)]
		i++
		mu.Unlock()
		w.WriteHeader(a[0].(int))
		_ = json.NewEncoder(w).Encode(a[1])
	}))
	t.Cleanup(ts.Close)
	c := New("txsm_test_key", "shared-secret-for-tests", WithBaseURL(ts.URL), WithMaxRetries(2))
	c.baseDelay = time.Millisecond
	return c, &got
}

var ok = [2]any{200, map[string]any{"status": "success", "data": map[string]any{"companyName": "Sandbox Company Limited"}}}

func TestGetWithPathValue(t *testing.T) {
	c, got := server(t, ok)
	r, err := c.Flux.ValidateRc(context.Background(), "RC 38931")
	if err != nil {
		t.Fatal(err)
	}
	if r.Data().(map[string]any)["companyName"] != "Sandbox Company Limited" {
		t.Fatalf("data: %v", r)
	}
	s := (*got)[0]
	if s.Method != "GET" || s.Path != "/v1/flux/validate/rc/RC%2038931" || s.Key != "txsm_test_key" || len(s.Body) != 0 {
		t.Fatalf("request: %+v", s)
	}
}

func TestBodyAndQuery(t *testing.T) {
	c, got := server(t, ok)
	ctx := context.Background()
	if _, err := c.Numen.CitCompute(ctx, map[string]any{"taxYear": 2026}); err != nil {
		t.Fatal(err)
	}
	s := (*got)[0]
	var body map[string]any
	_ = json.Unmarshal(s.Body, &body)
	if s.Method != "POST" || s.Path != "/v1/numen/cit/compute" || body["taxYear"].(float64) != 2026 || s.ContentType != "application/json" {
		t.Fatalf("request: %+v", s)
	}
	if _, err := c.Countev.StockLevels(ctx, "mer_1", Query{"low": true, "limit": 5, "itemId": nil}); err != nil {
		t.Fatal(err)
	}
	if q := (*got)[1].RawQuery; q != "limit=5&low=true" {
		t.Fatalf("query: %q", q)
	}
}

func TestIdempotencyKey(t *testing.T) {
	c, got := server(t, ok)
	ctx := context.Background()
	_, _ = c.Countev.CreateMerchant(ctx, map[string]any{"name": "Acme"}, WithIdempotencyKey("merchant-acme-1"))
	_, _ = c.Countev.CreateMerchant(ctx, map[string]any{"name": "Acme"})
	_, _ = c.Flux.ValidateRc(ctx, "1")
	if (*got)[0].Idem != "merchant-acme-1" {
		t.Fatalf("yours: %q", (*got)[0].Idem)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString((*got)[1].Idem) {
		t.Fatalf("made: %q", (*got)[1].Idem)
	}
	if (*got)[2].Idem != "" {
		t.Fatalf("a read sent one: %q", (*got)[2].Idem)
	}
}

func TestErrorAnswer(t *testing.T) {
	c, got := server(t, [2]any{400, map[string]any{"status": "error", "message": "Invalid request", "errors": []map[string]string{{"field": "taxYear", "message": "Required"}}}})
	_, err := c.Numen.CitCompute(context.Background(), map[string]any{})
	var e *APIError
	if !errors.As(err, &e) || e.Status != 400 || e.Message != "Invalid request" || !reflect.DeepEqual(e.Errors, []FieldError{{"taxYear", "Required"}}) {
		t.Fatalf("error: %#v", err)
	}
	if len(*got) != 1 {
		t.Fatalf("calls: %d", len(*got))
	}
}

func TestRetriesOnlyWhereSafe(t *testing.T) {
	busy := [2]any{503, map[string]any{"message": "busy"}}
	ctx := context.Background()

	c, got := server(t, busy, ok)
	if _, err := c.Flux.ValidateRc(ctx, "1"); err != nil || len(*got) != 2 {
		t.Fatalf("read: %v, %d calls", err, len(*got))
	}
	c, got = server(t, busy, ok)
	if _, err := c.Countev.CreateMerchant(ctx, map[string]any{"name": "A"}); err != nil || len(*got) != 2 || (*got)[0].Idem != (*got)[1].Idem {
		t.Fatalf("keyed: %v, %+v", err, *got)
	}
	c, got = server(t, busy, ok)
	if _, err := c.Numen.CitCompute(ctx, map[string]any{}); err == nil || len(*got) != 1 {
		t.Fatalf("unsafe: %v, %d calls", err, len(*got))
	}
}

func TestDailyCapNotRetried(t *testing.T) {
	c, got := server(t, [2]any{429, map[string]any{"status": "error", "code": "DAILY_CAP_EXCEEDED", "message": "Daily consumption cap reached for this API key."}})
	_, err := c.Flux.ValidateRc(context.Background(), "1")
	e, isAPI := AsAPIError(err)
	if !isAPI || e.Code != "DAILY_CAP_EXCEEDED" || len(*got) != 1 {
		t.Fatalf("%v, %d calls", err, len(*got))
	}
}

func TestNetworkFailure(t *testing.T) {
	c := New("txsm_test_key", "s", WithBaseURL("http://127.0.0.1:1"), WithMaxRetries(1))
	c.baseDelay = time.Millisecond
	_, err := c.Flux.ValidateRc(context.Background(), "1")
	e, isAPI := AsAPIError(err)
	if !isAPI || e.Status != 0 {
		t.Fatalf("%#v", err)
	}
}

func TestEveryEndpointHasAMethod(t *testing.T) {
	c := New("txsm_test_key", "s")
	if len(Operations) < 100 {
		t.Fatalf("only %d operations", len(Operations))
	}
	v := reflect.ValueOf(c.services)
	for _, o := range Operations {
		svc := v.FieldByName(o.Product)
		if !svc.IsValid() || !svc.MethodByName(o.Method).IsValid() {
			t.Errorf("no %s.%s", o.Product, o.Method)
		}
	}
}

func TestSealLogin(t *testing.T) {
	sealed, err := New("k", "shared-secret-for-tests").SealLogin(map[string]string{"payerId": "C-0001234", "password": "pw"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(sealed)
	key := sha256.Sum256([]byte("shared-secret-for-tests"))
	block, _ := aes.NewCipher(key[:])
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, raw[:12], raw[12:], []byte("shared-secret-for-tests"))
	if err != nil || string(plain) != `{"password":"pw","payerId":"C-0001234"}` {
		t.Fatalf("%v %s", err, plain)
	}
	if _, err := SealLogin("", map[string]string{}); err == nil {
		t.Fatal("sealed without a secret")
	}
}

func TestVerifyWebhook(t *testing.T) {
	body := []byte(`{"eventType":"developer.filing.completion","eventPayload":{},"timestamp":"2026-12-11T00:00:00Z"}`)
	m := hmac.New(sha512.New, []byte("whsec"))
	m.Write(body)
	sig := hex.EncodeToString(m.Sum(nil))
	if !VerifyWebhook(body, sig, "whsec") {
		t.Fatal("refused a good signature")
	}
	for _, bad := range []struct{ body, sig, secret string }{{string(body) + " ", sig, "whsec"}, {string(body), sig, "other"}, {string(body), "zz", "whsec"}, {string(body), "", "whsec"}} {
		if VerifyWebhook([]byte(bad.body), bad.sig, bad.secret) {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
