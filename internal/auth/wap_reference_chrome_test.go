package auth

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These are source-derived branch tests, not a captured CLR output oracle.
func referenceChromeTestSteps() (*WAPWMLContext, WAPReferenceChromeSteps) {
	x := legacy.TextFromString
	w := &WAPWMLContext{Site: new(int), Class: new(int), CSS: x(""), GlobalTop: x(""), GlobalDown: x(""), URL: x("bbs/book_view.aspx"), HTTPStart: x("https://site/"), ClassID: x("873"), Title: x("Page"), Ver: x("2")}
	p := WAPReferenceChromeSteps{
		IndexOf:    func(v, n legacy.Text) (int, error) { return strings.Index(v.String(), n.String()), nil },
		StartsWith: func(v, n legacy.Text) (bool, error) { return strings.HasPrefix(v.String(), n.String()), nil },
		SiteNumber: func(any, string) (int64, error) { return 0, nil },
		SiteText: func(_ any, n string) (legacy.Text, error) {
			switch n {
			case "sitename":
				return x("Site"), nil
			case "Version":
				return x("version"), nil
			default:
				return nil, nil
			}
		},
		ClassName:   func(any) (legacy.Text, error) { return x("Board"), nil },
		SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return x(""), nil },
		KillNone:    func() (legacy.Text, error) { return x("0"), nil },
		Day:         func() (legacy.Text, error) { return x("20261109"), nil },
		ToWML:       func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) { return v, nil },
	}
	return w, p
}

func TestWAPReferenceChromeCustomFastPaths(t *testing.T) {
	x := legacy.TextFromString
	for _, top := range []bool{true, false} {
		for _, value := range []legacy.Text{nil, x("RAW[custom]")} {
			w := &WAPWMLContext{Site: new(int), GlobalTop: value, GlobalDown: value}
			calls := 0
			p := WAPReferenceChromeSteps{SiteNumber: func(_ any, n string) (int64, error) {
				if top && n != "sex" || !top && n != "age" {
					t.Fatal(n)
				}
				return 1, nil
			}, ToWML: func(v legacy.Text, current *WAPWMLContext) (legacy.Text, error) {
				calls++
				if current != w || v.String() != value.String() {
					t.Fatal("changed custom frame")
				}
				return v, nil
			}}
			var b *WAPTextBuffer
			var err error
			if top {
				b, err = ShowWAPReferenceTop(nil, w, p)
			} else {
				b, err = ShowWAPReferenceDown(w, p)
			}
			if err != nil || b == nil || b.Text == nil || b.Text.String() != value.String() || calls != 1 || w.Ver != nil {
				t.Fatal(b, err, calls, w.Ver)
			}
		}
	}
}

func TestWAPReferenceChromeHTMLDefaultsAndDays(t *testing.T) {
	w, p := referenceChromeTestSteps()
	w.Ver = nil
	days := 0
	p.Day = func() (legacy.Text, error) { days++; return legacy.TextFromString(fmt.Sprintf("day%d", days)), nil }
	b, err := ShowWAPReferenceTop(legacy.TextFromString("\uff3bTitle\uff3d"), w, p)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"<!DOCTYPE html><html>", `content="width=device-width; initial-scale=1.0; minimum-scale=1.0; maximum-scale=1.0"`, "<meta name=\"keywords\" content=\"\" />\r\n", "<meta name=\"description\" content=\"\" />\r\n", `<meta name="author" content="Site site" />`, `default.css?v=day1`, `common.js?v=day2`, `<title>[Title]_Board_Site</title>`} {
		if !strings.Contains(b.Text.String(), part) {
			t.Fatal("missing", part, b.Text.String())
		}
	}
	if days != 2 || w.Ver.String() != "2" {
		t.Fatal(days, w.Ver)
	}
}

func TestWAPReferenceChromeMetadataNullEmptyAndPartialCatch(t *testing.T) {
	x := legacy.TextFromString
	for _, empty := range []bool{true, false} {
		w, p := referenceChromeTestSteps()
		original := p.SiteText
		p.SiteText = func(v any, n string) (legacy.Text, error) {
			if n == "keywords" || n == "descriptions" {
				if empty {
					return x(""), nil
				}
				return nil, nil
			}
			return original(v, n)
		}
		b, err := ShowWAPReferenceTop(x("Title"), w, p)
		if err != nil {
			t.Fatal(err)
		}
		want := `<meta name="keywords" content="" />`
		if empty {
			want = `<meta name="keywords" content="Page Board" />`
		}
		if !strings.Contains(b.Text.String(), want) {
			t.Fatal(empty, b.Text.String())
		}
	}
	w, p := referenceChromeTestSteps()
	original := p.SiteText
	p.SiteText = func(v any, n string) (legacy.Text, error) {
		if n == "descriptions" {
			return nil, errors.New("source getter failure")
		}
		return original(v, n)
	}
	b, err := ShowWAPReferenceTop(x("Title"), w, p)
	if err != nil || !strings.Contains(b.Text.String(), `<meta name="keywords"`) || strings.Contains(b.Text.String(), `<meta name="author"`) || !strings.Contains(b.Text.String(), `common.js`) {
		t.Fatal(b, err)
	}
	p.SiteText = func(any, string) (legacy.Text, error) { return nil, ErrWAPLoadBodyPending }
	p.IsPending = func(err error) bool { return errors.Is(err, ErrWAPLoadBodyPending) }
	if _, err := ShowWAPReferenceTop(x("Title"), w, p); !errors.Is(err, ErrWAPLoadBodyPending) {
		t.Fatal(err)
	}
	p.SiteText = nil
	if _, err := ShowWAPReferenceTop(x("Title"), w, p); !errors.Is(err, ErrWAPReferenceChromePending) {
		t.Fatal(err)
	}
}

func TestWAPReferenceChromeTitleSuffixBranches(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ url, cls, suffix, want string }{
		{"bbs/book_view.aspx", "873", "", "T_Board_Site"}, {"bbs/view.aspx", "873", "Other", "T_Board_Other"},
		{"bbs/view.aspx", "873", " ", "T"}, {"bbs/list.aspx", "0", "", "T_Site"},
		{"wapindex.aspx", "0", "", "T"}, {"wapindex.aspx", "873", "", "T_Site"},
		{"view.aspx", "873", "", "T"}, {"bbs/Book_View.aspx", "873", "", "T"},
	} {
		t.Run(tc.url+tc.cls+tc.suffix, func(t *testing.T) {
			w, p := referenceChromeTestSteps()
			w.URL, w.ClassID = x(tc.url), x(tc.cls)
			p.SiteDefault = func(v legacy.Text, n int32) (legacy.Text, error) {
				if v.String() != "version" || n != 58 {
					t.Fatal(v, n)
				}
				return x(tc.suffix), nil
			}
			b, err := ShowWAPReferenceTop(x("T"), w, p)
			if err != nil || !strings.Contains(b.Text.String(), "<title>"+tc.want+"</title>") {
				t.Fatal(b, err)
			}
		})
	}
}

func TestWAPReferenceChromeTimerAndWMLOverflow(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ ver, url, timer, want string }{
		{"1", "next", "9223372036854775807", `ontimer="https://site/next" title="T"><timer value="-10"`},
		{"1", "httpish", "1", `ontimer="httpish" title="T"><timer value="10"`},
		{"2", "HTTPS://other/", "bad", `content="bad;url=https://site/HTTPS://other/"`},
	} {
		w, p := referenceChromeTestSteps()
		w.Ver, w.URL, w.Timer, w.SID = x(tc.ver), x(tc.url), x(tc.timer), x("SECRET-SID")
		b, err := ShowWAPReferenceTop(x("T"), w, p)
		if err != nil || !strings.Contains(b.Text.String(), tc.want) || strings.Contains(b.Text.String(), "SECRET-SID") {
			t.Fatal(b, err)
		}
	}
	w, p := referenceChromeTestSteps()
	w.Ver, w.Timer = x("1"), x("bad")
	p.KillNone = nil
	p.Day = nil
	if _, err := ShowWAPReferenceTop(x("T"), w, p); err == nil {
		t.Fatal("invalid long.Parse accepted")
	}
}

func TestWAPReferenceChromeCSSAndGlobalConversion(t *testing.T) {
	x := legacy.TextFromString
	w, p := referenceChromeTestSteps()
	w.CSS = x("[css]viewport default.css")
	w.GlobalTop = x("  [head]  ")
	w.GlobalDown = x("  [tail]  ")
	var got []string
	p.ToWML = func(v legacy.Text, current *WAPWMLContext) (legacy.Text, error) {
		if current != w {
			t.Fatal("clone")
		}
		got = append(got, v.String())
		if strings.Contains(v.String(), "css") {
			return x("a<br/>b"), nil
		}
		return v, nil
	}
	b, err := ShowWAPReferenceTop(x("T"), w, p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.Text.String(), "default.css") != 0 || !strings.Contains(b.Text.String(), "a\r\nb") || strings.Contains(b.Text.String(), `name="viewport"`) {
		t.Fatal(b.Text.String())
	}
	d, err := ShowWAPReferenceDown(w, p)
	if err != nil || d.Text.String() != "  [tail]  \n</body>\n</html>" {
		t.Fatal(d, err)
	}
	if strings.Join(got, "|") != "[css]viewport default.css|[head]|  [tail]  " {
		t.Fatal(got)
	}
	w.CSS = x(".btBox")
	w.GlobalTop = x("")
	p.ToWML = nil
	if _, err := ShowWAPReferenceTop(x("T"), w, p); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceChromeRandomAndReachedNulls(t *testing.T) {
	x := legacy.TextFromString
	w, p := referenceChromeTestSteps()
	p.KillNone = func() (legacy.Text, error) { return x("1"), nil }
	called := 0
	p.NewRandom = func() (WAPChromeRandom, error) {
		called++
		return chromeTestRandom(func(a, b int) (int, error) {
			if a != 5000 || b != 99999 {
				t.Fatal(a, b)
			}
			return 12345, nil
		}), nil
	}
	if _, err := ShowWAPReferenceTop(x("T"), w, p); err != nil || called != 1 {
		t.Fatal(err, called)
	}
	w.Ver = x("1")
	p.NewRandom = nil
	p.KillNone = nil
	if _, err := ShowWAPReferenceTop(x("T"), w, p); err != nil {
		t.Fatal(err)
	}
	w.GlobalTop = nil
	if _, err := ShowWAPReferenceTop(x("T"), w, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := ShowWAPReferenceDown(nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPReferenceChromeMetadataCapturesTitleBeforeGetter(t *testing.T) {
	x := legacy.TextFromString
	w, p := referenceChromeTestSteps()
	prior := p.SiteText
	p.SiteText = func(v any, name string) (legacy.Text, error) {
		if name == "keywords" || name == "descriptions" {
			return x(""), nil
		}
		return prior(v, name)
	}
	p.ClassName = func(any) (legacy.Text, error) { w.Title = x("Changed"); return x("Board"), nil }
	b, err := ShowWAPReferenceTop(x("T"), w, p)
	if err != nil || !strings.Contains(b.Text.String(), `<meta name="keywords" content="Page Board" />`) || !strings.Contains(b.Text.String(), `<meta name="description" content="Changed Board Site site" />`) {
		t.Fatal(b, err)
	}
}
