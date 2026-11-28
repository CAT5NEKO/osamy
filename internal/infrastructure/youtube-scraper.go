package infrastructure

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

type YouTubeScraper struct {
	webFetcher *WebFetcher
}

type oEmbedResponse struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	ProviderName string `json:"provider_name"`
	ThumbnailUrl string `json:"thumbnail_url"`
	Html         string `json:"html"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
}

func NewYouTubeScraper(webFetcher *WebFetcher) *YouTubeScraper {
	return &YouTubeScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *YouTubeScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsYouTube()
}

func (scraper *YouTubeScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	oEmbedUrl := fmt.Sprintf("https://www.youtube.com/oembed?url=%s&format=json&maxwidth=600", url.QueryEscape(target.RawURL()))
	response, fetchError := scraper.webFetcher.Fetch(scrapeCtx, oEmbedUrl)
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	if ok, statusError := checkResponseStatus(response); !ok {
		return nil, statusError
	}

	var data oEmbedResponse
	if decodeError := DecodeJSONBody(response.Body, &data); decodeError != nil {
		return nil, decodeError
	}

	pageSummary := domain.NewPageSummary(target.RawURL())
	pageSummary.SetTitle(data.Title)
	pageSummary.SetDescription(data.AuthorName)
	pageSummary.SetThumbnail(data.ThumbnailUrl)
	pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	pageSummary.SetSiteName(data.ProviderName)
	pageSummary.SetIcon("https://www.youtube.com/favicon.ico")

	document, parseError := goquery.NewDocumentFromReader(strings.NewReader(data.Html))
	if parseError == nil {
		playerUrl := document.Find("iframe").AttrOr("src", "")
		if playerUrl != "" {
			if strings.HasPrefix(playerUrl, "//") {
				playerUrl = "https:" + playerUrl
			}
			width := data.Width
			height := data.Height
			if width < 480 {
				width = 600
				height = 338
			}
			pageSummary.SetPlayer(playerUrl, width, height)
			pageSummary.SetPlayerAllow([]string{"autoplay", "clipboard-write", "encrypted-media", "fullscreen", "picture-in-picture", "web-share"})
		}
	} else {
		log.Printf("Failed to parse oEmbed HTML: %v", parseError)
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
