package main

import "testing"

func TestNativeAlbumRouteDraftRejectsWildcardsAndDownloads(t *testing.T) {
	for _, pair := range [][2]string{{"/album/*file", "/album/book_view.html"}, {"/temp/*file", "/temp/picture/:file"}, {"/temp/picture/existing.jpg", "/temp/picture/:file"}, {"/album/:page", "/album/book_view.html"}} {
		if !nativeAlbumRouteOverlap(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
	for _, pair := range [][2]string{{"/bbs/userinfo.html", "/album/book_view.html"}, {"/temp/style.css", "/temp/picture/:file"}, {"/album/upload/:file", "/album/book_view.html"}} {
		if nativeAlbumRouteOverlap(pair[0], pair[1]) {
			t.Fatal(pair)
		}
	}
}
