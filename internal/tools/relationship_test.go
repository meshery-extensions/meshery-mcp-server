package tools

import (
	"context"
	"errors"
	"testing"

	relationshipv1alpha3 "github.com/meshery/schemas/models/v1alpha3/relationship"
	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRelationshipSummary(t *testing.T) {
	description := "A parent contains its children"
	r := relationshipv1alpha3.RelationshipDefinition{
		ID:               mustUUID(t, "11111111-2222-4333-8444-555555555555"),
		Kind:             relationshipv1alpha3.Hierarchical,
		RelationshipType: "parent",
		SubType:          "inventory",
		Model:            modelv1beta1.ModelReference{Name: "kubernetes"},
		Metadata:         &relationshipv1alpha3.RelationshipMetadata{Description: &description},
	}

	got := relationshipSummary(r)
	want := RelationshipSummary{
		ID:          "11111111-2222-4333-8444-555555555555",
		Kind:        "hierarchical",
		Type:        "parent",
		SubType:     "inventory",
		Model:       "kubernetes",
		Description: description,
	}
	if got != want {
		t.Errorf("relationshipSummary = %+v, want %+v", got, want)
	}

	// A definition without metadata must not panic.
	r.Metadata = nil
	if got := relationshipSummary(r); got.Description != "" {
		t.Errorf("Description = %q, want empty", got.Description)
	}
}

func TestListRelationships(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("nil result becomes an empty list", func(t *testing.T) {
		h := &relationshipHandler{registry: &fakeRegistry{}}

		_, out, err := h.listRelationships(context.Background(), nil, ListRelationshipsIn{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Relationships == nil || len(out.Relationships) != 0 {
			t.Errorf("Relationships = %#v, want empty non-nil slice", out.Relationships)
		}
	})

	t.Run("passes filters and paging through", func(t *testing.T) {
		fake := &fakeRegistry{}
		h := &relationshipHandler{registry: fake}

		in := ListRelationshipsIn{
			Model:    "kubernetes",
			Kind:     "hierarchical",
			Type:     "parent",
			SubType:  "inventory",
			Page:     2,
			PageSize: 10,
		}
		if _, _, err := h.listRelationships(context.Background(), nil, in); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		wantFilter := RelationshipFilter{
			Model:   "kubernetes",
			Kind:    "hierarchical",
			Type:    "parent",
			SubType: "inventory",
		}
		if fake.gotRelFilter != wantFilter || fake.gotPage != 2 || fake.gotPageSize != 10 {
			t.Errorf("registry got filter=%+v page=%d pageSize=%d, want %+v page=2 pageSize=10",
				fake.gotRelFilter, fake.gotPage, fake.gotPageSize, wantFilter)
		}
	})

	t.Run("accepts filters and paging via MCP CallTool", func(t *testing.T) {
		fake := &fakeRegistry{}
		cs := connect(t, fake, protocolVersions[0])

		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "list_relationships",
			Arguments: map[string]any{
				"model":     "kubernetes",
				"kind":      "edge",
				"type":      "non-binding",
				"sub_type":  "network",
				"page":      3,
				"page_size": 50,
			},
		})
		if err != nil {
			t.Fatalf("CallTool returned a protocol error: %v", err)
		}
		if res.IsError {
			t.Fatalf("CallTool returned tool error: %+v", res.Content)
		}
		wantFilter := RelationshipFilter{
			Model:   "kubernetes",
			Kind:    "edge",
			Type:    "non-binding",
			SubType: "network",
		}
		if fake.gotRelFilter != wantFilter || fake.gotPage != 3 || fake.gotPageSize != 50 {
			t.Errorf("registry got filter=%+v page=%d pageSize=%d, want %+v page=3 pageSize=50",
				fake.gotRelFilter, fake.gotPage, fake.gotPageSize, wantFilter)
		}
	})

	t.Run("wraps registry errors", func(t *testing.T) {
		h := &relationshipHandler{registry: &fakeRegistry{err: errBoom}}

		_, _, err := h.listRelationships(context.Background(), nil, ListRelationshipsIn{})
		wantError(t, err, ErrListRelationshipsCode, "boom")
	})
}
