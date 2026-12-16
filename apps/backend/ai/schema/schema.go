// Package schema describes the shape of a model's answer once, and gives both
// the strict JSON schema sent with the request and the check of the answer
// that came back (the model can still break a schema: a bad answer is
// retried with these problems).
//
// Strict structured output rules apply: every property is required and no
// others are allowed. A field that may be missing is Nullable, never optional.
package schema

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Schema is one node: an object, array, string, integer, number, boolean or enum.
type Schema struct {
	kind        string
	description string
	nullable    bool
	enum        []string
	props       []Prop
	items       *Schema
	min, max    *float64
	maxItems    *int
}

// Prop is one property of an object, in the order it is declared.
type Prop struct {
	Name   string
	Schema *Schema
}

func Object(props ...Prop) *Schema      { return &Schema{kind: "object", props: props} }
func Field(name string, s *Schema) Prop { return Prop{Name: name, Schema: s} }
func Array(items *Schema) *Schema       { return &Schema{kind: "array", items: items} }
func String() *Schema                   { return &Schema{kind: "string"} }
func Integer() *Schema                  { return &Schema{kind: "integer"} }
func Number() *Schema                   { return &Schema{kind: "number"} }
func Boolean() *Schema                  { return &Schema{kind: "boolean"} }
func Enum(values ...string) *Schema     { return &Schema{kind: "string", enum: values} }

// Describe adds a description the model reads.
func (s *Schema) Describe(d string) *Schema { c := *s; c.description = d; return &c }

// Nullable also allows null.
func (s *Schema) Nullable() *Schema { c := *s; c.nullable = true; return &c }

// Min is the smallest number allowed (inclusive).
func (s *Schema) Min(n float64) *Schema { c := *s; c.min = &n; return &c }

// Max is the largest number allowed (inclusive).
func (s *Schema) Max(n float64) *Schema { c := *s; c.max = &n; return &c }

// MaxItems is the longest an array may be.
func (s *Schema) MaxItems(n int) *Schema { c := *s; c.maxItems = &n; return &c }

// JSON is the schema as JSON Schema, for the request's text format.
func (s *Schema) JSON() map[string]any {
	out := s.inner()
	switch {
	case s.nullable && s.enum == nil && (s.kind == "string" || s.kind == "integer" || s.kind == "number" || s.kind == "boolean"):
		out["type"] = []string{s.kind, "null"}
	case s.nullable:
		out = map[string]any{"anyOf": []any{out, map[string]any{"type": "null"}}}
	}
	if s.description != "" {
		out["description"] = s.description
	}
	return out
}

func (s *Schema) inner() map[string]any {
	out := map[string]any{"type": s.kind}
	switch s.kind {
	case "object":
		props := make(map[string]any, len(s.props))
		required := make([]string, len(s.props))
		for i, p := range s.props {
			props[p.Name] = p.Schema.JSON()
			required[i] = p.Name
		}
		out["properties"] = props
		out["required"] = required
		out["additionalProperties"] = false
	case "array":
		out["items"] = s.items.JSON()
		if s.maxItems != nil {
			out["maxItems"] = *s.maxItems
		}
	case "string":
		if s.enum != nil {
			out["enum"] = s.enum
		}
	case "integer", "number":
		if s.min != nil {
			out["minimum"] = *s.min
		}
		if s.max != nil {
			out["maximum"] = *s.max
		}
	}
	return out
}

// Problems lists where a decoded JSON value (from encoding/json into any)
// breaks the schema, as "path: problem", at most limit of them. Empty when it fits.
func (s *Schema) Problems(v any, limit int) []string {
	var out []string
	s.check(v, "", &out, limit)
	return out
}

func (s *Schema) check(v any, path string, out *[]string, limit int) {
	if len(*out) >= limit {
		return
	}
	add := func(format string, args ...any) {
		at := path
		if at == "" {
			at = "(root)"
		}
		*out = append(*out, at+": "+fmt.Sprintf(format, args...))
	}
	if v == nil {
		if !s.nullable {
			add("expected %s, got null", s.kind)
		}
		return
	}
	switch s.kind {
	case "object":
		obj, ok := v.(map[string]any)
		if !ok {
			add("expected object")
			return
		}
		for _, p := range s.props {
			val, present := obj[p.Name]
			if !present {
				add("missing %q", p.Name)
				continue
			}
			p.Schema.check(val, join(path, p.Name), out, limit)
		}
		for name := range obj {
			if !slices.ContainsFunc(s.props, func(p Prop) bool { return p.Name == name }) {
				add("unexpected property %q", name)
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			add("expected array")
			return
		}
		if s.maxItems != nil && len(arr) > *s.maxItems {
			add("at most %d items, got %d", *s.maxItems, len(arr))
		}
		for i, item := range arr {
			s.items.check(item, join(path, fmt.Sprint(i)), out, limit)
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			add("expected string")
			return
		}
		if s.enum != nil && !slices.Contains(s.enum, str) {
			add("must be one of %s", strings.Join(s.enum, ", "))
		}
	case "integer", "number":
		n, ok := v.(float64)
		if !ok {
			add("expected %s", s.kind)
			return
		}
		if s.kind == "integer" && n != math.Trunc(n) {
			add("expected integer")
		}
		if s.min != nil && n < *s.min {
			add("must be at least %v", *s.min)
		}
		if s.max != nil && n > *s.max {
			add("must be at most %v", *s.max)
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			add("expected boolean")
		}
	}
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// Example is the smallest value that fits the schema: null where allowed,
// empty arrays, the first enum value, the minimum number. For dry runs that
// build requests without calling a model.
func (s *Schema) Example() any {
	if s.nullable {
		return nil
	}
	switch s.kind {
	case "object":
		obj := make(map[string]any, len(s.props))
		for _, p := range s.props {
			obj[p.Name] = p.Schema.Example()
		}
		return obj
	case "array":
		return []any{}
	case "string":
		if len(s.enum) > 0 {
			return s.enum[0]
		}
		return "example"
	case "integer", "number":
		if s.min != nil {
			return *s.min
		}
		return 0.0
	case "boolean":
		return false
	}
	return nil
}
