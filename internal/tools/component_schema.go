package tools

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"reflect"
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
	if err := d.Decode(&root); err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more text after the end of the schema")
	}
	return root, nil
}

// schemaLevel returns the part of root at path with one level of fields, as
// JSON Schema, and the paths of the fields that have fields of their own.
// Everything else in that part, such as defaults and patterns, is kept.
//
// path is made of field names joined by dots, with a backslash before any dot
// or backslash inside a name. Lists and maps are stepped into without an index
// or key. An empty path means the top level.
func schemaLevel(root any, path string) (level string, morePaths []string, err error) {
	node := root
	for rest, more := path, path != ""; more; {
		var name, after string
		name, after, more = cutPath(rest)
		field, _, ok := namedField(node, name)
		if !ok {
			parent := strings.TrimSuffix(strings.TrimSuffix(path, rest), ".")
			return "", nil, ErrSchemaPathNotFound(rest, parent, fieldNames(node))
		}
		node, rest = field, after
	}

	more := map[string]bool{}
	cut, _ := cutSchema(node, func(field string) {
		field = escapeName.Replace(field)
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
			delete(out, "required")             // names fields that are no longer there
			delete(out, "additionalProperties") // would now cover those fields too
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
		if child, ok := out[key].(map[string]any); ok {
			c, r := cutSchema(child, onCut)
			out[key], removed = c, removed || r
		}
	}
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if children, ok := m[key].([]any); ok {
			list := make([]any, len(children))
			cutAny := false
			for i, child := range children {
				c, r := cutSchema(child, onCut)
				list[i], cutAny = c, cutAny || r
			}
			removed = removed || cutAny
			if key != "oneOf" || !cutAny && !cutToSame(children, list) {
				out[key] = list
				continue
			}
			// What told the alternatives apart may be gone, so a value can
			// now match more than one of them.
			delete(out, "oneOf")
			if _, taken := out["anyOf"]; taken {
				all, _ := out["allOf"].([]any)
				out["allOf"] = append(all, map[string]any{"anyOf": list})
			} else {
				out["anyOf"] = list
			}
		}
	}
	return out, removed
}

// cutToSame reports whether two different alternatives became the same when
// they were cut.
func cutToSame(before, after []any) bool {
	for i := range after {
		for j := range i {
			if reflect.DeepEqual(after[i], after[j]) && !reflect.DeepEqual(before[i], before[j]) {
				return true
			}
		}
	}
	return false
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

// escapeName writes a field name the way it appears in a path.
var escapeName = strings.NewReplacer(`\`, `\\`, `.`, `\.`)

// cutPath returns the first field name in path and the path after its dot.
// more reports whether there was a dot.
func cutPath(path string) (name, rest string, more bool) {
	var b strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] == '.' {
			return b.String(), path[i+1:], true
		}
		if path[i] == '\\' && i+1 < len(path) {
			i++
		}
		b.WriteByte(path[i])
	}
	return b.String(), "", false
}

// namedField returns node's field with that name. A schema can define a field
// more than once; the definitions are then returned together. sometimes
// reports that only some of node's alternatives define the field.
func namedField(node any, name string) (field any, sometimes, ok bool) {
	m, isMap := node.(map[string]any)
	if !isMap {
		return nil, false, false
	}
	type definition struct {
		schema    any
		sometimes bool
	}
	var found []definition
	add := func(child any) {
		if f, s, ok := namedField(child, name); ok {
			found = append(found, definition{f, s})
		}
	}
	if fields, ok := m["properties"].(map[string]any); ok {
		if f, ok := fields[name]; ok {
			found = append(found, definition{schema: f})
		}
	}
	add(m["items"])
	add(m["additionalProperties"])
	all, _ := m["allOf"].([]any)
	for _, child := range all {
		add(child)
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		children, _ := m[key].([]any)
		var schemas []any
		some := false
		for _, child := range children {
			f, s, ok := namedField(child, name)
			if ok {
				schemas = append(schemas, f)
			}
			some = some || s || !ok
		}
		switch len(schemas) {
		case 0:
		case 1:
			found = append(found, definition{schemas[0], some})
		default:
			// Not oneOf: the alternatives can differ in other fields only,
			// and then a value may match more than one of these.
			found = append(found, definition{map[string]any{"anyOf": schemas}, some})
		}
	}
	switch len(found) {
	case 0:
		return nil, false, false
	case 1:
		return found[0].schema, found[0].sometimes, true
	}
	list := make([]any, len(found))
	for i, d := range found {
		list[i] = d.schema
		if d.sometimes { // must not become a rule for every value
			list[i] = map[string]any{"anyOf": []any{d.schema, map[string]any{}}}
		}
	}
	return map[string]any{"allOf": list}, false, true
}

// fieldNames returns the sorted names of node's own fields, as written in a path.
func fieldNames(node any) []string {
	names := map[string]bool{}
	for _, fields := range fieldMaps(node) {
		for name := range fields {
			names[escapeName.Replace(name)] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}
