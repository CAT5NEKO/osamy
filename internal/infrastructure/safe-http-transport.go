package infrastructure

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

const MaxRedirectCount = 5

func NewSafeHttpTransport() *http.Transport {
	safeDialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	return &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, splitError := net.SplitHostPort(address)
			if splitError != nil {
				return nil, fmt.Errorf("invalid address: %s", address)
			}
			if !domain.IsAllowedTargetPort(port) {
				return nil, fmt.Errorf("connection to port %s is blocked", port)
			}

			resolvedAddresses, lookupError := net.DefaultResolver.LookupIPAddr(ctx, host)
			if lookupError != nil {
				return nil, lookupError
			}
			if len(resolvedAddresses) == 0 {
				return nil, fmt.Errorf("no addresses resolved for %s", host)
			}

			for _, resolvedAddress := range resolvedAddresses {
				if domain.IsPrivateIp(resolvedAddress.IP) {
					return nil, fmt.Errorf("connection to private address is blocked")
				}
			}

			var lastError error
			for _, resolvedAddress := range resolvedAddresses {
				connection, dialError := safeDialer.DialContext(ctx, network, net.JoinHostPort(resolvedAddress.String(), port))
				if dialError == nil {
					return connection, nil
				}
				lastError = dialError
			}
			return nil, lastError
		},
		ForceAttemptHTTP2: false,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"http/1.1"},
		},
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   4,
		MaxConnsPerHost:       8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableCompression:    false,
	}
}

func NewSafeRedirectPolicy() func(request *http.Request, via []*http.Request) error {
	return func(request *http.Request, via []*http.Request) error {
		if len(via) >= MaxRedirectCount {
			return fmt.Errorf("stopped after %d redirects", MaxRedirectCount)
		}

		if request.URL.User != nil {
			return fmt.Errorf("redirect with user information is blocked")
		}

		redirectHostname := request.URL.Hostname()
		if domain.IsPrivateHostname(redirectHostname) {
			return fmt.Errorf("redirect to private address is blocked")
		}
		if !domain.IsAllowedTargetPort(request.URL.Port()) {
			return fmt.Errorf("redirect to unsupported port is blocked")
		}

		scheme := request.URL.Scheme
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("redirect to non-http scheme is blocked")
		}

		return nil
	}
}
