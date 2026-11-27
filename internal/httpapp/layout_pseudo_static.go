package httpapp

import (
	"net/http"
	"regexp"
)

var layoutWAPIndexAlias = regexp.MustCompile(`(?i)^/wapindex-([0-9]+)-([0-9]+)\.html$`)
var layoutBBSListAlias = regexp.MustCompile(`(?i)^/bbslist-([0-9]+)(?:-([0-9]+))?\.html$`)
var layoutBBSViewAlias = regexp.MustCompile(`(?i)^/bbs-([0-9]+)\.html$`)

// The saved rewrite rules establish the decimal field positions. BBS links
// deliberately use the retained Book_List flow, not the new package's list type.
// RequestURI remains the browser's RawUrl; only the effective URL is rewritten.
func rewriteLayoutPseudoStatic(r *http.Request) bool {
	if r == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) || r.URL == nil || r.URL.RawPath != "" {
		return false
	}
	var target, query string
	if parts := layoutWAPIndexAlias.FindStringSubmatch(r.URL.Path); r.Method == http.MethodGet && parts != nil {
		target = "/wapindex.aspx"
		query = "siteid=" + parts[1] + "&classid=" + parts[2]
	} else if parts := layoutBBSListAlias.FindStringSubmatch(r.URL.Path); r.Method == http.MethodGet && parts != nil {
		target = "/bbs/book_list.aspx"
		query = "classid=" + parts[1]
		if parts[2] != "" {
			query += "&page=" + parts[2]
		}
	} else if parts := layoutBBSViewAlias.FindStringSubmatch(r.URL.Path); parts != nil {
		target = "/bbs/view.aspx"
		query = "id=" + parts[1]
	} else {
		return false
	}
	if r.URL.RawQuery != "" {
		query += "&" + r.URL.RawQuery
	}
	effective := *r.URL
	effective.Path = target
	// Do not decode, reorder, or replace duplicate keys in the original query.
	effective.RawQuery = query
	r.URL = &effective
	return true
}
