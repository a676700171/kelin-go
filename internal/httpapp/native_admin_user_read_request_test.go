package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeUserReadSingleForm(session *ASPNETSession, form url.Values, cookie bool) *http.Request {
	r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), form)
	if cookie {
		r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	}
	return r
}

func TestNativeAdminUserReadOpenerOnlyAllowsOriginalFormCheckboxMultiplicity(t *testing.T) {
	_, _, _, _, session := nativeAdminReadsTestFixture(t, "01")
	r := nativeUserReadSingleForm(session, nil, true)
	r.Body = io.NopCloser(strings.NewReader("chkSelect=72&CHKSELECT=71&chkSelect=72&TextBox8=000123"))
	page, err := openNativeAdminUserReadPage(session.store, r)
	if err != nil || page == nil || page.values.Form.Get("chkSelect").String() != "72,71,72" || page.values.Form.Get("TextBox8").String() != "000123" {
		t.Fatal("original checkbox multiplicity lost DOM order/duplicates", err)
	}
	form := url.Values{"chkSelect": {"72", "71"}}
	if page, err := openNativeAdminPage(session.store, nativeUserReadSingleForm(session, form, true)); page != nil || !errors.Is(err, errNativeAdminRequest) {
		t.Fatal("shared opener was widened", err)
	}
	for _, test := range []struct{ query, body string }{
		{"chkSelect=72&chkSelect=71", ""}, {"tb_page=1&TB_PAGE=2", ""},
		{"", "TextBox8=123&textbox8=456"}, {"", "csrf=a&csrf=b"},
		{"", "CommandType=Lock&CommandType=UnLock"}, {"", "hidHangBiaoShis=72&hidHangBiaoShis=71"},
		{"", "chkAll=on&chkAll=on"}, {"", "chkSelect=72&chkSelect=%FF"}, {"bad=%GG", ""},
	} {
		r := nativeUserReadSingleForm(session, nil, true)
		r.URL.RawQuery = test.query
		r.Body = io.NopCloser(strings.NewReader(test.body))
		if page, err := openNativeAdminUserReadPage(session.store, r); page != nil || !errors.Is(err, errNativeAdminUserRequestMalformed) {
			t.Fatal("invalid non-checkbox transport admitted", test, err)
		}
	}
}

func TestNativeAdminUserReadMalformed400DoesNotReadOrMaskMissingSession(t *testing.T) {
	reads, _, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	accounts.reads, data.events = nil, nil
	response, err := reads.users(context.Background(), nativeAdminReadsRequest("/admin/usermanage.html?TextBox8=one&TEXTBOX8=two", session, true))
	if err != nil || response.Status != http.StatusBadRequest || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Type") != "text/plain; charset=utf-8" || len(response.Header.Values("Set-Cookie")) != 0 || len(accounts.reads) != 0 || len(data.events) != 0 {
		t.Fatal("malformed request became 503 or private read", response, err)
	}
	reads.dependencies.Sessions = nil
	response, err = reads.users(context.Background(), nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	if err == nil || errors.Is(err, errNativeAdminUserRequestMalformed) || !reflect.DeepEqual(response, Response{}) {
		t.Fatal("missing real Session dependency became ready/client400", response, err)
	}
}

func TestNativeAdminUserReadEmptyCommandSearchKeepsQQCurrentPageAndSort(t *testing.T) {
	for _, role := range []string{"00", "01"} {
		for _, installed := range []bool{false, true} {
			reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, role)
			var writer *nativeAdminHTTPBulkFixture
			if installed {
				writer = nativeAdminHTTPBulkInstall(t, reads, accounts)
			}
			if get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true)); get.Code != http.StatusOK {
				t.Fatal(get.Code)
			}
			token, _ := session.GetString("NativeAdminUserRead:CSRF")
			form := nativeAdminQQFullBulkForm(token, "", "  <123>%_3  ", "72,71")
			form.Set("bt_DoSearch", "Search")
			form.Set("tb_page", "3")
			form.Set("sort", "RMB")
			form.Set("direction", "asc")
			data.events = nil
			response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, form, true))
			if response.Code != http.StatusOK || !reflect.DeepEqual(data.events, []string{"users", "identities"}) || data.search.Page != 3 || data.search.PageSize != 15 || data.search.QQ != nativeAdminQQExpectedStorage(t, form.Get("TextBox8")) || data.search.Sort != "RMB" || !data.search.Ascending || data.search.Super != (role == "00") || data.search.SiteID != 7 || len(response.Header().Values("Set-Cookie")) != 0 || response.Header().Get("Location") != "" {
				t.Fatal("empty command became write/authorize PRG or lost actual filters", role, installed, response.Code, data.search, data.events)
			}
			if writer != nil && len(writer.calls) != 0 {
				t.Fatal("Search called mutation writer")
			}
		}
	}
}

func TestNativeAdminUserReadGoMissingBlankCannotUseCacheOrQueryFallback(t *testing.T) {
	reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	token, _ := session.GetString("NativeAdminUserRead:CSRF")
	for _, controls := range []url.Values{
		{}, {"tb_page": {"2"}}, {"tb_pagecount": {"200"}},
		{"tb_page": {" "}, "tb_pagecount": {"200"}}, {"tb_page": {"2"}, "tb_pagecount": {" "}},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			form := url.Values{"bt_go": {"Go"}, "TextBox8": {"000123"}}
			for name, value := range controls {
				form[name] = value
			}
			var request *http.Request
			if method == http.MethodPost {
				form.Set("csrf", token)
				form.Set("CommandType", "")
				request = nativeUserReadSingleForm(session, form, true)
			} else {
				request = nativeAdminReadsRequest("/admin/usermanage.html?"+form.Encode(), session, true)
			}
			data.events = nil
			response := nativeAdminSiteTestServe(router, request)
			cache, _ := session.GetString("Cache:PageSize")
			if response.Code != http.StatusBadRequest || len(data.events) != 0 || len(writer.calls) != 0 || cache != "15" {
				t.Fatal("missing/blank Go silently bound or changed cache", method, controls, response.Code, data.events, cache)
			}
		}
	}
	form := url.Values{"csrf": {token}, "CommandType": {""}, "bt_go": {"Go"}, "tb_page": {"2"}, "tb_pagecount": {"200"}, "TextBox8": {"000123"}}
	response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, form, true))
	if response.Code != http.StatusOK || data.search.Page != 2 || data.search.PageSize != 200 || data.search.QQ != "000123" || len(writer.calls) != 0 {
		t.Fatal("valid original Go did not read explicit inputs", response.Code, data.search)
	}
	form.Del("tb_page")
	request := nativeUserReadSingleForm(session, form, true)
	request.URL.RawQuery = "tb_page=2"
	data.events = nil
	if response := nativeAdminSiteTestServe(router, request); response.Code != http.StatusBadRequest || len(data.events) != 0 {
		t.Fatal("POST Go used Query fallback", response.Code)
	}
}

func TestNativeAdminUserReadNewProofClearsOldActionsBeforeGoOrBulk(t *testing.T) {
	reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	proof, _ := session.GetString(nativeAdminLoginProofKey)
	unlock := session.LockRequest()
	for key, value := range map[string]string{nativeAdminUserReadTokenProofKey: "old-proof", "NativeAdminUserRead:CSRF": "old-read", nativeAdminUserBulkLockCSRF: "old-bulk", nativeAdminUserBulkLockReservation: "old-reservation", nativeAdminUserBulkLockFlashKey: "old-flash"} {
		if !session.SetString(key, value) {
			t.Fatal("fixture state")
		}
	}
	unlock()
	data.events = nil
	form := url.Values{"CommandType": {""}, "csrf": {"old-read"}, "bt_go": {"Go"}, "TextBox8": {"000123"}}
	response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, form, true))
	if response.Code != http.StatusForbidden || len(data.events) != 0 || len(writer.calls) != 0 {
		t.Fatal("old CSRF reached Go before expiry", response.Code, data.events)
	}
	if current, _ := session.GetString(nativeAdminLoginProofKey); current != proof || proof == "" {
		t.Fatal("new completed login was cleared")
	}
	if bound, _ := session.GetString(nativeAdminUserReadTokenProofKey); bound != proof {
		t.Fatal("new proof was not bound")
	}
	for _, key := range []string{nativeAdminUserBulkLockCSRF, nativeAdminUserBulkLockReservation, nativeAdminUserBulkLockFlashKey} {
		if value, _ := session.GetString(key); value != "" {
			t.Fatal("old action survived login", key)
		}
	}
	response = nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, nativeAdminQQFullBulkForm("old-bulk", "Lock", "123", "71,72"), true))
	if response.Code != http.StatusForbidden || len(writer.calls) != 0 {
		t.Fatal("old bulk token survived rebinding", response.Code, writer.calls)
	}
}

func TestNativeAdminUserReadSingleEventUsesIndependentCSRFBothDirections(t *testing.T) {
	reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	readToken, _ := session.GetString("NativeAdminUserRead:CSRF")
	bulkToken := nativeAdminHTTPBulkToken(t, session)
	if readToken == "" || readToken == bulkToken {
		t.Fatal("CSRF domains merged")
	}
	for _, test := range []struct {
		form url.Values
		want int
	}{
		{url.Values{"CommandType": {""}, "csrf": {bulkToken}, "bt_DoSearch": {"Search"}}, http.StatusForbidden},
		{url.Values{"CommandType": {""}, "bt_DoSearch": {"Search"}, "bt_go": {"Go"}}, http.StatusBadRequest},
		{url.Values{"CommandType": {""}, "csrf": {readToken}}, http.StatusBadRequest},
		{url.Values{"action": {"authorize"}, "needpassword": {"fixture-only"}, "csrf": {readToken}, "bt_DoSearch": {"Search"}}, http.StatusBadRequest},
	} {
		data.events = nil
		response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, test.form, true))
		if response.Code != test.want || len(data.events) != 0 || len(writer.calls) != 0 || nativeAdminHTTPBulkToken(t, session) != bulkToken {
			t.Fatal("mixed event/CSRF reached private effect", response.Code, test.want)
		}
	}
	form := nativeAdminQQFullBulkForm(readToken, "Lock", "123", "71,72")
	if response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, form, true)); response.Code != http.StatusForbidden || len(writer.calls) != 0 {
		t.Fatal("read token authorized bulk mutation", response.Code)
	}
}

func TestNativeAdminUserReadQQAndEventDoNotRelaxRoleCookieOrScope(t *testing.T) {
	for _, kind := range []string{"role02", "role04", "cookie", "form-scope", "proof"} {
		role := "01"
		if strings.HasPrefix(kind, "role") {
			role = strings.TrimPrefix(kind, "role")
		}
		reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, role)
		writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
		if role == "01" {
			nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
		}
		token, _ := session.GetString("NativeAdminUserRead:CSRF")
		form := nativeAdminQQFullBulkForm(token, "", "000123", "71,72")
		form.Set("bt_DoSearch", "Search")
		if kind == "form-scope" {
			form.Set("Super", "true")
		}
		if kind == "proof" {
			unlock := session.LockRequest()
			nativeAdminClearLoginProof(session)
			unlock()
		}
		data.events = nil
		response := nativeAdminSiteTestServe(router, nativeUserReadSingleForm(session, form, kind != "cookie"))
		want := http.StatusForbidden
		if kind == "cookie" {
			want = http.StatusOK
		}
		if kind == "form-scope" {
			want = http.StatusBadRequest
		}
		if kind == "proof" {
			want = http.StatusFound
		}
		if response.Code != want || len(data.events) != 0 || len(writer.calls) != 0 || len(response.Header().Values("Set-Cookie")) != 0 {
			t.Fatal(kind, response.Code, data.events, writer.calls)
		}
	}
}

func TestNativeAdminUserReadGETV3QueryKeepsCurrentPageAndExplicitGo(t *testing.T) {
	_, router, data, _, session := nativeAdminReadsTestFixture(t, "01")
	for _, button := range []string{"bt_DoSearch", "bt_go"} {
		form := url.Values{button: {button}, "TextBox8": {"000123"}, "tb_page": {"3"}, "tb_pagecount": {"25"}, "sort": {"money"}, "direction": {"asc"}}
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?"+form.Encode(), session, true))
		if response.Code != http.StatusOK || data.search.QQ != "000123" || data.search.Page != 3 || data.search.PageSize != 25 || data.search.Sort != "money" || !data.search.Ascending {
			t.Fatal("actual v3 GET lost current page/QQ", button, response.Code, data.search)
		}
	}
}
