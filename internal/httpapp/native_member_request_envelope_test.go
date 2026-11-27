package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeEnvelopeFixture struct {
	site          auth.SiteInfo
	member        auth.NativeMemberIdentityRecord
	siteReads     []int64
	identityReads []int64
	clock         time.Time
}

func (f *nativeEnvelopeFixture) GetSiteInfo(_ context.Context, site int64, now time.Time) (*auth.SiteInfo, error) {
	f.siteReads = append(f.siteReads, site)
	if site != f.site.UserID || !now.Equal(f.clock) {
		return nil, nil
	}
	return &f.site, nil
}

func (f *nativeEnvelopeFixture) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*auth.NativeMemberIdentityRecord, error) {
	f.identityReads = append(f.identityReads, site)
	if site != f.member.SiteID || user != f.member.UserID {
		return nil, nil
	}
	return &f.member, nil
}

func nativeEnvelopeTestResolver() (NativeMemberRequestResolver, *nativeEnvelopeFixture) {
	f := &nativeEnvelopeFixture{site: auth.SiteInfo{UserID: 1000, SiteID: 1000, SiteName: "Example"},
		member: auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.TextFromString("secret"),
			ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("1111111111111111")},
		clock: time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)}
	return NativeMemberRequestResolver{Sites: f, Identities: auth.NativeMemberIdentityService{Store: f},
		Deployment: &auth.NativeMemberSiteDeployment{}, Now: func() time.Time { return f.clock }}, f
}

func nativeEnvelopeValues(t *testing.T, query, body string) legacy.RequestValues {
	t.Helper()
	v, err := legacy.ParseRequestValues(query, []byte(body), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func nativeEnvelopeToken(t *testing.T, site string) string {
	t.Helper()
	token, err := legacy.EncodeSIDPayload(site + "_8_01001_unused_1111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestNativeEnvelopeFinalSiteBeforeRealIdentityRead(t *testing.T) {
	for _, tc := range []struct {
		name, embedded, query string
		deployment            auth.NativeMemberSiteDeployment
	}{
		{"embedded", "1000", "", auth.NativeMemberSiteDeployment{}},
		{"explicit", "9999", "siteid=1000", auth.NativeMemberSiteDeployment{}},
		{"configured", "9999", "siteid=8888", auth.NativeMemberSiteDeployment{DefaultSiteID: "1000"}},
		{"baoma", "9999", "siteid=8888", auth.NativeMemberSiteDeployment{DefaultSiteID: "7777", BaoMaColorRed: "0"}},
		{"licensed", "9999", "siteid=8888", auth.NativeMemberSiteDeployment{Version: "2", SiteID: "1000"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeEnvelopeTestResolver()
			s.Deployment = &tc.deployment
			r := httptest.NewRequest("GET", "http://example.test/waplogout.html", nil)
			r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, tc.embedded) + "-5-0-0-0-320"})
			got, err := s.Resolve(context.Background(), r, nativeEnvelopeValues(t, tc.query, ""))
			if err != nil || got.Identity.Outcome != auth.NativeMemberIdentityConfirmed || got.Identity.Member == nil ||
				got.SiteSelection.SiteID != 1000 || !slices.Equal(f.siteReads, []int64{1000}) || !slices.Equal(f.identityReads, []int64{1000}) || len(got.SetCookies) != 0 {
				t.Fatalf("wrong final-site identity: %+v %v", got, err)
			}
			if got.ClassID.String() != "0" || got.SIDFields.UserID.String() != "01001" {
				t.Fatalf("original class/user text lost: %+v", got.SIDFields)
			}
			f.site.SiteName = "changed"
			if got.Site.SiteName != "Example" {
				t.Fatal("site snapshot aliases repository buffer")
			}
		})
	}
}

func TestNativeEnvelopeMergedCookiePlanBeforeCommaTruncation(t *testing.T) {
	s, _ := nativeEnvelopeTestResolver()
	token := nativeEnvelopeToken(t, "1000")
	r := httptest.NewRequest("POST", "http://example.test/myfile.html", nil)
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: token + "-5-0-0-0-320"})
	form := url.Values{"siteid": {"1000"}, "sid": {"-5-2-0-0-320,extra"}}.Encode()
	got, err := s.Resolve(context.Background(), r, nativeEnvelopeValues(t, "siteid=9999&sid=invalid", form))
	if err != nil || got.Identity.Member == nil || got.SIDFields.SIDTemp.String() != token+"-5-2-0-0-320" || len(got.SetCookies) != 1 {
		t.Fatalf("incorrect merger/Form priority: %+v %v", got, err)
	}
	cookie, err := http.ParseSetCookie(got.SetCookies[0])
	if err != nil || cookie.Value != token+"-5-2-0-0-320,extra" || cookie.Name != "sidexample" || cookie.Path != "/" || cookie.Domain != "" || cookie.Expires.Year() != 2027 {
		t.Fatalf("not complete merged cookie: %+v %v", cookie, err)
	}
}

func TestNativeEnvelopeAnonymousExpiredAndLockedAreNotAdmission(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cookie  bool
		mutate  func(*nativeEnvelopeFixture)
		outcome auth.NativeMemberIdentityOutcome
	}{
		{"anonymous", false, func(*nativeEnvelopeFixture) {}, auth.NativeMemberIdentityAnonymous},
		{"expired", true, func(f *nativeEnvelopeFixture) { f.member.SIDTimeOut = legacy.Text{} }, auth.NativeMemberIdentityExpired},
		{"locked", true, func(f *nativeEnvelopeFixture) { f.member.LockUser = 1 }, auth.NativeMemberIdentityLocked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeEnvelopeTestResolver()
			tc.mutate(f)
			r := httptest.NewRequest("GET", "http://example.test/waplogout.html", nil)
			if tc.cookie {
				r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
			}
			// A stale Session-cookie alone never provides authentication.
			r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: strings.Repeat("c", 24)})
			got, err := s.Resolve(context.Background(), r, nativeEnvelopeValues(t, "siteid=1000&userid=1001", ""))
			if err != nil || got.Identity.Outcome != tc.outcome || got.Identity.Member != nil || len(got.SetCookies) != 0 {
				t.Fatalf("unconfirmed SID was admitted: %+v %v", got, err)
			}
		})
	}
}

func TestNativeEnvelopeInvalidSiteClassAndBootstrapPermissionsFailBeforeReads(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		mutate      func(*NativeMemberRequestResolver)
	}{
		{"noSite", "", func(*NativeMemberRequestResolver) {}},
		{"signedClass", "siteid=1000&classid=1,2", func(*NativeMemberRequestResolver) {}},
		{"negativeClass", "siteid=1000&classid=-1", func(*NativeMemberRequestResolver) {}},
		{"unknownDeployment", "siteid=1000", func(s *NativeMemberRequestResolver) { s.Deployment = nil }},
		{"postedManager", "siteid=1000", func(s *NativeMemberRequestResolver) { s.BootstrapFilter.Manager04 = true }},
		{"earlySiteFilter", "siteid=1000", func(s *NativeMemberRequestResolver) { s.BootstrapFilter.HasSite = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, f := nativeEnvelopeTestResolver()
			tc.mutate(&s)
			r := httptest.NewRequest("GET", "http://example.test/waplogout.html", nil)
			_, err := s.Resolve(context.Background(), r, nativeEnvelopeValues(t, tc.query, ""))
			if err == nil || len(f.siteReads)+len(f.identityReads) != 0 {
				t.Fatalf("invalid scope reached DAL: %v %v %v", f.siteReads, f.identityReads, err)
			}
		})
	}
}
