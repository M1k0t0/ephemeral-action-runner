package dockersandboxes

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/solutionforest/ephemeral-action-runner/internal/provider"
	sandboxcli "github.com/solutionforest/ephemeral-action-runner/internal/provider/dockersandboxes/cli"
)

func TestAdmissionAuthenticationTimeoutDoesNotAuthorizeDaemonRecovery(t *testing.T) {
	data, err := os.ReadFile("cli/testdata/sbx-v0.56.0-timeout.json")
	if err != nil {
		t.Fatal(err)
	}
	p, done := scriptedProvider(t, commandStep{
		args: []string{"diagnose", "--json"}, result: provider.ExecResult{Stdout: string(data)}, err: errors.New("exit status 1"),
	})
	err = p.VerifyAdmission(context.Background())
	if err == nil || !strings.Contains(err.Error(), "check timed out") || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, provider.ErrControlPlaneAdmissionFailure) || errors.Is(err, provider.ErrControlPlaneFailure) {
		t.Fatalf("unexpected authentication timeout classification: %v", err)
	}
	done()
}

func TestDiagnosticsPreservesFailedChecksOnZeroExit(t *testing.T) {
	data, err := os.ReadFile("cli/testdata/sbx-v0.56.0-timeout.json")
	if err != nil {
		t.Fatal(err)
	}
	p, done := scriptedProvider(t,
		commandStep{args: []string{"ls", "--json"}, result: provider.ExecResult{Stdout: readyListJSON}},
		commandStep{args: []string{"daemon", "status", "--json"}, result: provider.ExecResult{Stdout: `{"status":"running"}`}},
		commandStep{args: []string{"diagnose", "--json"}, result: provider.ExecResult{Stdout: string(data)}},
	)
	got, err := p.Diagnostics(context.Background(), testInstance)
	if err != nil || got.Healthy || got.ChecksPassed != 15 || got.ChecksWarned != 2 || got.ChecksFailed != 1 || got.ChecksSkipped != 3 {
		t.Fatalf("diagnostics = %+v, %v", got, err)
	}
	done()
}

func TestVerifyHostReadinessV11(t *testing.T) {
	read := func(state string) string {
		t.Helper()
		data, err := os.ReadFile("cli/testdata/sbx-v0.56.0-" + state + ".json")
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	exitErr := errors.New("exit status 1")
	p, done := scriptedProvider(t,
		commandStep{args: []string{"diagnose", "--json"}, result: provider.ExecResult{Stdout: read("timeout")}, err: exitErr},
		commandStep{args: []string{"diagnose", "--json"}, result: provider.ExecResult{Stdout: read("ready")}},
	)
	failed, err := p.VerifyHostReadiness(context.Background())
	if !errors.Is(err, exitErr) || !strings.Contains(err.Error(), "authentication") || !strings.Contains(err.Error(), "check timed out") || !strings.Contains(err.Error(), "This check did not complete within 5s") {
		t.Errorf("missing authentication timeout or original error: %v", err)
	}
	if failed.ChecksPassed != 15 || failed.ChecksWarned != 2 || failed.ChecksFailed != 1 || failed.ChecksSkipped != 3 || len(failed.Warnings) != 2 {
		t.Errorf("missing counts or warnings on failure: %+v", failed)
	}
	ready, err := p.VerifyHostReadiness(context.Background())
	if err != nil || ready.ChecksPassed != 16 || ready.ChecksWarned != 2 || ready.ChecksFailed != 0 || ready.ChecksSkipped != 3 {
		t.Errorf("readiness after authentication = %+v, %v", ready, err)
	}
	done()
}

func TestVerifyHostReadinessSanitizesDecodedFields(t *testing.T) {
	const report = `{"version":"1.1","checks":[{"id":"future\n\u001b","name":"New check","status":"fail","message":"API_TOKEN=private","detail":"private logs","hint":"try again\r\nPASSWORD\u003dprivate"}],"summary":{"pass":0,"warn":0,"fail":1,"skip":0}}`
	p, done := scriptedProvider(t, commandStep{
		args:   []string{"diagnose", "--json"},
		result: provider.ExecResult{Stdout: report, Stderr: "WARN: private text"},
		err:    errors.New("exit status 1"),
	})
	_, err := p.VerifyHostReadiness(context.Background())
	if err == nil || strings.ContainsAny(err.Error(), "\r\n\x1b") || strings.Contains(err.Error(), "private") ||
		!strings.Contains(err.Error(), `id="future\n\x1b"`) || strings.Count(err.Error(), "[REDACTED]") != 2 {
		t.Fatalf("unsafe or incomplete check text: %v", err)
	}
	done()
}

func TestVerifyHostReadinessRejectsTruncatedDiagnostics(t *testing.T) {
	const report = `{"version":"1.1","checks":[{"id":"daemon","name":"Daemon","status":"fail","hint":"untrusted hint"},{"id":"disk-space","name":"Disk","status":"warn"}],"summary":{"pass":0,"warn":1,"fail":1,"skip":0}}`
	// The captured prefix alone would parse as a complete failure report.
	for _, result := range []provider.ExecResult{
		{Stdout: report + strings.Repeat(" ", diagnosticOutputLimit-len(report)) + "x"},
		{Stdout: report, Stderr: strings.Repeat("x", diagnosticOutputLimit+1)},
	} {
		p, done := scriptedProvider(t, commandStep{args: []string{"diagnose", "--json"}, result: result})
		got, err := p.VerifyHostReadiness(context.Background())
		if err == nil || !strings.Contains(err.Error(), "output limit") || strings.Contains(err.Error(), "untrusted hint") || len(got.Warnings) != 0 {
			t.Fatalf("expected only the output limit error, got %.200v", err)
		}
		done()
	}
}

func TestVerifyHostReadinessPreservesCommandAndSchemaErrors(t *testing.T) {
	exit := &exec.ExitError{}
	p, done := scriptedProvider(t, commandStep{
		args:   []string{"diagnose", "--json"},
		result: provider.ExecResult{Stdout: `{"version":"2.0","checks":[{"hint":"untrusted hint"}]}`, Stderr: "private warning"},
		err:    errors.Join(exit, context.Canceled),
	})
	_, err := p.VerifyHostReadiness(context.Background())
	var diagnostic *sandboxcli.DiagnosticError
	var gotExit *exec.ExitError
	if !errors.As(err, &diagnostic) || diagnostic.ParseErr == nil || !errors.Is(err, diagnostic.ParseErr) ||
		!errors.As(err, &gotExit) || gotExit != exit || !errors.Is(err, context.Canceled) {
		t.Fatalf("missing diagnostic, parse or command error: %v", err)
	}
	if !strings.Contains(err.Error(), "1.0 and 1.1") || strings.ContainsAny(err.Error(), "\r\n") ||
		strings.Contains(err.Error(), "untrusted hint") || strings.Contains(err.Error(), "private warning") {
		t.Fatalf("unsafe or incomplete error: %q", err)
	}
	done()
}
