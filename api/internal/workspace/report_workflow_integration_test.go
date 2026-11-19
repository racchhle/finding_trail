//go:build integration

package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

func TestReportFullWorkflow(t *testing.T) {
	s, r := testServer(t)
	id := call(t, r, alice, "POST", "/api/projects", map[string]any{"name": "FindingTrail - Demo M5", "description": "Data fiktif untuk verifikasi scope, bukti terpilih, dan dua putaran retest. Tidak ada pengujian terhadap sistem nyata."}, 201)["id"].(string)
	t.Cleanup(func() {
		if _, err := s.DB.Exec(context.Background(), "DELETE FROM projects WHERE id=$1", id); err != nil {
			t.Error(err)
		}
	})
	base := "/api/projects/" + id
	call(t, r, alice, "POST", base+"/members", map[string]any{"subject": bob, "role": "developer"}, 201)
	aid := call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "api", "value": "https://shop.example.test/api", "environment": "staging", "path": "/orders"}, 201)["id"].(string)
	fid := call(t, r, alice, "POST", base+"/findings", map[string]any{"assetId": aid, "title": "Kontrol akses pada detail pesanan", "endpoint": "https://shop.example.test/api/orders/1001", "description": "Akun pengujian A dapat membaca detail pesanan fiktif milik akun B dengan mengganti ID pesanan.", "impact": "Data pesanan sintetis lintas akun terlihat. Tidak menggunakan data pelanggan nyata.", "recommendation": "Validasi kepemilikan pesanan di server untuk setiap permintaan dan tambahkan pengujian regresi akses lintas akun.", "assignedTo": bob, "severity": "high", "ratingReason": "Akses baca lintas akun dibuktikan pada environment staging dengan data sintetis."}, 201)["id"].(string)
	path := base + "/findings/" + fid
	call(t, r, bob, "POST", base+"/assessments", map[string]any{"name": "Denied"}, 403)
	baseline := call(t, r, alice, "POST", base+"/assessments", map[string]any{"name": "Penilaian awal"}, 201)["id"].(string)
	call(t, r, alice, "POST", base+"/assets", map[string]any{"kind": "domain", "value": "baru.example.test", "environment": "staging"}, 201)
	chosen := call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "request_response", "title": "Respons lintas akun (sintetis)", "text": "BUKTI_DIPILIH_M5\nGET /api/orders/1001 HTTP/1.1\nAuthorization: Bearer synthetic-secret\n\nHTTP/1.1 200 OK\n{\"orderId\":1001,\"owner\":\"synthetic-user-B\"}", "reviewed": true}, 201)["id"].(string)
	omitted := call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "note", "title": "JANGAN_EKSPOR_M5_TITLE", "text": "JANGAN_EKSPOR_M5_TEXT", "reviewed": true}, 201)["id"].(string)
	img := image.NewRGBA(image.Rect(0, 0, 640, 250))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{245, 247, 243, 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(0, 0, 640, 48), image.NewUniform(color.RGBA{24, 75, 56, 255}), image.Point{}, draw.Src)
	d := font.Drawer{Dst: img, Src: image.White, Face: basicfont.Face7x13, Dot: fixed.P(20, 30)}
	d.DrawString("SYNTHETIC RESPONSE / SELECTED SCREENSHOT")
	d.Src = image.Black
	d.Dot = fixed.P(20, 85)
	d.DrawString("Order 1001 - Owner: synthetic-user-B")
	d.Dot = fixed.P(20, 115)
	d.DrawString("Personal data:")
	draw.Draw(img, image.Rect(130, 98, 490, 120), image.Black, image.Point{}, draw.Src)
	d.Dot = fixed.P(20, 165)
	d.DrawString("Only fictional data. Sensitive area masked before storage.")
	var imageBuf bytes.Buffer
	if err := png.Encode(&imageBuf, img); err != nil {
		t.Fatal(err)
	}
	screenshot := call(t, r, alice, "POST", path+"/evidence", map[string]any{"kind": "screenshot", "title": "Screenshot sintetis yang sudah disamarkan", "image": imageBuf.Bytes(), "reviewed": true}, 201)["id"].(string)
	call(t, r, alice, "POST", path+"/validations", map[string]any{"decision": "confirmed", "note": "Akses lintas akun terkonfirmasi dengan bukti sintetis."}, 201)
	mutateWorkflow(t, r, alice, "PUT", path, "/retest-criteria", map[string]any{"criteria": "Akun A mendapat 403 saat membaca pesanan B; pemilik tetap dapat membaca pesanan sendiri."}, 201)
	for _, round := range []string{"failed", "passed"} {
		mutateWorkflow(t, r, bob, "POST", path, "/remediations", map[string]any{"note": "Pemeriksaan kepemilikan diperbarui untuk putaran " + round, "reference": "PR demo-" + round}, 201)
		request := mutateWorkflow(t, r, bob, "POST", path, "/retest-requests", map[string]any{"note": "Build staging siap diuji.", "criteriaAccepted": true}, 201)["id"].(string)
		mutateWorkflow(t, r, alice, "POST", path, "/retests", map[string]any{"requestId": request, "outcome": round, "note": "HASIL_RETEST_" + strings.ToUpper(round)}, 201)
	}
	call(t, r, alice, "POST", base+"/findings", map[string]any{"assetId": aid, "title": "TEMUAN_TIDAK_DIPILIH", "severity": "low"}, 201)
	tx, err := s.DB.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	doc, err := loadReport(context.Background(), tx, id, alice, reportInput{AssessmentID: baseline, FindingIDs: []string{fid}, EvidenceIDs: []string{chosen, screenshot}, Reviewed: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Findings) != 1 || len(doc.Findings[0].Evidence) != 2 || len(doc.Findings[0].History) != 8 {
		t.Fatalf("incomplete snapshot: %+v", doc)
	}
	if doc.Baseline == nil || len(doc.Baseline.Scope) != 1 || len(doc.Scope) != 2 || doc.Baseline.Findings[fid].Status != "draft" {
		t.Fatal("comparison did not preserve the earlier state")
	}
	raw, _ := json.Marshal(doc)
	for _, secret := range []string{omitted, "JANGAN_EKSPOR_M5", "TEMUAN_TIDAK_DIPILIH", "synthetic-secret"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("unselected or secret data in snapshot: %s", secret)
		}
	}
	payload, _ := json.Marshal(map[string]any{"assessmentId": baseline, "findingIds": []string{fid}, "evidenceIds": []string{chosen, screenshot}, "reviewed": true})
	req := httptest.NewRequest("POST", base+"/reports/pdf", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Subject", alice)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("report %d: %s", w.Code, w.Body.String())
	}
	if name := os.Getenv("REPORT_QA_PATH"); name != "" {
		if err = os.WriteFile(name, w.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
