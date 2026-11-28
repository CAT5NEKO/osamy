package infrastructure

import (
	"net/http"
	"strconv"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type RateLimitAwareTransport struct {
	transport   http.RoundTripper
	onRateLimit func(host string, cooldown time.Duration)
}

func NewRateLimitAwareTransport(transport http.RoundTripper, onRateLimit func(host string, cooldown time.Duration)) *RateLimitAwareTransport {
	return &RateLimitAwareTransport{
		transport:   transport,
		onRateLimit: onRateLimit,
	}
}

func (t *RateLimitAwareTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := t.transport.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if (response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusServiceUnavailable) && t.onRateLimit != nil {
		host := domain.RegistrableDomain(request.URL.Hostname())
		if host == "" {
			host = request.URL.Host
		}
		t.onRateLimit(host, parseRetryAfter(response.Header.Get("Retry-After")))
	}
	return response, nil
}

func parseRetryAfter(value string) time.Duration {
	if value == "" {
		return 0
	}
	if seconds, parseError := strconv.Atoi(value); parseError == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if retryTime, parseError := http.ParseTime(value); parseError == nil {
		if duration := time.Until(retryTime); duration > 0 {
			return duration
		}
	}
	return 0
}
