package infrastructure

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type WikipediaScraper struct {
	webFetcher *WebFetcher
}

type wikipediaSummaryResponse struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Extract     string `json:"extract"`
	Thumbnail   struct {
		Source string `json:"source"`
	} `json:"thumbnail"`
	ContentUrls struct {
		Desktop struct {
			Page string `json:"page"`
		} `json:"desktop"`
	} `json:"content_urls"`
}

func NewWikipediaScraper(webFetcher *WebFetcher) *WikipediaScraper {
	return &WikipediaScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *WikipediaScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsWikipedia()
}

func (scraper *WikipediaScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	if !strings.HasPrefix(target.Path(), "/wiki/") {
		return nil, nil
	}

	title := strings.TrimPrefix(target.Path(), "/wiki/")
	if title == "" {
		return nil, nil
	}

	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	apiURL := fmt.Sprintf("https://%s/api/rest_v1/page/summary/%s", target.Hostname(), url.PathEscape(title))
	var response wikipediaSummaryResponse
	if fetchError := scraper.webFetcher.FetchJSON(scrapeCtx, apiURL, &response); fetchError != nil {
		return nil, fetchError
	}
	if response.Title == "" {
		return nil, fmt.Errorf("empty wikipedia summary")
	}

	summaryURL := target.RawURL()
	if response.ContentUrls.Desktop.Page != "" {
		summaryURL = response.ContentUrls.Desktop.Page
	}

	pageSummary := domain.NewPageSummary(summaryURL)
	pageSummary.SetTitle(response.Title)
	description := response.Extract
	if description == "" {
		description = response.Description
	}
	pageSummary.SetDescription(description)
	pageSummary.SetThumbnail(response.Thumbnail.Source)
	pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	pageSummary.SetSiteName("Wikipedia")
	pageSummary.SetIcon(fmt.Sprintf("https://%s/favicon.ico", target.Hostname()))

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
