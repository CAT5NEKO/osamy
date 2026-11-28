package infrastructure

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/CAT5NEKO/osamy/internal/testutil"
)

func newTestWebFetcher() *WebFetcher {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}
	return NewWebFetcher(client)
}

func newFixtureFetcher(t *testing.T, fixtures map[string]string) *WebFetcher {
	t.Helper()
	return NewWebFetcher(&http.Client{
		Timeout: 2 * time.Second,
		Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
			name := strings.TrimPrefix(request.URL.Path, "/")
			body, exists := fixtures[name]
			if !exists {
				return buildHTTPResponse(request, http.StatusNotFound, "text/html; charset=utf-8", ""), nil
			}
			return htmlTestResponse(request, body), nil
		}),
	})
}

func TestGeneralScraperImageExtractionVariants(t *testing.T) {
	fixtures := []struct {
		name     string
		expected func(base string) string
	}{
		{name: "og_image_secure.html", expected: func(_ string) string { return "https://cdn.example.com/secure.jpg" }},
		{name: "og_image_name.html", expected: func(_ string) string { return "https://cdn.example.com/og-name.jpg" }},
		{name: "twitter_image_src.html", expected: func(_ string) string { return "https://cdn.example.com/twitter-src.jpg" }},
		{name: "jsonld_image.html", expected: func(_ string) string { return "https://cdn.example.com/jsonld.jpg" }},
		{name: "itemprop_image.html", expected: func(base string) string { return base + "/images/itemprop.jpg" }},
		{name: "link_image_src.html", expected: func(_ string) string { return "https://cdn.example.com/link-src.jpg" }},
		{name: "thumbnail_name.html", expected: func(_ string) string { return "https://cdn.example.com/thumbnail.jpg" }},
	}

	fixtureBodies := map[string]string{}
	for _, fixture := range fixtures {
		fixtureBodies[fixture.name] = testutil.LoadFixture(t, fixture.name)
	}

	scraper := NewGeneralScraper(newFixtureFetcher(t, fixtureBodies))

	for _, fixture := range fixtures {
		targetURL := "https://example.com/" + fixture.name
		scrapeTarget, parseErr := domain.NewScrapeTarget(targetURL)
		if parseErr != nil {
			t.Fatalf("failed to parse target URL: %v", parseErr)
		}
		summary, err := scraper.Scrape(context.Background(), scrapeTarget)
		if err != nil {
			t.Fatalf("scrape failed for %s: %v", fixture.name, err)
		}
		if summary == nil {
			t.Fatalf("summary is nil for %s", fixture.name)
		}
		expected := fixture.expected("https://example.com")
		if summary.Thumbnail != expected {
			t.Fatalf("unexpected thumbnail for %s: got %s want %s", fixture.name, summary.Thumbnail, expected)
		}
	}
}

func TestGeneralScraperIconFallbacks(t *testing.T) {
	fixtures := []struct {
		name     string
		expected func(base string) string
	}{
		{name: "icon_apple_touch.html", expected: func(base string) string { return base + "/icons/apple-touch.png" }},
		{name: "icon_rel_contains.html", expected: func(_ string) string { return "https://cdn.example.com/favicon.ico" }},
	}

	fixtureBodies := map[string]string{}
	for _, fixture := range fixtures {
		fixtureBodies[fixture.name] = testutil.LoadFixture(t, fixture.name)
	}

	scraper := NewGeneralScraper(newFixtureFetcher(t, fixtureBodies))

	for _, fixture := range fixtures {
		targetURL := "https://example.com/" + fixture.name
		scrapeTarget, parseErr := domain.NewScrapeTarget(targetURL)
		if parseErr != nil {
			t.Fatalf("failed to parse target URL: %v", parseErr)
		}
		summary, err := scraper.Scrape(context.Background(), scrapeTarget)
		if err != nil {
			t.Fatalf("scrape failed for %s: %v", fixture.name, err)
		}
		if summary == nil {
			t.Fatalf("summary is nil for %s", fixture.name)
		}
		expected := fixture.expected("https://example.com")
		if summary.Icon != expected {
			t.Fatalf("unexpected icon for %s: got %s want %s", fixture.name, summary.Icon, expected)
		}
	}
}

func TestGeneralScraperRetriesWithBotUserAgent(t *testing.T) {
	previousDelay := botRetryBaseDelay
	botRetryBaseDelay = 0
	defer func() { botRetryBaseDelay = previousDelay }()

	fixture := testutil.LoadFixture(t, "bot_retry.html")
	var botRequests int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		userAgent := request.Header.Get("User-Agent")
		if strings.Contains(userAgent, "Discordbot") {
			atomic.AddInt32(&botRequests, 1)
			writer.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(writer, fixture)
			return
		}
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	scraper := NewGeneralScraper(newTestWebFetcher())
	targetURL := server.URL + "/blocked"
	scrapeTarget, parseErr := domain.NewScrapeTarget(targetURL)
	if parseErr != nil {
		t.Fatalf("failed to parse target URL: %v", parseErr)
	}
	summary, err := scraper.Scrape(context.Background(), scrapeTarget)
	if err != nil {
		t.Fatalf("scrape failed: %v", err)
	}
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Thumbnail != "https://cdn.example.com/bot.jpg" {
		t.Fatalf("unexpected thumbnail: got %s", summary.Thumbnail)
	}
	if atomic.LoadInt32(&botRequests) == 0 {
		t.Fatalf("expected bot retry request")
	}
	if atomic.LoadInt32(&botRequests) != 1 {
		t.Fatalf("expected exactly 1 bot retry, got %d", atomic.LoadInt32(&botRequests))
	}
}

func TestGeneralScraperRetriesOnceOnForbidden(t *testing.T) {
	previousDelay := botRetryBaseDelay
	botRetryBaseDelay = 0
	defer func() { botRetryBaseDelay = previousDelay }()

	fixture := testutil.LoadFixture(t, "bot_retry.html")
	var botRequests int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		userAgent := request.Header.Get("User-Agent")
		if strings.Contains(userAgent, "Discordbot") {
			atomic.AddInt32(&botRequests, 1)
			writer.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(writer, fixture)
			return
		}
		writer.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()

	scraper := NewGeneralScraper(newTestWebFetcher())
	targetURL := server.URL + "/blocked"
	scrapeTarget, parseErr := domain.NewScrapeTarget(targetURL)
	if parseErr != nil {
		t.Fatalf("failed to parse target URL: %v", parseErr)
	}
	summary, err := scraper.Scrape(context.Background(), scrapeTarget)
	if err != nil {
		t.Fatalf("scrape failed: %v", err)
	}
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Thumbnail != "https://cdn.example.com/bot.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if atomic.LoadInt32(&botRequests) != 1 {
		t.Fatalf("expected exactly 1 bot retry, got %d", atomic.LoadInt32(&botRequests))
	}
}

func TestGeneralScraperDoesNotRetryOnTooManyRequests(t *testing.T) {
	var botRequests int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		userAgent := request.Header.Get("User-Agent")
		if strings.Contains(userAgent, "Discordbot") {
			atomic.AddInt32(&botRequests, 1)
		}
		writer.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	scraper := NewGeneralScraper(newTestWebFetcher())
	targetURL := server.URL + "/blocked"
	scrapeTarget, parseErr := domain.NewScrapeTarget(targetURL)
	if parseErr != nil {
		t.Fatalf("failed to parse target URL: %v", parseErr)
	}
	summary, err := scraper.Scrape(context.Background(), scrapeTarget)
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("expected rate limit error, got %v", err)
	}
	if summary != nil {
		t.Fatalf("expected nil summary on 429")
	}
	if atomic.LoadInt32(&botRequests) != 0 {
		t.Fatalf("expected no bot retry on 429, got %d", atomic.LoadInt32(&botRequests))
	}
}
