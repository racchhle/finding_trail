package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Cert Spotter retains one JSON record per discovered certificate. Replaying the
// directory after a restart also recovers discoveries made while the DB was down.
func (s *Server) ImportCertSpotter(ctx context.Context, directory string) {
	seen := make(map[string]time.Time)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".v1.json") {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if seen[path].Equal(info.ModTime()) {
				return nil
			}
			if err = s.importCertificateFile(ctx, path, info); err != nil {
				log.Printf("Cert Spotter inventory: %s: %v", entry.Name(), err)
				return nil
			}
			seen[path] = info.ModTime()
			return nil
		})
		if err != nil && ctx.Err() == nil {
			log.Printf("Cert Spotter inventory: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) importCertificateFile(ctx context.Context, path string, info fs.FileInfo) error {
	if info.Size() > 8<<20 {
		return fmt.Errorf("certificate metadata exceeds 8 MiB")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var cert struct {
		Names []string `json:"dns_names"`
	}
	if err = json.Unmarshal(raw, &cert); err != nil {
		return err
	}
	var hosts []string
	for _, name := range cert.Names {
		host, err := NormalizeAsset("subdomain", name)
		if err == nil {
			hosts = append(hosts, host)
		}
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO certspotter_hosts(hostname,first_seen,last_seen)
	 SELECT DISTINCT h,$2::timestamptz,$2::timestamptz FROM unnest($1::text[]) h ORDER BY h
	 ON CONFLICT(hostname) DO UPDATE SET first_seen=least(certspotter_hosts.first_seen,excluded.first_seen),
	 last_seen=greatest(certspotter_hosts.last_seen,excluded.last_seen)`, hosts, info.ModTime())
	return err
}
