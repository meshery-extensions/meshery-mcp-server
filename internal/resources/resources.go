// Package resources implements the MCP resources the server exposes.
package resources

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Provider supplies live Meshery data for MCP resources.
type Provider interface {
	MeshSyncTopology(ctx context.Context) (json.RawMessage, error)
	RuntimeHealth(ctx context.Context) (json.RawMessage, error)
}

type Resources struct{}

// Register adds Meshery's MCP resources to s and returns their URIs.
// If p is nil, resources return an unavailable status payload.
func Register(s *mcp.Server, p Provider) ([]string, error) {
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
				Description: "MeshSync discovered cluster topology resources from Meshery.",
				MIMEType:    "application/json",
			},
			handler: func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				if p == nil {
					return unavailable(req.Params.URI, "MeshSync API client not wired yet"), nil
				}
				raw, err := p.MeshSyncTopology(ctx)
				if err != nil {
					return nil, err
				}
				return jsonResult(req.Params.URI, raw), nil
			},
		},
		{
			res: &mcp.Resource{
				URI:         "meshery://runtime/health",
				Name:        "runtime_health",
				Description: "Meshery Server runtime health and version status.",
				MIMEType:    "application/json",
			},
			handler: func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				if p == nil {
					return unavailable(req.Params.URI, "Meshery health API client not wired yet"), nil
				}
				raw, err := p.RuntimeHealth(ctx)
				if err != nil {
					return nil, err
				}
				return jsonResult(req.Params.URI, raw), nil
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

func jsonResult(uri string, raw json.RawMessage) *mcp.ReadResourceResult {
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{
			{
				URI:      uri,
				MIMEType: "application/json",
				Text:     string(raw),
			},
		},
	}
}

func unavailable(uri, reason string) *mcp.ReadResourceResult {
	return &mcp.ReadResourceResult{
		Contents: []*mcp.ResourceContents{
			{
				URI:      uri,
				MIMEType: "application/json",
				Text:     fmt.Sprintf(`{"status":"unavailable","reason":%q}`, reason),
			},
		},
	}
}
