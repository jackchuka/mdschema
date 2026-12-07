package reporter

import (
	"bytes"
	"strings"
	"testing"

	"github.com/fatih/color"
	"github.com/jackchuka/mdschema/internal/rules"
)

func TestTextReporterSummaryCountsSeverities(t *testing.T) {
	color.NoColor = true

	tests := []struct {
		name       string
		violations []rules.Violation
		want       string
	}{
		{
			name: "errors and warnings",
			violations: []rules.Violation{
				rules.NewViolation("structure", "a", 1, 1).WithPath("doc.md"),
				rules.NewViolation("structure", "b", 2, 1).WithPath("doc.md").WithSeverity(rules.SeverityWarning),
				rules.NewViolation("structure", "c", 3, 1).WithPath("doc.md").WithSeverity(rules.SeverityInfo),
			},
			want: "✗ Found 3 violation(s) in 1 file(s): 1 error(s), 1 warning(s), 1 info",
		},
		{
			name: "warnings only",
			violations: []rules.Violation{
				rules.NewViolation("structure", "a", 1, 1).WithPath("doc.md").WithSeverity(rules.SeverityWarning),
			},
			want: "⚠ Found 1 violation(s) in 1 file(s): 0 error(s), 1 warning(s), 0 info",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			r := &TextReporter{writer: &buf}
			if err := r.Report(tt.violations); err != nil {
				t.Fatalf("Report() error: %v", err)
			}
			if !strings.Contains(buf.String(), tt.want) {
				t.Errorf("summary missing %q in output:\n%s", tt.want, buf.String())
			}
		})
	}
}
