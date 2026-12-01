package outbox

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"

	"assessmentlab/internal/platform/pii"
)

// Signature is the documented HMAC-SHA256 of "<timestamp>.<body>".
func Signature(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.", timestamp)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

type hrisJob struct {
	GroupID    uuid.UUID       `json:"group_id"`
	IncludePII bool            `json:"include_pii"`
	Results    json.RawMessage `json:"results,omitempty"`
}

func (s *Service) sendHRIS(ctx context.Context, msg Message) error {
	body, err := s.hrisBody(ctx, msg)
	if err != nil {
		return err
	}
	ts := time.Now().Unix()
	sig := Signature(s.cfg.HRISSecret, ts, body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.HRISURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CAP-Message-Id", msg.ID.String())
	req.Header.Set("X-CAP-Signature", fmt.Sprintf("t=%d,v1=%s", ts, sig))
	resp, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hris webhook returned status %d", resp.StatusCode)
	}
	return nil
}

// hrisBody builds the webhook payload at delivery time. New outbox rows carry
// only group_id/include_pii; legacy rows that already embed results are sent
// as-is.
func (s *Service) hrisBody(ctx context.Context, msg Message) ([]byte, error) {
	var job hrisJob
	if err := json.Unmarshal(msg.Payload, &job); err != nil {
		return nil, err
	}
	if len(job.Results) > 0 {
		return msg.Payload, nil
	}
	if job.GroupID == uuid.Nil {
		return nil, fmt.Errorf("hris payload has no group_id")
	}
	var groupName string
	var threshold *int16
	if err := s.repo.pool.QueryRow(ctx, `
SELECT name, pass_threshold_percent FROM assessment_groups
WHERE id=$1 AND deleted_at IS NULL`, job.GroupID).Scan(&groupName, &threshold); err != nil {
		return nil, fmt.Errorf("load group for hris webhook: %w", err)
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT c.id, c.full_name, c.email, c.phone, d.code,
       COALESCE(sum(a.score_points),0)::int, COALESCE(sum(a.max_points),0)::int, max(a.graded_at)
FROM group_candidates gc
JOIN candidates c ON c.id=gc.candidate_id
JOIN assessment_groups g ON g.id=gc.group_id
JOIN divisions d ON d.id=g.division_id
JOIN candidate_attempts a ON a.group_id=gc.group_id AND a.candidate_id=gc.candidate_id AND a.status='GRADED'
WHERE gc.group_id=$1
GROUP BY c.id, c.full_name, c.email, c.phone, d.code
ORDER BY c.full_name, c.id`, job.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]map[string]any, 0, 16)
	for rows.Next() {
		var candidateID uuid.UUID
		var fullName, email, divisionCode string
		var phone *string
		var score, maxPoints int
		var gradedAt *time.Time
		if err := rows.Scan(&candidateID, &fullName, &email, &phone, &divisionCode, &score, &maxPoints, &gradedAt); err != nil {
			return nil, err
		}
		percent := 0
		if maxPoints > 0 {
			percent = score * 100 / maxPoints
		}
		var passed *bool
		if threshold != nil && maxPoints > 0 {
			ok := score*100 >= int(*threshold)*maxPoints
			passed = &ok
		}
		if !job.IncludePII {
			email = pii.MaskEmail(email)
			if phone != nil {
				masked := pii.MaskPhone(*phone)
				phone = &masked
			}
		}
		results = append(results, map[string]any{
			"candidate_id": candidateID, "full_name": fullName, "email": email, "phone": phone,
			"division_code": divisionCode, "score_points": score, "max_points": maxPoints,
			"score_percent": percent, "passed": passed, "graded_at": gradedAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"group_id": job.GroupID, "group_name": groupName, "generated_at": time.Now().UTC(), "results": results,
	})
}
