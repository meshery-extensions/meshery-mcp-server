package tools

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// A component's JSON Schema can be hundreds of kilobytes, so get_component
// returns one level of it and the paths that lead further down.

// parseSchema decodes a component's schema. A component without one gets an
// empty schema.
func parseSchema(schema string) (any, error) {
	if schema == "" {
		return map[string]any{}, nil
	}
	d := json.NewDecoder(strings.NewReader(schema))
	d.UseNumber() // keep large limits exact
	var root any
	err := d.Decode(&root)
	return root, err
}

// schemaLevel returns the part of root at path with one level of fields, as
// JSON Schema, and the paths of the fields that have fields of their own.
// Everything else in that part, such as defaults and patterns, is kept.
//
// path is made of field names joined by dots. Lists and maps are stepped into
// without an index or key. An empty path means the top level.
func schemaLevel(root any, path string) (level string, morePaths []string, err error) {
	node := root
	for rest := path; rest != ""; {
		next, after, ok := fieldAt(node, rest)
		if !ok {
			parent := strings.TrimSuffix(strings.TrimSuffix(path, rest), ".")
			return "", nil, ErrSchemaPathNotFound(rest, parent, fieldNames(node))
		}
		node, rest = next, after
	}

	more := map[string]bool{}
	cut, _ := cutSchema(node, func(field string) {
		if path != "" {
			field = path + "." + field
		}
		more[field] = true
	})
	b, err := json.Marshal(cut)
	if err != nil {
		return "", nil, err
	}
	morePaths = slices.AppendSeq(make([]string, 0, len(more)), maps.Keys(more))
	slices.Sort(morePaths)
	return string(b), morePaths, nil
}

// cutSchema copies node without the fields that are more than one level down,
// and calls onCut with the name of each field that lost some. With a nil
// onCut, node is itself one of those fields: its own fields are left out and
// removed reports whether there were any.
func cutSchema(node any, onCut func(field string)) (cut any, removed bool) {
	m, ok := node.(map[string]any)
	if !ok {
		return node, false
	}
	out := maps.Clone(m)
	if fields, ok := m["properties"].(map[string]any); ok && len(fields) > 0 {
		if onCut == nil {
			delete(out, "properties")
			delete(out, "required") // names fields that are no longer there
			removed = true
		} else {
			level := make(map[string]any, len(fields))
			for name, field := range fields {
				c, hadFields := cutSchema(field, nil)
				if hadFields {
					onCut(name)
				}
				level[name] = c
			}
			out["properties"] = level
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if child, ok := m[key].(map[string]any); ok {
			c, r := cutSchema(child, onCut)
			out[key], removed = c, removed || r
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if children, ok := m[key].([]any); ok {
			list := make([]any, len(children))
			for i, child := range children {
				c, r := cutSchema(child, onCut)
				list[i], removed = c, removed || r
			}
			out[key] = list
		}
	}
	return out, removed
}

// fieldMaps returns every "properties" object that holds node's own fields,
// including those of its list items, map values and alternatives.
func fieldMaps(node any) []map[string]any {
	m, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found []map[string]any
	if fields, ok := m["properties"].(map[string]any); ok {
		found = append(found, fields)
	}
	for _, key := range []string{"items", "additionalProperties"} {
		found = append(found, fieldMaps(m[key])...)
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		children, _ := m[key].([]any)
		for _, child := range children {
			found = append(found, fieldMaps(child)...)
		}
	}
	return found
}

// fieldAt returns the field of node that path starts with, and the rest of
// path. A field name can contain dots, so the longest match wins.
func fieldAt(node any, path string) (field any, rest string, ok bool) {
	name := ""
	for _, n := range fieldNames(node) {
		startsPath := strings.HasPrefix(path, n+".") && len(path) > len(n)+1
		if len(n) > len(name) && (path == n || startsPath) {
			name = n
		}
	}
	if name == "" {
		return nil, "", false
	}
	field, ok = namedField(node, name)
	return field, strings.TrimPrefix(path[len(name):], "."), ok
}

// namedField returns node's field with that name. A schema can define a field
// more than once; the definitions are then returned together, under the same
// keyword that held them.
func namedField(node any, name string) (field any, ok bool) {
	m, isMap := node.(map[string]any)
	if !isMap {
		return nil, false
	}
	var found []any
	if fields, ok := m["properties"].(map[string]any); ok {
		if f, ok := fields[name]; ok {
			found = append(found, f)
		}
	}
	for _, key := range []string{"items", "additionalProperties"} {
		if f, ok := namedField(m[key], name); ok {
			found = append(found, f)
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		var inKey []any
		children, _ := m[key].([]any)
		for _, child := range children {
			if f, ok := namedField(child, name); ok {
				inKey = append(inKey, f)
			}
		}
		if len(inKey) > 1 && key != "allOf" {
			inKey = []any{map[string]any{key: inKey}}
		}
		found = append(found, inKey...)
	}
	switch len(found) {
	case 0:
		return nil, false
	case 1:
		return found[0], true
	default:
		return map[string]any{"allOf": found}, true
	}
}

// fieldNames returns the sorted names of node's own fields.
func fieldNames(node any) []string {
	names := map[string]bool{}
	for _, fields := range fieldMaps(node) {
		for name := range fields {
			names[name] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}
