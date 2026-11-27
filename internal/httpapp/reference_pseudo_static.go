package httpapp

import (
	"net/http"
	"regexp"
)

var referenceReplyAlias = regexp.MustCompile(`(?i)^/bbsre-([0-9]+)-([0-9]+)-([0-9]+)-([0-9]+)\.html$`)

func rewriteReferenceListPseudoStatic(r *http.Request) bool {
	if !referenceAliasRequest(r) {
		return false
	}
	parts := layoutBBSListAlias.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return false
	}
	query := "classid=" + parts[1]
	if parts[2] != "" {
		query += "&page=" + parts[2]
	}
	rewriteReferenceEffectiveURL(r, "/bbs/list.aspx", query)
	return true
}

func rewriteReferenceReplyPseudoStatic(r *http.Request) bool {
	if !referenceAliasRequest(r) {
		return false
	}
	parts := referenceReplyAlias.FindStringSubmatch(r.URL.Path)
	if parts == nil {
		return false
	}
	rewriteReferenceEffectiveURL(r, "/bbs/book_re.aspx", "siteid="+parts[1]+"&classid="+parts[2]+"&id="+parts[3]+"&page="+parts[4])
	return true
}

func referenceAliasRequest(r *http.Request) bool {
	return r != nil && r.URL != nil && r.URL.RawPath == "" && (r.Method == http.MethodGet || r.Method == http.MethodPost)
}

func rewriteReferenceEffectiveURL(r *http.Request, path, query string) {
	if r.URL.RawQuery != "" {
		query += "&" + r.URL.RawQuery
	}
	effective := *r.URL
	effective.Path, effective.RawQuery = path, query
	r.URL = &effective
}
