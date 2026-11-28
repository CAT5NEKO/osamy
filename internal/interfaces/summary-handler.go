package interfaces

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/CAT5NEKO/osamy/internal/domain"
)

type SummaryProvider interface {
	GetSummary(ctx context.Context, url string) (*domain.PageSummary, error)
}

type SummaryHandler struct {
	summaryService SummaryProvider
}

func NewSummaryHandler(summaryService SummaryProvider) *SummaryHandler {
	return &SummaryHandler{
		summaryService: summaryService,
	}
}

func (handler *SummaryHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	handler.setSecurityHeaders(writer)

	if request.Method != http.MethodGet {
		writer.Header().Set("Allow", http.MethodGet)
		handler.writeError(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	targetUrl := request.URL.Query().Get("url")
	if targetUrl == "" {
		handler.writeError(writer, "url parameter is required", http.StatusBadRequest)
		return
	}

	if validationError := domain.ValidateTargetUrl(targetUrl); validationError != nil {
		log.Printf("URL validation failed: %v", validationError)
		handler.writeError(writer, "invalid url", http.StatusBadRequest)
		return
	}

	pageSummary, summaryError := handler.summaryService.GetSummary(request.Context(), targetUrl)
	if summaryError != nil {
		handler.writeServiceError(writer, targetUrl, summaryError)
		return
	}

	if pageSummary == nil {
		handler.writeError(writer, "failed to fetch summary", http.StatusNotFound)
		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "public, max-age=3600")
	if encodeError := json.NewEncoder(writer).Encode(pageSummary); encodeError != nil {
		log.Printf("JSON encode failed: %v", encodeError)
	}
}

func (handler *SummaryHandler) writeServiceError(writer http.ResponseWriter, targetUrl string, summaryError error) {
	log.Printf("Summary fetch failed for %s: %v", targetUrl, summaryError)

	switch {
	case errors.Is(summaryError, domain.ErrRateLimited):
		writer.Header().Set("Retry-After", "60")
		handler.writeError(writer, "upstream rate limited", http.StatusTooManyRequests)
	case errors.Is(summaryError, domain.ErrUpstreamUnavailable):
		handler.writeError(writer, "upstream unavailable", http.StatusBadGateway)
	case errors.Is(summaryError, context.DeadlineExceeded):
		handler.writeError(writer, "upstream timeout", http.StatusGatewayTimeout)
	case errors.Is(summaryError, context.Canceled):
		handler.writeError(writer, "request canceled", http.StatusRequestTimeout)
	default:
		handler.writeError(writer, "failed to process request", http.StatusInternalServerError)
	}
}

func (handler *SummaryHandler) writeError(writer http.ResponseWriter, message string, statusCode int) {
	writer.Header().Set("Cache-Control", "no-store")
	http.Error(writer, message, statusCode)
}

func (handler *SummaryHandler) setSecurityHeaders(writer http.ResponseWriter) {
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("X-Frame-Options", "DENY")
	writer.Header().Set("Content-Security-Policy", "default-src 'none'")
}
