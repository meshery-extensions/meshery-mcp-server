package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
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
	if hasUnsafeRef(schema) {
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

// containsRefCycle reports whether validation stopped at a reference cycle.
// hasUnsafeRef should reject those schemas first; this is a second check.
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

// hasUnsafeRef reports whether validating against root could return to a schema
// without moving into the configuration, so that it would never finish. The
// validator detects this too, but not, if, anyOf and oneOf can discard its
// error and report the configuration as valid.
//
// It also reports any $recursiveRef or $dynamicRef. Their targets depend on the
// schemas entered before them, so a cycle cannot be ruled out from the schema
// alone.
func hasUnsafeRef(root *jsonschema.Schema) bool {
	const (
		onPath = iota + 1
		done
	)
	state := map[*jsonschema.Schema]int{}
	pending := []*jsonschema.Schema{root}

	var visit func(*jsonschema.Schema) bool
	visit = func(s *jsonschema.Schema) bool {
		if s == nil || state[s] == done {
			return false
		}
		if state[s] == onPath || s.RecursiveRef != nil || s.DynamicRef != nil {
			return true
		}
		state[s] = onPath
		if slices.ContainsFunc(sameValueSchemas(s), visit) {
			return true
		}
		state[s] = done
		// These start a new path: recursion through them ends with the data.
		pending = append(pending, childValueSchemas(s)...)
		return false
	}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		if visit(next) {
			return true
		}
	}
	return false
}

// sameValueSchemas returns the subschemas of s that apply to the same value
// as s, except through $recursiveRef and $dynamicRef. Entries may be nil.
func sameValueSchemas(s *jsonschema.Schema) []*jsonschema.Schema {
	out := []*jsonschema.Schema{s.Ref, s.Not, s.If, s.Then, s.Else}
	out = slices.Concat(out, s.AllOf, s.AnyOf, s.OneOf)
	out = slices.AppendSeq(out, maps.Values(s.DependentSchemas))
	for _, dependency := range s.Dependencies {
		out = appendSchemas(out, dependency)
	}
	return out
}

// childValueSchemas returns the subschemas of s that apply to property names,
// property values or array items of the value s applies to. Entries may be nil.
func childValueSchemas(s *jsonschema.Schema) []*jsonschema.Schema {
	out := []*jsonschema.Schema{s.PropertyNames, s.UnevaluatedProperties, s.Contains, s.Items2020, s.UnevaluatedItems}
	out = slices.Concat(out, s.PrefixItems)
	out = slices.AppendSeq(out, maps.Values(s.Properties))
	out = slices.AppendSeq(out, maps.Values(s.PatternProperties))
	return appendSchemas(out, s.AdditionalProperties, s.Items, s.AdditionalItems)
}

// appendSchemas appends the schemas held by keywords that can also hold
// something else, such as a boolean or a list of property names.
func appendSchemas(out []*jsonschema.Schema, keywords ...any) []*jsonschema.Schema {
	for _, keyword := range keywords {
		switch value := keyword.(type) {
		case *jsonschema.Schema:
			out = append(out, value)
		case []*jsonschema.Schema:
			out = append(out, value...)
		}
	}
	return out
}
