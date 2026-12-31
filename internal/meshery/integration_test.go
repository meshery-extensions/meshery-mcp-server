//go:build integration

// Integration tests run against a real Meshery server. They are excluded
// from the default build; run them with:
//
//	MESHERY_API_TOKEN=... make integration-test
//
// MESHERY_SERVER_URL defaults to http://localhost:9081. See
// tests/integration/README.md for how to start a local Meshery.
package meshery_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/meshery-extensions/meshery-mcp-server/internal/meshery"
	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

func integrationRegistry(t *testing.T) (*meshery.Registry, context.Context) {
	t.Helper()
	token := os.Getenv("MESHERY_API_TOKEN")
	if token == "" {
		t.Skip("MESHERY_API_TOKEN not set; skipping integration test")
	}
	url := os.Getenv("MESHERY_SERVER_URL")
	if url == "" {
		url = "http://localhost:9081"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return meshery.NewRegistry(meshery.NewClient(url)), meshery.WithToken(ctx, token)
}

func TestIntegration_ListModels(t *testing.T) {
	r, ctx := integrationRegistry(t)
	models, err := r.ListModels(ctx, "", 1, 5)
	if err != nil {
		t.Fatalf("ListModels against real Meshery: %v", err)
	}
	if len(models) == 0 {
		t.Fatal("ListModels returned no models; is the Meshery registry seeded?")
	}
	// Round-trip: the first listed model must be fetchable by ID.
	id := models[0].ID.String()
	got, err := r.GetModel(ctx, id)
	if err != nil {
		t.Fatalf("GetModel(%q): %v", id, err)
	}
	if got.ID.String() != id {
		t.Fatalf("GetModel returned ID %q, want %q", got.ID.String(), id)
	}
}

func TestIntegration_ListRelationships(t *testing.T) {
	r, ctx := integrationRegistry(t)
	rels, err := r.ListRelationships(ctx, tools.RelationshipFilter{}, 1, 5)
	if err != nil {
		t.Fatalf("ListRelationships against real Meshery: %v", err)
	}
	if len(rels) == 0 {
		t.Fatal("ListRelationships returned none; is the Meshery registry seeded?")
	}
}

func TestIntegration_SearchComponents(t *testing.T) {
	r, ctx := integrationRegistry(t)
	const kind = "Deployment"
	const model = "kubernetes"

	components, err := r.SearchComponents(ctx, "", kind, model, 1, 5)
	if err != nil {
		t.Fatalf("SearchComponents against real Meshery: %v", err)
	}
	if len(components) == 0 {
		t.Fatalf("SearchComponents returned no components for kind %q in model %q; is the Meshery registry seeded?", kind, model)
	}
	for _, component := range components {
		if gotKind, gotModel := component.Component.Kind, component.ModelReference.Name; gotKind != kind || gotModel != model {
			t.Errorf("SearchComponents returned kind %q in model %q, want kind %q in model %q", gotKind, gotModel, kind, model)
		}
	}
}

func TestIntegration_GetComponent(t *testing.T) {
	r, ctx := integrationRegistry(t)
	const kind = "Deployment"
	const model = "kubernetes"

	components, err := r.SearchComponents(ctx, "", kind, model, 1, 5)
	if err != nil {
		t.Fatalf("SearchComponents against real Meshery: %v", err)
	}
	if len(components) == 0 {
		t.Fatalf("SearchComponents returned no components for kind %q in model %q; is the Meshery registry seeded?", kind, model)
	}
	// Round-trip: a searched component must be fetchable by ID with its schema.
	id := components[0].ID.String()
	got, err := r.GetComponent(ctx, id)
	if err != nil {
		t.Fatalf("GetComponent(%q): %v", id, err)
	}
	if got.ID.String() != id {
		t.Fatalf("GetComponent returned ID %q, want %q", got.ID.String(), id)
	}
	if got.Component.Schema == "" {
		t.Fatal("GetComponent returned an empty configuration schema; trim must not be set")
	}
}
