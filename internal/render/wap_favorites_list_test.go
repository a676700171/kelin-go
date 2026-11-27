package render

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type favoritesListRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesListState
	p WAPFavoritesListRenderSteps
}

func newFavoritesListRenderFixture(ver, web string) *favoritesListRenderFixture {
	t := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesListState(t("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = t("/root/"), t("1000"), t("42"), t("S&<")
	s.BackURL, s.Key, s.ERROR = t("back?x=1&amp;y=2"), t("key<&>"), t("ERROR<&>")
	s.FavoriteTypeID, s.Book = t("23"), &auth.WAPFavoriteSubject{SubjectName: t("category<&>")}
	s.Index, s.KK, s.CurrentPage, s.Total = 7, 2, 4, 501
	s.LinkTOP, s.LinkURL = t("TOP-PAGER"), t("BOTTOM-PAGER")
	s.List = []*auth.WAPFavoriteDetail{
		{ID: 31, URL: t("http://remote/?x=1"), Title: t("title<&>"), AddDate: legacy.CLRDateTimeValue{Ticks: 101, Kind: 2}},
		{ID: 32, URL: t("local?x=2"), Title: t("second<&>"), AddDate: legacy.CLRDateTimeValue{Ticks: 202, Kind: 1}},
	}
	f := &favoritesListRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesListRenderSteps{
		WAPBookLockRenderSteps: b.p,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{slices.Clone(v)}})
			return bookReplyRenderConcat(t("ENC["), v, t("]")), nil
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			if wml != s.WML {
				panic("unexpected WML identity")
			}
			b.events = append(b.events, bookLockRenderEvent{"vs", nil})
			return t("VS"), nil
		},
		// This controlled fixture is not an implementation or oracle of CLR
		// culture search; separate tests make callback results authoritative.
		IndexOf: func(source, value legacy.Text) (int, error) {
			b.events = append(b.events, bookLockRenderEvent{"indexof", []legacy.Text{slices.Clone(source), slices.Clone(value)}})
			for i := 0; i+len(value) <= len(source); i++ {
				if slices.Equal(source[i:i+len(value)], value) {
					return i, nil
				}
			}
			return -1, nil
		},
		DateTimeText: func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
			text, err := legacy.FormatCLRMembershipInt64ZhCN(v.Ticks)
			if err != nil {
				return nil, err
			}
			b.events = append(b.events, bookLockRenderEvent{"date", []legacy.Text{text}})
			return bookReplyRenderConcat(t("DATE"), text), nil
		},
	}
	return f
}

// These literals come from the first template, not from the renderer. They
// preserve raw fields, malformed HTTPS behavior, exact spaces and field order.
func favoritesListExpectedBody(html bool, kind string, custom bool) legacy.Text {
	const source = `<a href="/root/back?x=1&amp;y=2&amp;sid=S&<">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>`
	const key = `\u5173\u952e\u5b57:<input type="text" name="key" value="key<&>" size="5"/>`
	const hidden = `<input type="hidden" name="action" value="class" /><input type="hidden" name="siteid" value="1000" /><input type="hidden" name="classid" value="42" /><input type="hidden" name="backurl" value="back?x=1&amp;y=2" /><input type="hidden" name="favtypeid" value="23" /><input type="hidden" name="sid" value="S&<" />`
	const post = `<postfield name="action" value="class" /><postfield name="siteid" value="1000" /><postfield name="classid" value="42" /><postfield name="key" value="$(key)" /><postfield name="backurl" value="back?x=1&amp;y=2" /><postfield name="favtypeid" value="23" /><postfield name="sid" value="S&<" />`
	const first = `9.<a href="http://remote/?x=1">title<&></a>[<a href="/root/bbs/favlist_change.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;id=31&amp;page=4&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">\u8f6c\u79fb</a>.<a href="/root/bbs/favlist_del.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;id=31&amp;backurl=ENC[back?x=1&amp;y=2]&amp;page=4&amp;sid=S&<">\u5220\u9664</a>]<br/>(DATE101)`
	const second = `11.<a href="/root/local?x=2&amp;sid=S&<">second<&></a>[<a href="/root/bbs/favlist_change.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;id=32&amp;page=4&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">\u8f6c\u79fb</a>.<a href="/root/bbs/favlist_del.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;id=32&amp;backurl=ENC[back?x=1&amp;y=2]&amp;page=4&amp;sid=S&<">\u5220\u9664</a>]<br/>(DATE202)`
	const tail = `<a href="/root/bbs/favlist_add.aspx?siteid=1000&amp;classid=0&amp;favtypeid=23&amp;sid=S&<">\u6dfb\u52a0\u672c\u5206\u7c7b\u6536\u85cf</a><br/><a href="/root/bbs/favlist_del.aspx?action=delall&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">\u6e05\u7a7acategory<&></a><br/><a href="/root/bbs/myfav.aspx?siteid=1000&amp;classid=0&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">\u8fd4\u56de\u4e0a\u7ea7</a> <a href="/root/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=S&<">\u8fd4\u56de\u9996\u9875</a>VS`
	var body string
	if html {
		body = `<div class="title">category<&></div><div class="subtitle">` + source + `<form name="f" action="/root/bbs/favlist.aspx" method="post">` + key + hidden + "<input type=\"submit\" name=\"f\" value=\"L[\u641c\u7d22|\u641c\u7d22|Search]\"/></form></div>TOP-PAGER"
	} else {
		body = `<p align="left">` + source + key + `<anchor><go href="/root/bbs/favlist.aspx" method="get" accept-charset="utf-8">` + post + "</go>L[\u641c\u7d22|\u641c\u7d22|Search]</anchor><br/>---------<br/>TOP-PAGER"
	}
	if kind == "rows" {
		if html {
			body += `<div class="line1">` + first + `</div><div class="line2">` + second + `</div>`
		} else {
			body += first + "<br/>" + second + "<br/>"
		}
	} else if kind == "null" {
		if html {
			body += "<div class=\"tip\">\u6ca1\u6709\u8bb0\u5f55</div>"
		} else {
			body += "\u6ca1\u6709\u8bb0\u5f55<br/>"
		}
	}
	body += "BOTTOM-PAGER"
	if !custom {
		if html {
			body += `<div class="mylink">` + tail + `</div>`
		} else {
			body += tail + "</p>"
		}
	}
	for _, pair := range []struct{ escaped, text string }{
		{`\u8fd4\u56de\u6e90\u6765\u9875`, "\u8fd4\u56de\u6e90\u6765\u9875"},
		{`\u5173\u952e\u5b57`, "\u5173\u952e\u5b57"},
		{`\u8f6c\u79fb`, "\u8f6c\u79fb"},
		{`\u5220\u9664`, "\u5220\u9664"},
		{`\u6dfb\u52a0\u672c\u5206\u7c7b\u6536\u85cf`, "\u6dfb\u52a0\u672c\u5206\u7c7b\u6536\u85cf"},
		{`\u6e05\u7a7a`, "\u6e05\u7a7a"},
		{`\u8fd4\u56de\u4e0a\u7ea7`, "\u8fd4\u56de\u4e0a\u7ea7"},
		{`\u8fd4\u56de\u9996\u9875`, "\u8fd4\u56de\u9996\u9875"},
	} {
		body = strings.ReplaceAll(body, pair.escaped, pair.text)
	}
	return legacy.TextFromString(body)
}

func TestWAPFavoritesListRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5", ""} {
		for _, kind := range []string{"rows", "null", "empty"} {
			t.Run(ver+"/"+kind, func(t *testing.T) {
				f := newFavoritesListRenderFixture(ver, "")
				if kind == "null" {
					f.s.List = nil
				} else if kind == "empty" {
					f.s.List = []*auth.WAPFavoriteDetail{}
				}
				ended, err := RenderWAPFavoritesList(f.s, f.p)
				if ended || err != nil {
					t.Fatal(ended, err)
				}
				want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:\r\nTOP[category<&>]"), favoritesListExpectedBody(ver != "1", kind, false), f.s.ERROR, legacy.TextFromString("DOWN\r\n\r\n\r\n"))
				if !reflect.DeepEqual(f.output, want) {
					t.Fatalf("full output differs\ngot %q\nwant %q", f.output.String(), want.String())
				}
				index := int64(7)
				stages := []string{"response", "write", "response", "top", "write", "lang"}
				if kind == "rows" {
					index = 11
					stages = append(stages, "indexof", "encode", "encode", "date", "indexof", "encode", "encode", "date")
				}
				if ver != "1" {
					stages = append(stages, "web")
				}
				stages = append(stages, "encode", "encode", "vs", "response", "write", "response", "write", "response", "down", "write", "response", "write")
				if f.s.Index != index || f.s.Total != 501 || f.s.CurrentPage != 4 || !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
					t.Fatal("state/order", f.s.Index, f.s.Total, f.s.CurrentPage, myFavoritesEventStages(f.events), stages)
				}
			})
		}
	}
}

func TestWAPFavoritesListRenderTitles(t *testing.T) {
	for _, name := range []string{"default", "book", "null-name", "no-book", "null-type"} {
		t.Run(name, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", "")
			f.s.List = nil
			want := legacy.TextFromString("category<&>")
			extraLang := false
			switch name {
			case "default":
				f.s.FavoriteTypeID = legacy.TextFromString("0")
				want, extraLang = legacy.TextFromString("L[\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709||]"), true
			case "null-name":
				f.s.Book.SubjectName, want = nil, nil
			case "no-book":
				f.s.Book, want = nil, legacy.Text{}
			case "null-type":
				f.s.FavoriteTypeID = nil
			}
			ended, err := RenderWAPFavoritesList(f.s, f.p)
			if ended || err != nil {
				t.Fatal(ended, err)
			}
			stages := []string{"response", "write"}
			if extraLang {
				stages = append(stages, "lang")
			}
			stages = append(stages, "response", "top", "write", "lang")
			if !reflect.DeepEqual(myFavoritesEventStages(f.events)[:len(stages)], stages) {
				t.Fatal("title order", myFavoritesEventStages(f.events))
			}
			for _, e := range f.events {
				if e.Stage == "top" && !reflect.DeepEqual(e.Values[0], want) {
					t.Fatal("top must receive the original title, including nil", e.Values[0], want)
				}
			}
			if !myFavoritesContainsText(f.output, bookReplyRenderConcat(legacy.TextFromString("<div class=\"title\">"), want, legacy.TextFromString("</div>"))) {
				t.Fatal("raw HTML title")
			}
		})
	}
}

func TestWAPFavoritesListRenderCultureIndexOfIsAuthoritative(t *testing.T) {
	for _, tc := range []struct {
		url      string
		result   int
		external bool
	}{
		{"http://remote", 0, true}, {"prefix/http://remote", 7, true},
		{"https://remote", -1, false}, {"HTTP://remote", -1, false},
		{"https://culture-result", 0, true}, {"http://culture-result", -1, false},
	} {
		t.Run(tc.url, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", "[view]")
			f.s.List = f.s.List[:1]
			f.s.List[0].URL, f.s.List[0].Title = legacy.TextFromString(tc.url), nil
			f.p.IndexOf = func(source, value legacy.Text) (int, error) {
				if !reflect.DeepEqual(source, legacy.TextFromString(tc.url)) || !reflect.DeepEqual(value, legacy.TextFromString("http://")) || f.s.Index != 9 {
					t.Fatal("exact culture operands/index")
				}
				return tc.result, nil
			}
			ended, err := RenderWAPFavoritesList(f.s, f.p)
			if !ended || err != nil {
				t.Fatal(ended, err)
			}
			link := `<a href="` + tc.url + `"></a>`
			if !tc.external {
				link = `<a href="/root/` + tc.url + `&amp;sid=S&<"></a>`
			}
			if !myFavoritesContainsText(f.output, legacy.TextFromString(link)) {
				t.Fatal("renderer must not substitute URL parsing/ordinal search")
			}
		})
	}
}

func TestWAPFavoritesListRenderWEBBeforeFooter(t *testing.T) {
	for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
		t.Run(web, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", web)
			f.p.GetVS, f.p.Down = nil, nil
			ended, err := RenderWAPFavoritesList(f.s, f.p)
			if !ended || err != nil {
				t.Fatal(ended, err)
			}
			want := legacy.TextFromString("C[no-slot]")
			if web != "no-slot" {
				body := favoritesListExpectedBody(true, "rows", true)
				want = bookReplyRenderConcat(legacy.TextFromString("C[A"), body, legacy.TextFromString("B"), body, legacy.TextFromString("Z]"))
			}
			if !reflect.DeepEqual(f.output, want) {
				t.Fatal("WEB body includes wrong content", f.output.String(), want.String())
			}
			wantStages := []string{"response", "write", "response", "top", "write", "lang", "indexof", "encode", "encode", "date", "indexof", "encode", "encode", "date", "web", "response", "clear", "response", "convert", "write", "response", "end"}
			if !reflect.DeepEqual(myFavoritesEventStages(f.events), wantStages) {
				t.Fatal("custom order", myFavoritesEventStages(f.events))
			}
		})
	}
	f := newFavoritesListRenderFixture("2", "no-slot")
	f.s.List, f.p.IndexOf, f.p.DateTimeText, f.p.URLEncode, f.p.GetVS, f.p.Down = nil, nil, nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesList(f.s, f.p); !ended || err != nil {
		t.Fatal("custom null-list must not reach footer dependencies", ended, err)
	}
}

func TestWAPFavoritesListRenderCallbackFieldReevaluation(t *testing.T) {
	txt := legacy.TextFromString
	f := newFavoritesListRenderFixture("2", "[view]")
	f.s.List = f.s.List[:1]
	f.p.IndexOf = func(source, value legacy.Text) (int, error) {
		if !reflect.DeepEqual(source, txt("http://remote/?x=1")) || f.s.Index != 9 {
			t.Fatal("predicate input/index")
		}
		f.s.List[0] = &auth.WAPFavoriteDetail{ID: 61, URL: txt("re-read"), Title: txt("new-title"), AddDate: legacy.CLRDateTimeValue{Ticks: 303, Kind: 2}}
		return 0, nil
	}
	encodes := 0
	f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		encodes++
		if encodes == 1 {
			if !reflect.DeepEqual(v, txt("back?x=1&amp;y=2")) {
				t.Fatal("first encoding input")
			}
			f.s.HTTPStart, f.s.SiteID, f.s.FavoriteTypeID, f.s.SID, f.s.BackURL = txt("/new/"), txt("2000"), txt("24"), txt("S2"), txt("back2")
			f.s.CurrentPage = 5
			f.s.List[0] = &auth.WAPFavoriteDetail{ID: 62, AddDate: legacy.CLRDateTimeValue{Ticks: 404, Kind: 1}}
			return txt("E1"), nil
		}
		if encodes != 2 || !reflect.DeepEqual(v, txt("back2")) {
			t.Fatal("second encoding input/count", encodes, v)
		}
		f.s.CurrentPage, f.s.SID = 6, txt("S3")
		f.s.List[0] = &auth.WAPFavoriteDetail{ID: 63, AddDate: legacy.CLRDateTimeValue{Ticks: 505, Kind: 2}}
		return txt("E2"), nil
	}
	f.p.DateTimeText = func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
		if v != (legacy.CLRDateTimeValue{Ticks: 505, Kind: 2}) || encodes != 2 {
			t.Fatal("date must reread the row after both encodings", v)
		}
		return txt("final-date"), nil
	}
	ended, err := RenderWAPFavoritesList(f.s, f.p)
	if !ended || err != nil {
		t.Fatal(ended, err)
	}
	want := "9.<a href=\"re-read\">new-title</a>[<a href=\"/root/bbs/favlist_change.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;favtypeid=23&amp;id=61&amp;page=4&amp;backurl=E1&amp;sid=S2\">\u8f6c\u79fb</a>.<a href=\"/new/bbs/favlist_del.aspx?action=del&amp;siteid=2000&amp;classid=0&amp;favtypeid=24&amp;id=62&amp;backurl=E2&amp;page=6&amp;sid=S3\">\u5220\u9664</a>]<br/>(final-date)</div>"
	if !myFavoritesContainsText(f.output, txt(want)) || f.s.Index != 9 {
		t.Fatal("operand snapshots/re-evaluation", f.output.String())
	}
}

func TestWAPFavoritesListRenderRawUTF16AndNullWML(t *testing.T) {
	f := newFavoritesListRenderFixture("2", "raw")
	raw := legacy.Text{0xd800, '<', '&', 0xdc00}
	f.s.Book.SubjectName, f.s.SID, f.s.Key, f.s.BackURL, f.s.ERROR = raw, raw, raw, raw, raw
	f.s.List = f.s.List[:1]
	f.s.List[0].URL, f.s.List[0].Title, f.s.WML = raw, raw, nil
	f.p.IndexOf = func(source, value legacy.Text) (int, error) {
		if !reflect.DeepEqual(source, raw) || !reflect.DeepEqual(value, legacy.TextFromString("http://")) {
			t.Fatal("raw UTF16 culture operands")
		}
		return -1, nil
	}
	f.p.DateTimeText = func(v legacy.CLRDateTimeValue) (legacy.Text, error) {
		if v != (legacy.CLRDateTimeValue{Ticks: 101, Kind: 2}) {
			t.Fatal("raw DateTime value")
		}
		return raw, nil
	}
	f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		if !reflect.DeepEqual(v, legacy.TextFromString("raw")) || wml != nil {
			t.Fatal("Convert arguments")
		}
		return bookReplyRenderConcat(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]"), legacy.Text{0xdc00}), nil
	}
	ended, err := RenderWAPFavoritesList(f.s, f.p)
	if !ended || err != nil {
		t.Fatal(ended, err)
	}
	n := (len(f.output) - 3) / 2
	body := slices.Clone(f.output[1 : 1+n])
	want := bookReplyRenderConcat(legacy.Text{0xd800}, body, legacy.Text{'/'}, body, legacy.Text{0xdc00})
	if !reflect.DeepEqual(f.output, want) || !myFavoritesContainsText(body, raw) || !myFavoritesContainsText(body, bookReplyRenderConcat(legacy.Text{'('}, raw, legacy.TextFromString(")</div>"))) || myFavoritesContainsText(body, legacy.TextFromString("mylink")) {
		t.Fatal("raw UTF16/all-slot replacement/body scope")
	}
}

func TestWAPFavoritesListRenderReachedDependenciesAndNulls(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*favoritesListRenderFixture)
		index int64
		null  bool
	}{
		{"nil-row", func(f *favoritesListRenderFixture) { f.s.List = []*auth.WAPFavoriteDetail{nil} }, 9, true},
		{"nil-url", func(f *favoritesListRenderFixture) { f.s.List[0].URL = nil; f.p.IndexOf = nil }, 9, true},
		{"indexof", func(f *favoritesListRenderFixture) { f.p.IndexOf = nil }, 9, false},
		{"encode", func(f *favoritesListRenderFixture) { f.p.URLEncode = nil }, 9, false},
		{"date", func(f *favoritesListRenderFixture) { f.p.DateTimeText = nil }, 9, false},
		{"web", func(f *favoritesListRenderFixture) { f.p.WEB = nil }, 11, false},
		{"vs", func(f *favoritesListRenderFixture) { f.p.GetVS = nil }, 11, false},
		{"down", func(f *favoritesListRenderFixture) { f.p.Down = nil }, 11, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", "")
			tc.alter(f)
			ended, err := RenderWAPFavoritesList(f.s, f.p)
			if ended || err == nil || f.s.Index != tc.index {
				t.Fatal(ended, err, f.s.Index)
			}
			if tc.null {
				var clr *WAPPersonalRenderError
				if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
					t.Fatal("wrong null failure", err)
				}
			} else if !errors.Is(err, auth.ErrWAPFavoritesPending) {
				t.Fatal("wrong missing-dependency failure", err)
			}
		})
	}
	f := newFavoritesListRenderFixture("1", "ignored")
	f.s.List, f.p.IndexOf, f.p.DateTimeText, f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil, nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesList(f.s, f.p); ended || err != nil {
		t.Fatal("WML must not reach HTML/custom/row dependencies", ended, err)
	}
	for _, state := range []*auth.WAPFavoritesListState{nil, {}, {WAPMyFavoritesState: &auth.WAPMyFavoritesState{}}} {
		if ended, err := RenderWAPFavoritesList(state, WAPFavoritesListRenderSteps{}); ended || err == nil {
			t.Fatal("null state/base", ended, err)
		}
	}
}

func TestWAPFavoritesListRenderResponseAndFailureOrdering(t *testing.T) {
	marker := errors.New("marker")
	t.Run("literal-before-title", func(t *testing.T) {
		f := newFavoritesListRenderFixture("2", "")
		f.s.FavoriteTypeID = legacy.TextFromString("0")
		f.p.Response = func() (func(legacy.Text) error, error) { return nil, marker }
		if ended, err := RenderWAPFavoritesList(f.s, f.p); ended || !errors.Is(err, marker) || len(f.events) != 0 {
			t.Fatal("literal receiver fails before title", ended, err, f.events)
		}
	})
	t.Run("title-before-top-receiver", func(t *testing.T) {
		f := newFavoritesListRenderFixture("2", "")
		f.s.FavoriteTypeID = legacy.TextFromString("0")
		f.p.GetLang = func(v legacy.Text) (legacy.Text, error) { return nil, marker }
		if ended, err := RenderWAPFavoritesList(f.s, f.p); ended || !errors.Is(err, marker) || !reflect.DeepEqual(myFavoritesEventStages(f.events), []string{"response", "write"}) || !reflect.DeepEqual(f.output, legacy.TextFromString("response-prefix:\r\n")) {
			t.Fatal("title fails after literal, before Top receiver", ended, err, f.events)
		}
	})
	t.Run("null-top-receiver-after-expression", func(t *testing.T) {
		f := newFavoritesListRenderFixture("2", "")
		original, calls := f.p.Response, 0
		f.p.Response = func() (func(legacy.Text) error, error) {
			calls++
			if calls == 2 {
				return nil, nil
			}
			return original()
		}
		f.p.Top = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) { return nil, marker }
		if ended, err := RenderWAPFavoritesList(f.s, f.p); ended || !errors.Is(err, marker) || calls != 2 {
			t.Fatal("Top expression precedes null receiver check", ended, err, calls)
		}
	})
	for _, stage := range []string{"indexof", "encode-2", "date"} {
		t.Run(stage, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", "")
			switch stage {
			case "indexof":
				f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, marker }
			case "encode-2":
				calls := 0
				f.p.URLEncode = func(legacy.Text) (legacy.Text, error) {
					calls++
					if calls == 2 {
						return nil, marker
					}
					return legacy.TextFromString("first"), nil
				}
			case "date":
				f.p.DateTimeText = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, marker }
			}
			if ended, err := RenderWAPFavoritesList(f.s, f.p); ended || !errors.Is(err, marker) || f.s.Index != 9 || !reflect.DeepEqual(f.output, legacy.TextFromString("response-prefix:\r\nTOP[category<&>]")) {
				t.Fatal("failure must retain Index but not write body", ended, err, f.s.Index, f.output)
			}
		})
	}
	for _, mode := range []string{"null-web", "null-converted", "convert-error", "end-error"} {
		t.Run(mode, func(t *testing.T) {
			f := newFavoritesListRenderFixture("2", "custom")
			if mode == "null-web" {
				f.web = nil
				f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
					if v != nil {
						t.Fatal("null WEB must be passed to Convert")
					}
					return legacy.TextFromString("converted-null-web"), nil
				}
			} else if mode == "null-converted" {
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
			} else if mode == "convert-error" {
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, marker }
			} else {
				f.p.End = func() error { return marker }
			}
			ended, err := RenderWAPFavoritesList(f.s, f.p)
			switch mode {
			case "null-web":
				if !ended || err != nil || !reflect.DeepEqual(f.output, legacy.TextFromString("converted-null-web")) {
					t.Fatal("null is not empty WEB", ended, err, f.output)
				}
			case "null-converted":
				var clr *WAPPersonalRenderError
				if ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || len(f.output) != 0 {
					t.Fatal("null Replace receiver after Clear", ended, err, f.output)
				}
			case "convert-error":
				if ended || !errors.Is(err, marker) || len(f.output) != 0 {
					t.Fatal("Convert failure after Clear", ended, err, f.output)
				}
			case "end-error":
				if !ended || !errors.Is(err, marker) || !reflect.DeepEqual(f.output, legacy.TextFromString("C[custom]")) {
					t.Fatal("End failure after final custom Write", ended, err, f.output)
				}
			}
		})
	}
}
