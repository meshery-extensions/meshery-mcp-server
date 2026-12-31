package meshery

import (
	"context"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

// Registry implements tools.Registry on top of a Meshery client. Each embedded
// type owns one domain's endpoints and response mapping.
type Registry struct {
	*Components
	*Connections
	*Designs
	*Environments
	*Models
	*Relationships
}

func NewRegistry(c *Client) *Registry {
	return &Registry{
		Components:    &Components{client: c},
		Connections:   &Connections{client: c},
		Designs:       &Designs{client: c},
		Environments:  &Environments{client: c},
		Models:        &Models{client: c},
		Relationships: &Relationships{client: c},
	}
}

var _ tools.Registry = (*Registry)(nil)

// GetCluster returns cluster details; stubbed until Meshery cluster API client wiring is added.
func (r *Registry) GetCluster(_ context.Context, _ string) (tools.ClusterSummary, error) {
	return tools.ClusterSummary{}, ErrNotImplemented("get_cluster")
}

// ConnectCluster connects a cluster; stubbed until Meshery cluster API client wiring is added.
func (r *Registry) ConnectCluster(_ context.Context, _ string) (tools.ClusterSummary, error) {
	return tools.ClusterSummary{}, ErrNotImplemented("connect_cluster")
}

// DisconnectCluster disconnects a cluster; stubbed until Meshery cluster API client wiring is added.
func (r *Registry) DisconnectCluster(_ context.Context, _ string) error {
	return ErrNotImplemented("disconnect_cluster")
}

// GetClusterResources lists cluster resources; stubbed until Meshery cluster API client wiring is added.
func (r *Registry) GetClusterResources(_ context.Context, _ string) ([]string, error) {
	return nil, ErrNotImplemented("get_cluster_resources")
}

// GetClusterNodes lists cluster nodes; stubbed until Meshery cluster API client wiring is added.
func (r *Registry) GetClusterNodes(_ context.Context, _ string) ([]string, error) {
	return nil, ErrNotImplemented("get_cluster_nodes")
}
