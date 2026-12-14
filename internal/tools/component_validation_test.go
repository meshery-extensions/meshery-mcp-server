package tools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestValidateComponentConfig_ArgumentsAndErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("empty id skips the registry", func(t *testing.T) {
		fake := &fakeRegistry{}
		h := &componentHandler{registry: fake}

		_, _, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{Configuration: map[string]any{}})
		wantError(t, err, ErrRequiredArgumentCode, `"id"`)
		if fake.calls != 0 {
			t.Errorf("registry calls = %d, want 0", fake.calls)
		}
	})

	t.Run("nil configuration skips the registry", func(t *testing.T) {
		fake := &fakeRegistry{}
		h := &componentHandler{registry: fake}

		_, _, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{ID: componentID})
		wantError(t, err, ErrRequiredArgumentCode, `"configuration"`)
		if fake.calls != 0 {
			t.Errorf("registry calls = %d, want 0", fake.calls)
		}
	})

	t.Run("wraps registry errors", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{err: errors.New("boom")}}

		_, _, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{ID: "c1", Configuration: map[string]any{}})
		wantError(t, err, ErrValidateComponentConfigCode, `"c1"`, "boom")
	})

	t.Run("rejects empty, invalid, and external-ref schemas", func(t *testing.T) {
		badSchemas := map[string]string{
			"empty":         "",
			"whitespace":    "  \n ",
			"invalid JSON":  "{not json",
			"trailing text": `{"type":"object"} trailing`,
			"non-schema":    `{"type":123}`,
			"file ref":      `{"$ref":"file:///etc/passwd"}`,
			"http ref":      `{"$ref":"https://example.com/schema.json"}`,
		}
		for name, schema := range badSchemas {
			t.Run(name, func(t *testing.T) {
				def := podDefinition(t)
				def.Component.Schema = schema
				h := &componentHandler{registry: &fakeRegistry{component: def}}

				_, _, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
					ID:            componentID,
					Configuration: map[string]any{},
				})
				wantError(t, err, ErrComponentSchemaCode, componentID)
			})
		}
	})
}

func TestValidateComponentConfig_ValidationRules(t *testing.T) {
	ctx := context.Background()

	const workloadSchema = `{
	  "$schema": "http://json-schema.org/draft-07/schema#",
	  "type": "object",
	  "definitions": {
	    "port": {
	      "type": "object",
	      "required": ["containerPort"],
	      "properties": {
	        "containerPort": {"type": "integer", "minimum": 1}
	      }
	    }
	  },
	  "properties": {
	    "spec": {
	      "type": "object",
	      "required": ["selector", "containers"],
	      "properties": {
	        "replicas": {"type": "integer"},
	        "selector": {"type": "object"},
	        "containers": {
	          "type": "array",
	          "items": {
	            "type": "object",
	            "required": ["name"],
	            "properties": {
	              "name": {"type": "string"},
	              "ports": {"type": "array", "items": {"$ref": "#/definitions/port"}}
	            }
	          }
	        },
	        "annotations": {"type": "object", "additionalProperties": {"type": "string"}},
	        "mode": {"anyOf": [{"type": "integer"}, {"type": "string", "minLength": 3}]},
	        "limit": {"oneOf": [{"type": "number"}, {"type": "integer"}]}
	      }
	    },
	    "a/b~c": {"type": "integer"}
	  }
	}`

	def := podDefinition(t)
	def.Component.Schema = workloadSchema
	h := &componentHandler{registry: &fakeRegistry{component: def}}

	t.Run("valid configuration returns valid=true and empty non-nil errors", func(t *testing.T) {
		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: componentID,
			Configuration: map[string]any{
				"spec": map[string]any{
					"replicas":    float64(2),
					"selector":    map[string]any{"app": "web"},
					"annotations": map[string]any{"team": "platform"},
					"mode":        "canary",
					"limit":       1.5,
					"containers": []any{
						map[string]any{
							"name":  "app",
							"ports": []any{map[string]any{"containerPort": float64(8080)}},
						},
					},
				},
				"extraTopLevel": true,
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !out.Valid || out.Errors == nil || len(out.Errors) != 0 {
			t.Errorf("out = %+v, want valid=true and empty non-nil errors", out)
		}
	})

	t.Run("reports sorted JSON Pointer errors for fields, arrays, composition, and escaped keys", func(t *testing.T) {
		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: componentID,
			Configuration: map[string]any{
				"a/b~c": "bad",
				"spec": map[string]any{
					"replicas":    "three",
					"annotations": map[string]any{"ok": "yes", "bad": 42},
					"mode":        false,
					"limit":       float64(1),
					"containers": []any{
						map[string]any{
							"ports": []any{map[string]any{"containerPort": "eighty"}},
						},
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Valid {
			t.Fatalf("expected valid=false, got %+v", out)
		}
		gotPaths := make([]string, len(out.Errors))
		for i, e := range out.Errors {
			gotPaths[i] = e.Path
		}
		wantPaths := []string{
			"/a~1b~0c",
			"/spec/annotations/bad",
			"/spec/containers/0/name",
			"/spec/containers/0/ports/0/containerPort",
			"/spec/limit",
			"/spec/mode",
			"/spec/replicas",
			"/spec/selector",
		}
		if !slices.Equal(gotPaths, wantPaths) {
			t.Errorf("paths = %v, want %v (full errors: %+v)", gotPaths, wantPaths, out.Errors)
		}
		wantSubstrings := map[string]string{
			"/spec/limit": "multiple alternatives",
			"/spec/mode":  "at least one allowed schema",
		}
		for _, e := range out.Errors {
			if e.Message == "" {
				t.Errorf("empty message for %s", e.Path)
			}
			if wantMsg, ok := wantSubstrings[e.Path]; ok {
				if !strings.Contains(e.Message, wantMsg) {
					t.Errorf("message for %s = %q, want substring %q", e.Path, e.Message, wantMsg)
				}
				delete(wantSubstrings, e.Path)
			}
		}
		if len(wantSubstrings) != 0 {
			t.Errorf("missing expected composition errors: %v", wantSubstrings)
		}
	})

	t.Run("reports oneOf zero matches", func(t *testing.T) {
		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: componentID,
			Configuration: map[string]any{
				"spec": map[string]any{
					"selector":   map[string]any{},
					"containers": []any{},
					"limit":      false,
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Valid || len(out.Errors) != 1 || out.Errors[0].Path != "/spec/limit" || !strings.Contains(out.Errors[0].Message, "none matched") {
			t.Errorf("out = %+v, want single oneOf none-matched error at /spec/limit", out)
		}
	})
}

func TestValidateComponentConfig_MCP(t *testing.T) {
	def := podDefinition(t)
	def.Component.Schema = `{
	  "type": "object",
	  "required": ["spec"],
	  "properties": {
	    "spec": {
	      "type": "object",
	      "properties": {
	        "replicas": {"type": "integer", "minimum": 1}
	      }
	    }
	  }
	}`

	for _, version := range protocolVersions {
		t.Run(version, func(t *testing.T) {
			cs := connect(t, &fakeRegistry{component: def}, version)

			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "validate_component_config",
				Arguments: map[string]any{
					"id":            componentID,
					"configuration": map[string]any{"spec": map[string]any{"replicas": 3}},
				},
			})
			if err != nil || res.IsError {
				t.Fatalf("valid CallTool failed: err=%v isError=%v content=%v", err, res.IsError, res.Content)
			}
			var okOut ValidateComponentConfigOut
			if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &okOut); err != nil {
				t.Fatalf("unmarshal valid output: %v", err)
			}
			if !okOut.Valid || len(okOut.Errors) != 0 {
				t.Errorf("okOut = %+v, want valid=true", okOut)
			}

			res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name: "validate_component_config",
				Arguments: map[string]any{
					"id":            componentID,
					"configuration": map[string]any{"spec": map[string]any{"replicas": 1.5}},
				},
			})
			if err != nil || res.IsError {
				t.Fatalf("invalid-config CallTool returned tool/protocol error: err=%v isError=%v content=%v", err, res.IsError, res.Content)
			}
			var badOut ValidateComponentConfigOut
			if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &badOut); err != nil {
				t.Fatalf("unmarshal invalid output: %v", err)
			}
			if badOut.Valid || len(badOut.Errors) != 1 || badOut.Errors[0].Path != "/spec/replicas" {
				t.Errorf("badOut = %+v, want single error at /spec/replicas", badOut)
			}
		})
	}
}
