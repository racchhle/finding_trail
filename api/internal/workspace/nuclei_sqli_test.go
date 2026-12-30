package workspace

import (
	"slices"
	"testing"
)

func TestNucleiSQLiPassArguments(t *testing.T) {
	cfg := ScanConfig{Rate: 2, Concurrency: 1, PublicTemplateUpdates: true}
	passes := nucleiSQLiPasses(cfg)
	if len(passes) != 2 {
		t.Fatalf("expected tags and DAST passes, got %#v", passes)
	}
	tags := nucleiCommandArguments("targets.txt", cfg, passes[0])
	for _, pair := range [][2]string{{"-tags", "sqli"}, {"-severity", "high,critical"}, {"-rl", "2"}, {"-c", "1"}} {
		if index := slices.Index(tags, pair[0]); index < 0 || index+1 >= len(tags) || tags[index+1] != pair[1] {
			t.Errorf("tags argument %s %s missing: %v", pair[0], pair[1], tags)
		}
	}
	if slices.Contains(tags, "-ni") || slices.Contains(tags, "-duc") || slices.Contains(tags, "-t") {
		t.Fatalf("tags must allow OAST and automatic public template updates: %v", tags)
	}
	dast := nucleiCommandArguments("targets.txt", cfg, passes[1])
	for _, pair := range [][2]string{{"-t", "dast/vulnerabilities/sqli/"}, {"-eid", "time-based-sqli"}, {"-severity", "high,critical"}, {"-rl", "2"}, {"-c", "1"}} {
		if index := slices.Index(dast, pair[0]); index < 0 || index+1 >= len(dast) || dast[index+1] != pair[1] {
			t.Errorf("DAST argument %s %s missing: %v", pair[0], pair[1], dast)
		}
	}
	if !slices.Contains(dast, "-dast") || !slices.Contains(dast, "-duc") || slices.Contains(dast, "-ni") {
		t.Fatalf("DAST must use cached public templates and allow OAST: %v", dast)
	}
}
