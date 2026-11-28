package infrastructure

import (
	"context"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

type YodobashiScraper struct {
	webFetcher *WebFetcher
}

func NewYodobashiScraper(webFetcher *WebFetcher) *YodobashiScraper {
	return &YodobashiScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *YodobashiScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsYodobashi()
}

func (scraper *YodobashiScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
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
	pageSummary.SetSiteName("ヨドバシ.com")
	if icon := metadata.Icon(); icon != "" {
		pageSummary.SetIcon(ResolveRelativeUrl(finalURL, icon))
	}

	title := strings.TrimSpace(document.Find("#productsDetails h1").First().Text())
	if title == "" {
		title = metadata.OpenGraphTitle()
	}
	pageSummary.SetTitle(title)

	image := extractLazyImage(document.Find("#main_img").First())
	if image == "" {
		image = metadata.OpenGraphImage()
	}
	pageSummary.SetThumbnail(image)
	if image != "" {
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	pageSummary.SetDescription(metadata.OpenGraphDescription())

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func extractLazyImage(selection *goquery.Selection) string {
	if selection == nil || selection.Length() == 0 {
		return ""
	}
	for _, attribute := range []string{"data-src", "data-original", "data-lazy-src", "src"} {
		value := strings.TrimSpace(selection.AttrOr(attribute, ""))
		if value != "" && !strings.HasPrefix(value, "data:") {
			return value
		}
	}
	return ""
}
