package domain

import (
	"net/url"
	"strings"
)

var amazonDomains = []string{
	"amazon.com",
	"amazon.co.jp",
	"amazon.de",
	"amazon.co.uk",
	"amazon.fr",
	"amazon.it",
	"amazon.es",
	"amazon.ca",
	"amazon.com.au",
	"amazon.in",
	"amazon.com.br",
	"amazon.com.mx",
	"amazon.cn",
	"amazon.sg",
	"amazon.ae",
	"amazon.sa",
	"amazon.nl",
	"amazon.se",
	"amazon.pl",
	"amazon.com.tr",
	"amazon.eg",
	"amazon.com.be",
	"amazon.co.za",
}

type ScrapeTarget struct {
	rawURL    string
	parsedURL *url.URL
}

func NewScrapeTarget(rawURL string) (*ScrapeTarget, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	return &ScrapeTarget{
		rawURL:    rawURL,
		parsedURL: parsed,
	}, nil
}

func (target *ScrapeTarget) RawURL() string {
	return target.rawURL
}

func (target *ScrapeTarget) Hostname() string {
	return strings.ToLower(target.parsedURL.Hostname())
}

func (target *ScrapeTarget) Path() string {
	return target.parsedURL.Path
}

func (target *ScrapeTarget) ReplaceHost(newHost string) string {
	copied := *target.parsedURL
	copied.Host = newHost
	return copied.String()
}

func (target *ScrapeTarget) ReplaceHostSuffix(oldSuffix, newSuffix string) string {
	copied := *target.parsedURL
	if strings.HasSuffix(copied.Host, oldSuffix) {
		copied.Host = strings.TrimSuffix(copied.Host, oldSuffix) + newSuffix
	}
	return copied.String()
}

func (target *ScrapeTarget) IsInstagram() bool {
	return isHostOrSubdomain(target.Hostname(), "instagram.com")
}

func (target *ScrapeTarget) IsTikTok() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "tiktok.com") ||
		hostname == "vm.tiktok.com" ||
		hostname == "vt.tiktok.com"
}

func (target *ScrapeTarget) IsPixiv() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "pixiv.net") || hostname == "phixiv.net"
}

func (target *ScrapeTarget) IsGoogleMaps() bool {
	hostname := target.Hostname()
	if hostname == "maps.app.goo.gl" {
		return true
	}
	if strings.HasPrefix(hostname, "maps.google.") {
		return true
	}
	isGoogle := hostname == "google.com" ||
		isHostOrSubdomain(hostname, "google.com") ||
		isHostOrSubdomain(hostname, "google.co.jp")
	return isGoogle && strings.HasPrefix(target.Path(), "/maps")
}

func (target *ScrapeTarget) IsAmazon() bool {
	hostname := target.Hostname()
	if hostname == "amzn.asia" || hostname == "amzn.to" || hostname == "a.co" {
		return true
	}
	for _, domain := range amazonDomains {
		if isHostOrSubdomain(hostname, domain) {
			return true
		}
	}
	return false
}

func (target *ScrapeTarget) IsYouTube() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "youtube.com") ||
		hostname == "youtu.be" ||
		isHostOrSubdomain(hostname, "youtube-nocookie.com")
}

func (target *ScrapeTarget) IsNitori() bool {
	return isHostOrSubdomain(target.Hostname(), "nitori-net.jp")
}

func (target *ScrapeTarget) IsSpotify() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "spotify.com") || hostname == "spotify.link"
}

func (target *ScrapeTarget) IsNicoNico() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "nicovideo.jp") || hostname == "nico.ms"
}

func (target *ScrapeTarget) IsBluesky() bool {
	return isHostOrSubdomain(target.Hostname(), "bsky.app")
}

func (target *ScrapeTarget) IsThreads() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "threads.net") || isHostOrSubdomain(hostname, "threads.com")
}

func (target *ScrapeTarget) IsTwitter() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "twitter.com") || isHostOrSubdomain(hostname, "x.com")
}

func (target *ScrapeTarget) IsYodobashi() bool {
	return isHostOrSubdomain(target.Hostname(), "yodobashi.com")
}

func (target *ScrapeTarget) IsWikipedia() bool {
	return isHostOrSubdomain(target.Hostname(), "wikipedia.org")
}

func (target *ScrapeTarget) IsReddit() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "reddit.com") || hostname == "redd.it"
}

func (target *ScrapeTarget) IsAppleMusic() bool {
	return target.Hostname() == "music.apple.com"
}

func (target *ScrapeTarget) IsVimeo() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "vimeo.com")
}

func (target *ScrapeTarget) IsSoundCloud() bool {
	hostname := target.Hostname()
	return isHostOrSubdomain(hostname, "soundcloud.com") || hostname == "on.soundcloud.com"
}

func isHostOrSubdomain(hostname string, domain string) bool {
	if hostname == domain {
		return true
	}
	return strings.HasSuffix(hostname, "."+domain)
}
