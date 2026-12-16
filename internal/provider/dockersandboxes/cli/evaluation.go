package cli

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/solutionforest/ephemeral-action-runner/internal/provider"
)

// DiagnosticError keeps transport errors, schema errors and validated checks
// distinct. Only a complete report can supply check details or guidance.
type DiagnosticError struct {
	Report     DiagnosticReport
	CommandErr error
	ParseErr   error
}

// EvaluateDiagnostics also reads stdout on a nonzero exit. sbx can return a
// complete report with exit status 1 when an individual check failed.
func EvaluateDiagnostics(data []byte, commandErr error) (DiagnosticReport, *DiagnosticError) {
	if commandErr != nil && len(bytes.TrimSpace(data)) == 0 {
		return DiagnosticReport{}, &DiagnosticError{CommandErr: commandErr}
	}
	report, parseErr := parseDiagnosticReport(data)
	if commandErr == nil && parseErr == nil && report.Passed > 0 && report.Failed == 0 {
		return report, nil
	}
	return report, &DiagnosticError{Report: report, CommandErr: commandErr, ParseErr: parseErr}
}

func (e *DiagnosticError) Unwrap() error {
	return errors.Join(e.CommandErr, e.ParseErr)
}

func (e *DiagnosticError) Error() string {
	var parts []string
	if e.CommandErr != nil {
		// Joined errors can span several lines. Keep a single log event.
		quoted := quoteField(e.CommandErr.Error())
		parts = append(parts, "diagnose docker sandboxes failed: "+quoted[1:len(quoted)-1])
	}
	if e.ParseErr != nil {
		parts = append(parts, e.ParseErr.Error())
	} else if e.Report.Failed > 0 {
		failures := make([]string, 0, e.Report.Failed)
		for _, check := range e.Report.Checks {
			if check.Status == "fail" {
				detail := check.summary()
				if check.Hint != "" {
					detail += " (hint: " + quoteField(check.Hint) + ")"
				}
				failures = append(failures, detail)
			}
		}
		parts = append(parts, fmt.Sprintf("docker sandboxes diagnostics reported %d failed check(s): %s", e.Report.Failed, strings.Join(failures, "; ")))
	} else if e.Report.Passed == 0 && e.CommandErr == nil {
		parts = append(parts, "docker sandboxes diagnostics reported no passing checks")
	}
	return strings.Join(parts, "; ")
}

func (check DiagnosticCheck) summary() string {
	detail := quoteField(check.Name)
	if check.ID != "" {
		detail += " [id=" + quoteField(check.ID) + "]"
	}
	if check.Message != "" {
		detail += ": " + quoteField(check.Message)
	}
	return detail
}

// Redact decoded fields before clipping and escaping them. Redacting raw JSON
// can corrupt syntax or miss a secret assignment encoded with Unicode escapes.
func quoteField(value string) string {
	return fmt.Sprintf("%.512q", provider.RedactText(value))
}
