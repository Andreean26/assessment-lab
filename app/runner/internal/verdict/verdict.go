// Package verdict classifies one sandbox execution.
package verdict

import "strings"

// Verdict is the result of one test case.
type Verdict string

const (
	Passed              Verdict = "PASSED"
	WrongAnswer         Verdict = "WRONG_ANSWER"
	TimeLimitExceeded   Verdict = "TIME_LIMIT_EXCEEDED"
	MemoryLimitExceeded Verdict = "MEMORY_LIMIT_EXCEEDED"
	RuntimeError        Verdict = "RUNTIME_ERROR"
	CompilationError    Verdict = "COMPILATION_ERROR"
)

// Outcome is the observable result of one container run.
type Outcome struct {
	ExitCode        int
	TimedOut        bool
	OOMKilled       bool
	Stdout          []byte
	StdoutTruncated bool
}

// Evaluate classifies a completed execution. Precedence follows the
// specification: timeout, out-of-memory, non-zero exit, oversized output, then
// exact stdout comparison.
func Evaluate(o Outcome, expected string) Verdict {
	switch {
	case o.TimedOut:
		return TimeLimitExceeded
	case o.OOMKilled:
		return MemoryLimitExceeded
	case o.ExitCode != 0:
		return RuntimeError
	case o.StdoutTruncated:
		return WrongAnswer
	case Normalize(string(o.Stdout)) == Normalize(expected):
		return Passed
	default:
		return WrongAnswer
	}
}

// Normalize applies end-of-line normalization only: CRLF and lone CR become
// LF, and trailing LF characters are ignored. Leading and internal whitespace
// remain significant, so "5\n" and "5" are equal but "5 " and "5" are not.
func Normalize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimRight(s, "\n")
}
