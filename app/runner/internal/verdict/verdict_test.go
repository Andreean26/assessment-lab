package verdict

import "testing"

func TestEvaluate(t *testing.T) {
	tests := []struct {
		name     string
		outcome  Outcome
		expected string
		want     Verdict
	}{
		{
			name:     "passing output",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("5\n")},
			expected: "5\n",
			want:     Passed,
		},
		{
			name:     "trailing newline is ignored",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("5")},
			expected: "5\n",
			want:     Passed,
		},
		{
			name:     "crlf is normalized",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("a\r\nb\r\n")},
			expected: "a\nb\n",
			want:     Passed,
		},
		{
			name:     "internal whitespace matters",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("5 ")},
			expected: "5",
			want:     WrongAnswer,
		},
		{
			name:     "wrong answer",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("6\n")},
			expected: "5\n",
			want:     WrongAnswer,
		},
		{
			name:     "timeout wins over exit code",
			outcome:  Outcome{ExitCode: 137, TimedOut: true},
			expected: "",
			want:     TimeLimitExceeded,
		},
		{
			name:     "oom wins over runtime error",
			outcome:  Outcome{ExitCode: 137, OOMKilled: true},
			expected: "",
			want:     MemoryLimitExceeded,
		},
		{
			name:     "non zero exit",
			outcome:  Outcome{ExitCode: 1, Stdout: []byte("5\n")},
			expected: "5\n",
			want:     RuntimeError,
		},
		{
			name:     "oversized stdout",
			outcome:  Outcome{ExitCode: 0, Stdout: []byte("5\n"), StdoutTruncated: true},
			expected: "5\n",
			want:     WrongAnswer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Evaluate(tt.outcome, tt.expected); got != tt.want {
				t.Fatalf("Evaluate() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	if got := Normalize("a\r\nb\rc\n\n"); got != "a\nb\nc" {
		t.Fatalf("Normalize() = %q", got)
	}
}
