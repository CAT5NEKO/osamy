package domain

import (
	"net"
	"strings"
	"testing"
)

func TestIsAllowedTargetPort(t *testing.T) {
	cases := map[string]bool{
		"":     true,
		"80":   true,
		"443":  true,
		"8080": false,
		"6379": false,
		"0":    false,
	}
	for port, expected := range cases {
		if got := IsAllowedTargetPort(port); got != expected {
			t.Fatalf("IsAllowedTargetPort(%q): got %t want %t", port, got, expected)
		}
	}
}

func TestValidateTargetUrl(t *testing.T) {
	valid := []string{
		"https://example.com/path",
		"http://example.com:80/path",
		"https://example.com:443/path",
	}
	for _, targetUrl := range valid {
		if err := ValidateTargetUrl(targetUrl); err != nil {
			t.Fatalf("expected %s to be valid: %v", targetUrl, err)
		}
	}

	invalid := []string{
		"https://example.com:8080/path",
		"ftp://example.com/",
		"https://user:pass@example.com/",
		"https://127.0.0.1/",
		"https://[::1]/",
		"https://localhost/",
		"https://example.com/\nnext",
		"https://example.com/%0d%0aInjected",
		"https://example.com/%00truncate",
		"https://" + strings.Repeat("a", MaxUrlLength) + ".com/",
	}
	for _, targetUrl := range invalid {
		if err := ValidateTargetUrl(targetUrl); err == nil {
			t.Fatalf("expected %s to be invalid", targetUrl)
		}
	}
}

func TestIsPrivateIp(t *testing.T) {
	privateAddresses := []string{
		"10.0.0.1",
		"172.16.0.1",
		"192.168.0.1",
		"127.0.0.1",
		"169.254.1.1",
		"100.64.0.1",
		"0.0.0.0",
		"192.0.2.1",
		"198.18.0.1",
		"198.51.100.1",
		"203.0.113.1",
		"224.0.0.1",
		"240.0.0.1",
		"::1",
		"::",
		"fc00::1",
		"fe80::1",
		"ff02::1",
		"64:ff9b::7f00:1",
		"64:ff9b:1::1",
		"100::1",
		"2001::1",
		"2001:2::1",
		"2001:10::1",
		"2001:20::1",
		"2001:db8::1",
		"2002:7f00:1::",
		"3fff::1",
	}
	for _, address := range privateAddresses {
		if !IsPrivateIp(net.ParseIP(address)) {
			t.Fatalf("expected %s to be private", address)
		}
	}

	publicAddresses := []string{
		"8.8.8.8",
		"1.1.1.1",
		"2606:4700:4700::1111",
		"2001:4860:4860::8888",
	}
	for _, address := range publicAddresses {
		if IsPrivateIp(net.ParseIP(address)) {
			t.Fatalf("expected %s to be public", address)
		}
	}
}

func TestIsPrivateHostname(t *testing.T) {
	privateHosts := []string{
		"localhost",
		"localhost.",
		"foo.local",
		"service.internal",
		"printer.home.arpa",
		"127.0.0.1",
		"::1",
	}
	for _, hostname := range privateHosts {
		if !IsPrivateHostname(hostname) {
			t.Fatalf("expected %s to be private", hostname)
		}
	}

	if IsPrivateHostname("example.com") {
		t.Fatalf("expected example.com to be public")
	}
}
