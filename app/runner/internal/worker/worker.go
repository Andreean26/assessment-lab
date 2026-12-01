// Package worker claims code_submissions rows and runs them in isolated
// containers. It never logs candidate source code or container output.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"assessmentlab/runner/internal/config"
	"assessmentlab/runner/internal/sandbox"
	"assessmentlab/runner/internal/store"
	"assessmentlab/runner/internal/verdict"
)

// Worker processes one submission at a time.
type Worker struct {
	cfg    config.Config
	store  *store.Store
	docker *sandbox.Docker
	log    *zap.Logger
}

// New builds a Worker.
func New(cfg config.Config, st *store.Store, docker *sandbox.Docker, log *zap.Logger) *Worker {
	return &Worker{cfg: cfg, store: st, docker: docker, log: log}
}

// Run polls until ctx is cancelled. In-flight executions finish because they
// use their own timeout contexts.
func (w *Worker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		sub, err := w.store.Claim(ctx, w.cfg.Lease)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				if !sleep(ctx, w.cfg.PollInterval) {
					return
				}
				continue
			}
			if ctx.Err() != nil {
				return
			}
			w.log.Warn("claim failed", zap.String("error", err.Error()))
			if !sleep(ctx, 2*w.cfg.PollInterval) {
				return
			}
			continue
		}

		w.process(sub)
	}
}

// ReclaimExpired periodically returns expired leases to the queue.
func (w *Worker) ReclaimExpired(ctx context.Context) {
	n, err := w.store.ReclaimExpired(ctx)
	if err != nil {
		w.log.Warn("lease reclaim failed", zap.String("error", err.Error()))
		return
	}
	if n > 0 {
		w.log.Info("expired leases reclaimed", zap.Int64("count", n))
	}
}

func (w *Worker) process(sub store.Submission) {
	started := time.Now()
	log := w.log.With(
		zap.String("submission_id", sub.ID),
		zap.String("attempt_id", sub.AttemptID),
		zap.String("kind", sub.Kind),
		zap.String("language", sub.CodeLanguage),
		zap.Int("attempt", sub.AttemptCount),
	)

	snapCtx, snapCancel := context.WithTimeout(context.Background(), 10*time.Second)
	snap, err := w.store.LoadSnapshot(snapCtx, sub.AttemptID, sub.QuestionID)
	snapCancel()
	if err != nil {
		w.retry(sub, "snapshot unavailable", log)
		return
	}

	language, ok := sandbox.ParseLanguage(snap.CodeLanguage)
	if !ok {
		language, ok = sandbox.ParseLanguage(sub.CodeLanguage)
	}
	if !ok {
		w.retry(sub, "unsupported language", log)
		return
	}

	tests := testsForKind(snap.TestCases, sub.Kind)
	if len(tests) == 0 {
		w.retry(sub, "no test cases for submission kind", log)
		return
	}
	if len(tests) > 20 {
		w.retry(sub, "snapshot has more than 20 test cases", log)
		return
	}

	results, passed, buildFailed, ok := w.execute(sub, language, tests, log)
	if !ok {
		return
	}

	if buildFailed {
		// A compilation failure is a completed evaluation, not an
		// infrastructure error: every test carries COMPILATION_ERROR.
		passed = 0
	}

	payload, err := json.Marshal(results)
	if err != nil {
		w.retry(sub, "encode results", log)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.store.Complete(ctx, sub.ID, passed, len(tests), payload); err != nil {
		log.Warn("store result failed", zap.String("error", err.Error()))
		return
	}

	status := "COMPLETED"
	if buildFailed {
		status = "COMPILATION_ERROR"
	}
	log.Info("submission finished",
		zap.String("status", status),
		zap.Int("passed", passed),
		zap.Int("total", len(tests)),
		zap.Int64("duration_ms", time.Since(started).Milliseconds()),
	)
}

// TestResult is one element of code_submissions.results.
type TestResult struct {
	Position        int    `json:"position"`
	IsHidden        bool   `json:"is_hidden"`
	Verdict         string `json:"verdict"`
	StdoutPreview   string `json:"stdout_preview"`
	StderrPreview   string `json:"stderr_preview"`
	DurationMS      int64  `json:"duration_ms"`
	OutputTruncated bool   `json:"output_truncated"`
}

// execute runs every test. It returns buildFailed=true when compilation failed,
// in which case results already contain COMPILATION_ERROR for each test. An
// infrastructure failure returns nil results and requeues the submission.
func (w *Worker) execute(sub store.Submission, language sandbox.Language, tests []store.TestCase, log *zap.Logger) ([]TestResult, int, bool, bool) {
	switch language {
	case sandbox.Go, sandbox.Java:
		return w.executeCompiled(sub, language, tests, log)
	default:
		return w.executeInterpreted(sub, language, tests, log)
	}
}

func (w *Worker) executeCompiled(sub store.Submission, language sandbox.Language, tests []store.TestCase, log *zap.Logger) ([]TestResult, int, bool, bool) {
	if !w.ensureImage(sub, language, log) {
		return nil, 0, false, false
	}
	outVolume := volumeName("out", sub.ID, sub.AttemptCount)
	w.removeVolume(outVolume)
	if err := w.createVolume(outVolume); err != nil {
		w.retry(sub, "create artifact volume", log)
		return nil, 0, false, false
	}
	defer w.removeVolume(outVolume)

	buildName := containerName("build", sub.ID, sub.AttemptCount, 0)
	w.removeContainer(buildName)
	w.renewLease(sub)
	buildStart := time.Now()
	build := w.docker.Exec(
		w.docker.BuildArgs(sandbox.BuildSpec{
			Language:       language,
			Name:           buildName,
			ArtifactVolume: outVolume,
		}),
		[]byte(sub.SourceCode),
		config.BuildTimeout,
	)
	buildDuration := time.Since(buildStart).Milliseconds()

	if build.Err != nil && build.ExitCode == -1 {
		w.retry(sub, "build container could not start", log)
		return nil, 0, false, false
	}
	if build.ExitCode != 0 || build.TimedOut {
		// A docker CLI failure (125) happens before the compiler runs. Treat
		// it as infrastructure, not as a candidate compilation error.
		if build.ExitCode == 125 && !build.TimedOut {
			w.retry(sub, "build container failed to start", log)
			return nil, 0, false, false
		}
		preview := sandbox.Preview(build.Stderr, config.PreviewLimit)
		results := make([]TestResult, 0, len(tests))
		for _, tc := range tests {
			results = append(results, TestResult{
				Position:        tc.Position,
				IsHidden:        tc.IsHidden,
				Verdict:         string(verdict.CompilationError),
				StderrPreview:   preview,
				DurationMS:      buildDuration,
				OutputTruncated: build.StderrTruncated,
			})
		}
		return results, 0, true, true
	}

	results := make([]TestResult, 0, len(tests))
	passed := 0
	for _, tc := range tests {
		w.renewLease(sub)
		name := containerName("run", sub.ID, sub.AttemptCount, tc.Position)
		w.removeContainer(name)

		start := time.Now()
		res := w.docker.Exec(
			w.docker.RunArgs(sandbox.RunSpec{
				Language:       language,
				Name:           name,
				ArtifactVolume: outVolume,
			}),
			[]byte(tc.Input),
			config.TestTimeout,
		)
		duration := time.Since(start).Milliseconds()

		oom, ran := w.inspectOOM(name)
		w.removeContainer(name)

		if !ran {
			w.retry(sub, "test container could not start", log)
			return nil, 0, false, false
		}

		item := verdict.Evaluate(verdict.Outcome{
			ExitCode:        res.ExitCode,
			TimedOut:        res.TimedOut,
			OOMKilled:       oom,
			Stdout:          res.Stdout,
			StdoutTruncated: res.StdoutTruncated,
		}, tc.ExpectedOutput)
		if item == verdict.Passed {
			passed++
		}
		results = append(results, TestResult{
			Position:        tc.Position,
			IsHidden:        tc.IsHidden,
			Verdict:         string(item),
			StdoutPreview:   sandbox.Preview(res.Stdout, config.PreviewLimit),
			StderrPreview:   sandbox.Preview(res.Stderr, config.PreviewLimit),
			DurationMS:      duration,
			OutputTruncated: res.StdoutTruncated || res.StderrTruncated,
		})
	}
	return results, passed, false, true
}

func (w *Worker) executeInterpreted(sub store.Submission, language sandbox.Language, tests []store.TestCase, log *zap.Logger) ([]TestResult, int, bool, bool) {
	if !w.ensureImage(sub, language, log) {
		return nil, 0, false, false
	}
	srcVolume := volumeName("src", sub.ID, sub.AttemptCount)
	w.removeVolume(srcVolume)
	if err := w.createVolume(srcVolume); err != nil {
		w.retry(sub, "create source volume", log)
		return nil, 0, false, false
	}
	defer w.removeVolume(srcVolume)

	w.renewLease(sub)
	writeName := containerName("write", sub.ID, sub.AttemptCount, 0)
	w.removeContainer(writeName)
	write := w.docker.Exec(
		w.docker.SourceArgs(sandbox.SourceSpec{
			Language:     language,
			Name:         writeName,
			SourceVolume: srcVolume,
		}),
		[]byte(sub.SourceCode),
		config.BuildTimeout,
	)
	if write.TimedOut || write.ExitCode != 0 || write.Err != nil {
		w.retry(sub, "source writer failed", log)
		return nil, 0, false, false
	}

	results := make([]TestResult, 0, len(tests))
	passed := 0
	for _, tc := range tests {
		w.renewLease(sub)
		name := containerName("run", sub.ID, sub.AttemptCount, tc.Position)
		w.removeContainer(name)

		start := time.Now()
		res := w.docker.Exec(
			w.docker.RunArgs(sandbox.RunSpec{
				Language:     language,
				Name:         name,
				SourceVolume: srcVolume,
			}),
			[]byte(tc.Input),
			config.TestTimeout,
		)
		duration := time.Since(start).Milliseconds()

		oom, ran := w.inspectOOM(name)
		w.removeContainer(name)

		if !ran {
			w.retry(sub, "test container could not start", log)
			return nil, 0, false, false
		}

		item := verdict.Evaluate(verdict.Outcome{
			ExitCode:        res.ExitCode,
			TimedOut:        res.TimedOut,
			OOMKilled:       oom,
			Stdout:          res.Stdout,
			StdoutTruncated: res.StdoutTruncated,
		}, tc.ExpectedOutput)
		if item == verdict.Passed {
			passed++
		}
		results = append(results, TestResult{
			Position:        tc.Position,
			IsHidden:        tc.IsHidden,
			Verdict:         string(item),
			StdoutPreview:   sandbox.Preview(res.Stdout, config.PreviewLimit),
			StderrPreview:   sandbox.Preview(res.Stderr, config.PreviewLimit),
			DurationMS:      duration,
			OutputTruncated: res.StdoutTruncated || res.StderrTruncated,
		})
	}
	return results, passed, false, true
}

// ensureImage checks the local dind image store and pulls only when the pinned
// runtime/build image is missing. The pull gets its own generous timeout.
func (w *Worker) ensureImage(sub store.Submission, language sandbox.Language, log *zap.Logger) bool {
	image, ok := sandbox.Image(language)
	if !ok {
		w.retry(sub, "runtime image unknown", log)
		return false
	}
	inspect := w.docker.Exec(w.docker.ImageInspectArgs(image), nil, 15*time.Second)
	if inspect.ExitCode == 0 {
		return true
	}
	w.renewLease(sub)
	pull := w.docker.Exec(w.docker.ImagePullArgs(image), nil, 2*time.Minute)
	if pull.ExitCode != 0 || pull.Err != nil {
		w.retry(sub, "runtime image pull failed", log)
		return false
	}
	return true
}

func (w *Worker) inspectOOM(name string) (oom bool, ran bool) {
	res := w.docker.Exec(w.docker.OOMInspectArgs(name), nil, 10*time.Second)
	if res.ExitCode != 0 || res.Err != nil {
		return false, false
	}
	return strings.TrimSpace(string(res.Stdout)) == "true", true
}

func (w *Worker) renewLease(sub store.Submission) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = w.store.RenewLease(ctx, sub.ID, w.cfg.Lease)
}

func (w *Worker) createVolume(name string) error {
	res := w.docker.Exec(w.docker.VolumeCreateArgs(name), nil, 15*time.Second)
	if res.ExitCode != 0 || res.Err != nil {
		return errors.New("volume create failed")
	}
	return nil
}

func (w *Worker) removeVolume(name string) {
	_ = w.docker.Exec(w.docker.VolumeRemoveArgs(name), nil, 15*time.Second)
}

func (w *Worker) removeContainer(name string) {
	_ = w.docker.Exec(w.docker.RemoveContainerArgs(name), nil, 15*time.Second)
}

func (w *Worker) retry(sub store.Submission, reason string, log *zap.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := w.store.Retry(ctx, sub.ID, reason); err != nil {
		log.Warn("retry update failed", zap.String("reason", reason), zap.String("error", err.Error()))
		return
	}
	log.Warn("submission requeued", zap.String("reason", reason))
}

func testsForKind(all []store.TestCase, kind string) []store.TestCase {
	if kind != "RUN" {
		return all
	}
	visible := make([]store.TestCase, 0, len(all))
	for _, tc := range all {
		if !tc.IsHidden {
			visible = append(visible, tc)
		}
	}
	return visible
}

func volumeName(kind, submissionID string, attempt int) string {
	return "cap-runner-" + kind + "-" + shortID(submissionID) + "-" + strconv.Itoa(attempt)
}

func containerName(kind, submissionID string, attempt, position int) string {
	return "cap-runner-" + kind + "-" + shortID(submissionID) + "-" +
		strconv.Itoa(attempt) + "-" + strconv.Itoa(position)
}

func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) > 12 {
		return id[:12]
	}
	if id == "" {
		return "unknown"
	}
	return id
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
