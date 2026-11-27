package httpapp

import (
	"bytes"
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/guestprefs"
	"kelin-go/internal/legacy"
)

type nativeGuestSkinOptionsFixture struct {
	wapRows []*auth.WAP2StyleModel
	webRows []*auth.WAP2StyleModel
}

func (f nativeGuestSkinOptionsFixture) GetPublicWAPStyleOptions(_ context.Context, site int64, web bool) ([]*auth.WAP2StyleModel, error) {
	if web && f.webRows != nil {
		return f.webRows, nil
	}
	if !web && f.wapRows != nil {
		return f.wapRows, nil
	}
	id, name := int64(29), "WAP style"
	if web {
		id, name = 7, "WEB style"
	}
	return []*auth.WAP2StyleModel{{ID: id, SiteID: site, StyleName: legacy.TextFromString(name), StyleColor: legacy.TextFromString("A0C2FF")}}, nil
}

type nativeGuestSkinWebCSSFixture struct {
	calls int
	site  string
	css   string
}

func (f *nativeGuestSkinWebCSSFixture) GetWAPWebCSS(_ context.Context, site, css legacy.Text) (legacy.Text, error) {
	f.calls++
	f.site, f.css = site.String(), css.String()
	return legacy.TextFromString(`<link rel="stylesheet" href="/selected-web.css"><style>body{color:red}</style>`), nil
}

func TestNativeGuestSkinStyleKeepsMemberSIDAndEncodedBackURLStage(t *testing.T) {
	display, err := guestprefs.ParseDisplaySID("-3-29-1-804-360")
	if err != nil {
		t.Fatal(err)
	}
	backURLStage := url.QueryEscape("/bbs/book_list.html?key=a%2Bb&page=03")
	style, err := nativeGuestSkinStyle(frontend.PageContext{SiteID: "1000", ClassID: "20"}, backURLStage, "membertoken", display,
		"31", "5", "HTML5 style", "A0C2FF", true, 1)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(style.URL)
	if err != nil {
		t.Fatal(err)
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil || query.Get("sid") != "membertoken-5-31-1-804-360" || query.Get("backurl") != backURLStage || query.Get("selCSS") != "31" || query.Get("siteid") != "1000" || query.Get("classid") != "20" || style.RowClass != "line2" || !style.Selected {
		t.Fatalf("native skin choice = %#v, query %#v, %v", style, query, err)
	}
}

func TestNativeGuestSkinStylePreservesOriginalEmptyColor(t *testing.T) {
	display, err := guestprefs.ParseDisplaySID("-3-29-1-804-360")
	if err != nil {
		t.Fatal(err)
	}
	style, err := nativeGuestSkinStyle(frontend.PageContext{SiteID: "1000", ClassID: "20"}, url.QueryEscape("/wapindex.html?siteid=1000"), "", display,
		"31", "2", "empty-color", "", false, 0)
	if err != nil || style.Color != "" || style.ColorURL != frontend.GuestSkinColorPath+"?sc=" {
		t.Fatalf("original empty color was changed or rejected: %#v, %v", style, err)
	}
}

func TestNativeGuestSkinBackURLMatchesMissingAndEmptySourceBranches(t *testing.T) {
	for _, tc := range []struct{ name, query, want, choiceBackURL string }{
		{"missing", "", "/?sid=-3-29-1-804-360", ""},
		{"empty", "&backurl=", "/wapindex.html?siteid=1000&sid=-3-29-1-804-360", "wapindex.aspx?siteid=1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pages, _, sessions, _ := nativePageTestSource(t)
			service, err := NewNativeGuestSkinService(pages, sessions, nativeGuestSkinOptionsFixture{}, &nativeGuestSkinWebCSSFixture{})
			if err != nil {
				t.Fatal(err)
			}
			r, _ := nativePageRequest(t, frontend.GuestSkinPath, false, "&sid=-3-29-1-804-360"+tc.query)
			result, err := service.LoadGuestSkinPage(context.Background(), r)
			if err != nil || result.Status != 200 || result.View.BackURL != tc.want {
				t.Fatalf("source backurl branch = %q, status=%d, err=%v; want %q", result.View.BackURL, result.Status, err, tc.want)
			}
			if len(result.View.WAP2Styles) == 0 {
				t.Fatal("source branch rendered no WAP2 style choices")
			}
			choice, err := url.Parse(result.View.WAP2Styles[0].URL)
			choiceBackURL := ""
			if err == nil {
				choiceBackURL = choice.Query().Get("backurl")
			}
			if err != nil || choiceBackURL != tc.choiceBackURL {
				t.Fatalf("first skin choice backurl = %q, err=%v; want %q", choiceBackURL, err, tc.choiceBackURL)
			}
			nextRequest := httptest.NewRequest("GET", "http://example.test"+result.View.WAP2Styles[0].URL, nil)
			next, err := service.LoadGuestSkinPage(context.Background(), nextRequest)
			wantNext := "/wapindex.html?siteid=1000&sid=-2-29-1-804-360"
			if err != nil || next.Status != 200 || next.View.BackURL != wantNext {
				t.Fatalf("second skin page return = %q, status=%d, err=%v; want %q", next.View.BackURL, next.Status, err, wantNext)
			}
			var nextOutput bytes.Buffer
			if err := frontend.RenderGuestSkin(&nextOutput, next.View); err != nil {
				t.Fatalf("render second skin page: %v", err)
			}
			var output bytes.Buffer
			if err := frontend.RenderGuestSkin(&output, result.View); err != nil {
				t.Fatalf("render source backurl branch: %v", err)
			}
		})
	}
}

func TestNativeGuestSkinHTML5RowsUseOriginalStyleListIndex(t *testing.T) {
	pages, source, sessions, _ := nativePageTestSource(t)
	parts := strings.Split(source.envelope.site.Version, "|")
	parts[0] = "3"
	source.envelope.site.Version = strings.Join(parts, "|")
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1", "KL_DelOnlineTime": "0"})
	pages.Styles = nativeGuestLanguageWAPStyleFixture{}
	style := func(id int64, name string) *auth.WAP2StyleModel {
		return &auth.WAP2StyleModel{ID: id, SiteID: 1000, StyleName: legacy.TextFromString(name), StyleColor: legacy.TextFromString("FFFFFF")}
	}
	options := nativeGuestSkinOptionsFixture{
		wapRows: []*auth.WAP2StyleModel{style(1, "plain"), style(2, "[HTML5] first"), style(3, "[HTML5] second")},
	}
	service, err := NewNativeGuestSkinService(pages, sessions, options, &nativeGuestSkinWebCSSFixture{})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := nativePageRequest(t, frontend.GuestSkinPath, false, "&sid=-3-29-1-804-360&backurl="+url.QueryEscape("/wapindex.html?siteid=1000"))
	result, err := service.LoadGuestSkinPage(context.Background(), r)
	if err != nil || result.Status != 200 || len(result.View.HTML5Styles) != 2 {
		t.Fatalf("HTML5 style selection = %#v, %v", result.View.HTML5Styles, err)
	}
	if result.View.HTML5Styles[0].RowClass != "line2" || result.View.HTML5Styles[1].RowClass != "line1" {
		t.Fatalf("HTML5 row classes ignored original WAP style indexes: %#v", result.View.HTML5Styles)
	}
}

func TestNativeGuestSkinWAP3CustomLayoutUsesActualWEBStylesheet(t *testing.T) {
	pages, source, sessions, _ := nativePageTestSource(t)
	parts := strings.Split(source.envelope.site.Version, "|")
	parts[0] = "3"
	source.envelope.site.Version = strings.Join(parts, "|")
	pages.Settings = nativePageTestSettings(t, map[string]string{"KL_Open_Web": "1", "KL_DelOnlineTime": "0"})
	pages.Styles = nativeGuestLanguageWAPStyleFixture{}
	source.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0,
		HTML3View:   legacy.TextFromString("<main>[view]</main></body></html>"),
		Config3View: legacy.TextFromString("<!doctype html><html><head><style>.stored-shell{padding:4px}</style></head><body>")}
	css := &nativeGuestSkinWebCSSFixture{}
	service, err := NewNativeGuestSkinService(pages, sessions, nativeGuestSkinOptionsFixture{}, css)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := nativePageRequest(t, frontend.GuestSkinPath, false, "&sid=-3-29-1-804-360&backurl="+url.QueryEscape("/wapindex.html?siteid=1000"))
	result, err := service.LoadGuestSkinPage(context.Background(), r)
	if err != nil || result.Status != 200 || result.View.CustomLayout == nil || result.View.Version != "3" || css.calls != 1 || css.site != "1000" || css.css != "29" {
		t.Fatalf("custom WEB skin page did not use the actual WEB stylesheet: %+v %v css=%+v", result.View, err, css)
	}
	if len(result.View.InlineCSS) != 1 || result.View.InlineCSS[0] != "body{color:red}" {
		t.Fatalf("selected WEB CSS injection = %#v", result.View.InlineCSS)
	}
	if !strings.Contains(strings.Join(result.View.Stylesheets, "\n"), "/selected-web.css") {
		t.Fatalf("selected WEB stylesheet link was not preserved: %#v", result.View.Stylesheets)
	}
	var output bytes.Buffer
	if err := frontend.RenderGuestSkin(&output, result.View); err != nil {
		t.Fatal(err)
	}
	page := output.String()
	charset := strings.Index(page, `<meta charset="utf-8">`)
	storedStyle := strings.Index(page, ".stored-shell{padding:4px}")
	webStylesheet := strings.Index(page, "/selected-web.css")
	webInline := strings.Index(page, "body{color:red}")
	if charset < 0 || !(charset < storedStyle && storedStyle < webStylesheet && webStylesheet < webInline) {
		t.Fatalf("stored/selected WEB CSS order changed: %s", page)
	}
	if strings.Count(page, `data-native-style="0"`) != 1 || !strings.Contains(page, `<style data-native-style="0">body{color:red}</style>`) || strings.Contains(page, `<style><style>`) {
		t.Fatalf("WEB CSS was not rendered once in the custom document head: %s", page)
	}
}
