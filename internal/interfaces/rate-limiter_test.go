package interfaces

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractClientIpFromTrustedForwardedFor(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(10, time.Minute, 10, []string{"10.0.0.0/8"})
	defer limiter.Stop()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	if got := limiter.clientIp(request); got != "1.2.3.4" {
		t.Fatalf("unexpected client ip: %s", got)
	}
}

func TestExtractClientIpIgnoresForwardedForFromUntrustedProxy(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(10, time.Minute, 10, []string{"10.0.0.0/8"})
	defer limiter.Stop()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "8.8.8.8:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4")
	request.Header.Set("CF-Connecting-IP", "5.6.7.8")
	if got := limiter.clientIp(request); got != "8.8.8.8" {
		t.Fatalf("unexpected client ip: %s", got)
	}
}

func TestExtractClientIpPrefersCloudflareHeader(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(10, time.Minute, 10, []string{"10.0.0.0/8"})
	defer limiter.Stop()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4")
	request.Header.Set("CF-Connecting-IP", "5.6.7.8")
	if got := limiter.clientIp(request); got != "5.6.7.8" {
		t.Fatalf("unexpected client ip: %s", got)
	}
}

func TestExtractClientIpIgnoresInvalidForwardedFor(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(10, time.Minute, 10, []string{"10.0.0.0/8"})
	defer limiter.Stop()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	request.Header.Set("X-Forwarded-For", "not-an-ip")
	request.Header.Set("X-Real-IP", "9.9.9.9")
	if got := limiter.clientIp(request); got != "9.9.9.9" {
		t.Fatalf("unexpected client ip: %s", got)
	}
}

func TestExtractClientIpFallsBackToRemoteAddr(t *testing.T) {
	limiter := NewRateLimiterWithTrustedProxies(10, time.Minute, 10, nil)
	defer limiter.Stop()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.1:1234"
	if got := limiter.clientIp(request); got != "10.0.0.1" {
		t.Fatalf("unexpected client ip: %s", got)
	}
}

func TestRateLimiterMiddlewareReturnsTooManyRequests(t *testing.T) {
	limiter := NewRateLimiterWithLimit(1, time.Minute, 10)
	defer limiter.Stop()

	handler := limiter.Middleware(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))

	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	firstRequest.RemoteAddr = "1.2.3.4:1234"
	handler.ServeHTTP(first, firstRequest)
	if first.Code != http.StatusOK {
		t.Fatalf("unexpected first status: %d", first.Code)
	}

	second := httptest.NewRecorder()
	secondRequest := httptest.NewRequest(http.MethodGet, "/", nil)
	secondRequest.RemoteAddr = "1.2.3.4:1234"
	handler.ServeHTTP(second, secondRequest)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected second status: %d", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header")
	}
}
