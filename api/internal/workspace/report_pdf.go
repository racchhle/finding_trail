package workspace

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"strings"
	"time"
	"unicode"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

var reportStatuses = []string{"draft", "confirmed", "in_progress", "ready_for_retest", "closed", "false_positive"}
var reportSeverities = []string{"critical", "high", "medium", "low", "info"}
var reportLabels = map[string]string{"draft": "Draft (belum divalidasi)", "confirmed": "Terkonfirmasi", "in_progress": "Dalam Perbaikan", "ready_for_retest": "Siap Retest", "closed": "Ditutup", "false_positive": "False positive", "assignment": "Penugasan", "criteria": "Kriteria retest", "remediation": "Catatan perbaikan", "retest_requested": "Permintaan retest", "retest_failed": "Retest gagal", "retest_passed": "Retest lolos", "validation_confirmed": "Validasi: terkonfirmasi", "validation_false_positive": "Validasi: false positive"}

func reportLabel(s string) string {
	if v, ok := reportLabels[s]; ok {
		return v
	}
	return s
}
func reportTime(t time.Time) string {
	return t.In(time.FixedZone("WIB", 7*3600)).Format("02 Jan 2006 15:04 WIB")
}

type reportPDF struct {
	pdf      gopdf.GoPdf
	ctx      context.Context
	y        float64
	pages    int
	err      error
	font     *sfnt.Font
	fallback bool
	pixels   int64
}

func (p *reportPDF) clean(s string) string {
	var b strings.Builder
	var buf sfnt.Buffer
	for _, r := range s {
		if r == '\t' {
			b.WriteString("    ")
			continue
		}
		if r == '\n' {
			b.WriteRune(r)
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		if unicode.Is(unicode.Dash, r) {
			r = '-'
		}
		glyph, err := p.font.GlyphIndex(&buf, r)
		if err != nil || glyph == 0 {
			fmt.Fprintf(&b, "[U+%04X]", r)
			p.fallback = true
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (p *reportPDF) setFont(bold bool, size float64) {
	name := "body"
	if bold {
		name = "bold"
	}
	if p.err == nil {
		p.err = p.pdf.SetFont(name, "", size)
	}
}
func (p *reportPDF) cell(s string, x, y, w, h float64) {
	if p.err != nil {
		return
	}
	p.pdf.SetXY(x, y)
	p.err = p.pdf.Cell(&gopdf.Rect{W: w, H: h}, s)
}
func (p *reportPDF) page() {
	if p.err != nil {
		return
	}
	if err := p.ctx.Err(); err != nil {
		p.err = err
		return
	}
	p.pages++
	if p.pages > 150 {
		p.err = errReportLimit
		return
	}
	p.pdf.AddPage()
	p.pdf.SetTextColor(24, 75, 56)
	p.setFont(true, 12)
	p.cell("FINDINGTRAIL", 44, 24, 300, 18)
	p.pdf.SetStrokeColor(208, 220, 213)
	p.pdf.Line(44, 49, 551, 49)
	p.setFont(false, 9)
	p.pdf.SetTextColor(86, 100, 94)
	p.cell("RAHASIA  |  Laporan pengujian Web & API", 44, 802, 430, 15)
	p.cell(fmt.Sprint(p.pages), 520, 802, 31, 15)
	p.y = 67
}
func (p *reportPDF) room(h float64) {
	if p.y+h > 777 {
		p.page()
	}
}
func (p *reportPDF) text(s string, bold bool, size float64) {
	if p.err != nil {
		return
	}
	s = p.clean(s)
	lineHeight := size * 1.45
	p.setFont(bold, size)
	// Wrap by measured glyph widths, including unbroken URLs and payloads.
	for _, paragraph := range strings.Split(s, "\n") {
		if paragraph == "" {
			p.room(lineHeight)
			p.y += lineHeight
			continue
		}
		line := ""
		flush := func() {
			p.room(lineHeight)
			p.setFont(bold, size)
			p.pdf.SetTextColor(32, 61, 48)
			p.cell(line, 44, p.y, 507, lineHeight)
			p.y += lineHeight
			line = ""
		}
		for _, word := range strings.Fields(paragraph) {
			candidate := word
			if line != "" {
				candidate = line + " " + word
			}
			width, err := p.pdf.MeasureTextWidth(candidate)
			if err != nil {
				p.err = err
				return
			}
			if width <= 507 {
				line = candidate
				continue
			}
			if line != "" {
				flush()
			}
			for _, r := range word {
				candidate = line + string(r)
				width, err = p.pdf.MeasureTextWidth(candidate)
				if err != nil {
					p.err = err
					return
				}
				if width > 507 && line != "" {
					flush()
				}
				line += string(r)
			}
		}
		if line != "" {
			flush()
		}
		if err := p.ctx.Err(); err != nil {
			p.err = err
			return
		}
	}
	p.y += 5
}
func (p *reportPDF) heading(s string) { p.room(65); p.y += 9; p.text(s, true, 14) }
func (p *reportPDF) field(label, value string) {
	if value == "" {
		value = "Belum dicatat"
	}
	p.room(47)
	p.text(label, true, 10)
	p.text(value, false, 10)
}
func (p *reportPDF) screenshot(data []byte) {
	if p.err != nil {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
		p.err = errReportLimit
		return
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	p.pixels += pixels
	if pixels > 4000000 || p.pixels > 12000000 {
		p.err = errReportLimit
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		p.err = err
		return
	}
	w := float64(cfg.Width) * .75
	h := float64(cfg.Height) * .75
	scale := 1.0
	if w > 507 {
		scale = 507 / w
	}
	if h*scale > 620 {
		scale = 620 / h
	}
	w *= scale
	h *= scale
	p.room(h + 15)
	p.err = p.pdf.ImageFrom(img, 44, p.y, &gopdf.Rect{W: w, H: h})
	p.y += h + 15
}
func renderReport(ctx context.Context, doc reportDocument) ([]byte, error) {
	font, err := sfnt.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	p := reportPDF{ctx: ctx, font: font}
	p.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	if err = p.pdf.AddTTFFontData("body", goregular.TTF); err != nil {
		return nil, err
	}
	if err = p.pdf.AddTTFFontData("bold", gobold.TTF); err != nil {
		return nil, err
	}
	p.page()
	p.text("LAPORAN PENGUJIAN", true, 11)
	p.text(doc.Name, true, 26)
	p.text(doc.Description, false, 11)
	p.field("Waktu snapshot", reportTime(doc.Generated))
	p.text(fmt.Sprintf("%d aset dalam scope  /  %d temuan dipilih", len(doc.Scope), len(doc.Findings)), true, 12)
	p.heading("Ringkasan severity")
	counts := map[string]int{}
	statuses := map[string]int{}
	for _, f := range doc.Findings {
		statuses[f.Status]++
		if f.Status != "false_positive" {
			counts[f.Severity]++
		}
	}
	for _, sev := range reportSeverities {
		p.text(fmt.Sprintf("%s: %d", strings.ToUpper(sev), counts[sev]), false, 11)
	}
	p.text("Dihitung dari temuan terpilih, termasuk draft dan temuan ditutup. False positive tidak dihitung dalam severity.", false, 9)
	p.heading("Status temuan terpilih")
	for _, status := range reportStatuses {
		p.text(fmt.Sprintf("%s: %d", reportLabel(status), statuses[status]), false, 10)
	}
	p.text("Metadata temuan, validasi, dan riwayat perbaikan/retest disertakan. Lampiran bukti hanya disertakan bila dipilih saat ekspor. Laporan adalah snapshot pada waktu di atas.", false, 9)
	p.page()
	p.text("Scope pengujian", true, 22)
	p.heading("Cakupan scan HTTP baseline")
	p.text("Setiap aset Scope dihitung satu kali berdasarkan pekerjaan scan terakhir yang menargetkannya.", false, 10)
	p.text(fmt.Sprintf("Selesai: %d   |   Antre atau berjalan: %d", doc.Coverage.Completed, doc.Coverage.Active), true, 11)
	p.text(fmt.Sprintf("Tidak tuntas: %d   |   Belum ada scan: %d", doc.Coverage.Stopped, doc.Coverage.Unscanned), true, 11)
	p.text("Tidak tuntas mencakup scan tidak lengkap, gagal, atau dibatalkan.", false, 9)
	if len(doc.Scope) == 0 {
		p.text("Belum ada aset dalam scope.", false, 11)
	}
	for i, a := range doc.Scope {
		p.heading(fmt.Sprintf("%d. %s", i+1, a.Value))
		p.text("Jenis: "+a.Kind+" | Environment: "+a.Environment, false, 10)
		if a.Ports != "" {
			p.field("Port", a.Ports)
		}
		if a.Path != "" {
			p.field("Batas path", a.Path)
		}
	}
	if doc.Baseline != nil {
		p.page()
		p.assessmentChanges(doc)
	}
	scopes := map[string]reportScope{}
	for _, a := range doc.Scope {
		scopes[a.ID] = a
	}
	for i, f := range doc.Findings {
		p.page()
		p.text(fmt.Sprintf("TEMUAN %02d", i+1), true, 11)
		p.text(f.Title, true, 21)
		p.text(strings.ToUpper(f.Severity)+"  |  "+reportLabel(f.Status), true, 12)
		p.field("ID temuan", f.ID)
		a := scopes[f.AssetID]
		p.field("Aset / environment", a.Value+" / "+a.Environment)
		p.field("Endpoint", f.Endpoint)
		p.field("Kondisi yang ditemukan", f.Description)
		p.field("Dampak yang teramati", f.Impact)
		p.field("Rekomendasi", f.Recommendation)
		p.field("Alasan severity akhir", f.RatingReason)
		if f.CatalogID != "" {
			p.field("Katalog severity", f.CatalogID+" | "+f.CatalogSeverity+" | "+f.CatalogVersion)
		}
		p.field("Sumber temuan", f.Source)
		if f.Source == "nuclei" {
			p.field("Template Nuclei", f.TemplateID)
			p.field("Endpoint sumber", f.SourceEndpoint)
			sev := "Tidak diketahui"
			if f.SourceSeverity != nil {
				sev = *f.SourceSeverity
			}
			p.field("Severity sumber", sev)
		}
		p.field("Developer (subject Keycloak)", f.AssignedTo)
		p.field("Kriteria retest saat ini", f.RetestCriteria)
		if f.ClosedAt != nil {
			p.field("Ditutup pada", reportTime(*f.ClosedAt))
		}
		p.heading("Validasi, perbaikan, dan retest")
		if len(f.History) == 0 {
			p.text("Belum ada riwayat.", false, 10)
		}
		for _, h := range f.History {
			p.room(65)
			p.text(reportLabel(h.Kind)+" | "+reportTime(h.CreatedAt), true, 10)
			p.text("Pelaku: "+h.Actor, false, 9)
			if h.FromStatus != "" {
				p.text(reportLabel(h.FromStatus)+" -> "+reportLabel(h.ToStatus), false, 9)
			}
			if h.Assignee != "" {
				if h.Kind == "assignment" {
					p.text("Penugasan: "+h.PreviousAssignee+" -> "+h.Assignee, false, 9)
				} else {
					p.text("Developer: "+h.Assignee, false, 9)
				}
			}
			if h.RequestID != "" {
				p.text("Permintaan retest: "+h.RequestID, false, 9)
			}
			if h.Note != "" {
				p.text(h.Note, false, 10)
			}
			if h.Reference != "" {
				p.field("Referensi perbaikan", h.Reference)
			}
			if h.Criteria != "" {
				p.field("Kriteria pada peristiwa ini", h.Criteria)
			}
			p.y += 6
		}
		p.heading("Bukti yang dipilih")
		if len(f.Evidence) == 0 {
			p.text("Tidak ada bukti yang dipilih untuk temuan ini.", false, 10)
		}
		for _, e := range f.Evidence {
			p.room(70)
			p.text(e.Title, true, 12)
			p.text(e.Kind+" | "+reportTime(e.CreatedAt), false, 9)
			if e.Text != "" {
				p.text(e.Text, false, 10)
			}
			if len(e.Image) > 0 {
				p.screenshot(e.Image)
			}
		}
	}
	if p.fallback {
		p.heading("Catatan karakter")
		p.text("Karakter yang tidak tersedia pada font ditampilkan sebagai kode Unicode [U+XXXX].", false, 9)
	}
	if p.err != nil {
		return nil, p.err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if _, err = p.pdf.WriteTo(&output); err != nil {
		return nil, err
	}
	data := output.Bytes()
	if len(data) > 25<<20 {
		return nil, errReportLimit
	}
	return data, nil
}
