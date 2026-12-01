package audit

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Service records audit entries and lists them for Super Admin.
type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

// Record appends one row in the caller's transaction.
func (s *Service) Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	if strings.TrimSpace(e.RequestID) == "" {
		e.RequestID = "system"
	}
	if len(e.RequestID) > 128 {
		e.RequestID = e.RequestID[:128]
	}
	return s.repo.Insert(ctx, tx, e)
}

// List returns a page of audit rows.
func (s *Service) List(ctx context.Context, f Filter) ([]Item, int64, error) {
	return s.repo.List(ctx, f)
}
