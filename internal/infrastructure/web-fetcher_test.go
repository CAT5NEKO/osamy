package infrastructure

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type testRoundTripper func(request *http.Request) (*http.Response, error)

func (roundTrip testRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

type trackingReadCloser struct {
	reader io.Reader
	closed int32
}

func (body *trackingReadCloser) Read(buffer []byte) (int, error) {
	return body.reader.Read(buffer)
}

func (body *trackingReadCloser) Close() error {
	atomic.StoreInt32(&body.closed, 1)
	return nil
}

func TestWebFetcherClosesOriginalBody(t *testing.T) {
	body := &trackingReadCloser{reader: strings.NewReader("body")}
	client := &http.Client{
		Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       body,
				Request:    request,
			}, nil
		}),
	}

	fetcher := NewWebFetcher(client)
	response, fetchError := fetcher.Fetch(context.Background(), "https://example.com")
	if fetchError != nil {
		t.Fatalf("fetch failed: %v", fetchError)
	}
	if _, readError := io.ReadAll(response.Body); readError != nil {
		t.Fatalf("read failed: %v", readError)
	}
	if closeError := response.Body.Close(); closeError != nil {
		t.Fatalf("close failed: %v", closeError)
	}
	if atomic.LoadInt32(&body.closed) != 1 {
		t.Fatalf("expected original response body to be closed")
	}
}

func TestWebFetcherDoClosesOriginalBody(t *testing.T) {
	body := &trackingReadCloser{reader: strings.NewReader("body")}
	client := &http.Client{
		Transport: testRoundTripper(func(request *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       body,
				Request:    request,
			}, nil
		}),
	}

	fetcher := NewWebFetcher(client)
	request, requestError := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com", nil)
	if requestError != nil {
		t.Fatalf("request creation failed: %v", requestError)
	}
	response, fetchError := fetcher.Do(request)
	if fetchError != nil {
		t.Fatalf("fetch failed: %v", fetchError)
	}
	if closeError := response.Body.Close(); closeError != nil {
		t.Fatalf("close failed: %v", closeError)
	}
	if atomic.LoadInt32(&body.closed) != 1 {
		t.Fatalf("expected original response body to be closed")
	}
}
