package domain

import (
	"net"
	"strings"

	"golang.org/x/net/publicsuffix"
)

func RegistrableDomain(hostname string) string {
	normalized := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hostname)), ".")
	if normalized == "" {
		return ""
	}
	if net.ParseIP(normalized) != nil {
		return normalized
	}
	registrable, parseError := publicsuffix.EffectiveTLDPlusOne(normalized)
	if parseError != nil {
		return normalized
	}
	return registrable
}
