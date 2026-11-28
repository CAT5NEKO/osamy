package infrastructure

import "testing"

func TestNormalizePprofAddress(t *testing.T) {
	cases := map[string]string{
		"":               "",
		":6060":          "127.0.0.1:6060",
		"127.0.0.1:6060": "127.0.0.1:6060",
		"0.0.0.0:6060":   "0.0.0.0:6060",
		"localhost:6060": "localhost:6060",
	}
	for input, expected := range cases {
		got, err := normalizePprofAddress(input)
		if err != nil {
			t.Fatalf("normalizePprofAddress(%q) failed: %v", input, err)
		}
		if got != expected {
			t.Fatalf("normalizePprofAddress(%q): got %q want %q", input, got, expected)
		}
	}
	if _, err := normalizePprofAddress("invalid"); err == nil {
		t.Fatalf("expected invalid address to fail")
	}
}
