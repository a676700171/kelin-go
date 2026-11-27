package auth

import (
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceRandomAssertSQL(t *testing.T, in WAPTitleInput, p WAPTitleSteps, want string) {
	t.Helper()
	var queries []legacy.Text
	p.Query = func(sql legacy.Text) (*WAPTitleDataset, error) {
		queries = append(queries, slices.Clone(sql))
		return nil, nil
	}
	got, err := GetWAPTitle(in, p)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty dataset result = %v, %v; want non-null empty text", got, err)
	}
	if len(queries) != 1 {
		t.Fatalf("query calls = %d; want exactly one", len(queries))
	}
	if !slices.Equal(queries[0], legacy.TextFromString(want)) {
		t.Fatalf("SQL = %q\nwant  %q", queries[0].String(), want)
	}
}

func TestWAPReferenceBBSTitleRandomSelectorsCountModeAndVersion(t *testing.T) {
	// Expected SQL retains the original outer count and literal whitespace.
	for _, tc := range []struct {
		name, module, selector, predicate string
	}{
		{"single", "bbs", "874", " and  book_classid=874"},
		{"all", "bbs", "0", ""},
		{"range", "bbs", "874-876", " and    (book_classid > 873 and  book_classid < 877) "},
		{"list", "bbs", "874|876", " and  book_classid in (874,876) "},
		{"topic", "bbstopic", "874", " and   topic=874"},
		{"all-topics", "bbstopic", "0", " and topic>0 "},
	} {
		for _, mode := range []string{"0", "2"} {
			for _, count := range []string{"0", "1", "10", "25", "99", "010"} {
				for _, ver := range []string{"3", "0", "touch"} {
					t.Run(fmt.Sprintf("%s/mode%s/count%s/ver%s", tc.name, mode, count, ver), func(t *testing.T) {
						in, p, _ := referenceTitleFixture(t, tc.module+"="+tc.selector+"_"+count+"_5_0_"+mode)
						in.Ver = legacy.TextFromString(ver)
						p = (WAPRenderSteps{Title: p}).ForReferenceBBSTitles(nil).Title
						columns, table := "userid,book_classid,id,book_title", "wap_bbs"
						if mode == "2" && tc.module == "bbs" {
							columns += ",book_date,classname"
							table = "wap_bbs_view"
						}
						want := " select top " + count + " * from (select top 100 " + columns + " from " + table +
							" where ischeck=0 and userid=1000" + tc.predicate + " order by id desc) t order by newid() "
						referenceRandomAssertSQL(t, in, p, want)
					})
				}
			}
		}
	}
}

func TestWAPReferenceBBSTitleRandomSortIsLiteral(t *testing.T) {
	const ordinary = "select top 10 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874  order by id desc "
	const random20 = " select top 10 * from (select top 20 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "
	const random50 = " select top 10 * from (select top 50 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "
	const random100 = " select top 10 * from (select top 100 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "
	for _, tc := range []struct{ name, sort, old, reference string }{
		{"exact-five", "5", random50, random100},
		{"leading-zero", "05", random20, random20},
		{"leading-plus", "+5", random20, random20},
		{"empty", "", random20, random20},
		{"nonnumeric", "default", random20, random20},
		{"zero", "0", random20, random20},
		{"default", "20", random20, random20},
		{"latest", "1", ordinary, ordinary},
	} {
		for _, reference := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/reference%t", tc.name, reference), func(t *testing.T) {
				in, p, _ := referenceTitleFixture(t, "bbs=874_10_"+tc.sort+"_0_0")
				want := tc.old
				if reference {
					p = (WAPRenderSteps{Title: p}).ForReferenceBBSTitles(nil).Title
					want = tc.reference
				}
				referenceRandomAssertSQL(t, in, p, want)
			})
		}
	}
}

func TestWAPReferenceBBSTitleRandomProfileCopiesAndNilRewrite(t *testing.T) {
	in, p, events := referenceTitleFixture(t, "bbs=874_10_5_0_0")
	base := WAPRenderSteps{Title: p}
	layout := base.ForLayout()
	rewriteCalls := 0
	reference := base.ForReferenceBBSTitles(func() (legacy.Text, error) {
		rewriteCalls++
		return legacy.TextFromString("1"), nil
	})
	nilReference := base.ForReferenceBBSTitles(nil)
	if base.Title.ReferenceBBSRandomPool || layout.Title.ReferenceBBSRandomPool ||
		!reference.Title.ReferenceBBSRandomPool || !nilReference.Title.ReferenceBBSRandomPool {
		t.Fatal("random pool leaked into the original/layout profile or depended on a rewrite callback")
	}
	if base.Title.ReferenceBBSLinks == nil || layout.Title.ReferenceBBSLinks == nil ||
		reference.Title.ReferenceBBSLinks == nil || nilReference.Title.ReferenceBBSLinks != nil {
		t.Fatal("profile construction changed callback presence outside its returned copy")
	}
	const oldSQL = " select top 10 * from (select top 50 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "
	const referenceSQL = " select top 10 * from (select top 100 userid,book_classid,id,book_title from wap_bbs where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "
	for _, tc := range []struct {
		name string
		p    WAPTitleSteps
		want string
	}{
		{"original-before", base.Title, oldSQL},
		{"reference-with-callback", reference.Title, referenceSQL},
		{"layout-after-reference", layout.Title, oldSQL},
		{"original-after-reference", base.Title, oldSQL},
		{"reference-without-callback", nilReference.Title, referenceSQL},
	} {
		t.Run(tc.name, func(t *testing.T) { referenceRandomAssertSQL(t, in, tc.p, tc.want) })
	}
	if rewriteCalls != 0 || len(*events) != 0 {
		t.Fatalf("profile construction/SQL assembly invoked a row dependency: rewrite=%d, events=%v", rewriteCalls, *events)
	}
}

func TestWAPReferenceBBSTitleRandomOtherModulesKeepOriginalSQL(t *testing.T) {
	// GetTitle2's later TOP-to-99 rewrite belongs to its class branch. This
	// BBS-only profile must not activate that separate branch in old GetTitle.
	for _, tc := range []struct{ name, definition, want string }{
		{"class", "class=874_10_5_0_0", " select top 10 * from (select top 50 userid,book_classid,id,book_title from wap_class where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "},
		{"class-view", "class=874_10_5_0_2", " select top 10 * from (select top 50 userid,book_classid,id,book_title,book_date,classname from wap_class_view where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "},
		{"article", "article=874_10_5_0_2", " select top 10 * from (select top 50 userid,book_classid,id,book_title,book_date,classname from wap_book_view where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "},
		{"download", "download=874_10_5_0_0", " select top 10 * from (select top 50 * from wap_download_view where ischeck=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "},
		{"link", "link=874_10_5_0_0", " select top 10 * from (select top 50 userid,book_classid,id,book_title from wap_link where ishidden=0 and userid=1000 and  book_classid=874 order by id desc) t order by newid() "},
		{"yuehui", "yuehui=874_10_5_0_0", "select top 10 * from (select top 50 siteid as userid,classid as book_classid,id,yh_title as book_title from wap_yuehui where ischeck=0 and siteid=1000 and  classid=874 order by id desc) t order by newid() "},
	} {
		for _, profile := range []string{"original", "layout", "reference"} {
			t.Run(tc.name+"/"+profile, func(t *testing.T) {
				in, p, _ := referenceTitleFixture(t, tc.definition)
				render := WAPRenderSteps{Title: p}
				switch profile {
				case "layout":
					p = render.ForLayout().Title
				case "reference":
					p = render.ForReferenceBBSTitles(nil).Title
				}
				referenceRandomAssertSQL(t, in, p, tc.want)
			})
		}
	}
}

func TestWAPReferenceBBSTitleRandomLargeCountKeepsOriginalSpecial(t *testing.T) {
	for _, tc := range []struct{ module, selector, count, parsed, sort, mode string }{
		{"bbs", "874", "100", "100", "5", "0"},
		{"bbs", "874", "101", "101", "5", "2"},
		{"bbs", "874-876", "0100", "100", "05", "0"},
		{"bbs", "874|876", "1000", "1000", "", "2"},
		{"bbstopic", "0", "100", "100", "5", "0"},
		{"class", "874", "100", "100", "5", "2"},
	} {
		for _, profile := range []string{"original", "layout", "reference"} {
			t.Run(fmt.Sprintf("%s/%s/%s/%s/%s", tc.module, tc.selector, tc.count, tc.sort, profile), func(t *testing.T) {
				in, p, _ := referenceTitleFixture(t, tc.module+"="+tc.selector+"_"+tc.count+"_"+tc.sort+"_0_"+tc.mode)
				in.Ver = legacy.TextFromString("0")
				render := WAPRenderSteps{Title: p}
				if profile == "layout" {
					p = render.ForLayout().Title
				} else if profile == "reference" {
					p = render.ForReferenceBBSTitles(func() (legacy.Text, error) {
						t.Fatal("large-count delegation reached the row rewrite callback")
						return nil, nil
					}).Title
				}
				p.Query = func(legacy.Text) (*WAPTitleDataset, error) {
					t.Fatal("large-count delegation reached the ordinary SQL query")
					return nil, nil
				}
				calls := 0
				p.Special = func(name string, values []legacy.Text) (legacy.Text, error) {
					calls++
					want := []string{tc.module, tc.selector, tc.parsed, tc.sort, "0", "1000"}
					if name != "a6" || len(values) != len(want) {
						t.Fatalf("special = %s, %v; want a6 with %d arguments", name, values, len(want))
					}
					for i, value := range want {
						if !slices.Equal(values[i], legacy.TextFromString(value)) {
							t.Fatalf("special argument %d = %q; want %q", i, values[i].String(), value)
						}
					}
					return legacy.TextFromString("delegated"), nil
				}
				got, err := GetWAPTitle(in, p)
				if err != nil || !slices.Equal(got, legacy.TextFromString("delegated")) || calls != 1 {
					t.Fatalf("large-count result = %v, %v, calls=%d; want original delegated result", got, err, calls)
				}
			})
		}
	}
}
