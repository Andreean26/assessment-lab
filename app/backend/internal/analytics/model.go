// Package analytics owns read-only group aggregates, CSV export, and the HRIS
// webhook trigger.
package analytics

import (
	"time"

	"github.com/google/uuid"
)

// Bucket is one 10-percentage-point score bucket. A score of exactly 100 %
// belongs to the last bucket (start 90, end 100).
type Bucket struct {
	BucketStartPercent int `json:"bucket_start_percent"`
	BucketEndPercent   int `json:"bucket_end_percent"`
	Count              int `json:"count"`
}

// ScoreStats are the raw-score statistics over GRADED attempts. Every field is
// null when there are no GRADED attempts; stddev is also null for one attempt.
type ScoreStats struct {
	Mean   *float64 `json:"mean"`
	Median *float64 `json:"median"`
	Stddev *float64 `json:"stddev"`
	Min    *int     `json:"min"`
	Max    *int     `json:"max"`
}

// ItemStat is one question's item analysis. p_value and discrimination_index
// are null below ten GRADED attempts.
type ItemStat struct {
	QuestionID          uuid.UUID `json:"question_id"`
	Position            int       `json:"position"`
	Type                string    `json:"type"`
	Points              int       `json:"points"`
	PValue              *float64  `json:"p_value"`
	DiscriminationIndex *float64  `json:"discrimination_index"`
}

// GroupAnalytics is GET /groups/{id}/analytics.
type GroupAnalytics struct {
	GroupID              uuid.UUID  `json:"group_id"`
	AsOf                 time.Time  `json:"as_of"`
	GradedAttempts       int        `json:"graded_attempts"`
	MaxPoints            int        `json:"max_points"`
	PassThresholdPercent *int       `json:"pass_threshold_percent"`
	PassRate             *float64   `json:"pass_rate"`
	Score                ScoreStats `json:"score"`
	Distribution         []Bucket   `json:"distribution"`
	Items                []ItemStat `json:"items"`
}
