package infrastructure

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

func newFetcherWithHandler(t *testing.T, handler func(*http.Request) (*http.Response, error)) *WebFetcher {
	t.Helper()
	return NewWebFetcher(&http.Client{
		Transport: testRoundTripper(handler),
		Timeout:   2 * time.Second,
	})
}

func buildHTTPResponse(request *http.Request, status int, contentType string, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func htmlTestResponse(request *http.Request, body string) *http.Response {
	return buildHTTPResponse(request, http.StatusOK, "text/html; charset=utf-8", body)
}

func jsonTestResponse(request *http.Request, body string) *http.Response {
	return buildHTTPResponse(request, http.StatusOK, "application/json", body)
}

func scrapeSummary(t *testing.T, scraper domain.ScraperDriver, targetURL string) *domain.PageSummary {
	t.Helper()
	target, targetError := domain.NewScrapeTarget(targetURL)
	if targetError != nil {
		t.Fatalf("target creation failed: %v", targetError)
	}
	summary, scrapeError := scraper.Scrape(context.Background(), target)
	if scrapeError != nil {
		t.Fatalf("scrape failed: %v", scrapeError)
	}
	return summary
}

func TestGeneralScraperEmbedPlayers(t *testing.T) {
	cases := []struct {
		name         string
		targetURL    string
		html         string
		expectedPath string
	}{
		{
			name:         "instagram",
			targetURL:    "https://www.instagram.com/username/reel/ABC123/",
			html:         `<html><head><meta property="og:title" content="Instagram Post"><meta property="og:image" content="https://cdn.example.com/instagram.jpg"><meta name="twitter:card" content="summary_large_image"></head></html>`,
			expectedPath: "https://www.instagram.com/reel/ABC123/embed/",
		},
		{
			name:         "tiktok",
			targetURL:    "https://www.tiktok.com/@user/video/123456789",
			html:         `<html><head><meta property="og:title" content="TikTok Video"><meta property="og:image" content="https://cdn.example.com/tiktok.jpg"></head></html>`,
			expectedPath: "https://www.tiktok.com/player/v1/123456789",
		},
		{
			name:         "threads",
			targetURL:    "https://www.threads.net/@user/post/ABC123",
			html:         `<html><head><meta property="og:title" content="Threads Post"><meta property="og:image" content="https://cdn.example.com/threads.jpg"><meta name="twitter:card" content="summary_large_image"></head></html>`,
			expectedPath: "https://www.threads.net/@user/post/ABC123/embed",
		},
		{
			name:         "apple music",
			targetURL:    "https://music.apple.com/jp/album/1440833098",
			html:         `<html><head><meta property="og:title" content="Apple Music Album"><meta property="og:image" content="https://cdn.example.com/apple.jpg"></head></html>`,
			expectedPath: "https://embed.music.apple.com/jp/album/1440833098",
		},
		{
			name:         "misskey",
			targetURL:    "https://misskey.example/notes/abc123",
			html:         `<html><head><meta property="og:site_name" content="Misskey.example"><meta name="application-name" content="Misskey"><meta property="og:title" content="Misskey Note"><meta property="og:image" content="https://cdn.example.com/misskey.jpg"></head></html>`,
			expectedPath: "https://misskey.example/embed/notes/abc123",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
				return htmlTestResponse(request, testCase.html), nil
			})
			summary := scrapeSummary(t, NewGeneralScraper(fetcher), testCase.targetURL)
			if summary == nil {
				t.Fatalf("summary is nil")
			}
			if summary.Player == nil || summary.Player.Url == nil {
				t.Fatalf("player is missing")
			}
			if *summary.Player.Url != testCase.expectedPath {
				t.Fatalf("unexpected player: got %s want %s", *summary.Player.Url, testCase.expectedPath)
			}
		})
	}
}

func TestSpotifyScraperSelectsLargestImage(t *testing.T) {
	html := `<html><body><script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"state":{"data":{"entity":{"name":"Test Track","artists":[{"name":"Test Artist"}],"visualIdentity":{"image":[{"url":"https://cdn.example.com/small.jpg","maxWidth":64,"maxHeight":64},{"url":"https://cdn.example.com/large.jpg","maxWidth":640,"maxHeight":640}]}}}}}}}</script></body></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return htmlTestResponse(request, html), nil
	})
	summary := scrapeSummary(t, NewSpotifyScraper(fetcher), "https://open.spotify.com/track/abc123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Title != "Test Track" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if summary.Description != "Test Artist" {
		t.Fatalf("unexpected description: %s", summary.Description)
	}
	if summary.Thumbnail != "https://cdn.example.com/large.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Player == nil || summary.Player.Url == nil || !strings.Contains(*summary.Player.Url, "/embed/track/abc123") {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestYouTubeScraper(t *testing.T) {
	body := `{"title":"Test Video","author_name":"Test Author","provider_name":"YouTube","thumbnail_url":"https://cdn.example.com/youtube.jpg","width":356,"height":200,"html":"<iframe width=\"356\" height=\"200\" src=\"https://www.youtube.com/embed/abc123\"></iframe>"}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return jsonTestResponse(request, body), nil
	})
	summary := scrapeSummary(t, NewYouTubeScraper(fetcher), "https://www.youtube.com/watch?v=abc123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.ThumbnailStyle == nil || *summary.ThumbnailStyle != domain.ThumbnailStyleLarge {
		t.Fatalf("unexpected thumbnail style: %v", summary.ThumbnailStyle)
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://www.youtube.com/embed/abc123" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestNicoNicoScraperUsesOgPlayer(t *testing.T) {
	html := `<html><head><meta property="og:title" content="Nico Title"><meta property="og:description" content="Nico Description"><meta property="og:site_name" content="ニコニコ動画"><meta property="og:image" content="https://cdn.example.com/nico.jpg"><meta property="og:video:url" content="https://embed.nicovideo.jp/watch/sm9?autoplay=1"><meta property="og:video:width" content="640"><meta property="og:video:height" content="360"></head></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		response := htmlTestResponse(request, html)
		response.Request = &http.Request{URL: request.URL}
		return response, nil
	})
	summary := scrapeSummary(t, NewNicoNicoScraper(fetcher), "https://www.nicovideo.jp/watch/sm9")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://embed.nicovideo.jp/watch/sm9?autoplay=1" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
	if summary.Player.Width != 640 || summary.Player.Height != 360 {
		t.Fatalf("unexpected dimensions: %dx%d", summary.Player.Width, summary.Player.Height)
	}
}

func TestWikipediaScraper(t *testing.T) {
	body := `{"title":"Misskey","description":"Decentralized social media platform","extract":"Misskey is a decentralized social media platform.","thumbnail":{"source":"https://cdn.example.com/misskey.png"},"content_urls":{"desktop":{"page":"https://ja.wikipedia.org/wiki/Misskey"}}}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "ja.wikipedia.org" || !strings.Contains(request.URL.Path, "/api/rest_v1/page/summary/Misskey") {
			t.Fatalf("unexpected request: %s", request.URL.String())
		}
		return jsonTestResponse(request, body), nil
	})
	summary := scrapeSummary(t, NewWikipediaScraper(fetcher), "https://ja.wikipedia.org/wiki/Misskey")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Title != "Misskey" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if !strings.Contains(summary.Description, "decentralized") {
		t.Fatalf("unexpected description: %s", summary.Description)
	}
	if summary.Thumbnail != "https://cdn.example.com/misskey.png" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Sitename != "Wikipedia" {
		t.Fatalf("unexpected sitename: %s", summary.Sitename)
	}
	if summary.Url != "https://ja.wikipedia.org/wiki/Misskey" {
		t.Fatalf("unexpected url: %s", summary.Url)
	}
}

func TestRedditScraper(t *testing.T) {
	body := `{"kind":"Listing","data":{"children":[{"kind":"t3","data":{"title":"Reddit Post","selftext":"Post body","subreddit":"golang","author":"tester","preview":{"images":[{"source":{"url":"https://cdn.example.com/reddit.jpg"}}]}}}]}}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return jsonTestResponse(request, body), nil
	})
	summary := scrapeSummary(t, NewRedditScraper(fetcher), "https://www.reddit.com/r/golang/")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Title != "Reddit Post" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if summary.Description != "Post body" {
		t.Fatalf("unexpected description: %s", summary.Description)
	}
	if summary.Thumbnail != "https://cdn.example.com/reddit.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Sitename != "Reddit" {
		t.Fatalf("unexpected sitename: %s", summary.Sitename)
	}
}

func TestBlueskyScraperPost(t *testing.T) {
	body := `{"thread":{"post":{"author":{"did":"did:plc:test","handle":"alice.bsky.social","displayName":"Alice"},"record":{"text":"Hello Bluesky"},"embed":{"$type":"app.bsky.embed.images#view","images":[{"thumb":"https://cdn.example.com/thumb.jpg","fullsize":"https://cdn.example.com/full.jpg"}]}}}}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "public.api.bsky.app" {
			t.Fatalf("unexpected host: %s", request.URL.Host)
		}
		return jsonTestResponse(request, body), nil
	})
	summary := scrapeSummary(t, NewBlueskyScraper(fetcher), "https://bsky.app/profile/did:plc:test/post/abc123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Title != "Alice (@alice.bsky.social)" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if summary.Description != "Hello Bluesky" {
		t.Fatalf("unexpected description: %s", summary.Description)
	}
	if summary.Thumbnail != "https://cdn.example.com/full.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://embed.bsky.app/embed/did:plc:test/app.bsky.feed.post/abc123" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestBlueskyScraperResolvesHandle(t *testing.T) {
	threadBody := `{"thread":{"post":{"author":{"did":"did:plc:test","handle":"alice.bsky.social","displayName":"Alice"},"record":{"text":"Hello Bluesky"}}}}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/xrpc/com.atproto.identity.resolveHandle":
			return jsonTestResponse(request, `{"did":"did:plc:test"}`), nil
		case "/xrpc/app.bsky.feed.getPostThread":
			return jsonTestResponse(request, threadBody), nil
		default:
			return buildHTTPResponse(request, http.StatusNotFound, "text/plain", ""), nil
		}
	})
	summary := scrapeSummary(t, NewBlueskyScraper(fetcher), "https://bsky.app/profile/alice.bsky.social/post/abc123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player == nil || summary.Player.Url == nil || !strings.Contains(*summary.Player.Url, "did:plc:test") {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestAmazonScraperLazyImage(t *testing.T) {
	html := `<html><head><meta property="og:description" content="Amazon description"></head><body><span id="productTitle">Amazon Item</span><img id="landingImage" data-old-hires="https://cdn.example.com/amazon-large.jpg" src="data:image/gif;base64,R0lGOD"><div id="feature-bullets">Feature text</div></body></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return htmlTestResponse(request, html), nil
	})
	summary := scrapeSummary(t, NewAmazonScraper(fetcher), "https://www.amazon.co.jp/dp/123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Thumbnail != "https://cdn.example.com/amazon-large.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Title != "Amazon Item" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
}

func TestYodobashiScraperLazyImage(t *testing.T) {
	html := `<html><head><meta property="og:description" content="Yodobashi description"></head><body><div id="productsDetails"><h1>Yodobashi Item</h1></div><img id="main_img" data-src="https://cdn.example.com/yodobashi.jpg"></body></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return htmlTestResponse(request, html), nil
	})
	summary := scrapeSummary(t, NewYodobashiScraper(fetcher), "https://www.yodobashi.com/product/123/")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Thumbnail != "https://cdn.example.com/yodobashi.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.Title != "Yodobashi Item" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
}

func TestNitoriScraperApiFallback(t *testing.T) {
	html := `<html><head><meta property="og:description" content="Nitori description"></head><body><div class="p-product-name">Nitori Item</div><div class="p-product-image"><img data-src="/images/nitori.jpg"></div></body></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "/occ/v2/") {
			return buildHTTPResponse(request, http.StatusInternalServerError, "application/json", `{}`), nil
		}
		return htmlTestResponse(request, html), nil
	})
	summary := scrapeSummary(t, NewNitoriScraper(fetcher), "https://www.nitori-net.jp/ec/product/123456/")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Title != "Nitori Item" {
		t.Fatalf("unexpected title: %s", summary.Title)
	}
	if summary.Thumbnail != "https://www.nitori-net.jp/images/nitori.jpg" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
}

func TestThreadsScraperPlayer(t *testing.T) {
	html := `<html><head><meta property="og:title" content="Threads Post"><meta property="og:image" content="https://cdn.example.com/threads.jpg"><meta name="twitter:card" content="summary_large_image"></head></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return htmlTestResponse(request, html), nil
	})
	summary := scrapeSummary(t, NewThreadsScraper(fetcher), "https://www.threads.net/@user/post/ABC123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://www.threads.net/@user/post/ABC123/embed" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
	if summary.Player.Height != threadsPlayerHeight {
		t.Fatalf("unexpected player height: %d", summary.Player.Height)
	}
}

func TestOEmbedDiscovery(t *testing.T) {
	pageHTML := `<html><head><link rel="alternate" type="application/json+oembed" href="https://mastodon.example/api/oembed?url=test"><meta property="og:title" content="Mastodon Post"><meta property="og:description" content="Mastodon body"><meta property="og:image" content="https://cdn.example.com/mastodon.jpg"></head></html>`
	oEmbedBody := `{"type":"rich","version":"1.0","width":540,"height":300,"html":"<iframe src=\"https://mastodon.example/embed/123\" width=\"540\" height=\"300\"></iframe>"}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "/api/oembed") {
			return jsonTestResponse(request, oEmbedBody), nil
		}
		return htmlTestResponse(request, pageHTML), nil
	})
	summary := scrapeSummary(t, NewGeneralScraper(fetcher), "https://mastodon.example/@user/123")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://mastodon.example/embed/123" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestOEmbedDiscoveryRejectsExternalHost(t *testing.T) {
	pageHTML := `<html><head><link rel="alternate" type="application/json+oembed" href="https://evil.example/oembed"><meta property="og:title" content="Page"><meta property="og:image" content="https://cdn.example.com/image.jpg"></head></html>`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "evil.example" {
			t.Fatalf("external oembed host should not be fetched")
		}
		return htmlTestResponse(request, pageHTML), nil
	})
	summary := scrapeSummary(t, NewGeneralScraper(fetcher), "https://example.com/page")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player != nil && summary.Player.Url != nil {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestParseRetryAfterDate(t *testing.T) {
	retryAt := time.Now().Add(2 * time.Minute).UTC().Format(http.TimeFormat)
	if duration := parseRetryAfter(retryAt); duration <= 0 {
		t.Fatalf("expected positive duration, got %s", duration)
	}
}

func TestFormatByteSize(t *testing.T) {
	cases := map[int64]string{
		512:                "512 B",
		2048:               "2.0 KB",
		2 * 1024 * 1024:    "2.0 MB",
		1024 * 1024 * 1024: "1.0 GB",
	}
	for size, expected := range cases {
		if got := formatByteSize(size); got != expected {
			t.Fatalf("formatByteSize(%d): got %q want %q", size, got, expected)
		}
	}
}

func TestFetchJSONRejectsInvalidStatus(t *testing.T) {
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return buildHTTPResponse(request, http.StatusInternalServerError, "application/json", `{}`), nil
	})
	var value map[string]string
	if err := fetcher.FetchJSON(context.Background(), "https://example.com/api", &value); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestFetchJSONNotFound(t *testing.T) {
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		return buildHTTPResponse(request, http.StatusNotFound, "application/json", `{}`), nil
	})
	var value map[string]string
	err := fetcher.FetchJSON(context.Background(), "https://example.com/api", &value)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestOEmbedDiscoveryRejectsExternalPlayer(t *testing.T) {
	pageHTML := `<html><head><link rel="alternate" type="application/json+oembed" href="https://example.com/api/oembed"><meta property="og:title" content="Page"><meta property="og:image" content="https://cdn.example.com/image.jpg"></head></html>`
	oEmbedBody := `{"type":"rich","version":"1.0","width":540,"height":300,"html":"<iframe src=\"https://evil.example/embed\" width=\"540\" height=\"300\"></iframe>"}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "/api/oembed") {
			return jsonTestResponse(request, oEmbedBody), nil
		}
		return htmlTestResponse(request, pageHTML), nil
	})
	summary := scrapeSummary(t, NewGeneralScraper(fetcher), "https://example.com/page")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player != nil && summary.Player.Url != nil {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestOEmbedDiscoveryAllowsKnownProviderPlayer(t *testing.T) {
	pageHTML := `<html><head><link rel="alternate" type="application/json+oembed" href="https://example.com/api/oembed"><meta property="og:title" content="Page"><meta property="og:image" content="https://cdn.example.com/image.jpg"></head></html>`
	oEmbedBody := `{"type":"video","version":"1.0","width":540,"height":300,"html":"<iframe src=\"https://www.youtube.com/embed/abc123\" width=\"540\" height=\"300\"></iframe>"}`
	fetcher := newFetcherWithHandler(t, func(request *http.Request) (*http.Response, error) {
		if strings.Contains(request.URL.Path, "/api/oembed") {
			return jsonTestResponse(request, oEmbedBody), nil
		}
		return htmlTestResponse(request, pageHTML), nil
	})
	summary := scrapeSummary(t, NewGeneralScraper(fetcher), "https://example.com/page")
	if summary == nil {
		t.Fatalf("summary is nil")
	}
	if summary.Player == nil || summary.Player.Url == nil || *summary.Player.Url != "https://www.youtube.com/embed/abc123" {
		t.Fatalf("unexpected player: %#v", summary.Player)
	}
}

func TestEmbedUrlPathValidation(t *testing.T) {
	if got := instagramEmbedUrl("https://www.instagram.com/reel/../embed"); got != "" {
		t.Fatalf("expected invalid instagram embed, got %s", got)
	}
	if got := instagramEmbedUrl("https://www.instagram.com/reel/ABC123/"); got != "https://www.instagram.com/reel/ABC123/embed/" {
		t.Fatalf("unexpected instagram embed: %s", got)
	}
	if got := threadsEmbedUrl("https://www.threads.net/@user/post/../embed"); got != "" {
		t.Fatalf("expected invalid threads embed, got %s", got)
	}
	if got := threadsEmbedUrl("https://www.threads.net/@user/post/ABC123"); got != "https://www.threads.net/@user/post/ABC123/embed" {
		t.Fatalf("unexpected threads embed: %s", got)
	}
	if got := misskeyEmbedUrl("https://misskey.example/notes/../embed"); got != "" {
		t.Fatalf("expected invalid misskey embed, got %s", got)
	}
	if got := misskeyEmbedUrl("https://misskey.example/notes/abc123"); got != "https://misskey.example/embed/notes/abc123" {
		t.Fatalf("unexpected misskey embed: %s", got)
	}
}

func TestIdentifierValidation(t *testing.T) {
	if !isTwitterStatusPath("/user/status/123456") {
		t.Fatalf("expected valid twitter status path")
	}
	if isTwitterStatusPath("/user/status/..") {
		t.Fatalf("expected invalid twitter status path")
	}
	if isTwitterStatusPath("/../status/123456") {
		t.Fatalf("expected invalid twitter status path")
	}
	if _, _, parseError := parseSpotifyContent("/track/.."); parseError == nil {
		t.Fatalf("expected invalid spotify id")
	}
	if code := extractNitoriProductCode("/ec/product/.."); code != "" {
		t.Fatalf("expected invalid nitori product code, got %s", code)
	}
	if _, _, ok := parseBlueskyPostPath("/profile/../post/abc"); ok {
		t.Fatalf("expected invalid bluesky actor")
	}
	if _, _, ok := parseBlueskyPostPath("/profile/did:plc:test/post/abc"); !ok {
		t.Fatalf("expected valid bluesky post path")
	}
	if _, ok := encodeSafePath("/r/golang/../admin"); ok {
		t.Fatalf("expected invalid path traversal")
	}
}
