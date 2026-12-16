package cli

import (
	"runtime"
	"slices"
	"strings"
)

// Guidance supplements sbx's own hints. Only failed checks from a validated
// report can contribute advice. Never infer a stable ID from a display name.
func (e *DiagnosticError) Guidance() string {
	var actions []string
	for _, check := range e.Report.Checks {
		if check.Status == "fail" {
			if action := check.guidance(); action != "" && !slices.Contains(actions, action) {
				actions = append(actions, action)
			}
		}
	}
	return strings.Join(actions, " ")
}

// Warnings provides brief setup advice without changing admission or replaying
// long system administration commands from the diagnostic hints.
func (report DiagnosticSummary) Warnings() []string {
	var warnings []string
	for _, check := range report.Checks {
		if check.Status == "warn" {
			if action := check.guidance(); action != "" {
				warnings = append(warnings, check.summary()+" — "+action)
			}
		}
	}
	return warnings
}

func (check DiagnosticCheck) guidance() string {
	switch check.ID {
	case "authentication":
		switch check.Message {
		case "check timed out":
			return "Check connectivity to Docker's sign-in service from the EPAR host."
		case "not signed in", "not logged in", "not authenticated":
			return "Run 'sbx login' as the user running EPAR."
		}
	case "root-user":
		return "Run sbx and EPAR as the same regular user. Sandboxes with a workspace cannot start as root."
	case "zfs-offset-sync":
		return "ZFS offset sync can make sandbox image builds take hours."
	case "disk-space":
		return "Check free space on the volume holding the sbx state directory."
	case "virtualization":
		if runtime.GOOS == "linux" {
			return "Check that virtualization is enabled and the EPAR user can access /dev/kvm."
		}
		return "Check that virtualization is enabled and available to the EPAR user."
	case "daemon":
		return "Check the daemon with 'sbx daemon status --json'."
	case "version-match":
		return "Check that the sbx CLI and daemon versions match."
	}
	return ""
}
