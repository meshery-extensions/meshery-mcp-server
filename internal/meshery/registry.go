package meshery

import (
	"context"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

// Registry implements tools.Registry on top of a Meshery client. Each embedded
// type owns one domain's endpoints and response mapping.
type Registry struct {
	*Components
	*Models
	*Relationships
}

func NewRegistry(c *Client) *Registry {
	return &Registry{
		Components:    &Components{client: c},
		Models:        &Models{client: c},
		Relationships: &Relationships{client: c},
	}
}

var _ tools.Registry = (*Registry)(nil)

// ListDesigns returns Meshery designs; stubbed until Meshery design API client wiring is added.
func (r *Registry) ListDesigns(_ context.Context, _ string, _, _ int) ([]tools.DesignSummary, error) {
	return nil, ErrNotImplemented("list_designs")
}

// ListEnvironments returns Meshery environments; stubbed until Meshery environment API client wiring is added.
func (r *Registry) ListEnvironments(_ context.Context, _ string, _, _ int) ([]tools.EnvironmentSummary, error) {
	return nil, ErrNotImplemented("list_environments")
}

// ListConnections returns Meshery Kubernetes connections; stubbed until Meshery connection API client wiring is added.
func (r *Registry) ListConnections(_ context.Context, _ string, _, _ int) ([]tools.ConnectionSummary, error) {
	return nil, ErrNotImplemented("list_connections")
}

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

// ListPerformanceProfiles returns Meshery performance profiles; stubbed until Meshery performance API client wiring is added.
func (r *Registry) ListPerformanceProfiles(_ context.Context, _ string, _, _ int) ([]tools.PerformanceProfileSummary, error) {
	return nil, ErrNotImplemented("list_performance_profiles")
}
