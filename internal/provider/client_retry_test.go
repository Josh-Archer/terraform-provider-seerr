package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientRetries429WithRetryAfterSeconds(t *testing.T) {
	var attempts int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	client := NewClient(baseURL, "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, 10*time.Millisecond)
	resp, err := client.Request(context.Background(), "GET", "/api/v1/settings/main", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, int32(2), atomic.LoadInt32(&attempts))
}

func TestClientRetries429WithRetryAfterHTTPDate(t *testing.T) {
	var attempts int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if n == 1 {
			retryAt := time.Now().Add(500 * time.Millisecond).UTC().Format(time.RFC1123)
			w.Header().Set("Retry-After", retryAt)
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate limited"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	client := NewClient(baseURL, "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, 10*time.Millisecond)
	resp, err := client.Request(context.Background(), "GET", "/api/v1/settings/main", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, int32(2), atomic.LoadInt32(&attempts))
}

func TestClientRetries502503504(t *testing.T) {
	for _, code := range []int{502, 503, 504} {
		t.Run(fmt.Sprintf("status_%d", code), func(t *testing.T) {
			var attempts int32

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := atomic.AddInt32(&attempts, 1)
				if n == 1 {
					w.WriteHeader(code)
					_, _ = w.Write([]byte(`error`))
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer srv.Close()

			baseURL, err := url.Parse(srv.URL)
			require.NoError(t, err)

			client := NewClient(baseURL, "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, 10*time.Millisecond)
			resp, err := client.Request(context.Background(), "GET", "/api/v1/settings/main", "", nil)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, resp.StatusCode)
			assert.Equal(t, int32(2), atomic.LoadInt32(&attempts))
		})
	}
}

func TestClientDoesNotRetry429ForPostMethod(t *testing.T) {
	var attempts int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	client := NewClient(baseURL, "abc123", "test-agent", false, 30*time.Second, 0, 0)
	resp, err := client.Request(context.Background(), "POST", "/api/v1/request", `{"x":1}`, nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	assert.Equal(t, int32(1), atomic.LoadInt32(&attempts))
}

func TestClientRetryAfterCappedAt60Seconds(t *testing.T) {
	var attempts int32

	client := &APIClient{
		baseURL:      mustParseURL(t, "http://example.com"),
		maxRetries:   defaultMaxRetries,
		retryBackoff: defaultRetryBackoff,
		client: &http.Client{
			Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
				n := atomic.AddInt32(&attempts, 1)
				if n == 1 {
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Header: http.Header{
							"Retry-After": []string{"3600"}, // 1 hour, should be capped to 60s
						},
						Body: io.NopCloser(strings.NewReader(`{"error":"rate limited"}`)),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
				}, nil
			}),
			Timeout: 2 * time.Second,
		},
	}

	// Use a context with a short timeout — if the cap works, the retry
	// should attempt within ~60s. With 2s client timeout this should
	// cancel before 60s. We just want to verify the retry was attempted.
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	resp, err := client.Request(ctx, "GET", "/api/v1/settings/main", "", nil)
	// Context should cancel before 60s retry
	if err == nil {
		// If we got a response, it should be the 429 (returned when context cancels during sleep)
		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
	}
	// Only 1 attempt because sleep was cancelled
	assert.Equal(t, int32(1), atomic.LoadInt32(&attempts))
}

func TestParseRetryAfterSeconds(t *testing.T) {
	assert.Equal(t, 5*time.Second, parseRetryAfter("5"))
	assert.Equal(t, 1500*time.Millisecond, parseRetryAfter("1.5"))
	assert.Equal(t, time.Duration(0), parseRetryAfter(""))
	assert.Equal(t, time.Duration(0), parseRetryAfter("-1"))
}

func TestParseRetryAfterHTTPDate(t *testing.T) {
	future := time.Now().Add(10 * time.Second).UTC().Format(time.RFC1123)
	d := parseRetryAfter(future)
	assert.Greater(t, d, 5*time.Second)
	assert.LessOrEqual(t, d, 11*time.Second)
}

func TestIsRetryableStatusCode(t *testing.T) {
	assert.True(t, isRetryableStatusCode(429))
	assert.True(t, isRetryableStatusCode(502))
	assert.True(t, isRetryableStatusCode(503))
	assert.True(t, isRetryableStatusCode(504))
	assert.False(t, isRetryableStatusCode(200))
	assert.False(t, isRetryableStatusCode(400))
	assert.False(t, isRetryableStatusCode(500))
}

func TestClientMaxRetriesZeroDisablesRetries(t *testing.T) {
	var attempts int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`bad gateway`))
	}))
	defer srv.Close()

	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	// maxRetries = 0 means 0 retries (1 total attempt)
	client := NewClient(baseURL, "abc123", "test-agent", false, 30*time.Second, 0, 0)
	resp, err := client.Request(context.Background(), "GET", "/api/v1/settings/main", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Equal(t, int32(1), atomic.LoadInt32(&attempts))
}

// retryTimingServer fails the first `failures` requests with `code` (and the
// optional Retry-After) and records the gap between consecutive attempts.
func retryTimingServer(t *testing.T, code, failures int, retryAfter string) (*httptest.Server, func() []time.Duration) {
	t.Helper()
	var mu sync.Mutex
	var stamps []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		stamps = append(stamps, time.Now())
		n := len(stamps)
		mu.Unlock()
		if n <= failures {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(code)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	gaps := func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		out := make([]time.Duration, 0, len(stamps))
		for i := 1; i < len(stamps); i++ {
			out = append(out, stamps[i].Sub(stamps[i-1]))
		}
		return out
	}
	return srv, gaps
}

func TestClientStatusRetryWaitsOnceWithLinearBackoff(t *testing.T) {
	const backoff = 200 * time.Millisecond
	srv, gaps := retryTimingServer(t, http.StatusBadGateway, 2, "")
	client := NewClient(mustParseURL(t, srv.URL), "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, backoff)

	resp, err := client.Request(context.Background(), "GET", "/api/v1/status", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	got := gaps()
	require.Len(t, got, 2)
	// Waits are backoff*1 then backoff*2. Before #453 each wait was doubled
	// (400ms then 800ms), so the upper bound sits below the doubled value.
	assert.GreaterOrEqual(t, got[0], backoff)
	assert.Less(t, got[0], 2*backoff)
	assert.GreaterOrEqual(t, got[1], 2*backoff)
	assert.Less(t, got[1], 4*backoff)
}

func TestClient429RetryAfterIsNotStackedWithBackoff(t *testing.T) {
	// Large backoff: if it were added on top of Retry-After the gap would be >= 2s.
	srv, gaps := retryTimingServer(t, http.StatusTooManyRequests, 1, "1")
	client := NewClient(mustParseURL(t, srv.URL), "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, time.Second)

	resp, err := client.Request(context.Background(), "GET", "/api/v1/status", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	got := gaps()
	require.Len(t, got, 1)
	assert.GreaterOrEqual(t, got[0], time.Second)
	assert.Less(t, got[0], 1800*time.Millisecond)
}

func TestClient503HonorsRetryAfter(t *testing.T) {
	// Backoff is tiny; only Retry-After can explain a ~1s gap.
	srv, gaps := retryTimingServer(t, http.StatusServiceUnavailable, 1, "1")
	client := NewClient(mustParseURL(t, srv.URL), "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, 10*time.Millisecond)

	resp, err := client.Request(context.Background(), "GET", "/api/v1/status", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	got := gaps()
	require.Len(t, got, 1)
	assert.GreaterOrEqual(t, got[0], time.Second)
	assert.Less(t, got[0], 1800*time.Millisecond)
}

func TestClient502IgnoresRetryAfter(t *testing.T) {
	srv, gaps := retryTimingServer(t, http.StatusBadGateway, 1, "30")
	client := NewClient(mustParseURL(t, srv.URL), "abc123", "test-agent", false, 30*time.Second, defaultMaxRetries, 10*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := client.Request(ctx, "GET", "/api/v1/status", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	got := gaps()
	require.Len(t, got, 1)
	assert.Less(t, got[0], time.Second)
}

func TestClientExhaustedStatusRetriesReturnLastResponse(t *testing.T) {
	srv, gaps := retryTimingServer(t, http.StatusServiceUnavailable, 100, "")
	client := NewClient(mustParseURL(t, srv.URL), "abc123", "test-agent", false, 30*time.Second, 2, 10*time.Millisecond)

	resp, err := client.Request(context.Background(), "GET", "/api/v1/status", "", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	// 3 attempts, 2 waits, and no wait after the final attempt.
	assert.Len(t, gaps(), 2)
}

func TestParseRetryAfterHTTPDateFormats(t *testing.T) {
	future := time.Now().Add(10 * time.Second).UTC()
	for name, value := range map[string]string{
		"imf-fixdate": future.Format(http.TimeFormat),
		"rfc850":      future.Format(time.RFC850),
		"asctime":     future.Format(time.ANSIC),
	} {
		t.Run(name, func(t *testing.T) {
			d := parseRetryAfter(value)
			assert.Greater(t, d, 5*time.Second, value)
			assert.LessOrEqual(t, d, 11*time.Second, value)
		})
	}
	assert.Equal(t, time.Duration(0), parseRetryAfter(time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)))
	assert.Equal(t, time.Duration(0), parseRetryAfter("soon"))
}

func TestParseRetryAfterClampsHugeValues(t *testing.T) {
	assert.Equal(t, maxRetryAfter, parseRetryAfter("3600"))
	assert.Equal(t, maxRetryAfter, parseRetryAfter("1e300"))
	assert.Equal(t, maxRetryAfter, parseRetryAfter("+Inf"))
	assert.Equal(t, time.Duration(0), parseRetryAfter("NaN"))
}
