package jsonschema

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestGenerate(t *testing.T) {
	schemaBytes, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	// Verify it's valid JSON
	var parsed map[string]any
	if err := json.Unmarshal(schemaBytes, &parsed); err != nil {
		t.Fatalf("Generated schema is not valid JSON: %v", err)
	}

	// Verify key schema properties exist
	if _, ok := parsed["$schema"]; !ok {
		t.Error("Generated schema missing $schema")
	}

	if _, ok := parsed["$id"]; !ok {
		t.Error("Generated schema missing $id")
	}

	if title, ok := parsed["title"]; !ok || title != "mdschema" {
		t.Errorf("Generated schema title = %v, want 'mdschema'", title)
	}

	// Verify definitions exist
	defs, ok := parsed["$defs"].(map[string]any)
	if !ok {
		t.Fatal("Generated schema missing $defs")
	}

	// Verify Schema type is defined
	schemaDef, ok := defs["Schema"].(map[string]any)
	if !ok {
		t.Fatal("Generated schema missing Schema definition")
	}

	// Verify Schema has properties
	props, ok := schemaDef["properties"].(map[string]any)
	if !ok {
		t.Fatal("Schema definition missing properties")
	}

	requiredProps := []string{"structure", "links", "heading_rules", "frontmatter"}
	for _, prop := range requiredProps {
		if _, ok := props[prop]; !ok {
			t.Errorf("Schema definition missing property %q", prop)
		}
	}

	// Verify definitions exist for referenced types
	requiredDefs := []string{"CodeBlockRule", "ImageRule", "TableRule", "ListRule", "WordCountRule", "StructureElement"}
	for _, def := range requiredDefs {
		if _, ok := defs[def]; !ok {
			t.Errorf("Generated schema missing definition %q", def)
		}
	}
}

func TestGenerateSchemaHasDescriptions(t *testing.T) {
	schemaBytes, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(schemaBytes, &parsed); err != nil {
		t.Fatalf("Generated schema is not valid JSON: %v", err)
	}

	// Check that description exists at top level
	if desc, ok := parsed["description"]; !ok || desc == "" {
		t.Error("Generated schema missing top-level description")
	}
}

func TestGenerateSchemaStructureElementHasOneOf(t *testing.T) {
	schemaBytes, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(schemaBytes, &parsed); err != nil {
		t.Fatalf("Generated schema is not valid JSON: %v", err)
	}

	defs := parsed["$defs"].(map[string]any)
	structureElement := defs["StructureElement"].(map[string]any)

	// StructureElement should have oneOf for string | object union type
	if _, ok := structureElement["oneOf"]; !ok {
		t.Error("StructureElement missing oneOf for union type support")
	}
}

func TestGenerateSchemaHasOrdered(t *testing.T) {
	schemaBytes, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(schemaBytes, &parsed); err != nil {
		t.Fatalf("Generated schema is not valid JSON: %v", err)
	}

	defs := parsed["$defs"].(map[string]any)
	rootProps := defs["Schema"].(map[string]any)["properties"].(map[string]any)
	elementProps := defs["StructureElement"].(map[string]any)["oneOf"].([]any)[1].(map[string]any)["properties"].(map[string]any)

	for name, props := range map[string]map[string]any{"Schema": rootProps, "StructureElement": elementProps} {
		ordered, ok := props["ordered"].(map[string]any)
		if !ok {
			t.Errorf("%s missing ordered property", name)
			continue
		}
		if ordered["type"] != "boolean" || ordered["default"] != true {
			t.Errorf("%s.ordered = %v, want boolean with default true", name, ordered)
		}
	}
}

// TestGenerateAllowsExtensionKeys checks that every object that rejects
// unknown properties still accepts "x-" keys, so editor validation agrees with
// the loader, which ignores them.
func TestGenerateAllowsExtensionKeys(t *testing.T) {
	schemaBytes, err := Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(schemaBytes, &parsed); err != nil {
		t.Fatalf("Generated schema is not valid JSON: %v", err)
	}

	closed := 0
	var walk func(node any, path string)
	walk = func(node any, path string) {
		switch n := node.(type) {
		case map[string]any:
			if ap, ok := n["additionalProperties"].(bool); ok && !ap {
				closed++
				pp, _ := n["patternProperties"].(map[string]any)
				if _, ok := pp["^x-"]; !ok {
					t.Errorf("%s: additionalProperties is false but patternProperties lacks \"^x-\"", path)
				}
			}
			for k, v := range n {
				walk(v, path+"/"+k)
			}
		case []any:
			for i, v := range n {
				walk(v, fmt.Sprintf("%s/%d", path, i))
			}
		}
	}
	walk(parsed, "#")

	// Guard against the walk silently checking nothing.
	if closed < 10 {
		t.Errorf("found only %d closed objects; expected the schema's rule types to be closed", closed)
	}

	// Spot-check the two objects users write most.
	defs := parsed["$defs"].(map[string]any)
	root := defs["Schema"].(map[string]any)
	rootPatterns, _ := root["patternProperties"].(map[string]any)
	if _, ok := rootPatterns["^x-"]; !ok {
		t.Error("top-level Schema does not accept x- keys")
	}
	element := defs["StructureElement"].(map[string]any)["oneOf"].([]any)[1].(map[string]any)
	elementPatterns, _ := element["patternProperties"].(map[string]any)
	if _, ok := elementPatterns["^x-"]; !ok {
		t.Error("StructureElement object form does not accept x- keys")
	}
}
