package promotion

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRunPreflightPreservesFailedDiagnosticOutput(t *testing.T) {
	data, err := os.ReadFile("../cli/testdata/sbx-v0.56.0-timeout.json")
	if err != nil {
		t.Fatal(err)
	}
	record, outputs := validPreflightFixture(t)
	other := fixtureCommandRunner(outputs)
	required, _ := requiredHostFreeBytes(record, 500<<30)
	check := func(t *testing.T, diagnose func(context.Context, []string) ([]byte, error)) {
		t.Helper()
		result := RunPreflight(context.Background(), record, PreflightOptions{
			ProjectRoot: t.TempDir(), StorageRoot: t.TempDir(), NativeController: true,
			ControllerRevision: record.EPARRevision,
			RunSBX: func(ctx context.Context, args []string) ([]byte, error) {
				if args[0] == "diagnose" {
					return diagnose(ctx, args)
				}
				return other(ctx, args)
			},
			HostSpace: func(string) (HostSpace, error) {
				return HostSpace{AvailableBytes: required, TotalBytes: 500 << 30}, nil
			},
			CheckVirtualization: func() error { return nil },
		})
		if len(result.Failures) != 1 || result.Failures[0].Gate != "daemon diagnostics" {
			t.Fatalf("preflight failures = %+v", result.Failures)
		}
		if len(result.Warnings) != 2 || result.Warnings[0].ID != "root-user" || result.Warnings[1].ID != "zfs-offset-sync" {
			t.Fatalf("preflight warnings = %+v", result.Warnings)
		}
		detail := result.Failures[0].Detail
		if guidance := result.Failures[0].Resolution; !strings.Contains(guidance, "Docker's sign-in service") || strings.Contains(guidance, "sbx login") {
			t.Errorf("unexpected authentication timeout guidance: %q", guidance)
		}
		for _, want := range []string{"exit status 1", "authentication", "check timed out", "within 5s"} {
			if !strings.Contains(detail, want) {
				t.Errorf("diagnostic detail %q missing %q", detail, want)
			}
		}
		if strings.Contains(detail, "private") || strings.Contains(detail, "CLI binary") {
			t.Errorf("unexpected output in diagnostic detail: %q", detail)
		}
	}
	t.Run("injected", func(t *testing.T) {
		check(t, func(context.Context, []string) ([]byte, error) { return data, errors.New("exit status 1") })
	})
	t.Run("subprocess", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("uses a POSIX executable")
		}
		t.Setenv("EPAR_STATE_HOME", t.TempDir())
		bin := t.TempDir()
		t.Setenv("PATH", bin)
		t.Setenv("EPAR_TEST_REPORT", string(data))
		t.Setenv("EPAR_TEST_OVERFLOW", "")
		t.Setenv("EPAR_TEST_WIDTH", fmt.Sprint(preflightOutputLimit+1))
		const script = `#!/bin/sh
[ "$*" = 'diagnose --json' ] || exit 2
echo 'WARN: private sign-in warning' >&2
printf '%s' "$EPAR_TEST_REPORT"
case "$EPAR_TEST_OVERFLOW" in
  stdout) printf '%*s' "$EPAR_TEST_WIDTH" '' ;;
  stderr) printf '%*s' "$EPAR_TEST_WIDTH" '' >&2 ;;
esac
exit 1
`
		if err := os.WriteFile(filepath.Join(bin, "sbx"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		check(t, runSBXCommand)
		for _, stream := range []string{"stdout", "stderr"} {
			t.Setenv("EPAR_TEST_OVERFLOW", stream)
			output, err := runSBXCommand(context.Background(), []string{"diagnose", "--json"})
			if len(output) != 0 || err == nil || !strings.Contains(err.Error(), "output limit") {
				t.Errorf("overflow on %s returned %d bytes, error %.160v", stream, len(output), err)
			}
		}
	})
}
