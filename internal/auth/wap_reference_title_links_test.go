package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func referenceTitleFixture(t *testing.T, definition string) (WAPTitleInput, WAPTitleSteps, *[]string) {
	t.Helper()
	text := legacy.TextFromString
	culture := testRuntimeWAPCulture(t)
	events := []string{}
	row := map[string]legacy.Text{"id": text("9"), "book_title": text("title"), "book_date": text("2026-11-09"), "book_img": text("pic.png"), "classname": text("board"), "book_classid": text("874"), "userid": text("1000")}
	in := WAPTitleInput{Definition: text(definition), Ver: text("3"), HTTPStart: text("http://site.test/"), SiteID: text("1000"), SID: text("token")}
	p := WAPTitleSteps{
		IndexOf: culture.IndexOf, IndexOfFrom: culture.IndexOfFrom,
		Query: func(legacy.Text) (*WAPTitleDataset, error) {
			events = append(events, "query")
			return &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{row}}}, nil
		},
		ReferenceBBSLinks: func() (legacy.Text, error) { events = append(events, "rewrite"); return text("1"), nil },
		ObserveCell:       func(_ int, name string, _ legacy.Text) error { events = append(events, name); return nil },
		ShowImage: func(v, size, module legacy.Text) (legacy.Text, error) {
			events = append(events, "image")
			return ShowWAPTitleImage(v, size, module, culture.IndexOf, legacy.CLRLowerZhCN)
		},
		ParseDate: func(legacy.Text) (time.Time, error) {
			events = append(events, "parse")
			return time.Date(2026, 11, 9, 0, 0, 0, 0, legacy.Shanghai()), nil
		},
		FormatDate: func(format string, v time.Time) (legacy.Text, error) {
			events = append(events, format)
			return FormatWAPTitleDate(format, v)
		},
	}
	return in, p, &events
}

func TestWAPReferenceBBSTitleCommonRows(t *testing.T) {
	const anchor = `<a href="http://site.test/bbs-9.html">`
	const image = `<img src="http://site.test/bbs/pic.png" alt="title"/>`
	for _, tc := range []struct {
		mode, size, want string
		fields           []string
	}{
		{"1", "0", "\uff3b" + `<a href="http://site.test/bbslist-874.html">board</a>` + "\uff3d" + anchor + "title</a>", []string{"book_classid", "classname", "id", "book_title", "image"}},
		{"2", "0", anchor + `title <span class="right">11-09</span></a>`, []string{"id", "book_title", "image", "book_date", "parse", "{0:MM-dd}"}},
		{"3", "0", "\uff3b11-09\uff3d" + anchor + "title</a>", []string{"book_date", "parse", "{0:MM-dd}", "id", "book_title", "image"}},
		{"4", "0", "1." + anchor + "title</a>", []string{"id", "book_title", "image"}},
		{"0", "0", " " + anchor + "title</a>", []string{"id", "book_title", "image"}},
		{"-1", "0", " " + anchor + "title</a>", []string{"id", "book_title", "image"}},
		{"0", "-1", " " + anchor + image + "</a>", []string{"id", "book_img", "book_title"}},
		{"0", "-2", " " + anchor + image + "</a>", []string{"id", "book_img", "book_title"}},
		{"2", "3", anchor + `tit <span class="right">11-09</span></a>`, []string{"id", "book_title", "image", "book_date", "parse", "{0:MM-dd}"}},
	} {
		t.Run(tc.mode+"/"+tc.size, func(t *testing.T) {
			in, p, events := referenceTitleFixture(t, "bbs=874_1_1_"+tc.size+"_"+tc.mode)
			got, err := GetWAPTitle(in, p)
			wantEvents := append([]string{"query", "rewrite"}, tc.fields...)
			if err != nil || !slices.Equal(got, legacy.TextFromString(tc.want)) || !reflect.DeepEqual(*events, wantEvents) {
				t.Fatal("reference common row differs", got.String(), tc.want, *events, wantEvents, err)
			}
		})
	}
}

func TestWAPReferenceBBSTitleClosedRewriteFieldOrder(t *testing.T) {
	in, p, events := referenceTitleFixture(t, "bbs=874_1_1_0_1")
	p.ReferenceBBSLinks = func() (legacy.Text, error) { *events = append(*events, "rewrite"); return nil, nil }
	got, err := GetWAPTitle(in, p)
	want := "\uff3b" + `<a href="http://site.test/wapindex.aspx?siteid=1000&amp;classid=874">board</a>` + "\uff3d" + `<a href="http://site.test/bbs/view.aspx?id=9">title</a>`
	if err != nil || !slices.Equal(got, legacy.TextFromString(want)) || !reflect.DeepEqual(*events, []string{"query", "rewrite", "userid", "book_classid", "classname", "id", "book_title", "image"}) {
		t.Fatal("closed rewrite must not revert to old SID links", got.String(), *events, err)
	}
}

func TestWAPReferenceBBSTitleDoesNotReadUnusedIDs(t *testing.T) {
	for _, module := range []string{"bbs", "bbstopic"} {
		for _, rewrite := range []string{"1", "0"} {
			t.Run(module+rewrite, func(t *testing.T) {
				in, p, _ := referenceTitleFixture(t, module+"=874_1_1_0_4")
				p.ReferenceBBSLinks = func() (legacy.Text, error) { return legacy.TextFromString(rewrite), nil }
				p.Query = func(legacy.Text) (*WAPTitleDataset, error) {
					return &WAPTitleDataset{Tables: [][]map[string]legacy.Text{{{"id": legacy.TextFromString(`9&x="raw"`), "book_title": legacy.TextFromString("title")}}}}, nil
				}
				got, err := GetWAPTitle(in, p)
				path := `bbs-9&x="raw".html`
				if rewrite != "1" {
					path = `bbs/view.aspx?id=9&x="raw"`
				}
				if err != nil || got.String() != `1.<a href="http://site.test/`+path+`">title</a>` {
					t.Fatal("unused site/class ID read or unexpected escaping", got.String(), err)
				}
			})
		}
	}
}

func TestWAPReferenceBBSTitleRowFailureCommitBoundary(t *testing.T) {
	for _, failure := range []string{"cell", "image", "parse", "format", "pending", "rewrite"} {
		t.Run(failure, func(t *testing.T) {
			in, p, _ := referenceTitleFixture(t, "bbs=874_2_1_0_2")
			query, image, parse, format := p.Query, p.ShowImage, p.ParseDate, p.FormatDate
			p.Query = func(sql legacy.Text) (*WAPTitleDataset, error) {
				d, err := query(sql)
				d.Tables[0] = append(d.Tables[0], d.Tables[0][0])
				return d, err
			}
			row := 0
			p.ReferenceBBSLinks = func() (legacy.Text, error) {
				row++
				if row == 2 && failure == "rewrite" {
					return nil, legacy.ErrCLRFormat
				}
				return legacy.TextFromString("1"), nil
			}
			p.ObserveCell = func(_ int, name string, _ legacy.Text) error {
				if row == 2 && name == "id" && failure == "cell" {
					return ErrWAPTitleColumn
				}
				return nil
			}
			p.ShowImage = func(v, size, module legacy.Text) (legacy.Text, error) {
				if row == 2 && failure == "image" {
					return nil, legacy.ErrCLRFormat
				}
				if row == 2 && failure == "pending" {
					return nil, ErrWAPTitlePending
				}
				return image(v, size, module)
			}
			p.ParseDate = func(v legacy.Text) (time.Time, error) {
				if row == 2 && failure == "parse" {
					return time.Time{}, legacy.ErrCLRFormat
				}
				return parse(v)
			}
			p.FormatDate = func(f string, v time.Time) (legacy.Text, error) {
				if row == 2 && failure == "format" {
					return nil, legacy.ErrCLRFormat
				}
				return format(f, v)
			}
			got, err := GetWAPTitle(in, p)
			if failure == "pending" || failure == "rewrite" {
				if got != nil || !errors.Is(err, ErrWAPTitlePending) {
					t.Fatal("missing binding was swallowed", got, err)
				}
			} else if err != nil || got.String() != `<a href="http://site.test/bbs-9.html">title <span class="right">11-09</span></a><br/>` {
				t.Fatal("old row catch committed partial expression", got.String(), err)
			}
		})
	}
}

func TestWAPReferenceBBSTitleUnsupportedBranchesKeepOriginal(t *testing.T) {
	for _, tc := range []struct{ module, mode, ver string }{{"bbs", "02", "3"}, {"bbs", "+2", "3"}, {"bbs", "6", "3"}, {"bbs", "5", "3"}, {"bbs", "2", "0"}, {"article", "2", "3"}, {"dl", "4", "3"}} {
		t.Run(fmt.Sprintf("%s/%s/%s", tc.module, tc.mode, tc.ver), func(t *testing.T) {
			in, p, _ := referenceTitleFixture(t, tc.module+"=874_1_1_0_"+tc.mode)
			in.Ver = legacy.TextFromString(tc.ver)
			p.ReferenceBBSLinks = nil
			old, oldErr := GetWAPTitle(in, p)
			p.ReferenceBBSLinks = func() (legacy.Text, error) { t.Fatal("out-of-scope branch reached new binding"); return nil, nil }
			got, err := GetWAPTitle(in, p)
			if !reflect.DeepEqual(got, old) || !reflect.DeepEqual(err, oldErr) {
				t.Fatal("out-of-scope renderer changed", got, old, err, oldErr)
			}
		})
	}
}
