package infrastructure

import (
	"context"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

func TestInMemoryCacheClonesStoredSummary(t *testing.T) {
	repository := NewInMemoryCacheRepositoryWithLimit(time.Hour, 10)
	defer repository.Stop()

	summary := domain.NewPageSummary("https://example.com")
	summary.SetTitle("original")
	summary.Medias = []string{"https://example.com/image.jpg"}
	if setError := repository.Set(context.Background(), "key", summary); setError != nil {
		t.Fatalf("set failed: %v", setError)
	}

	summary.SetTitle("mutated")
	summary.Medias[0] = "https://example.com/mutated.jpg"

	cached, getError := repository.Get(context.Background(), "key")
	if getError != nil {
		t.Fatalf("get failed: %v", getError)
	}
	if cached.Title != "original" {
		t.Fatalf("unexpected title: %s", cached.Title)
	}
	if cached.Medias[0] != "https://example.com/image.jpg" {
		t.Fatalf("unexpected media: %s", cached.Medias[0])
	}

	cached.SetTitle("changed-again")
	cached.Medias[0] = "https://example.com/changed-again.jpg"

	again, getError := repository.Get(context.Background(), "key")
	if getError != nil {
		t.Fatalf("get failed: %v", getError)
	}
	if again.Title != "original" {
		t.Fatalf("cache was mutated: %s", again.Title)
	}
	if again.Medias[0] != "https://example.com/image.jpg" {
		t.Fatalf("cache media was mutated: %s", again.Medias[0])
	}
}

func TestInMemoryCacheEvictsWhenFull(t *testing.T) {
	repository := NewInMemoryCacheRepositoryWithLimit(time.Hour, 2)
	defer repository.Stop()

	for _, key := range []string{"a", "b", "c"} {
		summary := domain.NewPageSummary("https://example.com/" + key)
		summary.SetTitle(key)
		if setError := repository.Set(context.Background(), key, summary); setError != nil {
			t.Fatalf("set failed: %v", setError)
		}
	}

	repository.mutex.Lock()
	entryCount := len(repository.cacheItems)
	repository.mutex.Unlock()
	if entryCount > 2 {
		t.Fatalf("expected at most 2 entries, got %d", entryCount)
	}
}

func TestInMemoryCacheExpiresOnGet(t *testing.T) {
	repository := NewInMemoryCacheRepositoryWithLimit(10*time.Millisecond, 10)
	defer repository.Stop()

	summary := domain.NewPageSummary("https://example.com")
	summary.SetTitle("value")
	if setError := repository.Set(context.Background(), "key", summary); setError != nil {
		t.Fatalf("set failed: %v", setError)
	}

	time.Sleep(20 * time.Millisecond)

	cached, getError := repository.Get(context.Background(), "key")
	if getError != nil {
		t.Fatalf("get failed: %v", getError)
	}
	if cached != nil {
		t.Fatalf("expected expired entry to be removed")
	}
}

func TestInMemoryCacheStopIsIdempotent(t *testing.T) {
	repository := NewInMemoryCacheRepositoryWithLimit(time.Hour, 10)
	repository.Stop()
	repository.Stop()
}
