package domain

import "testing"

func TestCanonicalizeUrl(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{input: "HTTPS://Example.COM:443/Path?b=2&a=1#fragment", expect: "https://example.com/Path?a=1&b=2"},
		{input: "http://example.com:80/", expect: "http://example.com/"},
		{input: "https://example.com/path?utm_source=x&id=1&fbclid=y", expect: "https://example.com/path?id=1"},
		{input: "  https://example.com/path  ", expect: "https://example.com/path"},
		{input: "not a url", expect: "not a url"},
	}

	for _, testCase := range cases {
		if got := CanonicalizeUrl(testCase.input); got != testCase.expect {
			t.Fatalf("CanonicalizeUrl(%q): got %q want %q", testCase.input, got, testCase.expect)
		}
	}
}
