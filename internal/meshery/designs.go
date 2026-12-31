package meshery

import (
	"context"
	"net/url"
	"strconv"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

const designsPath = "/api/pattern"

// Designs calls Meshery's design (pattern) endpoints.
type Designs struct {
	client *Client
}

// designsPage is the GET /api/pattern envelope. Only the summary fields are
// decoded; patternFile content is deliberately left out of list results.
type designsPage struct {
	Patterns []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Visibility string `json:"visibility"`
		// Meshery has used both spellings across versions.
		UpdatedAt      string `json:"updatedAt"`
		UpdatedAtSnake string `json:"updated_at"`
	} `json:"patterns"`
}

func (d *Designs) ListDesigns(ctx context.Context, search string, page, pageSize int) ([]tools.DesignSummary, error) {
	query := url.Values{
		// The tools count pages from 1, Meshery from 0.
		"page":     {strconv.Itoa(page - 1)},
		"pagesize": {strconv.Itoa(pageSize)},
	}
	if search != "" {
		query.Set("search", search)
	}
	var out designsPage
	if err := d.client.getJSON(ctx, designsPath, query, &out); err != nil {
		return nil, err
	}
	designs := make([]tools.DesignSummary, 0, len(out.Patterns))
	for _, p := range out.Patterns {
		updated := p.UpdatedAt
		if updated == "" {
			updated = p.UpdatedAtSnake
		}
		designs = append(designs, tools.DesignSummary{
			ID:         p.ID,
			Name:       p.Name,
			Visibility: p.Visibility,
			UpdatedAt:  updated,
		})
	}
	return designs, nil
}
