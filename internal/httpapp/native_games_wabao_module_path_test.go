package httpapp

import "testing"

func TestNativeGamesWaBaoModulesAreExplicitDescriptors(t *testing.T) {
	for _, page := range []string{"index", "doit", "info", "book_list", "book_list_bet", "book_list_win", "book_user_win", "rank", "rank_list", "rank_list_back"} {
		for _, suffix := range []string{".aspx", ".html"} {
			raw := "/Games/waBao/" + page + suffix + "?siteid=1000&classid=0"
			got, recognized := NativeGamesWaBaoModulePath(raw)
			want := "/games/waBao/" + page + ".html"
			if !recognized || got != want {
				t.Fatal(raw, got, recognized)
			}
			got, recognized = nativeHomepageModulePath(raw)
			if !recognized || got != want {
				t.Fatal("DOM module descriptor was not wired", raw, got)
			}
		}
	}
	for _, raw := range []string{"/games/waBao/admin_bet.aspx", "/games/waBao/classconfigall.aspx", "/games/chat/book_re.aspx", "/games/happyTen/index.aspx", "/games/waBao/other.aspx", "/games/waBao/../waBao/index.aspx", "https://example.invalid/games/waBao/index.aspx", "//example.invalid/games/waBao/index.aspx", "/games/waBao/%69ndex.aspx", "/games/waBao/index.aspx#x", "/games/waBao/index.aspx\x00"} {
		if _, recognized := NativeGamesWaBaoModulePath(raw); recognized {
			t.Fatal("unowned descriptor accepted", raw)
		}
	}
}
