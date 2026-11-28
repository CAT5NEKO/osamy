package infrastructure

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/CAT5NEKO/osamy/internal/domain"
	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/transform"
)

const (
	MaxHTMLResponseBodySize = 2 * 1024 * 1024
	MaxTextPreviewSize      = 64 * 1024
	charsetPreviewSize      = 64 * 1024
)

const (
	PdfIconDataUrl     = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjZDk1MzRmIiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPlBERjwvdGV4dD48L3N2Zz4="
	WordIconDataUrl    = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjMmI1Nzk3IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI0IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPkRPQzwvdGV4dD48L3N2Zz4="
	ExcelIconDataUrl   = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjMjE3MzQ2IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI0LjUiIGZvbnQtd2VpZ2h0PSJib2xkIiBmaWxsPSJ3aGl0ZSI+WExTPC90ZXh0Pjwvc3ZnPg=="
	PptIconDataUrl     = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjZDI0NzI2IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI0IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPlBQVDwvdGV4dD48L3N2Zz4="
	FileIconDataUrl    = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjNjY2IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEyIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI2IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPkY8L3RleHQ+PC9zdmc+"
	TextIconDataUrl    = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjNGI1NTYzIiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPlRYVDwvdGV4dD48L3N2Zz4="
	ArchiveIconDataUrl = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjYTE2MjA3IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPlpJUDwvdGV4dD48L3N2Zz4="
	ImageIconDataUrl   = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjMTU4MDNkIiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPklNRzwvdGV4dD48L3N2Zz4="
	VideoIconDataUrl   = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjNmQyOGQ5IiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPlZJRDwvdGV4dD48L3N2Zz4="
	AudioIconDataUrl   = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjYzI0MTBjIiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI1IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPkFVRDwvdGV4dD48L3N2Zz4="
	EbookIconDataUrl   = "data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgdmlld0JveD0iMCAwIDE2IDE2Ij48cGF0aCBmaWxsPSIjMGY3NjZlIiBkPSJNMiAxaDdsNSA1djlIMnoiLz48dGV4dCB4PSIyLjUiIHk9IjEzIiBmb250LWZhbWlseT0ic2Fucy1zZXJpZiIgZm9udC1zaXplPSI0IiBmb250LXdlaWdodD0iYm9sZCIgZmlsbD0id2hpdGUiPkVQVUI8L3RleHQ+PC9zdmc+"
)

var htmlTagPattern = regexp.MustCompile("<[^>]*>")

type ContentKind string

const (
	ContentKindHTML         ContentKind = "html"
	ContentKindPDF          ContentKind = "pdf"
	ContentKindWord         ContentKind = "word"
	ContentKindSpreadsheet  ContentKind = "spreadsheet"
	ContentKindPresentation ContentKind = "presentation"
	ContentKindText         ContentKind = "text"
	ContentKindArchive      ContentKind = "archive"
	ContentKindImage        ContentKind = "image"
	ContentKindVideo        ContentKind = "video"
	ContentKindAudio        ContentKind = "audio"
	ContentKindEbook        ContentKind = "ebook"
	ContentKindFile         ContentKind = "file"
)

func StripHtmlTags(input string) string {
	return html.UnescapeString(htmlTagPattern.ReplaceAllString(input, " "))
}

func FormatPriceWithComma(price float64) string {
	integerPart := fmt.Sprintf("%.0f", price)
	if len(integerPart) <= 3 {
		return integerPart
	}
	var segments []string
	for i := len(integerPart); i > 0; i -= 3 {
		start := i - 3
		if start < 0 {
			start = 0
		}
		segments = append([]string{integerPart[start:i]}, segments...)
	}
	return strings.Join(segments, ",")
}

func ResolveRelativeUrl(baseUrl string, relativeUrl string) string {
	if relativeUrl == "" {
		return ""
	}
	parsedBase, parseError := url.Parse(baseUrl)
	if parseError != nil {
		return ""
	}
	parsedRelative, parseError := url.Parse(relativeUrl)
	if parseError != nil {
		return ""
	}
	return parsedBase.ResolveReference(parsedRelative).String()
}

func EnsureAbsoluteUrl(targetUrl string, defaultOrigin string) string {
	if strings.HasPrefix(targetUrl, "http") {
		return targetUrl
	}
	if strings.HasPrefix(targetUrl, "//") {
		return "https:" + targetUrl
	}
	if !strings.HasPrefix(targetUrl, "/") {
		targetUrl = "/" + targetUrl
	}
	return defaultOrigin + targetUrl
}

func BuildDocumentFromResponse(response *http.Response) (*goquery.Document, error) {
	return BuildDocumentFromReader(response.Body, response.Header.Get("Content-Type"))
}

func BuildDocumentFromReader(reader io.Reader, contentType string) (*goquery.Document, error) {
	limitedReader := io.LimitReader(reader, MaxHTMLResponseBodySize)
	previewBytes, previewError := io.ReadAll(io.LimitReader(limitedReader, charsetPreviewSize))
	if previewError != nil {
		return nil, previewError
	}
	detectedEncoding := detectResponseEncoding(previewBytes, contentType)
	decodedReader := transform.NewReader(io.MultiReader(bytes.NewReader(previewBytes), limitedReader), detectedEncoding.NewDecoder())
	return goquery.NewDocumentFromReader(decodedReader)
}

func DetectContentKind(response *http.Response, targetURL string, prefix []byte) ContentKind {
	mediaType := normalizeMediaType(response.Header.Get("Content-Type"))

	if kind := contentKindFromMediaType(mediaType); kind != "" {
		if kind == ContentKindHTML && looksLikeBinary(prefix) {
			return ContentKindFile
		}
		return kind
	}

	extension := extractFileExtension(targetURL, response)
	if extension == "" {
		extension = extractFileExtensionFromContentDisposition(response.Header.Get("Content-Disposition"))
	}
	if kind := contentKindFromExtension(extension); kind != "" {
		return kind
	}
	if kind := contentKindFromMagic(prefix); kind != "" {
		return kind
	}
	if looksLikeHtml(prefix) {
		return ContentKindHTML
	}
	if strings.HasPrefix(mediaType, "text/") {
		return ContentKindText
	}
	if mediaType == "" || mediaType == "application/octet-stream" || mediaType == "binary/octet-stream" {
		if len(prefix) == 0 {
			return ContentKindFile
		}
		if looksLikeText(prefix) {
			return ContentKindText
		}
		return ContentKindFile
	}
	if len(prefix) == 0 {
		return ContentKindHTML
	}
	return ContentKindFile
}

func contentKindFromMediaType(mediaType string) ContentKind {
	switch mediaType {
	case "text/html", "application/xhtml+xml":
		return ContentKindHTML
	case "application/pdf", "application/x-pdf", "application/acrobat", "applications/vnd.pdf", "text/pdf":
		return ContentKindPDF
	case "application/msword",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.ms-word",
		"application/x-msword",
		"application/rtf",
		"text/rtf",
		"application/vnd.oasis.opendocument.text":
		return ContentKindWord
	case "application/vnd.ms-excel",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.oasis.opendocument.spreadsheet",
		"text/csv",
		"application/csv":
		return ContentKindSpreadsheet
	case "application/vnd.ms-powerpoint",
		"application/vnd.openxmlformats-officedocument.presentationml.presentation",
		"application/vnd.oasis.opendocument.presentation":
		return ContentKindPresentation
	case "application/epub+zip",
		"application/x-mobipocket-ebook",
		"application/vnd.amazon.ebook":
		return ContentKindEbook
	case "application/zip",
		"application/x-zip-compressed",
		"application/gzip",
		"application/x-gzip",
		"application/x-rar-compressed",
		"application/x-7z-compressed",
		"application/x-tar",
		"application/x-bzip2",
		"application/x-xz",
		"application/zstd",
		"application/x-compress":
		return ContentKindArchive
	case "text/plain",
		"text/markdown",
		"text/x-markdown",
		"application/json",
		"application/xml",
		"text/xml",
		"application/yaml",
		"application/x-yaml",
		"text/yaml":
		return ContentKindText
	case "", "application/octet-stream", "binary/octet-stream":
		return ""
	}

	switch {
	case strings.HasPrefix(mediaType, "image/"):
		return ContentKindImage
	case strings.HasPrefix(mediaType, "video/"):
		return ContentKindVideo
	case strings.HasPrefix(mediaType, "audio/"):
		return ContentKindAudio
	}

	return ""
}

func contentKindFromExtension(extension string) ContentKind {
	switch strings.ToLower(extension) {
	case ".html", ".htm", ".xhtml", ".shtml":
		return ContentKindHTML
	case ".pdf":
		return ContentKindPDF
	case ".doc", ".docx", ".odt", ".rtf":
		return ContentKindWord
	case ".xls", ".xlsx", ".ods", ".csv":
		return ContentKindSpreadsheet
	case ".ppt", ".pptx", ".odp":
		return ContentKindPresentation
	case ".epub", ".mobi", ".azw3":
		return ContentKindEbook
	case ".zip", ".gz", ".rar", ".7z", ".tar", ".bz2", ".xz", ".zst":
		return ContentKindArchive
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".bmp", ".svg", ".tif", ".tiff", ".heic", ".heif":
		return ContentKindImage
	case ".mp4", ".webm", ".mov", ".m4v", ".mkv", ".avi":
		return ContentKindVideo
	case ".mp3", ".m4a", ".aac", ".wav", ".ogg", ".flac", ".opus":
		return ContentKindAudio
	case ".txt", ".md", ".json", ".xml", ".yaml", ".yml", ".log":
		return ContentKindText
	}
	return ""
}

func contentKindFromMagic(prefix []byte) ContentKind {
	if len(prefix) == 0 {
		return ""
	}
	if bytes.HasPrefix(prefix, []byte("%PDF")) {
		return ContentKindPDF
	}
	if bytes.HasPrefix(prefix, []byte("PK\x03\x04")) {
		return ContentKindArchive
	}
	if bytes.HasPrefix(prefix, []byte("\x1f\x8b")) || bytes.HasPrefix(prefix, []byte("Rar!")) || bytes.HasPrefix(prefix, []byte("7z\xbc\xaf")) {
		return ContentKindArchive
	}
	if bytes.HasPrefix(prefix, []byte("\x89PNG")) || bytes.HasPrefix(prefix, []byte("\xff\xd8\xff")) || bytes.HasPrefix(prefix, []byte("GIF8")) {
		return ContentKindImage
	}
	if len(prefix) >= 12 && bytes.HasPrefix(prefix, []byte("RIFF")) && string(prefix[8:12]) == "WEBP" {
		return ContentKindImage
	}
	if len(prefix) >= 12 && string(prefix[4:8]) == "ftyp" {
		return ContentKindVideo
	}
	if bytes.HasPrefix(prefix, []byte("ID3")) || bytes.HasPrefix(prefix, []byte("\xff\xfb")) || bytes.HasPrefix(prefix, []byte("OggS")) || bytes.HasPrefix(prefix, []byte("fLaC")) {
		return ContentKindAudio
	}
	if bytes.HasPrefix(prefix, []byte("\x1aE\xdf\xa3")) {
		return ContentKindVideo
	}
	return ""
}

func looksLikeHtml(prefix []byte) bool {
	lowered := bytes.ToLower(prefix)
	return bytes.Contains(lowered, []byte("<!doctype html")) ||
		bytes.Contains(lowered, []byte("<html")) ||
		bytes.Contains(lowered, []byte("<head")) ||
		bytes.Contains(lowered, []byte("<body")) ||
		bytes.Contains(lowered, []byte("<meta")) ||
		bytes.Contains(lowered, []byte("<title"))
}

func looksLikeBinary(prefix []byte) bool {
	if len(prefix) == 0 {
		return false
	}
	for _, character := range prefix {
		if character == 0 {
			return true
		}
	}
	return false
}

func looksLikeText(prefix []byte) bool {
	if len(prefix) == 0 {
		return true
	}
	for _, character := range prefix {
		if character == 0 {
			return false
		}
		if character < 0x09 || (character > 0x0d && character < 0x20) {
			return false
		}
	}
	return true
}

func fileIconForKind(contentKind ContentKind) string {
	switch contentKind {
	case ContentKindPDF:
		return PdfIconDataUrl
	case ContentKindWord:
		return WordIconDataUrl
	case ContentKindSpreadsheet:
		return ExcelIconDataUrl
	case ContentKindPresentation:
		return PptIconDataUrl
	case ContentKindText:
		return TextIconDataUrl
	case ContentKindArchive:
		return ArchiveIconDataUrl
	case ContentKindImage:
		return ImageIconDataUrl
	case ContentKindVideo:
		return VideoIconDataUrl
	case ContentKindAudio:
		return AudioIconDataUrl
	case ContentKindEbook:
		return EbookIconDataUrl
	default:
		return FileIconDataUrl
	}
}

func BuildFilePreviewSummary(targetURL string, response *http.Response, contentKind ContentKind) *domain.PageSummary {
	finalURL := targetURL
	if response != nil && response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}

	pageSummary := domain.NewPageSummary(finalURL)
	pageSummary.SetTitle(resolveFileTitle(finalURL, response))
	pageSummary.SetDescription(resolveFileDescription(response, contentKind))
	pageSummary.SetSiteName(resolveFileSiteName(finalURL, response))
	pageSummary.SetIcon(fileIconForKind(contentKind))

	if contentKind == ContentKindImage {
		pageSummary.SetThumbnail(finalURL)
		pageSummary.SetThumbnailStyle(domain.ThumbnailStyleLarge)
	}

	pageSummary.Finalize()
	return pageSummary
}

func resolveFileTitle(targetURL string, response *http.Response) string {
	fileName := extractFilenameFromContentDisposition(response.Header.Get("Content-Disposition"))
	if fileName != "" {
		cleaned := path.Base(strings.TrimSpace(fileName))
		if cleaned != "." && cleaned != "/" && cleaned != "" {
			return cleaned
		}
	}

	parsedURL := resolveURLForFile(targetURL, response)
	if parsedURL != nil {
		baseName := path.Base(parsedURL.Path)
		if decodedName, decodeError := url.PathUnescape(baseName); decodeError == nil {
			baseName = decodedName
		}
		if baseName != "." && baseName != "/" && baseName != "" {
			return baseName
		}
		if parsedURL.Hostname() != "" {
			return parsedURL.Hostname()
		}
	}

	return targetURL
}

func resolveFileDescription(response *http.Response, contentKind ContentKind) string {
	description := friendlyDescriptionForKind(contentKind)
	if response != nil && response.ContentLength > 0 {
		description += " · " + formatByteSize(response.ContentLength)
	}
	return description
}

func friendlyDescriptionForKind(contentKind ContentKind) string {
	switch contentKind {
	case ContentKindPDF:
		return "PDF Document"
	case ContentKindWord:
		return "Word Document"
	case ContentKindSpreadsheet:
		return "Spreadsheet"
	case ContentKindPresentation:
		return "Presentation"
	case ContentKindText:
		return "Text File"
	case ContentKindArchive:
		return "Archive"
	case ContentKindImage:
		return "Image"
	case ContentKindVideo:
		return "Video"
	case ContentKindAudio:
		return "Audio"
	case ContentKindEbook:
		return "Ebook"
	default:
		return "Binary File"
	}
}

func formatByteSize(size int64) string {
	const (
		kilobyte = 1024
		megabyte = 1024 * kilobyte
		gigabyte = 1024 * megabyte
	)
	switch {
	case size >= gigabyte:
		return fmt.Sprintf("%.1f GB", float64(size)/gigabyte)
	case size >= megabyte:
		return fmt.Sprintf("%.1f MB", float64(size)/megabyte)
	case size >= kilobyte:
		return fmt.Sprintf("%.1f KB", float64(size)/kilobyte)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func extractFileExtensionFromContentDisposition(contentDisposition string) string {
	fileName := extractFilenameFromContentDisposition(contentDisposition)
	if fileName == "" {
		return ""
	}
	return strings.ToLower(path.Ext(fileName))
}

func resolveFileSiteName(targetURL string, response *http.Response) string {
	parsedURL := resolveURLForFile(targetURL, response)
	if parsedURL == nil {
		return ""
	}
	return parsedURL.Hostname()
}

func resolveURLForFile(targetURL string, response *http.Response) *url.URL {
	if response != nil && response.Request != nil && response.Request.URL != nil {
		return response.Request.URL
	}
	parsedURL, parseError := url.Parse(targetURL)
	if parseError != nil {
		return nil
	}
	return parsedURL
}

func normalizeMediaType(contentType string) string {
	if contentType == "" {
		return ""
	}
	mediaType, _, parseError := mime.ParseMediaType(contentType)
	if parseError != nil {
		return strings.ToLower(strings.TrimSpace(contentType))
	}
	return strings.ToLower(mediaType)
}

func extractFileExtension(targetURL string, response *http.Response) string {
	parsedURL := resolveURLForFile(targetURL, response)
	if parsedURL == nil {
		return ""
	}
	return strings.ToLower(path.Ext(parsedURL.Path))
}

func extractFilenameFromContentDisposition(contentDisposition string) string {
	if contentDisposition == "" {
		return ""
	}

	_, params, parseError := mime.ParseMediaType(contentDisposition)
	if parseError != nil {
		return ""
	}

	return strings.TrimSpace(params["filename"])
}

func IsContentEmpty(summary *domain.PageSummary) bool {
	return !summary.HasPreviewContent()
}

func IsEmptyPreview(summary *domain.PageSummary) bool {
	return !summary.HasPreviewContent()
}

func ExtractMeta(document *goquery.Document, attributeName, attributeValue string) string {
	value := ""
	document.Find("meta[" + attributeName + "=\"" + attributeValue + "\"]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		content := strings.TrimSpace(selection.AttrOr("content", ""))
		if content == "" {
			return true
		}
		value = content
		return false
	})
	return value
}

func ExtractLink(document *goquery.Document, relationship string) string {
	value := ""
	document.Find("link[rel=\"" + relationship + "\"]").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		href := strings.TrimSpace(selection.AttrOr("href", ""))
		if href == "" {
			return true
		}
		value = href
		return false
	})
	return value
}
