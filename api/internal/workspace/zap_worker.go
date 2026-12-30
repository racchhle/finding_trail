package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type zapPage struct {
	URL     string              `json:"url"`
	HasBody bool                `json:"hasBody"`
	Status  int                 `json:"status"`
	Headers map[string][]string `json:"headers"`
}

func zapSample(url string, res *http.Response, hasBody bool) zapPage {
	headers := map[string][]string{}
	for _, name := range []string{"Content-Type", "X-Content-Type-Options", "Strict-Transport-Security"} {
		if values := res.Header.Values(name); len(values) > 0 {
			headers[name] = values
		}
	}
	return zapPage{URL: url, HasBody: hasBody, Status: res.StatusCode, Headers: headers}
}

func (s *Server) RunZapWorker(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := s.checkZapJob(ctx); err != nil && ctx.Err() == nil {
			log.Print("ZAP queue unavailable; retrying")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) checkZapJob(ctx context.Context) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var id string
	var pages json.RawMessage
	err = tx.QueryRow(ctx, "SELECT id::text,zap_pages FROM scan_jobs WHERE zap_pages IS NOT NULL ORDER BY finished_at,id LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&id, &pages)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	s.recordScanEvent(ctx, id, "ZAP pasif: memeriksa header keamanan")

	bounded, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(bounded, "python3", "/opt/findingtrail/zap-passive.py")
	cmd.Stdin = bytes.NewReader(pages)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/home/zap", "LANG=C.UTF-8"}
	output, runErr := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	note := strings.TrimSpace(string(output))
	if runErr != nil || note == "" {
		note = "ZAP pasif: pemeriksaan header gagal."
		log.Printf("ZAP passive analysis failed for scan %s", id)
	}
	if _, err = tx.Exec(ctx, "UPDATE scan_jobs SET zap_pages=NULL,zap_note=$2 WHERE id=$1", id, note); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO scan_job_events(project_id,scan_id,message) SELECT project_id,id,$2 FROM scan_jobs WHERE id=$1", id, note); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
