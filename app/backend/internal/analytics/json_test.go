package analytics

import (
	"encoding/json"
	"testing"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mustObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	return obj
}

func assertExactKeys(t *testing.T, obj map[string]any, want []string) {
	t.Helper()
	if len(obj) != len(want) {
		t.Fatalf("keys = %v, want %v", keysOf(obj), want)
	}
	for _, key := range want {
		if _, ok := obj[key]; !ok {
			t.Fatalf("missing key %q in %v", key, keysOf(obj))
		}
	}
}

func keysOf(obj map[string]any) []string {
	out := make([]string, 0, len(obj))
	for key := range obj {
		out = append(out, key)
	}
	return out
}
