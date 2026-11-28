package infrastructure

import (
	"context"
	"regexp"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type NicoNicoScraper struct {
	webFetcher *WebFetcher
}

var niconicoIdRegex = regexp.MustCompile(`(?:watch|nico\.ms)/([a-zA-Z0-9]+)`)

func NewNicoNicoScraper(webFetcher *WebFetcher) *NicoNicoScraper {
	return &NicoNicoScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *NicoNicoScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsNicoNico()
}

func (scraper *NicoNicoScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	response, fetchError := scraper.webFetcher.Fetch(scrapeCtx, target.RawURL())
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	if statusError := responseStatusError(response); statusError != nil {
		return nil, statusError
	}

	finalURL := target.RawURL()
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}

	document, parseError := BuildDocumentFromResponse(response)
	if parseError != nil {
		return nil, parseError
	}

	metadata := BuildDocumentMetadata(document)
	pageSummary := domain.NewPageSummary(finalURL)
	applyOpenGraphMetadata(pageSummary, metadata, finalURL)
	if pageSummary.Sitename == "" {
		pageSummary.SetSiteName("ニコニコ動画")
	}
	if pageSummary.Icon == "" {
		pageSummary.SetIcon("https://www.nicovideo.jp/favicon.ico")
	}
	pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)

	playerURL, width, height := metadata.Player()
	if playerURL != "" {
		pageSummary.SetPlayer(ResolveRelativeUrl(finalURL, playerURL), width, height)
		pageSummary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
	} else if matches := niconicoIdRegex.FindStringSubmatch(finalURL); len(matches) > 1 {
		pageSummary.SetPlayer("https://embed.nicovideo.jp/watch/"+matches[1], 640, 360)
		pageSummary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
