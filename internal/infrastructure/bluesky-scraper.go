package infrastructure

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type BlueskyScraper struct {
	webFetcher *WebFetcher
}

type blueskyIdentityResponse struct {
	Did string `json:"did"`
}

type blueskyThreadResponse struct {
	Thread struct {
		Post blueskyPost `json:"post"`
	} `json:"thread"`
}

type blueskyPost struct {
	Author struct {
		Did         string `json:"did"`
		Handle      string `json:"handle"`
		DisplayName string `json:"displayName"`
	} `json:"author"`
	Record struct {
		Text string `json:"text"`
	} `json:"record"`
	Embed blueskyEmbed `json:"embed"`
}

type blueskyEmbed struct {
	Type      string          `json:"$type"`
	Images    []blueskyImage  `json:"images"`
	Thumbnail string          `json:"thumbnail"`
	External  blueskyExternal `json:"external"`
	Media     *blueskyEmbed   `json:"media"`
}

type blueskyImage struct {
	Thumb    string `json:"thumb"`
	Fullsize string `json:"fullsize"`
	Alt      string `json:"alt"`
}

type blueskyExternal struct {
	Uri         string `json:"uri"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Thumb       string `json:"thumb"`
}

func NewBlueskyScraper(webFetcher *WebFetcher) *BlueskyScraper {
	return &BlueskyScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *BlueskyScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsBluesky()
}

func (scraper *BlueskyScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	actor, recordKey, isPost := parseBlueskyPostPath(target.Path())
	if isPost {
		summary, apiError := scraper.scrapeViaApi(scrapeCtx, target.RawURL(), actor, recordKey)
		if apiError == nil && summary != nil {
			return summary, nil
		}
	}

	return scraper.scrapeViaOg(scrapeCtx, target, actor, recordKey, isPost)
}

func parseBlueskyPostPath(path string) (string, string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 4 || parts[0] != "profile" || parts[2] != "post" {
		return "", "", false
	}
	actor := parts[1]
	recordKey := parts[3]
	if actor == "" || actor == "." || actor == ".." || strings.ContainsAny(actor, "/?#\\") {
		return "", "", false
	}
	if !isSafeIdentifier(recordKey) {
		return "", "", false
	}
	return actor, recordKey, true
}

func (scraper *BlueskyScraper) scrapeViaApi(ctx context.Context, rawURL string, actor string, recordKey string) (*domain.PageSummary, error) {
	did := actor
	if !strings.HasPrefix(actor, "did:") {
		var identity blueskyIdentityResponse
		resolveURL := fmt.Sprintf("https://public.api.bsky.app/xrpc/com.atproto.identity.resolveHandle?handle=%s", url.QueryEscape(actor))
		if resolveError := scraper.webFetcher.FetchJSON(ctx, resolveURL, &identity); resolveError != nil {
			return nil, resolveError
		}
		did = identity.Did
	}
	if did == "" {
		return nil, fmt.Errorf("failed to resolve bluesky identity")
	}

	var thread blueskyThreadResponse
	threadURI := fmt.Sprintf("at://%s/app.bsky.feed.post/%s", did, recordKey)
	threadURL := fmt.Sprintf("https://public.api.bsky.app/xrpc/app.bsky.feed.getPostThread?uri=%s&depth=0&parentHeight=0", url.QueryEscape(threadURI))
	if fetchError := scraper.webFetcher.FetchJSON(ctx, threadURL, &thread); fetchError != nil {
		return nil, fetchError
	}

	post := thread.Thread.Post
	if post.Record.Text == "" && len(post.Embed.Images) == 0 {
		return nil, fmt.Errorf("empty bluesky post")
	}

	pageSummary := domain.NewPageSummary(rawURL)
	title := post.Author.DisplayName
	if title == "" {
		title = "@" + post.Author.Handle
	} else {
		title = fmt.Sprintf("%s (@%s)", title, post.Author.Handle)
	}
	pageSummary.SetTitle(title)
	pageSummary.SetDescription(post.Record.Text)
	pageSummary.SetSiteName("Bluesky")
	pageSummary.SetIcon("https://bsky.app/static/favicon-32x32.png")

	embed := post.Embed
	if embed.Type == "app.bsky.embed.recordWithMedia#view" && embed.Media != nil && embed.Media.Type != "" {
		embed = *embed.Media
	}

	applyBlueskyEmbed(pageSummary, embed)

	pageSummary.SetPlayer(fmt.Sprintf("https://embed.bsky.app/embed/%s/app.bsky.feed.post/%s", url.PathEscape(did), url.PathEscape(recordKey)), 0, 600)
	pageSummary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func applyBlueskyEmbed(pageSummary *domain.PageSummary, embed blueskyEmbed) {
	switch embed.Type {
	case "app.bsky.embed.images#view":
		for _, image := range embed.Images {
			imageURL := image.Fullsize
			if imageURL == "" {
				imageURL = image.Thumb
			}
			pageSummary.Medias = append(pageSummary.Medias, imageURL)
		}
		if len(embed.Images) > 0 {
			first := embed.Images[0]
			thumbnail := first.Fullsize
			if thumbnail == "" {
				thumbnail = first.Thumb
			}
			pageSummary.SetThumbnail(thumbnail)
			pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
		}
	case "app.bsky.embed.video#view":
		pageSummary.SetThumbnail(embed.Thumbnail)
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	case "app.bsky.embed.external#view":
		pageSummary.SetThumbnail(embed.External.Thumb)
		if pageSummary.Description == "" {
			pageSummary.SetDescription(embed.External.Description)
		}
	}
}

func (scraper *BlueskyScraper) scrapeViaOg(ctx context.Context, target *domain.ScrapeTarget, actor string, recordKey string, isPost bool) (*domain.PageSummary, error) {
	response, fetchError := scraper.webFetcher.FetchAsBot(ctx, target.RawURL())
	if fetchError != nil {
		return nil, fetchError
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
	pageSummary.SetSiteName("Bluesky")

	if strings.Contains(pageSummary.Thumbnail, "/avatar_thumbnail/") || strings.Contains(pageSummary.Thumbnail, "/avatar/") {
		if pageSummary.Icon == "" {
			pageSummary.SetIcon(pageSummary.Thumbnail)
		}
		pageSummary.Thumbnail = ""
	}
	if pageSummary.Icon == "" {
		pageSummary.SetIcon("https://bsky.app/static/favicon-32x32.png")
	}

	if isPost && strings.HasPrefix(actor, "did:") {
		pageSummary.SetPlayer(fmt.Sprintf("https://embed.bsky.app/embed/%s/app.bsky.feed.post/%s", url.PathEscape(actor), url.PathEscape(recordKey)), 0, 600)
		pageSummary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}
