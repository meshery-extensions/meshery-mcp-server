package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	modelv1beta1 "github.com/meshery/schemas/models/v1beta1/model"
	componentv1beta3 "github.com/meshery/schemas/models/v1beta3/component"
)

func TestValidateComponentConfig_ArgumentsAndErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("empty or whitespace id skips the registry", func(t *testing.T) {
		for _, id := range []string{"", "   ", " \t\n"} {
			fake := &fakeRegistry{}
			h := &componentHandler{registry: fake}

			_, _, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
				ID:            id,
				Configuration: map[string]any{},
			})
			wantError(t, err, ErrRequiredArgumentCode, `"id"`)
			if fake.calls != 0 {
				t.Errorf("registry calls = %d for id=%q, want 0", fake.calls, id)
			}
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

	t.Run("rejects empty, invalid, cyclic, and external-ref schemas", func(t *testing.T) {
		badSchemas := map[string]string{
			"empty":                                     "",
			"whitespace":                                "  \n ",
			"invalid JSON":                              "{not json",
			"trailing text":                             `{"type":"object"} trailing`,
			"non-schema":                                `{"type":123}`,
			"file ref":                                  `{"$ref":"file:///etc/passwd"}`,
			"http ref":                                  `{"$ref":"https://example.com/schema.json"}`,
			"direct ref cycle":                          `{"$ref":"#"}`,
			"mutual ref cycle":                          `{"$defs":{"a":{"$ref":"#/$defs/b"},"b":{"$ref":"#/$defs/a"}},"$ref":"#/$defs/a"}`,
			"nested branch ref cycle":                   `{"anyOf":[{"$ref":"#"}]}`,
			"ref cycle under not":                       `{"not":{"$ref":"#"}}`,
			"ref cycle in a matching anyOf":             `{"anyOf":[{"$ref":"#"},{}]}`,
			"ref cycle in a matching oneOf":             `{"oneOf":[{"$ref":"#"},{}]}`,
			"ref cycle under if":                        `{"if":{"$ref":"#"},"then":{}}`,
			"ref cycle in dependentSchemas":             `{"dependentSchemas":{"a":{"$ref":"#"}}}`,
			"ref cycle in dependencies":                 `{"$schema":"http://json-schema.org/draft-07/schema#","dependencies":{"a":{"$ref":"#"}}}`,
			"ref cycle under an absent property":        `{"properties":{"a":{"not":{"$ref":"#/properties/a"}}}}`,
			"ref cycle under array items":               `{"properties":{"a":{"items":{"not":{"$ref":"#/properties/a/items"}}}}}`,
			"recursiveRef cycle":                        `{"$schema":"https://json-schema.org/draft/2019-09/schema","$recursiveRef":"#"}`,
			"recursiveRef cycle under not":              `{"$schema":"https://json-schema.org/draft/2019-09/schema","not":{"$recursiveRef":"#"}}`,
			"dynamicRef cycle under not":                `{"$dynamicAnchor":"n","not":{"$dynamicRef":"#n"}}`,
			"dynamicRef cycle through the outer anchor": `{"$id":"https://x.test/root","$dynamicAnchor":"n","not":{"$ref":"inner"},"$defs":{"i":{"$id":"inner","$dynamicRef":"#n","$defs":{"d":{"$dynamicAnchor":"n"}}}}}`,
			"recursiveRef without a cycle":              `{"$schema":"https://json-schema.org/draft/2019-09/schema","$recursiveAnchor":true,"properties":{"children":{"items":{"$recursiveRef":"#"}}}}`,
			"dynamicRef without a cycle":                `{"$dynamicAnchor":"n","properties":{"children":{"items":{"$dynamicRef":"#n"}}}}`,
			"recursiveRef to the outer anchor":          `{"$schema":"https://json-schema.org/draft/2019-09/schema","$recursiveAnchor":true,"properties":{"child":{"$ref":"#/$defs/base"}},"$defs":{"base":{"$id":"base","$recursiveAnchor":true,"$recursiveRef":"#"}}}`,
			"dynamicRef to the outer anchor":            `{"$dynamicAnchor":"n","properties":{"child":{"$ref":"#/$defs/base"}},"$defs":{"base":{"$id":"base","$dynamicAnchor":"n","$dynamicRef":"#n"}}}`,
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

func TestValidateComponentConfig_RecursiveSchema(t *testing.T) {
	ctx := context.Background()
	def := podDefinition(t)
	def.Component.Schema = `{
	  "type": "object",
	  "required": ["name"],
	  "properties": {
	    "name": {"type": "string"},
	    "child": {"$ref": "#"}
	  }
	}`
	h := &componentHandler{registry: &fakeRegistry{component: def}}

	t.Run("accepts nested recursive configuration", func(t *testing.T) {
		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: componentID,
			Configuration: map[string]any{
				"name": "root",
				"child": map[string]any{
					"name": "leaf",
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !out.Valid || len(out.Errors) != 0 {
			t.Errorf("out = %+v, want valid=true", out)
		}
	})

	t.Run("reports configuration errors inside recursive child", func(t *testing.T) {
		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: componentID,
			Configuration: map[string]any{
				"name": "root",
				"child": map[string]any{
					"name": 123,
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Valid || len(out.Errors) != 1 || out.Errors[0].Path != "/child/name" {
			t.Errorf("out = %+v, want single error at /child/name", out)
		}
	})
}

// testdata/kubernetes-service.schema.json is copied unmodified from component.schema in
// github.com/meshery/meshery at commit 01b88310e13df393e84899a49beb070c2fb28aee
// (models/kubernetes/v1.37.1/v1.0.0/components/Service.json). Service is used
// because ConfigMap defines no required properties in its Kubernetes schema.
func TestValidateComponentConfig_RealSchema(t *testing.T) {
	schemaBytes, err := os.ReadFile("testdata/kubernetes-service.schema.json")
	if err != nil {
		t.Fatalf("read Service schema fixture: %v", err)
	}

	const serviceID = "6a5f3b2d-9e4c-4d7f-8b8a-2c3d4e5f6a71"
	serviceDef := componentv1beta3.ComponentDefinition{
		ID:          mustUUID(t, serviceID),
		DisplayName: "Service",
		Description: "Kubernetes Service",
		Component: componentv1beta3.Component{
			Kind:    "Service",
			Version: "v1",
			Schema:  string(schemaBytes),
		},
		ModelReference: modelv1beta1.ModelReference{
			Name:  "kubernetes",
			Model: modelv1beta1.Model{Version: "v1.37.1"},
		},
	}

	ctx := context.Background()

	t.Run("accepts matching configuration", func(t *testing.T) {
		fake := &fakeRegistry{component: serviceDef}
		h := &componentHandler{registry: fake}

		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: serviceID,
			Configuration: map[string]any{
				"spec": map[string]any{
					"type":     "ClusterIP",
					"selector": map[string]any{"app": "web"},
					"ports": []any{
						map[string]any{
							"name":       "http",
							"port":       float64(80),
							"protocol":   "TCP",
							"targetPort": float64(8080),
						},
						map[string]any{
							"name":       "metrics",
							"port":       float64(9090),
							"targetPort": "metrics",
						},
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fake.calls != 1 || fake.gotID != serviceID {
			t.Errorf("registry calls=%d id=%q, want 1 and %q", fake.calls, fake.gotID, serviceID)
		}
		if !out.Valid || out.Errors == nil || len(out.Errors) != 0 {
			t.Errorf("out = %+v, want valid=true and empty non-nil errors", out)
		}
	})

	t.Run("reports wrong field type", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{component: serviceDef}}

		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: serviceID,
			Configuration: map[string]any{
				"spec": map[string]any{
					"ports": []any{
						map[string]any{
							"port": "eighty",
						},
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Valid || len(out.Errors) != 1 || out.Errors[0].Path != "/spec/ports/0/port" || out.Errors[0].Message == "" {
			t.Errorf("out = %+v, want single type error at /spec/ports/0/port", out)
		}
	})

	t.Run("reports missing required field", func(t *testing.T) {
		h := &componentHandler{registry: &fakeRegistry{component: serviceDef}}

		_, out, err := h.validateComponentConfig(ctx, nil, ValidateComponentConfigIn{
			ID: serviceID,
			Configuration: map[string]any{
				"spec": map[string]any{
					"ports": []any{
						map[string]any{
							"name": "http",
						},
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if out.Valid || len(out.Errors) != 1 || out.Errors[0].Path != "/spec/ports/0/port" || !strings.Contains(out.Errors[0].Message, `"port"`) {
			t.Errorf("out = %+v, want single missing-required error at /spec/ports/0/port", out)
		}
	})
}

func TestValidateComponentConfig_RefsWithoutCycle(t *testing.T) {
	config := map[string]any{
		"name":     "root",
		"children": []any{map[string]any{"name": "leaf"}},
	}
	for name, schema := range map[string]string{
		"recursion through items":                `{"required":["name"],"properties":{"children":{"items":{"$ref":"#"}}}}`,
		"recursion through items under anyOf":    `{"required":["name"],"properties":{"children":{"anyOf":[{"items":{"$ref":"#"}},{"type":"null"}]}}}`,
		"recursion through additionalProperties": `{"type":["object","array","string"],"additionalProperties":{"$ref":"#"}}`,
		"same definition used twice":             `{"$defs":{"o":{"type":"object"}},"allOf":[{"$ref":"#/$defs/o"},{"$ref":"#/$defs/o"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			def := podDefinition(t)
			def.Component.Schema = schema
			h := &componentHandler{registry: &fakeRegistry{component: def}}

			_, out, err := h.validateComponentConfig(context.Background(), nil, ValidateComponentConfigIn{ID: componentID, Configuration: config})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !out.Valid {
				t.Errorf("out = %+v, want valid=true", out)
			}
		})
	}
}
