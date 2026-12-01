// Package seed inserts the documented baseline master data. It is idempotent
// and never touches production credentials. Categories are Phase 2.
package seed

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"assessmentlab/internal/platform/ids"
)

type division struct {
	code string
	name string
}

var baselineDivisions = []division{
	{"BACKEND", "Backend Engineering"},
	{"MOBILE", "Mobile Engineering"},
	{"QA", "Quality Assurance"},
}

// Run is safe to call repeatedly; existing rows are left untouched.
func Run(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	baselineCategories := []struct{ code, name string }{
		{"TECH", "Tech"},
		{"PSIKOTES", "Psikotes"},
	}
	for _, cat := range baselineCategories {
		if _, err := tx.Exec(ctx,
			`INSERT INTO categories (id, code, name, status)
			 VALUES ($3, $1, $2, 'ACTIVE')
			 ON CONFLICT (code) DO NOTHING`, cat.code, cat.name, ids.NewString()); err != nil {
			return fmt.Errorf("seed category %s: %w", cat.code, err)
		}
	}
	for _, d := range baselineDivisions {
		if _, err := tx.Exec(ctx,
			`INSERT INTO divisions (id, code, name, status)
			 VALUES ($3, $1, $2, 'ACTIVE')
			 ON CONFLICT (code) DO NOTHING`, d.code, d.name, ids.NewString()); err != nil {
			return fmt.Errorf("seed division %s: %w", d.code, err)
		}
	}
	return tx.Commit(ctx)
}
