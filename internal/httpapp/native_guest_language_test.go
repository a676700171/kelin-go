package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/guestprefs"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeGuestLanguageCSSFixture struct {
	calls int
	site  string
	css   string
}

func (f *nativeGuestLanguageCSSFixture) GetWAPWebCSS(_ context.Context, site, css legacy.Text) (legacy.Text, error) {
	f.calls++
	f.site, f.css = site.String(), css.String()
	return legacy.TextFromString("<style>body{color:red}</style>"), nil
}

type nativeGuestLanguageWAPStyleFixture struct{}

func (nativeGuestLanguageWAPStyleFixture) GetNativeWAPStylePresentation(_ context.Context, site, css legacy.Text) (*repository.NativeWAPStylePresentation, error) {
	return &repository.NativeWAPStylePresentation{Found: true, ID: 12, SiteID: 1000, Style: legacy.TextFromString("<style>body{color:blue}</style>")}, nil
}

func nativeGuestLanguageServiceFixture(t *testing.T) (NativeGuestLanguageService, NativeMemberPages, *nativePageFixture, *ASPNETSessionStore) {
	t.Helper()
	pages, source, sessions, _ := nativePageTestSource(t)
	css := &nativeGuestLanguageCSSFixture{}
	service, err := NewNativeGuestLanguageService(pages, sessions, css)
	if err != nil {
		t.Fatal(err)
	}
	return service, pages, source, sessions
}

func TestNativeGuestLanguageDoubleDecodesOriginalBackURLAndBuildsThreeChoices(t *testing.T) {
	service, _, _, _ := nativeGuestLanguageServiceFixture(t)
	back := "/bbs/book_list.html?siteid=1000&page=02&key=a+b"
	query := "&backurl=" + url.QueryEscape(url.QueryEscape(back))
	r, _ := nativePageRequest(t, frontend.GuestLanguagePath, false, query)
	result, err := service.LoadGuestLanguagePage(context.Background(), r)
	if err != nil || result.Status != 200 || result.View.Outcome != frontend.GuestLanguageReady || len(result.View.Choices) != 3 {
		t.Fatalf("language page: %+v %v", result, err)
	}
	for i, code := range []string{"0", "1", "2"} {
		choice := result.View.Choices[i]
		u, parseErr := url.Parse(choice.URL)
		if parseErr != nil || u.Path != "/bbs/book_list.html" || u.Query().Get("page") != "02" || u.Query().Get("key") != "a b" ||
			u.Query().Get("sid") != "-2-0-"+code+"-0-0" || choice.Code != code {
			t.Fatalf("choice %d lost original return state: %+v %v", i, choice, parseErr)
		}
	}
}

func TestNativeGuestLanguageMapsOriginalHomepageReturnToNativeHTML(t *testing.T) {
	service, _, _, _ := nativeGuestLanguageServiceFixture(t)
	back := "wapindex.aspx?siteid=1000&classid=0"
	query := "&backurl=" + url.QueryEscape(url.QueryEscape(back))
	r, _ := nativePageRequest(t, frontend.GuestLanguagePath, false, query)
	result, err := service.LoadGuestLanguagePage(context.Background(), r)
	if err != nil || result.Status != http.StatusOK || len(result.View.Choices) != 3 {
		t.Fatalf("legacy homepage language return did not build native choices: %+v %v", result, err)
	}
	for _, choice := range result.View.Choices {
		u, parseErr := url.Parse(choice.URL)
		if parseErr != nil || u.Path != frontend.HomepagePath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "0" || !strings.HasPrefix(u.Query().Get("sid"), "-") {
			t.Fatalf("legacy homepage return was not mapped to native HTML: %q %v", choice.URL, parseErr)
		}
	}
}

func TestNativeGuestLanguageRejectsRepeatedBackURLBeforeSessionOrPageReads(t *testing.T) {
	service, _, source, _ := nativeGuestLanguageServiceFixture(t)
	r, _ := nativePageRequest(t, frontend.GuestLanguagePath, false, "&backurl=%2Fwapindex.html%3Fsiteid%3D1000&BACKURL=%2Fwapindex.html%3Fsiteid%3D1000")
	result, err := service.LoadGuestLanguagePage(context.Background(), r)
	if !errors.Is(err, guestprefs.ErrGuestPreferenceRequest) || len(source.envelope.siteReads) != 0 || len(result.SetCookies) != 0 {
		t.Fatalf("repeated backurl was not rejected before resolution: err=%v siteReads=%d cookies=%d", err, len(source.envelope.siteReads), len(result.SetCookies))
	}
}

func TestNativeGuestLanguageMissingAndEmptyBackURLUseSiteRoot(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
	}{{"missing", ""}, {"empty", "&backurl="}} {
		t.Run(tc.name, func(t *testing.T) {
			for _, member := range []bool{false, true} {
				service, _, source, sessions := nativeGuestLanguageServiceFixture(t)
				source.envelope.site.UserID, source.envelope.site.SiteID = 1007, 1007
				source.envelope.member.SiteID, source.profile.SiteID = 1007, 1007
				service.Pages.Requests.Deployment = &auth.NativeMemberSiteDeployment{DefaultSiteID: "1007"}
				r := httptest.NewRequest(http.MethodGet, "http://example.test"+frontend.GuestLanguagePath+"?siteid=1007"+tc.query, nil)
				r.RemoteAddr = "198.51.100.7:3210"
				if member {
					r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1007")})
				}
				result, err := service.LoadGuestLanguagePage(context.Background(), r)
				if err != nil || result.Status != http.StatusOK || len(result.View.Choices) != 3 {
					t.Fatalf("member=%v: root language page: %+v %v", member, result, err)
				}
				if err := frontend.ValidateGuestLanguageView(result.View); err != nil {
					t.Fatalf("member=%v: invalid language choices: %v", member, err)
				}
				for _, choice := range result.View.Choices {
					u, parseErr := url.Parse(choice.URL)
					if parseErr != nil || u.Path != "/" || len(u.Query()) != 1 {
						t.Fatalf("member=%v: choice left site root: %q %v", member, choice.URL, parseErr)
					}
					wantSID := "-2-0-" + choice.Code + "-0-0"
					if member {
						wantSID = nativeEnvelopeToken(t, "1007") + wantSID
					}
					if u.Query().Get("sid") != wantSID {
						t.Fatalf("member=%v: language choice lost identity/display context: %q", member, choice.URL)
					}
					follow := httptest.NewRequest(http.MethodGet, "http://example.test"+choice.URL, nil)
					follow.RemoteAddr = r.RemoteAddr
					values := nativeEnvelopeValues(t, follow.URL.RawQuery, "")
					envelope, err := service.Pages.Requests.Resolve(context.Background(), follow, values)
					wantIdentity := auth.NativeMemberIdentityAnonymous
					if member {
						wantIdentity = auth.NativeMemberIdentityConfirmed
					}
					if err != nil || envelope.SiteSelection.SiteID != 1007 || envelope.SIDFields.Lang.String() != choice.Code || envelope.Identity.Outcome != wantIdentity {
						t.Fatalf("member=%v: root resolver lost selected site/language/identity: %+v %v", member, envelope, err)
					}
					session, _, err := sessions.Open(nil)
					if err != nil {
						t.Fatal(err)
					}
					page, err := service.Pages.resolve(context.Background(), follow, values, session, NativeMemberLayoutListTip)
					if err != nil || page.access != NativeMemberLoginAllowed || page.context.SiteID != "1007" || page.context.Lang != choice.Code || page.context.SID != wantSID {
						t.Fatalf("member=%v: homepage admission lost selected root context: %+v %v", member, page.context, err)
					}
					// An anonymous root SID needs a configured site; a member SID carries one.
					unconfigured := service.Pages.Requests
					unconfigured.Deployment = &auth.NativeMemberSiteDeployment{}
					fallback, err := unconfigured.Resolve(context.Background(), follow, values)
					if member {
						if err != nil || fallback.SiteSelection.SiteID != 1007 || fallback.Identity.Outcome != auth.NativeMemberIdentityConfirmed || fallback.SIDFields.Lang.String() != choice.Code {
							t.Fatalf("member root SID did not resolve its embedded site: %+v %v", fallback, err)
						}
					} else if !errors.Is(err, ErrNativeMemberEnvelopeSite) {
						t.Fatalf("anonymous root invented an unconfigured site: %+v %v", fallback, err)
					}
				}
				var rendered bytes.Buffer
				if err := frontend.RenderGuestLanguage(&rendered, result.View); err != nil {
					t.Fatalf("member=%v: render root choices: %v", member, err)
				}
			}
		})
	}
}

func TestNativeGuestLanguageBackURLMatchesOriginalDoubleDecodeBoundary(t *testing.T) {
	back := "/bbs/view.html?siteid=1000&bookid=44&name=a+b"
	query := "backurl=" + url.QueryEscape(url.QueryEscape(back))
	values := nativeEnvelopeValues(t, query, "")
	got, err := guestprefs.LanguageBackURL(values.Query)
	if err != nil || got != back {
		t.Fatalf("backurl decode = %q, %v; want %q", got, err, back)
	}
	duplicate := nativeEnvelopeValues(t, query+"&BACKURL="+url.QueryEscape(url.QueryEscape(back)), "")
	if _, err := guestprefs.LanguageBackURL(duplicate.Query); !errors.Is(err, guestprefs.ErrGuestPreferenceRequest) {
		t.Fatalf("duplicate backurl accepted: %v", err)
	}
}

func TestNativeGuestLanguagePreservesVerifiedMemberSID1AndUsesWebTemplateCSS(t *testing.T) {
	service, pages, source, _ := nativeGuestLanguageServiceFixture(t)
	parts := strings.Split(source.envelope.site.Version, "|")
	parts[0] = "4"
	source.envelope.site.Version = strings.Join(parts, "|")
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1", "KL_DelOnlineTime": "0"})
	pages.Styles = nativeGuestLanguageWAPStyleFixture{}
	service.Pages = pages
	source.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0,
		HTML4View: legacy.TextFromString("<div>[view]</div>"), Config4View: legacy.Text{}}
	r, _ := nativePageRequest(t, frontend.GuestLanguagePath, true, "&backurl="+url.QueryEscape("/wapindex.html?siteid=1000"))
	result, err := service.LoadGuestLanguagePage(context.Background(), r)
	if err != nil || result.View.CustomLayout == nil || result.View.Version != "4" || len(result.View.Choices) != 3 {
		t.Fatalf("member language page/template: %+v %v", result.View, err)
	}
	memberToken := nativeEnvelopeToken(t, "1000")
	inlineCSS := strings.Join(result.View.InlineCSS, "\n")
	if !strings.HasPrefix(result.View.SID, memberToken+"-") || !strings.Contains(inlineCSS, "body{color:red}") || strings.Contains(inlineCSS, "body{color:blue}") {
		t.Fatal("verified identity prefix or selected web CSS was lost")
	}
	var output bytes.Buffer
	if err := frontend.RenderGuestLanguage(&output, result.View); err != nil {
		t.Fatal(err)
	}
	if strings.Count(output.String(), `data-native-style="0"`) != 1 || strings.Contains(output.String(), `<style><style>`) {
		t.Fatal("WEB CSS was not rendered once in the custom document head")
	}
	for _, choice := range result.View.Choices {
		got, parseErr := url.Parse(choice.URL)
		if parseErr != nil || !strings.HasPrefix(got.Query().Get("sid"), memberToken+"-") {
			t.Fatalf("member SID1 missing from choice %q: %v", choice.URL, parseErr)
		}
	}
}
