package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

type DiagnosticSummary struct {
	Passed   int
	Warned   int
	Failed   int
	Skipped  int
	Failures []DiagnosticFailure
}

type DiagnosticFailure struct {
	Name    string
	Message string
	Hint    string
}

// ParseDiagnostics keeps the compact summary for callers that only need counts
// and failures. Admission and preflight use the full report for ID-based advice.
func ParseDiagnostics(data []byte) (DiagnosticSummary, error) {
	report, err := parseDiagnosticReport(data)
	if err != nil {
		return DiagnosticSummary{}, err
	}
	summary := DiagnosticSummary{
		Passed: report.Passed, Warned: report.Warned, Failed: report.Failed, Skipped: report.Skipped,
	}
	for _, check := range report.Checks {
		if check.Status == "fail" {
			summary.Failures = append(summary.Failures, DiagnosticFailure{
				Name: check.Name, Message: check.Message, Hint: check.Hint,
			})
		}
	}
	return summary, nil
}

// DiagnosticReport retains checks in wire order, including repeated IDs.
type DiagnosticReport struct {
	Version string
	Passed  int
	Warned  int
	Failed  int
	Skipped int
	Checks  []DiagnosticCheck
}

// DiagnosticCheck keeps the display name separate from the stable ID added in
// schema 1.1. A 1.0 check always has an empty ID, even if extra fields exist.
type DiagnosticCheck struct {
	ID      string
	Name    string
	Status  string
	Message string
	Hint    string
}

// parseDiagnosticReport validates the versioned report shared by startup and
// promotion. Descriptive text is optional; check results and their matching
// summary remain mandatory even when a CLI release omits presentation fields.
func parseDiagnosticReport(data []byte) (DiagnosticReport, error) {
	var report map[string]json.RawMessage
	if RejectDuplicateJSONKeys(data) != nil || json.Unmarshal(data, &report) != nil {
		return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported json schema")
	}
	var version string
	if json.Unmarshal(report["version"], &version) != nil || (version != "1.0" && version != "1.1") {
		return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported schema version (supported: 1.0 and 1.1)")
	}
	var checks []map[string]json.RawMessage
	if json.Unmarshal(report["checks"], &checks) != nil || len(checks) == 0 {
		return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics omitted its checks")
	}
	counts := map[string]int{"pass": 0, "warn": 0, "fail": 0, "skip": 0}
	parsed := make([]DiagnosticCheck, len(checks))
	for i, raw := range checks {
		check := &parsed[i]
		if version == "1.1" && (json.Unmarshal(raw["id"], &check.ID) != nil || check.ID == "") {
			return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics schema 1.1 requires a nonempty string id for check %d", i+1)
		}
		if json.Unmarshal(raw["name"], &check.Name) != nil || strings.TrimSpace(check.Name) == "" || strings.ContainsRune(check.Name, 0) {
			return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
		}
		// Omitted or null presentation fields stay empty. Do not retain verbose detail.
		var detail string
		for field, dst := range map[string]*string{"message": &check.Message, "hint": &check.Hint, "detail": &detail} {
			if value, present := raw[field]; present && json.Unmarshal(value, dst) != nil {
				return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
			}
		}
		if json.Unmarshal(raw["status"], &check.Status) != nil {
			return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
		}
		check.Status = strings.ToLower(check.Status)
		if _, known := counts[check.Status]; !known {
			return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics returned an unknown check status")
		}
		counts[check.Status]++
	}
	var summary map[string]json.RawMessage
	if json.Unmarshal(report["summary"], &summary) != nil {
		return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics summary did not match its checks")
	}
	for key, expected := range counts {
		var count *int
		if json.Unmarshal(summary[key], &count) != nil || count == nil || *count != expected {
			return DiagnosticReport{}, fmt.Errorf("docker sandboxes diagnostics summary did not match its checks")
		}
	}
	return DiagnosticReport{
		Version: version, Checks: parsed,
		Passed: counts["pass"], Warned: counts["warn"], Failed: counts["fail"], Skipped: counts["skip"],
	}, nil
}
