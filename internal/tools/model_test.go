package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	categoryv1beta1 "github.com/meshery/schemas/models/v1beta1/category"
	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
)

const modelID = "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

func kubernetesModel(t *testing.T) modelv1beta1.ModelDefinition {
	t.Helper()
	return modelv1beta1.ModelDefinition{
		ID:                 mustUUID(t, modelID),
		Name:               "kubernetes",
		DisplayName:        "Kubernetes",
		Description:        "Container orchestration",
		Model:              modelv1beta1.Model{Version: "v1.31.0"},
		Category:           categoryv1beta1.CategoryDefinition{Name: "Orchestration & Management"},
		ComponentsCount:    3,
		RelationshipsCount: 2,
	}
}

func TestModelSummary(t *testing.T) {
	got := modelSummary(kubernetesModel(t))
	want := ModelSummary{
		ID:          modelID,
		Name:        "kubernetes",
		DisplayName: "Kubernetes",
		Version:     "v1.31.0",
		Category:    "Orchestration & Management",
	}
	if got != want {
		t.Errorf("modelSummary = %+v, want %+v", got, want)
	}
}

// TestListTools_Paging checks that every list tool reads page and page_size
// the same way, so a client can reuse one set of arguments across them.
func TestListTools_Paging(t *testing.T) {
	ctx := context.Background()
	listTools := map[string]func(r *fakeRegistry, page, pageSize int) error{
		"list_models": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&modelHandler{registry: r}).listModels(ctx, nil, ListModelsIn{Page: page, PageSize: pageSize})
			return err
		},
		"list_designs": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&designHandler{registry: r}).listDesigns(ctx, nil, ListDesignsIn{Page: page, PageSize: pageSize})
			return err
		},
		"list_connections": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&connectionHandler{registry: r}).listConnections(ctx, nil, ListConnectionsIn{Page: page, PageSize: pageSize})
			return err
		},
		"list_environments": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&environmentHandler{registry: r}).listEnvironments(ctx, nil, ListEnvironmentsIn{Page: page, PageSize: pageSize})
			return err
		},
		"list_relationships": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&relationshipHandler{registry: r}).listRelationships(ctx, nil, ListRelationshipsIn{Page: page, PageSize: pageSize})
			return err
		},
		"search_components": func(r *fakeRegistry, page, pageSize int) error {
			_, _, err := (&componentHandler{registry: r}).searchComponents(ctx, nil, SearchComponentsIn{Model: "kubernetes", Page: page, PageSize: pageSize})
			return err
		},
	}
	tests := []struct {
		name               string
		page, pageSize     int
		wantPage, wantSize int
		wantErr            string // argument named in the error; "" = expect success
	}{
		{name: "defaults", wantPage: 1, wantSize: defaultPageSize},
		{name: "page 1 is the first page", page: 1, pageSize: 10, wantPage: 1, wantSize: 10},
		{name: "explicit values", page: 2, pageSize: 10, wantPage: 2, wantSize: 10},
		{name: "page size is capped", pageSize: 500, wantPage: 1, wantSize: maxPageSize},
		{name: "negative page", page: -1, wantErr: "page"},
		{name: "negative page size", pageSize: -1, wantErr: "page_size"},
	}
	for tool, call := range listTools {
		for _, tt := range tests {
			t.Run(tool+"/"+tt.name, func(t *testing.T) {
				fake := &fakeRegistry{}
				err := call(fake, tt.page, tt.pageSize)
				if tt.wantErr != "" {
					wantError(t, err, ErrNegativeArgumentCode, `"`+tt.wantErr+`"`)
					if fake.calls != 0 {
						t.Errorf("registry calls = %d, want 0", fake.calls)
					}
					return
				}
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if fake.gotPage != tt.wantPage || fake.gotPageSize != tt.wantSize {
					t.Errorf("registry got page=%d page_size=%d, want %d/%d",
						fake.gotPage, fake.gotPageSize, tt.wantPage, tt.wantSize)
				}
			})
		}
	}
}

func TestListTools_PageSizeArgumentName(t *testing.T) {
	for name, in := range map[string]any{
		"list_models":        ListModelsIn{PageSize: 5},
		"list_designs":       ListDesignsIn{PageSize: 5},
		"list_connections":   ListConnectionsIn{PageSize: 5},
		"list_environments":  ListEnvironmentsIn{PageSize: 5},
		"list_relationships": ListRelationshipsIn{PageSize: 5},
		"search_components":  SearchComponentsIn{PageSize: 5},
	} {
		b, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"page_size":5`) {
			t.Errorf("%s input = %s, want a page_size argument", name, b)
		}
	}
}

func TestListModels_NilBecomesEmpty(t *testing.T) {
	h := &modelHandler{registry: &fakeRegistry{}}

	_, out, err := h.listModels(context.Background(), nil, ListModelsIn{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Models == nil || len(out.Models) != 0 {
		t.Errorf("Models = %#v, want empty non-nil slice", out.Models)
	}
}

func TestGetModel(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("empty or whitespace id skips the registry", func(t *testing.T) {
		for _, in := range []GetModelIn{{}, {ID: "   "}, {ID: " \t\n"}} {
			fake := &fakeRegistry{}
			h := &modelHandler{registry: fake}

			_, _, err := h.getModel(context.Background(), nil, in)
			wantError(t, err, ErrRequiredArgumentCode, `"id"`)
			if fake.calls != 0 {
				t.Errorf("registry calls = %d for id=%q, want 0", fake.calls, in.ID)
			}
		}
	})

	t.Run("returns summary, description and counts", func(t *testing.T) {
		h := &modelHandler{registry: &fakeRegistry{model: kubernetesModel(t)}}

		_, out, err := h.getModel(context.Background(), nil, GetModelIn{ID: modelID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Model.Name != "kubernetes" || out.Description != "Container orchestration" ||
			out.ComponentsCount != 3 || out.RelationshipsCount != 2 {
			t.Errorf("out = %+v", out)
		}
	})

	t.Run("wraps registry errors", func(t *testing.T) {
		h := &modelHandler{registry: &fakeRegistry{err: errBoom}}

		_, _, err := h.getModel(context.Background(), nil, GetModelIn{ID: "m1"})
		wantError(t, err, ErrGetModelCode, `"m1"`, "boom")
	})
}
