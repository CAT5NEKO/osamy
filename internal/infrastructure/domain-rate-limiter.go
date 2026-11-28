package infrastructure

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"
)

const (
	DefaultPerDomainMaxConcurrency = 5
	DefaultDomainCooldownDuration  = 30 * time.Second
	DefaultDomainMaxEntries        = 10000
	domainLimiterCleanupInterval   = 1 * time.Minute
)

type DomainRateLimiter struct {
	mutex            sync.Mutex
	domains          map[string]*domainState
	maxPerDomain     int
	cooldownDuration time.Duration
	maxDomains       int
	stopChannel      chan struct{}
	stopOnce         sync.Once
}

type domainState struct {
	sem           chan struct{}
	cooldownUntil time.Time
	refCount      int
}

func NewDomainRateLimiter(maxPerDomain int, cooldownDuration time.Duration) *DomainRateLimiter {
	return NewDomainRateLimiterWithLimit(maxPerDomain, cooldownDuration, DefaultDomainMaxEntries)
}

func NewDomainRateLimiterWithLimit(maxPerDomain int, cooldownDuration time.Duration, maxDomains int) *DomainRateLimiter {
	if maxPerDomain <= 0 {
		maxPerDomain = DefaultPerDomainMaxConcurrency
	}
	if cooldownDuration <= 0 {
		cooldownDuration = DefaultDomainCooldownDuration
	}
	if maxDomains <= 0 {
		maxDomains = DefaultDomainMaxEntries
	}
	limiter := &DomainRateLimiter{
		domains:          make(map[string]*domainState),
		maxPerDomain:     maxPerDomain,
		cooldownDuration: cooldownDuration,
		maxDomains:       maxDomains,
		stopChannel:      make(chan struct{}),
	}
	go limiter.cleanupLoop()
	return limiter
}

func (l *DomainRateLimiter) Stop() {
	l.stopOnce.Do(func() {
		close(l.stopChannel)
	})
}

func ExtractHost(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse url: %w", err)
	}
	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("url has no host")
	}
	return host, nil
}

func (l *DomainRateLimiter) Acquire(ctx context.Context, host string) error {
	l.mutex.Lock()
	state, exists := l.domains[host]
	if !exists {
		if len(l.domains) >= l.maxDomains {
			l.removeIdleLocked(time.Now())
			if len(l.domains) >= l.maxDomains {
				l.mutex.Unlock()
				return fmt.Errorf("too many tracked domains")
			}
		}
		state = &domainState{
			sem: make(chan struct{}, l.maxPerDomain),
		}
		l.domains[host] = state
	}
	if time.Now().Before(state.cooldownUntil) {
		remaining := time.Until(state.cooldownUntil).Round(time.Second)
		l.mutex.Unlock()
		return fmt.Errorf("domain %s is rate limited (cooldown %s remaining)", host, remaining)
	}
	state.refCount++
	l.mutex.Unlock()

	select {
	case state.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		l.mutex.Lock()
		state.refCount--
		l.mutex.Unlock()
		return ctx.Err()
	}
}

func (l *DomainRateLimiter) Release(host string) {
	l.mutex.Lock()
	state, exists := l.domains[host]
	if !exists || state.refCount <= 0 {
		l.mutex.Unlock()
		return
	}
	state.refCount--
	l.mutex.Unlock()
	<-state.sem
}

func (l *DomainRateLimiter) ReportRateLimited(host string, cooldown time.Duration) {
	if cooldown <= 0 {
		cooldown = l.cooldownDuration
	}

	l.mutex.Lock()
	state, exists := l.domains[host]
	if !exists {
		if len(l.domains) >= l.maxDomains {
			l.removeIdleLocked(time.Now())
			if len(l.domains) >= l.maxDomains {
				l.mutex.Unlock()
				return
			}
		}
		state = &domainState{
			sem: make(chan struct{}, l.maxPerDomain),
		}
		l.domains[host] = state
	}
	state.cooldownUntil = time.Now().Add(cooldown)
	l.mutex.Unlock()
}

func (l *DomainRateLimiter) cleanupLoop() {
	ticker := time.NewTicker(domainLimiterCleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			l.mutex.Lock()
			l.removeIdleLocked(time.Now())
			l.mutex.Unlock()
		case <-l.stopChannel:
			return
		}
	}
}

func (l *DomainRateLimiter) removeIdleLocked(now time.Time) {
	for host, state := range l.domains {
		if state.refCount == 0 && now.After(state.cooldownUntil) {
			delete(l.domains, host)
		}
	}
}
