package meshery

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPing_Success(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"version":"v0.8.0","build":"abc123","releaseChannel":"stable","outdated":false}`))
	}))
	t.Cleanup(srv.Close)

	info, err := NewClient(srv.URL + "/").Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if gotPath != "/api/system/version" {
		t.Errorf("path = %q, want /api/system/version", gotPath)
	}
	if info.Version != "v0.8.0" || info.Build != "abc123" || info.ReleaseChannel != "stable" || info.Outdated {
		t.Errorf("info = %+v", info)
	}
}

func TestPing_Non2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"maintenance"}`))
	}))
	t.Cleanup(srv.Close)

	_, err := NewClient(srv.URL).Ping(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T, want *APIError", err)
	}
	if apiErr.Status != http.StatusServiceUnavailable {
		t.Errorf("Status = %d, want 503", apiErr.Status)
	}
	if apiErr.Message != "maintenance" {
		t.Errorf("Message = %q, want maintenance", apiErr.Message)
	}
	if !errors.Is(err, ErrServer) {
		t.Errorf("errors.Is(err, ErrServer) = false")
	}
}

func TestPing_InvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>not json</html>"))
	}))
	t.Cleanup(srv.Close)

	_, err := NewClient(srv.URL).Ping(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T, want *APIError", err)
	}
	if !strings.Contains(apiErr.Message, "not valid JSON") {
		t.Errorf("Message = %q, want not valid JSON", apiErr.Message)
	}
}

func TestPing_ResponseTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat(" ", maxVersionBodyBytes+1)))
	}))
	t.Cleanup(srv.Close)

	_, err := NewClient(srv.URL).Ping(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %T, want *APIError", err)
	}
	if !strings.Contains(apiErr.Message, "size limit") {
		t.Errorf("Message = %q, want size limit", apiErr.Message)
	}
}

func TestPing_UnreachableRedactsURLPassword(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("alice", "supersecret")

	_, err = NewClient(u.String()).Ping(context.Background())
	var connectErr *ConnectError
	if !errors.As(err, &connectErr) {
		t.Fatalf("err = %T, want *ConnectError", err)
	}
	if connectErr.Kind != ConnectRefused {
		t.Errorf("Kind = %q, want %q", connectErr.Kind, ConnectRefused)
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Errorf("err leaks the URL password: %v", err)
	}
	if !strings.Contains(err.Error(), "alice:xxxxx@") {
		t.Errorf("err = %v, want the redacted URL", err)
	}
	unwrapped := errors.Unwrap(err)
	if unwrapped == nil {
		t.Fatal("errors.Unwrap(err) = nil, want the underlying URL error")
	}
	if strings.Contains(unwrapped.Error(), "supersecret") || strings.Contains(fmt.Sprintf("%+v", unwrapped), "supersecret") {
		t.Errorf("unwrapped error leaks the URL password: %v", unwrapped)
	}
	if strings.Contains(fmt.Sprintf("%+v", connectErr), "supersecret") {
		t.Errorf("ConnectError leaks the URL password: %+v", connectErr)
	}
}
