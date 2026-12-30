package tools

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
	componentv1beta3 "github.com/meshery/schemas/models/v1beta3/component"
)

const componentID = "5f4e2a1c-8d3b-4c6e-9a7f-1b2c3d4e5f60"

func podDefinition(t *testing.T) componentv1beta3.ComponentDefinition {
	t.Helper()
	return componentv1beta3.ComponentDefinition{
		ID:          mustUUID(t, componentID),
		DisplayName: "Pod",
		Description: "A group of containers",
		Component: componentv1beta3.Component{
			Kind:    "Pod",
			Version: "v1",
			Schema:  `{"type":"object"}`,
		},
		ModelReference: modelv1beta1.ModelReference{
			Name:  "kubernetes",
			Model: modelv1beta1.Model{Version: "v1.31.0"},
		},
	}
}

func TestComponentSummary(t *testing.T) {
	got := componentSummary(podDefinition(t))
	want := ComponentSummary{
		ID:           componentID,
		Kind:         "Pod",
		APIVersion:   "v1",
		DisplayName:  "Pod",
		Model:        "kubernetes",
		ModelVersion: "v1.31.0",
	}
	if got != want {
		t.Errorf("componentSummary = %+v, want %+v", got, want)
	}
}

func TestSearchComponents(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("empty query and filters skip the registry", func(t *testing.T) {
		for _, in := range []SearchComponentsIn{
			{},
			{Query: "   ", Kind: " ", Model: "\t"},
		} {
			fake := &fakeRegistry{}
			h := &componentHandler{registry: fake}

			_, _, err := h.searchComponents(context.Background(), nil, in)
			wantError(t, err, ErrRequiredArgumentCode, "query", "kind", "model")
			if fake.calls != 0 {
				t.Errorf("registry calls = %d, want 0", fake.calls)
			}
		}
	})

	t.Run("nil result becomes an empty list", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{}}

		_, out, err := h.searchComponents(context.Background(), nil, SearchComponentsIn{Query: "pod"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Components == nil || len(out.Components) != 0 {
			t.Errorf("Components = %#v, want empty non-nil slice", out.Components)
		}
	})

	t.Run("allows browsing by model or kind without query via MCP CallTool", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			args      map[string]any
			wantKind  string
			wantModel string
			wantPage  int
			wantSize  int
		}{
			{
				name:      "model only",
				args:      map[string]any{"model": "kubernetes"},
				wantModel: "kubernetes",
				wantPage:  1,
				wantSize:  defaultPageSize,
			},
			{
				name:     "kind only",
				args:     map[string]any{"kind": "Deployment"},
				wantKind: "Deployment",
				wantPage: 1,
				wantSize: defaultPageSize,
			},
			{
				name:      "kind and model with paging",
				args:      map[string]any{"kind": "Pod", "model": "kubernetes", "page": 2, "page_size": 10},
				wantKind:  "Pod",
				wantModel: "kubernetes",
				wantPage:  2,
				wantSize:  10,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				fake := &fakeRegistry{components: []componentv1beta3.ComponentDefinition{podDefinition(t)}}
				cs := connect(t, fake, protocolVersions[0])

				res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
					Name:      "search_components",
					Arguments: tc.args,
				})
				if err != nil {
					t.Fatalf("CallTool returned a protocol error: %v", err)
				}
				if res.IsError {
					t.Fatalf("CallTool returned tool error: %+v", res.Content)
				}
				if fake.gotQuery != "" || fake.gotKind != tc.wantKind || fake.gotModel != tc.wantModel ||
					fake.gotPage != tc.wantPage || fake.gotPageSize != tc.wantSize {
					t.Errorf("registry got query=%q kind=%q model=%q page=%d size=%d",
						fake.gotQuery, fake.gotKind, fake.gotModel, fake.gotPage, fake.gotPageSize)
				}
			})
		}
	})

	t.Run("passes filters and paging through and maps results", func(t *testing.T) {
		fake := &fakeRegistry{components: []componentv1beta3.ComponentDefinition{podDefinition(t)}}
		h := &componentHandler{registry: fake}

		in := SearchComponentsIn{Query: "pod", Kind: "Pod", Model: "kubernetes", Page: 2, PageSize: 10}
		_, out, err := h.searchComponents(context.Background(), nil, in)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.gotQuery != "pod" || fake.gotKind != "Pod" || fake.gotModel != "kubernetes" || fake.gotPage != 2 || fake.gotPageSize != 10 {
			t.Errorf("registry got query=%q kind=%q model=%q page=%d pageSize=%d",
				fake.gotQuery, fake.gotKind, fake.gotModel, fake.gotPage, fake.gotPageSize)
		}
		if len(out.Components) != 1 || out.Components[0].ID != componentID {
			t.Errorf("Components = %+v, want the mapped pod", out.Components)
		}
	})

	t.Run("wraps registry errors", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{err: errBoom}}

		_, _, err := h.searchComponents(context.Background(), nil, SearchComponentsIn{Query: "pod"})
		wantError(t, err, ErrSearchComponentsCode, "boom")
	})
}

func TestGetComponent(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("empty or whitespace id skips the registry", func(t *testing.T) {
		for _, in := range []GetComponentIn{{}, {ID: "   "}, {ID: " \t\n"}} {
			fake := &fakeRegistry{}
			h := &componentHandler{registry: fake}

			_, _, err := h.getComponent(context.Background(), nil, in)
			wantError(t, err, ErrRequiredArgumentCode, `"id"`)
			if fake.calls != 0 {
				t.Errorf("registry calls = %d for id=%q, want 0", fake.calls, in.ID)
			}
		}
	})

	t.Run("rejects whitespace id via MCP CallTool", func(t *testing.T) {
		fake := &fakeRegistry{}
		cs := connect(t, fake, protocolVersions[0])

		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "get_component",
			Arguments: map[string]any{"id": "   "},
		})
		if err != nil {
			t.Fatalf("CallTool returned a protocol error: %v", err)
		}
		if !res.IsError {
			t.Fatalf("expected tool error for whitespace id, got %+v", res.Content)
		}
		if fake.calls != 0 {
			t.Errorf("registry calls = %d, want 0", fake.calls)
		}
	})

	t.Run("returns summary, description and schema", func(t *testing.T) {
		fake := &fakeRegistry{component: podDefinition(t)}
		h := &componentHandler{registry: fake}

		_, out, err := h.getComponent(context.Background(), nil, GetComponentIn{ID: componentID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.gotID != componentID {
			t.Errorf("registry got id %q, want %q", fake.gotID, componentID)
		}
		if out.Component.Kind != "Pod" || out.Description != "A group of containers" || out.Schema != `{"type":"object"}` {
			t.Errorf("out = %+v", out)
		}
	})

	t.Run("wraps registry errors", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{err: errBoom}}

		_, _, err := h.getComponent(context.Background(), nil, GetComponentIn{ID: "c1"})
		wantError(t, err, ErrGetComponentCode, `"c1"`, "boom")
	})
}
