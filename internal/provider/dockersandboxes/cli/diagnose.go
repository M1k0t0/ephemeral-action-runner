// Package cli contains command compatibility shared by provider admission and
// platform promotion preflight.
package cli

import "context"

// Diagnose uses the JSON flag shared by both sides of the sbx v0.48 rename.
func Diagnose(ctx context.Context, run func(context.Context, []string) ([]byte, error)) ([]byte, error) {
	return run(ctx, []string{"diagnose", "--json"})
}
