// Package socialmcp is the official Go client for the SocialMCP API
// (https://getsocialmcp.com/docs/api): post and schedule to X, LinkedIn and more from your code.
//
//	client, err := socialmcp.NewClient() // reads SOCIALMCP_API_KEY
//	if err != nil { … }
//	post, err := client.Posts.Create(ctx, socialmcp.PostCreateParams{
//		Text:     "Shipped dark mode today",
//		Networks: []socialmcp.Network{socialmcp.NetworkX, socialmcp.NetworkLinkedIn},
//	})
package socialmcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is this package's version.
const Version = "0.1.0"

// DefaultBaseURL is where the SocialMCP API lives.
const DefaultBaseURL = "https://getsocialmcp.com/api/v1"

const keysURL = "https://getsocialmcp.com/app/settings?section=developers"

// Client talks to the SocialMCP API. It is safe for concurrent use. Create one with NewClient.
type Client struct {
	cfg config

	Networks     *NetworksService
	Settings     *SettingsService
	Accounts     *AccountsService
	PostingTimes *PostingTimesService
	LoginLinks   *LoginLinksService
	Posts        *PostsService
	Media        *MediaService
	Uploads      *UploadsService
}

type config struct {
	apiKey     string
	baseURL    string
	timeout    time.Duration
	timeoutSet bool
	maxRetries int
	httpClient *http.Client
	header     http.Header
}

// Option configures the client (in NewClient) or a single call (as the last arguments of any method).
type Option func(*config)

// WithAPIKey sets the API key. Default: the SOCIALMCP_API_KEY environment variable.
func WithAPIKey(key string) Option { return func(c *config) { c.apiKey = key } }

// WithBaseURL sets the API's address. Default: SOCIALMCP_BASE_URL, then DefaultBaseURL.
func WithBaseURL(u string) Option {
	return func(c *config) { c.baseURL = strings.TrimRight(u, "/") }
}

// WithTimeout sets how long one attempt may take before it is abandoned. Default 60 seconds.
// Zero (or less) means no timeout, like http.Client's Timeout; the context's deadline still applies.
func WithTimeout(d time.Duration) Option {
	return func(c *config) { c.timeout, c.timeoutSet = d, true }
}

// WithMaxRetries sets how many times a network error, timeout or 5xx answer is retried. Default 2.
func WithMaxRetries(n int) Option { return func(c *config) { c.maxRetries = n } }

// WithHTTPClient sets the http.Client used to send requests (for a proxy, tracing or tests).
func WithHTTPClient(h *http.Client) Option { return func(c *config) { c.httpClient = h } }

// WithHeader adds a header to every request.
func WithHeader(key, value string) Option {
	return func(c *config) {
		h := c.header.Clone()
		if h == nil {
			h = http.Header{}
		}
		h.Set(key, value)
		c.header = h
	}
}

// String describes the client without its API key, so printing or logging it never shows the key.
func (c Client) String() string {
	return fmt.Sprintf("socialmcp.Client{BaseURL: %q, APIKey: [redacted]}", c.cfg.baseURL)
}

// GoString is String, for %#v.
func (c Client) GoString() string { return c.String() }

// NewClient returns a client. With no WithAPIKey option it reads SOCIALMCP_API_KEY, and returns
// ErrNoAPIKey when neither is set.
func NewClient(opts ...Option) (*Client, error) {
	cfg := config{
		apiKey:     os.Getenv("SOCIALMCP_API_KEY"),
		baseURL:    DefaultBaseURL,
		timeout:    60 * time.Second,
		maxRetries: 2,
		httpClient: http.DefaultClient,
	}
	if u := os.Getenv("SOCIALMCP_BASE_URL"); u != "" {
		cfg.baseURL = strings.TrimRight(u, "/")
	}
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.apiKey == "" {
		return nil, ErrNoAPIKey
	}
	c := &Client{cfg: cfg}
	c.Networks = &NetworksService{c}
	c.Settings = &SettingsService{c}
	c.Accounts = &AccountsService{c}
	c.PostingTimes = &PostingTimesService{c}
	c.LoginLinks = &LoginLinksService{c}
	c.Posts = &PostsService{c}
	c.Media = &MediaService{c}
	c.Uploads = &UploadsService{c}
	return c, nil
}

// Me returns who you are, your settings, connected accounts, and your plan with what you've used.
func (c *Client) Me(ctx context.Context, opts ...Option) (*Me, error) {
	return call[Me](ctx, c, request{method: http.MethodGet, path: "/me"}, opts)
}

type request struct {
	method string
	path   string
	query  url.Values
	// body is sent as JSON.
	body any
	// multipart body, already encoded.
	form            []byte
	formContentType string
	// url is a full upload link: no API key or client headers are sent to it.
	url string
	// raw returns a fresh reader of rawLen bytes for each attempt (sent as application/octet-stream).
	raw    func() io.Reader
	rawLen int64
}

var retryStatuses = map[int]bool{408: true, 500: true, 502: true, 503: true, 504: true}

func (c *Client) do(ctx context.Context, req request, out any, opts []Option) error {
	cfg := c.cfg
	for _, o := range opts {
		o(&cfg)
	}
	target := req.url
	if target == "" {
		target = cfg.baseURL + req.path
	}
	if len(req.query) > 0 {
		target += "?" + req.query.Encode()
	}
	var payload []byte
	contentType := ""
	switch {
	case req.body != nil:
		b, err := json.Marshal(req.body)
		if err != nil {
			return newError(err, "encoding the request")
		}
		payload, contentType = b, "application/json"
	case req.form != nil:
		payload, contentType = req.form, req.formContentType
	case req.raw != nil:
		contentType = "application/octet-stream"
	}

	for attempt := 0; ; attempt++ {
		var actx context.Context
		var cancel context.CancelFunc
		if cfg.timeout > 0 {
			actx, cancel = context.WithTimeout(ctx, cfg.timeout)
		} else {
			actx, cancel = context.WithCancel(ctx)
		}
		var body io.Reader
		var length int64
		switch {
		case req.raw != nil:
			body, length = req.raw(), req.rawLen
		case payload != nil:
			body, length = bytes.NewReader(payload), int64(len(payload))
		}
		hreq, err := http.NewRequestWithContext(actx, req.method, target, body)
		if err != nil {
			cancel()
			return newError(err, "building the request")
		}
		if body != nil {
			hreq.ContentLength = length
			if length == 0 {
				hreq.Body = http.NoBody
			}
		}
		hreq.Header.Set("Accept", "application/json")
		if req.url == "" {
			for k, v := range cfg.header {
				hreq.Header[k] = v
			}
			hreq.Header.Set("User-Agent", "socialmcp-go/"+Version)
			hreq.Header.Set("X-SocialMCP-Client", "go/"+Version)
			hreq.Header.Set("Authorization", "Bearer "+cfg.apiKey)
		}
		if contentType != "" {
			hreq.Header.Set("Content-Type", contentType)
		}

		res, err := cfg.httpClient.Do(hreq)
		var data []byte
		if err == nil {
			data, err = io.ReadAll(res.Body)
			res.Body.Close()
		}
		timedOut := actx.Err() != nil
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return newError(ctx.Err(), "request stopped")
			}
			cerr := &ConnectionError{Timeout: timedOut || isTimeout(err), Err: err}
			if attempt < cfg.maxRetries {
				if err := sleep(ctx, backoff(attempt)); err != nil {
					return newError(err, "request stopped")
				}
				continue
			}
			return cerr
		}
		if res.StatusCode >= 200 && res.StatusCode < 300 {
			if out != nil && len(bytes.TrimSpace(data)) > 0 {
				if err := json.Unmarshal(data, out); err != nil {
					return newError(err, "SocialMCP answered %d with something this client can't read (%.200q)", res.StatusCode, data)
				}
			}
			return nil
		}
		if attempt < cfg.maxRetries && retryStatuses[res.StatusCode] {
			wait, ok := retryAfter(res.Header)
			if !ok {
				wait = backoff(attempt)
			}
			if err := sleep(ctx, wait); err != nil {
				return newError(err, "request stopped")
			}
			continue
		}
		return newAPIError(res.StatusCode, data, res.Header)
	}
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout())
}

// backoff is 0.5 s × 2^attempt, capped at 8 s, with jitter.
func backoff(attempt int) time.Duration {
	base := math.Min(500*math.Pow(2, float64(attempt)), 8000)
	return time.Duration(base*(0.75+mrand.Float64()*0.25)) * time.Millisecond
}

// retryAfter reads Retry-After (seconds or an HTTP date), capped at 60 s.
func retryAfter(h http.Header) (time.Duration, bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0, false
	}
	var d time.Duration
	if s, err := strconv.ParseFloat(v, 64); err == nil {
		if math.IsNaN(s) || math.IsInf(s, 0) {
			return 0, false
		}
		d = time.Duration(min(s, 60) * float64(time.Second))
	} else if t, err := http.ParseTime(v); err == nil {
		d = time.Until(t)
	} else {
		return 0, false
	}
	return min(max(d, 0), 60*time.Second), true
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func newIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// call sends req and decodes the answer into a new T.
func call[T any](ctx context.Context, c *Client, req request, opts []Option) (*T, error) {
	var out T
	if err := c.do(ctx, req, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}
