package meshery

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestNewAPIError_StatusCategories(t *testing.T) {
	tests := []struct {
		status   int
		wantKind error
	}{
		{http.StatusBadRequest, ErrValidation},
		{http.StatusUnprocessableEntity, ErrValidation},
		{http.StatusNotFound, ErrNotFound},
		{http.StatusConflict, ErrConflict},
		{http.StatusInternalServerError, ErrServer},
		{http.StatusServiceUnavailable, ErrServer},
		{http.StatusTeapot, nil},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			err := newAPIError(http.MethodGet, "/api/resource?token=secret", tt.status, []byte(`{"error":"boom"}`), "")
			if err.Status != tt.status {
				t.Errorf("Status = %d, want %d", err.Status, tt.status)
			}
			if err.Path != "/api/resource" {
				t.Errorf("Path = %q, want %q", err.Path, "/api/resource")
			}
			if strings.Contains(err.Error(), "token=secret") {
				t.Errorf("Error() includes the query string: %v", err)
			}
			if tt.wantKind != nil {
				if !errors.Is(err, tt.wantKind) {
					t.Errorf("errors.Is(err, %v) = false, want true", tt.wantKind)
				}
				if !errors.Is(err, error(err)) {
					t.Errorf("errors.Is(err, err) = false")
				}
			} else {
				for _, kind := range []error{ErrValidation, ErrNotFound, ErrConflict, ErrServer} {
					if errors.Is(err, kind) {
						t.Errorf("errors.Is(err, %v) = true, want false", kind)
					}
				}
			}
		})
	}
}

func TestNewAPIError_RedactsToken(t *testing.T) {
	const token = "s3cr3t"
	t.Run("plain text", func(t *testing.T) {
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusInternalServerError, []byte("failed for "+token), token)
		if strings.Contains(err.Message, token) || strings.Contains(err.Error(), token) {
			t.Errorf("err leaks token: %+v / %v", err, err)
		}
		if !strings.Contains(err.Message, "[REDACTED]") {
			t.Errorf("Message = %q, want [REDACTED]", err.Message)
		}
	})

	t.Run("JSON diagnostic fields", func(t *testing.T) {
		body := []byte(`{"error":"failed for ` + token + `","code":"code-` + token + `",` +
			`"probableCause":["cause ` + token + `"],"suggestedRemediation":["fix ` + token + `"]}`)
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusInternalServerError, body, token)
		if strings.Contains(err.Error(), token) {
			t.Errorf("err leaks token: %v", err)
		}
		for name, value := range map[string]string{
			"Message": err.Message,
			"Code":    err.Code,
			"Cause":   err.Causes[0],
			"Remedy":  err.Remedies[0],
		} {
			if !strings.Contains(value, "[REDACTED]") {
				t.Errorf("%s = %q, want [REDACTED]", name, value)
			}
		}
	})

	t.Run("JSON escaped token", func(t *testing.T) {
		const escapedToken = `a"b`
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusBadRequest, []byte(`{"error":"x a\"b y"}`), escapedToken)
		if strings.Contains(err.Error(), escapedToken) || strings.Contains(err.Message, escapedToken) {
			t.Errorf("err leaks token: %v", err)
		}
		if !strings.Contains(err.Message, "[REDACTED]") {
			t.Errorf("Message = %q, want [REDACTED]", err.Message)
		}
	})

	t.Run("unsupported JSON shape uses status text", func(t *testing.T) {
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusInternalServerError, []byte(`{"other":"secret-token"}`), "secret-token")
		if err.Message != http.StatusText(http.StatusInternalServerError) {
			t.Errorf("Message = %q, want status text", err.Message)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("err leaks body: %v", err)
		}
	})

	t.Run("valid JSON with mismatched diagnostic types uses status text", func(t *testing.T) {
		body := []byte(`{"error":"failed for secret-token","code":123,"probableCause":"not-an-array"}`)
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusInternalServerError, body, "secret-token")
		if err.Message != http.StatusText(http.StatusInternalServerError) {
			t.Errorf("Message = %q, want status text", err.Message)
		}
		for _, text := range []string{"secret", "failed for", "not-an-array"} {
			if strings.Contains(err.Error(), text) {
				t.Errorf("err leaks valid JSON body (%q): %v", text, err)
			}
		}
	})

	t.Run("valid JSON with escaped token in unknown field uses status text", func(t *testing.T) {
		const token = "secret-token"
		body := []byte(`{"other":"secret\u002dtoken"}`)
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusInternalServerError, body, token)
		if err.Message != http.StatusText(http.StatusInternalServerError) {
			t.Errorf("Message = %q, want status text", err.Message)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("err leaks body: %v", err)
		}
	})

	t.Run("empty body uses status text", func(t *testing.T) {
		err := newAPIError(http.MethodGet, "/api/resource", http.StatusNotFound, nil, "")
		if err.Message != "" {
			t.Errorf("Message = %q, want empty", err.Message)
		}
		if !strings.Contains(err.Error(), "HTTP 404: Not Found") {
			t.Errorf("Error() = %q, want status text", err.Error())
		}
	})
}

func TestRedact(t *testing.T) {
	if got := redact("token", "  before token after  "); got != "before [REDACTED] after" {
		t.Errorf("redact = %q", got)
	}
	if got := redact("", "  keep me  "); got != "keep me" {
		t.Errorf("redact empty token = %q", got)
	}
}
