package infrastructure

import (
	"context"
	"sync"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

const (
	DefaultCacheMaxEntries = 10000
	cacheSweepInterval     = time.Minute
)

type cacheItem struct {
	pageSummary *domain.PageSummary
	expiresAt   time.Time
}

type InMemoryCacheRepository struct {
	mutex       sync.Mutex
	cacheItems  map[string]cacheItem
	defaultTtl  time.Duration
	maxEntries  int
	stopChannel chan struct{}
	stopOnce    sync.Once
}

func NewInMemoryCacheRepository(defaultTtl time.Duration) *InMemoryCacheRepository {
	return NewInMemoryCacheRepositoryWithLimit(defaultTtl, DefaultCacheMaxEntries)
}

func NewInMemoryCacheRepositoryWithLimit(defaultTtl time.Duration, maxEntries int) *InMemoryCacheRepository {
	if maxEntries <= 0 {
		maxEntries = DefaultCacheMaxEntries
	}
	repository := &InMemoryCacheRepository{
		cacheItems:  make(map[string]cacheItem),
		defaultTtl:  defaultTtl,
		maxEntries:  maxEntries,
		stopChannel: make(chan struct{}),
	}
	go repository.cleanupLoop()
	return repository
}

func (repository *InMemoryCacheRepository) Get(ctx context.Context, targetUrl string) (*domain.PageSummary, error) {
	repository.mutex.Lock()
	item, isFound := repository.cacheItems[targetUrl]
	if !isFound {
		repository.mutex.Unlock()
		return nil, nil
	}
	if time.Now().After(item.expiresAt) {
		delete(repository.cacheItems, targetUrl)
		repository.mutex.Unlock()
		return nil, nil
	}
	repository.mutex.Unlock()

	return item.pageSummary.Clone(), nil
}

func (repository *InMemoryCacheRepository) Set(ctx context.Context, targetUrl string, pageSummary *domain.PageSummary) error {
	if pageSummary == nil {
		return nil
	}

	repository.mutex.Lock()
	defer repository.mutex.Unlock()

	if len(repository.cacheItems) >= repository.maxEntries {
		repository.removeExpiredLocked(time.Now())
	}
	if len(repository.cacheItems) >= repository.maxEntries {
		for key := range repository.cacheItems {
			delete(repository.cacheItems, key)
			break
		}
	}

	repository.cacheItems[targetUrl] = cacheItem{
		pageSummary: pageSummary.Clone(),
		expiresAt:   time.Now().Add(repository.defaultTtl),
	}
	return nil
}

func (repository *InMemoryCacheRepository) Stop() {
	repository.stopOnce.Do(func() {
		close(repository.stopChannel)
	})
}

func (repository *InMemoryCacheRepository) cleanupLoop() {
	ticker := time.NewTicker(cacheSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			repository.mutex.Lock()
			repository.removeExpiredLocked(time.Now())
			repository.mutex.Unlock()
		case <-repository.stopChannel:
			return
		}
	}
}

func (repository *InMemoryCacheRepository) removeExpiredLocked(now time.Time) {
	for key, item := range repository.cacheItems {
		if now.After(item.expiresAt) {
			delete(repository.cacheItems, key)
		}
	}
}
