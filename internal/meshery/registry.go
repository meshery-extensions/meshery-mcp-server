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
	return []tools.DesignSummary{}, nil
}

// ListEnvironments returns Meshery environments; stubbed until Meshery environment API client wiring is added.
func (r *Registry) ListEnvironments(_ context.Context, _ string, _, _ int) ([]tools.EnvironmentSummary, error) {
	return nil, ErrNotImplemented("list_environments")
}

// ListConnections returns Meshery Kubernetes connections; stubbed until Meshery connection API client wiring is added.
func (r *Registry) ListConnections(_ context.Context, _ string, _, _ int) ([]tools.ConnectionSummary, error) {
	return nil, ErrNotImplemented("list_connections")
}
