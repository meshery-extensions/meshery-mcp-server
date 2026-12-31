package meshery

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
	relationshipv1alpha3 "github.com/meshery/schemas/models/v1alpha3/relationship"
)

const relationshipsPath = "/api/registry/relationships"

type Relationships struct {
	client *Client
}

type relationshipsPage struct {
	Relationships []relationshipv1alpha3.RelationshipDefinition `json:"relationships"`
}

func (r *Relationships) ListRelationships(ctx context.Context, filter tools.RelationshipFilter, page, pageSize int) ([]relationshipv1alpha3.RelationshipDefinition, error) {
	endpoint := relationshipsPath
	if filter.Model != "" {
		// Meshery reads the model only from the path. It ignores a query parameter.
		if filter.Model == "." || filter.Model == ".." {
			return nil, fmt.Errorf("%q is not a model name", filter.Model)
		}
		endpoint = modelsPath + "/" + url.PathEscape(filter.Model) + "/relationships"
	}

	query := url.Values{
		// The tools count pages from 1, Meshery from 0.
		"page":     {strconv.Itoa(page - 1)},
		"pagesize": {strconv.Itoa(pageSize)},
	}
	for name, value := range map[string]string{
		"kind":    filter.Kind,
		"type":    filter.Type,
		"subType": filter.SubType,
	} {
		if value != "" {
			query.Set(name, value)
		}
	}

	var out relationshipsPage
	if err := r.client.getJSON(ctx, endpoint, query, &out); err != nil {
		return nil, err
	}
	return out.Relationships, nil
}
