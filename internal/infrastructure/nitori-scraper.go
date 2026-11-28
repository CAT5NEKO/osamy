package infrastructure

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

type NitoriScraper struct {
	webFetcher *WebFetcher
}

type nitoriApiResponse struct {
	SkuData struct {
		Name       string `json:"name"`
		CatchCopy  string `json:"catchCopy"`
		MediasList []struct {
			URL string `json:"url"`
		} `json:"mediasList"`
	} `json:"skuData"`
	Price struct {
		Value float64 `json:"value"`
	} `json:"price"`
}

func NewNitoriScraper(webFetcher *WebFetcher) *NitoriScraper {
	return &NitoriScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *NitoriScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsNitori()
}

func (scraper *NitoriScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	productCode := extractNitoriProductCode(target.Path())
	if productCode != "" {
		summary, apiError := scraper.scrapeViaApi(ctx, target.RawURL(), productCode)
		if apiError == nil && summary != nil && summary.Title != "" {
			return summary, nil
		}
		log.Printf("Nitori API failed for %s: %v, falling back to HTML", target.RawURL(), apiError)
	}

	return scraper.scrapeViaHtml(ctx, target.RawURL())
}

func extractNitoriProductCode(urlPath string) string {
	pathParts := strings.Split(strings.Trim(urlPath, "/"), "/")
	for i, part := range pathParts {
		if part == "product" && i+1 < len(pathParts) && isSafeIdentifier(pathParts[i+1]) {
			return pathParts[i+1]
		}
	}
	if len(pathParts) > 0 {
		lastPart := pathParts[len(pathParts)-1]
		if len(lastPart) >= 6 && isSafeIdentifier(lastPart) {
			return lastPart
		}
	}
	return ""
}

func (scraper *NitoriScraper) scrapeViaApi(ctx context.Context, targetUrl, productCode string) (*domain.PageSummary, error) {
	apiCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()

	apiUrl := fmt.Sprintf("https://www.nitori-net.jp/occ/v2/nitorinet/nitori/products/%s?lang=ja&curr=JPY", productCode)
	request, requestError := http.NewRequestWithContext(apiCtx, "GET", apiUrl, nil)
	if requestError != nil {
		return nil, requestError
	}

	request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	request.Header.Set("Accept", "application/json, text/plain, */*")
	request.Header.Set("Accept-Language", "ja,en-US;q=0.9,en;q=0.8")
	request.Header.Set("Referer", targetUrl)
	request.Header.Set("Origin", "https://www.nitori-net.jp")
	request.Header.Set("Sec-Fetch-Dest", "empty")
	request.Header.Set("Sec-Fetch-Mode", "cors")
	request.Header.Set("Sec-Fetch-Site", "same-origin")

	response, fetchError := scraper.webFetcher.Do(request)
	if fetchError != nil {
		return nil, fetchError
	}

	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusServiceUnavailable {
		response.Body.Close()
		select {
		case <-time.After(500 * time.Millisecond):
		case <-apiCtx.Done():
			return nil, apiCtx.Err()
		}
		request2, request2Error := http.NewRequestWithContext(apiCtx, "GET", apiUrl, nil)
		if request2Error != nil {
			return nil, request2Error
		}
		request2.Header = request.Header.Clone()
		response, fetchError = scraper.webFetcher.Do(request2)
		if fetchError != nil {
			return nil, fetchError
		}
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api returned status %d", response.StatusCode)
	}

	var apiResponse nitoriApiResponse
	if decodeError := DecodeJSONBody(response.Body, &apiResponse); decodeError != nil {
		return nil, decodeError
	}

	if apiResponse.SkuData.Name == "" {
		return nil, fmt.Errorf("api returned empty product data")
	}

	summary := domain.NewPageSummary(targetUrl)
	summary.SetTitle(apiResponse.SkuData.Name)
	summary.SetSiteName("ニトリネット")
	if len(apiResponse.SkuData.MediasList) > 0 {
		summary.SetThumbnail(ResolveRelativeUrl(targetUrl, apiResponse.SkuData.MediasList[0].URL))
		summary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	description := StripHtmlTags(apiResponse.SkuData.CatchCopy)
	if apiResponse.Price.Value > 0 {
		if description != "" {
			description += " | "
		}
		description += fmt.Sprintf("価格: ¥%s", FormatPriceWithComma(apiResponse.Price.Value))
	}
	summary.SetDescription(description)

	summary.Finalize()
	if !summary.HasPreviewContent() {
		return nil, nil
	}
	return summary, nil
}

func (scraper *NitoriScraper) scrapeViaHtml(ctx context.Context, targetUrl string) (*domain.PageSummary, error) {
	htmlCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	response, fetchError := scraper.webFetcher.Fetch(htmlCtx, targetUrl)
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	if ok, statusError := checkResponseStatus(response); !ok {
		return nil, statusError
	}

	finalURL := targetUrl
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}

	document, parseError := BuildDocumentFromResponse(response)
	if parseError != nil {
		return nil, parseError
	}

	metadata := BuildDocumentMetadata(document)
	pageSummary := domain.NewPageSummary(finalURL)
	pageSummary.SetSiteName("ニトリネット")

	title := strings.TrimSpace(document.Find(".p-product-name").First().Text())
	if title == "" {
		title = metadata.OpenGraphTitle()
	}
	pageSummary.SetTitle(title)

	image := resolveNitoriImage(document, finalURL, metadata)
	pageSummary.SetThumbnail(image)
	if image != "" {
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	pageSummary.SetDescription(metadata.OpenGraphDescription())
	pageSummary.SetIcon(ResolveRelativeUrl(finalURL, metadata.Icon()))

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func firstNonEmpty(extractors ...func() string) string {
	for _, ext := range extractors {
		if s := ext(); s != "" {
			return s
		}
	}
	return ""
}

func resolveNitoriImage(document *goquery.Document, baseUrl string, metadata *DocumentMetadata) string {
	image := firstNonEmpty(
		func() string { return metadata.OpenGraphImage() },
		func() string { return extractLazyImage(document.Find(".p-product-image img").First()) },
		func() string { return extractLazyImage(document.Find(".ph-item-img--main img").First()) },
		func() string { return extractLazyImage(document.Find(".p-introduction-block img").First()) },
		func() string { return extractLazyImage(document.Find(".p-hero img").First()) },
		func() string { return extractLazyImage(document.Find(".p-product-image-block img").First()) },
		func() string { return extractLazyImage(document.Find(".p-product-slider img").First()) },
		func() string { return extractLazyImage(document.Find(".itemImg img").First()) },
		func() string { return extractLazyImage(document.Find(".c-product-gallery img").First()) },
	)
	return ResolveRelativeUrl(baseUrl, image)
}
