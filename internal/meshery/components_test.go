package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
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
