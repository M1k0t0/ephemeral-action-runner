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

// DiagnosticWarning retains one non-blocking check from a validated report.
type DiagnosticWarning struct {
	DiagnosticCheck
}

// String keeps unknown checks visible without replaying raw administration
// commands from sbx hints. Only recognized IDs receive additional advice.
func (w DiagnosticWarning) String() string {
	text := w.summary()
	if action := w.guidance(); action != "" {
		text += " — " + action
	}
	return text
}

func (report DiagnosticReport) Warnings() []DiagnosticWarning {
	var warnings []DiagnosticWarning
	for _, check := range report.Checks {
		if check.Status == "warn" {
			warnings = append(warnings, DiagnosticWarning{check})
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
