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

//go:embed 004.sql
var migration4 string

//go:embed 005.sql
var migration5 string

//go:embed 006.sql
var migration6 string

//go:embed 007.sql
var migration7 string

//go:embed 008.sql
var migration8 string

//go:embed 009.sql
var migration9 string

//go:embed 010.sql
var migration10 string

//go:embed 011.sql
var migration11 string

//go:embed 012.sql
var migration12 string

//go:embed 013.sql
var migration13 string

//go:embed 014.sql
var migration14 string

//go:embed 015.sql
var migration15 string

//go:embed 016.sql
var migration16 string

//go:embed 017.sql
var migration17 string

//go:embed 018.sql
var migration18 string

//go:embed 019.sql
var migration19 string

//go:embed 020.sql
var migration20 string

//go:embed 021.sql
var migration21 string

//go:embed 022.sql
var migration22 string

//go:embed 023.sql
var migration23 string

//go:embed 024.sql
var migration24 string

//go:embed 025.sql
var migration25 string

//go:embed 026.sql
var migration26 string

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
	migrations := []string{migration, migration2, migration3, migration4, migration5, migration6, migration7, migration8, migration9, migration10, migration11, migration12, migration13, migration14, migration15, migration16, migration17, migration18, migration19, migration20, migration21, migration22, migration23, migration24, migration25, migration26}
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
