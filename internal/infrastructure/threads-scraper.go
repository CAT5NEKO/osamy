package infrastructure

import (
	"context"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type ThreadsScraper struct {
	webFetcher *WebFetcher
}

const threadsPlayerHeight = 1000

func NewThreadsScraper(webFetcher *WebFetcher) *ThreadsScraper {
	return &ThreadsScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *ThreadsScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsThreads()
}

func (scraper *ThreadsScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	fetchURL := target.ReplaceHostSuffix("threads.com", "threads.net")
	response, fetchError := scraper.webFetcher.FetchAsFacebookBot(scrapeCtx, fetchURL)
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	if ok, statusError := checkResponseStatus(response); !ok {
		return nil, statusError
	}

	finalURL := fetchURL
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
	pageSummary.SetSiteName("Threads")
	if pageSummary.Icon == "" {
		pageSummary.SetIcon("https://static.cdninstagram.com/rsrc.php/ye/r/lEu8iVizmNW.ico")
	}

	if embedURL := threadsEmbedUrl(finalURL); embedURL != "" {
		pageSummary.SetPlayer(embedURL, 0, threadsPlayerHeight)
		pageSummary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
