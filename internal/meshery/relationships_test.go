package meshery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

func TestListRelationships(t *testing.T) {
	tests := []struct {
		name   string
		filter tools.RelationshipFilter
		want   string
	}{
		{"no filter", tools.RelationshipFilter{}, "/api/registry/relationships?page=1&pagesize=25"},
		{
			"every filter",
			tools.RelationshipFilter{Model: "kubernetes", Kind: "hierarchical", Type: "parent", SubType: "inventory"},
			"/api/registry/models/kubernetes/relationships?kind=hierarchical&page=1&pagesize=25&subType=inventory&type=parent",
		},
		{
			"model name stays one path segment",
			tools.RelationshipFilter{Model: "../a b?c"},
			"/api/registry/models/..%2Fa%20b%3Fc/relationships?page=1&pagesize=25",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got = r.RequestURI
				_, _ = w.Write([]byte(`{"relationships":[{"kind":"hierarchical","type":"parent","subType":"inventory",` +
					`"model":{"name":"kubernetes"},"metadata":{"description":"A parent contains its children"}}]}`))
			}))
			t.Cleanup(srv.Close)
			r := &Relationships{client: NewClient(srv.URL)}

			relationships, err := r.ListRelationships(context.Background(), tt.filter, 2, 25)
			if err != nil {
				t.Fatal(err)
			}
			if len(relationships) != 1 || relationships[0].SubType != "inventory" || relationships[0].Model.Name != "kubernetes" {
				t.Errorf("relationships = %+v", relationships)
			}
			if got != tt.want {
				t.Errorf("request = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestListRelationships_DotModel(t *testing.T) {
	r := &Relationships{client: NewClient("http://127.0.0.1:0")}
	for _, model := range []string{".", ".."} {
		_, err := r.ListRelationships(context.Background(), tools.RelationshipFilter{Model: model}, 1, 25)
		if err == nil || err.Error() != `"`+model+`" is not a model name` {
			t.Errorf("model %q: err = %v", model, err)
		}
	}
}
