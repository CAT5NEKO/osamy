package infrastructure

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

const MaxFetchResponseBodySize = 4 * 1024 * 1024

const (
	discordBotUserAgent   = "Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)"
	facebookBotUserAgent  = "facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)"
	apiUserAgent          = "Osamy/1.0 (+https://github.com/CAT5NEKO/osamy)"
	defaultAcceptHeader   = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8"
	defaultAcceptLanguage = "ja,en-US;q=0.9,en;q=0.8"
)

type limitedReadCloser struct {
	reader io.Reader
	closer io.Closer
}

func (body *limitedReadCloser) Read(buffer []byte) (int, error) {
	return body.reader.Read(buffer)
}

func (body *limitedReadCloser) Close() error {
	return body.closer.Close()
}

type WebFetcher struct {
	httpClient *http.Client
	userAgents []string
}

func NewWebFetcher(httpClient *http.Client) *WebFetcher {
	return &WebFetcher{
		httpClient: httpClient,
		userAgents: []string{
			"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
		},
	}
}

func (fetcher *WebFetcher) Fetch(ctx context.Context, url string) (*http.Response, error) {
	return fetcher.fetchWithUserAgent(ctx, url, fetcher.userAgents[rand.Intn(len(fetcher.userAgents))])
}

func (fetcher *WebFetcher) FetchAsBot(ctx context.Context, url string) (*http.Response, error) {
	return fetcher.fetchWithUserAgent(ctx, url, discordBotUserAgent)
}

func (fetcher *WebFetcher) FetchAsFacebookBot(ctx context.Context, url string) (*http.Response, error) {
	return fetcher.fetchWithUserAgent(ctx, url, facebookBotUserAgent)
}

func (fetcher *WebFetcher) fetchWithUserAgent(ctx context.Context, url string, userAgent string) (*http.Response, error) {
	request, requestError := http.NewRequestWithContext(ctx, "GET", url, nil)
	if requestError != nil {
		return nil, requestError
	}

	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", defaultAcceptHeader)
	request.Header.Set("Accept-Language", defaultAcceptLanguage)

	return fetcher.Do(request)
}

func (fetcher *WebFetcher) FetchJSON(ctx context.Context, url string, value any) error {
	request, requestError := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if requestError != nil {
		return requestError
	}

	request.Header.Set("User-Agent", apiUserAgent)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Language", defaultAcceptLanguage)

	response, fetchError := fetcher.Do(request)
	if fetchError != nil {
		return fetchError
	}
	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return fmt.Errorf("%w: status %d", domain.ErrNotFound, response.StatusCode)
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return domain.ErrRateLimited
	default:
		return fmt.Errorf("request failed with status %d", response.StatusCode)
	}

	return DecodeJSONBody(response.Body, value)
}

func (fetcher *WebFetcher) Do(request *http.Request) (*http.Response, error) {
	if request.Header.Get("From") == "" {
		request.Header.Set("From", "https://github.com/CAT5NEKO/osamy")
	}

	response, fetchError := fetcher.httpClient.Do(request)
	if fetchError != nil {
		return nil, fetchError
	}

	response.Body = &limitedReadCloser{
		reader: io.LimitReader(response.Body, MaxFetchResponseBodySize),
		closer: response.Body,
	}

	return response, nil
}
