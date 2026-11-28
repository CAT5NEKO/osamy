package infrastructure

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestEnsureAbsoluteUrl(t *testing.T) {
	cases := []struct {
		input  string
		origin string
		expect string
	}{
		{input: "https://example.com/a.jpg", origin: "https://origin.example", expect: "https://example.com/a.jpg"},
		{input: "//cdn.example.com/a.jpg", origin: "https://origin.example", expect: "https://cdn.example.com/a.jpg"},
		{input: "/images/a.jpg", origin: "https://origin.example", expect: "https://origin.example/images/a.jpg"},
	}

	for _, testCase := range cases {
		got := EnsureAbsoluteUrl(testCase.input, testCase.origin)
		if got != testCase.expect {
			t.Fatalf("unexpected url: got %s want %s", got, testCase.expect)
		}
	}
}

func TestResolveRelativeUrl_ErrorCases(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		relative string
		expect   string
	}{
		{name: "valid URLs", base: "https://example.com/page", relative: "/favicon.ico", expect: "https://example.com/favicon.ico"},
		{name: "empty relative", base: "https://example.com", relative: "", expect: ""},
		{name: "invalid base", base: "://invalid", relative: "/favicon.ico", expect: ""},
		{name: "invalid relative", base: "https://example.com", relative: "://invalid", expect: ""},
	}

	for _, testCase := range cases {
		got := ResolveRelativeUrl(testCase.base, testCase.relative)
		if got != testCase.expect {
			t.Fatalf("%s: unexpected result: got %q want %q", testCase.name, got, testCase.expect)
		}
	}
}

func TestDetectContentKind(t *testing.T) {
	buildResponse := func(contentType string) *http.Response {
		return &http.Response{Header: http.Header{"Content-Type": {contentType}}}
	}

	cases := []struct {
		name       string
		response   *http.Response
		targetURL  string
		prefix     []byte
		expectKind ContentKind
	}{
		{name: "pdf content-type", response: buildResponse("application/pdf"), targetURL: "https://example.com/file", expectKind: ContentKindPDF},
		{name: "pdf extension", response: buildResponse(""), targetURL: "https://example.com/file.pdf", expectKind: ContentKindPDF},
		{name: "word extension", response: buildResponse(""), targetURL: "https://example.com/file.docx", expectKind: ContentKindWord},
		{name: "ppt extension", response: buildResponse(""), targetURL: "https://example.com/file.pptx", expectKind: ContentKindPresentation},
		{name: "ppt content-type", response: buildResponse("application/vnd.openxmlformats-officedocument.presentationml.presentation"), targetURL: "https://example.com/file", expectKind: ContentKindPresentation},
		{name: "binary octet-stream", response: buildResponse("application/octet-stream"), targetURL: "https://example.com/file", expectKind: ContentKindFile},
		{name: "html content-type", response: buildResponse("text/html"), targetURL: "https://example.com/page", expectKind: ContentKindHTML},
		{name: "text plain", response: buildResponse("text/plain"), targetURL: "https://example.com/file", prefix: []byte("hello"), expectKind: ContentKindText},
		{name: "csv", response: buildResponse("text/csv"), targetURL: "https://example.com/file", expectKind: ContentKindSpreadsheet},
		{name: "json", response: buildResponse("application/json"), targetURL: "https://example.com/file", expectKind: ContentKindText},
		{name: "image", response: buildResponse("image/png"), targetURL: "https://example.com/file", expectKind: ContentKindImage},
		{name: "video", response: buildResponse("video/mp4"), targetURL: "https://example.com/file", expectKind: ContentKindVideo},
		{name: "audio", response: buildResponse("audio/mpeg"), targetURL: "https://example.com/file", expectKind: ContentKindAudio},
		{name: "zip", response: buildResponse("application/zip"), targetURL: "https://example.com/file", expectKind: ContentKindArchive},
		{name: "epub", response: buildResponse("application/epub+zip"), targetURL: "https://example.com/file", expectKind: ContentKindEbook},
		{name: "html sniff", response: buildResponse("application/octet-stream"), targetURL: "https://example.com/file", prefix: []byte("<!doctype html><html></html>"), expectKind: ContentKindHTML},
		{name: "pdf magic", response: buildResponse("application/octet-stream"), targetURL: "https://example.com/file", prefix: []byte("%PDF-1.7"), expectKind: ContentKindPDF},
		{name: "png magic", response: buildResponse("application/octet-stream"), targetURL: "https://example.com/file", prefix: []byte("\x89PNG\r\n"), expectKind: ContentKindImage},
	}

	for _, testCase := range cases {
		got := DetectContentKind(testCase.response, testCase.targetURL, testCase.prefix)
		if got != testCase.expectKind {
			t.Fatalf("%s: unexpected content kind: got %s want %s", testCase.name, got, testCase.expectKind)
		}
	}
}

func TestBuildFilePreviewSummary_Description(t *testing.T) {
	buildResponse := func(contentType string) *http.Response {
		return &http.Response{
			Header:        http.Header{"Content-Type": {contentType}},
			ContentLength: 13264,
			Request:       &http.Request{URL: mustParseURL("https://example.com/doc.pdf")},
		}
	}

	cases := []struct {
		name        string
		response    *http.Response
		contentKind ContentKind
		expectDesc  string
	}{
		{name: "pdf description", response: buildResponse("application/pdf"), contentKind: ContentKindPDF, expectDesc: "PDF Document"},
		{name: "spreadsheet description", response: buildResponse("application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"), contentKind: ContentKindSpreadsheet, expectDesc: "Spreadsheet"},
	}

	for _, testCase := range cases {
		summary := BuildFilePreviewSummary("https://example.com/doc.pdf", testCase.response, testCase.contentKind)
		if !strings.Contains(summary.Description, testCase.expectDesc) {
			t.Fatalf("%s: unexpected description: got %q want it to contain %q", testCase.name, summary.Description, testCase.expectDesc)
		}
	}
}

func TestBuildFilePreviewSummary_Image(t *testing.T) {
	response := &http.Response{
		Header:  http.Header{"Content-Type": {"image/png"}},
		Request: &http.Request{URL: mustParseURL("https://example.com/image.png")},
	}
	summary := BuildFilePreviewSummary("https://example.com/image.png", response, ContentKindImage)
	if summary.Thumbnail != "https://example.com/image.png" {
		t.Fatalf("unexpected thumbnail: %s", summary.Thumbnail)
	}
	if summary.ThumbnailStyle == nil || *summary.ThumbnailStyle != "summary_large_image" {
		t.Fatalf("unexpected thumbnail style: %v", summary.ThumbnailStyle)
	}
}

func TestBuildFilePreviewSummary_Filename(t *testing.T) {
	response := &http.Response{
		Header: http.Header{
			"Content-Type":        {"application/pdf"},
			"Content-Disposition": {`attachment; filename*=UTF-8''%E5%A0%B1%E5%91%8A%E6%9B%B8.pdf`},
		},
		Request: &http.Request{URL: mustParseURL("https://example.com/download")},
	}
	summary := BuildFilePreviewSummary("https://example.com/download", response, ContentKindPDF)
	if summary.Title != "報告書.pdf" {
		t.Fatalf("unexpected title: %q", summary.Title)
	}
}

func mustParseURL(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil {
		panic(err)
	}
	return parsed
}
