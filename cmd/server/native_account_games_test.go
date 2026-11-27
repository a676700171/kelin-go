package main

import (
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeGamesDirectoryUninstalledControlsRemainPending(t *testing.T) {
	registrar := &nativeAccountGamesDirectoryRegistrar{}
	for _, path := range []string{frontend.NativeGamesDirectoryPath, frontend.HomepagePath, "/games/waBao/index.html", "/games/waBao/book_list.html", "/games/happyTen/index.html"} {
		if registrar.InstalledGamesControl(path) {
			t.Fatalf("uninstalled path promoted: %s", path)
		}
	}
}

func TestNativeGamesDirectoryOnlyExplicitOriginalModulePaths(t *testing.T) {
	for _, value := range []string{"Games/index.aspx", "/Games/gamesindex.aspx", "/Games/gamesindex.html"} {
		if !nativeAccountGamesModulePath(value) {
			t.Fatal(value)
		}
	}
	for _, value := range []string{"games/other.aspx", "games/index.html", "https://example.invalid/Games/gamesindex.aspx", "/games/waBao/index.html", "games/../Games/gamesindex.aspx"} {
		if nativeAccountGamesModulePath(value) {
			t.Fatal("unexpected module accepted: " + value)
		}
	}
}
