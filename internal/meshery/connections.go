package meshery

import (
	"context"
	"net/url"
	"strconv"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

const connectionsPath = "/api/integrations/connections"

// Connections calls Meshery's connection endpoints.
type Connections struct {
	client *Client
}

type connectionsPage struct {
	Connections []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Type   string `json:"type"`
		Status string `json:"status"`
	} `json:"connections"`
}

func (c *Connections) ListConnections(ctx context.Context, search string, page, pageSize int) ([]tools.ConnectionSummary, error) {
	query := url.Values{
		// The tools count pages from 1, Meshery from 0. Current servers read
		// pageSize; older ones read pagesize, so send both.
		"page":     {strconv.Itoa(page - 1)},
		"pageSize": {strconv.Itoa(pageSize)},
		"pagesize": {strconv.Itoa(pageSize)},
	}
	if search != "" {
		query.Set("search", search)
	}
	var out connectionsPage
	if err := c.client.getJSON(ctx, connectionsPath, query, &out); err != nil {
		return nil, err
	}
	conns := make([]tools.ConnectionSummary, 0, len(out.Connections))
	for _, conn := range out.Connections {
		kind := conn.Kind
		if kind == "" {
			kind = conn.Type
		}
		conns = append(conns, tools.ConnectionSummary{
			ID:     conn.ID,
			Name:   conn.Name,
			Kind:   kind,
			Status: conn.Status,
		})
	}
	return conns, nil
}
