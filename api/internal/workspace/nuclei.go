package workspace

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxNucleiBytes = 2 << 20
const maxNucleiRows = 1000

var templateIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)

type NucleiRow struct {
	Confidence        string       `json:"confidence,omitempty"`
	Line              int          `json:"line"`
	TemplateID        string       `json:"templateId"`
	Title             string       `json:"title"`
	Endpoint          string       `json:"endpoint"`
	SourceSeverity    string       `json:"sourceSeverity"`
	Severity          string       `json:"severity"`
	Description       string       `json:"description"`
	Recommendation    string       `json:"recommendation"`
	Fingerprint       string       `json:"fingerprint"`
	Error             string       `json:"error"`
	DuplicateOf       int          `json:"duplicateOfLine"`
	Candidates        []ScopeAsset `json:"candidates"`
	ExistingAssetID   string       `json:"existingAssetId,omitempty"`
	ExistingFindingID string       `json:"existingFindingId"`
	Target            nucleiTarget `json:"-"`
}
type nucleiEvent struct {
	TemplateID    string `json:"template-id"`
	Type          string `json:"type"`
	Matcher       string `json:"matcher-name"`
	Extractor     string `json:"extractor-name"`
	Matched       string `json:"matched-at"`
	URL           string `json:"url"`
	Host          string `json:"host"`
	Port          string `json:"port"`
	MatcherStatus *bool  `json:"matcher-status"`
	Error         string `json:"error"`
	Info          struct {
		Name        string `json:"name"`
		Severity    string `json:"severity"`
		Description string `json:"description"`
		Remediation string `json:"remediation"`
	} `json:"info"`
}

func ParseNuclei(data []byte) ([]NucleiRow, error) {
	if len(data) > maxNucleiBytes {
		return nil, errors.New("File JSONL maksimal 2 MiB")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("File harus menggunakan UTF-8")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 128<<10)
	rows := []NucleiRow{}
	seen := map[string]int{}
	line := 0
	for scanner.Scan() {
		line++
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		if len(rows) >= maxNucleiRows {
			return nil, errors.New("Maksimal 1000 hasil per file JSONL")
		}
		row := parseNucleiRow(raw)
		row.Line = line
		if row.Error == "" {
			if first, ok := seen[row.Fingerprint]; ok {
				row.DuplicateOf = first
			} else {
				seen[row.Fingerprint] = line
			}
		}
		rows = append(rows, row)
	}
	if scanner.Err() != nil {
		return nil, errors.New("Satu baris JSONL melebihi 128 KiB")
	}
	if len(rows) == 0 {
		return nil, errors.New("File JSONL kosong")
	}
	return rows, nil
}
func parseNucleiRow(raw []byte) NucleiRow {
	row := NucleiRow{Candidates: []ScopeAsset{}}
	var event nucleiEvent
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &event) != nil {
		row.Error = "Baris bukan objek JSON Nuclei yang valid"
		return row
	}
	return normalizeReportEvent(event)
}

func normalizeReportEvent(event nucleiEvent) NucleiRow {
	row := NucleiRow{Candidates: []ScopeAsset{}}
	event.TemplateID = strings.TrimSpace(event.TemplateID)
	event.Type = strings.ToLower(strings.TrimSpace(event.Type))
	event.Info.Severity = strings.ToLower(strings.TrimSpace(event.Info.Severity))
	if !templateIDPattern.MatchString(event.TemplateID) {
		row.Error = "template-id wajib diisi dan harus berupa ID template yang valid"
		return row
	}
	if event.Type != "http" && event.Type != "headless" && event.Type != "dns" && event.Type != "tcp" && event.Type != "network" && event.Type != "ssl" {
		row.Error = "Tipe hasil belum didukung; gunakan hasil http, headless, dns, tcp/network, atau ssl"
		return row
	}
	if event.Error != "" || (event.MatcherStatus != nil && !*event.MatcherStatus) {
		row.Error = "Hasil berupa kegagalan pemeriksaan atau matcher yang tidak cocok"
		return row
	}
	if !severity(event.Info.Severity) && event.Info.Severity != "unknown" {
		row.Error = "info.severity wajib berupa critical, high, medium, low, info, atau unknown"
		return row
	}
	targetValue := event.Matched
	if targetValue == "" {
		targetValue = event.URL
	}
	if targetValue == "" {
		targetValue = event.Host
	}
	if len(targetValue) > 2000 || len(event.Info.Name) > 200 || len(event.Info.Description) > 16000 || len(event.Info.Remediation) > 16000 || len(event.Matcher) > 200 || len(event.Extractor) > 200 {
		row.Error = "Metadata hasil terlalu panjang"
		return row
	}
	if strings.ContainsRune(event.Info.Name+event.Info.Description+event.Info.Remediation+event.Matcher+event.Extractor+targetValue, 0) {
		row.Error = "Metadata mengandung karakter kosong yang tidak didukung"
		return row
	}
	target, err := parseNucleiTarget(targetValue, event.Port)
	if err != nil {
		row.Error = err.Error()
		return row
	}
	fingerprintInput, _ := json.Marshal([]string{event.TemplateID, event.Type, event.Matcher, event.Extractor, target.Endpoint, target.Port})
	digest := sha256.Sum256(fingerprintInput)
	title := event.Info.Name
	if strings.TrimSpace(title) == "" {
		title = event.TemplateID
	}
	description := event.Info.Description
	if strings.TrimSpace(description) == "" {
		description = fmt.Sprintf("Hasil Nuclei template %s. Belum divalidasi oleh pentester.", event.TemplateID)
	}
	row.TemplateID = event.TemplateID
	row.Title = Redact(title)
	row.Endpoint = Redact(target.Endpoint)
	row.SourceSeverity = event.Info.Severity
	if severity(event.Info.Severity) {
		row.Severity = event.Info.Severity
	}
	row.Description = Redact(description)
	row.Recommendation = Redact(event.Info.Remediation)
	if len(row.Title) > 200 || len(row.Endpoint) > 2000 || len(row.Description) > 16000 || len(row.Recommendation) > 16000 {
		return NucleiRow{Error: "Metadata setelah penyamaran melebihi batas panjang", Candidates: []ScopeAsset{}}
	}
	row.Fingerprint = hex.EncodeToString(digest[:])
	row.Target = target
	return row
}
