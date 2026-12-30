package workspace

import (
	"context"
	"log"
)

func (s *Server) recordScanEvent(ctx context.Context, scanID, message string) {
	runes := []rune(message)
	if len(runes) > 500 {
		message = string(runes[:500])
	}
	if _, err := s.DB.Exec(ctx, "INSERT INTO scan_job_events(project_id,scan_id,message) SELECT project_id,id,$2 FROM scan_jobs WHERE id=$1", scanID, message); err != nil {
		log.Printf("Scan event persistence failed id=%s", scanID)
	}
}

func (state *scanRunState) report(message string) {
	if state.progress != nil {
		state.progress(message)
	}
}
