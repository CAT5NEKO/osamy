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
	mutex                sync.Mutex
	stopChannel          chan struct{}
	stopOnce             sync.Once
}

func NewRateLimiter(maxRequestsPerWindow int, windowDuration time.Duration) *RateLimiter {
	return NewRateLimiterWithLimit(maxRequestsPerWindow, windowDuration, DefaultRateLimiterMaxEntries)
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
		clientIp := extractClientIp(request)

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

func extractClientIp(request *http.Request) string {
	forwarded := request.Header.Get("X-Forwarded-For")
	if forwarded != "" {
		firstForwarded := strings.TrimSpace(strings.Split(forwarded, ",")[0])
		if net.ParseIP(firstForwarded) != nil {
			return firstForwarded
		}
	}

	realIp := strings.TrimSpace(request.Header.Get("X-Real-IP"))
	if net.ParseIP(realIp) != nil {
		return realIp
	}

	host, _, splitError := net.SplitHostPort(request.RemoteAddr)
	if splitError != nil {
		return request.RemoteAddr
	}
	return host
}
