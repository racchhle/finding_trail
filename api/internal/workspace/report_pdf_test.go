package workspace

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestReportRenderingBounds(t *testing.T) {
	doc := reportDocument{Name: "Synthetic café report", Description: strings.Repeat("endpoint", 250) + "\nUnicode: 漢字", Generated: time.Now(), Findings: []reportFinding{{Finding: Finding{Title: "Synthetic", Severity: "high", Status: "draft", Description: strings.Repeat("Long condition. ", 400)}}}}
	data, err := renderReport(context.Background(), doc)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("render: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = renderReport(ctx, doc); err == nil {
		t.Fatal("canceled export accepted")
	}
	if validReportIDs([]string{"invalid"}) || validReportIDs([]string{aliceForReport, aliceForReport}) {
		t.Fatal("invalid selection accepted")
	}
}

const aliceForReport = "10000000-0000-4000-8000-000000000001"
