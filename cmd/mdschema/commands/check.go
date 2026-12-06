package commands

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/jackchuka/mdschema/internal/parser"
	"github.com/jackchuka/mdschema/internal/reporter"
	"github.com/jackchuka/mdschema/internal/rules"
	"github.com/spf13/cobra"
)

// ErrViolationsFound is returned when validation finds violations that should
// fail the run: any error, or more warnings than --max-warnings allows.
var ErrViolationsFound = errors.New("validation violations found")

// NewCheckCmd creates the check command
func NewCheckCmd() *cobra.Command {
	var maxWarnings int

	cmd := &cobra.Command{
		Use:   "check [globs...]",
		Short: "Validate Markdown files against schema",
		Long: `Check validates Markdown files matching the given glob patterns against the configured schema.

It exits non-zero when any violation has severity "error". Warnings and info
are reported but do not fail the run, unless --max-warnings is set and the
number of warnings exceeds it.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := ConfigFromContext(cmd.Context())
			return runCheck(cfg, args, maxWarnings)
		},
	}

	cmd.Flags().IntVar(&maxWarnings, "max-warnings", -1,
		"Number of warnings to trigger a non-zero exit code (-1 = unlimited)")

	return cmd
}

func runCheck(cfg *Config, globs []string, maxWarnings int) error {
	// Load schema
	s, schemaPath, err := loadSchema(cfg)
	if err != nil {
		return fmt.Errorf("loading schema: %w", err)
	}

	// Find matching files
	files, err := findFiles(globs)
	if err != nil {
		return fmt.Errorf("finding files: %w", err)
	}

	if len(files) == 0 {
		fmt.Println("No matching files found")
		return nil
	}

	// Determine root directory for resolving absolute paths (e.g., /path links)
	rootDir := filepath.Dir(schemaPath)

	// Parse and validate files
	mdParser := parser.New()
	validator := rules.NewValidator()
	allViolations := make([]rules.Violation, 0)

	for _, file := range files {
		doc, err := mdParser.ParseFile(file)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", file, err)
		}

		violations := validator.Validate(doc, s, rootDir)
		// Set file path for each violation
		for i := range violations {
			violations[i] = violations[i].WithPath(file)
		}
		allViolations = append(allViolations, violations...)
	}

	// Report violations
	rep := reporter.New(reporter.Format(cfg.OutputFormat))
	if err := rep.Report(allViolations); err != nil {
		return fmt.Errorf("reporting violations: %w", err)
	}

	// Return error if the run should fail (caller handles exit code)
	return checkOutcome(allViolations, maxWarnings, os.Stderr)
}

// checkOutcome decides whether a run fails. Errors always fail it; warnings
// fail it only when there are more than maxWarnings (a negative maxWarnings
// means unlimited, as in ESLint); info never does.
func checkOutcome(violations []rules.Violation, maxWarnings int, w io.Writer) error {
	errorCount, warningCount, _ := rules.CountBySeverity(violations)

	if errorCount > 0 {
		return ErrViolationsFound
	}
	if maxWarnings >= 0 && warningCount > maxWarnings {
		_, _ = fmt.Fprintf(w, "mdschema found too many warnings (maximum: %d).\n", maxWarnings)
		return ErrViolationsFound
	}
	return nil
}
