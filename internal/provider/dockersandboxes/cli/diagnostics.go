package cli

import (
	"encoding/json"
	"fmt"
	"strings"
)

type DiagnosticSummary struct {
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

// ParseDiagnostics validates the versioned report shared by startup and
// promotion. Descriptive text is optional; check results and their matching
// summary remain mandatory even when a CLI release omits presentation fields.
func ParseDiagnostics(data []byte) (DiagnosticSummary, error) {
	var report map[string]json.RawMessage
	if RejectDuplicateJSONKeys(data) != nil || json.Unmarshal(data, &report) != nil {
		return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported json schema")
	}
	var version string
	if json.Unmarshal(report["version"], &version) != nil || (version != "1.0" && version != "1.1") {
		return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported schema version (supported: 1.0 and 1.1)")
	}
	var checks []map[string]json.RawMessage
	if json.Unmarshal(report["checks"], &checks) != nil || len(checks) == 0 {
		return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics omitted its checks")
	}
	counts := map[string]int{"pass": 0, "warn": 0, "fail": 0, "skip": 0}
	parsed := make([]DiagnosticCheck, len(checks))
	for i, raw := range checks {
		check := &parsed[i]
		if version == "1.1" && (json.Unmarshal(raw["id"], &check.ID) != nil || check.ID == "") {
			return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics schema 1.1 requires a nonempty string id for check %d", i+1)
		}
		if json.Unmarshal(raw["name"], &check.Name) != nil || strings.TrimSpace(check.Name) == "" || strings.ContainsRune(check.Name, 0) {
			return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
		}
		// Omitted or null presentation fields stay empty. Do not retain verbose detail.
		var detail string
		for field, dst := range map[string]*string{"message": &check.Message, "hint": &check.Hint, "detail": &detail} {
			if value, present := raw[field]; present && json.Unmarshal(value, dst) != nil {
				return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
			}
		}
		if json.Unmarshal(raw["status"], &check.Status) != nil {
			return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unsupported check schema")
		}
		check.Status = strings.ToLower(check.Status)
		if _, known := counts[check.Status]; !known {
			return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics returned an unknown check status")
		}
		counts[check.Status]++
	}
	var summary map[string]json.RawMessage
	if json.Unmarshal(report["summary"], &summary) != nil {
		return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics summary did not match its checks")
	}
	for key, expected := range counts {
		var count *int
		if json.Unmarshal(summary[key], &count) != nil || count == nil || *count != expected {
			return DiagnosticSummary{}, fmt.Errorf("docker sandboxes diagnostics summary did not match its checks")
		}
	}
	return DiagnosticSummary{
		Version: version, Checks: parsed,
		Passed: counts["pass"], Warned: counts["warn"], Failed: counts["fail"], Skipped: counts["skip"],
	}, nil
}
