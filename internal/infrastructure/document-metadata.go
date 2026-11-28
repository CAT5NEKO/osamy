package infrastructure

import (
	"encoding/json"
	"strings"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

const (
	MaxJSONLDScripts    = 8
	MaxJSONLDBytes      = 64 * 1024
	MaxJSONLDDepth      = 8
	MaxJSONLDNodes      = 1000
	MaxMetadataElements = 2000
)

type DocumentMetadata struct {
	propertyValues map[string]string
	nameValues     map[string]string
	itempropValues map[string]string
	linkValues     map[string]string
	linkRelOrder   []string
	title          string
	jsonLDImage    string
}

type jsonLDState struct {
	nodes int
}

func BuildDocumentMetadata(document *goquery.Document) *DocumentMetadata {
	metadata := &DocumentMetadata{
		propertyValues: make(map[string]string),
		nameValues:     make(map[string]string),
		itempropValues: make(map[string]string),
		linkValues:     make(map[string]string),
	}

	metaCount := 0
	document.Find("meta").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		metaCount++
		if metaCount > MaxMetadataElements {
			return false
		}
		content := strings.TrimSpace(selection.AttrOr("content", ""))
		if content == "" {
			return true
		}
		if property, exists := selection.Attr("property"); exists {
			key := strings.ToLower(strings.TrimSpace(property))
			if key != "" && metadata.propertyValues[key] == "" {
				metadata.propertyValues[key] = content
			}
		}
		if name, exists := selection.Attr("name"); exists {
			key := strings.ToLower(strings.TrimSpace(name))
			if key != "" && metadata.nameValues[key] == "" {
				metadata.nameValues[key] = content
			}
		}
		if itemprop, exists := selection.Attr("itemprop"); exists {
			key := strings.ToLower(strings.TrimSpace(itemprop))
			if key != "" && metadata.itempropValues[key] == "" {
				metadata.itempropValues[key] = content
			}
		}
		return true
	})

	linkCount := 0
	document.Find("link[rel]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		linkCount++
		if linkCount > MaxMetadataElements {
			return false
		}
		rel := strings.ToLower(strings.TrimSpace(selection.AttrOr("rel", "")))
		href := strings.TrimSpace(selection.AttrOr("href", ""))
		if rel == "" || href == "" {
			return true
		}
		metadata.linkRelOrder = append(metadata.linkRelOrder, rel)
		if metadata.linkValues[rel] == "" {
			metadata.linkValues[rel] = href
		}
		for _, token := range strings.Fields(rel) {
			if metadata.linkValues[token] == "" {
				metadata.linkValues[token] = href
			}
		}
		return true
	})

	metadata.title = strings.TrimSpace(document.Find("title").First().Text())
	metadata.jsonLDImage = extractJSONLDImage(document)

	return metadata
}

func (metadata *DocumentMetadata) Property(key string) string {
	return metadata.propertyValues[strings.ToLower(key)]
}

func (metadata *DocumentMetadata) Name(key string) string {
	return metadata.nameValues[strings.ToLower(key)]
}

func (metadata *DocumentMetadata) Itemprop(key string) string {
	return metadata.itempropValues[strings.ToLower(key)]
}

func (metadata *DocumentMetadata) Link(relationship string) string {
	return metadata.linkValues[strings.ToLower(relationship)]
}

func (metadata *DocumentMetadata) TitleText() string {
	return metadata.title
}

func (metadata *DocumentMetadata) JSONLDImage() string {
	return metadata.jsonLDImage
}

func (metadata *DocumentMetadata) OpenGraphTitle() string {
	return firstNonEmpty(
		func() string { return metadata.Property("og:title") },
		func() string { return metadata.Name("og:title") },
		func() string { return metadata.Name("twitter:title") },
		func() string { return metadata.Property("twitter:title") },
		func() string { return metadata.title },
	)
}

func (metadata *DocumentMetadata) OpenGraphDescription() string {
	return firstNonEmpty(
		func() string { return metadata.Property("og:description") },
		func() string { return metadata.Name("og:description") },
		func() string { return metadata.Name("twitter:description") },
		func() string { return metadata.Property("twitter:description") },
		func() string { return metadata.Name("description") },
	)
}

func (metadata *DocumentMetadata) OpenGraphImage() string {
	return firstNonEmpty(
		func() string { return metadata.Property("og:image") },
		func() string { return metadata.Property("og:image:secure_url") },
		func() string { return metadata.Property("og:image:url") },
		func() string { return metadata.Name("og:image") },
		func() string { return metadata.Name("og:image:secure_url") },
		func() string { return metadata.Name("og:image:url") },
		func() string { return metadata.Name("twitter:image") },
		func() string { return metadata.Name("twitter:image:src") },
		func() string { return metadata.Property("twitter:image") },
		func() string { return metadata.Itemprop("image") },
		func() string { return metadata.Link("image_src") },
		func() string { return metadata.Name("thumbnail") },
		func() string { return metadata.jsonLDImage },
	)
}

func (metadata *DocumentMetadata) OpenGraphSiteName() string {
	return firstNonEmpty(
		func() string { return metadata.Property("og:site_name") },
		func() string { return metadata.Name("og:site_name") },
		func() string { return metadata.Name("application-name") },
	)
}

func (metadata *DocumentMetadata) TwitterCard() string {
	return firstNonEmpty(
		func() string { return metadata.Name("twitter:card") },
		func() string { return metadata.Property("twitter:card") },
	)
}

func (metadata *DocumentMetadata) Icon() string {
	for _, relationship := range []string{"icon", "shortcut icon", "apple-touch-icon", "apple-touch-icon-precomposed", "mask-icon"} {
		if href := metadata.Link(relationship); href != "" {
			return href
		}
	}
	for _, relationship := range metadata.linkRelOrder {
		if strings.Contains(relationship, "icon") {
			if href := metadata.Link(relationship); href != "" {
				return href
			}
		}
	}
	return ""
}

func (metadata *DocumentMetadata) Player() (string, int, int) {
	twitterCard := strings.ToLower(metadata.TwitterCard())
	playerUrl := ""
	width := 0
	height := 0

	if twitterCard != domain.ThumbnailStyleLarge {
		playerUrl = firstNonEmpty(
			func() string { return metadata.Name("twitter:player") },
			func() string { return metadata.Property("twitter:player") },
		)
		width = parseMetaInt(metadata.Name("twitter:player:width"), metadata.Property("twitter:player:width"))
		height = parseMetaInt(metadata.Name("twitter:player:height"), metadata.Property("twitter:player:height"))
	}

	if playerUrl == "" {
		playerUrl = firstNonEmpty(
			func() string { return metadata.Property("og:video:url") },
			func() string { return metadata.Property("og:video:secure_url") },
			func() string { return metadata.Property("og:video") },
			func() string { return metadata.Name("og:video") },
		)
	}
	if width == 0 {
		width = parseMetaInt(metadata.Property("og:video:width"), metadata.Name("og:video:width"))
	}
	if height == 0 {
		height = parseMetaInt(metadata.Property("og:video:height"), metadata.Name("og:video:height"))
	}

	return playerUrl, width, height
}

func parseMetaInt(values ...string) int {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || strings.Contains(value, "%") {
			continue
		}
		number := 0
		for _, character := range value {
			if character < '0' || character > '9' {
				break
			}
			number = number*10 + int(character-'0')
			if number > 100000 {
				return 0
			}
		}
		if number > 0 {
			return number
		}
	}
	return 0
}

func applyOpenGraphMetadata(summary *domain.PageSummary, metadata *DocumentMetadata, baseUrl string) {
	summary.SetTitle(metadata.OpenGraphTitle())
	summary.SetDescription(metadata.OpenGraphDescription())

	thumbnail := metadata.OpenGraphImage()
	if thumbnail != "" {
		summary.SetThumbnail(ResolveRelativeUrl(baseUrl, thumbnail))
	}

	siteName := metadata.OpenGraphSiteName()
	if siteName == "ddinstagram" {
		siteName = "Instagram"
	}
	summary.SetSiteName(siteName)

	icon := metadata.Icon()
	if icon != "" {
		summary.SetIcon(ResolveRelativeUrl(baseUrl, icon))
	}

	twitterCard := strings.ToLower(metadata.TwitterCard())
	switch twitterCard {
	case domain.ThumbnailStyleLarge:
		summary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	case domain.ThumbnailStyleSummary:
		summary.SetThumbnailStyle(domain.ThumbnailStyleSummary)
	default:
		width := parseMetaInt(metadata.Property("og:image:width"), metadata.Name("og:image:width"))
		height := parseMetaInt(metadata.Property("og:image:height"), metadata.Name("og:image:height"))
		if width >= 600 && height >= 300 && width >= height {
			summary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
		}
	}

	playerUrl, width, height := metadata.Player()
	if playerUrl != "" {
		summary.SetPlayer(ResolveRelativeUrl(baseUrl, playerUrl), width, height)
		summary.SetPlayerAllow([]string{"autoplay", "clipboard-write", "encrypted-media", "fullscreen", "picture-in-picture", "web-share"})
	}
}

func extractJSONLDImage(document *goquery.Document) string {
	imageUrl := ""
	document.Find("script[type=\"application/ld+json\"]").EachWithBreak(func(index int, selection *goquery.Selection) bool {
		if index >= MaxJSONLDScripts {
			return false
		}
		payload := strings.TrimSpace(selection.Text())
		if payload == "" || len(payload) > MaxJSONLDBytes {
			return true
		}
		decoder := json.NewDecoder(strings.NewReader(payload))
		decoder.UseNumber()
		var value interface{}
		if decodeError := decoder.Decode(&value); decodeError != nil {
			return true
		}
		state := &jsonLDState{}
		imageUrl = findImageInJSONLD(value, 0, state)
		return imageUrl == ""
	})
	return imageUrl
}

func findImageInJSONLD(value interface{}, depth int, state *jsonLDState) string {
	if depth > MaxJSONLDDepth || state.nodes > MaxJSONLDNodes {
		return ""
	}
	state.nodes++

	switch typed := value.(type) {
	case map[string]interface{}:
		for _, key := range []string{"image", "thumbnailUrl", "logo"} {
			if imageValue, exists := typed[key]; exists {
				if url := extractImageValue(imageValue, depth+1, state); url != "" {
					return url
				}
			}
		}
		for _, key := range []string{"@graph", "mainEntity", "itemListElement", "subjectOf", "about"} {
			if nestedValue, exists := typed[key]; exists {
				if url := findImageInJSONLD(nestedValue, depth+1, state); url != "" {
					return url
				}
			}
		}
	case []interface{}:
		for _, item := range typed {
			if state.nodes > MaxJSONLDNodes {
				break
			}
			if url := findImageInJSONLD(item, depth+1, state); url != "" {
				return url
			}
		}
	case string:
		return strings.TrimSpace(typed)
	}

	return ""
}

func extractImageValue(value interface{}, depth int, state *jsonLDState) string {
	if depth > MaxJSONLDDepth || state.nodes > MaxJSONLDNodes {
		return ""
	}
	state.nodes++

	switch typed := value.(type) {
	case string:
		return typed
	case map[string]interface{}:
		for _, key := range []string{"url", "contentUrl", "thumbnailUrl"} {
			if rawUrl, exists := typed[key].(string); exists {
				return rawUrl
			}
		}
		return findImageInJSONLD(typed, depth+1, state)
	case []interface{}:
		for _, item := range typed {
			if url := extractImageValue(item, depth+1, state); url != "" {
				return url
			}
		}
	}
	return ""
}
