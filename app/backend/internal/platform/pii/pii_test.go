package pii

import "testing"

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"andi.contoh@example.com": "a***h@example.com",
		"ab@example.com":          "a*@example.com",
		"a@example.com":           "*@example.com",
		"no-at-sign":              "***",
		"":                        "",
	}
	for in, want := range cases {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskPhone(t *testing.T) {
	cases := map[string]string{
		"+6281200000006": "+6281******06",
		"+6281299999999": "+6281******99",
		"+628123":        "***",
		"":               "",
	}
	for in, want := range cases {
		if got := MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMaskName(t *testing.T) {
	if got := MaskName("Maya Contoh"); got != "M*** C***" {
		t.Fatalf("MaskName = %q", got)
	}
	if got := MaskName("  "); got != "" {
		t.Fatalf("MaskName blank = %q", got)
	}
}
