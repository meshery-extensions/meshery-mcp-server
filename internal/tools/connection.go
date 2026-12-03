package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ConnectionSummary is the part of a Meshery Kubernetes connection the AI sees.
type ConnectionSummary struct {
	ID     string `json:"id" jsonschema:"ID of the connection"`
	Name   string `json:"name" jsonschema:"Name of the connection"`
	Kind   string `json:"kind,omitempty" jsonschema:"Connection kind (e.g. kubernetes)"`
	Status string `json:"status,omitempty" jsonschema:"Current connection status"`
}

// ConnectionRegistry is what the connection tools need from Meshery.
type ConnectionRegistry interface {
	ListConnections(ctx context.Context, search string, page, pageSize int) ([]ConnectionSummary, error)
}

type connectionHandler struct {
	registry ConnectionRegistry
}

func connectionToolset(r ConnectionRegistry) toolset {
	h := &connectionHandler{registry: r}
	return toolset{
		name: "connections",
		tools: []toolEntry{
			newToolEntry(listConnectionsTool, h.listConnections),
		},
	}
}

// ListConnectionsIn is the input for list_connections.
type ListConnectionsIn struct {
	Search   string `json:"search,omitempty" jsonschema:"Optional substring to filter connection names"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

// ListConnectionsOut is the output of list_connections.
type ListConnectionsOut struct {
	Connections []ConnectionSummary `json:"connections" jsonschema:"Matching Meshery Kubernetes connections"`
}

var listConnectionsTool = &mcp.Tool{
	Name:        "list_connections",
	Description: "List Kubernetes cluster connections registered in Meshery. " + notImplementedNote,
	Annotations: readOnly(),
}

func (h *connectionHandler) listConnections(ctx context.Context, _ *mcp.CallToolRequest, in ListConnectionsIn) (*mcp.CallToolResult, ListConnectionsOut, error) {
	page := in.Page
	if page < 1 {
		page = 1
	}
	pageSize := in.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	} else if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	conns, err := h.registry.ListConnections(ctx, in.Search, page, pageSize)
	if err != nil {
		return nil, ListConnectionsOut{}, err
	}
	if conns == nil {
		conns = []ConnectionSummary{}
	}
	return nil, ListConnectionsOut{Connections: conns}, nil
}
