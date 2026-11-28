package infrastructure

import (
	"crypto/tls"
	"net/http"
	"testing"
)

func TestSafeHttpTransportUsesExplicitHTTP11ALPN(t *testing.T) {
	transport := NewSafeHttpTransport()
	if transport.ForceAttemptHTTP2 {
		t.Fatalf("expected HTTP/2 to be disabled")
	}
	if transport.TLSClientConfig == nil {
		t.Fatalf("expected TLS client config")
	}
	if transport.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unexpected minimum TLS version: %d", transport.TLSClientConfig.MinVersion)
	}
	if len(transport.TLSClientConfig.NextProtos) != 1 || transport.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Fatalf("unexpected ALPN protocols: %v", transport.TLSClientConfig.NextProtos)
	}
}

func TestSafeRedirectPolicyRejectsPrivateAndUnsupportedPort(t *testing.T) {
	policy := NewSafeRedirectPolicy()
	if err := policy(&http.Request{URL: mustParseURL("https://127.0.0.1/")}, nil); err == nil {
		t.Fatalf("expected private redirect to be rejected")
	}
	if err := policy(&http.Request{URL: mustParseURL("https://example.com:8080/")}, nil); err == nil {
		t.Fatalf("expected unsupported port redirect to be rejected")
	}
	if err := policy(&http.Request{URL: mustParseURL("https://user:pass@example.com/")}, nil); err == nil {
		t.Fatalf("expected userinfo redirect to be rejected")
	}
	if err := policy(&http.Request{URL: mustParseURL("https://example.com/")}, nil); err != nil {
		t.Fatalf("expected valid redirect to be accepted: %v", err)
	}
}
