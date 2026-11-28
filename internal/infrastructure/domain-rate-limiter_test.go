package infrastructure

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

func newTestDomainRateLimiter(maxPerDomain int, cooldown time.Duration) *DomainRateLimiter {
	return NewDomainRateLimiterWithLimit(maxPerDomain, cooldown, DefaultDomainMaxEntries, 0)
}

func TestDomainRateLimiterAcquireRelease(t *testing.T) {
	limiter := newTestDomainRateLimiter(2, time.Minute)
	defer limiter.Stop()

	host := "example.com"

	err := limiter.Acquire(context.Background(), host)
	if err != nil {
		t.Fatalf("expected Acquire to succeed: %v", err)
	}

	err = limiter.Acquire(context.Background(), host)
	if err != nil {
		t.Fatalf("expected second Acquire to succeed: %v", err)
	}

	limiter.Release(host)
	limiter.Release(host)
}

func TestDomainRateLimiterCooldown(t *testing.T) {
	limiter := newTestDomainRateLimiter(5, 100*time.Millisecond)
	defer limiter.Stop()

	host := "example.com"

	limiter.ReportRateLimited(host, 0)

	err := limiter.Acquire(context.Background(), host)
	if err == nil {
		t.Fatalf("expected Acquire to fail during cooldown")
	}
}

func TestDomainRateLimiterCooldownExpires(t *testing.T) {
	limiter := newTestDomainRateLimiter(5, 50*time.Millisecond)
	defer limiter.Stop()

	host := "example.com"

	limiter.ReportRateLimited(host, 0)

	time.Sleep(100 * time.Millisecond)

	err := limiter.Acquire(context.Background(), host)
	if err != nil {
		t.Fatalf("expected Acquire to succeed after cooldown: %v", err)
	}
	limiter.Release(host)
}

func TestDomainRateLimiterMultipleHosts(t *testing.T) {
	limiter := newTestDomainRateLimiter(2, time.Minute)
	defer limiter.Stop()

	err := limiter.Acquire(context.Background(), "host-a.com")
	if err != nil {
		t.Fatalf("expected Acquire to succeed: %v", err)
	}

	err = limiter.Acquire(context.Background(), "host-b.com")
	if err != nil {
		t.Fatalf("expected Acquire to succeed: %v", err)
	}

	limiter.Release("host-a.com")
	limiter.Release("host-b.com")
}

func TestDomainRateLimiterSelectiveCooldown(t *testing.T) {
	limiter := newTestDomainRateLimiter(5, time.Minute)
	defer limiter.Stop()

	limiter.ReportRateLimited("badhost.com", 0)

	err := limiter.Acquire(context.Background(), "badhost.com")
	if err == nil {
		t.Fatalf("expected Acquire to fail for badhost.com")
	}

	err = limiter.Acquire(context.Background(), "goodhost.com")
	if err != nil {
		t.Fatalf("expected Acquire to succeed for goodhost.com: %v", err)
	}
	limiter.Release("goodhost.com")
}

func TestDomainRateLimiterConcurrentLimit(t *testing.T) {
	limiter := newTestDomainRateLimiter(3, time.Minute)
	defer limiter.Stop()

	host := "example.com"

	for i := 0; i < 3; i++ {
		err := limiter.Acquire(context.Background(), host)
		if err != nil {
			t.Fatalf("expected Acquire %d to succeed: %v", i, err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := limiter.Acquire(ctx, host)
	if err == nil {
		t.Fatalf("expected Acquire to fail when at concurrency limit")
	}

	for i := 0; i < 3; i++ {
		limiter.Release(host)
	}
}

func TestDomainRateLimiterConcurrentAccess(t *testing.T) {
	limiter := newTestDomainRateLimiter(10, time.Minute)
	defer limiter.Stop()

	host := "example.com"
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := limiter.Acquire(context.Background(), host)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			time.Sleep(10 * time.Millisecond)
			limiter.Release(host)
		}()
	}

	wg.Wait()
}

func TestDomainRateLimiterExtraReleaseDoesNotBlock(t *testing.T) {
	limiter := newTestDomainRateLimiter(1, time.Minute)
	defer limiter.Stop()

	host := "example.com"
	if acquireError := limiter.Acquire(context.Background(), host); acquireError != nil {
		t.Fatalf("acquire failed: %v", acquireError)
	}
	limiter.Release(host)
	limiter.Release(host)

	done := make(chan struct{})
	go func() {
		limiter.Release(host)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("extra release blocked")
	}
}

func TestDomainRateLimiterSpacesRequests(t *testing.T) {
	limiter := NewDomainRateLimiterWithLimit(5, time.Minute, 10, 50*time.Millisecond)
	defer limiter.Stop()

	host := "example.com"
	start := time.Now()
	if acquireError := limiter.Acquire(context.Background(), host); acquireError != nil {
		t.Fatalf("first acquire failed: %v", acquireError)
	}
	limiter.Release(host)
	if acquireError := limiter.Acquire(context.Background(), host); acquireError != nil {
		t.Fatalf("second acquire failed: %v", acquireError)
	}
	limiter.Release(host)

	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Fatalf("expected requests to be spaced, elapsed %s", elapsed)
	}
}

func TestDomainRateLimiterDoesNotDelayDifferentDomains(t *testing.T) {
	limiter := NewDomainRateLimiterWithLimit(5, time.Minute, 10, time.Second)
	defer limiter.Stop()

	start := time.Now()
	if acquireError := limiter.Acquire(context.Background(), "one.example"); acquireError != nil {
		t.Fatalf("first acquire failed: %v", acquireError)
	}
	limiter.Release("one.example")
	if acquireError := limiter.Acquire(context.Background(), "two.example"); acquireError != nil {
		t.Fatalf("second acquire failed: %v", acquireError)
	}
	limiter.Release("two.example")

	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Fatalf("different domains should not be delayed, elapsed %s", elapsed)
	}
}

func TestDomainRateLimiterCancelsWhileWaiting(t *testing.T) {
	limiter := NewDomainRateLimiterWithLimit(5, time.Minute, 10, time.Second)
	defer limiter.Stop()

	host := "example.com"
	if acquireError := limiter.Acquire(context.Background(), host); acquireError != nil {
		t.Fatalf("first acquire failed: %v", acquireError)
	}
	limiter.Release(host)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if acquireError := limiter.Acquire(ctx, host); acquireError == nil {
		t.Fatalf("expected context cancellation")
	}
}

func TestDomainRateLimiterQueueFull(t *testing.T) {
	limiter := NewDomainRateLimiterWithLimit(10, time.Minute, 10, 100*time.Millisecond)
	limiter.maxWait = 50 * time.Millisecond
	defer limiter.Stop()

	host := "example.com"
	if acquireError := limiter.Acquire(context.Background(), host); acquireError != nil {
		t.Fatalf("first acquire failed: %v", acquireError)
	}
	limiter.Release(host)

	if acquireError := limiter.Acquire(context.Background(), host); !errors.Is(acquireError, domain.ErrRateLimited) {
		t.Fatalf("expected rate limited error, got %v", acquireError)
	}
}

func TestDomainRateLimiterCooldownErrorIsRateLimited(t *testing.T) {
	limiter := newTestDomainRateLimiter(5, time.Minute)
	defer limiter.Stop()

	host := "example.com"
	limiter.ReportRateLimited(host, 0)
	if acquireError := limiter.Acquire(context.Background(), host); !errors.Is(acquireError, domain.ErrRateLimited) {
		t.Fatalf("expected rate limited error, got %v", acquireError)
	}
}
