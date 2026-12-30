package workspace

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

func parseWebReport(content, source, endpoint string) ([]NucleiRow, error) {
	if source == "" || source == "nuclei" {
		return ParseNuclei([]byte(content))
	}
	if !utf8.ValidString(content) || len(content) > maxNucleiBytes {
		return nil, errors.New("Laporan harus UTF-8 dan maksimal 2 MiB")
	}
	content = strings.TrimPrefix(content, "\uFEFF")
	rows := []NucleiRow{}
	seen := map[string]int{}
	appendRow := func(row NucleiRow, line int) error {
		if len(rows) >= maxNucleiRows {
			return errors.New("Maksimal 1000 hasil per laporan")
		}
		row.Line = line
		if row.Error == "" {
			hash := sha256.Sum256([]byte(source + "\x00" + row.Fingerprint))
			row.Fingerprint = hex.EncodeToString(hash[:])
			row.DuplicateOf = seen[row.Fingerprint]
			if row.DuplicateOf == 0 {
				seen[row.Fingerprint] = line
			}
		}
		rows = append(rows, row)
		return nil
	}
	add := func(line int, rule, title, endpoint, param, method, rating, detail, confidence string) error {
		var event nucleiEvent
		u, err := url.Parse(endpoint)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil {
			u.RawQuery = ""
			u.ForceQuery = false
			u.Fragment = ""
			event.Matched = u.String()
		}
		event.Type = "http"
		event.TemplateID = rule
		event.Matcher = strings.ToUpper(method)
		event.Extractor = param
		event.Info.Name = title
		event.Info.Severity = rating
		event.Info.Description = detail
		if param != "" {
			event.Info.Description += " · Parameter " + param
		}
		if method != "" {
			event.Info.Description += " · " + method
		}
		row := normalizeReportEvent(event)
		row.Confidence = confidence
		return appendRow(row, line)
	}
	switch source {
	case "garak":
		if err := parseGarakEvaluations(content, endpoint, appendRow); err != nil {
			return nil, err
		}
	case "zap":
		var report struct {
			Site []struct {
				Alerts []struct {
					PluginID   json.Number `json:"pluginid"`
					AlertRef   string
					Alert      string
					Confidence json.Number
					RiskCode   json.Number
					Instances  []struct{ URI, Param, Method string }
				}
			}
		}
		if json.Unmarshal([]byte(content), &report) != nil || report.Site == nil {
			return nil, errors.New("Pilih laporan ZAP Traditional JSON dengan daftar site")
		}
		ratings := map[string]string{"0": "info", "1": "low", "2": "medium", "3": "high"}
		for _, site := range report.Site {
			for _, alert := range site.Alerts {
				rule := alert.AlertRef
				if rule == "" {
					rule = alert.PluginID.String()
				}
				rating := ratings[alert.RiskCode.String()]
				if rating == "" {
					rating = "unknown"
				}
				for _, hit := range alert.Instances {
					if err := add(len(rows)+1, rule, alert.Alert, hit.URI, hit.Param, hit.Method, rating, "Alert dari laporan ZAP", map[string]string{"0": "false positive", "1": "low", "2": "medium", "3": "high", "4": "confirmed"}[alert.Confidence.String()]); err != nil {
						return nil, err
					}
				}
			}
		}
	case "dalfox":
		type finding struct {
			Type, Data, Param, Method, Severity, Confidence string
			Meta                                            json.RawMessage
		}
		appendFinding := func(f finding, line int) error {
			if len(f.Meta) > 0 && f.Type == "" {
				return nil
			}
			if !slices.Contains([]string{"V", "A", "R", "I", "G"}, f.Type) {
				return fmt.Errorf("Jenis hasil Dalfox tidak dikenal pada entri %d", line)
			}
			rating := strings.ToLower(f.Severity)
			if !severity(rating) {
				rating = "unknown"
			}
			confidence := strings.ToLower(f.Confidence)
			if !slices.Contains([]string{"low", "medium", "high"}, confidence) {
				confidence = ""
			}
			return add(line, "dalfox-xss", "Observasi XSS · Dalfox "+f.Type, f.Data, f.Param, f.Method, rating, "Klasifikasi Dalfox "+f.Type, confidence)
		}
		var envelope struct{ Findings []finding }
		if json.Unmarshal([]byte(content), &envelope) == nil && envelope.Findings != nil {
			for i, f := range envelope.Findings {
				if err := appendFinding(f, i+1); err != nil {
					return nil, err
				}
			}
		} else {
			for i, line := range strings.Split(content, "\n") {
				if strings.TrimSpace(line) == "" {
					continue
				}
				var f finding
				if json.Unmarshal([]byte(line), &f) != nil {
					return nil, fmt.Errorf("JSON Dalfox tidak valid pada baris %d", i+1)
				}
				if err := appendFinding(f, i+1); err != nil {
					return nil, err
				}
			}
		}
	case "sqlmap":
		reader := csv.NewReader(strings.NewReader(content))
		header, err := reader.Read()
		if err != nil || !slices.Equal(header, []string{"Target URL", "Place", "Parameter", "Technique(s)", "Note(s)"}) {
			return nil, errors.New("Gunakan CSV hasil multi-target SQLMap dengan header Target URL,Place,Parameter,Technique(s),Note(s)")
		}
		for {
			item, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, errors.New("Baris CSV SQLMap tidak valid")
			}
			if strings.TrimSpace(item[3]) == "" {
				continue
			}
			line, _ := reader.FieldPos(0)
			if err := add(line, "sqlmap-sqli", "Observasi SQL injection", item[0], item[2], item[1], "unknown", "Hasil laporan SQLMap", ""); err != nil {
				return nil, err
			}
		}
	default:
		return nil, errors.New("Format laporan tidak didukung")
	}
	return rows, nil
}
