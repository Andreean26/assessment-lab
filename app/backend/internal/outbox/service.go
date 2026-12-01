package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"assessmentlab/internal/audit"
)

var errRetry = errors.New("result is not ready")

type Config struct {
	SMTP       SMTPConfig
	HRISURL    string
	HRISSecret string
	HTTPClient *http.Client
}

type Service struct {
	repo  *Repository
	cfg   Config
	log   *zap.Logger
	audit *audit.Service
}

func NewService(repo *Repository, cfg Config, log *zap.Logger, auditSvc *audit.Service) *Service {
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	} else {
		clone := *client
		client = &clone
	}
	// Webhook receivers must never be followed; a redirect is a failed delivery.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	cfg.HTTPClient = client
	return &Service{repo: repo, cfg: cfg, log: log, audit: auditSvc}
}

// Run polls every five seconds until the context is cancelled.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RunOnce(ctx)
		}
	}
}

// RunOnce performs one batch and one retention cleanup.
func (s *Service) RunOnce(ctx context.Context) {
	if _, err := s.repo.Cleanup(ctx, 30*24*time.Hour); err != nil {
		s.log.Warn("outbox cleanup failed", zap.String("error", err.Error()))
	}
	batch, err := s.repo.Claim(ctx, 20)
	if err != nil {
		s.log.Warn("outbox claim failed", zap.String("error", err.Error()))
		return
	}
	for _, msg := range batch {
		s.process(ctx, msg)
	}
}

func (s *Service) process(ctx context.Context, msg Message) {
	log := s.log.With(zap.String("outbox_id", msg.ID.String()), zap.String("topic", msg.Topic), zap.Int("attempt", msg.AttemptCount))
	var err error
	switch msg.Topic {
	case TopicEmail:
		if !s.cfg.SMTP.Enabled() {
			_ = s.repo.Defer(ctx, msg.ID, "SMTP is not configured; message stays pending", time.Now().Add(time.Hour))
			return
		}
		err = s.sendResultEmail(ctx, msg)
		if errors.Is(err, errRetry) {
			_ = s.repo.Defer(ctx, msg.ID, "result is not ready", time.Now().Add(time.Minute))
			return
		}
	case TopicHRIS:
		if s.cfg.HRISURL == "" {
			err = errors.New("HRIS webhook is not configured")
		} else {
			err = s.sendHRIS(ctx, msg)
		}
	default:
		err = fmt.Errorf("unknown outbox topic %q", msg.Topic)
	}
	if err != nil {
		next := time.Now().Add(Backoff(msg.AttemptCount + 1))
		if mErr := s.repo.MarkFailed(ctx, msg.ID, msg.AttemptCount, err.Error(), next); mErr != nil {
			log.Warn("outbox failure update failed", zap.String("error", mErr.Error()))
		}
		log.Warn("outbox message failed", zap.String("error", err.Error()))
		return
	}
	if err := s.repo.MarkSent(ctx, msg.ID, msg.AttemptCount); err != nil {
		log.Warn("outbox sent update failed", zap.String("error", err.Error()))
		return
	}
	log.Info("outbox message sent")
}

func (s *Service) sendResultEmail(ctx context.Context, msg Message) error {
	var groupID, candidateID uuid.UUID
	if err := decodeIDs(msg.Payload, &groupID, &candidateID); err != nil {
		return err
	}
	var fullName, email, status, groupName, visibility string
	var anonymized *time.Time
	var passThreshold *int16
	if err := s.repo.pool.QueryRow(ctx, `
SELECT c.full_name, c.email, c.status, c.anonymized_at, g.name, g.score_visibility, g.pass_threshold_percent
FROM group_candidates gc
JOIN candidates c ON c.id=gc.candidate_id
JOIN assessment_groups g ON g.id=gc.group_id
WHERE gc.group_id=$1 AND gc.candidate_id=$2`, groupID, candidateID).
		Scan(&fullName, &email, &status, &anonymized, &groupName, &visibility, &passThreshold); err != nil {
		return nil // membership removed; nothing to send
	}
	if status != "ACTIVE" || anonymized != nil || visibility == "NEVER" {
		return nil
	}
	var total, inProgress, graded, score, max int
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE status='IN_PROGRESS'), count(*) FILTER (WHERE status='GRADED'),
       COALESCE(sum(score_points),0)::int, COALESCE(sum(max_points),0)::int
FROM candidate_attempts WHERE group_id=$1 AND candidate_id=$2`, groupID, candidateID).
		Scan(&total, &inProgress, &graded, &score, &max); err != nil {
		return err
	}
	if total == 0 || (visibility == "AFTER_SUBMIT" && inProgress > 0) ||
		(visibility == "AFTER_GRADED" && graded != total) {
		return errRetry
	}
	percent := 0
	if max > 0 {
		percent = score * 100 / max
	}
	statusLine := "Selesai."
	if passThreshold != nil && max > 0 {
		if score*100 >= int(*passThreshold)*max {
			statusLine = "Anda dinyatakan LULUS."
		} else {
			statusLine = "Anda dinyatakan TIDAK LULUS."
		}
	}
	subject := "Hasil ujian " + groupName
	body := fmt.Sprintf("Halo %s,\n\nHasil ujian %q: %d dari %d poin (%d%%).\n%s\n\nEmail ini hanya memuat total skor; rincian jawaban tidak dikirim.\n",
		fullName, groupName, score, max, percent, statusLine)
	return s.cfg.SMTP.Send(email, subject, body)
}

func decodeIDs(raw []byte, groupID, candidateID *uuid.UUID) error {
	var payload struct {
		GroupID     string `json:"group_id"`
		CandidateID string `json:"candidate_id"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	g, err := uuid.Parse(payload.GroupID)
	if err != nil {
		return err
	}
	c, err := uuid.Parse(payload.CandidateID)
	if err != nil {
		return err
	}
	*groupID, *candidateID = g, c
	return nil
}
