package workspace

import "fmt"

func scopeDescription(a reportScope) string {
	label := fmt.Sprintf("%s (%s, %s)", a.Value, a.Kind, a.Environment)
	if a.Ports != "" {
		label += " | Port " + a.Ports
	}
	if a.Path != "" {
		label += " | Path " + a.Path
	}
	return label
}

func (p *reportPDF) assessmentChanges(doc reportDocument) {
	b := doc.Baseline
	p.text("Perubahan sejak penilaian", true, 22)
	p.field("Pembanding", b.Name)
	p.field("Waktu pembanding", reportTime(b.Created))
	p.heading("Perubahan Scope")
	old := make(map[string]reportScope, len(b.Scope))
	current := make(map[string]bool, len(doc.Scope))
	for _, a := range b.Scope {
		old[a.ID] = a
	}
	changes := 0
	for _, a := range doc.Scope {
		current[a.ID] = true
		prior, exists := old[a.ID]
		switch {
		case !exists:
			p.field("Ditambahkan", scopeDescription(a))
		case prior != a:
			p.field("Sebelumnya", scopeDescription(prior))
			p.field("Sekarang", scopeDescription(a))
		default:
			continue
		}
		changes++
	}
	for _, a := range b.Scope {
		if !current[a.ID] {
			p.field("Dikeluarkan", scopeDescription(a))
			changes++
		}
	}
	if changes == 0 {
		p.text("Scope sama dengan penilaian pembanding.", false, 10)
	}
	p.heading("Perubahan temuan dan retest terpilih")
	changes = 0
	for _, f := range doc.Findings {
		state := assessmentFinding{Status: f.Status, Severity: f.Severity}
		for _, h := range f.History {
			switch h.Kind {
			case "retest_passed":
				state.Passed++
			case "retest_failed":
				state.Failed++
			}
		}
		prior, exists := b.Findings[f.ID]
		if exists && prior == state {
			continue
		}
		changes++
		p.text(f.Title, true, 11)
		if !exists {
			p.text("Temuan baru sejak pembanding.", false, 10)
		} else {
			p.field("Sebelumnya", reportLabel(prior.Status)+" | "+prior.Severity)
		}
		p.field("Sekarang", reportLabel(state.Status)+" | "+state.Severity)
		p.text(fmt.Sprintf("Retest sejak pembanding: %d lulus, %d gagal.", state.Passed-prior.Passed, state.Failed-prior.Failed), false, 10)
	}
	if changes == 0 {
		p.text("Tidak ada perubahan status, severity, atau hasil retest pada pilihan laporan.", false, 10)
	}
}
