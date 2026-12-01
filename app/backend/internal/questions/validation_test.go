package questions

import (
	"testing"

	"assessmentlab/internal/platform/problem"
)

func int16ptr(v int16) *int16 { return &v }

func TestValidateOptions(t *testing.T) {
	opt := func(pos int, correct bool) OptionInput {
		return OptionInput{Position: pos, Body: "option", IsCorrect: correct}
	}
	cases := []struct {
		name string
		typ  string
		opts []OptionInput
		code problem.Code
	}{
		{"essay without options", TypeEssay, nil, ""},
		{"essay with options", TypeEssay, []OptionInput{opt(1, true)}, problem.CodeQuestionEssayOptions},
		{"mcq one option", TypeMultipleChoice, []OptionInput{opt(1, true)}, problem.CodeQuestionInvalidOptions},
		{"mcq seven options", TypeMultipleChoice, []OptionInput{opt(1, true), opt(2, false), opt(3, false), opt(4, false), opt(5, false), opt(6, false), opt(7, false)}, problem.CodeQuestionInvalidOptions},
		{"mcq duplicate position", TypeMultipleChoice, []OptionInput{opt(1, true), opt(1, false)}, problem.CodeQuestionInvalidOptions},
		{"mcq zero correct", TypeMultipleChoice, []OptionInput{opt(1, false), opt(2, false)}, problem.CodeQuestionCorrectAnswer},
		{"mcq two correct", TypeMultipleChoice, []OptionInput{opt(1, true), opt(2, true)}, problem.CodeQuestionCorrectAnswer},
		{"mcq valid", TypeMultipleChoice, []OptionInput{opt(1, false), opt(2, true), opt(3, false), opt(4, false)}, ""},
		{"coding without options", TypeCoding, nil, ""},
		{"coding with options", TypeCoding, []OptionInput{opt(1, true)}, problem.CodeQuestionInvalidOptions},
		{"weighted needs weights", TypeWeightedChoice, []OptionInput{opt(1, false), opt(2, false)}, problem.CodeQuestionWeightsInvalid},
		{"weighted valid", TypeWeightedChoice, []OptionInput{{Position: 1, Body: "a", Weight: int16ptr(100)}, {Position: 2, Body: "b", Weight: int16ptr(25)}}, ""},
		{"unknown type", "UNKNOWN", nil, problem.CodeValidationFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			perr := ValidateOptions(tc.typ, tc.opts)
			if tc.code == "" {
				if perr != nil {
					t.Fatalf("expected nil, got %s", perr.Code)
				}
				return
			}
			if perr == nil {
				t.Fatalf("expected %s, got nil", tc.code)
			}
			if perr.Code != tc.code {
				t.Fatalf("got %s, want %s", perr.Code, tc.code)
			}
		})
	}
}
