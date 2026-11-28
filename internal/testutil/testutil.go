package testutil

import (
	"embed"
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
