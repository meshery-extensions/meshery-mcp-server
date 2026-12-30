package meshery

import (
	"context"
	"errors"
	"net/url"
	"strconv"

	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
)

const modelsPath = "/api/registry/models"

// errModelNotFound is returned for an ID that no model has: Meshery answers
// such a request with an empty page.
var errModelNotFound = errors.New("no model has this ID")

type Models struct {
	client *Client
}

type modelsPage struct {
	Models []modelv1beta1.ModelDefinition `json:"models"`
}

func (m *Models) ListModels(ctx context.Context, search string, page, pageSize int) ([]modelv1beta1.ModelDefinition, error) {
	query := url.Values{
		// The tools count pages from 1, Meshery from 0.
		"page":     {strconv.Itoa(page - 1)},
		"pagesize": {strconv.Itoa(pageSize)},
	}
	if search != "" {
		query.Set("search", search)
	}
	var out modelsPage
	if err := m.client.getJSON(ctx, modelsPath, query, &out); err != nil {
		return nil, err
	}
	return out.Models, nil
}

func (m *Models) GetModel(ctx context.Context, id string) (modelv1beta1.ModelDefinition, error) {
	var out modelsPage
	if err := m.client.getJSON(ctx, modelsPath, url.Values{"id": {id}}, &out); err != nil {
		return modelv1beta1.ModelDefinition{}, err
	}
	if len(out.Models) == 0 {
		return modelv1beta1.ModelDefinition{}, errModelNotFound
	}
	return out.Models[0], nil
}
