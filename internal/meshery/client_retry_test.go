package meshery

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(rawURL string) (*Client, *[]time.Duration) {
	c := NewClient(rawURL)
	var sleeps []time.Duration
	c.sleep = func(_ context.Context, delay time.Duration) error {
		sleeps = append(sleeps, delay)
		return nil
	}
	return c, &sleeps
}

func TestGetJSON_RetriesTransientResponses(t *testing.T) {
	t.Run("429 honors Retry-After", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) == 1 {
				w.Header().Set("Retry-After", "2")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"models":[]}`))
		}))
		t.Cleanup(srv.Close)

		c, sleeps := testClient(srv.URL)
		models, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
		if err != nil {
			t.Fatalf("ListModels: %v", err)
		}
		if len(models) != 0 {
			t.Errorf("models = %+v, want none", models)
		}
		if got := attempts.Load(); got != 2 {
			t.Errorf("attempts = %d, want 2", got)
		}
		if len(*sleeps) != 1 || (*sleeps)[0] != 2*time.Second {
			t.Errorf("sleeps = %v, want [2s]", *sleeps)
		}
	})

	t.Run("503 falls back to capped backoff", func(t *testing.T) {
		var attempts atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if attempts.Add(1) <= 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_, _ = w.Write([]byte(`{"models":[]}`))
		}))
		t.Cleanup(srv.Close)

		c, sleeps := testClient(srv.URL)
		if _, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25); err != nil {
			t.Fatalf("ListModels: %v", err)
		}
		if got := attempts.Load(); got != 3 {
			t.Errorf("attempts = %d, want 3", got)
		}
		if len(*sleeps) != 2 {
			t.Fatalf("sleeps = %v, want 2 delays", *sleeps)
		}
		for _, delay := range *sleeps {
			if delay <= 0 || delay > DefaultCapBackoff {
				t.Errorf("delay %v outside (0, %v]", delay, DefaultCapBackoff)
			}
		}
	})
}

func TestGetJSON_RetryExhaustion(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempts.Add(1)
				w.WriteHeader(status)
			}))
			t.Cleanup(srv.Close)

			c, sleeps := testClient(srv.URL)
			c.maxRetries = 2
			_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
			if err == nil {
				t.Fatal("expected an error after retries are exhausted")
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", status)) {
				t.Errorf("err = %v, want HTTP %d", err, status)
			}
			if status == http.StatusServiceUnavailable && !errors.Is(err, ErrServer) {
				t.Errorf("err = %v, want errors.Is(err, ErrServer)", err)
			}
			if got := attempts.Load(); got != 3 {
				t.Errorf("attempts = %d, want 3", got)
			}
			if len(*sleeps) != 2 {
				t.Errorf("sleeps = %v, want 2 delays", *sleeps)
			}
		})
	}
}

func TestGetJSON_DoesNotRetryOtherStatuses(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		token        string
		wantErr      error
		wantStatus   int
		wantScopeErr bool
		wantScope    string
		wantContains string
	}{
		{name: "401 asks for a login", status: http.StatusUnauthorized, wantContains: "asks for a login"},
		{
			name: "403 reports insufficient scope", status: http.StatusForbidden,
			body: `{"missing_scope":"org:admin"}`, wantScopeErr: true, wantScope: "org:admin", wantContains: "403",
		},
		{
			name: "403 redacts the token", status: http.StatusForbidden,
			body: `{"missing_scope":"secret-token"}`, token: "secret-token",
			wantScopeErr: true, wantScope: "[REDACTED]", wantContains: "403",
		},
		{
			name: "404 is not found", status: http.StatusNotFound,
			body: `{"error":"missing"}`, wantErr: ErrNotFound, wantStatus: http.StatusNotFound, wantContains: "HTTP 404",
		},
		{
			name: "400 is validation", status: http.StatusBadRequest,
			body: `{"error":"bad input"}`, wantErr: ErrValidation, wantStatus: http.StatusBadRequest, wantContains: "bad input",
		},
		{
			name: "500 is server error", status: http.StatusInternalServerError,
			body: `{"error":"boom"}`, wantErr: ErrServer, wantStatus: http.StatusInternalServerError, wantContains: "boom",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempts.Add(1)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)

			c, sleeps := testClient(srv.URL)
			ctx := context.Background()
			if tt.token != "" {
				ctx = WithToken(ctx, tt.token)
			}
			_, err := (&Models{client: c}).ListModels(ctx, "", 1, 25)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantContains) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantContains)
			}
			if got := attempts.Load(); got != 1 {
				t.Errorf("attempts = %d, want 1", got)
			}
			if len(*sleeps) != 0 {
				t.Errorf("sleeps = %v, want none", *sleeps)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want errors.Is(err, %v)", err, tt.wantErr)
			}
			if tt.wantStatus != 0 {
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("err = %T, want *APIError", err)
				}
				if apiErr.Status != tt.wantStatus {
					t.Errorf("status = %d, want %d", apiErr.Status, tt.wantStatus)
				}
			}
			if tt.wantScopeErr {
				var scopeErr *ErrInsufficientScope
				if !errors.As(err, &scopeErr) {
					t.Fatalf("err = %T, want *ErrInsufficientScope", err)
				}
				if scopeErr.MissingScope != tt.wantScope {
					t.Errorf("MissingScope = %q, want %q", scopeErr.MissingScope, tt.wantScope)
				}
			}
			if tt.token != "" && strings.Contains(err.Error(), tt.token) {
				t.Errorf("err leaks the token: %v", err)
			}
		})
	}
}

func TestGetJSON_InsufficientScopeSanitizesBody(t *testing.T) {
	t.Run("unknown JSON fields are not quoted", func(t *testing.T) {
		body := `{"missing_scope":"org:admin","secret_field":"do-not-leak"}`
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)

		c, sleeps := testClient(srv.URL)
		_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
		if err == nil {
			t.Fatal("expected an error")
		}
		var scopeErr *ErrInsufficientScope
		if !errors.As(err, &scopeErr) {
			t.Fatalf("err = %T, want *ErrInsufficientScope", err)
		}
		if scopeErr.MissingScope != "org:admin" {
			t.Errorf("MissingScope = %q, want org:admin", scopeErr.MissingScope)
		}
		if strings.Contains(err.Error(), "do-not-leak") {
			t.Errorf("err quotes an unknown body field: %v", err)
		}
		var apiErr *APIError
		if !errors.As(scopeErr.Underlying, &apiErr) {
			t.Fatalf("Underlying = %T, want *APIError", scopeErr.Underlying)
		}
		if len(*sleeps) != 0 {
			t.Errorf("sleeps = %v, want none", *sleeps)
		}
	})

	t.Run("long plaintext body is truncated", func(t *testing.T) {
		body := strings.Repeat("x", 2*maxErrorBodyBytes)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)

		c, _ := testClient(srv.URL)
		_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
		if err == nil {
			t.Fatal("expected an error")
		}
		if got := len(err.Error()); got > 1024 {
			t.Errorf("error length = %d, want a short sanitized error", got)
		}
	})
}

func TestGetJSON_RetryAfterPastCapStopsRetrying(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	c, sleeps := testClient(srv.URL)
	_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T, want *APIError", err)
	}
	if apiErr.Status != http.StatusTooManyRequests {
		t.Errorf("Status = %d, want 429", apiErr.Status)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
	if len(*sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", *sleeps)
	}
}

func TestGetJSON_HugeRetryAfterStopsRetrying(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "9223372036854775807")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	c, sleeps := testClient(srv.URL)
	_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T, want *APIError", err)
	}
	if apiErr.Status != http.StatusTooManyRequests {
		t.Errorf("Status = %d, want 429", apiErr.Status)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
	if len(*sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", *sleeps)
	}
}

func TestGetJSON_RetryAfterHonorsCustomBackoffCap(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	c, sleeps := testClient(srv.URL)
	c.backoff.Cap = time.Second
	_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
	if len(*sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", *sleeps)
	}
}

func TestGetJSON_RetriesIncompleteErrorBody(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if attempts.Add(1) == 1 {
					// Declare more bytes than are written so the client sees
					// io.ErrUnexpectedEOF while reading the diagnostic body.
					w.Header().Set("Content-Length", "100")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":`))
					return
				}
				_, _ = w.Write([]byte(`{"models":[]}`))
			}))
			t.Cleanup(srv.Close)

			c, sleeps := testClient(srv.URL)
			if _, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25); err != nil {
				t.Fatalf("ListModels: %v", err)
			}
			if got := attempts.Load(); got != 2 {
				t.Errorf("attempts = %d, want 2", got)
			}
			if len(*sleeps) != 1 {
				t.Errorf("sleeps = %v, want 1 delay", *sleeps)
			}
		})
	}
}

func TestGetJSON_IncompleteErrorBodyKeepsStatusClassification(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		wantErr   error
		wantText  string
		wantScope bool
	}{
		{name: "401 asks for login", status: http.StatusUnauthorized, wantText: "asks for a login"},
		{name: "403 reports insufficient scope", status: http.StatusForbidden, wantScope: true, wantText: "HTTP 403"},
		{name: "404 is not found", status: http.StatusNotFound, wantErr: ErrNotFound, wantText: "HTTP 404"},
		{name: "500 is server error", status: http.StatusInternalServerError, wantErr: ErrServer, wantText: "HTTP 500"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "100")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"missing_scope":"secret-fragment"`))
			}))
			t.Cleanup(srv.Close)

			c, sleeps := testClient(srv.URL)
			_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantText)
			}
			if strings.Contains(err.Error(), "secret-fragment") {
				t.Errorf("err quotes an incomplete body: %v", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want errors.Is(err, %v)", err, tt.wantErr)
			}
			if tt.wantScope {
				var scopeErr *ErrInsufficientScope
				if !errors.As(err, &scopeErr) {
					t.Fatalf("err = %T, want *ErrInsufficientScope", err)
				}
			}
			if len(*sleeps) != 0 {
				t.Errorf("sleeps = %v, want none", *sleeps)
			}
		})
	}
}

func TestGetJSON_StopsOnContextCancelDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(srv.Close)

	c, _ := testClient(srv.URL)
	c.sleep = func(ctx context.Context, delay time.Duration) error {
		cancel()
		return sleepContext(ctx, delay)
	}
	_, err := (&Models{client: c}).ListModels(ctx, "", 1, 25)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want 1", got)
	}
}

func TestGetJSON_PreservesContextErrorsOn200BodyRead(t *testing.T) {
	newStreamingServer := func(t *testing.T, flushed chan<- struct{}) *httptest.Server {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"models":[`))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if flushed != nil {
				close(flushed)
			}
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)
		return srv
	}

	t.Run("context canceled", func(t *testing.T) {
		flushed := make(chan struct{})
		srv := newStreamingServer(t, flushed)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-flushed
			cancel()
		}()

		_, err := (&Models{client: NewClient(srv.URL)}).ListModels(ctx, "", 1, 25)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})

	t.Run("context deadline exceeded", func(t *testing.T) {
		srv := newStreamingServer(t, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		_, err := (&Models{client: NewClient(srv.URL)}).ListModels(ctx, "", 1, 25)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want context.DeadlineExceeded", err)
		}
	})

	t.Run("client timeout", func(t *testing.T) {
		srv := newStreamingServer(t, nil)
		c := NewClient(srv.URL)
		c.http.Timeout = 50 * time.Millisecond

		_, err := (&Models{client: c}).ListModels(context.Background(), "", 1, 25)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want context.DeadlineExceeded", err)
		}
	})
}

func TestListModels_ConnectionErrorRedactsPassword(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("alice", "supersecret")

	_, err = (&Models{client: NewClient(u.String())}).ListModels(context.Background(), "", 1, 25)
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if !strings.Contains(err.Error(), "refused") {
		t.Errorf("err = %v, want the connection error", err)
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Errorf("err leaks the URL password: %v", err)
	}
	if !strings.Contains(err.Error(), "alice:xxxxx@") {
		t.Errorf("err = %v, want the redacted URL", err)
	}
}

func TestReadLimited(t *testing.T) {
	b, err := readLimited(strings.NewReader("abcdef"), 4)
	if !errors.Is(err, errResponseTooLarge) {
		t.Errorf("err = %v, want errResponseTooLarge", err)
	}
	if string(b) != "abcd" {
		t.Errorf("body = %q, want %q", b, "abcd")
	}

	b, err = readLimited(strings.NewReader("abcd"), 4)
	if err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	if string(b) != "abcd" {
		t.Errorf("body = %q, want %q", b, "abcd")
	}
}

func TestSleepContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sleepContext(ctx, time.Minute); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if err := sleepContext(context.Background(), 0); err != nil {
		t.Errorf("zero delay err = %v, want nil", err)
	}
}
