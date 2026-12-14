package tools

import (
	"context"
	"strings"

	relationshipv1alpha3 "github.com/meshery/schemas/models/v1alpha3/relationship"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// RelationshipFilter narrows the relationships returned by ListRelationships.
// Empty fields match any value.
type RelationshipFilter struct {
	Model   string
	Kind    string
	Type    string
	SubType string
}

// RelationshipRegistry is what the relationship tools need from Meshery.
type RelationshipRegistry interface {
	// ListRelationships returns one page of relationship definitions matching filter.
	ListRelationships(ctx context.Context, filter RelationshipFilter, page, pageSize int) ([]relationshipv1alpha3.RelationshipDefinition, error)
}

type relationshipHandler struct {
	registry RelationshipRegistry
}

func relationshipToolset(r RelationshipRegistry) toolset {
	h := &relationshipHandler{registry: r}
	return toolset{
		name: "relationships",
		tools: []toolEntry{
			newToolEntry(listRelationshipsTool, h.listRelationships),
		},
	}
}

// RelationshipSummary is the part of a relationship definition the AI sees.
type RelationshipSummary struct {
	ID          string `json:"id" jsonschema:"ID of the relationship"`
	Kind        string `json:"kind" jsonschema:"kind of relationship: hierarchical, edge or sibling"`
	Type        string `json:"type" jsonschema:"type of the relationship within its kind"`
	SubType     string `json:"subType" jsonschema:"subtype of the relationship"`
	Model       string `json:"model" jsonschema:"name of the Meshery model that defines the relationship"`
	Description string `json:"description" jsonschema:"what the relationship means"`
}

func relationshipSummary(r relationshipv1alpha3.RelationshipDefinition) RelationshipSummary {
	s := RelationshipSummary{
		ID:      r.ID.String(),
		Kind:    string(r.Kind),
		Type:    r.RelationshipType,
		SubType: r.SubType,
		Model:   r.Model.Name,
	}
	if r.Metadata != nil && r.Metadata.Description != nil {
		s.Description = *r.Metadata.Description
	}
	return s
}

var listRelationshipsTool = &mcp.Tool{
	Name:        "list_relationships",
	Title:       "List relationships",
	Description: "List the relationships components can have, such as hierarchical or edge relationships. " + notImplementedNote,
	Annotations: readOnly(),
}

type ListRelationshipsIn struct {
	Model    string `json:"model,omitempty" jsonschema:"only return relationships of the Meshery model with this name, for example kubernetes"`
	Kind     string `json:"kind,omitempty" jsonschema:"only return relationships of this kind, for example hierarchical, edge, or sibling"`
	Type     string `json:"type,omitempty" jsonschema:"only return relationships of this type, for example parent, binding, or non-binding"`
	SubType  string `json:"sub_type,omitempty" jsonschema:"only return relationships of this subtype, for example inventory, network, or mount"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

type ListRelationshipsOut struct {
	Relationships []RelationshipSummary `json:"relationships" jsonschema:"relationship definitions"`
}

func (h *relationshipHandler) listRelationships(ctx context.Context, _ *mcp.CallToolRequest, in ListRelationshipsIn) (*mcp.CallToolResult, ListRelationshipsOut, error) {
	page, pageSize, err := paging(in.Page, in.PageSize)
	if err != nil {
		return nil, ListRelationshipsOut{}, err
	}
	filter := RelationshipFilter{
		Model:   strings.TrimSpace(in.Model),
		Kind:    strings.TrimSpace(in.Kind),
		Type:    strings.TrimSpace(in.Type),
		SubType: strings.TrimSpace(in.SubType),
	}
	relationships, err := h.registry.ListRelationships(ctx, filter, page, pageSize)
	if err != nil {
		return nil, ListRelationshipsOut{}, fromRegistry(err, ErrListRelationships)
	}
	out := ListRelationshipsOut{Relationships: make([]RelationshipSummary, 0, len(relationships))}
	for _, r := range relationships {
		out.Relationships = append(out.Relationships, relationshipSummary(r))
	}
	return nil, out, nil
}
