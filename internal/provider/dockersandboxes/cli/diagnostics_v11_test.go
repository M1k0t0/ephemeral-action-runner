package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseDiagnosticsCheckIDs(t *testing.T) {
	const data = `{"version":"1.1","checks":[
		{"id":"future","name":"New check","status":"PASS"},
		{"id":"future","name":"Another check","status":"warn","message":"notice"},
		{"id":"authentication","name":"New sign-in label","status":"fail","hint":"sign in"}
	],"summary":{"pass":1,"warn":1,"fail":1,"skip":0}}`
	got, err := parseDiagnosticReport([]byte(data))
	want := DiagnosticReport{
		Version: "1.1", Passed: 1, Warned: 1, Failed: 1,
		Checks: []DiagnosticCheck{
			{ID: "future", Name: "New check", Status: "pass"},
			{ID: "future", Name: "Another check", Status: "warn", Message: "notice"},
			{ID: "authentication", Name: "New sign-in label", Status: "fail", Hint: "sign in"},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("diagnostics = %+v, %v", got, err)
	}
	legacy, err := parseDiagnosticReport([]byte(strings.Replace(data, "1.1", "1.0", 1)))
	if err != nil || legacy.Checks[2].ID != "" {
		t.Fatalf("schema 1.0 interpreted an additive ID: %+v, %v", legacy, err)
	}
	for _, replacement := range []string{"", `"id":"",`, `"id":null,`, `"id":12,`} {
		if _, err := parseDiagnosticReport([]byte(strings.Replace(data, `"id":"future",`, replacement, 1))); err == nil {
			t.Errorf("schema 1.1 accepted invalid ID field %q", replacement)
		}
	}
	if _, err := parseDiagnosticReport([]byte(strings.Replace(data, "1.1", "1.2", 1))); err == nil || !strings.Contains(err.Error(), "1.0 and 1.1") {
		t.Errorf("unsupported schema omitted supported versions: %v", err)
	}
}
