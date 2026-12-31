package meshery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchComponents(t *testing.T) {
	const paging = "page=1&pagesize=25"
	tests := []struct {
		name               string
		query, kind, model string
		want               string // empty when Meshery must not be asked
	}{
		{"query", "deploy", "", "", "/api/registry/components/deploy?" + paging + "&search=true&trim=true"},
		{"query in a model", "deploy", "", "kubernetes", "/api/registry/components/deploy?model=kubernetes&" + paging + "&search=true&trim=true"},
		{"kind", "", "Deployment", "", "/api/registry/components/Deployment?" + paging + "&trim=true"},
		{"every filter", "DEPLOY", "Deployment", "kubernetes", "/api/registry/components/Deployment?model=kubernetes&" + paging + "&trim=true"},
		{"model", " ", "", "kubernetes", "/api/registry/models/kubernetes/components?" + paging + "&trim=true"},
		{"escaped", "AWS a?b", "", "", "/api/registry/components/AWS%20a%3Fb?" + paging + "&search=true&trim=true"},
		{"kind without the query", "pod", "Deployment", "", ""},
		{"slash", "apps/v1", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.RequestURI
				_, _ = w.Write([]byte(`{"components":[{"displayName":"Deployment","component":{"kind":"Deployment","version":"apps/v1","schema":""},` +
					`"modelReference":{"name":"kubernetes","model":{"version":"v1.35.0"}}}]}`))
			}))
			t.Cleanup(srv.Close)
			c := &Components{client: NewClient(srv.URL)}

			components, err := c.SearchComponents(context.Background(), tt.query, tt.kind, tt.model, 2, 25)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("request = %q, want %q", got, tt.want)
			}
			if tt.want == "" {
				if len(components) != 0 {
					t.Errorf("components = %+v, want none", components)
				}
				return
			}
			if len(components) != 1 || components[0].Component.Kind != "Deployment" || components[0].ModelReference.Model.Version != "v1.35.0" {
				t.Errorf("components = %+v", components)
			}
		})
	}
}

func TestSearchComponents_DotSegment(t *testing.T) {
	c := &Components{client: NewClient("http://127.0.0.1:0")}
	if _, err := c.SearchComponents(context.Background(), "..", "", "", 1, 25); err == nil || err.Error() != `".." is not a component kind` {
		t.Errorf("query: err = %v", err)
	}
	if _, err := c.SearchComponents(context.Background(), "", "", "..", 1, 25); err == nil || err.Error() != `".." is not a model name` {
		t.Errorf("model: err = %v", err)
	}
}

func TestGetComponent(t *testing.T) {
	const componentID = "5f4e2a1c-8d3b-4c6e-9a7f-1b2c3d4e5f60"
	const body = `{"components":[{"displayName":"Deployment","component":{"kind":"Deployment","version":"apps/v1","schema":"{\"type\":\"object\"}"},` +
		`"modelReference":{"name":"kubernetes","model":{"version":"v1.35.0"}}}]}`

	t.Run("asks for the component by ID and keeps the schema", func(t *testing.T) {
		var got string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.RequestURI
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)

		c := &Components{client: NewClient(srv.URL)}
		component, err := c.GetComponent(context.Background(), componentID)
		if err != nil {
			t.Fatal(err)
		}
		if want := "/api/registry/components?id=" + componentID; got != want {
			t.Errorf("request = %q, want %q", got, want)
		}
		if strings.Contains(got, "trim") {
			t.Errorf("request = %q, must not ask Meshery to trim the schema", got)
		}
		if component.Component.Kind != "Deployment" || component.Component.Schema != `{"type":"object"}` ||
			component.ModelReference.Model.Version != "v1.35.0" {
			t.Errorf("component = %+v", component)
		}
	})

	t.Run("no component with the ID", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"components":[]}`))
		}))
		t.Cleanup(srv.Close)

		c := &Components{client: NewClient(srv.URL)}
		_, err := c.GetComponent(context.Background(), componentID)
		if !errors.Is(err, errComponentNotFound) {
			t.Errorf("err = %v, want errComponentNotFound", err)
		}
	})
}
