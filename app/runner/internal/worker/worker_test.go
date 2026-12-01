package worker

import (
	"testing"

	"assessmentlab/runner/internal/store"
)

func TestTestsForKindRunOnlyVisible(t *testing.T) {
	all := []store.TestCase{
		{Position: 1, IsHidden: false},
		{Position: 2, IsHidden: true},
		{Position: 3, IsHidden: false},
	}
	got := testsForKind(all, "RUN")
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	for _, tc := range got {
		if tc.IsHidden {
			t.Fatalf("hidden test leaked into RUN: %+v", tc)
		}
	}
}

func TestTestsForKindScoreUsesAll(t *testing.T) {
	all := []store.TestCase{{Position: 1}, {Position: 2, IsHidden: true}}
	if got := testsForKind(all, "SCORE"); len(got) != len(all) {
		t.Fatalf("len = %d", len(got))
	}
}

func TestNamesAreShortAndDistinct(t *testing.T) {
	id := "01929b10-0000-7000-8000-000000000b01"
	if a, b := volumeName("src", id, 1), volumeName("out", id, 1); a == b {
		t.Fatalf("volume names collide: %s", a)
	}
	if a, b := containerName("run", id, 1, 1), containerName("run", id, 1, 2); a == b {
		t.Fatalf("container names collide: %s", a)
	}
}
