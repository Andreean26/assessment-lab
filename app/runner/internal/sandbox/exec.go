package sandbox

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

// OutputLimit is the stdout/stderr capture cap per stream.
const OutputLimit = 64 * 1024

// ExecResult is a completed docker CLI invocation.
type ExecResult struct {
	ExitCode        int
	TimedOut        bool
	Stdout          []byte
	StdoutTruncated bool
	Stderr          []byte
	StderrTruncated bool
	Err             error
}

// Exec runs the docker CLI with a hard wall-clock timeout. stdout and stderr
// are each capped at OutputLimit bytes. The returned Err is non-nil only for
// failures to start or non-exit failures; a non-zero container exit is reported
// through ExitCode.
func (d *Docker) Exec(args []string, stdin []byte, timeout time.Duration) ExecResult {
	stdout := NewCappedBuffer(OutputLimit)
	stderr := NewCappedBuffer(OutputLimit)

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, d.Binary, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second

	err := cmd.Run()

	result := ExecResult{
		Stdout:          append([]byte(nil), stdout.Bytes()...),
		StdoutTruncated: stdout.Truncated(),
		Stderr:          append([]byte(nil), stderr.Bytes()...),
		StderrTruncated: stderr.Truncated(),
	}

	if ctx.Err() == context.DeadlineExceeded {
		result.TimedOut = true
	}

	switch {
	case err == nil:
		result.ExitCode = 0
	default:
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
			result.Err = err
		}
	}
	return result
}
