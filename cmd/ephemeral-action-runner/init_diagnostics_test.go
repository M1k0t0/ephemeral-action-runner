package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sandboxcli "github.com/solutionforest/ephemeral-action-runner/internal/provider/dockersandboxes/cli"
	sandboxpromotion "github.com/solutionforest/ephemeral-action-runner/internal/provider/dockersandboxes/promotion"
)

func TestInitProviderRefreshAfterAuthenticationTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX executable")
	}
	root := t.TempDir()
	t.Setenv("EPAR_STATE_HOME", root)
	t.Setenv(sandboxpromotion.DisableEnvironment, "")
	t.Setenv("PATH", root)
	calls := filepath.Join(root, "calls")
	t.Setenv("EPAR_TEST_CALLS", calls)
	t.Setenv("EPAR_TEST_START_EXIT", "0")
	const script = `#!/bin/sh
echo "$*" >> "$EPAR_TEST_CALLS"
case "$*" in
  "daemon start --detach") exit "$EPAR_TEST_START_EXIT" ;;
  "diagnose --json")
    echo 'WARN: private sign-in warning' >&2
    printf '%s' "$EPAR_TEST_REPORT"
    exit "$EPAR_TEST_EXIT" ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(root, "sbx"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	menu := &initProviderMenuState{}
	prompt := func(state, exit, input string) string {
		t.Helper()
		data, err := os.ReadFile("../../internal/provider/dockersandboxes/cli/testdata/sbx-v0.56.0-" + state + ".json")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("EPAR_TEST_REPORT", string(data))
		t.Setenv("EPAR_TEST_EXIT", exit)
		var out bytes.Buffer
		selected, _, refresh, err := promptInitProviderChoice(context.Background(), root, sandboxpromotion.LinuxAMD64, sandboxpromotion.Record{}, false, &out, bufio.NewReader(strings.NewReader(input)), true, menu)
		if err != nil || (state == "timeout" && !refresh) || (state == "ready" && (refresh || selected != "docker-sandboxes")) {
			t.Fatalf("selection = %q, refresh = %t, err = %v\n%s", selected, refresh, err, out.String())
		}
		return out.String()
	}
	failed := prompt("timeout", "1", "R\n")
	for _, want := range []string{"UNAVAILABLE", "exit status 1", "authentication", "check timed out", "within 5s", "Docker's sign-in service", "R. Refresh provider prerequisites"} {
		if !strings.Contains(failed, want) {
			t.Errorf("timeout omitted %q:\n%s", want, failed)
		}
	}
	if strings.Contains(failed, "Press R") {
		t.Errorf("diagnostic guidance repeated the menu shortcut:\n%s", failed)
	}
	ready := prompt("ready", "0", "\n")
	for _, want := range []string{"1. Docker Sandboxes — recommended (default)", "16 pass, 2 warn, 0 fail, 3 skip"} {
		if !strings.Contains(ready, want) {
			t.Errorf("refresh omitted %q:\n%s", want, ready)
		}
	}
	t.Setenv("EPAR_TEST_START_EXIT", "1")
	bothFailed := prompt("timeout", "1", "R\n")
	if !strings.Contains(bothFailed, "daemon start --detach") || !strings.Contains(bothFailed, "authentication") {
		t.Fatalf("missing combined startup and diagnostic failure:\n%s", bothFailed)
	}
	for _, screen := range []string{failed, ready, bothFailed} {
		if strings.Count(screen, "Warning: ") != 2 || !strings.Contains(screen, "root-user") || !strings.Contains(screen, "regular user") ||
			!strings.Contains(screen, "zfs-offset-sync") || !strings.Contains(screen, "image builds") {
			t.Errorf("expected both warnings once per screen:\n%s", screen)
		}
	}
	if strings.Contains(failed+ready, "private sign-in warning") || strings.Contains(failed, "sbx login") || strings.Contains(ready, "check timed out") {
		t.Fatalf("unexpected or stale guidance:\n%s\n%s", failed, ready)
	}
	got, err := os.ReadFile(calls)
	if err != nil || string(got) != strings.Repeat("daemon start --detach\ndiagnose --json\n", 3) {
		t.Fatalf("expected one check per menu request, got %q, %v", got, err)
	}
}

func TestInitProviderShowsWarningsWhenPromotedPreflightFails(t *testing.T) {
	t.Setenv(sandboxpromotion.DisableEnvironment, "")
	record := validInitPromotionRecord()
	report := sandboxcli.DiagnosticReport{Checks: []sandboxcli.DiagnosticCheck{
		{ID: "disk-space", Name: "Disk space", Status: "warn"},
	}}
	stubInitSandboxPromotion(t, record, sandboxpromotion.PreflightResult{
		Failures: []sandboxpromotion.Failure{{Gate: "daemon diagnostics", Detail: "authentication failed"}},
		Warnings: report.Warnings(),
	})
	var out bytes.Buffer
	_, passed, refresh, err := promptInitProviderChoice(context.Background(), t.TempDir(), record.Platform, record, true, &out, bufio.NewReader(strings.NewReader("R\n")), true, &initProviderMenuState{})
	if err != nil || passed || !refresh || !strings.Contains(out.String(), "authentication failed") || strings.Count(out.String(), "disk-space") != 1 {
		t.Fatalf("preflight passed = %t, refresh = %t, err = %v\n%s", passed, refresh, err, out.String())
	}
}
