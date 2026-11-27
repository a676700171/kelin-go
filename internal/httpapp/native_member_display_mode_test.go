package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

const nativePublicDisplayTestQuery = "display_ver=4&display_cs=0&display_lang=0&display_myua=0&display_width=320"

func TestNativePublicDisplayResolverUsesOriginalCookieAndRealIdentityRead(t *testing.T) {
	for _, member := range []bool{false, true} {
		t.Run(fmt.Sprint(member), func(t *testing.T) {
			resolver, store := nativeEnvelopeTestResolver()
			r := httptest.NewRequest(http.MethodGet, "http://localhost:8080/wapindex.html", nil)
			token := nativeEnvelopeToken(t, "1000")
			if member {
				r.AddCookie(&http.Cookie{Name: "sidlocalhost", Value: token + "-5-7-1-0-800"})
			}
			page, err := resolver.Resolve(context.Background(), r, nativeEnvelopeValues(t, "siteid=1000&classid=0&"+nativePublicDisplayTestQuery, ""))
			if err != nil || page.SIDFields.Ver.String() != "4" || page.SIDFields.Width.String() != "320" || len(page.SetCookies) != 1 || len(store.siteReads) != 1 {
				t.Fatal("display URL did not execute the existing resolver/merge", page, err)
			}
			cookie, err := http.ParseSetCookie(page.SetCookies[0])
			if err != nil || cookie.Name != "sidlocalhost" || cookie.Value != page.SIDFields.SIDTemp.String() || cookie.Expires.Year() != 2027 {
				t.Fatal("existing host cookie write protocol changed", cookie, err)
			}
			if member && (page.Identity.Outcome != auth.NativeMemberIdentityConfirmed || page.Identity.Member == nil || len(store.identityReads) != 1 || page.SIDFields.SID1.String() != token) {
				t.Fatal("public preferences bypassed/dropped verified Cookie identity", page)
			}
			if !member && (page.Identity.Outcome != auth.NativeMemberIdentityAnonymous || page.Identity.Member != nil || len(store.identityReads) != 0 || len(page.SIDFields.SID1) != 0) {
				t.Fatal("public display request invented a member", page)
			}
		})
	}
}

func TestNativePublicDisplaySourceKeepsSelectedNumericSiteText(t *testing.T) {
	target, err := NativePublicDisplayModeURL("/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320", "01000")
	u, parseErr := url.Parse(target)
	if err != nil || parseErr != nil || u.Query().Get("siteid") != "01000" || u.Query().Has("sid") {
		t.Fatal("public display producer added canonical-text site admission", target, err, parseErr)
	}
}

func nativePublicDisplayTestValues(t *testing.T, query, form string) legacy.RequestValues {
	t.Helper()
	values, err := legacy.ParseRequestValues(query, []byte(form), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func nativePublicDisplayTestToken(t *testing.T) legacy.Text {
	t.Helper()
	token, err := legacy.EncodeSIDPayload("1000_8_01001_unused_1111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	return legacy.TextFromString(token)
}

func nativePublicDisplayTestRead(t *testing.T, merged legacy.Text) auth.SIDReadState {
	t.Helper()
	fields := auth.SIDReadState{SIDTemp: merged, SiteID: legacy.TextFromString("0"), SID1: legacy.Text{},
		Ver: legacy.Text{}, CS: legacy.TextFromString("0"), Lang: legacy.Text{}, MyUA: legacy.TextFromString("0"), Width: legacy.Text{},
		FID: legacy.Text{}, UserID: legacy.TextFromString("0"), SessionID: legacy.Text{}}
	if err := auth.ReadNativeMemberSIDFields(&fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestNativePublicDisplayOriginalStreamlinedLinkIsSIDFreeAndUsesExistingFooterDTO(t *testing.T) {
	actual := "/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320"
	target, err := NativePublicDisplayModeURL(actual, "1000")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil || u.Path != frontend.HomepagePath {
		t.Fatal("display switch did not become a native homepage URL", target, err)
	}
	query := u.Query()
	want := url.Values{"siteid": {"1000"}, "classid": {"0"}, "display_ver": {"4"}, "display_cs": {"0"}, "display_lang": {"0"}, "display_myua": {"0"}, "display_width": {"320"}}
	if !reflect.DeepEqual(query, want) || strings.Contains(target, ".aspx") || query.Has("sid") {
		t.Fatal("original mode4/width320 changed or public identity leaked", target)
	}
	footer := &frontend.NativeFooterPresentation{PartnerTitle: "Partners", PartnerTools: []frontend.NativePublicDisplayLink{{Label: "\u7701\u6d41\u7248", URL: target}}}
	if err := frontend.ValidateNativeFooterPresentation(footer, "1000"); err != nil {
		t.Fatal("display link requires an incompatible frontend DTO or weakens the public link gate", err)
	}
}

func TestNativePublicDisplaySourceRejectsMemberTokensPartialAndUnknownModes(t *testing.T) {
	token := nativePublicDisplayTestToken(t).String()
	for _, value := range []string{token + "-4-0-0-0-320", "", "-4", "-4-0-0-0", "-4-0-0-0-320-extra", "-4-0-0-0-320,other", "-6-0-0-0-320", "-4-0-3-0-320", "-4--1-0-0-320", "-4-00-0-0-320", "-4-0-0-0-+320", "-4-0-0-0-9223372036854775808", "-4-0-0-9223372036854775808-320"} {
		t.Run(value, func(t *testing.T) {
			actual := "/wapindex.aspx?" + url.Values{"siteid": {"1000"}, "classid": {"0"}, "sid": {value}}.Encode()
			target, err := NativePublicDisplayModeURL(actual, "1000")
			if target != "" || !errors.Is(err, ErrNativePublicDisplayMode) {
				t.Fatal("unproved/identity-bearing display switch became public", target, err)
			}
		})
	}
}

func TestNativePublicDisplaySourceRejectsAmbiguousScopePrivateAndNonlocalURLs(t *testing.T) {
	for _, actual := range []string{
		"https://elsewhere.test/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320",
		"//elsewhere.test/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320",
		"/unknown.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320",
		"/wapindex.aspx?siteid=1001&classid=0&sid=-4-0-0-0-320",
		"/wapindex.aspx?siteid=1000&siteid=1000&classid=0&sid=-4-0-0-0-320",
		"/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320&SID=-4-0-0-0-320",
		"/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320&password=x",
		"/wapindex.aspx?siteid=1000&classid=-1&sid=-4-0-0-0-320",
		"/wapindex.aspx?siteid=1000&classid=0&sid=-4-0-0-0-320#private",
	} {
		t.Run(actual, func(t *testing.T) {
			target, err := NativePublicDisplayModeURL(actual, "1000")
			if target != "" || !errors.Is(err, ErrNativePublicDisplayMode) {
				t.Fatal("ambiguous source escaped strict public display mapping", target, err)
			}
		})
	}
}

func TestNativePublicDisplayMergePreservesCookieIdentityAndOnlyChangesPreferences(t *testing.T) {
	x := legacy.TextFromString
	token := nativePublicDisplayTestToken(t)
	for _, cookie := range []legacy.Text{token, x(token.String() + "-5-7-1-9-800")} {
		t.Run(cookie.String(), func(t *testing.T) {
			values := nativePublicDisplayTestValues(t, "siteid=1000&userid=9999&managerlvl=00&"+nativePublicDisplayTestQuery, "")
			merge, err := nativePublicDisplayMerge(values, x(""), cookie)
			if err != nil || merge.SID.String() != token.String()+"-4-0-0-0-320" || !merge.WriteCookie || merge.CookieValue.String() != merge.SID.String() {
				t.Fatal("display request replaced Cookie SID1 or bypassed the original cookie merge plan", merge, err)
			}
			fields := nativePublicDisplayTestRead(t, merge.SID)
			if fields.SID1.String() != token.String() || fields.SiteID.String() != "1000" || fields.UserID.String() != "01001" || fields.SessionID.String() != "1111111111111111" ||
				fields.Ver.String() != "4" || fields.CS.String() != "0" || fields.Lang.String() != "0" || fields.MyUA.String() != "0" || fields.Width.String() != "320" {
				t.Fatal("public preferences supplied/replaced site/user/digest authority", fields)
			}
			original, originalErr := auth.MergeNativeMemberSID(x("-4-0-0-0-320"), cookie)
			if originalErr != nil || !reflect.DeepEqual(merge, original) {
				t.Fatal("public mapping changed original guest suffix/Cookie write behavior", merge, original, originalErr)
			}
		})
	}
}

type nativePublicDisplayTestIdentityStore struct {
	record *auth.NativeMemberIdentityRecord
	calls  [][2]int64
}

func (s *nativePublicDisplayTestIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	s.calls = append(s.calls, [2]int64{site, user})
	return s.record, nil
}

func TestNativePublicDisplayStillUsesRealIdentityVerifierAndNeverUnlocksExpiredMembers(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		outcome auth.NativeMemberIdentityOutcome
	}{
		{"confirmed", auth.NativeMemberIdentityConfirmed},
		{"locked", auth.NativeMemberIdentityLocked},
		{"expired", auth.NativeMemberIdentityExpired},
		{"missing", auth.NativeMemberIdentityMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &nativePublicDisplayTestIdentityStore{record: &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: x("real account secret"), ManagerLevel: x("02"), SIDTimeOut: x("1111111111111111")}}
			switch tc.name {
			case "locked":
				store.record.LockUser = 1
			case "expired":
				store.record.SIDTimeOut = x("changed real digest")
			case "missing":
				store.record = nil
			}
			merge, err := nativePublicDisplayMerge(nativePublicDisplayTestValues(t, nativePublicDisplayTestQuery+"&userid=9999&managerlvl=00", ""), x(""), nativePublicDisplayTestToken(t))
			if err != nil {
				t.Fatal(err)
			}
			fields := nativePublicDisplayTestRead(t, merge.SID)
			identity, err := (auth.NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, fields.SID1)
			if err != nil || identity.Outcome != tc.outcome || !reflect.DeepEqual(store.calls, [][2]int64{{1000, 1001}}) || (identity.Member != nil) != (tc.name == "confirmed") {
				t.Fatal("display-only mapping bypassed original account/lock/digest verifier", identity, store.calls, err)
			}
		})
	}
	store := &nativePublicDisplayTestIdentityStore{}
	merge, err := nativePublicDisplayMerge(nativePublicDisplayTestValues(t, nativePublicDisplayTestQuery, ""), x(""), nil)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: store}).Verify(context.Background(), 1000, nativePublicDisplayTestRead(t, merge.SID).SID1)
	if err != nil || identity.Outcome != auth.NativeMemberIdentityAnonymous || identity.Member != nil || len(store.calls) != 0 {
		t.Fatal("anonymous public preferences caused a real identity read/admission", identity, store.calls, err)
	}
}

func TestNativePublicDisplayAnonymousAndGuestCookieRemainWithoutIdentity(t *testing.T) {
	x := legacy.TextFromString
	for _, cookie := range []legacy.Text{nil, x(""), x("-2-1-1-0-800")} {
		t.Run(cookie.String(), func(t *testing.T) {
			merge, err := nativePublicDisplayMerge(nativePublicDisplayTestValues(t, nativePublicDisplayTestQuery, ""), x(""), cookie)
			if err != nil || merge.SID.String() != "-4-0-0-0-320" || !merge.WriteCookie || merge.CookieValue.String() != "-4-0-0-0-320" {
				t.Fatal("guest preference merge changed the original guest behavior", merge, err)
			}
			fields := nativePublicDisplayTestRead(t, merge.SID)
			if len(fields.SID1)+len(fields.FID)+len(fields.SessionID) != 0 || fields.UserID.String() != "0" || fields.SiteID.String() != "0" || fields.Ver.String() != "4" || fields.Width.String() != "320" {
				t.Fatal("display parameters invented identity in an anonymous request", fields)
			}
		})
	}
}

func TestNativePublicDisplayMergeConflictingExplicitSIDNeverChoosesAnIdentity(t *testing.T) {
	x := legacy.TextFromString
	token := nativePublicDisplayTestToken(t)
	for _, tc := range []struct{ name, query, form, requested string }{
		{"nonempty filtered SID", nativePublicDisplayTestQuery, "", token.String()},
		{"empty Query SID still conflicts", nativePublicDisplayTestQuery + "&sid=", "", ""},
		{"Query identity", nativePublicDisplayTestQuery + "&sid=" + url.QueryEscape(token.String()), "", token.String()},
		{"Form guest SID", nativePublicDisplayTestQuery, "sid=-5-0-0-0-320", "-5-0-0-0-320"},
		{"empty Form SID still conflicts", nativePublicDisplayTestQuery, "sid=", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			merge, err := nativePublicDisplayMerge(nativePublicDisplayTestValues(t, tc.query, tc.form), x(tc.requested), token)
			if !errors.Is(err, ErrNativePublicDisplayMode) || !reflect.DeepEqual(merge, auth.NativeMemberSIDMerge{}) {
				t.Fatal("ambiguous SID/public mode combination picked an identity", merge, err)
			}
		})
	}
}

func TestNativePublicDisplayMergeUnknownDuplicatePartialAndIdentityParamsFail(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ name, query, form string }{
		{"duplicate", nativePublicDisplayTestQuery + "&display_ver=4", ""},
		{"case alias", nativePublicDisplayTestQuery + "&Display_ver=4", ""},
		{"partial", "display_ver=4", ""},
		{"unknown", nativePublicDisplayTestQuery + "&display_other=0", ""},
		{"SID1 injection", nativePublicDisplayTestQuery + "&display_sid1=encoded", ""},
		{"user injection", nativePublicDisplayTestQuery + "&display_userid=1001", ""},
		{"site injection", nativePublicDisplayTestQuery + "&display_siteid=1001", ""},
		{"password injection", nativePublicDisplayTestQuery + "&display_password=x", ""},
		{"form override", nativePublicDisplayTestQuery, "display_ver=5"},
		{"form complete", "", nativePublicDisplayTestQuery},
		{"overflow", strings.Replace(nativePublicDisplayTestQuery, "display_width=320", "display_width=9223372036854775808", 1), ""},
		{"comma preference", strings.Replace(nativePublicDisplayTestQuery, "display_width=320", "display_width=320,800", 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			merge, err := nativePublicDisplayMerge(nativePublicDisplayTestValues(t, tc.query, tc.form), x(""), x("old-5-0-0-0-320"))
			if !errors.Is(err, ErrNativePublicDisplayMode) || !reflect.DeepEqual(merge, auth.NativeMemberSIDMerge{}) {
				t.Fatal("invalid display input produced a token or partial cookie plan", merge, err)
			}
		})
	}
}

func TestNativePublicDisplayAbsentKeepsOriginalExplicitSIDAndCookieRules(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ requested, cookie string }{
		{"", "old-5-0-1-0-320"}, {"-4", "old-5-0-1-0-320"}, {"new", "old-5-0-1-0-320"}, {"new,tail", "old-5-0-1-0-320"},
	} {
		t.Run(tc.requested, func(t *testing.T) {
			values := nativePublicDisplayTestValues(t, "siteid=1000&sid="+url.QueryEscape(tc.requested), "")
			got, err := nativePublicDisplayMerge(values, x(tc.requested), x(tc.cookie))
			original, originalErr := auth.MergeNativeMemberSID(x(tc.requested), x(tc.cookie))
			if err != nil || originalErr != nil || !reflect.DeepEqual(got, original) {
				t.Fatal("mode-absent request altered the original SID/cookie/comma semantics", got, original, err, originalErr)
			}
		})
	}
}
