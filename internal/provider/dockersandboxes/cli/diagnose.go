// Package cli contains command compatibility shared by provider admission and
// platform promotion preflight.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

// Diagnose reads the same versioned JSON report on either side of the v0.48
// flag rename. Only an explicit unsupported flag permits the legacy spelling;
// operational failures, cancellation, and invalid reports remain failures.
func Diagnose(ctx context.Context, run func(context.Context, []string) ([]byte, error)) ([]byte, error) {
	output, err := run(ctx, []string{"diagnose", "--format", "json"})
	if err == nil || ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || len(bytes.TrimSpace(output)) != 0 {
		return output, err
	}
	if unknownFormatFlag(err.Error()) {
		return run(ctx, []string{"diagnose", "--output", "json"})
	}
	return output, err
}

// DiagnosticCommandError preserves the one stderr signal needed for legacy
// flag detection without echoing warnings, login details or command output.
func DiagnosticCommandError(err error, stderr string) error {
	if err == nil {
		return nil
	}
	if unknownFormatFlag(stderr) {
		return fmt.Errorf("diagnose docker sandboxes failed: %w: unknown flag: --format", err)
	}
	return fmt.Errorf("diagnose docker sandboxes failed: %w", err)
}

func unknownFormatFlag(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasSuffix(strings.TrimSpace(line), "unknown flag: --format") {
			return true
		}
	}
	return false
}
