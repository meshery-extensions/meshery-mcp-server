package meshery

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	componentv1beta3 "github.com/meshery/schemas/models/v1beta3/component"
)

const componentsPath = "/api/registry/components"

type Components struct {
	client *Client
}

type componentsPage struct {
	Components []componentv1beta3.ComponentDefinition `json:"components"`
}

func (c *Components) SearchComponents(ctx context.Context, query, kind, model string, page, pageSize int) ([]componentv1beta3.ComponentDefinition, error) {
	query, kind, model = strings.TrimSpace(query), strings.TrimSpace(kind), strings.TrimSpace(model)

	params := url.Values{
		// The tools count pages from 1, Meshery from 0.
		"page":     {strconv.Itoa(page - 1)},
		"pagesize": {strconv.Itoa(pageSize)},
		// Leave out the schemas: one can be hundreds of kilobytes.
		"trim": {"true"},
	}
	if query == "" && kind == "" {
		name, err := pathSegment(model, "model name")
		if err != nil {
			return nil, err
		}
		return c.list(ctx, modelsPath+"/"+name+"/components", params)
	}

	// Meshery compares the kind with one text from the path: for equality, or,
	// with search=true, for a part of the kind in any case.
	text := kind
	if kind == "" {
		text = query
		params.Set("search", "true")
	} else if !strings.Contains(strings.ToLower(kind), strings.ToLower(query)) {
		return nil, nil
	}
	if strings.Contains(text, "/") {
		return nil, nil // Meshery has no route for it, and no kind has a slash.
	}
	name, err := pathSegment(text, "component kind")
	if err != nil {
		return nil, err
	}
	if model != "" {
		params.Set("model", model)
	}
	return c.list(ctx, componentsPath+"/"+name, params)
}

func (c *Components) list(ctx context.Context, endpoint string, params url.Values) ([]componentv1beta3.ComponentDefinition, error) {
	var out componentsPage
	if err := c.client.getJSON(ctx, endpoint, params, &out); err != nil {
		return nil, err
	}
	return out.Components, nil
}

var errComponentNotFound = errors.New("no component has this ID")

func (c *Components) GetComponent(ctx context.Context, id string) (componentv1beta3.ComponentDefinition, error) {
	var out componentsPage
	if err := c.client.getJSON(ctx, componentsPath, url.Values{"id": {id}}, &out); err != nil {
		return componentv1beta3.ComponentDefinition{}, err
	}
	if len(out.Components) == 0 {
		return componentv1beta3.ComponentDefinition{}, errComponentNotFound
	}
	return out.Components[0], nil
}
