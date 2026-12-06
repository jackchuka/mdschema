package rules

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/jackchuka/mdschema/internal/parser"
	"github.com/jackchuka/mdschema/internal/schema"
	"github.com/jackchuka/mdschema/internal/vast"
	"gopkg.in/yaml.v3"
)

// validateStructureYAML runs the structure rule for a schema written in YAML,
// so these tests exercise `ordered` exactly as users write it.
func validateStructureYAML(t *testing.T, schemaYAML, markdown string) []Violation {
	t.Helper()
	var s schema.Schema
	if err := yaml.Unmarshal([]byte(schemaYAML), &s); err != nil {
		t.Fatalf("yaml.Unmarshal() error: %v", err)
	}
	doc, err := parser.New().Parse("test.md", []byte(markdown))
	if err != nil {
		t.Fatalf("Parse() error: %v", err)
	}
	return NewStructureRule().ValidateWithContext(vast.NewContext(doc, &s, ""))
}

// messages returns the sorted violation messages, for order-independent
// comparison of two runs.
func messages(violations []Violation) []string {
	out := make([]string, 0, len(violations))
	for _, v := range violations {
		out = append(out, v.Message)
	}
	sort.Strings(out)
	return out
}

func assertMessages(t *testing.T, violations []Violation, want ...string) {
	t.Helper()
	got := messages(violations)
	if len(want) == 0 {
		want = []string{}
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %q\nwant %q", got, want)
	}
}

const recordChildren = `
      - heading: "## Identity"
      - heading: "## Goals"
      - heading: "## Notes"`

func TestUnorderedChildrenAnyOrder(t *testing.T) {
	doc := "# Record\n\n## Goals\n\n## Notes\n\n## Identity\n"

	t.Run("ordered by default", func(t *testing.T) {
		got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    children:`+recordChildren, doc)
		if len(got) == 0 {
			t.Fatal("expected an ordering violation without ordered: false")
		}
	})

	t.Run("ordered: true is the default", func(t *testing.T) {
		explicit := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: true
    children:`+recordChildren, doc)
		implicit := validateStructureYAML(t, `structure:
  - heading: "# Record"
    children:`+recordChildren, doc)
		if !reflect.DeepEqual(messages(explicit), messages(implicit)) {
			t.Errorf("ordered: true = %q, default = %q", messages(explicit), messages(implicit))
		}
	})

	t.Run("ordered: false accepts any order", func(t *testing.T) {
		got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: false
    children:`+recordChildren, doc)
		assertMessages(t, got)
	})
}

func TestUnorderedRootStructure(t *testing.T) {
	schemaYAML := `structure:
  - heading: "## Identity"
  - heading: "## Goals"
`
	doc := "## Goals\n\n## Identity\n"

	if got := validateStructureYAML(t, schemaYAML, doc); len(got) == 0 {
		t.Fatal("expected an ordering violation at the root without ordered: false")
	}
	assertMessages(t, validateStructureYAML(t, "ordered: false\n"+schemaYAML, doc))
}

func TestUnorderedSkipsFirstHeadingCheck(t *testing.T) {
	// The first-heading check is an order check, so it does not apply.
	got := validateStructureYAML(t, `ordered: false
structure:
  - heading: "# Record"
    ordered: false
    children:
      - heading: "## Identity"
      - heading: "## Goals"
  - heading: "# Appendix"
`, "# Appendix\n\n# Record\n\n## Goals\n\n## Identity\n")
	assertMessages(t, got)
}

func TestUnorderedIsNotInherited(t *testing.T) {
	// ordered: false applies to the element's own children, not grandchildren.
	got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: false
    children:
      - heading: "## Goals"
        children:
          - heading: "### Short term"
          - heading: "### Long term"
      - heading: "## Identity"
`, "# Record\n\n## Identity\n\n## Goals\n\n### Long term\n\n### Short term\n")
	found := false
	for _, v := range got {
		if strings.Contains(v.Message, `"Long term" should appear after "Short term"`) {
			found = true
		}
		if strings.Contains(v.Message, "Identity") {
			t.Errorf("children of the unordered element should not be order-checked: %q", v.Message)
		}
	}
	if !found {
		t.Errorf("expected a grandchild ordering violation, got %q", messages(got))
	}
}

// TestUnorderedMatchesOrderedOnInOrderDocs checks that ordered: false changes
// nothing but the order check: for a document already in schema order, both
// settings report exactly the same violations, and shuffling the document does
// not change what ordered: false reports.
func TestUnorderedMatchesOrderedOnInOrderDocs(t *testing.T) {
	tests := []struct {
		name     string
		children string
		inOrder  string
		shuffled string
		want     []string
	}{
		{
			name:     "missing required section",
			children: recordChildren,
			inOrder:  "# Record\n\n## Identity\n\n## Notes\n",
			shuffled: "# Record\n\n## Notes\n\n## Identity\n",
			want:     []string{`Required element "## Goals" not found within "Record"`},
		},
		{
			name: "optional section absent",
			children: `
      - heading: "## Identity"
      - heading: "## Goals"
        optional: true
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Notes\n",
			shuffled: "# Record\n\n## Notes\n\n## Identity\n",
		},
		{
			name: "optional section present",
			children: `
      - heading: "## Identity"
      - heading: "## Goals"
        optional: true
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Goals\n\n## Notes\n",
			shuffled: "# Record\n\n## Goals\n\n## Notes\n\n## Identity\n",
		},
		{
			name: "count within range",
			children: `
      - heading: "## Identity"
      - heading: { pattern: "## Step [0-9]+" }
        count: { min: 2, max: 3 }
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Step 1\n\n## Step 2\n\n## Notes\n",
			shuffled: "# Record\n\n## Step 1\n\n## Notes\n\n## Identity\n\n## Step 2\n",
		},
		{
			name: "count below min",
			children: `
      - heading: "## Identity"
      - heading: { pattern: "## Step [0-9]+" }
        count: { min: 2, max: 3 }
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Step 1\n\n## Notes\n",
			shuffled: "# Record\n\n## Notes\n\n## Step 1\n\n## Identity\n",
			want:     []string{`Element "## Step [0-9]+" within "Record" requires at least 2 occurrence(s), found 1`},
		},
		{
			name: "count above max",
			children: `
      - heading: "## Identity"
      - heading: { pattern: "## Step [0-9]+" }
        count: { min: 1, max: 2 }
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Step 1\n\n## Step 2\n\n## Step 3\n\n## Notes\n",
			shuffled: "# Record\n\n## Step 1\n\n## Notes\n\n## Step 2\n\n## Identity\n\n## Step 3\n",
			want:     []string{`Unexpected section "## Step 3" found under "Record"`},
		},
		{
			name: "count unlimited",
			children: `
      - heading: "## Identity"
      - heading: { pattern: "## Step [0-9]+" }
        count: { min: 1, max: 0 }`,
			inOrder:  "# Record\n\n## Identity\n\n## Step 1\n\n## Step 2\n\n## Step 3\n",
			shuffled: "# Record\n\n## Step 1\n\n## Step 2\n\n## Identity\n\n## Step 3\n",
		},
		{
			name: "optional repeatable section absent",
			children: `
      - heading: "## Identity"
      - heading: { pattern: "## Step [0-9]+" }
        count: { min: 0, max: 0 }
      - heading: "## Notes"`,
			inOrder:  "# Record\n\n## Identity\n\n## Notes\n",
			shuffled: "# Record\n\n## Notes\n\n## Identity\n",
		},
		{
			name:     "extra section rejected without allow_additional",
			children: recordChildren,
			inOrder:  "# Record\n\n## Identity\n\n## Goals\n\n## Extra\n\n## Notes\n",
			shuffled: "# Record\n\n## Extra\n\n## Notes\n\n## Goals\n\n## Identity\n",
			want:     []string{`Unexpected section "## Extra" found under "Record"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ordered := validateStructureYAML(t, "structure:\n  - heading: \"# Record\"\n    children:"+tt.children, tt.inOrder)
			unordered := "structure:\n  - heading: \"# Record\"\n    ordered: false\n    children:" + tt.children

			assertMessages(t, ordered, tt.want...)
			assertMessages(t, validateStructureYAML(t, unordered, tt.inOrder), tt.want...)
			assertMessages(t, validateStructureYAML(t, unordered, tt.shuffled), tt.want...)
		})
	}
}

func TestUnorderedAllowAdditional(t *testing.T) {
	got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: false
    allow_additional: true
    children:`+recordChildren,
		"# Record\n\n## Extra\n\n### Detail\n\n## Notes\n\n## Goals\n\n## Identity\n")
	assertMessages(t, got)
}

func TestUnorderedLiteralMatchesFirst(t *testing.T) {
	// The regex entry comes first in the schema and also matches "## Goals".
	// Literal entries claim their headings first, so "## Goals" goes to the
	// literal entry and the regex entry takes "## Other".
	got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: false
    children:
      - heading: { pattern: "## .*" }
      - heading: "## Goals"
`, "# Record\n\n## Goals\n\n## Other\n")
	assertMessages(t, got)
}

func TestUnorderedRegexEntriesTakeHeadingsInSchemaOrder(t *testing.T) {
	// After literal entries, regex entries claim headings in schema order, each
	// taking the earliest unclaimed matching headings in the document. The
	// broader "## G.*" comes first, so it takes "## Goals" and "## Go.*" is
	// left unmatched. The result is the same on every run.
	schemaYAML := `structure:
  - heading: "# Record"
    ordered: false
    children:
      - heading: { pattern: "## G.*" }
      - heading: { pattern: "## Go.*" }
`
	doc := "# Record\n\n## Goals\n\n## Gaps\n"
	want := []string{
		`Required element "## Go.*" not found within "Record"`,
		`Unexpected section "## Gaps" found under "Record"`,
	}
	for range 5 {
		assertMessages(t, validateStructureYAML(t, schemaYAML, doc), want...)
	}
}

func TestUnorderedSeverityStillApplies(t *testing.T) {
	got := validateStructureYAML(t, `structure:
  - heading: "# Record"
    ordered: false
    children:
      - heading: "## Identity"
      - heading: "## Goals"
        severity: warning
`, "# Record\n\n## Identity\n")
	if len(got) != 1 || got[0].Severity != SeverityWarning {
		t.Errorf("expected one warning, got %+v", got)
	}
}

func TestStructureRuleGenerateContentUnordered(t *testing.T) {
	ordered := false
	element := schema.StructureElement{
		Heading: schema.HeadingPattern{Pattern: "# Record"},
		Ordered: &ordered,
		Children: []schema.StructureElement{
			{Heading: schema.HeadingPattern{Pattern: "## Identity"}},
			{Heading: schema.HeadingPattern{Pattern: "## Goals"}, Optional: true},
		},
	}
	var builder strings.Builder
	NewStructureRule().GenerateContent(&builder, element)
	if !strings.Contains(builder.String(), "subsections in any order") {
		t.Errorf("expected unordered guidance, got:\n%s", builder.String())
	}
}
