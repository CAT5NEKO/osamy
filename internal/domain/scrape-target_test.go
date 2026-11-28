package domain

import "testing"

func TestScrapeTargetClassifications(t *testing.T) {
	tests := []struct {
		url          string
		isInstagram  bool
		isTikTok     bool
		isPixiv      bool
		isGoogleMaps bool
	}{
		{
			url:         "https://instagram.com/p/12345",
			isInstagram: true,
		},
		{
			url:         "https://www.instagram.com/reel/123",
			isInstagram: true,
		},
		{
			url:      "https://tiktok.com/@user/video/123",
			isTikTok: true,
		},
		{
			url:      "https://www.tiktok.com/t/Z123",
			isTikTok: true,
		},
		{
			url:     "https://pixiv.net/artworks/123",
			isPixiv: true,
		},
		{
			url:     "https://www.pixiv.net/member_illust.php?id=123",
			isPixiv: true,
		},
		{
			url:          "https://maps.app.goo.gl/ow6JRV2QgtYdnKGy7?g_st=ic",
			isGoogleMaps: true,
		},
		{
			url:          "https://maps.google.com/maps?q=tokyo",
			isGoogleMaps: true,
		},
		{
			url:          "https://www.google.com/maps/place/Tokyo",
			isGoogleMaps: true,
		},
		{
			url:          "https://www.google.co.jp/maps/place/Tokyo",
			isGoogleMaps: true,
		},
		{
			url:          "https://www.google.com/search?q=maps",
			isGoogleMaps: false,
		},
	}

	for _, tc := range tests {
		target, err := NewScrapeTarget(tc.url)
		if err != nil {
			t.Fatalf("failed to create scrape target for %s: %v", tc.url, err)
		}

		if target.IsInstagram() != tc.isInstagram {
			t.Errorf("unexpected IsInstagram for %s: got %t, want %t", tc.url, target.IsInstagram(), tc.isInstagram)
		}
		if target.IsTikTok() != tc.isTikTok {
			t.Errorf("unexpected IsTikTok for %s: got %t, want %t", tc.url, target.IsTikTok(), tc.isTikTok)
		}
		if target.IsPixiv() != tc.isPixiv {
			t.Errorf("unexpected IsPixiv for %s: got %t, want %t", tc.url, target.IsPixiv(), tc.isPixiv)
		}
		if target.IsGoogleMaps() != tc.isGoogleMaps {
			t.Errorf("unexpected IsGoogleMaps for %s: got %t, want %t", tc.url, target.IsGoogleMaps(), tc.isGoogleMaps)
		}
	}
}

func TestScrapeTargetReplaceHost(t *testing.T) {
	target, err := NewScrapeTarget("https://instagram.com/p/12345")
	if err != nil {
		t.Fatalf("failed to create scrape target: %v", err)
	}

	replaced := target.ReplaceHost("ddinstagram.com")
	expected := "https://ddinstagram.com/p/12345"
	if replaced != expected {
		t.Errorf("unexpected replaced URL: got %s, want %s", replaced, expected)
	}
}

func TestScrapeTargetHostBoundaries(t *testing.T) {
	cases := []struct {
		url     string
		amazon  bool
		youtube bool
		spotify bool
	}{
		{url: "https://www.amazon.co.jp/dp/1", amazon: true},
		{url: "https://www.amazon.de/dp/1", amazon: true},
		{url: "https://evilamazon.co.jp/dp/1", amazon: false},
		{url: "https://amazon.co.jp.evil.com/dp/1", amazon: false},
		{url: "https://www.youtube.com/watch?v=1", youtube: true},
		{url: "https://music.youtube.com/watch?v=1", youtube: true},
		{url: "https://notyoutube.com/watch?v=1", youtube: false},
		{url: "https://youtube.com.evil.com/watch?v=1", youtube: false},
		{url: "https://open.spotify.com/track/1", spotify: true},
		{url: "https://evilspotify.com/track/1", spotify: false},
	}

	for _, testCase := range cases {
		target, err := NewScrapeTarget(testCase.url)
		if err != nil {
			t.Fatalf("failed to create target: %v", err)
		}
		if target.IsAmazon() != testCase.amazon {
			t.Errorf("IsAmazon(%s): got %t want %t", testCase.url, target.IsAmazon(), testCase.amazon)
		}
		if target.IsYouTube() != testCase.youtube {
			t.Errorf("IsYouTube(%s): got %t want %t", testCase.url, target.IsYouTube(), testCase.youtube)
		}
		if target.IsSpotify() != testCase.spotify {
			t.Errorf("IsSpotify(%s): got %t want %t", testCase.url, target.IsSpotify(), testCase.spotify)
		}
	}
}

func TestScrapeTargetAdditionalServices(t *testing.T) {
	cases := []struct {
		url        string
		wikipedia  bool
		reddit     bool
		apple      bool
		soundcloud bool
		tiktok     bool
	}{
		{url: "https://ja.wikipedia.org/wiki/Misskey", wikipedia: true},
		{url: "https://www.reddit.com/r/golang/", reddit: true},
		{url: "https://redd.it/abc", reddit: true},
		{url: "https://music.apple.com/jp/album/1", apple: true},
		{url: "https://on.soundcloud.com/abc", soundcloud: true},
		{url: "https://vm.tiktok.com/Z123/", tiktok: true},
		{url: "https://www.tiktok.com/@user/video/1", tiktok: true},
	}

	for _, testCase := range cases {
		target, err := NewScrapeTarget(testCase.url)
		if err != nil {
			t.Fatalf("failed to create target: %v", err)
		}
		if target.IsWikipedia() != testCase.wikipedia {
			t.Errorf("IsWikipedia(%s): got %t want %t", testCase.url, target.IsWikipedia(), testCase.wikipedia)
		}
		if target.IsReddit() != testCase.reddit {
			t.Errorf("IsReddit(%s): got %t want %t", testCase.url, target.IsReddit(), testCase.reddit)
		}
		if target.IsAppleMusic() != testCase.apple {
			t.Errorf("IsAppleMusic(%s): got %t want %t", testCase.url, target.IsAppleMusic(), testCase.apple)
		}
		if target.IsSoundCloud() != testCase.soundcloud {
			t.Errorf("IsSoundCloud(%s): got %t want %t", testCase.url, target.IsSoundCloud(), testCase.soundcloud)
		}
		if target.IsTikTok() != testCase.tiktok {
			t.Errorf("IsTikTok(%s): got %t want %t", testCase.url, target.IsTikTok(), testCase.tiktok)
		}
	}
}
