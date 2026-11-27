package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestBindingUsesRealSession(t *testing.T) {
	x := legacy.TextFromString
	now := time.Date(2026, 11, 26, 1, 2, 3, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock := session.LockRequest()
	defer unlock()
	h, _ := homepageHTTPForTest(httptest.NewRequest("GET", "http://example.test/link/list.html?buju=16", nil), WAPHomepageHTTPOptions{RequestValue: func(v legacy.RequestValues, k legacy.Text) (legacy.Text, error) {
		return v.GetRequestValue(k.String(), legacy.InputFilter{}, false)
	}})
	s := &auth.WAPLinkListLatestState{WAPLinkListState: auth.NewWAPLinkListState(x("saved"))}
	s.ClassID = x("8")
	s.Class = &auth.WAPClassModel{SmallImg: x("||||class||||3|120*80|6")}
	f := LegacyFlow{}
	p := f.bindLinkListLatestPage(context.Background(), s, h, session, auth.WAPHomepageSteps{})
	d, err := auth.ResolveWAPLinkListLatestDisplay(s.ClassID, s.Class.SmallImg, p.Config)
	if err != nil || d.Layout.String() != "16" {
		t.Fatal(d, err)
	}
	if value, ok := session.GetText("buju_8"); !ok || value.String() != "16" {
		t.Fatal("HTTP config failed to persist real session", value, ok)
	}
	p.Config.RequestValue = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
	d, err = auth.ResolveWAPLinkListLatestDisplay(s.ClassID, s.Class.SmallImg, p.Config)
	if err != nil || d.Layout.String() != "16" {
		t.Fatal(d, err)
	}
	s.ClassID = x("9")
	d, err = auth.ResolveWAPLinkListLatestDisplay(s.ClassID, s.Class.SmallImg, p.Config)
	if err != nil || d.Layout.String() != "6" {
		t.Fatal("layout leaked across classes", d, err)
	}
}

func TestWAPLinkListLatestBindingSelectsNativeLayoutOwner(t *testing.T) {
	x := legacy.TextFromString
	s := &auth.WAPLinkListLatestState{WAPLinkListState: auth.NewWAPLinkListState(x("saved")), Display: &auth.WAPLinkListLatestDisplay{Layout: x("1000")}}
	f := LegacyFlow{}
	p := f.bindLinkListLatestRender(context.Background(), s, WAPLinkListLatestHTTPOptions{LayoutPaths: auth.WAPLinkPageLayoutNativePaths{ArticleGoodAction: x("/article/good.html")}})
	items := []*auth.WAPLinkLatestLayoutItem{{Title: x("T")}}
	out, err := p.GetListLayout(items, x("1000"), nil, x("link"))
	if err != nil || strings.Contains(strings.ToLower(out.String()), ".aspx") || !strings.Contains(out.String(), "/article/good.html?type=good&id=0") {
		t.Fatal(out, err)
	}
	p = f.bindLinkListLatestRender(context.Background(), s, WAPLinkListLatestHTTPOptions{})
	if _, err := p.GetListLayout(items, x("1000"), nil, x("link")); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("native binder selected historic ASPX output", err)
	}
	s.LinkURL = x("STORED-PAGER")
	if out, err := p.Pager(s.WAPLinkListState, x("3")); err != nil || out.String() != "STORED-PAGER" {
		t.Fatal(out, err)
	}
}

func TestWAPLinkListLatestCleanNativePaths(t *testing.T) {
	x := legacy.TextFromString
	for _, v := range []string{"/link/list.html", "/index.html"} {
		if !linkListLatestNativePath(x(v), false) {
			t.Fatal(v)
		}
	}
	if !linkListLatestNativePath(x("/"), true) || linkListLatestNativePath(x("/"), false) {
		t.Fatal("home exception")
	}
	for _, v := range []string{"", "link/list.html", "https://host/list.html", "//host/list.html", "/a/../list.html", "/a//list.html", "/link/list.aspx", "/link/list.html?a=1", "/link/list.html#x", "/link/%61.html", "/link/list.html\n", "/link/\"x.html", "/link/list.HTML"} {
		if linkListLatestNativePath(x(v), false) {
			t.Fatal("unclean native path", v)
		}
	}
}
