package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func TestNativeAdminForumWebContentReturnURLEmptyAliasesNotManufactured(t *testing.T) {
	controls := NativeAdminForumWebContentControls{SiteID: "777", ClassID: "888", Keyword: "editable", Page: 4, PageSize: 15}
	for _, global := range []bool{true, false} {
		before := controls
		got, err := nativeAdminForumWebContentReturnURL(global, controls)
		want := "/bbs/userlist.html"
		if global {
			want = "/bbs/admin_userlist.html"
		}
		if err != nil || got != want || controls != before {
			t.Fatal("empty alias manufactured from controls or query", got, err)
		}
	}
}

func TestNativeAdminForumWebContentReturnURLExactRawAliasRoundTrip(t *testing.T) {
	for _, global := range []bool{true, false} {
		for _, rawClass := range []string{"", "0007", " 0007 ", "\t0007\t", "*07", "value &+=/?#%'\"", "/foreign/path?x=1"} {
			for _, rawSite := range []string{"", "001000", " 001000 ", "value &+=/?"} {
				if !global && rawSite != "" {
					continue
				}
				controls := NativeAdminForumWebContentControls{RequestClassID: rawClass, RequestSiteID: rawSite, ClassID: "777", SiteID: "888", Page: 3, OrderField: "book_re", OrderType: 1}
				before := controls
				got, err := nativeAdminForumWebContentReturnURL(global, controls)
				if err != nil || controls != before {
					t.Fatal("qualified alias normalized or mutated", got, err)
				}
				u, err := url.Parse(got)
				if err != nil {
					t.Fatal(err)
				}
				wantPath := "/bbs/userlist.html"
				if global {
					wantPath = "/bbs/admin_userlist.html"
				}
				want := url.Values{}
				if rawClass != "" {
					want.Set("classid", rawClass)
				}
				if global && rawSite != "" {
					want.Set("tositeid", rawSite)
				}
				if u.Scheme != "" || u.Host != "" || u.Path != wantPath || u.Fragment != "" || u.ForceQuery || !reflect.DeepEqual(u.Query(), want) || u.RawQuery != want.Encode() {
					t.Fatal("route or original alias-only protocol changed", got, want)
				}
			}
		}
	}
}

func TestNativeAdminForumWebContentReturnURLRejectsScopedOrMalformedAlias(t *testing.T) {
	for _, raw := range []string{"1000", " ", "\t", "bad\x00text", string([]byte{0xff})} {
		if got, err := nativeAdminForumWebContentReturnURL(false, NativeAdminForumWebContentControls{RequestSiteID: raw}); !errors.Is(err, ErrNativeAdminForumWebContentDisplay) || got != "" {
			t.Fatal("scoped frame admitted global request alias", got, err)
		}
	}
	for _, global := range []bool{true, false} {
		for _, raw := range []string{"bad\x00text", string([]byte{0xff})} {
			if got, err := nativeAdminForumWebContentReturnURL(global, NativeAdminForumWebContentControls{RequestClassID: raw}); !errors.Is(err, ErrNativeAdminForumWebContentDisplay) || got != "" {
				t.Fatal("malformed request class wrote fallback URL", got, err)
			}
			if got, err := nativeAdminForumWebContentReturnURL(global, NativeAdminForumWebContentControls{RequestSiteID: raw}); !errors.Is(err, ErrNativeAdminForumWebContentDisplay) || got != "" {
				t.Fatal("malformed request site wrote fallback URL", got, err)
			}
		}
	}
}

func TestNativeAdminForumWebContentReturnURLMatchesOriginalDisplayAction(t *testing.T) {
	for _, global := range []bool{true, false} {
		for _, rawClass := range []string{"", "0042", " 0042 ", "value &+=/?"} {
			p := webContentDisplayFixture(global)
			p.Controls.RequestClassID = rawClass
			p.Controls.ClassID, p.Controls.SiteID = "777", "888"
			if global {
				p.Controls.RequestSiteID = " 001000 &+=/? "
			}
			before := webContentDisplayClone(p)
			want, err := nativeAdminForumWebContentReturnURL(global, p.Controls)
			if err != nil {
				t.Fatal(err)
			}
			view, err := nativeAdminForumWebContentDisplayViewOf(p, webContentDisplayRoutes())
			if err != nil || view.Action != want || !reflect.DeepEqual(p, before) {
				t.Fatal("display and command-return field protocols diverged", view.Action, want, err)
			}
			body := webContentDisplayRender(t, p)
			if action := webContentDisplayAttr(webContentDisplayByID(t, body, "form1"), "action"); action != want {
				t.Fatal("rendered action does not use qualified return protocol", action, want)
			}
		}
	}
}

func TestNativeAdminForumWebDeleteReturnUsesParsedAliasesNotRawQuery(t *testing.T) {
	for _, global := range []bool{true, false} {
		role := "04"
		if global {
			role = "00"
		}
		for _, applyErr := range []error{nil, errors.New("actual partial failure & detail")} {
			a, _, session, _ := webDeleteHTTPTestAuthority(t, role, global)
			controls := NativeAdminForumWebContentControls{RequestClassID: " 0042 ", ClassID: "777", SiteID: "888"}
			path := NativeAdminScopedForumWebContentPath
			if global {
				path = NativeAdminGlobalForumWebContentPath
				controls.RequestSiteID = "001000"
			}
			want, err := nativeAdminForumWebContentReturnURL(global, controls)
			if err != nil {
				t.Fatal(err)
			}
			request := nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), nil)
			request.URL.RawQuery = "classid=999&tositeid=999&extra=untrusted"
			cookies := a.page.htmlResponse("")
			cookies.Header.Add("Set-Cookie", "fixture=preserved")
			result := auth.NativeAdminForumWebDeleteResult{Version: 1, Global: global, Complete: applyErr == nil, FailedIndex: -1}
			response, err := nativeAdminForumWebDeleteRedirect(request, a.page, a.base, cookies, a.request, result, applyErr, controls)
			if err != nil || response.Status != http.StatusSeeOther || response.Header.Get("Location") != want {
				t.Fatal("Del lost cleaned aliases or retained arbitrary raw query", response, want, err)
			}
			if !strings.Contains(strings.Join(response.Header.Values("Set-Cookie"), "\n"), "fixture=preserved") {
				t.Fatal("return navigation dropped original cookie propagation")
			}
			prefix := nativeAdminForumWebContentPrefix(global)
			raw, _ := session.GetString(prefix + "Flash")
			var flash struct {
				Message      string
				DeleteResult auth.NativeAdminForumWebDeleteResult
			}
			if err := json.Unmarshal([]byte(raw), &flash); err != nil || !reflect.DeepEqual(flash.DeleteResult, result) {
				t.Fatal("navigation changed result receipt", flash, err)
			}
			wantMessage := ""
			if applyErr != nil {
				wantMessage = applyErr.Error()
			}
			if flash.Message != wantMessage {
				t.Fatal("navigation invented or changed original error/success text", flash.Message)
			}
			if token, _ := session.GetString(prefix + "CommandCSRF"); token != "" {
				t.Fatal("navigation stopped token rotation")
			}
		}
	}
}

func TestNativeAdminForumWebDeleteInvalidReturnAliasDoesNotMutateFlashOrToken(t *testing.T) {
	a, _, session, _ := webDeleteHTTPTestAuthority(t, "04", false)
	prefix := nativeAdminForumWebContentPrefix(false)
	beforeFlash, _ := session.GetString(prefix + "Flash")
	beforeToken, _ := session.GetString(prefix + "CommandCSRF")
	request := nativeAdminSiteTestRequest(http.MethodPost, NativeAdminScopedForumWebContentPath, session.ID(), nil)
	if response, err := nativeAdminForumWebDeleteRedirect(request, a.page, a.base, a.page.htmlResponse(""), a.request, auth.NativeAdminForumWebDeleteResult{}, nil, NativeAdminForumWebContentControls{RequestSiteID: "7"}); !errors.Is(err, ErrNativeAdminForumWebContentDisplay) || response.Status != 0 || response.Header != nil {
		t.Fatal("invalid scoped navigation emitted response", response, err)
	}
	if afterFlash, _ := session.GetString(prefix + "Flash"); afterFlash != beforeFlash {
		t.Fatal("invalid navigation mutated flash")
	}
	if afterToken, _ := session.GetString(prefix + "CommandCSRF"); afterToken != beforeToken {
		t.Fatal("invalid navigation mutated command token")
	}
}

func TestNativeAdminForumWebScopedCommandReturnPreservesAliasAndOrderedWrite(t *testing.T) {
	s, store, session, _ := nativeAdminForumWebContentFixtureService(t, "04")
	path := NativeAdminScopedForumWebContentPath + "?classid=0042"
	if _, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodGet, path, session.ID(), nil)); err != nil {
		t.Fatal(err)
	}
	writer := &nativeAdminForumWebContentCommandFixture{store: store}
	s.scopedCommands = writer
	prefix := nativeAdminForumWebContentPrefix(false)
	token, _ := session.GetString(prefix + "CommandCSRF")
	store.events = nil
	response, err := s.Handle(context.Background(), nativeAdminSiteTestRequest(http.MethodPost, path, session.ID(), url.Values{"CommandType": {"Top"}, "hidHangBiaoShis": {"71,71"}, "csrf": {token}}))
	if err != nil || response.Status != http.StatusSeeOther || response.Header.Get("Location") != path || !reflect.DeepEqual(store.events, []string{"write", "feature", "list"}) || len(writer.inputs) != 1 || writer.inputs[0].Selection != "71,71" || writer.inputs[0].Value != 1 || len(writer.admissions) != 3 || writer.admissions[0].Role != "04" || writer.admissions[1].Index != 0 || writer.admissions[2].Index != 1 {
		t.Fatal("alias return changed original ordered command/refresh", response, err, store.events, writer)
	}
	if tokenNow, _ := session.GetString(prefix + "CommandCSRF"); tokenNow != "" {
		t.Fatal("scoped return stopped command token rotation")
	}
}
