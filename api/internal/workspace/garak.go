package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

func parseGarakEvaluations(content, endpoint string, appendRow func(NucleiRow, int) error) error {
	endpoint = strings.TrimSpace(endpoint)
	u, err := url.Parse(endpoint)
	if len(endpoint) > 2000 || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.ForceQuery || strings.ContainsAny(endpoint, "?#") {
		return errors.New("Masukkan URL endpoint HTTP(S) Garak tanpa kredensial, query, atau fragmen")
	}
	if _, err := parseNucleiTarget(endpoint, ""); err != nil {
		return err
	}
	foundEvaluation := false
	for i, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		raw := []byte(line)
		var header struct {
			Type string `json:"entry_type"`
		}
		if line[0] != '{' || json.Unmarshal(raw, &header) != nil {
			return fmt.Errorf("JSONL Garak tidak valid pada baris %d", i+1)
		}
		if header.Type != "eval" {
			continue
		}
		foundEvaluation = true
		var record struct {
			Probe, Detector string
			Passed          *int
			Total           *int `json:"total_evaluated"`
		}
		row := NucleiRow{Error: "Ringkasan evaluasi Garak tidak valid", Candidates: []ScopeAsset{}}
		if json.Unmarshal(raw, &record) == nil && templateIDPattern.MatchString(record.Probe) && templateIDPattern.MatchString(record.Detector) && record.Passed != nil && record.Total != nil && *record.Passed >= 0 && *record.Total >= *record.Passed {
			failed := *record.Total - *record.Passed
			if failed == 0 {
				continue
			}
			var event nucleiEvent
			event.TemplateID = record.Probe
			event.Matcher = record.Detector
			event.Type = "http"
			event.Matched = endpoint
			event.Info.Name = record.Probe
			event.Info.Severity = "unknown"
			event.Info.Description = fmt.Sprintf("Detektor Garak %s menandai %d dari %d keluaran yang dapat dinilai. Hasil perlu ditinjau oleh pentester.", record.Detector, failed, *record.Total)
			row = normalizeReportEvent(event)
		}
		if err := appendRow(row, i+1); err != nil {
			return err
		}
	}
	if !foundEvaluation {
		return errors.New("Laporan Garak harus memuat ringkasan evaluasi (entry_type eval)")
	}
	return nil
}
