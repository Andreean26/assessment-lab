package examrules

import "testing"

func TestVersionHashIsCanonical(t *testing.T) {
	d := intPtr(30)
	a := VersionHash("STANDARD", int16Ptr(3), "FLAG_ONLY", []Section{{Position: 1, DurationMinutes: d}})
	b := VersionHash("STANDARD", int16Ptr(3), "FLAG_ONLY", []Section{{Position: 1, DurationMinutes: d}})
	if a != b || len(a) != 64 {
		t.Fatalf("hash is not stable: %q %q", a, b)
	}
	if a == VersionHash("STRICT", int16Ptr(3), "FLAG_ONLY", []Section{{Position: 1, DurationMinutes: d}}) {
		t.Fatal("level must change the hash")
	}
	if a == VersionHash("STANDARD", int16Ptr(4), "FLAG_ONLY", []Section{{Position: 1, DurationMinutes: d}}) {
		t.Fatal("threshold must change the hash")
	}
}

func TestRulesText(t *testing.T) {
	text := Text("STANDARD", int16Ptr(3), "FLAG_ONLY")
	if !contains(text, "Setelah 3 pelanggaran") || !contains(text, "ditinjau HR") {
		t.Fatalf("unexpected text: %s", text)
	}
	auto := Text("STRICT", int16Ptr(5), "AUTO_SUBMIT")
	if !contains(auto, "dikirim otomatis") {
		t.Fatalf("unexpected auto text: %s", auto)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func intPtr(v int) *int       { return &v }
func int16Ptr(v int16) *int16 { return &v }
