package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeFindIDPageFixture struct {
	page    NativeFindIDPage
	calls   int
	session *ASPNETSession
	err     error
}

func (f *nativeFindIDPageFixture) PrepareNativeFindIDPage(_ context.Context, r *http.Request, _ legacy.RequestValues, session *ASPNETSession) (NativeFindIDPage, error) {
	f.calls++
	if r.URL.Path != frontend.FindIDPath || session == nil || f.session == nil ||
		session.store != f.session.store || session.ID() != f.session.ID() || session.entry != f.session.entry {
		return NativeFindIDPage{}, errors.New("wrong real request or Session seam")
	}
	return f.page, f.err
}

type nativeFindIDStoreFixture struct {
	ids    []int64
	err    error
	sites  []int64
	emails []string
}

func (f *nativeFindIDStoreFixture) FindNativeMemberIDs(_ context.Context, site int64, email string) ([]int64, error) {
	f.sites = append(f.sites, site)
	f.emails = append(f.emails, email)
	return f.ids, f.err
}

func nativeFindIDServiceFixture(t *testing.T) (*NativeFindIDService, *nativeFindIDPageFixture, *nativeFindIDStoreFixture, *ASPNETSession) {
	t.Helper()
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	pages := &nativeFindIDPageFixture{session: session, page: NativeFindIDPage{SiteID: 1000, Access: NativeMemberLoginAllowed,
		Context: frontend.PageContext{SiteID: "1000", ClassID: "0", SiteName: "actual fixture site", Lang: "0"}}}
	store := &nativeFindIDStoreFixture{ids: []int64{100, 2, 10}}
	return &NativeFindIDService{Pages: pages, Sessions: sessions, Store: store}, pages, store, session
}

func nativeFindIDRequest(method, target string, form url.Values, session *ASPNETSession) *http.Request {
	var body string
	if form != nil {
		body = form.Encode()
	}
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	return r
}

func nativeFindIDIssuedForm(t *testing.T, s *NativeFindIDService, session *ASPNETSession) url.Values {
	t.Helper()
	result, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(http.MethodGet, frontend.FindIDPath+"?siteid=1000", nil, session))
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.FindIDForm || result.View.Form == nil || result.View.Receipt != nil {
		t.Fatal("real admitted FindID form failed", result, err)
	}
	form := url.Values{}
	for _, field := range result.View.Form.HiddenFields {
		form.Set(field.Name, field.Value)
	}
	form.Set("txtEmail", "Member+tag@Example.test")
	form.Set("btnQuery", "query ID")
	return form
}

func TestNativeFindIDServiceActualFormAndReadOnlyNumericReceipt(t *testing.T) {
	s, pages, store, session := nativeFindIDServiceFixture(t)
	form := nativeFindIDIssuedForm(t, s, session)
	if len(store.sites) != 0 || form.Get("sid") != "" || form.Get("classid") != "" || len(form.Get("csrf")) != 64 {
		t.Fatal("GET queried accounts or changed original hidden context")
	}
	result, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(http.MethodPost, frontend.FindIDPath, form, session))
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.FindIDQueryConfirmed || result.View.Receipt == nil ||
		!result.View.Receipt.QueryConfirmed || result.View.Receipt.ResultText != "2 / 10 / 100" || result.View.Form == nil || pages.calls != 2 {
		t.Fatal("actual site-local query did not produce admitted numeric receipt", result, err)
	}
	if !reflect.DeepEqual(store.sites, []int64{1000}) || !reflect.DeepEqual(store.emails, []string{form.Get("txtEmail")}) || !reflect.DeepEqual(store.ids, []int64{100, 2, 10}) {
		t.Fatal("query scope/mailbox or store-owned result was changed", store)
	}
	if _, err := frontend.NewFindIDFrontend(s); err != nil {
		t.Fatal(err)
	}
}

func TestNativeFindIDServiceEmptyAndInvalidEmailNeverInventReceipt(t *testing.T) {
	for _, email := range []string{"", " ", "not-email", "Name <member@example.test>", " member@example.test", "member@example.test\x00", strings.Repeat("a", 65) + "@example.test", strings.Repeat("a", 250) + "@example.test", "none@example.test"} {
		t.Run(email, func(t *testing.T) {
			s, _, store, session := nativeFindIDServiceFixture(t)
			store.ids = nil
			form := nativeFindIDIssuedForm(t, s, session)
			form.Set("txtEmail", email)
			result, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(http.MethodPost, frontend.FindIDPath, form, session))
			if err != nil || result.View.Receipt != nil || result.View.Form == nil {
				t.Fatal("empty/invalid/absent mailbox forged receipt or lost safe retry", result, err)
			}
			if email == "none@example.test" {
				if result.View.Outcome != frontend.FindIDNotFound || len(store.sites) != 1 {
					t.Fatal("true no rows was not NOTEXIST", result, store)
				}
			} else if result.View.Outcome != frontend.FindIDRequired || len(store.sites) != 0 {
				t.Fatal("invalid mailbox reached SQL", result, store)
			}
		})
	}
}

func TestNativeFindIDServiceRejectsSiteDriftAndCSRFReplayBeforeQuery(t *testing.T) {
	for _, kind := range []string{"submitted-site", "resolved-site", "submitted-sid", "missing-sid", "wrong-csrf", "replay", "wrong-action", "query-get"} {
		t.Run(kind, func(t *testing.T) {
			s, pages, store, session := nativeFindIDServiceFixture(t)
			form := nativeFindIDIssuedForm(t, s, session)
			switch kind {
			case "submitted-site":
				form.Set("siteid", "999")
			case "resolved-site":
				pages.page.SiteID, pages.page.Context.SiteID = 2000, "2000"
				form.Set("siteid", "2000")
			case "submitted-sid":
				form.Set("sid", "untrusted")
			case "missing-sid":
				form.Del("sid")
			case "wrong-csrf":
				form.Set("csrf", "wrong")
			case "wrong-action":
				form.Set("action", "gomod")
			case "replay":
				if _, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(http.MethodPost, frontend.FindIDPath, form, session)); err != nil {
					t.Fatal(err)
				}
			}
			method, target := http.MethodPost, frontend.FindIDPath
			if kind == "query-get" {
				method, target = http.MethodGet, frontend.FindIDPath+"?siteid=1000&action=query&txtEmail=member%40example.test"
				form = nil
			}
			result, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(method, target, form, session))
			wantQueries := 0
			if kind == "replay" {
				wantQueries = 1
			}
			if err != nil || result.Status != http.StatusForbidden || result.View.Outcome != frontend.FindIDDenied || result.View.Form != nil || result.View.Receipt != nil || len(store.sites) != wantQueries {
				t.Fatal("scope/CSRF/method rejection queried or leaked form/receipt", kind, result, err, store)
			}
		})
	}
}

func TestNativeFindIDServicePageDenialOrQueryFailureIsNotNotFound(t *testing.T) {
	for _, kind := range []string{"denied", "page-error", "query-error", "invalid-row", "expired-session"} {
		t.Run(kind, func(t *testing.T) {
			s, pages, store, session := nativeFindIDServiceFixture(t)
			form := nativeFindIDIssuedForm(t, s, session)
			switch kind {
			case "denied":
				pages.page.Access, pages.page.DenialMessage = NativeMemberLoginDenied, "actual site denied"
			case "page-error":
				pages.err = errors.New("page read failed")
			case "query-error":
				store.err = errors.New("private database error")
			case "invalid-row":
				store.ids = []int64{1, 0}
			case "expired-session":
				unlock := session.LockRequest()
				if !session.Abandon() {
					t.Fatal("session abandon failed")
				}
				unlock()
			}
			result, err := s.LoadFindIDPage(context.Background(), nativeFindIDRequest(http.MethodPost, frontend.FindIDPath, form, session))
			if kind == "denied" {
				if err != nil || result.View.Outcome != frontend.FindIDDenied || result.View.Form != nil || len(store.sites) != 0 {
					t.Fatal("site denial queried", result, err)
				}
			} else if err == nil || !reflect.DeepEqual(result, frontend.FindIDResult{}) || strings.Contains(err.Error(), "private database error") {
				t.Fatal("failed lookup became a partial receipt or NOTEXIST", kind, result, err)
			}
		})
	}
}

func TestNativeFindIDServiceParserRejectsDuplicateUnknownAndUnsupportedMIME(t *testing.T) {
	for _, kind := range []string{"duplicate", "query-form-duplicate", "unknown", "mime", "oversized"} {
		t.Run(kind, func(t *testing.T) {
			s, pages, store, session := nativeFindIDServiceFixture(t)
			form := nativeFindIDIssuedForm(t, s, session)
			target := frontend.FindIDPath
			switch kind {
			case "duplicate":
				form.Add("txtEmail", "other@example.test")
			case "query-form-duplicate":
				target += "?siteid=1000"
			case "unknown":
				form.Set("password", "not-needed")
			case "oversized":
				form.Set("txtEmail", strings.Repeat("a", 33000))
			}
			request := nativeFindIDRequest(http.MethodPost, target, form, session)
			if kind == "mime" {
				request.Header.Set("Content-Type", "application/json")
			}
			result, err := s.LoadFindIDPage(context.Background(), request)
			if err == nil || !reflect.DeepEqual(result, frontend.FindIDResult{}) || pages.calls != 1 || len(store.sites) != 0 {
				t.Fatal("malformed request reached site/query work", kind, result, err)
			}
		})
	}
}
