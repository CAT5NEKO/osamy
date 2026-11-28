package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type SpotifyScraper struct {
	webFetcher *WebFetcher
}

const (
	spotifyEmbedBaseURL = "https://open.spotify.com/embed"
	spotifyIconURL      = "https://open.spotifycdn.com/cdn/images/favicon32.b64ecc03.png"
)

type spotifyNextData struct {
	Props struct {
		PageProps struct {
			State struct {
				Data struct {
					Entity struct {
						Name    string `json:"name"`
						Title   string `json:"title"`
						Type    string `json:"type"`
						Artists []struct {
							Name string `json:"name"`
							URI  string `json:"uri"`
						} `json:"artists"`
						VisualIdentity struct {
							Image []struct {
								Url       string `json:"url"`
								MaxWidth  int    `json:"maxWidth"`
								MaxHeight int    `json:"maxHeight"`
							} `json:"image"`
						} `json:"visualIdentity"`
					} `json:"entity"`
				} `json:"data"`
			} `json:"state"`
		} `json:"pageProps"`
	} `json:"props"`
}

func NewSpotifyScraper(webFetcher *WebFetcher) *SpotifyScraper {
	return &SpotifyScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *SpotifyScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return target.IsSpotify()
}

func (scraper *SpotifyScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	kind, id, parseError := parseSpotifyContent(target.Path())
	if parseError != nil && target.Hostname() == "spotify.link" {
		redirectResponse, redirectError := scraper.webFetcher.Fetch(scrapeCtx, target.RawURL())
		if redirectError != nil {
			return nil, redirectError
		}
		defer redirectResponse.Body.Close()
		if redirectResponse.Request != nil && redirectResponse.Request.URL != nil {
			kind, id, parseError = parseSpotifyContent(redirectResponse.Request.URL.Path)
		}
	}
	if parseError != nil {
		return nil, parseError
	}

	pageSummary := domain.NewPageSummary(target.RawURL())
	pageSummary.SetTitle("Spotify")
	pageSummary.SetSiteName("Spotify")
	pageSummary.SetIcon(spotifyIconURL)
	pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)

	playerURL := fmt.Sprintf("%s/%s/%s?utm_source=generator", spotifyEmbedBaseURL, kind, id)
	pageSummary.SetPlayer(playerURL, 0, spotifyEmbedHeight(kind))
	pageSummary.SetPlayerAllow([]string{"autoplay", "clipboard-write", "encrypted-media", "fullscreen", "picture-in-picture"})

	embedFetchURL := fmt.Sprintf("%s/%s/%s", spotifyEmbedBaseURL, kind, id)
	response, fetchError := scraper.webFetcher.Fetch(scrapeCtx, embedFetchURL)
	if fetchError == nil {
		defer response.Body.Close()
		updateSpotifySummary(pageSummary, response)
	}

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func parseSpotifyContent(urlPath string) (string, string, error) {
	pathParts := strings.Split(strings.Trim(urlPath, "/"), "/")
	if len(pathParts) < 2 {
		return "", "", fmt.Errorf("unsupported spotify url format")
	}

	kind := pathParts[0]
	id := pathParts[1]
	if strings.HasPrefix(kind, "intl-") {
		if len(pathParts) < 3 {
			return "", "", fmt.Errorf("unsupported spotify url format")
		}
		kind = pathParts[1]
		id = pathParts[2]
	}

	validKinds := map[string]bool{
		"track":    true,
		"album":    true,
		"playlist": true,
		"show":     true,
		"episode":  true,
		"artist":   true,
	}
	if !validKinds[kind] {
		return "", "", fmt.Errorf("unsupported spotify content type: %s", kind)
	}
	if !isSafeIdentifier(id) {
		return "", "", fmt.Errorf("invalid spotify content id")
	}

	return kind, id, nil
}

func spotifyEmbedHeight(kind string) int {
	if kind == "track" {
		return 152
	}
	return 352
}

func updateSpotifySummary(pageSummary *domain.PageSummary, response *http.Response) {
	document, err := BuildDocumentFromResponse(response)
	if err != nil {
		return
	}

	nextDataStr := strings.TrimSpace(document.Find("#__NEXT_DATA__").Text())
	if nextDataStr == "" || len(nextDataStr) > MaxJSONResponseBodySize*2 {
		return
	}

	var nextData spotifyNextData
	if err := json.Unmarshal([]byte(nextDataStr), &nextData); err != nil {
		return
	}

	entity := nextData.Props.PageProps.State.Data.Entity
	title := entity.Name
	if title == "" {
		title = entity.Title
	}
	if title != "" {
		pageSummary.SetTitle(title)
	}
	if len(entity.Artists) > 0 {
		names := make([]string, len(entity.Artists))
		for index, artist := range entity.Artists {
			names[index] = artist.Name
		}
		pageSummary.SetDescription(strings.Join(names, ", "))
	}

	images := entity.VisualIdentity.Image
	if len(images) > 0 {
		largest := images[0]
		for _, image := range images[1:] {
			if image.MaxWidth*image.MaxHeight > largest.MaxWidth*largest.MaxHeight {
				largest = image
			}
		}
		pageSummary.SetThumbnail(largest.Url)
	}
}
