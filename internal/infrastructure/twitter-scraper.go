package infrastructure

import (
	"context"
	"fmt"
	"html"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type TwitterScraper struct {
	webFetcher *WebFetcher
}

type fxTwitterResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Tweet   struct {
		Text   string `json:"text"`
		Author struct {
			Name       string `json:"name"`
			ScreenName string `json:"screen_name"`
		} `json:"author"`
		Media struct {
			Videos []struct {
				Url          string `json:"url"`
				ThumbnailUrl string `json:"thumbnail_url"`
				Width        int    `json:"width"`
				Height       int    `json:"height"`
			} `json:"videos"`
			Photos []struct {
				Url string `json:"url"`
			} `json:"photos"`
		} `json:"media"`
	} `json:"tweet"`
}

func NewTwitterScraper(webFetcher *WebFetcher) *TwitterScraper {
	return &TwitterScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *TwitterScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsTwitter()
}

func (scraper *TwitterScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if isTwitterStatusPath(target.Path()) {
		summary, err := scraper.scrapeViaFxTwitter(scrapeCtx, target)
		if err == nil && summary != nil {
			return summary, nil
		}
		log.Printf("fxtwitter failed for %s: %v, falling back to OGP scraping", target.RawURL(), err)
	}

	return scraper.scrapeViaOGP(scrapeCtx, target)
}

func isTwitterStatusPath(urlPath string) bool {
	parts := strings.Split(strings.Trim(urlPath, "/"), "/")
	if len(parts) < 3 {
		return false
	}
	for _, part := range parts {
		if !isSafePathSegment(part) {
			return false
		}
	}
	return parts[len(parts)-2] == "status" && isDigits(parts[len(parts)-1])
}

func (scraper *TwitterScraper) scrapeViaFxTwitter(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	apiUrl := fmt.Sprintf("https://api.fxtwitter.com%s", target.Path())

	response, fetchError := scraper.webFetcher.FetchAsBot(ctx, apiUrl)
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	var data fxTwitterResponse
	if decodeError := DecodeJSONBody(response.Body, &data); decodeError != nil {
		return nil, decodeError
	}

	if data.Code != 200 {
		return nil, fmt.Errorf("fxtwitter api returned error: %s", data.Message)
	}

	pageSummary := domain.NewPageSummary(target.RawURL())

	title := "@" + data.Tweet.Author.ScreenName
	if data.Tweet.Author.Name != "" {
		title = fmt.Sprintf("%s (@%s)", html.UnescapeString(data.Tweet.Author.Name), data.Tweet.Author.ScreenName)
	}
	pageSummary.SetTitle(title)
	pageSummary.SetDescription(html.UnescapeString(data.Tweet.Text))
	pageSummary.SetSiteName("X (formerly Twitter)")
	pageSummary.SetIcon("https://abs.twimg.com/favicons/twitter.3.ico")

	if len(data.Tweet.Media.Videos) > 0 {
		video := data.Tweet.Media.Videos[0]
		pageSummary.SetThumbnail(video.ThumbnailUrl)
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	} else if len(data.Tweet.Media.Photos) > 0 {
		for _, photo := range data.Tweet.Media.Photos {
			pageSummary.Medias = append(pageSummary.Medias, photo.Url)
		}
		pageSummary.SetThumbnail(data.Tweet.Media.Photos[0].Url)
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func (scraper *TwitterScraper) scrapeViaOGP(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	response, fetchError := scraper.webFetcher.FetchAsFacebookBot(scrapeCtx, target.RawURL())
	if fetchError != nil {
		response, fetchError = scraper.webFetcher.FetchAsBot(scrapeCtx, target.RawURL())
		if fetchError != nil {
			return nil, fetchError
		}
	}
	if response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusServiceUnavailable {
		discardResponse(response)
		if delayError := waitBeforeBotRetry(scrapeCtx); delayError != nil {
			return nil, delayError
		}
		response, fetchError = scraper.webFetcher.FetchAsBot(scrapeCtx, target.RawURL())
		if fetchError != nil {
			return nil, fetchError
		}
	}
	defer response.Body.Close()

	if ok, statusError := checkResponseStatus(response); !ok {
		return nil, statusError
	}

	document, parseError := BuildDocumentFromResponse(response)
	if parseError != nil {
		return nil, parseError
	}

	metadata := BuildDocumentMetadata(document)
	pageSummary := domain.NewPageSummary(target.RawURL())
	applyOpenGraphMetadata(pageSummary, metadata, target.RawURL())
	pageSummary.SetSiteName("X (formerly Twitter)")

	if strings.Contains(pageSummary.Thumbnail, "/profile_images/") {
		if pageSummary.Icon == "" {
			pageSummary.SetIcon(pageSummary.Thumbnail)
		}
		pageSummary.Thumbnail = ""
	}
	if pageSummary.Icon == "" {
		pageSummary.SetIcon("https://abs.twimg.com/favicons/twitter.3.ico")
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
