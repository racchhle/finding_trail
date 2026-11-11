package workspace

import (
	"context"
	_ "embed"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"time"
)

//go:embed 001.sql
var migration string

//go:embed 002.sql
var migration2 string

//go:embed 003.sql
var migration3 string

type Server struct {
	DB          *pgxpool.Pool
	reportSlots chan struct{}
}

func Open(ctx context.Context) (*Server, error) {
	cfg, err := pgxpool.ParseConfig("")
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	ready := false
	// Registered before transaction cleanup so rollback finishes before the pool closes.
	defer func() {
		if !ready {
			pool.Close()
		}
	}()
	if err = pool.Ping(ctx); err != nil {
		return nil, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(475129)"); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations(version integer PRIMARY KEY)"); err != nil {
		return nil, err
	}
	var version int
	if err = tx.QueryRow(ctx, "SELECT COALESCE(max(version),0) FROM schema_migrations").Scan(&version); err != nil {
		return nil, err
	}
	migrations := []string{migration, migration2, migration3}
	if version > len(migrations) {
		return nil, errors.New("database schema newer than application")
	}
	for index := version; index < len(migrations); index++ {
		if _, err = tx.Exec(ctx, migrations[index]); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	ready = true
	log.Print("FindingTrail application database ready")
	return &Server{DB: pool, reportSlots: make(chan struct{}, 2)}, nil
}
