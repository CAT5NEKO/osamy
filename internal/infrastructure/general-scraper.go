package infrastructure

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
)

var errNoContent = errors.New("no content")

var botRetryBaseDelay = 200 * time.Millisecond

var allowedOEmbedHosts = []string{
	"youtube.com",
	"youtu.be",
	"vimeo.com",
	"soundcloud.com",
	"spotify.com",
	"apple.com",
	"flickr.com",
	"slideshare.net",
}

type GeneralScraper struct {
	webFetcher *WebFetcher
}

type generalOEmbedResponse struct {
	Type    string `json:"type"`
	Version string `json:"version"`
	Html    string `json:"html"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

func NewGeneralScraper(webFetcher *WebFetcher) *GeneralScraper {
	return &GeneralScraper{
		webFetcher: webFetcher,
	}
}

func (scraper *GeneralScraper) CanHandle(target *domain.ScrapeTarget) bool {
	return true
}

func (scraper *GeneralScraper) Scrape(ctx context.Context, target *domain.ScrapeTarget) (*domain.PageSummary, error) {
	scrapeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	fetchURL, useBotUserAgent, useFacebookBot := scraper.resolveFetchParameters(target)

	response, fetchError := scraper.fetch(scrapeCtx, fetchURL, useBotUserAgent, useFacebookBot)
	if fetchError != nil {
		return nil, fetchError
	}
	defer response.Body.Close()

	if !useBotUserAgent && !useFacebookBot && shouldRetryWithBot(response) {
		discardResponse(response)
		if delayError := waitBeforeBotRetry(scrapeCtx); delayError != nil {
			return nil, delayError
		}
		response, fetchError = scraper.webFetcher.FetchAsBot(scrapeCtx, fetchURL)
		if fetchError != nil {
			return nil, fetchError
		}
		defer response.Body.Close()
	}

	if statusError := responseStatusError(response); statusError != nil {
		if errors.Is(statusError, errNoContent) {
			return nil, nil
		}
		return nil, statusError
	}

	finalURL := target.RawURL()
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}

	sniffPrefix := make([]byte, 512)
	sniffLength, sniffError := io.ReadFull(response.Body, sniffPrefix)
	if sniffError != nil && sniffError != io.ErrUnexpectedEOF && sniffError != io.EOF {
		return nil, sniffError
	}
	sniffPrefix = sniffPrefix[:sniffLength]

	contentKind := DetectContentKind(response, finalURL, sniffPrefix)
	if contentKind != ContentKindHTML {
		return BuildFilePreviewSummary(finalURL, response, contentKind), nil
	}

	document, parseError := BuildDocumentFromReader(io.MultiReader(bytes.NewReader(sniffPrefix), response.Body), response.Header.Get("Content-Type"))
	if parseError != nil {
		return nil, parseError
	}

	metadata := BuildDocumentMetadata(document)
	pageSummary := domain.NewPageSummary(finalURL)
	applyOpenGraphMetadata(pageSummary, metadata, finalURL)
	scraper.applyServiceOverrides(scrapeCtx, pageSummary, metadata, target, finalURL)
	scraper.applyOEmbedPlayer(scrapeCtx, pageSummary, document, finalURL)

	pageSummary.Finalize()
	if !pageSummary.HasPreviewContent() {
		return nil, nil
	}
	return pageSummary, nil
}

func (scraper *GeneralScraper) fetch(ctx context.Context, url string, useBotUserAgent bool, useFacebookBot bool) (*http.Response, error) {
	if useFacebookBot {
		return scraper.webFetcher.FetchAsFacebookBot(ctx, url)
	}
	if useBotUserAgent {
		return scraper.webFetcher.FetchAsBot(ctx, url)
	}
	return scraper.webFetcher.Fetch(ctx, url)
}

func (scraper *GeneralScraper) applyServiceOverrides(ctx context.Context, summary *domain.PageSummary, metadata *DocumentMetadata, target *domain.ScrapeTarget, finalURL string) {
	if target.IsInstagram() {
		summary.SetSiteName("Instagram")
		summary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
		if embedURL := instagramEmbedUrl(finalURL); embedURL != "" {
			summary.SetPlayer(embedURL, 0, 600)
			summary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
		}
		return
	}

	if target.IsTikTok() {
		summary.SetSiteName("TikTok")
		summary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
		if embedURL := tiktokEmbedUrl(finalURL); embedURL != "" {
			summary.SetPlayer(embedURL, 325, 578)
			summary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
		}
		return
	}

	if target.IsPixiv() {
		summary.SetSiteName("pixiv")
		return
	}

	if target.IsThreads() {
		summary.SetSiteName("Threads")
		if embedURL := threadsEmbedUrl(finalURL); embedURL != "" {
			summary.SetPlayer(embedURL, 0, threadsPlayerHeight)
			summary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
		}
		return
	}

	if target.IsAppleMusic() {
		summary.SetSiteName("Apple Music")
		parsedURL, parseError := url.Parse(finalURL)
		if parseError == nil {
			parsedURL.Host = "embed.music.apple.com"
			summary.SetPlayer(parsedURL.String(), 0, 450)
			summary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
		}
		return
	}

	if target.IsGoogleMaps() {
		summary.SetSiteName("Google Maps")
		return
	}

	if target.IsVimeo() {
		if summary.Sitename == "" {
			summary.SetSiteName("Vimeo")
		}
		return
	}

	if target.IsSoundCloud() {
		if summary.Sitename == "" {
			summary.SetSiteName("SoundCloud")
		}
		return
	}

	if isMisskeyPage(metadata, finalURL) {
		if embedURL := misskeyEmbedUrl(finalURL); embedURL != "" {
			summary.SetPlayer(embedURL, 0, 600)
			summary.SetPlayerAllow([]string{"autoplay", "encrypted-media", "fullscreen", "picture-in-picture"})
		}
	}
}

func (scraper *GeneralScraper) applyOEmbedPlayer(ctx context.Context, summary *domain.PageSummary, document *goquery.Document, baseUrl string) {
	if summary.Player != nil && summary.Player.Url != nil {
		return
	}

	href := strings.TrimSpace(document.Find("link[type=\"application/json+oembed\"]").First().AttrOr("href", ""))
	if href == "" {
		return
	}

	oEmbedURL := ResolveRelativeUrl(baseUrl, href)
	if !isAllowedOEmbedUrl(baseUrl, oEmbedURL) {
		return
	}

	oEmbedContext, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	response, fetchError := scraper.webFetcher.Fetch(oEmbedContext, oEmbedURL)
	if fetchError != nil {
		return
	}
	defer response.Body.Close()

	var oEmbed generalOEmbedResponse
	if decodeError := DecodeJSONBody(response.Body, &oEmbed); decodeError != nil {
		return
	}
	if oEmbed.Version != "1.0" || (oEmbed.Type != "rich" && oEmbed.Type != "video") {
		return
	}

	playerURL, width, height := extractOEmbedPlayer(oEmbed, baseUrl)
	if playerURL == "" {
		return
	}

	summary.SetPlayer(playerURL, width, height)
	summary.SetPlayerAllow([]string{"autoplay", "clipboard-write", "encrypted-media", "fullscreen", "picture-in-picture", "web-share"})
}

func extractOEmbedPlayer(oEmbed generalOEmbedResponse, pageUrl string) (string, int, int) {
	document, parseError := goquery.NewDocumentFromReader(strings.NewReader(oEmbed.Html))
	if parseError != nil {
		return "", 0, 0
	}

	iframeCount := document.Find("iframe").Length()
	if iframeCount == 1 {
		iframe := document.Find("iframe").First()
		source := strings.TrimSpace(iframe.AttrOr("src", ""))
		if !strings.HasPrefix(strings.ToLower(source), "https://") || !isAllowedPlayerHost(pageUrl, source) {
			return "", 0, 0
		}
		width := parseDimension(iframe.AttrOr("width", ""), oEmbed.Width)
		height := parseDimension(iframe.AttrOr("height", ""), oEmbed.Height)
		if height <= 0 || height > 1024 {
			return "", 0, 0
		}
		return source, width, height
	}

	embedElement := document.Find("[data-embed-url]").First()
	if embedElement.Length() == 1 {
		source := strings.TrimSpace(embedElement.AttrOr("data-embed-url", ""))
		if !strings.HasPrefix(strings.ToLower(source), "https://") || !isAllowedPlayerHost(pageUrl, source) {
			return "", 0, 0
		}
		return source, 0, 400
	}

	return "", 0, 0
}

func isAllowedPlayerHost(pageUrl string, playerUrl string) bool {
	page, pageError := url.Parse(pageUrl)
	player, playerError := url.Parse(playerUrl)
	if pageError != nil || playerError != nil || player.Hostname() == "" {
		return false
	}
	if !domain.IsAllowedTargetPort(player.Port()) {
		return false
	}

	pageHost := strings.ToLower(page.Hostname())
	playerHost := strings.ToLower(player.Hostname())
	if pageHost == playerHost || isSubdomainOf(playerHost, pageHost) || isSubdomainOf(pageHost, playerHost) {
		return true
	}
	for _, allowedHost := range allowedOEmbedHosts {
		if playerHost == allowedHost || isSubdomainOf(playerHost, allowedHost) {
			return true
		}
	}
	return false
}

func isSubdomainOf(hostname string, domain string) bool {
	return hostname != "" && strings.HasSuffix(hostname, "."+domain)
}

func parseDimension(value string, fallback int) int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}
	parsed, parseError := strconv.Atoi(trimmed)
	if parseError != nil || parsed < 0 {
		return fallback
	}
	return parsed
}

func isAllowedOEmbedUrl(pageUrl string, oEmbedUrl string) bool {
	page, pageError := url.Parse(pageUrl)
	oEmbed, oEmbedError := url.Parse(oEmbedUrl)
	if pageError != nil || oEmbedError != nil || oEmbed.Hostname() == "" {
		return false
	}
	scheme := strings.ToLower(oEmbed.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	if !domain.IsAllowedTargetPort(oEmbed.Port()) {
		return false
	}

	pageHost := strings.ToLower(page.Hostname())
	oEmbedHost := strings.ToLower(oEmbed.Hostname())
	if pageHost == oEmbedHost {
		return true
	}
	for _, allowedHost := range allowedOEmbedHosts {
		if oEmbedHost == allowedHost || strings.HasSuffix(oEmbedHost, "."+allowedHost) {
			return true
		}
	}
	return false
}

func shouldRetryWithBot(response *http.Response) bool {
	if response == nil {
		return false
	}
	return response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusServiceUnavailable
}

func checkResponseStatus(response *http.Response) (bool, error) {
	statusError := responseStatusError(response)
	if statusError == nil {
		return true, nil
	}
	if errors.Is(statusError, errNoContent) {
		return false, nil
	}
	return false, statusError
}

func responseStatusError(response *http.Response) error {
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return nil
	}
	switch response.StatusCode {
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return domain.ErrRateLimited
	case http.StatusNoContent, http.StatusResetContent, http.StatusNotFound, http.StatusGone, http.StatusForbidden, http.StatusUnauthorized, http.StatusBadRequest:
		return errNoContent
	}
	if response.StatusCode >= 500 {
		return fmt.Errorf("%w: status %d", domain.ErrUpstreamUnavailable, response.StatusCode)
	}
	if response.StatusCode >= 400 {
		return errNoContent
	}
	return nil
}

func waitBeforeBotRetry(ctx context.Context) error {
	if botRetryBaseDelay <= 0 {
		return nil
	}
	jitter := time.Duration(rand.Int63n(int64(botRetryBaseDelay) + 1))
	timer := time.NewTimer(botRetryBaseDelay + jitter)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func discardResponse(response *http.Response) {
	if response == nil || response.Body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4*1024))
	_ = response.Body.Close()
}

func instagramEmbedUrl(finalURL string) string {
	parsed, parseError := url.Parse(finalURL)
	if parseError != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for index, part := range parts {
		if index+1 >= len(parts) || !isSafeIdentifier(parts[index+1]) {
			continue
		}
		switch part {
		case "p", "reel", "tv":
			return fmt.Sprintf("https://www.instagram.com/%s/%s/embed/", part, parts[index+1])
		}
	}
	return ""
}

func tiktokEmbedUrl(finalURL string) string {
	parsed, parseError := url.Parse(finalURL)
	if parseError != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	for index, part := range parts {
		if part == "video" && index+1 < len(parts) && isDigits(parts[index+1]) {
			return "https://www.tiktok.com/player/v1/" + parts[index+1]
		}
	}
	return ""
}

func threadsEmbedUrl(finalURL string) string {
	parsed, parseError := url.Parse(finalURL)
	if parseError != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	for _, part := range parts {
		if !isSafePathSegment(part) {
			return ""
		}
	}
	return "https://www.threads.net/" + strings.Join(parts, "/") + "/embed"
}

func misskeyEmbedUrl(finalURL string) string {
	parsed, parseError := url.Parse(finalURL)
	if parseError != nil || parsed.Hostname() == "" {
		return ""
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "notes" || !isSafeIdentifier(parts[1]) {
		return ""
	}
	return fmt.Sprintf("%s://%s/embed/notes/%s", parsed.Scheme, parsed.Host, parts[1])
}

func isMisskeyPage(metadata *DocumentMetadata, finalURL string) bool {
	parsed, parseError := url.Parse(finalURL)
	if parseError != nil {
		return false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "notes" {
		return false
	}
	siteName := strings.ToLower(metadata.OpenGraphSiteName())
	applicationName := strings.ToLower(metadata.Name("application-name"))
	generator := strings.ToLower(metadata.Name("generator"))
	return strings.Contains(siteName, "misskey") ||
		strings.Contains(applicationName, "misskey") ||
		strings.Contains(generator, "misskey")
}

func isDigits(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func isSafeIdentifier(value string) bool {
	if value == "" || len(value) > 256 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '_' || character == '-' {
			continue
		}
		return false
	}
	return true
}

func encodeSafePath(urlPath string) (string, bool) {
	parts := strings.Split(strings.Trim(urlPath, "/"), "/")
	if len(parts) == 0 {
		return "", false
	}
	encodedParts := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || len(part) > 256 {
			return "", false
		}
		encodedParts = append(encodedParts, url.PathEscape(part))
	}
	return strings.Join(encodedParts, "/"), true
}

func isSafePathSegment(value string) bool {
	if value == "" || value == "." || value == ".." || len(value) > 256 {
		return false
	}
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '_' || character == '-' || character == '.' || character == '@' {
			continue
		}
		return false
	}
	return true
}

func (scraper *GeneralScraper) resolveFetchParameters(target *domain.ScrapeTarget) (string, bool, bool) {
	if target.IsInstagram() {
		return target.RawURL(), false, true
	}
	if target.IsTikTok() {
		return target.RawURL(), false, true
	}
	if target.IsPixiv() {
		return target.ReplaceHost("phixiv.net"), true, false
	}
	if target.IsGoogleMaps() {
		return target.RawURL(), true, false
	}
	return target.RawURL(), false, false
}
