package main

import (
	"net/http"
	"testing"
)

func TestNativeHorseExactSixGETThreePOSTMethodInventory(t *testing.T) {
	gets, posts := 0, 0
	for _, kind := range []string{"index", "doit", "history", "book_list", "info", "classconfigall"} {
		path := "/games/horse/" + kind + ".html"
		if nativeAccountHorseMethod(http.MethodGet, path) {
			gets++
		}
		if nativeAccountHorseMethod(http.MethodPost, path) {
			posts++
		}
		if nativeAccountHorseMethod(http.MethodDelete, path) || nativeAccountHorseMethod(http.MethodGet, "/games/horse/"+kind+".aspx") {
			t.Fatal("invented or compatibility route admitted")
		}
	}
	if gets != 6 || posts != 3 {
		t.Fatal(gets, posts)
	}
}
