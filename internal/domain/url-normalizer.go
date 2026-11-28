package domain

import (
	"net/url"
	"strings"
)

var trackingQueryParameters = map[string]bool{
	"utm_source":   true,
	"utm_medium":   true,
	"utm_campaign": true,
	"utm_term":     true,
	"utm_content":  true,
	"utm_id":       true,
	"fbclid":       true,
	"gclid":        true,
	"yclid":        true,
	"mc_cid":       true,
	"mc_eid":       true,
	"igshid":       true,
	"si":           true,
}

func CanonicalizeUrl(rawUrl string) string {
	trimmed := strings.TrimSpace(rawUrl)
	parsedUrl, parseError := url.Parse(trimmed)
	if parseError != nil || parsedUrl.Scheme == "" || parsedUrl.Hostname() == "" {
		return trimmed
	}

	parsedUrl.Scheme = strings.ToLower(parsedUrl.Scheme)
	parsedUrl.Host = strings.ToLower(parsedUrl.Host)

	hostname := parsedUrl.Hostname()
	port := parsedUrl.Port()
	if (parsedUrl.Scheme == "http" && port == "80") || (parsedUrl.Scheme == "https" && port == "443") {
		parsedUrl.Host = hostname
	}

	parsedUrl.Fragment = ""
	parsedUrl.RawFragment = ""

	queryValues := parsedUrl.Query()
	for key := range queryValues {
		if trackingQueryParameters[strings.ToLower(key)] {
			queryValues.Del(key)
		}
	}
	parsedUrl.RawQuery = queryValues.Encode()
	parsedUrl.ForceQuery = false

	return parsedUrl.String()
}
