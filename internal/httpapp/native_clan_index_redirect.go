package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

const NativeClanIndexPath = "/clan/index.html"

var ErrNativeClanIndexRedirect = errors.New("native clan index redirect input is unavailable")

// The original index derives from Page, not WapPage: it reads only QueryString
// and redirects. Actual member/site permissions belong to the destination.
type NativeClanIndexRedirectService struct{}

func (NativeClanIndexRedirectService) ResolveClanIndexPage(ctx context.Context, r *http.Request) (frontend.ClanPageResult, error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeClanIndexPath {
		return frontend.ClanPageResult{}, ErrNativeClanIndexRedirect
	}
	if err := ctx.Err(); err != nil {
		return frontend.ClanPageResult{}, err
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return frontend.ClanPageResult{}, ErrNativeClanIndexRedirect
	}
	// QueryString.Get is case-insensitive and joins repeated values with commas.
	// Do not use Form, validate IDs as permission, or re-encode/reorder parameters.
	siteID := values.Query.Get("siteid").String()
	classID := values.Query.Get("classid").String()
	sid := values.Query.Get("sid").String()
	action := values.Query.Get("action").String()
	var target string
	switch action {
	case "webAdmin", "webAdmin00":
		target = "info.html?classid=" + classID
	default:
		hostRoot, err := nativeClanIndexOriginalHostRoot(r.Host)
		if err != nil {
			return frontend.ClanPageResult{}, err
		}
		path := "clan/main.html"
		if action == "wapAdmin" || action == "wapAdmin00" {
			path = "clan/info.html"
		}
		target = hostRoot + path + "?siteid=" + siteID + "&classid=" + classID + "&sid=" + sid
	}
	// Reject invalid header transport without interpreting SID as authorization.
	if strings.ContainsAny(target, "\x00\r\n") {
		return frontend.ClanPageResult{}, ErrNativeClanIndexRedirect
	}
	return frontend.ClanPageResult{Status: http.StatusFound, IndexRedirect: &frontend.ClanIndexRedirect{URL: target, Resolved: true}}, nil
}

func nativeClanIndexOriginalHostRoot(host string) (string, error) {
	if host == "" || strings.ContainsAny(host, "\x00\r\n\t /\\?#") {
		return "", ErrNativeClanIndexRedirect
	}
	root := "http://" + host + "/"
	u, err := url.Parse(root)
	if err != nil || u.Host != host || u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return "", ErrNativeClanIndexRedirect
	}
	return root, nil
}
