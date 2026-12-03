// Package resources implements the MCP resources the server exposes.
package resources

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Resources struct{}

// Register adds Meshery's MCP resources (MeshSync topology and runtime health) to s and returns their URIs.
func Register(s *mcp.Server) ([]string, error) {
	if s == nil {
		return nil, fmt.Errorf("resources: mcp server is required")
	}

	defs := []struct {
		res     *mcp.Resource
		handler mcp.ResourceHandler
	}{
		{
			res: &mcp.Resource{
				URI:         "meshery://meshsync/topology",
				Name:        "meshsync_topology",
				Description: "Live infrastructure topology discovered via MeshSync.",
				MIMEType:    "application/json",
			},
			handler: func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{
					Contents: []*mcp.ResourceContents{
						{
							URI:      req.Params.URI,
							MIMEType: "application/json",
							Text:     `{"status":"not_connected","resources":[]}`,
						},
					},
				}, nil
			},
		},
		{
			res: &mcp.Resource{
				URI:         "meshery://runtime/health",
				Name:        "runtime_health",
				Description: "Runtime resource discovery and Meshery server health status.",
				MIMEType:    "application/json",
			},
			handler: func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{
					Contents: []*mcp.ResourceContents{
						{
							URI:      req.Params.URI,
							MIMEType: "application/json",
							Text:     `{"status":"ok"}`,
						},
					},
				}, nil
			},
		},
	}

	uris := make([]string, 0, len(defs))
	for _, d := range defs {
		s.AddResource(d.res, d.handler)
		uris = append(uris, d.res.URI)
	}
	return uris, nil
}
