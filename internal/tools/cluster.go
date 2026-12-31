package tools

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ClusterSummary is the part of a Meshery Kubernetes cluster the AI sees.
type ClusterSummary struct {
	ID      string `json:"id" jsonschema:"ID of the cluster"`
	Name    string `json:"name" jsonschema:"Name of the cluster"`
	Version string `json:"version,omitempty" jsonschema:"Kubernetes server version"`
	Status  string `json:"status,omitempty" jsonschema:"Connection status"`
}

// ClusterRegistry is what the remaining cluster management tools need from Meshery.
type ClusterRegistry interface {
	GetCluster(ctx context.Context, id string) (ClusterSummary, error)
	ConnectCluster(ctx context.Context, id string) (ClusterSummary, error)
	DisconnectCluster(ctx context.Context, id string) error
	GetClusterResources(ctx context.Context, id string) ([]string, error)
	GetClusterNodes(ctx context.Context, id string) ([]string, error)
}

type clusterHandler struct {
	registry ClusterRegistry
}

func clusterToolset(r ClusterRegistry) toolset {
	h := &clusterHandler{registry: r}
	return toolset{
		name: "clusters",
		tools: []toolEntry{
			newToolEntry(getClusterTool, h.getCluster),
			newToolEntry(connectClusterTool, h.connectCluster),
			newToolEntry(disconnectClusterTool, h.disconnectCluster),
			newToolEntry(getClusterResourcesTool, h.getClusterResources),
			newToolEntry(getClusterNodesTool, h.getClusterNodes),
		},
	}
}

// ClusterIDIn is the input for cluster tools that take a cluster ID.
type ClusterIDIn struct {
	ID string `json:"id" jsonschema:"ID of the Kubernetes cluster"`
}

// ClusterOut is the output for get_cluster and connect_cluster.
type ClusterOut struct {
	Cluster ClusterSummary `json:"cluster" jsonschema:"Kubernetes cluster details"`
}

// DisconnectClusterOut is the output for disconnect_cluster.
type DisconnectClusterOut struct {
	Disconnected bool `json:"disconnected" jsonschema:"Whether the cluster was disconnected"`
}

// ClusterItemsOut is the output for get_cluster_resources and get_cluster_nodes.
type ClusterItemsOut struct {
	Items []string `json:"items" jsonschema:"Cluster resources or nodes"`
}

var (
	getClusterTool = &mcp.Tool{
		Name:        "get_cluster",
		Description: "Get details for a Kubernetes cluster registered in Meshery. " + notImplementedNote,
		Annotations: readOnly(),
	}
	connectClusterTool = &mcp.Tool{
		Name:        "connect_cluster",
		Description: "Connect a Kubernetes cluster in Meshery. " + notImplementedNote,
		// Connecting changes connection state, so this is not read-only.
		// It is additive (not destructive) and idempotent.
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: new(bool),
			IdempotentHint:  true,
		},
	}
	disconnectClusterTool = &mcp.Tool{
		Name:        "disconnect_cluster",
		Description: "Disconnect a Kubernetes cluster in Meshery. " + notImplementedNote,
		// Disconnecting changes connection state, so this is not read-only.
		// DestructiveHint is left unset (default true) since it removes
		// access to the cluster's resources; it is idempotent.
		Annotations: &mcp.ToolAnnotations{
			IdempotentHint: true,
		},
	}
	getClusterResourcesTool = &mcp.Tool{
		Name:        "get_cluster_resources",
		Description: "List resources discovered in a Kubernetes cluster. " + notImplementedNote,
		Annotations: readOnly(),
	}
	getClusterNodesTool = &mcp.Tool{
		Name:        "get_cluster_nodes",
		Description: "List nodes in a Kubernetes cluster. " + notImplementedNote,
		Annotations: readOnly(),
	}
)

func (h *clusterHandler) getCluster(ctx context.Context, _ *mcp.CallToolRequest, in ClusterIDIn) (*mcp.CallToolResult, ClusterOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, ClusterOut{}, ErrRequiredArgument("id")
	}
	c, err := h.registry.GetCluster(ctx, in.ID)
	if err != nil {
		return nil, ClusterOut{}, fromRegistry(err, func(err error) error { return ErrGetCluster(err, in.ID) })
	}
	return nil, ClusterOut{Cluster: c}, nil
}

func (h *clusterHandler) connectCluster(ctx context.Context, _ *mcp.CallToolRequest, in ClusterIDIn) (*mcp.CallToolResult, ClusterOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, ClusterOut{}, ErrRequiredArgument("id")
	}
	c, err := h.registry.ConnectCluster(ctx, in.ID)
	if err != nil {
		return nil, ClusterOut{}, fromRegistry(err, func(err error) error { return ErrConnectCluster(err, in.ID) })
	}
	return nil, ClusterOut{Cluster: c}, nil
}

func (h *clusterHandler) disconnectCluster(ctx context.Context, _ *mcp.CallToolRequest, in ClusterIDIn) (*mcp.CallToolResult, DisconnectClusterOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, DisconnectClusterOut{}, ErrRequiredArgument("id")
	}
	if err := h.registry.DisconnectCluster(ctx, in.ID); err != nil {
		return nil, DisconnectClusterOut{}, fromRegistry(err, func(err error) error { return ErrDisconnectCluster(err, in.ID) })
	}
	return nil, DisconnectClusterOut{Disconnected: true}, nil
}

func (h *clusterHandler) getClusterResources(ctx context.Context, _ *mcp.CallToolRequest, in ClusterIDIn) (*mcp.CallToolResult, ClusterItemsOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, ClusterItemsOut{}, ErrRequiredArgument("id")
	}
	items, err := h.registry.GetClusterResources(ctx, in.ID)
	if err != nil {
		return nil, ClusterItemsOut{}, fromRegistry(err, func(err error) error { return ErrGetClusterResources(err, in.ID) })
	}
	if items == nil {
		items = []string{}
	}
	return nil, ClusterItemsOut{Items: items}, nil
}

func (h *clusterHandler) getClusterNodes(ctx context.Context, _ *mcp.CallToolRequest, in ClusterIDIn) (*mcp.CallToolResult, ClusterItemsOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, ClusterItemsOut{}, ErrRequiredArgument("id")
	}
	items, err := h.registry.GetClusterNodes(ctx, in.ID)
	if err != nil {
		return nil, ClusterItemsOut{}, fromRegistry(err, func(err error) error { return ErrGetClusterNodes(err, in.ID) })
	}
	if items == nil {
		items = []string{}
	}
	return nil, ClusterItemsOut{Items: items}, nil
}
