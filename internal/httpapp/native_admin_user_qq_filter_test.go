package httpapp

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This carries the final frontend v3 single-form fields. It is not a new
// production writer or a claim that detached HTTP fixtures have run on 8080.
func nativeAdminQQFullBulkForm(token, command, qq, selection string) url.Values {
	form := url.Values{"CommandType": {command}, "hidHangBiaoShis": {selection}, "csrf": {token},
		"tb_page": {"1"}, "tb_pagecount": {"15"}, "sort": {"userid"}, "direction": {"desc"},
		"chkSelect": {"71", "72"}, "chkAll": {"on"}}
	for _, name := range []string{"DropDownList1", "DropDownList2", "DropDownList3", "TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7"} {
		form.Set(name, "")
	}
	form.Set("TextBox8", qq)
	return form
}

func nativeAdminQQExpectedStorage(t *testing.T, raw string) string {
	t.Helper()
	value, err := (legacy.InputFilter{}).Admin(legacy.TextFromString(raw).Trim())
	if err != nil {
		t.Fatal(err)
	}
	return value.String()
}

func TestNativeAdminQQBulkFullFormAcceptsEmptyAndRawQQOnce(t *testing.T) {
	for _, qq := range []string{"", "000123", "12%_3", "  <123>&+=?\u4e2d\u6587  "} {
		form := nativeAdminQQFullBulkForm("token", "Lock", qq, "71,72")
		parsed, err := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
		if err != nil {
			t.Fatal(err)
		}
		intent, err := nativeAdminUserBulkLockInput(parsed)
		if err != nil || intent.Command != "lock" || intent.Selection != "71,72" || parsed.Form.Get("TextBox8").String() != qq {
			t.Fatal(intent, err)
		}
	}
}

func TestNativeAdminQQBulkDuplicateAndQueryStillRejectBeforeEffect(t *testing.T) {
	for _, kind := range []string{"duplicate", "case-duplicate", "query", "authority"} {
		reads, router, _, accounts, session := nativeAdminReadsTestFixture(t, "01")
		writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
		nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
		token := nativeAdminHTTPBulkToken(t, session)
		form := nativeAdminQQFullBulkForm(token, "Lock", "123", "71,72")
		path := "/admin/usermanage.html"
		switch kind {
		case "duplicate":
			form["TextBox8"] = []string{"123", "456"}
		case "case-duplicate":
			form.Set("textbox8", "456")
		case "query":
			path += "?TextBox8=123"
		case "authority":
			form.Set("Super", "true")
		}
		r := nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), form)
		r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
		response := nativeAdminSiteTestServe(router, r)
		if response.Code != http.StatusBadRequest || len(writer.calls) != 0 || nativeAdminHTTPBulkToken(t, session) != token {
			t.Fatal(kind, response.Code, writer.calls)
		}
	}
}

func TestNativeAdminQQBulkPRGPreservesQQAndReadsItAfterLockUnlock(t *testing.T) {
	for _, command := range []string{"Lock", "UnLock"} {
		for _, qq := range []string{"", "000123", "12%_3", "  <123>&+=?\u4e2d\u6587  "} {
			reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
			writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
			get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
			if get.Code != http.StatusOK {
				t.Fatal(get.Code)
			}
			token := nativeAdminHTTPBulkToken(t, session)
			form := nativeAdminQQFullBulkForm(token, command, qq, "71,72")
			r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), form)
			r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
			post := nativeAdminSiteTestServe(router, r)
			location, err := url.Parse(post.Header().Get("Location"))
			if err != nil || post.Code != http.StatusSeeOther || location.Path != "/admin/usermanage.html" ||
				!location.Query().Has("TextBox8") || location.Query().Get("TextBox8") != qq ||
				!reflect.DeepEqual(writer.calls, []int64{71, 72}) || len(post.Header().Values("Set-Cookie")) != 0 {
				t.Fatal(command, qq, post.Code, post.Header(), writer.calls, err)
			}
			for _, forbidden := range []string{"csrf", "CommandType", "hidHangBiaoShis", "chkSelect", "Super", "userid", "siteid", "needpassword"} {
				if location.Query().Has(forbidden) {
					t.Fatal("mutation/authority field leaked to PRG", forbidden, location)
				}
			}
			get = nativeAdminSiteTestServe(router, nativeAdminReadsRequest(location.RequestURI(), session, true))
			if get.Code != http.StatusOK || data.search.QQ != nativeAdminQQExpectedStorage(t, qq) || data.search.Super || data.search.SiteID != 7 ||
				data.search.PageSize != 15 || nativeAdminHTTPBulkToken(t, session) == token {
				t.Fatal(command, qq, get.Code, data.search)
			}
			replay := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), form)
			replay.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
			if response := nativeAdminSiteTestServe(router, replay); response.Code != http.StatusForbidden || len(writer.calls) != 2 {
				t.Fatal("QQ carry enabled a write replay", response.Code, writer.calls)
			}
		}
	}
}

func TestNativeAdminQQBulkPartialPRGDoesNotDiscardQQOrUpgradeOutcome(t *testing.T) {
	reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
	writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
	writer.unknownIndex = 1
	nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
	form := nativeAdminQQFullBulkForm(nativeAdminHTTPBulkToken(t, session), "Lock", "12%_3", "71,72,73")
	r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), form)
	r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
	post := nativeAdminSiteTestServe(router, r)
	location, err := url.Parse(post.Header().Get("Location"))
	if err != nil || post.Code != http.StatusSeeOther || location.Query().Get("TextBox8") != "12%_3" || !reflect.DeepEqual(writer.calls, []int64{71, 72}) {
		t.Fatal(post.Code, writer.calls, err)
	}
	get := nativeAdminSiteTestServe(router, nativeAdminReadsRequest(location.RequestURI(), session, true))
	if get.Code != http.StatusServiceUnavailable || data.search.QQ != "12%_3" {
		t.Fatal("partial PRG lost filter or became success", get.Code, data.search)
	}
}

func TestNativeAdminQQGETSearchUsesTrustedScopeAndStorageFilter(t *testing.T) {
	for _, role := range []string{"00", "01"} {
		_, router, data, _, session := nativeAdminReadsTestFixture(t, role)
		raw := "  <123>%_3  "
		query := url.Values{"TextBox8": {raw}, "tb_page": {"1"}, "tb_pagecount": {"15"}, "sort": {"userid"}, "direction": {"desc"}, "Super": {"true"}, "siteid": {"999"}}
		response := nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html?"+query.Encode(), session, true))
		if response.Code != http.StatusOK || data.search.QQ != nativeAdminQQExpectedStorage(t, raw) || data.search.Super != (role == "00") || data.search.SiteID != 7 ||
			!strings.Contains(response.Body.String(), `name="TextBox8"`) {
			t.Fatal(role, response.Code, data.search)
		}
	}
}

func TestNativeAdminQQDoesNotRelaxCompletedProofOrPasswordCookie(t *testing.T) {
	for _, kind := range []string{"proof", "cookie", "csrf"} {
		reads, router, data, accounts, session := nativeAdminReadsTestFixture(t, "01")
		writer := nativeAdminHTTPBulkInstall(t, reads, accounts)
		nativeAdminSiteTestServe(router, nativeAdminReadsRequest("/admin/usermanage.html", session, true))
		token := nativeAdminHTTPBulkToken(t, session)
		if kind == "proof" {
			unlock := session.LockRequest()
			nativeAdminClearLoginProof(session)
			unlock()
		}
		if kind == "csrf" {
			token = "wrong-token"
		}
		form := nativeAdminQQFullBulkForm(token, "Lock", "123", "71")
		r := nativeAdminSiteTestRequest(http.MethodPost, "/admin/usermanage.html", session.ID(), form)
		if kind != "cookie" {
			r.AddCookie(&http.Cookie{Name: "GET7", Value: legacy.MD5(legacy.MD5(legacy.MD5("716")))})
		}
		beforeReads := len(data.events)
		response := nativeAdminSiteTestServe(router, r)
		if len(writer.calls) != 0 || len(data.events) != beforeReads ||
			kind == "proof" && response.Code != http.StatusFound || kind == "csrf" && response.Code != http.StatusForbidden {
			t.Fatal(kind, response.Code, writer.calls, data.events)
		}
		if kind == "cookie" {
			flash := nativeAdminHTTPBulkFlash(t, session)
			if response.Code != http.StatusSeeOther || flash.Status != http.StatusForbidden || flash.Result.Complete {
				t.Fatal(response.Code, flash)
			}
		}
	}
	values, _ := legacy.ParseRequestValues("", []byte("CommandType=Lock&hidHangBiaoShis=71&csrf=x&TextBox8=123&TextBox8=456"), "utf-8")
	if _, err := nativeAdminUserBulkLockInput(values); !errors.Is(err, auth.ErrNativeAdminUserBulkLockInput) {
		t.Fatal("QQ duplicated input no longer rejected", err)
	}
}
