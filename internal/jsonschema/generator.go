// Package jsonschema provides JSON Schema generation for mdschema configuration files.
package jsonschema

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/invopop/jsonschema"
	"github.com/jackchuka/mdschema/internal/schema"
)

// lookupComment reads descriptions from lc: (line comment) or hc: (head comment) struct tags.
// This makes lc:/hc: the single source of truth for both yaml-comment and JSON Schema descriptions.
func lookupComment(t reflect.Type, fieldName string) string {
	if fieldName == "" {
		return ""
	}
	f, found := t.FieldByName(fieldName)
	if !found {
		return ""
	}
	// Try lc: first (line comment - most common)
	if desc := f.Tag.Get("lc"); desc != "" {
		return capitalizeFirst(desc)
	}
	// Fall back to hc: (head comment - used on top-level Schema fields)
	return capitalizeFirst(f.Tag.Get("hc"))
}

// capitalizeFirst capitalizes the first letter of a string.
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Generate creates a JSON Schema from the Schema type for editor autocomplete and validation.
func Generate() ([]byte, error) {
	r := &jsonschema.Reflector{
		DoNotReference: false,
		LookupComment:  lookupComment,
	}

	// Reflect the main Schema type
	s := r.Reflect(&schema.Schema{})

	// Also reflect the types that are referenced in custom JSONSchema() methods
	// but not automatically discovered by the reflector.
	// We use a fresh reflector with ExpandedStruct to get inline definitions.
	inlineReflector := &jsonschema.Reflector{
		DoNotReference: true,
		ExpandedStruct: true,
		LookupComment:  lookupComment,
	}

	// Additional types that need explicit definitions
	additionalTypes := []struct {
		name string
		typ  reflect.Type
	}{
		{"CodeBlockRule", reflect.TypeOf(schema.CodeBlockRule{})},
		{"ImageRule", reflect.TypeOf(schema.ImageRule{})},
		{"TableRule", reflect.TypeOf(schema.TableRule{})},
		{"ListRule", reflect.TypeOf(schema.ListRule{})},
		{"WordCountRule", reflect.TypeOf(schema.WordCountRule{})},
		{"ParagraphRule", reflect.TypeOf(schema.ParagraphRule{})},
		{"CountConstraint", reflect.TypeOf(schema.CountConstraint{})},
	}

	for _, t := range additionalTypes {
		def := inlineReflector.ReflectFromType(t.typ)
		// Clear metadata that shouldn't be in definitions
		def.Version = ""
		def.ID = ""
		if s.Definitions == nil {
			s.Definitions = make(jsonschema.Definitions)
		}
		s.Definitions[t.name] = def
	}

	// Accept "x-" extension keys wherever unknown keys are rejected, matching
	// the loader, which ignores them.
	allowExtensionKeys(s, make(map[*jsonschema.Schema]bool))

	// Set schema metadata
	s.ID = "https://raw.githubusercontent.com/jackchuka/mdschema/main/schema.json"
	s.Title = "mdschema"
	s.Description = "Schema for mdschema YAML configuration files (.mdschema.yml)"

	return json.MarshalIndent(s, "", "  ")
}

// allowExtensionKeys adds patternProperties {"^x-": {}} to every object schema
// that sets additionalProperties: false, so editors accept user metadata keys
// (OpenAPI-style "x-..." extensions) that the loader already ignores.
func allowExtensionKeys(s *jsonschema.Schema, seen map[*jsonschema.Schema]bool) {
	if s == nil || seen[s] {
		return
	}
	seen[s] = true

	if s.AdditionalProperties == jsonschema.FalseSchema {
		if s.PatternProperties == nil {
			s.PatternProperties = make(map[string]*jsonschema.Schema)
		}
		// Any value is allowed. An empty Schema would marshal as `true`, so
		// the description also keeps this an object ({}-equivalent) and shows
		// up in editor hover text.
		s.PatternProperties["^"+schema.ExtensionKeyPrefix] = &jsonschema.Schema{
			Description: "Extension key for your own metadata; ignored by mdschema",
		}
	}

	for _, def := range s.Definitions {
		allowExtensionKeys(def, seen)
	}
	if s.Properties != nil {
		for pair := s.Properties.Oldest(); pair != nil; pair = pair.Next() {
			allowExtensionKeys(pair.Value, seen)
		}
	}
	allowExtensionKeys(s.Items, seen)
	for _, sub := range s.OneOf {
		allowExtensionKeys(sub, seen)
	}
	for _, sub := range s.AnyOf {
		allowExtensionKeys(sub, seen)
	}
	for _, sub := range s.AllOf {
		allowExtensionKeys(sub, seen)
	}
}
