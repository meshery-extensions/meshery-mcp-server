package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var validateComponentConfigTool = &mcp.Tool{
	Name:  "validate_component_config",
	Title: "Validate component configuration",
	Description: "Validate a configuration against a component's JSON Schema and return JSON Pointer paths for failures. " +
		"Unknown fields are allowed unless the schema forbids them, and validation does not check cross-component relationships or deployment readiness. " +
		notImplementedNote,
	Annotations: readOnly(),
}

// ValidateComponentConfigIn is the input for validate_component_config.
type ValidateComponentConfigIn struct {
	ID            string         `json:"id" jsonschema:"ID of the component, from search_components"`
	Configuration map[string]any `json:"configuration" jsonschema:"Configuration object to validate against the component schema"`
}

// ConfigurationError describes one schema violation in a component configuration.
type ConfigurationError struct {
	Path    string `json:"path" jsonschema:"JSON Pointer within configuration; empty means the root"`
	Message string `json:"message" jsonschema:"Explanation of the validation failure"`
}

// ValidateComponentConfigOut is the output of validate_component_config.
type ValidateComponentConfigOut struct {
	Valid  bool                 `json:"valid" jsonschema:"Whether the configuration satisfies the component schema"`
	Errors []ConfigurationError `json:"errors" jsonschema:"Validation failures, sorted by path and message; empty on success"`
}

// Component schemas are self-contained. Prevent the compiler's default loader
// from reading local files or external URLs referenced by a registry schema.
type componentSchemaLoader struct{}

func (componentSchemaLoader) Load(string) (any, error) {
	return nil, errors.New("external schema references are unsupported")
}

func (h *componentHandler) validateComponentConfig(ctx context.Context, _ *mcp.CallToolRequest, in ValidateComponentConfigIn) (*mcp.CallToolResult, ValidateComponentConfigOut, error) {
	if in.ID == "" {
		return nil, ValidateComponentConfigOut{}, ErrRequiredArgument("id")
	}
	if in.Configuration == nil {
		return nil, ValidateComponentConfigOut{}, ErrRequiredArgument("configuration")
	}
	component, err := h.registry.GetComponent(ctx, in.ID)
	if err != nil {
		return nil, ValidateComponentConfigOut{}, fromRegistry(err, func(err error) error { return ErrValidateComponentConfig(err, in.ID) })
	}
	if strings.TrimSpace(component.Component.Schema) == "" {
		return nil, ValidateComponentConfigOut{}, ErrComponentSchema(in.ID)
	}
	schemaDocument, err := jsonschema.UnmarshalJSON(strings.NewReader(component.Component.Schema))
	if err != nil {
		return nil, ValidateComponentConfigOut{}, ErrComponentSchema(in.ID)
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(componentSchemaLoader{})
	const schemaURL = "https://meshery.invalid/component-schema.json"
	if err := compiler.AddResource(schemaURL, schemaDocument); err != nil {
		return nil, ValidateComponentConfigOut{}, ErrComponentSchema(in.ID)
	}
	schema, err := compiler.Compile(schemaURL)
	if err != nil {
		return nil, ValidateComponentConfigOut{}, ErrComponentSchema(in.ID)
	}
	if err := ctx.Err(); err != nil {
		return nil, ValidateComponentConfigOut{}, err
	}
	out := ValidateComponentConfigOut{Valid: true, Errors: []ConfigurationError{}}
	if err := schema.Validate(in.Configuration); err != nil {
		var validationError *jsonschema.ValidationError
		if !errors.As(err, &validationError) || containsRefCycle(validationError) {
			return nil, ValidateComponentConfigOut{}, ErrComponentSchema(in.ID)
		}
		out.Valid = false
		appendConfigurationErrors(validationError, message.NewPrinter(language.English), &out.Errors)
		slices.SortFunc(out.Errors, func(a, b ConfigurationError) int {
			if order := cmp.Compare(a.Path, b.Path); order != 0 {
				return order
			}
			return cmp.Compare(a.Message, b.Message)
		})
		out.Errors = slices.Compact(out.Errors)
	}
	return nil, out, nil
}

func pointerSegment(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func appendConfigurationErrors(err *jsonschema.ValidationError, printer *message.Printer, out *[]ConfigurationError) {
	path := ""
	for _, segment := range err.InstanceLocation {
		path += "/" + pointerSegment(segment)
	}
	switch detail := err.ErrorKind.(type) {
	case *kind.Required:
		for _, name := range detail.Missing {
			*out = append(*out, ConfigurationError{path + "/" + pointerSegment(name), fmt.Sprintf("Required property %q is missing.", name)})
		}
		return
	case *kind.AnyOf:
		*out = append(*out, ConfigurationError{path, "Value must match at least one allowed schema."})
		return
	case *kind.OneOf:
		explanation := "Value must match exactly one allowed schema; none matched."
		if len(detail.Subschemas) > 0 {
			explanation = "Value matches multiple alternatives, but exactly one is required."
		}
		*out = append(*out, ConfigurationError{path, explanation})
		return
	}
	if len(err.Causes) > 0 {
		for _, cause := range err.Causes {
			appendConfigurationErrors(cause, printer, out)
		}
		return
	}
	*out = append(*out, ConfigurationError{path, err.ErrorKind.LocalizedString(printer)})
}

func containsRefCycle(err *jsonschema.ValidationError) bool {
	if err == nil {
		return false
	}
	if _, ok := err.ErrorKind.(*kind.RefCycle); ok {
		return true
	}
	for _, cause := range err.Causes {
		if containsRefCycle(cause) {
			return true
		}
	}
	return false
}
