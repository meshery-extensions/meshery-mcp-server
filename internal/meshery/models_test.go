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
		}, "HTTP 500: database is locked"},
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
	// The token starts before the end of the shown text and ends after it.
	m := testModels(t, func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("token")
		http.Error(w, "bad token "+c.Value+strings.Repeat(".", maxErrorText-30)+c.Value, http.StatusInternalServerError)
	})
	_, err := m.ListModels(WithToken(context.Background(), "secret-token"), "", 1, 25)
	if err == nil || !strings.Contains(err.Error(), "bad token [REDACTED].") {
		t.Fatalf("err = %v, want the token redacted", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("err shows part of the token: %v", err)
	}
	if len(err.Error()) > maxErrorText+50 {
		t.Errorf("err has %d characters", len(err.Error()))
	}
}
