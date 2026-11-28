package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type RedditScraper struct {
	webFetcher *WebFetcher
}

type redditListing struct {
	Data struct {
		Children []struct {
			Kind string     `json:"kind"`
			Data redditPost `json:"data"`
		} `json:"children"`
	} `json:"data"`
}

type redditPost struct {
	Title     string `json:"title"`
	Selftext  string `json:"selftext"`
	Body      string `json:"body"`
	Thumbnail string `json:"thumbnail"`
	Subreddit string `json:"subreddit"`
	Author    string `json:"author"`
	Preview   struct {
		Images []struct {
			Source struct {
				Url string `json:"url"`
			} `json:"source"`
		} `json:"images"`
	} `json:"preview"`
}

func NewRedditScraper(webFetcher *WebFetcher) *RedditScraper {
	return &RedditScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *RedditScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsReddit()
}

func (scraper *RedditScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	jsonPath := target.Path()
	if target.Hostname() == "redd.it" {
		redirectResponse, redirectError := scraper.webFetcher.Fetch(scrapeCtx, target.RawURL())
		if redirectError != nil {
			return nil, redirectError
		}
		defer redirectResponse.Body.Close()
		if redirectResponse.Request != nil && redirectResponse.Request.URL != nil {
			jsonPath = redirectResponse.Request.URL.Path
		}
	}
	jsonPath = strings.TrimSuffix(jsonPath, "/")
	if jsonPath == "" {
		jsonPath = "/"
	}
	encodedPath, pathOK := encodeSafePath(jsonPath)
	if !pathOK {
		return nil, fmt.Errorf("invalid reddit path")
	}
	apiURL := fmt.Sprintf("https://www.reddit.com/%s.json?limit=1&raw_json=1", encodedPath)

	var raw json.RawMessage
	if fetchError := scraper.webFetcher.FetchJSON(scrapeCtx, apiURL, &raw); fetchError != nil {
		return nil, fetchError
	}

	post, parseError := parseRedditPost(raw)
	if parseError != nil {
		return nil, parseError
	}

	pageSummary := domain.NewPageSummary(target.RawURL())
	pageSummary.SetTitle(html.UnescapeString(post.Title))
	if pageSummary.Title == "" {
		pageSummary.SetTitle(html.UnescapeString(post.Body))
	}
	description := post.Selftext
	if description == "" {
		description = post.Body
	}
	pageSummary.SetDescription(html.UnescapeString(description))
	pageSummary.SetSiteName("Reddit")
	pageSummary.SetIcon("https://www.reddit.com/favicon.ico")

	thumbnail := ""
	if len(post.Preview.Images) > 0 {
		thumbnail = post.Preview.Images[0].Source.Url
	}
	if thumbnail == "" && strings.HasPrefix(post.Thumbnail, "http") {
		thumbnail = post.Thumbnail
	}
	if thumbnail != "" {
		pageSummary.SetThumbnail(html.UnescapeString(thumbnail))
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func parseRedditPost(raw json.RawMessage) (*redditPost, error) {
	var listing redditListing
	if unmarshalError := json.Unmarshal(raw, &listing); unmarshalError == nil {
		if post, ok := firstRedditPost(listing); ok {
			return post, nil
		}
	}

	var listings []redditListing
	if unmarshalError := json.Unmarshal(raw, &listings); unmarshalError != nil {
		return nil, unmarshalError
	}
	for _, listing := range listings {
		if post, ok := firstRedditPost(listing); ok {
			return post, nil
		}
	}

	return nil, fmt.Errorf("reddit post not found")
}

func firstRedditPost(listing redditListing) (*redditPost, bool) {
	for _, child := range listing.Data.Children {
		if child.Kind == "t3" {
			return &child.Data, true
		}
	}
	return nil, false
}
