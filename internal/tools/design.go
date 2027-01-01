package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// DesignSummary is the part of a Meshery design the AI sees.
type DesignSummary struct {
	ID         string `json:"id" jsonschema:"ID of the design"`
	Name       string `json:"name" jsonschema:"Name of the design"`
	Visibility string `json:"visibility,omitempty" jsonschema:"Visibility of the design (e.g. public, private)"`
	UpdatedAt  string `json:"updated_at,omitempty" jsonschema:"Last updated timestamp"`
}

// DesignRegistry is what the design tools need from Meshery.
type DesignRegistry interface {
	ListDesigns(ctx context.Context, search string, page, pageSize int) ([]DesignSummary, error)
}

type designHandler struct {
	registry   DesignRegistry
	components ComponentRegistry
}

func designToolset(r DesignRegistry) toolset {
	var comp ComponentRegistry
	if c, ok := r.(ComponentRegistry); ok {
		comp = c
	}
	h := &designHandler{registry: r, components: comp}
	return toolset{
		name: "designs",
		tools: []toolEntry{
			newToolEntry(listDesignsTool, h.listDesigns),
			newToolEntry(validateDesignTool, h.validateDesign),
		},
	}
}

// ListDesignsIn is the input for list_designs.
type ListDesignsIn struct {
	Search   string `json:"search,omitempty" jsonschema:"Optional substring to filter design names"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

// ListDesignsOut is the output of list_designs.
type ListDesignsOut struct {
	Designs []DesignSummary `json:"designs" jsonschema:"Matching Meshery designs"`
}

var listDesignsTool = &mcp.Tool{
	Name:        "list_designs",
	Description: "List Meshery designs, optionally filtered by name. " + notImplementedNote,
	Annotations: readOnly(),
}

func (h *designHandler) listDesigns(ctx context.Context, _ *mcp.CallToolRequest, in ListDesignsIn) (*mcp.CallToolResult, ListDesignsOut, error) {
	page, pageSize, err := paging(in.Page, in.PageSize)
	if err != nil {
		return nil, ListDesignsOut{}, err
	}
	designs, err := h.registry.ListDesigns(ctx, in.Search, page, pageSize)
	if err != nil {
		return nil, ListDesignsOut{}, fromRegistry(err, ErrListDesigns)
	}
	if designs == nil {
		designs = []DesignSummary{}
	}
	return nil, ListDesignsOut{Designs: designs}, nil
}
