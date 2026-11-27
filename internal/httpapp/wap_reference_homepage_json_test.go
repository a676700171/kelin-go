package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceIndexJSONHTTPRetainsTransportAndSkipsHTMLDecoration(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		t.Run(method, func(t *testing.T) {
			r := httptest.NewRequest(method, "/wapindex.aspx?siteid=1000&output=json", nil)
			h, w := homepageHTTPForTest(r, WAPHomepageHTTPOptions{UnifiedPageStyle: true})
			h.options.RequestValue = func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
				return values.Query.Get(name.String()), nil
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Original", "kept")
			w.Header().Add("Set-Cookie", "old-cookie=kept")
			s := auth.NewWAPHomepageState()
			s.Children = nil
			s.Output = legacy.TextFromString("never-render-this")
			if err := h.Write(legacy.TextFromString("discarded-prefix")); err != nil {
				t.Fatal(err)
			}
			handled, err := writeReferenceHomepageJSON(h, s, nil)
			if !handled || !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended {
				t.Fatal(handled, err)
			}
			if err := completeHomepageHTTP(h, s, err); err != nil {
				t.Fatal(err)
			}
			if w.Code != 200 || w.Body.String() != "null" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("X-Original") != "kept" || w.Header().Get("Set-Cookie") != "old-cookie=kept" {
				t.Fatal("JSON changed original headers, added HTML, or kept a cleared prefix", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestWAPReferenceIndexJSONHTTPKeepsOriginalFailurePrefix(t *testing.T) {
	x := legacy.TextFromString
	h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/?output=json", nil), WAPHomepageHTTPOptions{})
	h.options.RequestValue = func(legacy.RequestValues, legacy.Text) (legacy.Text, error) { return x("json"), nil }
	s := auth.NewWAPHomepageState()
	m := auth.NewWAPClassModel()
	m.Introduce, m.DownTip, m.RowRemark = x("intro"), x("down"), x("row")
	s.Children = &auth.WAPClassList{Rows: []*auth.WAPClassModel{m}}
	if err := h.Write(x("preexisting")); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("ToWML failed")
	var calls []string
	handled, err := writeReferenceHomepageJSON(h, s, func(value legacy.Text, wm *auth.WAPWMLContext) (legacy.Text, error) {
		if wm != s.WML {
			t.Fatal("lost live WML")
		}
		calls = append(calls, value.String())
		if value.String() == "down" {
			return nil, failure
		}
		return x("converted"), nil
	})
	if !handled || !errors.Is(err, failure) || h.ended || !slices.Equal(calls, []string{"intro", "down"}) || m.Introduce.String() != "converted" || m.DownTip.String() != "down" || m.RowRemark.String() != "row" {
		t.Fatal(handled, err, calls, m)
	}
	if err := h.Complete(); err != nil || w.Body.String() != "preexisting" {
		t.Fatal("conversion failure cleared the response", err, w.Body.String())
	}
}

func TestWAPReferenceIndexJSONBindingIsReferenceOnly(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/?output=json", nil), WAPHomepageHTTPOptions{})
		h.options.RequestValue = func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString("json"), nil
		}
		s := auth.NewWAPHomepageState()
		s.Children = nil
		p := (LegacyFlow{ReferencePostTemplate: enabled}).bindReferenceHomepage(context.Background(), s, h, auth.WAPHomepageSteps{})
		if !enabled {
			if p.Page.ReferenceOutput != nil {
				t.Fatal("old homepage acquired new output handling")
			}
			continue
		}
		if p.Page.ReferenceOutput == nil {
			t.Fatal("reference homepage has no JSON branch")
		}
		handled, err := p.Page.ReferenceOutput()
		if !handled || !errors.Is(err, ErrWAPHomepageResponseEnded) || strings.TrimSpace(w.Body.String()) != "null" {
			t.Fatal(handled, err, w.Body.String())
		}
	}
}

func TestWAPReferenceIndexJSONHTTPDoesNotDecorateHTMLInsideJSONStrings(t *testing.T) {
	h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/?output=json", nil), WAPHomepageHTTPOptions{UnifiedPageStyle: true})
	h.options.RequestValue = func(legacy.RequestValues, legacy.Text) (legacy.Text, error) {
		return legacy.TextFromString("json"), nil
	}
	s := auth.NewWAPHomepageState()
	m := auth.NewWAPClassModel()
	m.Introduce = legacy.TextFromString(`<html><head><title>Original</title></head><body>Embedded page</body></html>`)
	s.Children = &auth.WAPClassList{Rows: []*auth.WAPClassModel{m}}
	want, err := auth.SerializeWAPReferenceClassListJSON(s.Children)
	if err != nil {
		t.Fatal(err)
	}
	handled, err := writeReferenceHomepageJSON(h, s, func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return value, nil })
	if !handled || !errors.Is(err, ErrWAPHomepageResponseEnded) || w.Body.String() != want.String() || strings.Contains(w.Body.String(), "kelin-unified") {
		t.Fatal("presentation adapter rewrote original JSON", handled, err, w.Body.String())
	}
}
