package httpapp

import (
	"net/url"
	"strings"
)

// Persisted original module names are recognized descriptors, not ASPX routes.
// Availability still requires the installed same-engine real waBao registrar.
func NativeGamesWaBaoModulePath(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" || u.RawPath != "" || u.Fragment != "" || strings.ContainsAny(raw, "\\\r\n\t\x00") {
		return "", false
	}
	switch strings.ToLower(strings.TrimPrefix(u.Path, "/")) {
	case "games/wabao/index.aspx", "games/wabao/index.html":
		return "/games/waBao/index.html", true
	case "games/wabao/doit.aspx", "games/wabao/doit.html":
		return "/games/waBao/doit.html", true
	case "games/wabao/info.aspx", "games/wabao/info.html":
		return "/games/waBao/info.html", true
	case "games/wabao/book_list.aspx", "games/wabao/book_list.html":
		return "/games/waBao/book_list.html", true
	case "games/wabao/book_list_bet.aspx", "games/wabao/book_list_bet.html":
		return "/games/waBao/book_list_bet.html", true
	case "games/wabao/book_list_win.aspx", "games/wabao/book_list_win.html":
		return "/games/waBao/book_list_win.html", true
	case "games/wabao/book_user_win.aspx", "games/wabao/book_user_win.html":
		return "/games/waBao/book_user_win.html", true
	case "games/wabao/rank.aspx", "games/wabao/rank.html":
		return "/games/waBao/rank.html", true
	case "games/wabao/rank_list.aspx", "games/wabao/rank_list.html":
		return "/games/waBao/rank_list.html", true
	case "games/wabao/rank_list_back.aspx", "games/wabao/rank_list_back.html":
		return "/games/waBao/rank_list_back.html", true
	}
	return "", false
}
