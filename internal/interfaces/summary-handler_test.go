package interfaces

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type fakeSummaryProvider struct {
	summary *domain.PageSummary
	err     error
}

func (provider *fakeSummaryProvider) GetSummary(ctx context.Context, url string) (*domain.PageSummary, error) {
	return provider.summary, provider.err
}

func performRequest(provider *fakeSummaryProvider, method string, target string) *httptest.ResponseRecorder {
	handler := NewSummaryHandler(provider)
	request := httptest.NewRequest(method, target, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestSummaryHandlerRequiresUrl(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{}, http.MethodGet, "/")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestSummaryHandlerRejectsInvalidUrl(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{}, http.MethodGet, "/?url=ftp%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestSummaryHandlerRejectsNonGet(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{}, http.MethodPost, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if recorder.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("unexpected Allow header: %s", recorder.Header().Get("Allow"))
	}
}

func TestSummaryHandlerNotFound(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected cache control: %s", recorder.Header().Get("Cache-Control"))
	}
}

func TestSummaryHandlerSuccess(t *testing.T) {
	summary := domain.NewPageSummary("https://example.com")
	summary.SetTitle("Example")
	summary.SetSiteName("Example Site")
	summary.Finalize()

	recorder := performRequest(&fakeSummaryProvider{summary: summary}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"sitename":"Example Site"`) {
		t.Fatalf("unexpected body: %s", recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("unexpected cache control: %s", recorder.Header().Get("Cache-Control"))
	}
}

func TestSummaryHandlerRateLimited(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{err: domain.ErrRateLimited}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
	if recorder.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header")
	}
}

func TestSummaryHandlerUpstreamUnavailable(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{err: domain.ErrUpstreamUnavailable}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusBadGateway {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestSummaryHandlerTimeout(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{err: context.DeadlineExceeded}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusGatewayTimeout {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestSummaryHandlerInternalError(t *testing.T) {
	recorder := performRequest(&fakeSummaryProvider{err: errors.New("failed")}, http.MethodGet, "/?url=https%3A%2F%2Fexample.com")
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected status: %d", recorder.Code)
	}
}

func TestSummaryHandlerRateLimitWindow(t *testing.T) {
	limiter := NewRateLimiterWithLimit(1, time.Minute, 10)
	defer limiter.Stop()

	first := limiter.IsAllowed("1.2.3.4")
	second := limiter.IsAllowed("1.2.3.4")
	if !first || second {
		t.Fatalf("unexpected limiter results: first=%t second=%t", first, second)
	}
}
