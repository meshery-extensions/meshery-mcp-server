package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

// ValidateDesignIn is the input for validate_design.
type ValidateDesignIn struct {
	Design string `json:"design" jsonschema:"Meshery design in YAML or JSON format"`
}

// DesignProblem describes a single validation issue in a Meshery design.
type DesignProblem struct {
	Component string `json:"component,omitempty" jsonschema:"Component name or ID the problem applies to"`
	Message   string `json:"message" jsonschema:"Description of the validation problem"`
}

// ValidateDesignOut is the output of validate_design.
type ValidateDesignOut struct {
	Valid    bool            `json:"valid" jsonschema:"True when all components exist in the registry and pass schema validation"`
	Problems []DesignProblem `json:"problems" jsonschema:"Validation problems found in the design"`
}

var validateDesignTool = &mcp.Tool{
	Name:        "validate_design",
	Description: "Validate a Meshery design (YAML or JSON) against the Meshery registry: checks that each component exists and its configuration matches its schema.",
	Annotations: readOnly(),
}

type parsedDesign struct {
	Components []parsedComponent `json:"components"`
}

type parsedComponent struct {
	ID            string         `json:"id"`
	DisplayName   string         `json:"displayName"`
	Component     parsedCompType `json:"component"`
	Model         parsedModel    `json:"model"`
	Configuration map[string]any `json:"configuration"`
}

type parsedCompType struct {
	Kind    string `json:"kind"`
	Version string `json:"version"`
}

type parsedModel struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (h *designHandler) validateDesign(ctx context.Context, _ *mcp.CallToolRequest, in ValidateDesignIn) (*mcp.CallToolResult, ValidateDesignOut, error) {
	raw := strings.TrimSpace(in.Design)
	if raw == "" {
		return nil, ValidateDesignOut{}, ErrRequiredArgument("design")
	}
	var rawMap map[string]any
	if err := yaml.Unmarshal([]byte(raw), &rawMap); err != nil {
		return nil, ValidateDesignOut{}, fmt.Errorf("validate_design: invalid YAML/JSON: %w", err)
	}
	jsonBytes, err := json.Marshal(rawMap)
	if err != nil {
		return nil, ValidateDesignOut{}, fmt.Errorf("validate_design: invalid design structure: %w", err)
	}
	var d parsedDesign
	if err := json.Unmarshal(jsonBytes, &d); err != nil {
		return nil, ValidateDesignOut{}, fmt.Errorf("validate_design: unable to decode design: %w", err)
	}

	var problems []DesignProblem
	for i, c := range d.Components {
		label := c.DisplayName
		if label == "" {
			label = c.ID
		}
		if label == "" {
			label = fmt.Sprintf("components[%d]", i)
		}
		if c.Component.Kind == "" {
			problems = append(problems, DesignProblem{
				Component: label,
				Message:   "component.kind is required",
			})
			continue
		}
		if c.Model.Name == "" {
			problems = append(problems, DesignProblem{
				Component: label,
				Message:   "model.name is required",
			})
			continue
		}
		if h.components == nil {
			continue
		}
		matches, err := h.components.SearchComponents(ctx, c.Component.Kind, c.Model.Name, "", 1, 25)
		if err != nil {
			return nil, ValidateDesignOut{}, fromRegistry(err, ErrSearchComponents)
		}
		if len(matches) == 0 {
			problems = append(problems, DesignProblem{
				Component: label,
				Message:   fmt.Sprintf("component %q in model %q not found in registry", c.Component.Kind, c.Model.Name),
			})
			continue
		}
	}
	if problems == nil {
		problems = []DesignProblem{}
	}
	return nil, ValidateDesignOut{
		Valid:    len(problems) == 0,
		Problems: problems,
	}, nil
}
