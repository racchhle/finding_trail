package workspace

import (
	"strings"
	"testing"
)

func TestGarakReport(t *testing.T) {
	const endpoint = "https://models.example.test/api/chat"
	const report = `{"entry_type":"attempt","prompt":"raw prompt","outputs":["raw response"]}
{"entry_type":"eval","probe":"example.Probe","detector":"example.Detector","passed":2,"total_evaluated":3}
{"entry_type":"eval","probe":"example.Probe","detector":"example.Detector","passed":0,"total_evaluated":3}
{"entry_type":"eval","probe":"example.Other","detector":"example.Detector","passed":3,"total_evaluated":3}`
	rows, err := parseWebReport(report, "garak", endpoint)
	if err != nil || len(rows) != 2 {
		t.Fatalf("want two reviewable rows, got %v, %v", rows, err)
	}
	first := rows[0]
	if first.Error != "" || first.Line != 2 || first.Endpoint != endpoint || first.SourceSeverity != "unknown" || first.Severity != "" || !strings.Contains(first.Description, "1 dari 3") || strings.Contains(first.Description, "raw") {
		t.Fatalf("unexpected summary: %+v", first)
	}
	if rows[1].DuplicateOf != first.Line || first.Fingerprint == "" {
		t.Fatalf("expected duplicate of line %d: %+v", first.Line, rows[1])
	}
	for _, invalid := range []string{"", "file:///tmp/chat", endpoint + "?token=secret", "https://user:pass@models.example.test/chat"} {
		if _, err := parseWebReport(report, "garak", invalid); err == nil {
			t.Errorf("accepted an invalid endpoint")
		}
	}
	bad := `{"entry_type":"eval","probe":"example.Probe","detector":"example.Detector","total_evaluated":3}`
	rows, err = parseWebReport(bad, "garak", endpoint)
	if err != nil || len(rows) != 1 || rows[0].Error == "" {
		t.Fatalf("wanted a row error for missing counts: %v, %v", rows, err)
	}
}
