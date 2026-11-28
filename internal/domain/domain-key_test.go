package domain

import "testing"

func TestRegistrableDomain(t *testing.T) {
	cases := map[string]string{
		"www.example.com":   "example.com",
		"a.b.example.co.jp": "example.co.jp",
		"user1.github.io":   "user1.github.io",
		"user2.github.io":   "user2.github.io",
		"www.youtube.com":   "youtube.com",
		"music.youtube.com": "youtube.com",
		"127.0.0.1":         "127.0.0.1",
		"::1":               "::1",
		"localhost":         "localhost",
		"Example.COM.":      "example.com",
	}
	for hostname, expected := range cases {
		if got := RegistrableDomain(hostname); got != expected {
			t.Fatalf("RegistrableDomain(%q): got %q want %q", hostname, got, expected)
		}
	}
}
