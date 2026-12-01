package analytics

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCSVFieldFormulaInjection(t *testing.T) {
	for _, in := range []string{"=cmd", "+62", "-1", "@x", "\tx", "\rx"} {
		got := strings.TrimPrefix(CSVField(in), `"`)
		if !strings.HasPrefix(got, "'") {
			t.Fatalf("CSVField(%q) = %q, want a leading apostrophe", in, got)
		}
	}
}

func TestCSVFieldQuoting(t *testing.T) {
	if got := CSVField(`a,b`); got != `"a,b"` {
		t.Fatalf("got %q", got)
	}
	if got := CSVField(`a"b`); got != `"a""b"` {
		t.Fatalf("got %q", got)
	}
	if got := CSVField("plain"); got != "plain" {
		t.Fatalf("got %q", got)
	}
}

func TestCSVHeaderAndAttemptRows(t *testing.T) {
	score := 5
	phone := "+6281200000001"
	submitted := time.Date(2026, 10, 28, 3, 20, 0, 0, time.UTC)
	graded := time.Date(2026, 10, 28, 4, 0, 0, 0, time.UTC)
	rows := []ResultRow{
		{
			FullName: "=evil", Email: "a@b.c", Phone: &phone, Status: "GRADED",
			IsAutoSubmitted: false, ScorePoints: &score, MaxPoints: 6,
			SubmittedAt: &submitted, GradedAt: &graded,
		},
		{
			FullName: "Budi", Email: "b***i@example.com", Status: "SUBMITTED",
			MaxPoints: 6,
		},
	}
	out := CSV(rows)
	lines := strings.Split(strings.TrimRight(out, "\r\n"), "\r\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %q", len(lines), out)
	}
	wantHeader := "candidate_full_name,candidate_email,candidate_phone,status,is_auto_submitted,score_points,max_points,submitted_at,graded_at"
	if lines[0] != wantHeader {
		t.Fatalf("header = %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "'=evil,a@b.c,'+6281200000001,GRADED,false,5,6,2026-10-28T03:20:00Z,2026-10-28T04:00:00Z") {
		t.Fatalf("graded row = %q", lines[1])
	}
	if lines[2] != "Budi,b***i@example.com,,SUBMITTED,false,,6,," {
		t.Fatalf("ungraded row = %q", lines[2])
	}
}

func TestAnalyticsJSONContract(t *testing.T) {
	groupID := uuid.MustParse("01929b10-0000-7000-8000-000000000801")
	questionID := uuid.MustParse("01929b10-0000-7000-8000-000000000502")
	asOf := time.Date(2026, 10, 29, 2, 0, 0, 0, time.UTC)
	mean, median, stddev, passRate, pValue, disc := 3.5, 3.5, 2.12, 0.5, 0.8, 0.4
	threshold, minScore, maxScore := 60, 2, 5
	out := GroupAnalytics{
		GroupID: groupID, AsOf: asOf, GradedAttempts: 2, MaxPoints: 6,
		PassRate: &passRate, PassThresholdPercent: &threshold,
		Distribution: []Bucket{
			{BucketStartPercent: 0, BucketEndPercent: 10, Count: 0},
			{BucketStartPercent: 10, BucketEndPercent: 20, Count: 0},
			{BucketStartPercent: 20, BucketEndPercent: 30, Count: 1},
			{BucketStartPercent: 30, BucketEndPercent: 40, Count: 0},
			{BucketStartPercent: 40, BucketEndPercent: 50, Count: 0},
			{BucketStartPercent: 50, BucketEndPercent: 60, Count: 0},
			{BucketStartPercent: 60, BucketEndPercent: 70, Count: 0},
			{BucketStartPercent: 70, BucketEndPercent: 80, Count: 0},
			{BucketStartPercent: 80, BucketEndPercent: 90, Count: 1},
			{BucketStartPercent: 90, BucketEndPercent: 100, Count: 0},
		},
		Score: ScoreStats{Mean: &mean, Median: &median, Stddev: &stddev, Min: &minScore, Max: &maxScore},
		Items: []ItemStat{{
			QuestionID: questionID, Position: 1, Type: "MULTIPLE_CHOICE", Points: 1,
			PValue: &pValue, DiscriminationIndex: &disc,
		}},
	}
	raw := mustJSON(t, out)
	obj := mustObject(t, raw)
	assertExactKeys(t, obj, []string{
		"group_id", "as_of", "graded_attempts", "max_points",
		"pass_threshold_percent", "pass_rate", "score", "distribution", "items",
	})
	for _, removed := range []string{"total_attempts", "score_distribution", "item_stats", "item_stats_available", "average_percent"} {
		if _, ok := obj[removed]; ok {
			t.Fatalf("unexpected key %q in %v", removed, obj)
		}
	}
	buckets := obj["distribution"].([]any)
	if len(buckets) != 10 {
		t.Fatalf("distribution has %d buckets", len(buckets))
	}
	first := buckets[0].(map[string]any)
	assertExactKeys(t, first, []string{"bucket_start_percent", "bucket_end_percent", "count"})
	if last := buckets[9].(map[string]any); last["bucket_start_percent"] != float64(90) || last["bucket_end_percent"] != float64(100) {
		t.Fatalf("last bucket = %#v", last)
	}
	score := obj["score"].(map[string]any)
	assertExactKeys(t, score, []string{"mean", "median", "stddev", "min", "max"})
	items := obj["items"].([]any)
	item := items[0].(map[string]any)
	assertExactKeys(t, item, []string{"question_id", "position", "type", "points", "p_value", "discrimination_index"})
	if item["p_value"] != 0.8 || item["discrimination_index"] != 0.4 {
		t.Fatalf("item stats = %#v", item)
	}
	if obj["max_points"] != float64(6) {
		t.Fatalf("max_points = %#v", obj["max_points"])
	}
}

func TestAnalyticsItemsAlwaysArrayWithNullStats(t *testing.T) {
	out := GroupAnalytics{Items: []ItemStat{{
		QuestionID: uuid.MustParse("01929b10-0000-7000-8000-000000000501"),
		Position:   1, Type: "MULTIPLE_CHOICE", Points: 5,
	}}}
	obj := mustObject(t, mustJSON(t, out))
	if _, ok := obj["item_stats"]; ok {
		t.Fatal("item_stats must not be emitted")
	}
	if _, ok := obj["item_stats_available"]; ok {
		t.Fatal("item_stats_available must not be emitted")
	}
	if obj["distribution"] != nil {
		t.Fatalf("distribution = %#v", obj["distribution"])
	}
	items, ok := obj["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %#v, want an array", obj["items"])
	}
	item := items[0].(map[string]any)
	if item["p_value"] != nil || item["discrimination_index"] != nil {
		t.Fatalf("nullable item stats = %#v", item)
	}
	score := obj["score"].(map[string]any)
	assertExactKeys(t, score, []string{"mean", "median", "stddev", "min", "max"})
	for key, value := range score {
		if value != nil {
			t.Fatalf("score.%s = %#v, want null", key, value)
		}
	}
	if v, ok := obj["pass_rate"]; !ok || v != nil {
		t.Fatalf("pass_rate = %#v, present = %v", v, ok)
	}
}

func TestSampleSizeRoundsToUpperAndLowerTwentySevenPercent(t *testing.T) {
	cases := map[int]int{10: 3, 11: 3, 13: 4, 20: 5, 26: 7, 100: 27}
	for n, want := range cases {
		if got := sampleSize(n); got != want {
			t.Fatalf("sampleSize(%d) = %d, want %d", n, got, want)
		}
	}
}
