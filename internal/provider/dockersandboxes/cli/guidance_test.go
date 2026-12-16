package cli

import (
	"strings"
	"testing"
)

func TestDiagnosticGuidanceUsesOnlyExactCheckIDs(t *testing.T) {
	const report = `{"version":"1.1","checks":[
		{"id":"authentication","name":"Renamed sign-in check","status":"fail","message":"not signed in"},
		{"id":"daemon","name":"Background service","status":"pass"},
		{"id":"disk-space","name":"Storage","status":"warn"},
		{"id":"virtualization","name":"VM support","status":"skip"}
	],"summary":{"pass":1,"warn":1,"fail":1,"skip":1}}`
	for _, tt := range []struct {
		name  string
		data  string
		login bool
	}{
		{"renamed check", report, true},
		{"unknown ID", strings.Replace(report, "authentication", "future", 1), false},
		{"different case", strings.Replace(report, "authentication", "Authentication", 1), false},
		{"whitespace", strings.Replace(report, "authentication", " authentication ", 1), false},
		{"other message", strings.Replace(report, "not signed in", "unknown", 1), false},
		{"legacy", strings.Replace(report, "1.1", "1.0", 1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := strings.Replace(tt.data, "Renamed sign-in check", "Authentication", 1)
			if tt.login {
				data = tt.data
			}
			got, failure := EvaluateDiagnostics([]byte(data), nil)
			if failure == nil || failure.ParseErr != nil || got.Passed != 1 || got.Warned != 1 || got.Failed != 1 || got.Skipped != 1 {
				t.Fatalf("report = %+v, failure = %v", got, failure)
			}
			advice := failure.Guidance()
			if tt.login && !strings.Contains(advice, "sbx login") || !tt.login && advice != "" {
				t.Fatalf("unexpected failure guidance: %q", advice)
			}
			if got.Version == "1.0" {
				if len(got.Warnings()) != 0 || strings.Contains(failure.Error(), "id=") {
					t.Fatalf("legacy report received ID-specific text: %v %v", failure, got.Warnings())
				}
			} else if warnings := got.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "free space") {
				t.Fatalf("unexpected warnings: %v", warnings)
			}
		})
	}
}

func TestDiagnosticGuidancePreservesFailureOrder(t *testing.T) {
	const report = `{"version":"1.1","checks":[
		{"id":"daemon","name":"First","status":"fail"},
		{"id":"virtualization","name":"Second","status":"fail"},
		{"id":"daemon","name":"Third","status":"fail"},
		{"id":"version-match","name":"Fourth","status":"fail"}
	],"summary":{"pass":0,"warn":0,"fail":4,"skip":0}}`
	_, failure := EvaluateDiagnostics([]byte(report), nil)
	if failure == nil || failure.Report.Failed != 4 {
		t.Fatalf("failure = %v", failure)
	}
	detail := failure.Error()
	for _, name := range []string{"First", "Second", "Third", "Fourth"} {
		var found bool
		_, detail, found = strings.Cut(detail, name)
		if !found {
			t.Fatalf("missing or out-of-order failure %q in %v", name, failure)
		}
	}
	action := failure.Guidance()
	if strings.Count(action, "daemon status") != 1 || !strings.Contains(action, "virtualization") || !strings.Contains(action, "versions match") {
		t.Fatalf("unexpected guidance: %q", action)
	}
}
