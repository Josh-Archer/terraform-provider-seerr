package provider

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const maxResponseBodyBytes = 10 << 20 // 10 MiB

type APIClient struct {
	baseURL       *url.URL
	userAgent     string
	client        *http.Client
	transport     *authTransport
	maxRetries    int
	retryBackoff  time.Duration
	lockMu        sync.Mutex
	endpointLocks map[string]*sync.Mutex
	libraryModeMu sync.Mutex
	libraryMode   map[string]libraryWriteMode
}

type authTransport struct {
	apiKey        string
	sessionCookie string
	userAgent     string
	next          http.RoundTripper
}

func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.apiKey != "" {
		req.Header.Set("X-Api-Key", t.apiKey)
	} else if t.sessionCookie != "" {
		req.Header.Set("Cookie", t.sessionCookie)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", t.userAgent)
	if req.Body != nil || req.Method == http.MethodPost || req.Method == http.MethodPut || req.Method == http.MethodPatch {
		req.Header.Set("Content-Type", "application/json")
	}
	return t.next.RoundTrip(req)
}

type APIResponse struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}

const (
	defaultMaxRetries   = 3
	defaultRetryBackoff = 1 * time.Second
	maxRetryAfter       = 60 * time.Second
)

func NewClient(baseURL *url.URL, apiKey, userAgent string, insecureSkipVerify bool, timeout time.Duration, maxRetries int, retryBackoff time.Duration) *APIClient {
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		baseTransport = &http.Transport{}
	}
	transport := baseTransport.Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: insecureSkipVerify,
	}

	at := &authTransport{
		apiKey:    apiKey,
		userAgent: userAgent,
		next:      transport,
	}

	if maxRetries < 0 {
		maxRetries = defaultMaxRetries
	}
	if retryBackoff <= 0 {
		retryBackoff = defaultRetryBackoff
	}

	return &APIClient{
		baseURL:       baseURL,
		userAgent:     userAgent,
		transport:     at,
		maxRetries:    maxRetries,
		retryBackoff:  retryBackoff,
		endpointLocks: make(map[string]*sync.Mutex),
		libraryMode:   make(map[string]libraryWriteMode),
		client: &http.Client{
			Transport: at,
			Timeout:   normalizeRequestTimeout(timeout),
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("stopped after 10 redirects")
				}
				if !sameOriginURL(baseURL, req.URL) {
					return errors.New("refusing cross-origin redirect to protect provider credentials")
				}
				return nil
			},
		},
	}
}

func (c *APIClient) Timeout() time.Duration {
	if c == nil || c.client == nil {
		return defaultRequestTimeout
	}
	return normalizeRequestTimeout(c.client.Timeout)
}

func (c *APIClient) SetAPIKey(key string) {
	if c.transport != nil {
		c.transport.apiKey = key
	}
}

func (c *APIClient) SetSessionCookie(cookie string) {
	if c.transport != nil {
		c.transport.sessionCookie = cookie
	}
}

func (c *APIClient) libraryWriteMode(basePath string) (libraryWriteMode, bool) {
	if c == nil {
		return libraryWriteUnknown, false
	}
	c.libraryModeMu.Lock()
	defer c.libraryModeMu.Unlock()
	mode, ok := c.libraryMode[basePath]
	return mode, ok && mode != libraryWriteUnknown
}

func (c *APIClient) setLibraryWriteMode(basePath string, mode libraryWriteMode) {
	if c == nil {
		return
	}
	c.libraryModeMu.Lock()
	defer c.libraryModeMu.Unlock()
	if c.libraryMode == nil {
		c.libraryMode = make(map[string]libraryWriteMode)
	}
	c.libraryMode[basePath] = mode
}

func (c *APIClient) LockEndpoint(path string) func() {
	if c == nil {
		return func() {}
	}
	key := normalizeEndpointLockKey(path)
	c.lockMu.Lock()
	if c.endpointLocks == nil {
		c.endpointLocks = make(map[string]*sync.Mutex)
	}
	mu, ok := c.endpointLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		c.endpointLocks[key] = mu
	}
	c.lockMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// LockUser serialises writes that load and save a Seerr user entity. Seerr's
// /user/{id} PUT and /user/{id}/settings/* POST handlers each read the whole
// user row and save it back, so concurrent writes for the same user from
// different resources (e.g. seerr_user_permissions and seerr_user_quota)
// can silently revert each other. Callers hold this lock across the write and
// its read-back. Acquire it before any endpoint-specific lock.
func (c *APIClient) LockUser(userID string) func() {
	return c.LockEndpoint("user-entity:" + strings.TrimSpace(userID))
}

func normalizeEndpointLockKey(path string) string {
	path = strings.TrimSpace(path)
	if idx := strings.Index(path, "?"); idx >= 0 {
		path = path[:idx]
	}
	return strings.TrimRight(path, "/")
}

func (c *APIClient) Request(ctx context.Context, method, path string, body string, extraHeaders map[string]string) (*APIResponse, error) {
	absURL, err := c.resolvePath(path)
	if err != nil {
		return nil, err
	}

	method = strings.ToUpper(strings.TrimSpace(method))
	retryableMethod := shouldRetryMethod(method)
	if strings.TrimSpace(body) == "" && (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch) {
		body = "{}"
	}
	bodyBytes := []byte(body)
	var lastErr error
	// nextDelay is the single wait before the next attempt. The attempt that
	// failed chooses it (Retry-After or linear backoff), so a retry never
	// stacks a second backoff on top of the server-requested delay.
	var nextDelay time.Duration

	maxAttempts := c.maxRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 {
			if err := sleepWithContext(ctx, nextDelay); err != nil {
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, err
			}
		}

		var reqBody io.Reader
		if len(bodyBytes) > 0 {
			reqBody = bytes.NewReader(bodyBytes)
		}

		req, err := http.NewRequestWithContext(ctx, method, absURL.String(), reqBody)
		if err != nil {
			return nil, err
		}

		for k, v := range extraHeaders {
			if strings.TrimSpace(k) == "" {
				continue
			}
			req.Header.Set(k, v)
		}

		res, err := c.client.Do(req)
		if err != nil {
			lastErr = err
			if retryableMethod && attempt < maxAttempts && isRetryableRequestError(ctx, err) {
				nextDelay = c.retryBackoff * time.Duration(attempt)
				continue
			}
			return nil, err
		}
		respBody, err := readResponseBody(res.Body, maxResponseBodyBytes)
		res.Body.Close()
		if err != nil {
			return nil, err
		}

		if retryableMethod && attempt < maxAttempts && isRetryableStatusCode(res.StatusCode) {
			nextDelay = retryDelayForResponse(res, attempt, c.retryBackoff)
			continue
		}

		return &APIResponse{
			StatusCode: res.StatusCode,
			Body:       respBody,
			Headers:    res.Header,
		}, nil
	}

	return nil, lastErr
}

func readResponseBody(body io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("invalid max response body limit %d", maxBytes)
	}
	data, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("response body exceeded %d byte limit", maxBytes)
	}
	return data, nil
}

func shouldRetryMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead:
		return true
	default:
		return false
	}
}

func isRetryableStatusCode(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// retryDelayForResponse returns the wait before retrying a retryable status.
// Retry-After is honored on 429 and 503 (RFC 9110 section 10.2.3) and capped
// at maxRetryAfter; otherwise the wait is linear backoff.
func retryDelayForResponse(res *http.Response, attempt int, backoff time.Duration) time.Duration {
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusServiceUnavailable {
		if delay := parseRetryAfter(res.Header.Get("Retry-After")); delay > 0 {
			if delay > maxRetryAfter {
				delay = maxRetryAfter
			}
			return delay
		}
	}
	return backoff * time.Duration(attempt)
}

// parseRetryAfter reads a Retry-After value as delay-seconds or an HTTP-date.
// Values beyond maxRetryAfter are clamped so huge or infinite numbers cannot
// overflow time.Duration.
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}

	// Try parsing as seconds first.
	if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds >= 0 {
		if seconds >= maxRetryAfter.Seconds() {
			return maxRetryAfter
		}
		return time.Duration(seconds * float64(time.Second))
	}

	// HTTP-date: IMF-fixdate, RFC 850, or asctime (net/http.ParseTime), plus
	// RFC 1123 with a zone name other than GMT (e.g. "UTC"), which some
	// proxies send.
	t, err := http.ParseTime(value)
	if err != nil {
		t, err = time.Parse(time.RFC1123, value)
	}
	if err == nil {
		delta := time.Until(t)
		if delta < 0 {
			delta = 0
		}
		return delta
	}

	return 0
}

func (c *APIClient) resolvePath(path string) (*url.URL, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("path cannot be empty")
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		parsed, err := url.Parse(path)
		if err != nil {
			return nil, err
		}
		if !sameOriginURL(c.baseURL, parsed) {
			return nil, fmt.Errorf("absolute URLs must target the configured Seerr origin %s://%s", c.baseURL.Scheme, c.baseURL.Host)
		}
		return parsed, nil
	}

	// Join API paths onto the configured base path so reverse-proxy subpaths
	// (e.g. https://host/seerr) are preserved. url.URL.Parse treats a leading
	// "/" as an absolute path and would replace the base path entirely.
	apiPath := path
	if !strings.HasPrefix(apiPath, "/") {
		apiPath = "/" + apiPath
	}

	parsedAPI, err := url.Parse(apiPath)
	if err != nil {
		return nil, err
	}

	basePath := strings.TrimSuffix(c.baseURL.Path, "/")
	joined := *c.baseURL
	joined.Path = basePath + parsedAPI.Path
	joined.RawPath = ""
	joined.RawQuery = parsedAPI.RawQuery
	joined.Fragment = parsedAPI.Fragment
	return &joined, nil
}

func sameOriginURL(baseURL, candidate *url.URL) bool {
	if baseURL == nil || candidate == nil {
		return false
	}
	return strings.EqualFold(baseURL.Scheme, candidate.Scheme) && strings.EqualFold(baseURL.Host, candidate.Host)
}

func StatusIsOK(code int) bool {
	return code >= 200 && code < 300
}

func ExtractIDFromJSON(body []byte) (string, bool) {
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return "", false
	}

	raw, ok := decoded["id"]
	if !ok {
		return "", false
	}

	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return "", false
		}
		return v, true
	case float64:
		return fmt.Sprintf("%.0f", v), true
	default:
		return "", false
	}
}

func isRetryableRequestError(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return false
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	return errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED)
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
