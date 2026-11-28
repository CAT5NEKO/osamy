package infrastructure

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

type AmazonScraper struct {
	webFetcher *WebFetcher
}

func NewAmazonScraper(webFetcher *WebFetcher) *AmazonScraper {
	return &AmazonScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *AmazonScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsAmazon()
}

func (scraper *AmazonScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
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
	pageSummary.SetSiteName("Amazon")
	if icon := metadata.Icon(); icon != "" {
		pageSummary.SetIcon(ResolveRelativeUrl(finalURL, icon))
	}

	title := strings.TrimSpace(document.Find("#productTitle").First().Text())
	if title == "" {
		title = strings.TrimSpace(document.Find("#title").First().Text())
	}
	if title == "" {
		title = metadata.OpenGraphTitle()
	}
	pageSummary.SetTitle(title)

	image := extractAmazonImage(document, metadata)
	pageSummary.SetThumbnail(image)
	if image != "" {
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	description := strings.TrimSpace(document.Find("#feature-bullets").First().Text())
	if description == "" {
		description = metadata.OpenGraphDescription()
	}
	pageSummary.SetDescription(description)

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func extractAmazonImage(document *goquery.Document, metadata *DocumentMetadata) string {
	imageSelection := document.Find("#landingImage").First()
	if imageSelection.Length() == 0 {
		imageSelection = document.Find("#imgTagWrapperId img").First()
	}
	if imageSelection.Length() > 0 {
		if highResolution := strings.TrimSpace(imageSelection.AttrOr("data-old-hires", "")); highResolution != "" {
			return highResolution
		}
		if dynamicImage := strings.TrimSpace(imageSelection.AttrOr("data-a-dynamic-image", "")); dynamicImage != "" {
			if image := largestDynamicImage(dynamicImage); image != "" {
				return image
			}
		}
		if source := strings.TrimSpace(imageSelection.AttrOr("src", "")); source != "" && !strings.HasPrefix(source, "data:") {
			return source
		}
	}
	return metadata.OpenGraphImage()
}

func largestDynamicImage(rawValue string) string {
	if len(rawValue) > 8192 {
		return ""
	}
	var images map[string][]int
	if unmarshalError := json.Unmarshal([]byte(rawValue), &images); unmarshalError != nil {
		return ""
	}

	bestUrl := ""
	bestArea := 0
	for imageUrl, dimensions := range images {
		area := 0
		if len(dimensions) >= 2 {
			area = dimensions[0] * dimensions[1]
		}
		if area > bestArea {
			bestArea = area
			bestUrl = imageUrl
		}
	}
	return bestUrl
}
