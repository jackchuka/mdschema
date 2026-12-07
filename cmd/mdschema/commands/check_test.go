package commands

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackchuka/mdschema/internal/rules"
)

func violationsWith(severities ...rules.Severity) []rules.Violation {
	vs := make([]rules.Violation, 0, len(severities))
	for _, s := range severities {
		vs = append(vs, rules.NewViolation("structure", "msg", 1, 1).WithSeverity(s))
	}
	return vs
}

func TestCheckOutcome(t *testing.T) {
	tests := []struct {
		name        string
		violations  []rules.Violation
		maxWarnings int
		wantFail    bool
		wantMessage bool
	}{
		{"no violations", nil, -1, false, false},
		{"error fails", violationsWith(rules.SeverityError), -1, true, false},
		{"empty severity counts as error", []rules.Violation{{Rule: "structure"}}, -1, true, false},
		{"warnings pass by default", violationsWith(rules.SeverityWarning, rules.SeverityWarning), -1, false, false},
		{"info passes", violationsWith(rules.SeverityInfo), 0, false, false},
		{"warnings at limit pass", violationsWith(rules.SeverityWarning, rules.SeverityWarning), 2, false, false},
		{"warnings over limit fail", violationsWith(rules.SeverityWarning, rules.SeverityWarning), 1, true, true},
		{"max-warnings 0 fails on one warning", violationsWith(rules.SeverityWarning), 0, true, true},
		{"error fails even under limit", violationsWith(rules.SeverityError, rules.SeverityWarning), 5, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			err := checkOutcome(tt.violations, tt.maxWarnings, &stderr)

			if tt.wantFail && !errors.Is(err, ErrViolationsFound) {
				t.Errorf("checkOutcome() = %v, want ErrViolationsFound", err)
			}
			if !tt.wantFail && err != nil {
				t.Errorf("checkOutcome() = %v, want nil", err)
			}
			gotMessage := strings.Contains(stderr.String(), "too many warnings")
			if gotMessage != tt.wantMessage {
				t.Errorf("too-many-warnings message printed = %v, want %v (stderr: %q)",
					gotMessage, tt.wantMessage, stderr.String())
			}
		})
	}
}

// TestCheckCommandExitCode runs the check command end to end. Execute exits 1
// exactly when the command returns an error, so the returned error stands in
// for the exit code.
func TestCheckCommandExitCode(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	warningSchema := write("warning.yml", `structure:
  - heading: "# Title"
    children:
      - heading: "## Goals"
        severity: warning
`)
	errorSchema := write("error.yml", `structure:
  - heading: "# Title"
    children:
      - heading: "## Goals"
`)
	doc := write("doc.md", "# Title\n\nNo goals yet.\n")

	tests := []struct {
		name     string
		schema   string
		extra    []string
		wantFail bool
	}{
		{"missing warning section exits 0", warningSchema, nil, false},
		{"missing error section exits 1", errorSchema, nil, true},
		{"--max-warnings 0 exits 1 on a warning", warningSchema, []string{"--max-warnings", "0"}, true},
		{"--max-warnings 1 exits 0 on one warning", warningSchema, []string{"--max-warnings", "1"}, false},
		{"--max-warnings -1 is unlimited", warningSchema, []string{"--max-warnings", "-1"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewRootCmd()
			cmd.SetArgs(append([]string{"--schema", tt.schema, "check", doc}, tt.extra...))
			err := cmd.Execute()

			if tt.wantFail && !errors.Is(err, ErrViolationsFound) {
				t.Errorf("Execute() = %v, want ErrViolationsFound", err)
			}
			if !tt.wantFail && err != nil {
				t.Errorf("Execute() = %v, want nil", err)
			}
		})
	}
}
