package infrastructure

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

func buildBenchmarkHTML() string {
	var builder strings.Builder
	builder.WriteString("<html><head>")
	builder.WriteString(`<meta property="og:title" content="Benchmark Page">`)
	builder.WriteString(`<meta property="og:description" content="Benchmark description">`)
	builder.WriteString(`<meta property="og:image" content="https://cdn.example.com/image.jpg">`)
	builder.WriteString(`<meta property="og:site_name" content="Example">`)
	builder.WriteString(`<meta name="twitter:card" content="summary_large_image">`)
	builder.WriteString(`<link rel="icon" href="/favicon.ico">`)
	builder.WriteString(`<script type="application/ld+json">{"@context":"https://schema.org","@type":"Article","image":"https://cdn.example.com/jsonld.jpg"}</script>`)
	builder.WriteString("<title>Benchmark Page</title></head><body>")
	for index := 0; index < 1000; index++ {
		builder.WriteString(fmt.Sprintf("<div class=\"item\"><a href=\"/item/%d\">Item %d</a></div>", index, index))
	}
	builder.WriteString("</body></html>")
	return builder.String()
}

func BenchmarkParseGeneralDocument(b *testing.B) {
	html := buildBenchmarkHTML()
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		document, parseError := BuildDocumentFromReader(strings.NewReader(html), "text/html; charset=utf-8")
		if parseError != nil {
			b.Fatalf("parse failed: %v", parseError)
		}
		metadata := BuildDocumentMetadata(document)
		summary := domain.NewPageSummary("https://example.com/page")
		applyOpenGraphMetadata(summary, metadata, "https://example.com/page")
		summary.Finalize()
	}
}

func BenchmarkBuildDocumentMetadata(b *testing.B) {
	html := buildBenchmarkHTML()
	document, parseError := BuildDocumentFromReader(strings.NewReader(html), "text/html; charset=utf-8")
	if parseError != nil {
		b.Fatalf("parse failed: %v", parseError)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		BuildDocumentMetadata(document)
	}
}

func BenchmarkDetectContentKind(b *testing.B) {
	response := &http.Response{Header: http.Header{"Content-Type": []string{"text/html; charset=utf-8"}}}
	prefix := []byte("<!doctype html><html><head><title>Test</title></head></html>")
	b.ReportAllocs()
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		DetectContentKind(response, "https://example.com/page", prefix)
	}
}
