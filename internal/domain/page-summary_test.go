package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFinalize_PlayerPresentByDefault(t *testing.T) {
	summary := NewPageSummary("https://example.com/page")
	summary.Finalize()
	if summary.Player == nil {
		t.Fatalf("expected non-nil Player after Finalize, got nil")
	}
	if summary.Player.Url != nil {
		t.Fatalf("expected nil Player.Url by default, got %v", summary.Player.Url)
	}
}

func TestFinalize_PlayerPreservedWhenSet(t *testing.T) {
	summary := NewPageSummary("https://example.com/page")
	summary.SetPlayer("https://player.example.com/video", 600, 338)
	summary.Finalize()
	if summary.Player == nil {
		t.Fatalf("expected non-nil Player after Finalize when set")
	}
	if summary.Player.Url == nil || *summary.Player.Url != "https://player.example.com/video" {
		t.Fatalf("unexpected Player.Url: got %v", summary.Player.Url)
	}
	if summary.Player.Width != 600 || summary.Player.Height != 338 {
		t.Fatalf("unexpected Player dimensions: got %dx%d", summary.Player.Width, summary.Player.Height)
	}
}

func TestFinalize_PlayerAllowPreservedWhenSet(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetPlayer("https://player.example.com/video", 600, 338)
	summary.SetPlayerAllow([]string{"autoplay", "fullscreen"})
	summary.Finalize()
	if summary.Player == nil {
		t.Fatalf("expected non-nil Player")
	}
	if len(summary.Player.Allow) != 2 {
		t.Fatalf("expected 2 allow values, got %d", len(summary.Player.Allow))
	}
}

func TestSetIcon_ValidatesUrl(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{input: "https://example.com/icon.png", expect: "https://example.com/icon.png"},
		{input: "http://example.com/icon.png", expect: "http://example.com/icon.png"},
		{input: "", expect: ""},
		{input: "  ", expect: ""},
		{input: "/favicon.ico", expect: ""},
		{input: "//cdn.example.com/icon.ico", expect: ""},
	}

	for _, tc := range cases {
		summary := NewPageSummary("https://example.com")
		summary.SetIcon(tc.input)
		if summary.Icon != tc.expect {
			t.Fatalf("SetIcon(%q): got %q want %q", tc.input, summary.Icon, tc.expect)
		}
	}
}

func TestSetThumbnail_ValidatesUrl(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetThumbnail("/relative/path.jpg")
	if summary.Thumbnail != "" {
		t.Fatalf("expected empty thumbnail for relative path, got %q", summary.Thumbnail)
	}
	summary.SetThumbnail("https://cdn.example.com/image.jpg")
	if !strings.HasPrefix(summary.Thumbnail, "https://") {
		t.Fatalf("expected https thumbnail, got %q", summary.Thumbnail)
	}
}

func TestSetThumbnail_RejectsIco(t *testing.T) {
	cases := []struct {
		url    string
		accept bool
	}{
		{"https://example.com/favicon.ico", false},
		{"https://example.com/favicon.cur", false},
		{"https://example.com/image.ICO", false},
		{"https://example.com/image.png", true},
		{"https://example.com/image.jpg?ico", true},
		{"https://example.com/image", true},
	}
	for _, tc := range cases {
		summary := NewPageSummary("https://example.com")
		summary.SetThumbnail(tc.url)
		if tc.accept && summary.Thumbnail == "" {
			t.Fatalf("expected thumbnail to be accepted: %q", tc.url)
		}
		if !tc.accept && summary.Thumbnail != "" {
			t.Fatalf("expected thumbnail to be rejected: %q", tc.url)
		}
	}
}

func TestSanitizeHttpUrl(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"", ""},
		{"  ", ""},
		{"not-a-url", ""},
		{"javascript:alert(1)", ""},
		{"file:///etc/passwd", ""},
		{"https://example.com/image.jpg", "https://example.com/image.jpg"},
		{"http://example.com/image.jpg", "http://example.com/image.jpg"},
		{"http://127.0.0.1/image.jpg", ""},
		{"http://[::1]/image.jpg", ""},
		{"http://localhost/image.jpg", ""},
		{"http://printer.local/image.jpg", ""},
	}
	for _, tc := range cases {
		got := sanitizeHttpUrl(tc.input)
		if got != tc.expect {
			t.Fatalf("sanitizeHttpUrl(%q): got %q want %q", tc.input, got, tc.expect)
		}
	}
}

func TestSanitizeIconUrl(t *testing.T) {
	cases := []struct {
		input  string
		expect string
	}{
		{"", ""},
		{"not-a-url", ""},
		{"javascript:alert(1)", ""},
		{FileIconPDF, FileIconPDF},
		{"data:image/svg+xml;base64,dGVzdA==", ""},
		{"data:text/html,<script>alert(1)</script>", ""},
		{"https://example.com/favicon.ico", "https://example.com/favicon.ico"},
	}
	for _, tc := range cases {
		got := sanitizeIconUrl(tc.input)
		if got != tc.expect {
			t.Fatalf("sanitizeIconUrl(%q): got %q want %q", tc.input, got, tc.expect)
		}
	}
}

func TestFinalize_SanitizesIcon(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.Icon = "//evil.com/icon.png"
	summary.Finalize()
	if summary.Icon != "" {
		t.Fatalf("expected empty icon after Finalize, got %q", summary.Icon)
	}
}

func TestFinalize_SanitizesThumbnail(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.Thumbnail = "//evil.com/img.png"
	summary.Finalize()
	if summary.Thumbnail != "" {
		t.Fatalf("expected empty thumbnail after Finalize, got %q", summary.Thumbnail)
	}
}

func TestFinalize_SanitizesPlayerUrl(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetPlayer("//evil.com/player", 640, 360)
	summary.Finalize()
	if summary.Player.Url != nil {
		t.Fatalf("expected nil Player.Url after Finalize, got %v", summary.Player.Url)
	}
}

func TestFinalize_SanitizesMedias(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.Medias = []string{"//evil.com/img.png", "", "https://good.com/img.jpg", "https://good.com/img.jpg"}
	summary.Finalize()
	if len(summary.Medias) != 1 {
		t.Fatalf("expected 1 media, got %d: %v", len(summary.Medias), summary.Medias)
	}
	if summary.Medias[0] != "https://good.com/img.jpg" {
		t.Fatalf("unexpected media: %q", summary.Medias[0])
	}
}

func TestSetIcon_AcceptsAllowedDataUri(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetIcon(FileIconPDF)
	if summary.Icon != FileIconPDF {
		t.Fatalf("expected file icon, got %q", summary.Icon)
	}
}

func TestSetIcon_RejectsArbitraryDataUri(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetIcon("data:image/svg+xml;base64,dGVzdA==")
	if summary.Icon != "" {
		t.Fatalf("expected empty icon, got %q", summary.Icon)
	}
}

func TestFinalize_ProducesValidJson(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetIcon("https://example.com/icon.png")
	summary.SetThumbnail("https://example.com/thumb.png")
	summary.SetSiteName("Example")
	summary.SetTitle("Test")
	summary.SetDescription("A test")
	summary.Finalize()
	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if !strings.Contains(string(data), "thumb.png") {
		t.Fatalf("expected thumb.png in JSON, got %s", data)
	}
	if !strings.Contains(string(data), "icon.png") {
		t.Fatalf("expected icon.png in JSON, got %s", data)
	}
}

func TestFinalize_UsesSitenameOnly(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetTitle("Title")
	summary.SetSiteName("Example")
	summary.Finalize()

	data, marshalError := json.Marshal(summary)
	if marshalError != nil {
		t.Fatalf("marshal failed: %v", marshalError)
	}
	serialized := string(data)
	if !strings.Contains(serialized, `"sitename":"Example"`) {
		t.Fatalf("expected sitename field: %s", serialized)
	}
	if strings.Contains(serialized, `"siteName"`) {
		t.Fatalf("unexpected siteName field: %s", serialized)
	}
}

func TestFinalize_DoesNotUseIconAsThumbnail(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetTitle("Title")
	summary.SetIcon("https://example.com/favicon.png")
	summary.Finalize()

	if summary.Thumbnail != "" {
		t.Fatalf("expected empty thumbnail, got %q", summary.Thumbnail)
	}
	if summary.Icon != "https://example.com/favicon.png" {
		t.Fatalf("unexpected icon: %q", summary.Icon)
	}
}

func TestFinalize_CleansAndClipsText(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetTitle("  Hello\n\tWorld & Friends  ")
	summary.SetDescription(strings.Repeat("a", 400))
	summary.Finalize()

	if summary.Title != "Hello World & Friends" {
		t.Fatalf("unexpected title: %q", summary.Title)
	}
	if runeCount := len([]rune(summary.Description)); runeCount != MaxDescriptionRunes {
		t.Fatalf("unexpected description length: %d", runeCount)
	}
	if !strings.HasSuffix(summary.Description, "…") {
		t.Fatalf("expected clipped description to end with ellipsis")
	}
}

func TestFinalize_FallsBackToHostname(t *testing.T) {
	summary := NewPageSummary("https://www.example.com/path")
	summary.SetTitle("Title")
	summary.Finalize()

	if summary.Sitename != "www.example.com" {
		t.Fatalf("unexpected sitename: %q", summary.Sitename)
	}
}

func TestSetIcon_RejectsNonImageDataUri(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetIcon("data:text/html,<script>alert(1)</script>")
	if summary.Icon != "" {
		t.Fatalf("expected empty icon, got %q", summary.Icon)
	}
}

func TestSetThumbnail_RejectsDataUri(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetThumbnail("data:image/png;base64,dGVzdA==")
	if summary.Thumbnail != "" {
		t.Fatalf("expected empty thumbnail, got %q", summary.Thumbnail)
	}
}

func TestSetThumbnailStyle(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetTitle("Title")
	summary.SetThumbnail("https://example.com/image.jpg")
	summary.SetThumbnailStyle(ThumbnailStyleLarge)
	summary.Finalize()

	if summary.ThumbnailStyle == nil || *summary.ThumbnailStyle != ThumbnailStyleLarge {
		t.Fatalf("unexpected thumbnail style: %v", summary.ThumbnailStyle)
	}
}

func TestSetPlayer_RejectsInvalidUrl(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetPlayer("javascript:alert(1)", 600, 338)
	if summary.Player != nil {
		t.Fatalf("expected nil player for invalid url")
	}
}

func TestHasPreviewContent(t *testing.T) {
	empty := NewPageSummary("https://example.com")
	empty.Finalize()
	if empty.HasPreviewContent() {
		t.Fatalf("expected empty summary to have no content")
	}

	titled := NewPageSummary("https://example.com")
	titled.SetTitle("Title")
	titled.Finalize()
	if !titled.HasPreviewContent() {
		t.Fatalf("expected titled summary to have content")
	}
}

func TestFinalize_IsIdempotentForText(t *testing.T) {
	summary := NewPageSummary("https://example.com")
	summary.SetTitle("Tom &amp; Jerry")
	summary.SetDescription("Tom &amp; Jerry")
	summary.Finalize()
	firstTitle := summary.Title
	summary.Finalize()
	if summary.Title != firstTitle {
		t.Fatalf("title changed on second finalize: %q -> %q", firstTitle, summary.Title)
	}
}
