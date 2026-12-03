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

// ListPerformanceProfiles returns Meshery performance profiles; stubbed until Meshery performance API client wiring is added.
func (r *Registry) ListPerformanceProfiles(_ context.Context, _ string, _, _ int) ([]tools.PerformanceProfileSummary, error) {
	return nil, ErrNotImplemented("list_performance_profiles")
}

// ListDesigns returns Meshery designs; stubbed until Meshery design API client wiring is added.
func (r *Registry) ListDesigns(_ context.Context, _ string, _, _ int) ([]tools.DesignSummary, error) {
	return []tools.DesignSummary{}, nil
}
