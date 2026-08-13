package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store abstrai o acesso ao Postgres.
type Store struct {
	db *sql.DB
}

// Open abre a conexão com o Postgres.
func Open(databaseURL string) (*Store, error) {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("abrir postgres: %w", err)
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	return &Store{db: db}, nil
}

// Close encerra a conexão.
func (s *Store) Close() error { return s.db.Close() }

// Migrate aplica as migrations SQL (apenas .sql ordenados por nome).
func (s *Store) Migrate() error {
	ctx := context.Background()
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("listar migrations: %w", err)
	}

	created, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS _migrations (
		name TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	if err != nil {
		return fmt.Errorf("criar tabela _migrations: %w", err)
	}
	log.Printf("store: tabela _migrations pronta (%d)", rowsAffected(created))

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		var exists bool
		if err := s.db.QueryRowContext(ctx,
			`SELECT EXISTS(SELECT 1 FROM _migrations WHERE name = $1)`, e.Name()).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("aplicar %s: %w", e.Name(), err)
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO _migrations (name) VALUES ($1)`, e.Name()); err != nil {
			return err
		}
		log.Printf("store: migration %s aplicada", e.Name())
	}
	return nil
}

func rowsAffected(r sql.Result) int64 {
	n, _ := r.RowsAffected()
	return n
}

// Health verifica conectividade com o banco.
func (s *Store) Health(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// ResetData trunca as tabelas transacionais (isolamento de testes/integração).
func (s *Store) ResetData(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `TRUNCATE cycle_awards, cycle_history, achievements_log, school_metrics, submissions, course_enrollments, assignments, courses, users RESTART IDENTITY CASCADE`)
	return err
}
