package domain

import (
	"net/url"
	"path"
	"strings"
	"unicode"
)

const (
	MaxDataUrlLength     = 10 * 1024
	MaxResourceUrlLength = 8 * 1024
	MaxTitleRunes        = 100
	MaxDescriptionRunes  = 300
	MaxSiteNameRunes     = 100
	MaxMediaCount        = 4
	MaxMediaInputCount   = 20
)

const (
	ThumbnailStyleSummary = "summary"
	ThumbnailStyleLarge   = "summary_large_image"
)

var allowedPlayerPermissions = map[string]bool{
	"autoplay":           true,
	"clipboard-write":    true,
	"fullscreen":         true,
	"encrypted-media":    true,
	"picture-in-picture": true,
	"web-share":          true,
}

type PlayerInfo struct {
	Url    *string  `json:"url,omitempty"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Allow  []string `json:"allow,omitempty"`
}

type PageSummary struct {
	Title          string      `json:"title"`
	Icon           string      `json:"icon,omitempty"`
	Sitename       string      `json:"sitename"`
	Thumbnail      string      `json:"thumbnail,omitempty"`
	ThumbnailStyle *string     `json:"thumbnailStyle"`
	Description    string      `json:"description"`
	Url            string      `json:"url"`
	Sensitive      bool        `json:"sensitive,omitempty"`
	Medias         []string    `json:"medias"`
	Player         *PlayerInfo `json:"player,omitempty"`
}

func NewPageSummary(targetUrl string) *PageSummary {
	return &PageSummary{
		Url:    targetUrl,
		Medias: []string{},
	}
}

func (summary *PageSummary) Clone() *PageSummary {
	if summary == nil {
		return nil
	}
	cloned := *summary
	cloned.Medias = append([]string(nil), summary.Medias...)
	if summary.ThumbnailStyle != nil {
		thumbnailStyle := *summary.ThumbnailStyle
		cloned.ThumbnailStyle = &thumbnailStyle
	}
	if summary.Player != nil {
		playerCopy := *summary.Player
		if summary.Player.Url != nil {
			playerUrl := *summary.Player.Url
			playerCopy.Url = &playerUrl
		}
		playerCopy.Allow = append([]string(nil), summary.Player.Allow...)
		cloned.Player = &playerCopy
	}
	return &cloned
}

func (summary *PageSummary) SetTitle(title string) {
	summary.Title = cleanText(title, MaxTitleRunes)
}

func (summary *PageSummary) SetDescription(description string) {
	summary.Description = cleanText(description, MaxDescriptionRunes)
}

func (summary *PageSummary) SetIcon(icon string) {
	sanitized := sanitizeIconUrl(icon)
	if sanitized != "" {
		summary.Icon = sanitized
	}
}

func (summary *PageSummary) SetThumbnail(thumbnail string) {
	sanitized := sanitizeImageUrl(thumbnail)
	if sanitized != "" {
		summary.Thumbnail = sanitized
	}
}

func (summary *PageSummary) SetThumbnailStyle(thumbnailStyle string) {
	switch thumbnailStyle {
	case ThumbnailStyleSummary, ThumbnailStyleLarge:
		style := thumbnailStyle
		summary.ThumbnailStyle = &style
	default:
		summary.ThumbnailStyle = nil
	}
}

func (summary *PageSummary) SetSiteName(siteName string) {
	summary.Sitename = cleanText(siteName, MaxSiteNameRunes)
}

func (summary *PageSummary) SetPlayer(playerUrl string, width, height int) {
	sanitized := sanitizePlayerUrl(playerUrl)
	if sanitized == "" {
		summary.Player = nil
		return
	}
	if summary.Player == nil {
		summary.Player = &PlayerInfo{}
	}
	summary.Player.Url = &sanitized
	summary.Player.Width = width
	summary.Player.Height = height
}

func (summary *PageSummary) SetPlayerAllow(allow []string) {
	if summary.Player == nil {
		summary.Player = &PlayerInfo{}
	}
	summary.Player.Allow = filterPlayerPermissions(allow)
}

func (summary *PageSummary) Finalize() {
	summary.Title = cleanText(summary.Title, MaxTitleRunes)
	summary.Description = cleanText(summary.Description, MaxDescriptionRunes)
	summary.Sitename = cleanText(summary.Sitename, MaxSiteNameRunes)
	summary.Url = sanitizeHttpUrl(summary.Url)
	summary.Icon = sanitizeIconUrl(summary.Icon)
	summary.Thumbnail = sanitizeImageUrl(summary.Thumbnail)

	if summary.Player == nil {
		summary.Player = &PlayerInfo{}
	} else {
		if summary.Player.Url != nil {
			sanitized := sanitizePlayerUrl(*summary.Player.Url)
			if sanitized == "" {
				summary.Player.Url = nil
			} else {
				summary.Player.Url = &sanitized
			}
		}
		summary.Player.Allow = filterPlayerPermissions(summary.Player.Allow)
		if summary.Player.Url == nil {
			summary.Player.Allow = nil
		}
	}

	summary.ensureMediasConsistency()

	if summary.Sitename == "" {
		summary.Sitename = hostnameFromUrl(summary.Url)
	}
	hasOtherContent := summary.Description != "" || summary.Thumbnail != "" || len(summary.Medias) > 0 ||
		(summary.Player != nil && summary.Player.Url != nil)
	if summary.Title == "" && hasOtherContent {
		summary.Title = summary.Sitename
	}
	if summary.Description == summary.Title {
		summary.Description = ""
	}

	if summary.ThumbnailStyle != nil && summary.Thumbnail == "" {
		summary.ThumbnailStyle = nil
	}
	if summary.ThumbnailStyle != nil {
		switch *summary.ThumbnailStyle {
		case ThumbnailStyleSummary, ThumbnailStyleLarge:
		default:
			summary.ThumbnailStyle = nil
		}
	}
}

func (summary *PageSummary) HasPreviewContent() bool {
	if summary == nil {
		return false
	}
	if strings.TrimSpace(summary.Title) != "" {
		return true
	}
	if strings.TrimSpace(summary.Description) != "" {
		return true
	}
	if strings.TrimSpace(summary.Thumbnail) != "" {
		return true
	}
	for _, media := range summary.Medias {
		if strings.TrimSpace(media) != "" {
			return true
		}
	}
	if summary.Player != nil && summary.Player.Url != nil && strings.TrimSpace(*summary.Player.Url) != "" {
		return true
	}
	return false
}

func (summary *PageSummary) ensureMediasConsistency() {
	summary.Medias = sanitizeImageList(summary.Medias)
	if summary.Thumbnail == "" {
		return
	}
	for _, existingMedia := range summary.Medias {
		if existingMedia == summary.Thumbnail {
			return
		}
	}
	summary.Medias = append([]string{summary.Thumbnail}, summary.Medias...)
	if len(summary.Medias) > MaxMediaCount {
		summary.Medias = summary.Medias[:MaxMediaCount]
	}
}

func sanitizeImageList(medias []string) []string {
	sanitizedMedias := []string{}
	seen := map[string]bool{}
	for index, media := range medias {
		if index >= MaxMediaInputCount || len(sanitizedMedias) >= MaxMediaCount {
			break
		}
		sanitized := sanitizeImageUrl(media)
		if sanitized == "" || seen[sanitized] {
			continue
		}
		seen[sanitized] = true
		sanitizedMedias = append(sanitizedMedias, sanitized)
	}
	return sanitizedMedias
}

func SanitizeUrl(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\t") {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		if isSafeDataImageUrl(trimmed) {
			return trimmed
		}
		return ""
	}
	return sanitizeHttpUrl(trimmed)
}

func sanitizeHttpUrl(rawUrl string) string {
	trimmed := strings.TrimSpace(rawUrl)
	if trimmed == "" || len(trimmed) > MaxResourceUrlLength || strings.ContainsAny(trimmed, "\r\n\t") {
		return ""
	}
	parsedUrl, parseError := url.Parse(trimmed)
	if parseError != nil || parsedUrl.Hostname() == "" || parsedUrl.User != nil {
		return ""
	}
	scheme := strings.ToLower(parsedUrl.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	return trimmed
}

func sanitizeImageUrl(rawUrl string) string {
	sanitized := sanitizeHttpUrl(rawUrl)
	if sanitized == "" {
		return ""
	}
	if !isThumbnailableUrl(sanitized) {
		return ""
	}
	return sanitized
}

func sanitizeIconUrl(rawUrl string) string {
	trimmed := strings.TrimSpace(rawUrl)
	if strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		if isSafeDataImageUrl(trimmed) {
			return trimmed
		}
		return ""
	}
	return sanitizeHttpUrl(trimmed)
}

func sanitizePlayerUrl(rawUrl string) string {
	return sanitizeHttpUrl(rawUrl)
}

func isSafeDataImageUrl(rawUrl string) bool {
	lowered := strings.ToLower(rawUrl)
	return strings.HasPrefix(lowered, "data:image/") && len(rawUrl) <= MaxDataUrlLength
}

func isThumbnailableUrl(rawUrl string) bool {
	parsedUrl, parseError := url.Parse(rawUrl)
	if parseError != nil {
		return false
	}
	extension := strings.ToLower(path.Ext(parsedUrl.Path))
	return extension != ".ico" && extension != ".cur"
}

func filterPlayerPermissions(allow []string) []string {
	filtered := []string{}
	seen := map[string]bool{}
	for _, permission := range allow {
		normalized := strings.ToLower(strings.TrimSpace(permission))
		if !allowedPlayerPermissions[normalized] || seen[normalized] {
			continue
		}
		seen[normalized] = true
		filtered = append(filtered, normalized)
	}
	return filtered
}

func cleanText(input string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}

	runes := make([]rune, 0, maxRunes)
	pendingSpace := false
	truncated := false

	for _, character := range input {
		if unicode.IsSpace(character) {
			if len(runes) > 0 {
				pendingSpace = true
			}
			continue
		}
		if len(runes) >= maxRunes {
			truncated = true
			break
		}
		if pendingSpace {
			runes = append(runes, ' ')
			pendingSpace = false
			if len(runes) >= maxRunes {
				truncated = true
				break
			}
		}
		runes = append(runes, character)
	}

	if truncated {
		if maxRunes == 1 {
			return string(runes[:1])
		}
		return string(runes[:maxRunes-1]) + "…"
	}
	return string(runes)
}

func hostnameFromUrl(rawUrl string) string {
	parsedUrl, parseError := url.Parse(rawUrl)
	if parseError != nil {
		return ""
	}
	return strings.ToLower(parsedUrl.Hostname())
}
