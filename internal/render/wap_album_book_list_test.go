package render

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

type albumBookListRenderFixture struct {
	*bookLockRenderFixture
	s     *auth.WAPAlbumBookListState
	p     WAPAlbumBookListRenderSteps
	items []*auth.WAPListLayoutItem
}

func newAlbumBookListRenderFixture(ver string, reference bool) *albumBookListRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", "")
	b.output = x("")
	s := auth.NewWAPAlbumBookListState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("/root/"), x("10"), x("20"), x("SID")
	s.Class = &auth.WAPClassModel{ClassID: 20, ParentID: 4, Name: x("CAP"), Position: x("right"), SiteImg: x("logo.gif"), Introduce: x("I"), DownTip: x("D")}
	s.ClassList = []*auth.WAPClassModel{{ClassID: 21, Name: x("CAT")}}
	s.Action, s.ERROR, s.LinkURL = x("search"), x("ERR"), x("PAGE")
	s.Index, s.KK, s.Total, s.CurrentPage = 5, 2, 8, 2
	s.Ad.SecondShowTop, s.Ad.SecondShowDown = x("AT"), x("AB")
	s.List = []*auth.WAPAlbumBook{{ID: 31, ClassID: 21, ClassName: x("\u5df2\u5220\u9664\u6216\u9ed8\u8ba4ID=0"), Title: x("TITLE123456"), Content: x("BODY"), Image: x("PIC.jpg"), Author: x("AUTHOR"), Clicks: 9, Date: legacy.CLRDateTimeValue{Ticks: 101}}}
	f := &albumBookListRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPAlbumBookListRenderSteps{WAPBookLockRenderSteps: b.p, ReferenceTemplate: reference,
		GetVS: func(*auth.WAPWMLContext) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "vs"})
			return x("VS"), nil
		},
		DateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "date"})
			return x("11-10 12:34"), nil
		},
		GeneralDateText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "general-date"})
			return x("2026/11/10 12:34:00"), nil
		},
		RewriteOpen: func() (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{Stage: "rewrite"})
			return x("0"), nil
		},
		StartsWith: func(a, c legacy.Text) (bool, error) {
			b.events = append(b.events, bookLockRenderEvent{"starts", []legacy.Text{slices.Clone(a), slices.Clone(c)}})
			return len(a) >= len(c) && slices.Equal(a[:len(c)], c), nil
		},
		Lower: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"lower", []legacy.Text{slices.Clone(v)}})
			return x(strings.ToLower(v.String())), nil
		},
		GetListLayout: func(items []*auth.WAPListLayoutItem, layout legacy.Text, wml *auth.WAPWMLContext, module legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"layout", []legacy.Text{slices.Clone(layout), slices.Clone(module)}})
			if items == nil || layout.String() != "6*130*0" || module.String() != "album" || wml != s.WML {
				return nil, errors.New("layout arguments")
			}
			f.items = items
			return x("GRID"), nil
		},
		IndexOf: func(source, marker legacy.Text) (int, error) {
			b.events = append(b.events, bookLockRenderEvent{"index", []legacy.Text{slices.Clone(source), slices.Clone(marker)}})
			for i := 0; i+len(marker) <= len(source); i++ {
				if slices.Equal(source[i:i+len(marker)], marker) {
					return i, nil
				}
			}
			return -1, nil
		},
	}
	f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, errors.New("title must not call GetLang") }
	f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		b.events = append(b.events, bookLockRenderEvent{"top", []legacy.Text{slices.Clone(v)}})
		return x("TOP"), nil
	}
	return f
}

func (f *albumBookListRenderFixture) stages() []string {
	var out []string
	for _, e := range f.events {
		if e.Stage != "response" && e.Stage != "write" {
			out = append(out, e.Stage)
		}
	}
	return out
}

// Fixed, independent transcriptions of the four reachable original templates.
const albumBookListFWML = "<p align=\"right\"><img src=\"/root/logo.gif\" alt=\"LOGO\"/><br/>I<br/>AT<br/>" +
	"<select name=\"sort\" value=\"20\"><option value=\"0\" onpick=\"/root/album/book_list.aspx?classid=0&amp;siteid=10&amp;sid=SID\">\u6240\u6709</option>" +
	"<option value=\"21\" onpick=\"/root/album/book_list.aspx?classid=21&amp;siteid=10&amp;sid=SID\">CAT</option></select>" +
	"-<a href=\"/root/album/admin_WAPadd.aspx?siteid=10&amp;classid=20&amp;sid=SID\">\u6211\u8981\u4e0a\u4f20</a><br/>" +
	"7.[\u9ed8\u8ba4]<a href=\"/root/album/book_view.aspx?siteid=10&amp;classid=21&amp;id=31&amp;lpage=2&amp;sid=SID\">TITLE123456</a><br/>" +
	"<img src=\"/root/album/PIC.jpg\" alt=\"load...\"/><br/>AUTHOR\u4e0a\u4f20\u4e8e11-10 12:34<br/>PAGEAB<br/>" +
	"<a href=\"/root/album/book_search.aspx?siteid=10&amp;classid=20&amp;sid=SID\">\u8fd4\u56de\u641c\u7d22</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=4&amp;sid=SID\">\u8fd4\u56de\u4e0a\u7ea7</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=0&amp;sid=SID\">\u8fd4\u56de\u9996\u9875</a>VS<br/>D</p>"

const albumBookListSWML = "<p align=\"right\"><img src=\"/root/logo.gif\" alt=\"LOGO\"/><br/>I<br/>AT<br/>" +
	"<select name=\"sort\" value=\"20\"><option value=\"0\" onpick=\"/root/album/book_list.aspx?classid=0&amp;siteid=10\">\u6240\u6709</option>" +
	"<option value=\"21\" onpick=\"/root/album/book_list.aspx?classid=21&amp;siteid=10\">CAT</option></select>" +
	"-<a href=\"/root/album/admin_WAPadd.aspx?siteid=10&amp;classid=20\">\u6211\u8981\u4e0a\u4f20</a><br/>" +
	"7.[\u9ed8\u8ba4]<a href=\"/root/album/book_view.aspx?siteid=10&amp;classid=21&amp;id=31&amp;lpage=2\">TITLE123456</a><br/>" +
	"<img src=\"/root/album/PIC.jpg\" alt=\"load...\"/><br/>AUTHOR\u4e0a\u4f20\u4e8e11-10 12:34<br/>PAGEAB<br/>" +
	"<a href=\"/root/album/book_search.aspx?siteid=10&amp;classid=20\">\u8fd4\u56de\u641c\u7d22</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=4\">\u8fd4\u56de\u4e0a\u7ea7</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>VS<br/>D</p>"

const albumBookListFHTML = "<div class=\"logo\"><img src=\"/root/logo.gif\" alt=\"LOGO\"/></div>IAT" +
	"<div class=\"subtitle\"><form name=\"f\" action=\"/root/album/book_list.aspx\" method=\"get\"><select name=\"classid\">" +
	"<option value=\"20\">20</option><option value=\"0\">0_\u6240\u6709</option><option value=\"21\">21_CAT</option></select>" +
	"<input type=\"hidden\" name=\"siteid\" value=\"10\"/><input type=\"hidden\" name=\"sid\" value=\"SID\"/><input type=\"submit\" name=\"g\" value=\"\u786e\u5b9a\"/>" +
	"-<a href=\"/root/album/admin_WAPadd.aspx?siteid=10&amp;classid=20&amp;sid=SID\">\u6211\u8981\u4e0a\u4f20</a></form></div>" +
	"<div class=\"line1\">7.[\u9ed8\u8ba4]<a href=\"/root/album/book_view.aspx?siteid=10&amp;classid=21&amp;id=31&amp;lpage=2&amp;sid=SID\">TITLE123456</a><br/>" +
	"<img src=\"/root/album/PIC.jpg\" alt=\"load...\"/><br/>AUTHOR\u4e0a\u4f20\u4e8e11-10 12:34</div>PAGEAB<div class=\"mylink\">" +
	"<a href=\"/root/album/book_search.aspx?siteid=10&amp;classid=20&amp;sid=SID\">\u8fd4\u56de\u641c\u7d22</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=4&amp;sid=SID\">\u8fd4\u56de\u4e0a\u7ea7</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=0&amp;sid=SID\">\u8fd4\u56de\u9996\u9875</a>VS</div>D"

const albumBookListSHTML = "<div class=\"logo\"><img src=\"/root/logo.gif\" alt=\"LOGO\"/></div>IAT<!--web--><div class=\"btBox\"><div class=\"bt2\">" +
	"<a href=\"/root/album/book_list.aspx?siteid=10&amp;classid=0\">\u6240\u6709\u76f8\u7247</a>" +
	"<a href=\"/root/album/admin_WAPadd.aspx?siteid=10&amp;classid=20\">\u6211\u8981\u4e0a\u4f20</a></div></div><!--listS-->GRID<!--listE-->PAGEAB" +
	"<div class=\"btBox\"><div class=\"bt1\"><a href=\"/root/album/book_search.aspx?siteid=10&amp;classid=20\">\u8fd4\u56de\u641c\u7d22</a> </div></div>" +
	"<div class=\"btBox\"><div class=\"bt2\"><a href=\"/root/wapindex.aspx?siteid=10&amp;classid=4\">\u8fd4\u56de\u4e0a\u7ea7</a> " +
	"<a href=\"/root/wapindex.aspx?siteid=10&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a></div></div>D"

func TestWAPAlbumBookListRenderCompleteTemplates(t *testing.T) {
	for _, tc := range []struct {
		name, ver, body string
		reference       bool
		stages          []string
	}{
		{"F-WML", "1", albumBookListFWML, false, []string{"top", "date", "vs", "convert", "down"}},
		{"S-WML", "1", albumBookListSWML, true, []string{"top", "date", "vs", "convert", "down"}},
		{"F-HTML", "2", albumBookListFHTML, false, []string{"top", "date", "web", "vs", "convert", "down"}},
		{"S-HTML", "2", albumBookListSHTML, true, []string{"top", "rewrite", "starts", "lower", "starts", "rewrite", "general-date", "layout", "web", "rewrite", "convert", "down"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newAlbumBookListRenderFixture(tc.ver, tc.reference)
			ended, err := RenderWAPAlbumBookList(f.s, f.p)
			want := "TOPERRC[" + tc.body + "]DOWN"
			if err != nil || ended || f.output.String() != want || !slices.Equal(f.stages(), tc.stages) {
				t.Fatalf("ended=%v err=%v\nstages=%v\nwant=%s\ngot=%s", ended, err, f.stages(), want, f.output.String())
			}
			if f.events[1].Stage != "top" || f.events[1].Values[0].String() != "CAP" {
				t.Fatal("raw class caption", f.events)
			}
			wantIndex := int64(7)
			if tc.reference && tc.ver != "1" {
				wantIndex = 5
			}
			if f.s.Index != wantIndex || f.s.KK != 2 {
				t.Fatal("counter mutation", f.s.Index, f.s.KK)
			}
			if tc.reference && tc.ver != "1" {
				v := f.items[0]
				if v.Title.String() != "TITLE123" || v.Content.String() != "BODY" || v.ImageURL.String() != "/root/album/PIC.jpg" || v.LinkURL.String() != "/root/album/view.aspx?id=31&amp;lpage=2" || v.Time.String() != "2026/11/10 12:34:00" {
					t.Fatal(v)
				}
			}
		})
	}
}

func TestWAPAlbumBookListRenderActionsAndCounterWrap(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, action := range []string{"class", "new", "hot", "search", "HOT", ""} {
				t.Run(ver+action+map[bool]string{false: "F", true: "S"}[reference], func(t *testing.T) {
					f := newAlbumBookListRenderFixture(ver, reference)
					f.s.Action = x(action)
					f.s.Index = math.MaxInt64
					f.s.KK = 1
					ended, err := RenderWAPAlbumBookList(f.s, f.p)
					if ended || err != nil {
						t.Fatal(ended, err)
					}
					modern := reference && ver != "1"
					out := f.output.String()
					if strings.Contains(out, "TITLE123456(9)") != (action == "hot" && !modern) {
						t.Fatal("hot branch", out)
					}
					if strings.Contains(out, "album/book_search.aspx") != (action == "search") {
						t.Fatal("search footer", out)
					}
					if modern {
						if f.s.Index != math.MaxInt64 {
							t.Fatal("grid changed index")
						}
					} else if f.s.Index != math.MinInt64 || !strings.Contains(out, "-9223372036854775808.[") {
						t.Fatal("Int64 wrap", f.s.Index, out)
					}
				})
			}
		}
	}
}

func TestWAPAlbumBookListRenderGridUTF16AndLiveReads(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookListRenderFixture("2", true)
	title := append(x("1234567"), 0xd800, 0xdc00)
	f.s.List[0].Title = title
	var calls []string
	f.p.RewriteOpen = func() (legacy.Text, error) {
		calls = append(calls, "rewrite")
		if len(calls) == 1 {
			f.s.CurrentPage = 3
			return x("1"), nil
		}
		return x("0"), nil
	}
	f.p.StartsWith = func(v, p legacy.Text) (bool, error) {
		calls = append(calls, "starts:"+p.String())
		if p.String() == "/" {
			f.s.List[0].Image = x("HTTP://Changed.JPG")
			return false, nil
		}
		if v.String() != "http://changed.jpg" {
			t.Fatal(v.String())
		}
		f.s.List[0].Image = x("FINAL.JPG")
		return true, nil
	}
	f.p.Lower = func(v legacy.Text) (legacy.Text, error) {
		calls = append(calls, "lower")
		if v.String() != "HTTP://Changed.JPG" {
			t.Fatal(v.String())
		}
		return x("http://changed.jpg"), nil
	}
	f.p.GeneralDateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) {
		calls = append(calls, "date")
		return append(x("DATE"), 0xdc00), nil
	}
	if _, err := RenderWAPAlbumBookList(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	v := f.items[0]
	if !slices.Equal(v.Title, title[:8]) || v.Title[7] != 0xd800 || v.ImageURL.String() != "FINAL.JPG" || v.LinkURL.String() != "/root/album/view.aspx?id=31?lpage=3" || v.Time[len(v.Time)-1] != 0xdc00 {
		t.Fatal(v)
	}
	if !slices.Equal(calls, []string{"rewrite", "starts:/", "lower", "starts:http", "rewrite", "date", "rewrite"}) {
		t.Fatal(calls)
	}
	for _, image := range []string{"/absolute.jpg", "HTTP://UP.JPG", "relative.jpg"} {
		f := newAlbumBookListRenderFixture("2", true)
		f.s.CurrentPage = 1
		f.s.List[0].Image = x(image)
		if image[0] == '/' {
			f.p.Lower = nil
		}
		if _, err := RenderWAPAlbumBookList(f.s, f.p); err != nil {
			t.Fatal(image, err)
		}
		want := image
		if image == "relative.jpg" {
			want = "/root/album/" + image
		}
		if f.items[0].ImageURL.String() != want || f.items[0].LinkURL.String() != "/root/album/view.aspx?id=31" {
			t.Fatal(image, f.items[0])
		}
	}
}

func TestWAPAlbumBookListRenderNilEmptyAndLazyDependencies(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, ver := range []string{"1", "2"} {
			for _, empty := range []bool{false, true} {
				f := newAlbumBookListRenderFixture(ver, reference)
				f.s.List = nil
				f.s.ClassList = nil
				f.s.CurrentPage = 1
				if empty {
					f.s.List = []*auth.WAPAlbumBook{}
				}
				f.p.StartsWith = nil
				f.p.Lower = nil
				f.p.DateText = nil
				f.p.GeneralDateText = nil
				if ver == "1" || !reference {
					f.p.RewriteOpen = nil
					f.p.GetListLayout = nil
				} else {
					f.p.GetVS = nil
				}
				ended, err := RenderWAPAlbumBookList(f.s, f.p)
				if ended || err != nil {
					t.Fatal(ver, reference, empty, ended, err)
				}
				if strings.Contains(f.output.String(), "\u6682\u65e0\u8bb0\u5f55\uff01") != !empty {
					t.Fatal("null and empty collapsed", f.output.String())
				}
				if reference && ver != "1" && (f.items == nil || len(f.items) != 0) {
					t.Fatal("layout must receive nonnil empty list")
				}
			}
		}
	}
}

func TestWAPAlbumBookListRenderCustomWEBAndBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		f := newAlbumBookListRenderFixture("2", reference)
		f.web = x("A[view]B[view]C")
		ended, err := RenderWAPAlbumBookList(f.s, f.p)
		if !ended || err != nil {
			t.Fatal(ended, err)
		}
		body := albumBookListFHTML
		marker := "<div class=\"subtitle\">"
		tail := "AB<div class=\"mylink\">"
		if reference {
			body = albumBookListSHTML
			marker = "<!--web-->"
			tail = "AB<div class=\"btBox\">"
		}
		body = body[strings.Index(body, marker):strings.Index(body, tail)]
		if f.output.String() != "C[A"+body+"B"+body+"C]" || slices.Contains(f.stages(), "down") || slices.Contains(f.stages(), "vs") {
			t.Fatal(f.output.String(), f.stages())
		}
		if !slices.Equal(f.stages()[len(f.stages())-4:], []string{"index", "clear", "convert", "end"}) {
			t.Fatal(f.stages())
		}
		f = newAlbumBookListRenderFixture("2", reference)
		f.web = x("[view]")
		f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
		if _, err = RenderWAPAlbumBookList(f.s, f.p); err == nil || slices.Contains(f.stages(), "clear") {
			t.Fatal("invalid index reached clear", err, f.stages())
		}
		f = newAlbumBookListRenderFixture("2", reference)
		f.web = nil
		if _, err = RenderWAPAlbumBookList(f.s, f.p); err == nil || !slices.Contains(f.stages(), "clear") || slices.Contains(f.stages(), "convert") {
			t.Fatal("null WEB must fail Replace after Clear", err, f.stages())
		}
	}
}

func TestWAPAlbumBookListRenderReceiverAndErrorOrder(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookListRenderFixture("2", true)
	original := f.s.HTML
	replacement := x("NEW")
	f.p.GetListLayout = func([]*auth.WAPListLayoutItem, legacy.Text, *auth.WAPWMLContext, legacy.Text) (legacy.Text, error) {
		f.s.HTML = &replacement
		return x("LAYOUT-OLD"), nil
	}
	if _, err := RenderWAPAlbumBookList(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(original.String(), "LAYOUT-OLD") || strings.Contains(replacement.String(), "LAYOUT-OLD") || !strings.Contains(f.output.String(), "C[NEW<!--listE-->PAGE") {
		t.Fatal(original.String(), replacement.String(), f.output.String())
	}
	f = newAlbumBookListRenderFixture("1", false)
	sentinel := errors.New("controlled conversion error")
	f.p.Convert = func(body legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if !strings.HasSuffix(body.String(), "</p>") || f.output.String() != "TOPERR" {
			t.Fatal(body.String(), f.output.String())
		}
		return nil, sentinel
	}
	if _, err := RenderWAPAlbumBookList(f.s, f.p); err != sentinel || slices.Contains(f.stages(), "down") {
		t.Fatal(err, f.stages())
	}
	f = newAlbumBookListRenderFixture("1", false)
	count := 0
	f.p.DateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) {
		count++
		if count == 1 {
			f.s.Action = x("class")
		}
		return x("DATE"), nil
	}
	f.s.Action = x("hot")
	f.s.List = append(f.s.List, &auth.WAPAlbumBook{ID: 32, ClassName: x("SECOND"), Title: x("NEXT"), Image: x("next.jpg"), Author: x("B")})
	if _, err := RenderWAPAlbumBookList(f.s, f.p); err != nil || !strings.Contains(f.output.String(), "NEXT(9)</a>") || f.s.Index != 9 || f.s.KK != 2 {
		t.Fatal(err, f.output.String(), f.s.Index)
	}
}

func TestWAPAlbumBookListRenderNullAndAppendEvaluation(t *testing.T) {
	x := legacy.TextFromString
	for _, field := range []string{"title", "image", "classname", "photo", "category", "class", "ad", "builder"} {
		t.Run(field, func(t *testing.T) {
			modern := field == "title" || field == "image"
			f := newAlbumBookListRenderFixture("2", modern)
			switch field {
			case "title":
				f.s.List[0].Title = nil
				f.p.StartsWith = nil
			case "image":
				f.s.List[0].Image = nil
				f.p.StartsWith = nil
			case "classname":
				f.s.List[0].ClassName = nil
			case "photo":
				f.s.List[0] = nil
			case "category":
				f.s.ClassList[0] = nil
			case "class":
				f.s.Class = nil
			case "ad":
				f.s.Ad = nil
			case "builder":
				f.s.HTML = nil
			}
			var null *WAPPersonalRenderError
			if _, err := RenderWAPAlbumBookList(f.s, f.p); !errors.As(err, &null) || null.Kind != "System.NullReferenceException" {
				t.Fatal(field, err)
			}
			if modern && f.s.Index != 5 {
				t.Fatal("grid changed index before null")
			}
		})
	}
	f := newAlbumBookListRenderFixture("2", true)
	ran := false
	f.p.GeneralDateText = func(legacy.CLRDateTimeValue) (legacy.Text, error) { f.s.HTML = nil; return x("DATE"), nil }
	f.p.GetListLayout = func([]*auth.WAPListLayoutItem, legacy.Text, *auth.WAPWMLContext, legacy.Text) (legacy.Text, error) {
		ran = true
		replacement := x("NEW")
		f.s.HTML = &replacement
		return x("GRID"), nil
	}
	var null *WAPPersonalRenderError
	if _, err := RenderWAPAlbumBookList(f.s, f.p); !ran || !errors.As(err, &null) || null.Kind != "System.NullReferenceException" || f.s.HTML.String() != "NEW" {
		t.Fatal("null Append receiver evaluated too early/late", ran, err)
	}
	for _, reference := range []bool{false, true} {
		for _, initial := range []string{"1", "2"} {
			f = newAlbumBookListRenderFixture(initial, reference)
			next := "1"
			if initial == "1" {
				next = "2"
			}
			f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { f.s.Ver = x(next); return x("TOP"), nil }
			if _, err := RenderWAPAlbumBookList(f.s, f.p); err != nil || strings.Contains(f.output.String(), "<p align=") != (next == "1") || slices.Contains(f.stages(), "layout") != (reference && next == "2") {
				t.Fatal("ver cached before Top", reference, initial, err, f.output.String(), f.stages())
			}
		}
	}
}

func TestWAPAlbumBookListRenderWEBUsesSnapshotBeforeIndexCallback(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookListRenderFixture("2", true)
	f.web = x("[view]")
	f.p.IndexOf = func(body, marker legacy.Text) (int, error) {
		index := strings.Index(body.String(), marker.String())
		*f.s.HTML = x("MUTATED")
		return index, nil
	}
	ended, err := RenderWAPAlbumBookList(f.s, f.p)
	if err != nil || !ended || strings.Contains(f.output.String(), "MUTATED") || !strings.HasPrefix(f.output.String(), "C[<!--web-->") || !strings.HasSuffix(f.output.String(), "<!--listE-->PAGE]") {
		t.Fatal(ended, err, f.output.String())
	}
}

func TestWAPAlbumBookListRenderMissingDependencies(t *testing.T) {
	for _, name := range []string{"top", "date", "general-date", "starts", "lower", "layout", "rewrite", "web", "index", "vs", "convert", "down"} {
		t.Run(name, func(t *testing.T) {
			modern := name != "date" && name != "vs"
			f := newAlbumBookListRenderFixture("2", modern)
			switch name {
			case "top":
				f.p.Top = nil
			case "date":
				f.p.DateText = nil
			case "general-date":
				f.p.GeneralDateText = nil
			case "starts":
				f.p.StartsWith = nil
			case "lower":
				f.p.Lower = nil
			case "layout":
				f.p.GetListLayout = nil
			case "rewrite":
				f.p.RewriteOpen = nil
			case "web":
				f.p.WEB = nil
			case "index":
				f.web = legacy.TextFromString("[view]")
				f.p.IndexOf = nil
			case "vs":
				f.p.GetVS = nil
			case "convert":
				f.p.Convert = nil
			case "down":
				f.p.Down = nil
			}
			if _, err := RenderWAPAlbumBookList(f.s, f.p); !errors.Is(err, auth.ErrWAPAlbumBookListPending) {
				t.Fatal(name, err)
			}
		})
	}
}

func TestWAPAlbumBookListRenderWithOriginalLayoutAndCulture(t *testing.T) {
	x := legacy.TextFromString
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Fatal("original album layout composition requires KELIN_TEST_NLS_TABLE; no ordinal fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := auth.NewWAPCultureSteps(engine)
	f := newAlbumBookListRenderFixture("2", true)
	f.s.Action = x("class")
	f.s.Total = 1
	f.s.PageSize = 10
	f.s.CurrentPage = 1
	f.s.WML = &auth.WAPWMLContext{Ver: x("2"), SiteID: x("10"), SID: x("SID")}
	f.s.LinkURL, err = auth.RenderWAPLayoutPagination(auth.WAPLayoutPaginationInput{
		Version: x("2"), Language: x("0"), URL: x("/root/album/book_list.aspx?action=class&amp;siteid=10&amp;classid=20&amp;getTotal=1"),
		Style: x("1"), HTMLURL: x("/root/albumlist-20-[lpage].html?action=class&amp;getTotal=1"), Total: 1, PageSize: 10, CurrentPage: 1, Rewrite: true,
	}, auth.WAPLayoutPaginationSteps{AppString: func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "KL_Default_PageType" {
			t.Fatal(key.String())
		}
		return x(""), nil
	}, IndexOf: culture.IndexOf})
	if err != nil {
		t.Fatal(err)
	}
	f.p.StartsWith = culture.StartsWith
	f.p.IndexOf = culture.IndexOf
	f.p.Lower = legacy.CLRLowerZhCN
	f.p.RewriteOpen = func() (legacy.Text, error) { return x("1"), nil }
	f.p.GetVS = nil
	calls := 0
	f.p.GetListLayout = func(items []*auth.WAPListLayoutItem, layout legacy.Text, w *auth.WAPWMLContext, module legacy.Text) (legacy.Text, error) {
		calls++
		f.items = items
		return auth.RenderWAPAlbumListLayout(items, layout, w, module, auth.WAPAlbumListLayoutSteps{IsNumeric: auth.WAPAlbumListReferenceIsNumeric, IndexOf: culture.IndexOf})
	}
	ended, err := RenderWAPAlbumBookList(f.s, f.p)
	const body = "<div class=\"logo\"><img src=\"/root/logo.gif\" alt=\"LOGO\"/></div>IAT<!--web--><div class=\"btBox\"><div class=\"bt2\">" +
		"<a href=\"/root/album/book_list.aspx?siteid=10&amp;classid=0\">\u6240\u6709\u76f8\u7247</a><a href=\"/root/album/admin_WAPadd.aspx?siteid=10&amp;classid=20\">\u6211\u8981\u4e0a\u4f20</a></div></div><!--listS-->" +
		"<div class=\"list6\"><ul><li><a href=\"/root/album-31.html\"><img src=\"/root/album/PIC.jpg\" width=\"130\"  alt=\"TITLE123\"/><p style=\"width:130px\">TITLE123</p></a></li></ul></div>" +
		"<div style=\"clear:both; margin:0; padding:0; border:none; \"></div><!--listE-->AB<div class=\"btBox\"><div class=\"bt2\">" +
		"<a href=\"/root/wapindex-10-4.html\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"/root/wapindex-10-0.html\">\u8fd4\u56de\u9996\u9875</a></div></div>D"
	if ended || err != nil || f.output.String() != "TOPERRC["+body+"]DOWN" || calls != 1 || len(f.items) != 1 || f.s.Index != 5 || f.s.KK != 2 {
		t.Fatal(ended, err, calls, f.output.String(), f.s.Index, f.s.KK)
	}
	if !slices.Contains(f.stages(), "general-date") || f.items[0].Time.String() != "2026/11/10 12:34:00" {
		t.Fatal("unused grid date was not evaluated", f.stages(), f.items[0])
	}
}
