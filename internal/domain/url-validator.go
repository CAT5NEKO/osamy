package domain

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

const MaxUrlLength = 2048

var privateNetworks []*net.IPNet

func init() {
	privateCidrs := []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"127.0.0.0/8",
		"169.254.0.0/16",
		"100.64.0.0/10",
		"0.0.0.0/8",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"224.0.0.0/4",
		"240.0.0.0/4",
		"::1/128",
		"::/128",
		"fc00::/7",
		"fe80::/10",
		"ff00::/8",
		"64:ff9b::/96",
		"64:ff9b:1::/48",
		"100::/64",
		"2001::/32",
		"2001:2::/48",
		"2001:10::/28",
		"2001:20::/28",
		"2001:db8::/32",
		"2002::/16",
		"3fff::/20",
	}

	for _, cidr := range privateCidrs {
		_, network, _ := net.ParseCIDR(cidr)
		privateNetworks = append(privateNetworks, network)
	}
}

func IsAllowedTargetPort(port string) bool {
	return port == "" || port == "80" || port == "443"
}

func ValidateTargetUrl(targetUrl string) error {
	if len(targetUrl) > MaxUrlLength {
		return fmt.Errorf("url exceeds maximum length of %d characters", MaxUrlLength)
	}
	loweredUrl := strings.ToLower(targetUrl)
	if strings.ContainsAny(targetUrl, "\r\n\t") ||
		strings.Contains(loweredUrl, "%0d") ||
		strings.Contains(loweredUrl, "%0a") ||
		strings.Contains(loweredUrl, "%09") ||
		strings.Contains(loweredUrl, "%00") {
		return fmt.Errorf("url contains control characters")
	}

	parsedUrl, parseError := url.Parse(targetUrl)
	if parseError != nil {
		return fmt.Errorf("invalid url format")
	}
	if parsedUrl.User != nil {
		return fmt.Errorf("url with user information is not allowed")
	}

	scheme := strings.ToLower(parsedUrl.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported url scheme")
	}

	hostname := parsedUrl.Hostname()
	if hostname == "" {
		return fmt.Errorf("empty hostname")
	}
	if !IsAllowedTargetPort(parsedUrl.Port()) {
		return fmt.Errorf("unsupported port")
	}

	if IsPrivateHostname(hostname) {
		return fmt.Errorf("access to private addresses is not allowed")
	}

	return nil
}

func IsPrivateHostname(hostname string) bool {
	normalized := strings.TrimSuffix(strings.ToLower(hostname), ".")
	if normalized == "localhost" || normalized == "localhost.localdomain" {
		return true
	}
	if strings.HasSuffix(normalized, ".localhost") ||
		strings.HasSuffix(normalized, ".local") ||
		strings.HasSuffix(normalized, ".internal") ||
		strings.HasSuffix(normalized, ".home.arpa") {
		return true
	}

	parsedIp := net.ParseIP(normalized)
	if parsedIp == nil {
		return false
	}

	return IsPrivateIp(parsedIp)
}

func IsPrivateIp(ipAddress net.IP) bool {
	if ipAddress == nil {
		return true
	}
	if ipv4 := ipAddress.To4(); ipv4 != nil {
		ipAddress = ipv4
	}
	if ipAddress.IsPrivate() ||
		ipAddress.IsLoopback() ||
		ipAddress.IsLinkLocalUnicast() ||
		ipAddress.IsLinkLocalMulticast() ||
		ipAddress.IsInterfaceLocalMulticast() ||
		ipAddress.IsMulticast() ||
		ipAddress.IsUnspecified() {
		return true
	}

	for _, network := range privateNetworks {
		if network.Contains(ipAddress) {
			return true
		}
	}
	return false
}
