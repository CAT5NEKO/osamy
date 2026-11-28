package application

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type fakeCache struct {
	mutex   sync.Mutex
	items   map[string]*domain.PageSummary
	getHits int
	setHits int
}

func newFakeCache() *fakeCache {
	return &fakeCache{items: make(map[string]*domain.PageSummary)}
}

func (cache *fakeCache) Get(ctx context.Context, url string) (*domain.PageSummary, error) {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	summary, exists := cache.items[url]
	if !exists {
		return nil, nil
	}
	cache.getHits++
	return summary.Clone(), nil
}

func (cache *fakeCache) Set(ctx context.Context, url string, summary *domain.PageSummary) error {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	cache.setHits++
	cache.items[url] = summary.Clone()
	return nil
}

func (cache *fakeCache) setCount() int {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	return cache.setHits
}

type fakeScraper struct {
	mutex     sync.Mutex
	calls     int
	summary   *domain.PageSummary
	err       error
	block     chan struct{}
	panicMode bool
}

func (scraper *fakeScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return true
}

func (scraper *fakeScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scraper.mutex.Lock()
	scraper.calls++
	block := scraper.block
	panicMode := scraper.panicMode
	summary := scraper.summary
	err := scraper.err
	scraper.mutex.Unlock()

	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if panicMode {
		panic("scraper panic")
	}
	return summary, err
}

func (scraper *fakeScraper) callCount() int {
	scraper.mutex.Lock()
	defer scraper.mutex.Unlock()
	return scraper.calls
}

type fakeDomainLimiter struct {
	mutex       sync.Mutex
	acquireErr  error
	acquireHits int
	releaseHits int
}

func (limiter *fakeDomainLimiter) Acquire(ctx context.Context, host string) error {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	limiter.acquireHits++
	return limiter.acquireErr
}

func (limiter *fakeDomainLimiter) Release(host string) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	limiter.releaseHits++
}

func (limiter *fakeDomainLimiter) counts() (int, int) {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	return limiter.acquireHits, limiter.releaseHits
}

func newTestService(scraper domain.ScraperDriver, cache domain.CacheRepository, limiter DomainLimiter) *SummaryApplicationService {
	return NewSummaryApplicationServiceWithOptions(
		[]domain.ScraperDriver{scraper},
		cache,
		limiter,
		SummaryServiceOptions{
			MaxConcurrency:          4,
			NegativeCacheTtl:        time.Minute,
			NegativeCacheMaxEntries: 100,
		},
	)
}

func TestGetSummaryUsesCache(t *testing.T) {
	cache := newFakeCache()
	cachedSummary := domain.NewPageSummary("https://example.com")
	cachedSummary.SetTitle("cached")
	_ = cache.Set(context.Background(), domain.CanonicalizeUrl("https://example.com"), cachedSummary)

	scraper := &fakeScraper{}
	service := newTestService(scraper, cache, nil)

	summary, err := service.GetSummary(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.Title != "cached" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if scraper.callCount() != 0 {
		t.Fatalf("scraper should not be called on cache hit")
	}
}

func TestGetSummaryDeduplicatesInflightRequests(t *testing.T) {
	cache := newFakeCache()
	block := make(chan struct{})
	summary := domain.NewPageSummary("https://example.com")
	summary.SetTitle("fetched")
	scraper := &fakeScraper{summary: summary, block: block}
	service := newTestService(scraper, cache, nil)

	const requestCount = 8
	results := make(chan *domain.PageSummary, requestCount)
	errors := make(chan error, requestCount)

	for index := 0; index < requestCount; index++ {
		go func() {
			result, err := service.GetSummary(context.Background(), "https://example.com")
			results <- result
			errors <- err
		}()
	}

	time.Sleep(20 * time.Millisecond)
	close(block)

	for index := 0; index < requestCount; index++ {
		if err := <-errors; err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if result := <-results; result == nil || result.Title != "fetched" {
			t.Fatalf("unexpected result: %#v", result)
		}
	}
	if scraper.callCount() != 1 {
		t.Fatalf("expected 1 scrape call, got %d", scraper.callCount())
	}
	if cache.setCount() != 1 {
		t.Fatalf("expected 1 cache set, got %d", cache.setCount())
	}
}

func TestGetSummaryNegativeCachesEmptyResult(t *testing.T) {
	cache := newFakeCache()
	scraper := &fakeScraper{}
	service := newTestService(scraper, cache, nil)

	first, err := service.GetSummary(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if first != nil {
		t.Fatalf("expected nil summary")
	}

	second, err := service.GetSummary(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if second != nil {
		t.Fatalf("expected nil summary")
	}
	if scraper.callCount() != 1 {
		t.Fatalf("expected 1 scrape call, got %d", scraper.callCount())
	}
}

func TestGetSummaryReturnsDomainLimiterError(t *testing.T) {
	cache := newFakeCache()
	scraper := &fakeScraper{}
	limiter := &fakeDomainLimiter{acquireErr: context.DeadlineExceeded}
	service := newTestService(scraper, cache, limiter)

	summary, err := service.GetSummary(context.Background(), "https://example.com")
	if err == nil {
		t.Fatalf("expected an error")
	}
	if summary != nil {
		t.Fatalf("expected nil summary")
	}
	if scraper.callCount() != 0 {
		t.Fatalf("scraper should not be called when limiter fails")
	}

	_, _ = service.GetSummary(context.Background(), "https://example.com")
	acquireHits, releaseHits := limiter.counts()
	if acquireHits != 2 {
		t.Fatalf("expected 2 acquire attempts, got %d", acquireHits)
	}
	if releaseHits != 0 {
		t.Fatalf("expected no release on acquire failure, got %d", releaseHits)
	}
}

func TestGetSummaryRecoversScraperPanic(t *testing.T) {
	cache := newFakeCache()
	scraper := &fakeScraper{panicMode: true}
	service := newTestService(scraper, cache, nil)

	summary, err := service.GetSummary(context.Background(), "https://example.com")
	if !errors.Is(err, domain.ErrUpstreamUnavailable) {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary != nil {
		t.Fatalf("expected nil summary")
	}
}

func TestGetSummaryDoesNotNegativeCacheScraperErrors(t *testing.T) {
	cache := newFakeCache()
	scraper := &fakeScraper{err: errors.New("network failure")}
	service := newTestService(scraper, cache, nil)

	first, firstError := service.GetSummary(context.Background(), "https://example.com")
	if !errors.Is(firstError, domain.ErrUpstreamUnavailable) {
		t.Fatalf("unexpected first error: %v", firstError)
	}
	if first != nil {
		t.Fatalf("expected nil summary")
	}

	second, secondError := service.GetSummary(context.Background(), "https://example.com")
	if !errors.Is(secondError, domain.ErrUpstreamUnavailable) {
		t.Fatalf("unexpected second error: %v", secondError)
	}
	if second != nil {
		t.Fatalf("expected nil summary")
	}
	if scraper.callCount() != 2 {
		t.Fatalf("expected 2 scrape calls, got %d", scraper.callCount())
	}
}

func TestGetSummaryTreatsNotFoundAsEmpty(t *testing.T) {
	cache := newFakeCache()
	scraper := &fakeScraper{err: domain.ErrNotFound}
	service := newTestService(scraper, cache, nil)

	first, firstError := service.GetSummary(context.Background(), "https://example.com")
	if firstError != nil {
		t.Fatalf("unexpected error: %v", firstError)
	}
	if first != nil {
		t.Fatalf("expected nil summary")
	}

	second, secondError := service.GetSummary(context.Background(), "https://example.com")
	if secondError != nil {
		t.Fatalf("unexpected error: %v", secondError)
	}
	if second != nil {
		t.Fatalf("expected nil summary")
	}
	if scraper.callCount() != 1 {
		t.Fatalf("expected 1 scrape call, got %d", scraper.callCount())
	}
}
