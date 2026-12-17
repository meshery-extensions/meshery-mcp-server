package tools

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// deploymentSchema has the shapes real component schemas use: fields behind a
// one-entry allOf, lists, maps and value rules such as default and pattern.
const deploymentSchema = `{
  "type": "object",
  "properties": {
    "spec": {
      "description": "Desired state",
      "default": {},
      "allOf": [{
        "type": "object",
        "required": ["template"],
        "properties": {
          "replicas": {"type": "integer", "format": "int32", "default": 1, "maximum": 9223372036854775807},
          "template": {
            "type": "object",
            "properties": {
              "containers": {
                "type": "array",
                "description": "List of containers",
                "items": {
                  "type": "object",
                  "required": ["name"],
                  "properties": {
                    "name": {"type": "string", "pattern": "^[a-z]+$"},
                    "args": {"type": "array", "items": {"type": "string"}},
                    "ports": {"type": "array", "items": {"type": "object", "required": ["containerPort"], "properties": {"containerPort": {"type": "integer"}}}}
                  }
                }
              }
            }
          },
          "labels": {"type": "object", "additionalProperties": {"type": "string"}},
          "volumes": {"type": "object", "additionalProperties": {"type": "object", "properties": {"size": {"type": "string"}}}},
          "maxSurge": {"oneOf": [{"type": "string"}, {"type": "integer"}]},
          "source": {"oneOf": [{"type": "object", "properties": {"git": {"type": "string"}}}, {"type": "object", "properties": {"oci": {"type": "string"}}}]},
          "example.com/zone": {"type": "object", "properties": {"id": {"type": "string"}}},
          "note": "textarea"
        }
      }]
    }
  }
}`

func getComponentWithSchema(t *testing.T, schema, path string) *mcp.CallToolResult {
	t.Helper()
	def := podDefinition(t)
	def.Component.Schema = schema
	args := map[string]any{"id": componentID}
	if path != "" {
		args["path"] = path
	}
	cs := connect(t, &fakeRegistry{component: def}, protocolVersions[0])
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_component", Arguments: args})
	if err != nil {
		t.Fatalf("CallTool returned a protocol error: %v", err)
	}
	return res
}

func resultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content = %T, want text", res.Content[0])
	}
	return text.Text
}

func TestGetComponent_SchemaPath(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantSchema string
		wantMore   []string
	}{
		{
			name:       "no path returns the top level only",
			wantSchema: `{"type":"object","properties":{"spec":{"description":"Desired state","default":{},"allOf":[{"type":"object"}]}}}`,
			wantMore:   []string{"spec"},
		},
		{
			name: "one level, with every rule kept",
			path: "spec",
			wantSchema: `{"description":"Desired state","default":{},"allOf":[{"type":"object","required":["template"],"properties":{
				"replicas":{"type":"integer","format":"int32","default":1,"maximum":9223372036854775807},
				"template":{"type":"object"},
				"labels":{"type":"object","additionalProperties":{"type":"string"}},
				"volumes":{"type":"object","additionalProperties":{"type":"object"}},
				"maxSurge":{"oneOf":[{"type":"string"},{"type":"integer"}]},
				"source":{"anyOf":[{"type":"object"},{"type":"object"}]},
				"example.com/zone":{"type":"object"},
				"note":"textarea"}}]}`,
			wantMore: []string{`spec.example\.com/zone`, "spec.source", "spec.template", "spec.volumes"},
		},
		{
			name:       "the path of a field with alternatives keeps oneOf",
			path:       "spec.source",
			wantSchema: `{"oneOf":[{"type":"object","properties":{"git":{"type":"string"}}},{"type":"object","properties":{"oci":{"type":"string"}}}]}`,
			wantMore:   []string{},
		},
		{
			name: "a list is stepped into without an index",
			path: "spec.template.containers",
			wantSchema: `{"type":"array","description":"List of containers","items":{"type":"object","required":["name"],"properties":{
				"name":{"type":"string","pattern":"^[a-z]+$"},
				"args":{"type":"array","items":{"type":"string"}},
				"ports":{"type":"array","items":{"type":"object"}}}}}`,
			wantMore: []string{"spec.template.containers.ports"},
		},
		{
			name:       "a field without fields of its own",
			path:       "spec.replicas",
			wantSchema: `{"type":"integer","format":"int32","default":1,"maximum":9223372036854775807}`,
			wantMore:   []string{},
		},
		{
			name:       "a map is stepped into without a key",
			path:       "spec.volumes.size",
			wantSchema: `{"type":"string"}`,
			wantMore:   []string{},
		},
		{
			name:       "a field inside an alternative",
			path:       "spec.source.oci",
			wantSchema: `{"type":"string"}`,
			wantMore:   []string{},
		},
		{
			name:       "a field name with a dot in it",
			path:       `spec.example\.com/zone.id`,
			wantSchema: `{"type":"string"}`,
			wantMore:   []string{},
		},
		{
			name:       "a field whose schema is not an object",
			path:       "spec.note",
			wantSchema: `"textarea"`,
			wantMore:   []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := getComponentWithSchema(t, deploymentSchema, tt.path)
			if res.IsError {
				t.Fatalf("unexpected tool error: %s", resultText(t, res))
			}
			var out struct {
				Schema    string   `json:"schema"`
				MorePaths []string `json:"morePaths"`
			}
			if err := json.Unmarshal([]byte(resultText(t, res)), &out); err != nil {
				t.Fatalf("unmarshal result: %v", err)
			}
			if got, want := decodeSchema(t, out.Schema), decodeSchema(t, tt.wantSchema); !reflect.DeepEqual(got, want) {
				t.Errorf("schema = %s\nwant %s", out.Schema, tt.wantSchema)
			}
			if !slices.Equal(out.MorePaths, tt.wantMore) || out.MorePaths == nil {
				t.Errorf("morePaths = %#v, want %#v", out.MorePaths, tt.wantMore)
			}
		})
	}
}

// decodeSchema keeps numbers as written, so a rounded limit fails the test.
func decodeSchema(t *testing.T, s string) any {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatalf("decode schema %q: %v", s, err)
	}
	return v
}

func TestGetComponent_SchemaErrors(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		path   string
		code   string
		want   []string
	}{
		{name: "unknown field names the part that is wrong", schema: deploymentSchema, path: "spec.template.container.name",
			code: ErrSchemaPathNotFoundCode, want: []string{`"container.name" was not found under "spec.template"`, "containers"}},
		{name: "unknown field at the top level", schema: deploymentSchema, path: "sepc",
			code: ErrSchemaPathNotFoundCode, want: []string{`"sepc" was not found at the top level`, "spec"}},
		{name: "path goes past a field without fields", schema: deploymentSchema, path: "spec.replicas.min",
			code: ErrSchemaPathNotFoundCode, want: []string{`"min" was not found under "spec.replicas"`, "has no fields"}},
		{name: "path ends with a dot", schema: deploymentSchema, path: "spec.",
			code: ErrSchemaPathNotFoundCode, want: []string{`"" was not found under "spec"`}},
		{name: "path has an empty part", schema: deploymentSchema, path: "spec..template",
			code: ErrSchemaPathNotFoundCode, want: []string{`".template" was not found under "spec"`}},
		{name: "dot in a field name is not escaped", schema: deploymentSchema, path: "spec.example.com/zone",
			code: ErrSchemaPathNotFoundCode, want: []string{`"example.com/zone" was not found under "spec"`, `example\.com/zone`}},
		{name: "unknown field under an escaped name", schema: deploymentSchema, path: `spec.example\.com/zone.name`,
			code: ErrSchemaPathNotFoundCode, want: []string{`"name" was not found under "spec.example\.com/zone"`, "id"}},
		{name: "component without a schema", schema: "", path: "spec",
			code: ErrSchemaPathNotFoundCode, want: []string{`"spec" was not found at the top level`}},
		{name: "schema is not valid JSON", schema: `{"type":`,
			code: ErrParseComponentSchemaCode, want: []string{componentID}},
		{name: "text after the schema", schema: `{"type":"object"} trailing`,
			code: ErrParseComponentSchemaCode, want: []string{componentID}},
		{name: "a second schema after the first", schema: `{"type":"object"} {"type":"string"}`,
			code: ErrParseComponentSchemaCode, want: []string{componentID}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			def := podDefinition(t)
			def.Component.Schema = tt.schema
			h := &componentHandler{registry: &fakeRegistry{component: def}}

			_, _, err := h.getComponent(context.Background(), nil, GetComponentIn{ID: componentID, Path: tt.path})
			wantError(t, err, tt.code, tt.want...)
		})
	}
}

func TestGetComponent_EmptySchema(t *testing.T) {
	def := podDefinition(t)
	def.Component.Schema = ""
	h := &componentHandler{registry: &fakeRegistry{component: def}}

	_, out, err := h.getComponent(context.Background(), nil, GetComponentIn{ID: componentID})
	if err != nil {
		t.Fatalf("a component without a schema should still be returned: %v", err)
	}
	if out.Schema != "{}" || out.MorePaths == nil || len(out.MorePaths) != 0 {
		t.Errorf("schema = %q, morePaths = %#v, want an empty schema and an empty list", out.Schema, out.MorePaths)
	}
}

// A schema can define the same field more than once, for example to add rules
// to it in one of several alternatives. All definitions must be returned.
func TestSchemaLevel_FieldDefinedTwice(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		want   string
	}{
		{
			name:   "in properties and in an alternative",
			schema: `{"properties":{"a":{"type":"object"}},"anyOf":[{"properties":{"a":{"properties":{"b":{"type":"string"}}}}}]}`,
			want:   `{"allOf":[{"type":"object"},{"properties":{"b":{"type":"string"}}}]}`,
		},
		{
			name:   "in two alternatives",
			schema: `{"oneOf":[{"properties":{"a":{"properties":{"b":{"type":"string"}}}}},{"properties":{"a":{"properties":{"c":{"type":"string"}}}}}]}`,
			want:   `{"anyOf":[{"properties":{"b":{"type":"string"}}},{"properties":{"c":{"type":"string"}}}]}`,
		},
		{
			name:   "the same way in two alternatives that differ in another field",
			schema: `{"oneOf":[{"properties":{"kind":{"enum":["x"]},"a":{"type":"string"}}},{"properties":{"kind":{"enum":["y"]},"a":{"type":"string"}}}]}`,
			want:   `{"anyOf":[{"type":"string"},{"type":"string"}]}`,
		},
		{
			// From the Gateway API: an address is an IP only when its type says so.
			name:   "with an extra rule in only one alternative",
			schema: `{"properties":{"a":{"type":"string"}},"oneOf":[{"properties":{"type":{"enum":["IPAddress"]},"a":{"format":"ipv4"}}},{"properties":{"type":{"enum":["Hostname"]}}}]}`,
			want:   `{"allOf":[{"type":"string"},{"anyOf":[{"format":"ipv4"},{}]}]}`,
		},
		{
			name:   "with the extra rule further down",
			schema: `{"allOf":[{"properties":{"a":{"type":"string"}}},{"oneOf":[{"properties":{"a":{"format":"ipv4"}}},{"properties":{"b":{}}}]}]}`,
			want:   `{"allOf":[{"type":"string"},{"anyOf":[{"format":"ipv4"},{}]}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := schemaLevel(decodeSchema(t, tt.schema), "a")
			if err != nil {
				t.Fatalf("schemaLevel: %v", err)
			}
			if !reflect.DeepEqual(decodeSchema(t, got), decodeSchema(t, tt.want)) {
				t.Errorf("schema = %s, want %s", got, tt.want)
			}
		})
	}
}

// Cutting can remove what told the alternatives of a oneOf apart. A value that
// the original accepts must not then be rejected for matching more than one.
func TestSchemaLevel_CutOneOf(t *testing.T) {
	tests := []struct {
		name   string
		schema string
		want   string
	}{
		{
			name: "beside its own anyOf and allOf",
			schema: `{"properties":{"src":{
				"allOf":[{"minProperties":1}],
				"anyOf":[{"maxProperties":2},{"type":"null"}],
				"oneOf":[{"required":["a"],"properties":{"a":{}}},{"required":["b"],"properties":{"b":{}}}]}}}`,
			want: `{"properties":{"src":{
				"allOf":[{"minProperties":1},{"anyOf":[{},{}]}],
				"anyOf":[{"maxProperties":2},{"type":"null"}]}}}`,
		},
		{
			name:   "inside list items",
			schema: `{"properties":{"src":{"items":{"oneOf":[{"properties":{"a":{}}},{"properties":{"b":{}}}]}}}}`,
			want:   `{"properties":{"src":{"items":{"anyOf":[{},{}]}}}}`,
		},
		{
			name: "the returned level's own alternatives keep oneOf",
			schema: `{"oneOf":[
				{"required":["http"],"properties":{"http":{"type":"object","properties":{"path":{"type":"string"}}}}},
				{"required":["tcp"],"properties":{"tcp":{"type":"object","properties":{"port":{"type":"integer"}}}}}]}`,
			want: `{"oneOf":[
				{"required":["http"],"properties":{"http":{"type":"object"}}},
				{"required":["tcp"],"properties":{"tcp":{"type":"object"}}}]}`,
		},
		{
			name: "the returned level's alternatives are the same once cut",
			schema: `{"oneOf":[
				{"required":["a"],"properties":{"a":{"required":["x"],"properties":{"x":{}}}}},
				{"required":["a"],"properties":{"a":{"required":["y"],"properties":{"y":{}}}}}]}`,
			want: `{"anyOf":[
				{"required":["a"],"properties":{"a":{}}},
				{"required":["a"],"properties":{"a":{}}}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := decodeSchema(t, tt.schema)
			got, _, err := schemaLevel(root, "")
			if err != nil {
				t.Fatalf("schemaLevel: %v", err)
			}
			if !reflect.DeepEqual(decodeSchema(t, got), decodeSchema(t, tt.want)) {
				t.Errorf("schema = %s, want %s", got, tt.want)
			}
			if !reflect.DeepEqual(root, decodeSchema(t, tt.schema)) {
				t.Errorf("the input schema was changed: %v", root)
			}
		})
	}
}

// additionalProperties covers the fields that properties doesn't name. Once
// properties is cut, it must not apply to the fields that were named there.
func TestSchemaLevel_CutAdditionalProperties(t *testing.T) {
	for _, additional := range []string{`false`, `{"type":"integer"}`} {
		t.Run(additional, func(t *testing.T) {
			object := `{"type":"object","additionalProperties":` + additional + `,"properties":{"x":{"type":"string"}}}`
			root := decodeSchema(t, `{"properties":{"a":`+object+`}}`)
			for path, want := range map[string]string{
				"":  `{"properties":{"a":{"type":"object"}}}`,
				"a": object,
			} {
				got, _, err := schemaLevel(root, path)
				if err != nil {
					t.Fatalf("schemaLevel(%q): %v", path, err)
				}
				if !reflect.DeepEqual(decodeSchema(t, got), decodeSchema(t, want)) {
					t.Errorf("schemaLevel(%q) = %s, want %s", path, got, want)
				}
			}
		})
	}
}

// A field name can contain dots and backslashes, so "a.b" can be both a field
// and the path to b under a. Every path in morePaths must lead to its own field.
func TestSchemaLevel_DottedNames(t *testing.T) {
	root := decodeSchema(t, `{"properties":{
		"a.b": {"properties":{"x":{"type":"integer"}}},
		"a": {"properties":{"b":{"properties":{"y":{"type":"string"}}}}},
		"a\\": {"properties":{"b":{"properties":{"z":{"type":"boolean"}}}}}}}`)
	tests := []struct {
		path       string
		wantSchema string
		wantMore   []string
	}{
		{path: "", wantSchema: `{"properties":{"a.b":{},"a":{},"a\\":{}}}`, wantMore: []string{`a`, `a\.b`, `a\\`}},
		{path: "a", wantSchema: `{"properties":{"b":{}}}`, wantMore: []string{`a.b`}},
		{path: "a.b", wantSchema: `{"properties":{"y":{"type":"string"}}}`, wantMore: []string{}},
		{path: `a\.b`, wantSchema: `{"properties":{"x":{"type":"integer"}}}`, wantMore: []string{}},
		{path: `a\\.b`, wantSchema: `{"properties":{"z":{"type":"boolean"}}}`, wantMore: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got, more, err := schemaLevel(root, tt.path)
			if err != nil {
				t.Fatalf("schemaLevel: %v", err)
			}
			if !reflect.DeepEqual(decodeSchema(t, got), decodeSchema(t, tt.wantSchema)) {
				t.Errorf("schema = %s, want %s", got, tt.wantSchema)
			}
			if !slices.Equal(more, tt.wantMore) {
				t.Errorf("morePaths = %q, want %q", more, tt.wantMore)
			}
		})
	}
}

// TestSchemaLevel_NothingIsLost follows every path the levels point to, puts
// the levels back together and compares the result with the original.
func TestSchemaLevel_NothingIsLost(t *testing.T) {
	root := decodeSchema(t, deploymentSchema)

	var rebuild func(path string) any
	rebuild = func(path string) any {
		level, morePaths, err := schemaLevel(root, path)
		if err != nil {
			t.Fatalf("schemaLevel(%q): %v", path, err)
		}
		node := decodeSchema(t, level)
		for _, more := range morePaths {
			name := strings.TrimPrefix(strings.TrimPrefix(more, path), ".")
			name = strings.ReplaceAll(name, `\.`, ".")
			full := rebuild(more)
			for _, fields := range fieldMaps(node) {
				if _, ok := fields[name]; ok {
					fields[name] = full
				}
			}
		}
		return node
	}

	if got := rebuild(""); !reflect.DeepEqual(got, root) {
		t.Errorf("rebuilt schema = %v\nwant %v", got, root)
	}
}
