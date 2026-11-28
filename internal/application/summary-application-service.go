package application

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"runtime/debug"
	"sync"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

const (
	DefaultMaxConcurrency          = 16
	DefaultNegativeCacheTtl        = 3 * time.Minute
	DefaultNegativeCacheMaxEntries = 10000
)

type DomainLimiter interface {
	Acquire(ctx context.Context, host string) error
	Release(host string)
}

type SummaryServiceOptions struct {
	MaxConcurrency          int
	NegativeCacheTtl        time.Duration
	NegativeCacheMaxEntries int
}

type inflightEntry struct {
	done   chan struct{}
	result *domain.PageSummary
	err    error
}

type negativeCache struct {
	mutex      sync.Mutex
	entries    map[string]time.Time
	ttl        time.Duration
	maxEntries int
}

type SummaryApplicationService struct {
	scrapers      []domain.ScraperDriver
	cache         domain.CacheRepository
	semaphore     chan struct{}
	inflight      sync.Map
	domainLimiter DomainLimiter
	negativeCache *negativeCache
}

func NewSummaryApplicationService(scrapers []domain.ScraperDriver, cache domain.CacheRepository, maxConcurrency int, domainLimiter DomainLimiter) *SummaryApplicationService {
	return NewSummaryApplicationServiceWithOptions(scrapers, cache, domainLimiter, SummaryServiceOptions{
		MaxConcurrency:          maxConcurrency,
		NegativeCacheTtl:        DefaultNegativeCacheTtl,
		NegativeCacheMaxEntries: DefaultNegativeCacheMaxEntries,
	})
}

func NewSummaryApplicationServiceWithOptions(scrapers []domain.ScraperDriver, cache domain.CacheRepository, domainLimiter DomainLimiter, options SummaryServiceOptions) *SummaryApplicationService {
	if options.MaxConcurrency <= 0 {
		options.MaxConcurrency = DefaultMaxConcurrency
	}
	if options.NegativeCacheTtl <= 0 {
		options.NegativeCacheTtl = DefaultNegativeCacheTtl
	}
	if options.NegativeCacheMaxEntries <= 0 {
		options.NegativeCacheMaxEntries = DefaultNegativeCacheMaxEntries
	}

	return &SummaryApplicationService{
		scrapers:      scrapers,
		cache:         cache,
		semaphore:     make(chan struct{}, options.MaxConcurrency),
		domainLimiter: domainLimiter,
		negativeCache: newNegativeCache(options.NegativeCacheTtl, options.NegativeCacheMaxEntries),
	}
}

func (service *SummaryApplicationService) GetSummary(ctx context.Context, urlStr string) (*domain.PageSummary, error) {
	cacheKey := domain.CanonicalizeUrl(urlStr)

	cachedSummary, cacheError := service.cache.Get(ctx, cacheKey)
	if cacheError == nil && cachedSummary != nil {
		return cachedSummary, nil
	}
	if cacheError != nil {
		log.Printf("Cache access failed: %v", cacheError)
	}
	if service.negativeCache.contains(cacheKey) {
		return nil, nil
	}

	entry := &inflightEntry{done: make(chan struct{})}
	existing, loaded := service.inflight.LoadOrStore(cacheKey, entry)
	if loaded {
		existingEntry := existing.(*inflightEntry)
		select {
		case <-existingEntry.done:
			return existingEntry.result, existingEntry.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	defer service.inflight.Delete(cacheKey)

	result, fetchError := service.loadSummarySafely(ctx, urlStr)

	entry.result = result
	entry.err = fetchError
	close(entry.done)

	if fetchError == nil && result != nil {
		_ = service.cache.Set(context.Background(), cacheKey, result)
	}
	if fetchError == nil && result == nil {
		service.negativeCache.mark(cacheKey)
	}

	return result, fetchError
}

func (service *SummaryApplicationService) loadSummarySafely(ctx context.Context, urlStr string) (result *domain.PageSummary, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("Summary processing panic for %s: %v", urlStr, recovered)
			log.Printf("Summary processing panic stack: %s", string(debug.Stack()))
			result = nil
			err = fmt.Errorf("summary processing panic: %v", recovered)
		}
	}()

	return service.loadSummary(ctx, urlStr)
}

func (service *SummaryApplicationService) loadSummary(ctx context.Context, urlStr string) (*domain.PageSummary, error) {
	select {
	case service.semaphore <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-service.semaphore }()

	if service.domainLimiter != nil {
		host, extractError := extractHost(urlStr)
		if extractError != nil {
			return nil, extractError
		}

		if acquireError := service.domainLimiter.Acquire(ctx, host); acquireError != nil {
			return nil, acquireError
		}
		defer service.domainLimiter.Release(host)
	}

	return service.fetchURL(ctx, urlStr)
}

func extractHost(rawURL string) (string, error) {
	parsed, parseError := url.Parse(rawURL)
	if parseError != nil {
		return "", fmt.Errorf("failed to parse url: %w", parseError)
	}
	host := parsed.Hostname()
	if host == "" {
		return "", fmt.Errorf("url has no host")
	}
	return domain.RegistrableDomain(host), nil
}

func (service *SummaryApplicationService) fetchURL(ctx context.Context, url string) (*domain.PageSummary, error) {
	scrapeTarget, err := domain.NewScrapeTarget(url)
	if err != nil {
		return nil, err
	}

	var lastError error

	for _, scraper := range service.scrapers {
		if scraper.CanHandle(scrapeTarget) {
			scrapedSummary, scrapeError := safeScrape(scraper, ctx, scrapeTarget)
			if scrapeError != nil {
				if errors.Is(scrapeError, domain.ErrNotFound) {
					continue
				}
				log.Printf("Scraper failed for %s: %v, trying next scraper", url, scrapeError)
				lastError = scrapeError
				continue
			}
			if scrapedSummary != nil {
				return scrapedSummary, nil
			}
		}
	}

	if lastError != nil {
		if errors.Is(lastError, domain.ErrRateLimited) || errors.Is(lastError, context.DeadlineExceeded) || errors.Is(lastError, context.Canceled) {
			return nil, lastError
		}
		return nil, fmt.Errorf("%w: %v", domain.ErrUpstreamUnavailable, lastError)
	}
	return nil, nil
}

func safeScrape(scraper domain.ScraperDriver, ctx context.Context, target *domain.ScrapeTarget) (summary *domain.PageSummary, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("Scraper panic for %s: %v", target.RawURL(), recovered)
			log.Printf("Scraper panic stack: %s", string(debug.Stack()))
			err = fmt.Errorf("scraper panic: %v", recovered)
			summary = nil
		}
	}()

	return scraper.Scrape(ctx, target)
}

func newNegativeCache(ttl time.Duration, maxEntries int) *negativeCache {
	return &negativeCache{
		entries:    make(map[string]time.Time),
		ttl:        ttl,
		maxEntries: maxEntries,
	}
}

func (cache *negativeCache) contains(key string) bool {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	expiresAt, exists := cache.entries[key]
	if !exists {
		return false
	}
	if time.Now().After(expiresAt) {
		delete(cache.entries, key)
		return false
	}
	return true
}

func (cache *negativeCache) mark(key string) {
	if cache == nil || cache.ttl <= 0 {
		return
	}

	cache.mutex.Lock()
	defer cache.mutex.Unlock()

	now := time.Now()
	if len(cache.entries) >= cache.maxEntries {
		for existingKey, expiresAt := range cache.entries {
			if now.After(expiresAt) {
				delete(cache.entries, existingKey)
			}
		}
	}
	if len(cache.entries) >= cache.maxEntries {
		for existingKey := range cache.entries {
			delete(cache.entries, existingKey)
			break
		}
	}

	cache.entries[key] = now.Add(cache.ttl)
}
