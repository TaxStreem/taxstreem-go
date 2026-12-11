// Package taxstreem is the TaxStreem API for Go: file returns with the NRS and LIRS, work out tax, read invoices,
// clear e-invoices, keep inventory and books for merchants, and act for businesses that connected your app.
//
//	client := taxstreem.New(os.Getenv("TAXSTREEM_API_KEY"), os.Getenv("TAXSTREEM_SHARED_SECRET"))
//	company, err := client.Flux.ValidateRc(ctx, "RC38931")
//
// Every endpoint in the API reference has a method on its product (Flux, Numen, Prism, Einvoicing, Pit, Countev,
// Atlas, Connect). Arguments: a context, the path values in order, then the body (or the query for a GET), then
// options such as WithIdempotencyKey.
package taxstreem

import (
	"net/http"
	"strings"
	"time"
)

// DefaultBaseURL is the API's address for test (txsm_test_) and live (txsm_live_) keys alike.
const DefaultBaseURL = "https://api.taxstreem.com"

// Version of this SDK, sent in the User-Agent header.
const Version = "1.1.0"

// Client calls the TaxStreem API. Make one with New and share it; it is safe for concurrent use.
type Client struct {
	apiKey       string
	sharedSecret string
	baseURL      string
	httpClient   *http.Client
	maxRetries   int
	baseDelay    time.Duration

	services
}

// ClientOption changes how a Client works.
type ClientOption func(*Client)

// WithBaseURL sends calls somewhere other than https://api.taxstreem.com.
func WithBaseURL(u string) ClientOption {
	return func(c *Client) { c.baseURL = strings.TrimSuffix(strings.TrimRight(u, "/"), "/v1") }
}

// WithHTTPClient uses your own http.Client (for timeouts, proxies or tests). The default times out after 60 seconds.
func WithHTTPClient(h *http.Client) ClientOption { return func(c *Client) { c.httpClient = h } }

// WithMaxRetries sets how often a call that is safe to repeat is retried (default 2).
func WithMaxRetries(n int) ClientOption { return func(c *Client) { c.maxRetries = n } }

// New makes a Client with your API key and shared secret (from the developer portal).
func New(apiKey, sharedSecret string, opts ...ClientOption) *Client {
	c := &Client{
		apiKey:       apiKey,
		sharedSecret: sharedSecret,
		baseURL:      DefaultBaseURL,
		httpClient:   &http.Client{Timeout: 60 * time.Second},
		maxRetries:   2,
		baseDelay:    500 * time.Millisecond,
	}
	for _, o := range opts {
		o(c)
	}
	c.services = newServices(c)
	return c
}

// SealLogin seals an NRS login (email, password) or a LIRS login (payerId, password) with this client's shared
// secret, for the encryptedPayload of a filing request.
func (c *Client) SealLogin(login any) (string, error) { return SealLogin(c.sharedSecret, login) }
