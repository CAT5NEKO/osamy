package infrastructure

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/CAT5NEKO/osamy/internal/testutil"
)

func TestNitoriScraperResolvesRelativeThumbnail(t *testing.T) {
	fixture := testutil.LoadFixture(t, "nitori_relative_image.html")

	fetcher := NewWebFetcher(&http.Client{
		Timeout: 2 * time.Second,
		Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
			return htmlTestResponse(request, fixture), nil
		}),
	})

	scraper := NewNitoriScraper(fetcher)
	target, err := domain.NewScrapeTarget("https://www.nitori-net.jp/ec/")
	if err != nil {
		t.Fatalf("failed to create scrape target: %v", err)
	}
	summary, err := scraper.Scrape(context.Background(), target)
	if err != nil {
		t.Fatalf("scrape failed: %v", err)
	}
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	expected := "https://www.nitori-net.jp/images/nitori.jpg"
	if summary.Thumbnail != expected {
		t.Fatalf("unexpected thumbnail: got %s want %s", summary.Thumbnail, expected)
	}
}
