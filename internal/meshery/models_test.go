package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testModels(t *testing.T, h http.HandlerFunc) *Models {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Models{client: NewClient(srv.URL)}
}

func TestListModels(t *testing.T) {
	var got *http.Request
	m := testModels(t, func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`{"models":[{"name":"kubernetes","displayName":"Kubernetes",` +
			`"model":{"version":"v1.38.0"},"components_count":10,"relationships_count":3}]}`))
	})

	models, err := m.ListModels(WithToken(context.Background(), "abc"), "kube", 2, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Name != "kubernetes" || models[0].Model.Version != "v1.38.0" || models[0].ComponentsCount != 10 {
		t.Errorf("models = %+v", models)
	}
	if want := "/api/registry/models?page=1&pagesize=25&search=kube"; got.URL.String() != want {
		t.Errorf("request = %s, want %s", got.URL, want)
	}
	if c, err := got.Cookie("token"); err != nil || c.Value != "abc" {
		t.Errorf("token cookie = %v, %v", c, err)
	}
}

func TestGetModel_NotFound(t *testing.T) {
	m := testModels(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"totalCount":0,"models":[]}`))
	})
	if _, err := m.GetModel(context.Background(), "m1"); err != errModelNotFound {
		t.Errorf("err = %v, want %v", err, errModelNotFound)
	}
}

func TestListModels_Errors(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"login redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/provider", http.StatusFound)
		}, "asks for a login"},
		{"provider login redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://cloud.example.com/login?ref=x", http.StatusFound)
		}, "asks for a login"},
		{"other redirect", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://user:pw@meshery.example.com/api/registry/models?token=x", http.StatusMovedPermanently)
		}, "redirects to https://meshery.example.com/api/registry/models (HTTP 301): check MESHERY_SERVER_URL"},
		{"redirect without a target", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusFound)
		}, "redirects to an unknown address"},
		{"unauthorized", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}, "asks for a login"},
		{"server error", func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "database is locked", http.StatusInternalServerError)
		}, "HTTP 500 Internal Server Error"},
		{"not JSON", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html>"))
		}, "invalid reply"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := testModels(t, tt.handler).ListModels(context.Background(), "", 1, 25)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestListModels_ErrorHidesToken(t *testing.T) {
	const token = "secret-token"
	location := func(target string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusFound)
		}
	}
	reply := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}
	}
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"redirect path", location("/moved/secret-token/"), "not shown"},
		{"encoded redirect path", location("/moved/secret%2Dtoken/"), "not shown"},
		{"twice encoded redirect path", location("/moved/secret%252Dtoken/"), "not shown"},
		{"JSON-escaped redirect path", location(`/moved/secret\u002dtoken/`), "not shown"},
		{"redirect path encoded many times", location("/moved/%" + strings.Repeat("25", 100_000) + "2Dtoken"), "not shown"},
		{"redirect host", location("https://secret-token.example.com/moved"), "not shown"},
		{"malformed redirect", location("https://example.com/%zz?token=secret-token"), "malformed reply"},
		{"plain body", reply(http.StatusInternalServerError, "bad token secret-token"), "HTTP 500"},
		{"JSON-escaped body", reply(http.StatusInternalServerError, `{"error":"bad token secret\u002dtoken"}`), "HTTP 500"},
		{"truncated body", reply(http.StatusInternalServerError, strings.Repeat(" ", 64<<10-6)+token), "HTTP 500"},
		{"invalid reply", reply(http.StatusOK, `{"models":[{"id":"secret-token"}]}`), "invalid reply"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := testModels(t, tt.handler).ListModels(WithToken(context.Background(), token), "", 1, 25)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Errorf("err shows part of the token: %v", err)
			}
		})
	}
}

func TestListModels_ConnectionError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	m := &Models{client: NewClient(srv.URL)}
	if _, err := m.ListModels(context.Background(), "", 1, 25); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("err = %v, want the connection error", err)
	}
}
