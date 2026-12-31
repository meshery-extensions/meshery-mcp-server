package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// PerformanceProfileSummary is the part of a Meshery performance profile the AI sees.
type PerformanceProfileSummary struct {
	ID            string `json:"id" jsonschema:"ID of the performance profile"`
	Name          string `json:"name" jsonschema:"Name of the performance profile"`
	LoadGenerator string `json:"load_generator,omitempty" jsonschema:"Load generator (e.g. nighthawk, fortio, wrk2)"`
	QPS           int    `json:"qps,omitempty" jsonschema:"Configured queries per second"`
}

// PerformanceRegistry is what the performance testing tools need from Meshery.
type PerformanceRegistry interface {
	ListPerformanceProfiles(ctx context.Context, search string, page, pageSize int) ([]PerformanceProfileSummary, error)
}

type performanceHandler struct {
	registry PerformanceRegistry
}

func performanceToolset(r PerformanceRegistry) toolset {
	h := &performanceHandler{registry: r}
	return toolset{
		name: "performance",
		tools: []toolEntry{
			newToolEntry(listPerformanceProfilesTool, h.listPerformanceProfiles),
		},
	}
}

// ListPerformanceProfilesIn is the input for list_performance_profiles.
type ListPerformanceProfilesIn struct {
	Search   string `json:"search,omitempty" jsonschema:"Optional substring to filter performance profile names"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

// ListPerformanceProfilesOut is the output of list_performance_profiles.
type ListPerformanceProfilesOut struct {
	Profiles []PerformanceProfileSummary `json:"profiles" jsonschema:"Matching Meshery performance profiles"`
}

var listPerformanceProfilesTool = &mcp.Tool{
	Name:        "list_performance_profiles",
	Description: "List Meshery performance test profiles (Nighthawk/Fortio/wrk2). " + notImplementedNote,
	Annotations: readOnly(),
}

func (h *performanceHandler) listPerformanceProfiles(ctx context.Context, _ *mcp.CallToolRequest, in ListPerformanceProfilesIn) (*mcp.CallToolResult, ListPerformanceProfilesOut, error) {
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
	profiles, err := h.registry.ListPerformanceProfiles(ctx, in.Search, page, pageSize)
	if err != nil {
		return nil, ListPerformanceProfilesOut{}, err
	}
	if profiles == nil {
		profiles = []PerformanceProfileSummary{}
	}
	return nil, ListPerformanceProfilesOut{Profiles: profiles}, nil
}
