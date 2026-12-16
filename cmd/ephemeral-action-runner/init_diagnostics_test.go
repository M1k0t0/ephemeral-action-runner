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
	const script = `#!/bin/sh
echo "$*" >> "$EPAR_TEST_CALLS"
case "$*" in
  "daemon start --detach") exit 0 ;;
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
	for _, want := range []string{"1. Docker Sandboxes — recommended (default)", "16 pass, 2 warn, 0 fail, 3 skip", "root-user", "regular user", "zfs-offset-sync", "image builds"} {
		if !strings.Contains(ready, want) {
			t.Errorf("refresh omitted %q:\n%s", want, ready)
		}
	}
	if strings.Contains(failed+ready, "private sign-in warning") || strings.Contains(failed, "sbx login") || strings.Contains(ready, "check timed out") {
		t.Fatalf("unexpected or stale guidance:\n%s\n%s", failed, ready)
	}
	got, err := os.ReadFile(calls)
	if err != nil || string(got) != strings.Repeat("daemon start --detach\ndiagnose --json\n", 2) {
		t.Fatalf("expected one check per menu request, got %q, %v", got, err)
	}
}
