package infrastructure

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/CAT5NEKO/osamy/internal/testutil"
)

func TestBuildDocumentFromResponseEncodings(t *testing.T) {
	cases := []struct {
		name        string
		fixture     string
		contentType string
		expectTitle string
	}{
		{name: "shift_jis", fixture: "charset_shift_jis.html", contentType: "text/html", expectTitle: "日本語のタイトル"},
		{name: "euc_jp", fixture: "charset_euc_jp.html", contentType: "text/html", expectTitle: "日本語のタイトル"},
		{name: "iso2022jp", fixture: "charset_iso2022jp.html", contentType: "text/html", expectTitle: "日本語のタイトル"},
		{name: "undeclared_shift_jis", fixture: "charset_undeclared_shift_jis.html", contentType: "text/html", expectTitle: "日本語のタイトル"},
		{name: "gbk", fixture: "charset_gbk.html", contentType: "text/html", expectTitle: "中文标题"},
		{name: "big5", fixture: "charset_big5.html", contentType: "text/html", expectTitle: "中文標題"},
		{name: "utf8_bom", fixture: "charset_utf8_bom.html", contentType: "text/html", expectTitle: "日本語のタイトル"},
	}

	for _, testCase := range cases {
		fixture := testutil.LoadFixture(t, testCase.fixture)
		response := &http.Response{
			Header: http.Header{"Content-Type": []string{testCase.contentType}},
			Body:   io.NopCloser(strings.NewReader(fixture)),
		}
		document, parseError := BuildDocumentFromResponse(response)
		if parseError != nil {
			t.Fatalf("%s: parse failed: %v", testCase.name, parseError)
		}
		title := strings.TrimSpace(document.Find("title").Text())
		if title != testCase.expectTitle {
			t.Fatalf("%s: unexpected title: got %q want %q", testCase.name, title, testCase.expectTitle)
		}
	}
}
