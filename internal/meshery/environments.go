package meshery

import (
	"context"
	"net/url"
	"strconv"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

const environmentsPath = "/api/environments"

// Environments calls Meshery's environment endpoints.
type Environments struct {
	client *Client
}

type environmentsPage struct {
	Environments []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"environments"`
}

// ListEnvironments lists environments. Meshery scopes environments to an
// organization and requires orgId on this endpoint; orgID may be empty only
// against a local provider that does not enforce it.
func (e *Environments) ListEnvironments(ctx context.Context, orgID, search string, page, pageSize int) ([]tools.EnvironmentSummary, error) {
	query := url.Values{
		// The tools count pages from 1, Meshery from 0.
		"page":     {strconv.Itoa(page - 1)},
		"pagesize": {strconv.Itoa(pageSize)},
	}
	if orgID != "" {
		query.Set("orgId", orgID)
	}
	if search != "" {
		query.Set("search", search)
	}
	var out environmentsPage
	if err := e.client.getJSON(ctx, environmentsPath, query, &out); err != nil {
		return nil, err
	}
	envs := make([]tools.EnvironmentSummary, 0, len(out.Environments))
	for _, env := range out.Environments {
		envs = append(envs, tools.EnvironmentSummary{
			ID:          env.ID,
			Name:        env.Name,
			Description: env.Description,
		})
	}
	return envs, nil
}
