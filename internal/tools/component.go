package tools

import (
	"context"
	"strings"

	componentv1beta3 "github.com/meshery/schemas/models/v1beta3/component"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ComponentRegistry is what the component tools need from Meshery.
type ComponentRegistry interface {
	// SearchComponents returns one page of components whose kind contains
	// query and equals kind, in the given model. An empty string means no filter for that field.
	SearchComponents(ctx context.Context, query, kind, model string, page, pageSize int) ([]componentv1beta3.ComponentDefinition, error)
	GetComponent(ctx context.Context, id string) (componentv1beta3.ComponentDefinition, error)
}

type componentHandler struct {
	registry ComponentRegistry
}

func componentToolset(r ComponentRegistry) toolset {
	h := &componentHandler{registry: r}
	return toolset{
		name: "components",
		tools: []toolEntry{
			newToolEntry(searchComponentsTool, h.searchComponents),
			newToolEntry(getComponentTool, h.getComponent),
			newToolEntry(validateComponentConfigTool, h.validateComponentConfig),
		},
	}
}

// ComponentSummary is the part of a component definition the AI sees.
type ComponentSummary struct {
	ID           string `json:"id" jsonschema:"ID of the component; pass it to get_component"`
	Kind         string `json:"kind" jsonschema:"kind of the component, for example Pod"`
	APIVersion   string `json:"apiVersion" jsonschema:"API version of the component, for example v1"`
	DisplayName  string `json:"displayName" jsonschema:"human-readable name of the component"`
	Model        string `json:"model" jsonschema:"name of the Meshery model the component belongs to"`
	ModelVersion string `json:"modelVersion" jsonschema:"version of that model"`
}

func componentSummary(c componentv1beta3.ComponentDefinition) ComponentSummary {
	return ComponentSummary{
		ID:           c.ID.String(),
		Kind:         c.Component.Kind,
		APIVersion:   c.Component.Version,
		DisplayName:  c.DisplayName,
		Model:        c.ModelReference.Name,
		ModelVersion: c.ModelReference.Model.Version,
	}
}

var searchComponentsTool = &mcp.Tool{
	Name:        "search_components",
	Title:       "Search components",
	Description: "Search the components of all Meshery models by kind.",
	Annotations: readOnly(),
}

type SearchComponentsIn struct {
	Query    string `json:"query,omitempty" jsonschema:"part of a component kind in any case, for example ingress; optional when kind or model is set"`
	Kind     string `json:"kind,omitempty" jsonschema:"only return components of exactly this kind, for example Deployment"`
	Model    string `json:"model,omitempty" jsonschema:"only return components of the Meshery model with this name, for example kubernetes"`
	Page     int    `json:"page,omitempty" jsonschema:"1-based page number (default 1)"`
	PageSize int    `json:"page_size,omitempty" jsonschema:"Results per page, 1..100 (default 25)"`
}

type SearchComponentsOut struct {
	Components []ComponentSummary `json:"components" jsonschema:"matching components"`
}

func (h *componentHandler) searchComponents(ctx context.Context, _ *mcp.CallToolRequest, in SearchComponentsIn) (*mcp.CallToolResult, SearchComponentsOut, error) {
	page, pageSize, err := paging(in.Page, in.PageSize)
	if err != nil {
		return nil, SearchComponentsOut{}, err
	}
	if strings.TrimSpace(in.Query+in.Kind+in.Model) == "" {
		return nil, SearchComponentsOut{}, ErrRequiredArgument("query, kind, or model")
	}
	components, err := h.registry.SearchComponents(ctx, in.Query, in.Kind, in.Model, page, pageSize)
	if err != nil {
		return nil, SearchComponentsOut{}, fromRegistry(err, ErrSearchComponents)
	}
	out := SearchComponentsOut{Components: make([]ComponentSummary, 0, len(components))}
	for _, c := range components {
		out.Components = append(out.Components, componentSummary(c))
	}
	return nil, out, nil
}

var getComponentTool = &mcp.Tool{
	Name:  "get_component",
	Title: "Get component",
	Description: "Get a component's details and the JSON Schema of its configuration, one level of fields at a time. " +
		"Call it again with one of the returned morePaths as path to see the fields below. " + notImplementedNote,
	Annotations: readOnly(),
}

type GetComponentIn struct {
	ID   string `json:"id" jsonschema:"ID of the component, from search_components"`
	Path string `json:"path,omitempty" jsonschema:"part of the schema to return, as field names joined by dots, for example spec.template.spec.containers; lists and maps need no index or key; a dot inside a field name is written as \\.; leave it out for the top level"`
}

type GetComponentOut struct {
	Component   ComponentSummary `json:"component" jsonschema:"the component"`
	Description string           `json:"description" jsonschema:"what the component is for"`
	Schema      string           `json:"schema" jsonschema:"JSON Schema of the component's configuration at path, with one level of fields"`
	MorePaths   []string         `json:"morePaths" jsonschema:"paths of the fields in schema that have more fields below them"`
}

func (h *componentHandler) getComponent(ctx context.Context, _ *mcp.CallToolRequest, in GetComponentIn) (*mcp.CallToolResult, GetComponentOut, error) {
	if strings.TrimSpace(in.ID) == "" {
		return nil, GetComponentOut{}, ErrRequiredArgument("id")
	}
	c, err := h.registry.GetComponent(ctx, in.ID)
	if err != nil {
		return nil, GetComponentOut{}, fromRegistry(err, func(err error) error { return ErrGetComponent(err, in.ID) })
	}
	root, err := parseSchema(c.Component.Schema)
	if err != nil {
		return nil, GetComponentOut{}, ErrParseComponentSchema(err, in.ID)
	}
	schema, morePaths, err := schemaLevel(root, in.Path)
	if err != nil {
		return nil, GetComponentOut{}, err
	}
	return nil, GetComponentOut{
		Component:   componentSummary(c),
		Description: c.Description,
		Schema:      schema,
		MorePaths:   morePaths,
	}, nil
}
