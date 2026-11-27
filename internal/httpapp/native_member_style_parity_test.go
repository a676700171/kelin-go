package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeMemberStyleParityFixture struct {
	source legacy.Text
	calls  [][2]string
	err    error
	row    *repository.NativeWAPStylePresentation
	nilRow bool
}

func (f *nativeMemberStyleParityFixture) GetNativeWAPStylePresentation(_ context.Context, site, cs legacy.Text) (*repository.NativeWAPStylePresentation, error) {
	f.calls = append(f.calls, [2]string{site.String(), cs.String()})
	if f.err != nil || f.nilRow {
		return nil, f.err
	}
	if f.row != nil {
		return f.row, nil
	}
	return &repository.NativeWAPStylePresentation{Found: true, ID: 266, SiteID: 1000, Style: f.source}, nil
}

func TestNativeMemberPagesSelectedStyleReachesLoginAndMyFile(t *testing.T) {
	s, _, _, session := nativePageTestSource(t)
	style := &nativeMemberStyleParityFixture{source: legacy.TextFromString(`<link rel="stylesheet" href="/Template/default/default.css"><style>.subtitle{color:#123456}</style><link rel="stylesheet" href="/css/orange.css">`)}
	s.Styles = style
	want := []string{"/Template/default/default.css", "/css/orange.css"}
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	login, err := s.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil || !reflect.DeepEqual(login.Stylesheets, want) || !reflect.DeepEqual(login.InlineCSS, []string{".subtitle{color:#123456}"}) {
		t.Fatal("selected site style did not reach login", login.Stylesheets, login.InlineCSS, err)
	}
	r, values = nativePageRequest(t, frontend.MyFilePath, false, "")
	myfile, err := s.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil || !reflect.DeepEqual(myfile.Context.Stylesheets, want) || !reflect.DeepEqual(myfile.Context.InlineCSS, login.InlineCSS) {
		t.Fatal("selected site style did not reach MyFile", myfile.Context, err)
	}
	if !reflect.DeepEqual(style.calls, [][2]string{{"1000", "0"}, {"1000", "0"}}) {
		t.Fatal("style selector inferred a different site or CSS ID", style.calls)
	}
}

func TestNativeMemberPagesSelectedStyleFailureDoesNotChooseAnotherSkin(t *testing.T) {
	s, _, _, session := nativePageTestSource(t)
	failure := errors.New("owned selected style read failure")
	s.Styles = &nativeMemberStyleParityFixture{err: failure}
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	_, err := s.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	var stage *NativeMemberPageSourceError
	if !errors.Is(err, failure) || !errors.As(err, &stage) || stage.Stage != "selected stylesheet definition" {
		t.Fatal("style read failure silently selected a static replacement", err)
	}
}

func TestNativeHomepageStyleResolvedWidthKeepsOriginalReplacementAndSource(t *testing.T) {
	for _, tc := range []struct{ width, want string }{{"320", "320"}, {"0", "100%"}} {
		t.Run(tc.width, func(t *testing.T) {
			pages, _, _, session := nativePageTestSource(t)
			original := `<style>.owned{width:[width]}</style>`
			reader := &nativeMemberStyleParityFixture{source: legacy.TextFromString(original)}
			pages.Styles = reader
			r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "&sid=-4-0-0-0-"+tc.width)
			login, err := pages.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
			if err != nil || login.Width.String() != tc.width || len(reader.calls) != 1 ||
				!reflect.DeepEqual(login.InlineCSS, []string{".owned{width:" + tc.want + "}"}) || reader.source.String() != original {
				t.Fatal("resolved display width was lost, rewritten or re-read", login.InlineCSS, reader.calls, err)
			}
		})
	}
}

func TestNativeHomepageStyleSingleTypedReadRecordsSelectedRow(t *testing.T) {
	page := nativeHomepageTestPage()
	page.envelope.SIDFields.CS = legacy.TextFromString(" 42 ")
	row := &repository.NativeWAPStylePresentation{
		Found: true, ID: 42, SiteID: 1000,
		Style: legacy.TextFromString(`<link rel="stylesheet" href="/css/selected.css"><style>.selected{color:#123456}</style><script src="/js/original.js"></script>`),
	}
	reader := &nativeMemberStyleParityFixture{row: row}
	plan, err := (NativeHomepageService{Style: reader}).style(context.Background(), page)
	if err != nil || !reflect.DeepEqual(reader.calls, [][2]string{{"1000", " 42 "}}) ||
		!reflect.DeepEqual(plan.Stylesheets, []string{"/css/selected.css"}) ||
		!reflect.DeepEqual(plan.InlineCSS, []string{".selected{color:#123456}"}) ||
		!reflect.DeepEqual(plan.OmittedScripts, []string{"/js/original.js"}) ||
		!reflect.DeepEqual(plan.SelectedStyle, &NativeHomepageStyleSelection{Found: true, ID: 42, SiteID: 1000}) {
		t.Fatal("typed style read was repeated, substituted or lost identity", plan, reader.calls, err)
	}
	row.ID, row.SiteID, row.StyleWasSQLNull = 99, 2000, true
	if plan.SelectedStyle.ID != 42 || plan.SelectedStyle.SiteID != 1000 || plan.SelectedStyle.StyleWasSQLNull {
		t.Fatal("selected row identity aliases mutable reader output", plan.SelectedStyle)
	}
}

func TestNativeHomepageStyleMissingAndSQLNullRemainEmpty(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  *repository.NativeWAPStylePresentation
		want NativeHomepageStyleSelection
	}{
		{"missing", &repository.NativeWAPStylePresentation{Style: legacy.Text{}}, NativeHomepageStyleSelection{}},
		{"SQL null", &repository.NativeWAPStylePresentation{Found: true, ID: 42, SiteID: 1000, Style: legacy.Text{}, StyleWasSQLNull: true}, NativeHomepageStyleSelection{Found: true, ID: 42, SiteID: 1000, StyleWasSQLNull: true}},
		{"empty", &repository.NativeWAPStylePresentation{Found: true, ID: 42, SiteID: 1000, Style: legacy.Text{}}, NativeHomepageStyleSelection{Found: true, ID: 42, SiteID: 1000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := nativeHomepageTestPage()
			page.envelope.SIDFields.CS = legacy.TextFromString("0")
			reader := &nativeMemberStyleParityFixture{row: tc.row}
			plan, err := (NativeHomepageService{Style: reader}).style(context.Background(), page)
			if err != nil || len(reader.calls) != 1 || len(plan.Stylesheets) != 0 || len(plan.InlineCSS) != 0 || len(plan.OmittedScripts) != 0 || !reflect.DeepEqual(plan.SelectedStyle, &tc.want) {
				t.Fatal("missing/NULL/empty chose a fallback or lost provenance", plan, reader.calls, err)
			}
		})
	}
}

func TestNativeHomepageStyleTypedReadFailureKeepsSourceError(t *testing.T) {
	page := nativeHomepageTestPage()
	page.envelope.SIDFields.CS = legacy.TextFromString("0")
	failure := errors.New("typed style read failed")
	reader := &nativeMemberStyleParityFixture{err: failure}
	plan, err := (NativeHomepageService{Style: reader}).style(context.Background(), page)
	if !errors.Is(err, failure) || len(reader.calls) != 1 || !reflect.DeepEqual(plan, NativeHomepageStylePlan{}) {
		t.Fatal("typed error selected a second source", plan, reader.calls, err)
	}
	reader = &nativeMemberStyleParityFixture{nilRow: true}
	plan, err = (NativeHomepageService{Style: reader}).style(context.Background(), page)
	if !errors.Is(err, ErrNativeMemberPageSource) || len(reader.calls) != 1 || !reflect.DeepEqual(plan, NativeHomepageStylePlan{}) {
		t.Fatal("nil typed source accepted as a missing database row", plan, reader.calls, err)
	}
	reader = &nativeMemberStyleParityFixture{source: legacy.TextFromString(`<script>alert(1)</script>`)}
	plan, err = (NativeHomepageService{Style: reader}).style(context.Background(), page)
	if !errors.Is(err, ErrNativeHomepagePending) || len(reader.calls) != 1 || plan.SelectedStyle != nil {
		t.Fatal("unmigrated source bypassed parser or recorded accepted identity", plan, reader.calls, err)
	}
}
