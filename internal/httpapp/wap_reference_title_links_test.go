package httpapp

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceTitleExpected(prefix string, rewrite bool) string {
	row := func(id, title, date string) string {
		href := "http://site.test/bbs/view.aspx?id=" + id
		if rewrite {
			href = "http://site.test/bbs-" + id + ".html"
		}
		return `<a href="` + href + `">` + prefix + title + ` <span class="right">` + date + "</span></a>"
	}
	return row("9", "first", "11-09") + "<br/>" + row("8", "second", "12-10")
}

func TestWAPReferenceTitleLinksActualConvertUsesExactRewriteValues(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, ver string
		value     legacy.Text
		rewrite   bool
	}{
		{"one", "4", x("1"), true},
		{"zero", "4", x("0"), false},
		{"empty", "4", x(""), false},
		{"whitespace", "4", x(" 1 "), false},
		{"null", "4", nil, false},
		{"WML", "1", x("1"), true},
		{"desktop", "3", x("1"), true},
		{"touch", "5", x("1"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			ctx := context.Background()
			queries, reads := 0, 0
			owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if actual != ctx || sql.String() != layoutTitleSQL("1000") {
					t.Fatal("reference profile changed SQL/context", sql)
				}
				queries++
				return layoutTitleRows("1000", ""), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			plain := f.wapRendering(ctx)
			p := plain.ForReferenceBBSTitles(func() (legacy.Text, error) { reads++; return tc.value, nil })
			if queries != 0 || reads != 0 || plain.Title.ReferenceBBSLinks != nil || plain.Title.LayoutDate || plain.Mid.CacheKeyPrefix != nil {
				t.Fatal("profile binding was eager or mutated the default")
			}
			w := wapUBBVIPContext20261108()
			w.Ver = x(tc.ver)
			got, err := p.Convert(x("[bbs=874_2_1_0_2]"), w)
			if err != nil || got.String() != referenceTitleExpected("", tc.rewrite) || strings.Contains(got.String(), "sid=") || strings.Contains(got.String(), "[sid]") || strings.Contains(got.String(), "token") || queries != 1 || reads != 2 {
				t.Fatal("actual title conversion changed rewrite/SID rules", got, err, queries, reads)
			}
		})
	}
}

func TestWAPReferenceTitleLinksProfileCopiesWithoutChangingOldProfiles(t *testing.T) {
	f := runtimeWAPRender(t)
	plain := f.wapRendering(context.Background())
	plain.Mid.CacheKeyPrefix = legacy.TextFromString("retained:")
	layout := plain.ForLayout()
	reads := 0
	callback := func() (legacy.Text, error) { reads++; return legacy.TextFromString("1"), nil }
	profile := plain.ForReferenceBBSTitles(callback)
	twice := profile.ForReferenceBBSTitles(callback)
	if reads != 0 || plain.Title.ReferenceBBSLinks != nil || plain.Title.LayoutDate || plain.LayoutChrome || plain.Extend.PreserveLayoutNewlines || plain.Mid.CacheKeyPrefix.String() != "retained:" || layout.Title.ReferenceBBSLinks != nil || layout.Mid.CacheKeyPrefix.String() != "layout:" {
		t.Fatal("reference profile changed the default/layout profile")
	}
	for _, p := range []auth.WAPRenderSteps{profile, twice} {
		if p.Title.ReferenceBBSLinks == nil || !p.Title.LayoutDate || !p.LayoutChrome || !p.Extend.PreserveLayoutNewlines || p.Mid.CacheKeyPrefix.String() != "reference-bbs-layout:" || p.Cache != plain.Cache || reflect.ValueOf(p.Title.Query).Pointer() != reflect.ValueOf(plain.Title.Query).Pointer() {
			t.Fatal("reference profile lost its by-value flags/query/cache identity")
		}
	}
	nilProfile := plain.ForReferenceBBSTitles(nil)
	if nilProfile.Title.ReferenceBBSLinks != nil {
		t.Fatal("nil callback synthesized")
	}
}

func TestWAPReferenceTitleLinksThreeCachesIsolateSitesAndClearTogether(t *testing.T) {
	x := legacy.TextFromString
	f := runtimeWAPRender(t)
	ctx := context.Background()
	prefix, calls, rewriteReads := "", 0, 0
	owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
		if actual != ctx {
			t.Fatal("cache miss changed the request context")
		}
		site := "1000"
		if sql.String() == layoutTitleSQL("2000") {
			site = "2000"
		} else if sql.String() != layoutTitleSQL(site) {
			t.Fatal("cache profile changed original SQL", sql)
		}
		calls++
		return layoutTitleRows(site, prefix), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.Fields().SetText("enabled", x("1")); err != nil {
		t.Fatal(err)
	}
	plain := f.wapRendering(ctx)
	profiles := []struct {
		name, key string
		steps     auth.WAPRenderSteps
	}{
		{"reference", "reference-bbs-layout:", plain.ForReferenceBBSTitles(func() (legacy.Text, error) { rewriteReads++; return x("1"), nil })},
		{"default", "", plain},
		{"layout", "layout:", plain.ForLayout()},
	}
	const tag = "[bbs=874_2_1_0_2]"
	expected := func(name, site, titlePrefix string, resolved bool) string {
		if name == "reference" {
			return referenceTitleExpected(titlePrefix, true)
		}
		return layoutTitleExpected("4", site, titlePrefix, name == "layout", resolved)
	}
	check := func(site, titlePrefix string) {
		t.Helper()
		for _, profile := range profiles {
			w := wapUBBVIPContext20261108()
			w.SiteID = x(site)
			got, err := profile.steps.Convert(x(tag), w)
			if err != nil || got.String() != expected(profile.name, site, titlePrefix, true) {
				t.Fatal("profile/site cache contaminated output", profile.name, site, got, err)
			}
		}
	}
	check("1000", "")
	check("2000", "")
	check("1000", "")
	if calls != 6 || rewriteReads != 4 {
		t.Fatal("profiles shared entries or cache hits queried", calls, rewriteReads)
	}
	for _, profile := range profiles {
		for _, site := range []string{"1000", "2000"} {
			cached, err := f.WAPCache.LookupTemp(x(profile.key + site + tag))
			if err != nil || cached.String() != expected(profile.name, site, "", false) {
				t.Fatal("cache key or unresolved SID changed", profile.name, site, cached, err)
			}
		}
	}
	prefix = "site-new-"
	if err := f.WAPCache.Clear(auth.SIDCacheTemp, "1000"); err != nil {
		t.Fatal(err)
	}
	check("2000", "")
	check("1000", prefix)
	if calls != 9 || rewriteReads != 6 {
		t.Fatal("site clear did not isolate/invalidate all profiles", calls, rewriteReads)
	}
	prefix = "global-new-"
	if err := f.WAPCache.Clear(auth.SIDCacheTemp, "0"); err != nil {
		t.Fatal(err)
	}
	check("1000", prefix)
	check("2000", prefix)
	check("1000", prefix)
	if calls != 15 || rewriteReads != 10 {
		t.Fatal("global clear missed a profile or cache hits queried", calls, rewriteReads)
	}
}

func TestWAPReferenceTitleLinksKeepsAdminOtherModulesAndNilCallbackOriginal(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, module, ver string
		nilCallback       bool
	}{
		{"admin", "bbs", "0", false},
		{"article", "article", "4", false},
		{"no-callback", "bbs", "4", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			ctx := context.Background()
			queries := 0
			wantSQL := layoutTitleSQL("1000")
			if tc.module == "article" {
				wantSQL = strings.Replace(wantSQL, "wap_bbs_view", "wap_book_view", 1)
			}
			owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if actual != ctx || sql.String() != wantSQL {
					t.Fatal("old path query changed", sql)
				}
				queries++
				return layoutTitleRows("1000", ""), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			plain := f.wapRendering(ctx)
			var callback func() (legacy.Text, error)
			if !tc.nilCallback {
				callback = func() (legacy.Text, error) { t.Fatal("rewrite read outside its scope"); return nil, nil }
			}
			for _, p := range []auth.WAPRenderSteps{plain.ForLayout(), plain.ForReferenceBBSTitles(callback)} {
				w := wapUBBVIPContext20261108()
				w.Ver = x(tc.ver)
				got, err := p.Convert(x("["+tc.module+"=874_2_1_0_2]"), w)
				want := layoutTitleExpected(tc.ver, "1000", "", true, true)
				if tc.module == "article" {
					want = strings.ReplaceAll(want, "/bbs/", "/article/")
				}
				if err != nil || got.String() != want {
					t.Fatal("old admin/module/nil callback output changed", got, want, err)
				}
			}
			w := wapUBBVIPContext20261108()
			w.Ver = x(tc.ver)
			got, err := plain.Convert(x("["+tc.module+"=874_2_1_0_2]"), w)
			want := layoutTitleExpected(tc.ver, "1000", "", false, true)
			if tc.module == "article" {
				want = strings.ReplaceAll(want, "/bbs/", "/article/")
			}
			if err != nil || got.String() != want || queries != 3 {
				t.Fatal("reference binding mutated default conversion", got, want, err, queries)
			}
		})
	}
}

func TestWAPReferenceTitleLinksConfigurationFailureCannotBecomeSuccess(t *testing.T) {
	x := legacy.TextFromString
	for _, mode := range []string{"callback", "missing-settings"} {
		t.Run(mode, func(t *testing.T) {
			f := runtimeWAPRender(t)
			ctx := context.Background()
			queries := 0
			owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if actual != ctx || sql.String() != layoutTitleSQL("1000") {
					t.Fatal(sql)
				}
				queries++
				return layoutTitleRows("1000", ""), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			stop := errors.New("rewrite configuration failure")
			wanted := error(stop)
			callback := func() (legacy.Text, error) { return nil, stop }
			if mode == "missing-settings" {
				broken := f
				broken.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
				broken.WAPSettings = nil
				callback = broken.referenceBookRewrite
				wanted = auth.ErrWAPReferenceChromePending
			}
			p := f.wapRendering(ctx).ForReferenceBBSTitles(callback)
			got, err := p.Convert(x("[bbs=874_2_1_0_2]"), wapUBBVIPContext20261108())
			if got != nil || !errors.Is(err, wanted) || !errors.Is(err, auth.ErrWAPTitlePending) || queries != 1 {
				t.Fatal("configuration failure became partial success", got, err, queries)
			}
		})
	}
}

func TestWAPReferenceTitleLinksBBSTopicConvertRetainsOriginalQuery(t *testing.T) {
	x := legacy.TextFromString
	f := runtimeWAPRender(t)
	ctx := context.Background()
	queries := 0
	const sqlText = "select top 2 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and   topic=874  order by id desc "
	owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
		if actual != ctx || !slices.Equal(sql, x(sqlText)) {
			t.Fatal("bbstopic alias changed its original query", sql)
		}
		queries++
		return layoutTitleRows("1000", ""), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	p := f.wapRendering(ctx).ForReferenceBBSTitles(func() (legacy.Text, error) { return x("1"), nil })
	got, err := p.Convert(x("[bbstopic=874_2_1_0_2]"), wapUBBVIPContext20261108())
	if err != nil || got.String() != referenceTitleExpected("", true) || queries != 1 {
		t.Fatal("bbstopic did not use effective BBS link module", got, err, queries)
	}
}
