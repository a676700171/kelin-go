package httpapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type layoutTitleConnection struct {
	auth.WAPToolConnection
	read func(context.Context, legacy.Text) (*auth.WAPTitleDataset, error)
}

func (c *layoutTitleConnection) QueryTitle(ctx context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
	return c.read(ctx, sql)
}

func layoutTitleRows(site, prefix string) *auth.WAPTitleDataset {
	t := legacy.TextFromString
	return &auth.WAPTitleDataset{Tables: [][]map[string]legacy.Text{{
		{"userid": t(site), "book_classid": t("874"), "id": t("9"), "book_title": t(prefix + "first"), "book_date": t("2026/11/9 13:14:15"), "classname": t("community")},
		{"userid": t(site), "book_classid": t("874"), "id": t("8"), "book_title": t(prefix + "second"), "book_date": t("2026/12/10 6:07:08"), "classname": t("community")},
	}}}
}

func layoutTitleLink(ver, site, id string, resolved bool) string {
	href := "http://site.test/bbs/book_view.aspx?siteid=" + site + "&amp;classid=874&amp;id=" + id
	if ver == "0" {
		return `<a href="javascript:alert('UBB` + "\u94fe\u63a5\uff1a" + href + `&amp;sid=token')">`
	}
	sid := "[sid]"
	if resolved {
		sid = "token"
	}
	return `<a href="` + href + `&amp;sid=` + sid + `">`
}

func layoutTitleExpected(ver, site, prefix string, layout, resolved bool) string {
	row := func(id, title, fullDate, shortDate string) string {
		link := layoutTitleLink(ver, site, id, resolved)
		if layout {
			return link + title + ` <span class="right">` + shortDate + "</span></a>"
		}
		return link + title + "</a>(" + fullDate + ")"
	}
	return row("9", prefix+"first", "2026-11-09", "11-09") + "<br/>" + row("8", prefix+"second", "2026-12-10", "12-10")
}

func layoutTitleSQL(site string) string {
	return "select top 2 userid,book_classid,id,book_title,book_date,classname from wap_bbs_view where ischeck=0 and userid=" + site + " and  book_classid=874  order by id desc "
}

func TestWAPLayoutTitleRealConversionKeepsOldLinksAndDefaultDate(t *testing.T) {
	for _, ver := range []string{"0", "1", "4", "5"} {
		t.Run(ver, func(t *testing.T) {
			f := runtimeWAPRender(t)
			ctx := context.Background()
			queries := []string{}
			owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if actual != ctx {
					t.Fatal("title query lost the request context")
				}
				queries = append(queries, sql.String())
				return layoutTitleRows("1000", ""), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			w := wapUBBVIPContext20261108()
			w.Ver = legacy.TextFromString(ver)
			plain := f.wapRendering(ctx)
			layout := plain.ForLayout()
			for _, useLayout := range []bool{true, false, true} {
				p := plain
				if useLayout {
					p = layout
				}
				got, err := p.Convert(legacy.TextFromString("[bbs=874_2_1_0_2]"), w)
				want := layoutTitleExpected(ver, "1000", "", useLayout, true)
				if err != nil || got.String() != want {
					t.Fatal("real conversion changed the legacy link/SID or date profile", useLayout, got.String(), want, err)
				}
			}
			if !reflect.DeepEqual(queries, []string{layoutTitleSQL("1000"), layoutTitleSQL("1000"), layoutTitleSQL("1000")}) || plain.Title.LayoutDate || plain.Mid.CacheKeyPrefix != nil {
				t.Fatal("layout changed SQL or mutated the default renderer", queries)
			}
		})
	}
}

func TestWAPLayoutTitleOtherModesAndLiteralSelectorsRemainOriginal(t *testing.T) {
	for _, mode := range []string{"0", "1", "3", "4", "02", "+2"} {
		t.Run(mode, func(t *testing.T) {
			f := runtimeWAPRender(t)
			w := wapUBBVIPContext20261108()
			in := auth.WAPTitleInput{Ver: w.Ver, Lang: w.Lang, Definition: legacy.TextFromString("bbs=874_2_1_0_" + mode), UserID: w.UserID, HTTPStart: w.HTTPStart, SiteID: w.SiteID, ClassID: w.ClassID, SID: w.SID, WML: w}
			p := f.wapRendering(context.Background())
			queries := []string{}
			p.Title.Query = func(sql legacy.Text) (*auth.WAPTitleDataset, error) {
				queries = append(queries, sql.String())
				return layoutTitleRows("1000", ""), nil
			}
			original, err := auth.GetWAPTitle(in, p.Title)
			changed, layoutErr := auth.GetWAPTitle(in, p.ForLayout().Title)
			if err != nil || layoutErr != nil || !reflect.DeepEqual(original, changed) || strings.Contains(changed.String(), `<span class="right">`) || len(queries) != 2 || queries[0] != queries[1] {
				t.Fatal("layout date changed another mode or its SQL", mode, original, changed, queries, err, layoutErr)
			}
			if mode == "02" || mode == "+2" {
				if len(original) != 0 {
					t.Fatal("literal numeric selector was normalized to mode 2", mode, original)
				}
				return
			}
			link1, link2 := layoutTitleLink("4", "1000", "9", false), layoutTitleLink("4", "1000", "8", false)
			want := " " + link1 + "first</a><br/>" + link2 + "second</a>"
			switch mode {
			case "1":
				column := "\uff3b" + `<a href="http://site.test/wapindex.aspx?siteid=1000&amp;classid=874&amp;sid=[sid]">community</a>` + "\uff3d"
				want = column + link1 + "first</a><br/>" + column + link2 + "second</a>"
			case "3":
				want = "\uff3b11-09\uff3d" + link1 + "first</a><br/>\uff3b12-10\uff3d" + link2 + "second</a>"
			case "4":
				want = "1." + link1 + "first</a><br/>2." + link2 + "second</a>"
			}
			if original.String() != want {
				t.Fatal("unchanged mode lost its original output", mode, original.String(), want)
			}
		})
	}
}

func TestWAPLayoutTitleExportedAPIPreservesRowFailureOrder(t *testing.T) {
	for _, layout := range []bool{false, true} {
		for _, failure := range []string{"none", "parse", "format", "image", "parse-pending", "format-pending", "image-pending"} {
			t.Run(fmt.Sprintf("layout=%t/%s", layout, failure), func(t *testing.T) {
				f := runtimeWAPRender(t)
				w := wapUBBVIPContext20261108()
				p := f.wapRendering(context.Background())
				if layout {
					p = p.ForLayout()
				}
				events := []string{}
				steps := p.Title
				steps.Query = func(sql legacy.Text) (*auth.WAPTitleDataset, error) {
					if sql.String() != layoutTitleSQL("1000") {
						t.Fatal("date profile changed SQL", sql)
					}
					events = append(events, "query")
					return layoutTitleRows("1000", ""), nil
				}
				steps.ObserveCell = func(row int, field string, value legacy.Text) error {
					events = append(events, fmt.Sprintf("%d:%s", row, field))
					return nil
				}
				fail := legacy.ErrCLRFormat
				if strings.HasSuffix(failure, "-pending") {
					fail = auth.ErrWAPTitlePending
				}
				steps.ShowImage = func(value, size, module legacy.Text) (legacy.Text, error) {
					events = append(events, "image:"+value.String())
					if value.String() == "second" && strings.HasPrefix(failure, "image") {
						return nil, fail
					}
					return p.Title.ShowImage(value, size, module)
				}
				steps.ParseDate = func(value legacy.Text) (time.Time, error) {
					events = append(events, "parse:"+value.String())
					if strings.Contains(value.String(), "/12/") && strings.HasPrefix(failure, "parse") {
						return time.Time{}, fail
					}
					return p.Title.ParseDate(value)
				}
				steps.FormatDate = func(format string, value time.Time) (legacy.Text, error) {
					events = append(events, "format:"+format+":"+value.Format("2006-01-02"))
					if value.Month() == time.December && strings.HasPrefix(failure, "format") {
						return nil, fail
					}
					return p.Title.FormatDate(format, value)
				}
				in := auth.WAPTitleInput{Ver: w.Ver, Lang: w.Lang, Definition: legacy.TextFromString("bbs=874_2_1_0_2"), UserID: w.UserID, HTTPStart: w.HTTPStart, SiteID: w.SiteID, ClassID: w.ClassID, SID: w.SID, WML: w}
				got, err := auth.GetWAPTitle(in, steps)
				want := layoutTitleExpected("4", "1000", "", layout, false)
				if strings.HasSuffix(failure, "-pending") {
					if got != nil || !errors.Is(err, auth.ErrWAPTitlePending) {
						t.Fatal("missing date/image dependency became partial success", got, err)
					}
				} else {
					if failure != "none" {
						want = strings.Split(want, "<br/>")[0] + "<br/>"
					}
					if err != nil || got.String() != want {
						t.Fatal("local row failure changed prior output or committed partial row", got.String(), want, err)
					}
				}
				format := "{0:yyyy-MM-dd}"
				if layout {
					format = "{0:MM-dd}"
				}
				wantEvents := []string{"query", "0:userid", "0:book_classid", "0:id", "0:book_title", "image:first", "0:book_date", "parse:2026/11/9 13:14:15", "format:" + format + ":2026-11-09", "1:userid", "1:book_classid", "1:id", "1:book_title", "image:second"}
				if !strings.HasPrefix(failure, "image") {
					wantEvents = append(wantEvents, "1:book_date", "parse:2026/12/10 6:07:08")
					if !strings.HasPrefix(failure, "parse") {
						wantEvents = append(wantEvents, "format:"+format+":2026-12-10")
					}
				}
				if !reflect.DeepEqual(events, wantEvents) {
					t.Fatal("cell/image/parse/format evaluation order changed", events, wantEvents)
				}
			})
		}
	}
}

func TestWAPLayoutTitleForLayoutCopiesFlagsAndIsIdempotent(t *testing.T) {
	t.Run("value-copy", func(t *testing.T) {
		f := runtimeWAPRender(t)
		plain := f.wapRendering(context.Background())
		plain.Mid.CacheKeyPrefix = legacy.TextFromString("original:")
		layout := plain.ForLayout()
		twice := layout.ForLayout()
		if plain.Title.LayoutDate || plain.LayoutChrome || plain.Extend.PreserveLayoutNewlines || plain.Mid.CacheKeyPrefix.String() != "original:" {
			t.Fatal("ForLayout mutated its source value")
		}
		for _, p := range []auth.WAPRenderSteps{layout, twice} {
			if !p.Title.LayoutDate || !p.LayoutChrome || !p.Extend.PreserveLayoutNewlines || p.Mid.CacheKeyPrefix.String() != "layout:" || p.Cache != plain.Cache || reflect.ValueOf(p.Title.Query).Pointer() != reflect.ValueOf(plain.Title.Query).Pointer() {
				t.Fatal("ForLayout changed its query/cache owner or stacked profile prefixes")
			}
		}
	})
}

func TestWAPLayoutTitleCacheProfilesStaySeparateAndClearTogether(t *testing.T) {
	for _, firstLayout := range []bool{false, true} {
		t.Run(fmt.Sprintf("layout-first=%t", firstLayout), func(t *testing.T) {
			f := runtimeWAPRender(t)
			ctx := context.Background()
			prefix, calls := "", 0
			owner := &layoutTitleConnection{read: func(actual context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
				if actual != ctx {
					t.Fatal("cache miss changed the original connection context")
				}
				calls++
				site := "1000"
				if sql.String() == layoutTitleSQL("2000") {
					site = "2000"
				} else if sql.String() != layoutTitleSQL(site) {
					t.Fatal("profile cache changed original query", sql)
				}
				return layoutTitleRows(site, prefix), nil
			}}
			if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
				t.Fatal(err)
			}
			if err := f.WAPCache.Fields().SetText("enabled", legacy.TextFromString("1")); err != nil {
				t.Fatal(err)
			}
			plain := f.wapRendering(ctx)
			layout := plain.ForLayout()
			const tag = "[bbs=874_2_1_0_2]"
			check := func(site, expectedPrefix string) {
				t.Helper()
				for _, useLayout := range []bool{firstLayout, !firstLayout} {
					p := plain
					if useLayout {
						p = layout
					}
					w := wapUBBVIPContext20261108()
					w.SiteID = legacy.TextFromString(site)
					got, err := p.Convert(legacy.TextFromString(tag), w)
					want := layoutTitleExpected("4", site, expectedPrefix, useLayout, true)
					if err != nil || got.String() != want {
						t.Fatal("profile/site cache contaminated output", site, useLayout, got.String(), want, err)
					}
				}
			}
			check("1000", "")
			check("2000", "")
			check("1000", "")
			if calls != 4 {
				t.Fatal("same-profile hits queried or profiles shared an entry", calls)
			}
			for _, useLayout := range []bool{false, true} {
				key := "1000" + tag
				if useLayout {
					key = "layout:" + key
				}
				cached, err := f.WAPCache.LookupTemp(legacy.TextFromString(key))
				if err != nil || cached.String() != layoutTitleExpected("4", "1000", "", useLayout, false) {
					t.Fatal("cache key lost exact original site/token suffix", key, cached, err)
				}
			}
			prefix = "site-new-"
			if err := f.WAPCache.Clear(auth.SIDCacheTemp, "1000"); err != nil {
				t.Fatal(err)
			}
			check("2000", "")
			check("1000", prefix)
			if calls != 6 {
				t.Fatal("site clear did not invalidate both profiles or cleared another site", calls)
			}
			prefix = "all-new-"
			if err := f.WAPCache.Clear(auth.SIDCacheTemp, "0"); err != nil {
				t.Fatal(err)
			}
			check("1000", prefix)
			check("2000", prefix)
			check("1000", prefix)
			if calls != 10 {
				t.Fatal("global clear did not invalidate both profiles or later hits queried", calls)
			}
		})
	}
}
