package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func (s *nativeBookViewAddTestSource) resolveBookViewUBB(_ context.Context, _ *http.Request, _ legacy.RequestValues, session *ASPNETSession) (nativeMemberResolvedPage, error) {
	s.session = session
	return nativeMemberResolvedPage{
		envelope: NativeMemberRequestEnvelope{Site: s.page.Policy.Site}, access: s.page.Access,
		context: s.page.Context, layout: s.page.Layout, cookies: s.page.Cookies,
	}, nil
}

func nativeBookViewUBBFixtureURL(t *testing.T) (back, help, home string) {
	t.Helper()
	back, help, home, err := frontend.BookViewUBBLinks("1000", "12", "3")
	if err != nil {
		t.Fatal(err)
	}
	return back, help, home
}

func TestNativeBookViewUBBVisitKeepsEditorState(t *testing.T) {
	service, source, db := nativeBookViewAddHTTPFixture(t, "02")
	back, help, home := nativeBookViewUBBFixtureURL(t)
	source.page.Layout = &frontend.NativePageLayout{}
	source.page.Cookies = []string{"lang=0; Path=/"}
	load := func(r *http.Request) []string {
		t.Helper()
		view, cookies, status, err := service.LoadBookViewUBBPage(context.Background(), r)
		if err != nil || status != http.StatusOK {
			t.Fatalf("status %d, err %v", status, err)
		}
		if view.SiteID != "1000" || view.ClassID != "12" || view.Page != "3" || view.Lang != source.page.Context.Lang || view.CustomLayout != source.page.Layout || view.Back != back || view.Home != home || view.Money != "coin" {
			t.Fatalf("guide lost editor context: %+v", view)
		}
		return cookies
	}
	cookies := load(httptest.NewRequest(http.MethodGet, help, nil))
	session := source.session
	if session == nil {
		t.Fatal("missing resolved session")
	}
	header, err := ASPNETSessionCookieHeader(session.ID())
	if err != nil || !slices.Equal(cookies, []string{source.page.Cookies[0], header}) {
		t.Fatalf("initial cookies %v, err %v", cookies, err)
	}
	for _, key := range []string{nativeBookViewAddCSRF, nativeBookViewAddAttempt} {
		if _, ok := session.GetString(key); ok {
			t.Fatalf("guide created editor state: %s", key)
		}
		session.SetString(key, "existing-"+key)
	}
	r := httptest.NewRequest(http.MethodGet, help, nil)
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	if cookies := load(r); !slices.Equal(cookies, source.page.Cookies) {
		t.Fatalf("unexpected replacement cookies: %v", cookies)
	}
	for _, key := range []string{nativeBookViewAddCSRF, nativeBookViewAddAttempt} {
		if got, ok := source.session.GetString(key); !ok || got != "existing-"+key {
			t.Fatalf("guide changed editor state: %s", key)
		}
	}
	if db.extras != 0 || db.classes != 0 || db.writes != 0 {
		t.Fatalf("guide invoked posting store: %+v", db)
	}
}

func TestNativeBookViewUBBRejectsAmbiguousNavigationBeforePageLoad(t *testing.T) {
	_, help, _ := nativeBookViewUBBFixtureURL(t)
	for _, tc := range []struct {
		name string
		edit func(*http.Request)
	}{
		{"missing page", func(r *http.Request) { q := r.URL.Query(); q.Del("page"); r.URL.RawQuery = q.Encode() }},
		{"duplicate class", func(r *http.Request) { r.URL.RawQuery += "&classid=12" }},
		{"unexpected parameter", func(r *http.Request) { r.URL.RawQuery += "&extra=1" }},
		{"different return", func(r *http.Request) {
			q := r.URL.Query()
			q.Set("backurl", frontend.HomepagePath)
			r.URL.RawQuery = q.Encode()
		}},
		{"cross-site editor", func(r *http.Request) {
			q := r.URL.Query()
			back, _, _, _ := frontend.BookViewUBBLinks("1001", "12", "3")
			q.Set("backurl", back)
			r.URL.RawQuery = q.Encode()
		}},
		{"cross-forum editor", func(r *http.Request) {
			q := r.URL.Query()
			back, _, _, _ := frontend.BookViewUBBLinks("1000", "13", "3")
			q.Set("backurl", back)
			r.URL.RawQuery = q.Encode()
		}},
		{"invalid direct page", func(r *http.Request) { r.URL.RawQuery = "page=0" }},
		{"ambiguous direct site", func(r *http.Request) { r.URL.RawQuery = "siteid=&siteid=1000" }},
		{"cross-site MyFile", func(r *http.Request) { r.URL.RawQuery = "siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1001" }},
		{"invalid action", func(r *http.Request) {
			q := r.URL.Query()
			q.Set("action", "other")
			r.URL.RawQuery = q.Encode()
		}},
		{"malformed escape", func(r *http.Request) { r.URL.RawQuery += "%zz" }},
		{"duplicate session", func(r *http.Request) {
			for i := 0; i < 2; i++ {
				r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: "aaaaaaaaaaaaaaaaaaaaaaaa"})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, source, _ := nativeBookViewAddHTTPFixture(t, "02")
			r := httptest.NewRequest(http.MethodGet, help, nil)
			tc.edit(r)
			_, cookies, status, err := service.LoadBookViewUBBPage(context.Background(), r)
			if err != nil || status != http.StatusBadRequest || len(cookies) != 0 || source.session != nil {
				t.Fatalf("status %d, cookies %v, page loaded %v, err %v", status, cookies, source.session != nil, err)
			}
		})
	}
}

func TestNativeBookViewUBBDirectVisitReturnsToResolvedMyFile(t *testing.T) {
	for _, tc := range []struct{ query, class, page string }{
		{"", "0", "1"},
		{"?siteid=1000", "0", "1"},
		{"?siteid=1000&classid=12&page=4&backurl=&action=class", "12", "4"},
	} {
		t.Run("direct"+tc.query, func(t *testing.T) {
			service, source, _ := nativeBookViewAddHTTPFixture(t, "02")
			source.page.Context.ClassID = tc.class
			r := httptest.NewRequest(http.MethodGet, frontend.BookViewUBBPath+tc.query, nil)
			view, _, status, err := service.LoadBookViewUBBPage(context.Background(), r)
			if err != nil || status != http.StatusOK || view.Page != tc.page || view.Back != frontend.MyFilePath+"?siteid=1000" ||
				view.Home != frontend.HomepagePath+"?classid=0&siteid=1000" {
				t.Fatalf("direct guide: status %d, page %q, back %q, home %q, err %v", status, view.Page, view.Back, view.Home, err)
			}
		})
	}
}

func TestNativeBookViewUBBRequiresAdmittedMatchingPage(t *testing.T) {
	_, help, _ := nativeBookViewUBBFixtureURL(t)
	service, source, _ := nativeBookViewAddHTTPFixture(t, "02")
	source.page.Access = NativeMemberLoginDenied
	source.page.Cookies = []string{"lang=0; Path=/"}
	r := httptest.NewRequest(http.MethodGet, help, nil)
	view, cookies, status, err := service.LoadBookViewUBBPage(context.Background(), r)
	if err != nil || status != http.StatusForbidden || !slices.Contains(cookies, source.page.Cookies[0]) || view.Back != "" {
		t.Fatalf("denied: status %d, cookies %v, back %q, err %v", status, cookies, view.Back, err)
	}
	source.page.Access = NativeMemberLoginAllowed
	source.page.Context.ClassID = "13"
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: source.session.ID()})
	view, _, _, err = service.LoadBookViewUBBPage(context.Background(), r)
	if !errors.Is(err, auth.ErrNativeBookViewAddPending) || view.Back != "" {
		t.Fatalf("mismatched forum accepted: back %q, err %v", view.Back, err)
	}
}
