package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// EnvironmentSummary is the part of a Meshery environment the AI sees.
type EnvironmentSummary struct {
	ID          string `json:"id" jsonschema:"ID of the environment"`
	Name        string `json:"name" jsonschema:"Name of the environment"`
	Description string `json:"description,omitempty" jsonschema:"Description of the environment"`
}

// EnvironmentRegistry is what the environment tools need from Meshery.
type EnvironmentRegistry interface {
	ListEnvironments(ctx context.Context, search string, page, pageSize int) ([]EnvironmentSummary, error)
}

type environmentHandler struct {
	registry EnvironmentRegistry
}

func environmentToolset(r EnvironmentRegistry) toolset {
	h := &environmentHandler{registry: r}
	return toolset{
		name: "environments",
		tools: []toolEntry{
			newToolEntry(listEnvironmentsTool, h.listEnvironments),
		},
	}
}

// ListEnvironmentsIn is the input for list_environments.
type ListEnvironmentsIn struct {
	Search   string `json:"search,omitempty" jsonschema:"Optional substring to filter environment names"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

// ListEnvironmentsOut is the output of list_environments.
type ListEnvironmentsOut struct {
	Environments []EnvironmentSummary `json:"environments" jsonschema:"Matching Meshery environments"`
}

var listEnvironmentsTool = &mcp.Tool{
	Name:        "list_environments",
	Description: "List Meshery environments, optionally filtered by name. " + notImplementedNote,
	Annotations: readOnly(),
}

func (h *environmentHandler) listEnvironments(ctx context.Context, _ *mcp.CallToolRequest, in ListEnvironmentsIn) (*mcp.CallToolResult, ListEnvironmentsOut, error) {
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
	envs, err := h.registry.ListEnvironments(ctx, in.Search, page, pageSize)
	if err != nil {
		return nil, ListEnvironmentsOut{}, err
	}
	if envs == nil {
		envs = []EnvironmentSummary{}
	}
	return nil, ListEnvironmentsOut{Environments: envs}, nil
}
