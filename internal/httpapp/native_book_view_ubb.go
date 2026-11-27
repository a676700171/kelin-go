package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeBookViewUBBPageSource interface {
	resolveBookViewUBB(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (nativeMemberResolvedPage, error)
}

func (s NativeMemberPages) resolveBookViewUBB(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (nativeMemberResolvedPage, error) {
	return s.resolve(ctx, r, values, session, NativeMemberLayoutView)
}

func (s NativeBookViewAddPages) resolveBookViewUBB(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (nativeMemberResolvedPage, error) {
	return s.Native.resolveBookViewUBB(ctx, r, values, session)
}

// The guide uses the same resolved site/class, display language, cookies and
// view layout as its parent editor, without issuing a form token or posting.
func (s *NativeBookViewAddService) LoadBookViewUBBPage(ctx context.Context, r *http.Request) (frontend.BookViewUBBView, []string, int, error) {
	var out frontend.BookViewUBBView
	if ctx == nil || r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Path != frontend.BookViewUBBPath || s == nil || s.Sessions == nil || nativeMemberLoginMissing(s.Pages) {
		return out, nil, 0, auth.ErrNativeBookViewAddPending
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return out, nil, http.StatusBadRequest, nil
	}
	for k, item := range q {
		if len(item) != 1 {
			return out, nil, http.StatusBadRequest, nil
		}
		switch k {
		case "siteid", "classid", "page":
			n, err := strconv.ParseInt(item[0], 10, 64)
			if err != nil || strconv.FormatInt(n, 10) != item[0] || n < 0 || n == 0 && k != "classid" {
				return out, nil, http.StatusBadRequest, nil
			}
		case "action":
			if item[0] != "class" {
				return out, nil, http.StatusBadRequest, nil
			}
		case "backurl":
		default:
			return out, nil, http.StatusBadRequest, nil
		}
	}
	page := q.Get("page")
	var back, home string
	if q.Get("backurl") != "" {
		back, _, home, err = frontend.BookViewUBBLinks(q.Get("siteid"), q.Get("classid"), page)
		if err != nil || len(q) != 5 || back != q.Get("backurl") {
			return out, nil, http.StatusBadRequest, nil
		}
	} else if page == "" {
		page = "1"
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return out, nil, 0, err
	}
	var cookie *string
	for _, c := range r.Cookies() {
		if c.Name == ASPNETSessionCookieName {
			if cookie != nil {
				return out, nil, http.StatusBadRequest, nil
			}
			v := c.Value
			cookie = &v
		}
	}
	pages, ok := s.Pages.(nativeBookViewUBBPageSource)
	if !ok {
		return out, nil, 0, auth.ErrNativeBookViewAddPending
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return out, nil, 0, err
	}
	release := session.LockRequest()
	defer release()
	p, err := pages.resolveBookViewUBB(ctx, r, values, session)
	if err != nil {
		return out, nil, 0, err
	}
	cookies := slices.Clone(p.cookies)
	if emit {
		c, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return out, nil, 0, err
		}
		cookies = append(cookies, c)
	}
	if p.access == NativeMemberLoginDenied {
		return out, cookies, http.StatusForbidden, nil
	}
	if p.access != NativeMemberLoginAllowed || p.envelope.Site == nil ||
		(q.Has("siteid") && p.context.SiteID != q.Get("siteid")) || (q.Has("classid") && p.context.ClassID != q.Get("classid")) {
		return out, nil, 0, auth.ErrNativeBookViewAddPending
	}
	if back == "" {
		back, home, err = frontend.BookViewUBBDirectLinks(p.context.SiteID, p.context.ClassID, page)
		if err != nil {
			return out, nil, 0, err
		}
	}
	out = frontend.BookViewUBBView{PageContext: frontend.ClonePageContext(p.context), CustomLayout: p.layout, Money: p.envelope.Site.SiteMoneyName, Page: page, Back: back, Home: home}
	out.SID = ""
	return out, cookies, http.StatusOK, nil
}
