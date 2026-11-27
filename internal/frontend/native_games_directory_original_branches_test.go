package frontend

import (
	"net/url"
	"testing"
)

func TestNativeGamesDirectoryPreservesOriginalHTMLThreeFour(t *testing.T) {
	for _, version := range []string{"2", "3", "4"} {
		view := nativeGamesDirectoryTestView()
		view.SourceVersion = version
		if err := ValidateNativeGamesDirectoryView(view); err != nil {
			t.Fatalf("original HTML else branch rejected version %s: %v", version, err)
		}
	}
}

func TestNativeGamesDirectoryPreservesOriginalClassZero(t *testing.T) {
	view := nativeGamesDirectoryTestView()
	view.ClassID, view.ClassName = "0", "\u6e38\u620f\u5927\u5385"
	rewrite := func(link *NativeGamesDirectoryLink) {
		if link.URL == "" {
			return
		}
		parsed, err := url.Parse(link.URL)
		if err != nil {
			t.Fatal(err)
		}
		query := parsed.Query()
		query.Set("classid", "0")
		parsed.RawQuery = query.Encode()
		link.URL = parsed.String()
	}
	for i := range view.Rows {
		rewrite(&view.Rows[i].Primary)
		for j := range view.Rows[i].Extra {
			rewrite(&view.Rows[i].Extra[j])
		}
	}
	if err := ValidateNativeGamesDirectoryView(view); err != nil {
		t.Fatalf("original classid=0 game hall rejected: %v", err)
	}
}
