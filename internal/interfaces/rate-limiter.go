package interfaces

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const DefaultRateLimiterMaxEntries = 100000

type RateLimiterEntry struct {
	RequestCount int
	WindowStart  time.Time
}

type RateLimiter struct {
	maxRequestsPerWindow int
	windowDuration       time.Duration
	maxEntries           int
	entries              map[string]*RateLimiterEntry
	trustedProxies       []*net.IPNet
	mutex                sync.Mutex
	stopChannel          chan struct{}
	stopOnce             sync.Once
}

func NewRateLimiter(maxRequestsPerWindow int, windowDuration time.Duration) *RateLimiter {
	return NewRateLimiterWithLimit(maxRequestsPerWindow, windowDuration, DefaultRateLimiterMaxEntries)
}

func NewRateLimiterWithTrustedProxies(maxRequestsPerWindow int, windowDuration time.Duration, maxEntries int, trustedProxyCidrs []string) *RateLimiter {
	limiter := NewRateLimiterWithLimit(maxRequestsPerWindow, windowDuration, maxEntries)
	for _, cidr := range trustedProxyCidrs {
		trimmed := strings.TrimSpace(cidr)
		if trimmed == "" {
			continue
		}
		_, network, parseError := net.ParseCIDR(trimmed)
		if parseError != nil {
			continue
		}
		limiter.trustedProxies = append(limiter.trustedProxies, network)
	}
	return limiter
}

func NewRateLimiterWithLimit(maxRequestsPerWindow int, windowDuration time.Duration, maxEntries int) *RateLimiter {
	if maxRequestsPerWindow <= 0 {
		maxRequestsPerWindow = 1
	}
	if windowDuration <= 0 {
		windowDuration = time.Minute
	}
	if maxEntries <= 0 {
		maxEntries = DefaultRateLimiterMaxEntries
	}
	limiter := &RateLimiter{
		maxRequestsPerWindow: maxRequestsPerWindow,
		windowDuration:       windowDuration,
		maxEntries:           maxEntries,
		entries:              make(map[string]*RateLimiterEntry),
		stopChannel:          make(chan struct{}),
	}

	go limiter.cleanupExpiredEntries()

	return limiter
}

func (limiter *RateLimiter) Stop() {
	limiter.stopOnce.Do(func() {
		close(limiter.stopChannel)
	})
}

func (limiter *RateLimiter) IsAllowed(clientIdentifier string) bool {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	now := time.Now()
	entry, exists := limiter.entries[clientIdentifier]

	if !exists || now.Sub(entry.WindowStart) > limiter.windowDuration {
		if !exists && len(limiter.entries) >= limiter.maxEntries {
			limiter.removeExpiredLocked(now)
			if len(limiter.entries) >= limiter.maxEntries {
				return true
			}
		}
		limiter.entries[clientIdentifier] = &RateLimiterEntry{
			RequestCount: 1,
			WindowStart:  now,
		}
		return true
	}

	if entry.RequestCount >= limiter.maxRequestsPerWindow {
		return false
	}

	entry.RequestCount++
	return true
}

func (limiter *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		clientIp := limiter.clientIp(request)

		if !limiter.IsAllowed(clientIp) {
			writer.Header().Set("Retry-After", "60")
			http.Error(writer, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(writer, request)
	})
}

func (limiter *RateLimiter) cleanupExpiredEntries() {
	ticker := time.NewTicker(limiter.windowDuration)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			limiter.mutex.Lock()
			limiter.removeExpiredLocked(time.Now())
			limiter.mutex.Unlock()
		case <-limiter.stopChannel:
			return
		}
	}
}

func (limiter *RateLimiter) removeExpiredLocked(now time.Time) {
	for key, entry := range limiter.entries {
		if now.Sub(entry.WindowStart) > limiter.windowDuration {
			delete(limiter.entries, key)
		}
	}
}

func (limiter *RateLimiter) clientIp(request *http.Request) string {
	remoteIp := remoteAddress(request.RemoteAddr)
	if remoteIp != nil && limiter.isTrustedProxy(remoteIp) {
		if cloudflareIp := parseIp(request.Header.Get("CF-Connecting-IP")); cloudflareIp != nil {
			return cloudflareIp.String()
		}
		if forwardedIp := firstForwardedIp(request.Header.Get("X-Forwarded-For")); forwardedIp != "" {
			return forwardedIp
		}
		if realIp := parseIp(request.Header.Get("X-Real-IP")); realIp != nil {
			return realIp.String()
		}
	}

	if remoteIp != nil {
		return remoteIp.String()
	}
	return request.RemoteAddr
}

func (limiter *RateLimiter) isTrustedProxy(ipAddress net.IP) bool {
	for _, network := range limiter.trustedProxies {
		if network.Contains(ipAddress) {
			return true
		}
	}
	return false
}

func remoteAddress(remoteAddr string) net.IP {
	host, _, splitError := net.SplitHostPort(remoteAddr)
	if splitError != nil {
		return net.ParseIP(remoteAddr)
	}
	return net.ParseIP(host)
}

func parseIp(value string) net.IP {
	return net.ParseIP(strings.TrimSpace(value))
}

func firstForwardedIp(forwarded string) string {
	for _, part := range strings.Split(forwarded, ",") {
		ipAddress := parseIp(part)
		if ipAddress != nil {
			return ipAddress.String()
		}
	}
	return ""
}
