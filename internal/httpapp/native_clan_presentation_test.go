package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func clanPresentationTestFrame(version string, mode frontend.ClanBodyMode) (*NativeClanService, *http.Request, frontend.ClanBodyInput) {
	s := &NativeClanService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/joinclan.html", nil)
	page := nativeMemberResolvedPage{display: auth.NativeMemberDisplay{Ver: legacy.TextFromString(version)}, context: frontend.PageContext{SiteID: "1000", ClassID: "0"}}
	f := &nativeClanFrame{service: s, page: page, kind: frontend.ClanJoin, mode: mode, descriptors: map[string]bool{}}
	*r = *r.WithContext(context.WithValue(r.Context(), nativeClanFrameKey{}, f))
	in := frontend.ClanBodyInput{Kind: f.kind, Mode: mode, SourceVersion: version, Context: page.context, Body: "<p><b>[br]</b></p>"}
	return s, r, in
}

func TestNativeClanDirectNeverInventsToWML(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		s, r, in := clanPresentationTestFrame(version, frontend.ClanBodyDirect)
		content, err := s.ConvertClanBody(r.Context(), r, in)
		if err != nil || content == nil {
			t.Fatal(version, content, err)
		}
		found := false
		for _, value := range content.Values {
			found = found || value == "[br]"
		}
		if !found {
			t.Fatal("direct response ran UBB/ToWML", version, content)
		}
	}
}

func TestNativeClanRawPurchaseNeverInventsToWML(t *testing.T) {
	s, r, in := clanPresentationTestFrame("4", frontend.ClanBodyPurchase)
	if _, err := s.ConvertClanBody(r.Context(), r, in); err != nil {
		t.Fatal(err)
	}
}

func TestNativeClanWholeNoIdentityFallback(t *testing.T) {
	s, r, in := clanPresentationTestFrame("2", frontend.ClanBodyWhole)
	if content, err := s.ConvertClanBody(r.Context(), r, in); err == nil || content != nil {
		t.Fatal("whole without original formatting became direct HTML", content, err)
	}
}

func TestNativeClanConverterCannotReplaySameRequest(t *testing.T) {
	s, r, in := clanPresentationTestFrame("2", frontend.ClanBodyDirect)
	if _, err := s.ConvertClanBody(r.Context(), r, in); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConvertClanBody(r.Context(), r, in); err == nil {
		t.Fatal("same request converted twice")
	}
}

func TestNativeClanConverterRequiresExactBoundKindModeAndPage(t *testing.T) {
	for _, change := range []func(*frontend.ClanBodyInput){func(in *frontend.ClanBodyInput) { in.Kind = frontend.ClanSetup }, func(in *frontend.ClanBodyInput) { in.Mode = frontend.ClanBodyWhole }, func(in *frontend.ClanBodyInput) { in.Context.SiteID = "2000" }, func(in *frontend.ClanBodyInput) { in.SourceVersion = "4" }, func(in *frontend.ClanBodyInput) { in.AfterBody = nativeClanText("unbound error") }} {
		s, r, in := clanPresentationTestFrame("2", frontend.ClanBodyDirect)
		change(&in)
		if _, err := s.ConvertClanBody(r.Context(), r, in); err == nil {
			t.Fatal("foreign converter input accepted", in)
		}
	}
}

func TestNativeClanPurchaseWebRequiresRealNoncompactShell(t *testing.T) {
	s, r, in := clanPresentationTestFrame("1", frontend.ClanBodyPurchaseWeb)
	if _, err := s.ConvertClanBody(r.Context(), r, in); err == nil {
		t.Fatal("compact web shell accepted")
	}
	s, r, in = clanPresentationTestFrame("2", frontend.ClanBodyPurchaseWeb)
	if _, err := s.ConvertClanBody(r.Context(), r, in); err == nil {
		t.Fatal("empty shell treated as whole body")
	}
}

type clanTestUnreadBody struct{ reads int }

func (b *clanTestUnreadBody) Read([]byte) (int, error) {
	b.reads++
	return 0, errors.New("must not read standalone info body")
}
func (*clanTestUnreadBody) Close() error { return nil }

func TestNativeClanStandaloneInfoBypassesAllSharedDependencies(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "http://fixture.test/clan/info.html?siteid=not-numeric&sid=unused", nil)
	body := &clanTestUnreadBody{}
	r.Body = body
	result, err := (&NativeClanService{}).ResolveClanPage(context.Background(), r, frontend.ClanInfo)
	if err != nil || result.Status != 200 || result.View.Kind != frontend.ClanInfo || result.View.SourceVersion != "" || len(result.SetCookies) != 0 || body.reads != 0 {
		t.Fatal(result, err, body.reads)
	}
}

func TestNativeClanIndexUsesFrozenRealProducer(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/index.html?action=wapAdmin&siteid=1000&classid=2&sid=s", nil)
	result, err := (&NativeClanService{}).ResolveClanPage(context.Background(), r, frontend.ClanIndex)
	if err != nil || result.IndexRedirect == nil || result.IndexRedirect.URL != "http://fixture.test/clan/info.html?siteid=1000&classid=2&sid=s" {
		t.Fatal(result, err)
	}
}

func TestNativeClanTokenPasswordSIDScopeAndOneShot(t *testing.T) {
	store, err := NewASPNETSessionStore(time.Hour, func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	page := nativeMemberResolvedPage{user: &auth.UserInfo{UserID: 1000, Password: "fixture-password"}}
	view := frontend.ClanPageView{PageContext: frontend.PageContext{SiteID: "1000", ClassID: "1", SID: "fixture-sid"}, Kind: frontend.ClanJoin, ID: "7"}
	token, err := nativeClanToken(session, page, view, "gomod", true)
	if err != nil || len(token) != 64 {
		t.Fatal(token, err)
	}
	values, err := legacy.ParseRequestValues("", []byte("csrf="+token), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if err = nativeClanCheckToken(session, page, view, "gomod", values, false); err != nil {
		t.Fatal(err)
	}
	copy := page
	user := *page.user
	copy.user = &user
	copy.user.Password = "changed"
	if nativeClanCheckToken(session, copy, view, "gomod", values, false) == nil {
		t.Fatal("password change retained token")
	}
	other := view
	other.ID = "8"
	if nativeClanCheckToken(session, page, other, "gomod", values, false) == nil {
		t.Fatal("clan target change retained token")
	}
	if err = nativeClanConsumeToken(session, page, view, "gomod"); err != nil {
		t.Fatal(err)
	}
	if nativeClanCheckToken(session, page, view, "gomod", values, false) == nil {
		t.Fatal("consumed token replayed")
	}
}

func TestNativeClanDescriptorCollectionKeepsActualOriginalTargets(t *testing.T) {
	view := frontend.ClanPageView{Main: &frontend.ClanMainPage{Create: frontend.ClanLink{URL: "/clan/addclan.html?siteid=1000&classid=1"}}}
	out := map[string]bool{}
	nativeClanCollectDescriptors(reflect.ValueOf(view), out)
	key, err := nativeClanDescriptorKey(http.MethodGet, "/clan/addclan.html?classid=1&siteid=1000")
	if err != nil || !out[key] {
		t.Fatal(out, err)
	}
	for target := range out {
		if strings.Contains(target, ".aspx") {
			t.Fatal("ASPX descriptor returned", target)
		}
	}
}
