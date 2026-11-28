package testutil

import (
	"embed"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

//go:embed testdata/*
var fixtureFiles embed.FS

func LoadFixture(t testing.TB, name string) string {
	t.Helper()
	data, readError := fixtureFiles.ReadFile("testdata/" + name)
	if readError != nil {
		t.Fatalf("failed to read fixture %s: %v", name, readError)
	}
	return string(data)
}

func NewFixtureServer(t testing.TB, fixtures map[string]string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		name := strings.TrimPrefix(request.URL.Path, "/")
		body, exists := fixtures[name]
		if !exists {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(writer, body)
	}))
	t.Cleanup(server.Close)
	return server
}
