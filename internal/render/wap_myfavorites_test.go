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

type myFavoritesRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPMyFavoritesState
	p WAPMyFavoritesRenderSteps
}

func newMyFavoritesRenderFixture(ver, web string) *myFavoritesRenderFixture {
	t := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPMyFavoritesState(t("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = t("/root/"), t("1000"), t("42"), t("S&<")
	s.BackURL, s.ERROR, s.Index, s.KK = t("back?x=1&amp;y=2"), t("ERROR<&>"), 7, 2
	s.List = []*auth.WAPFavoriteDetail{{URL: t("http://remote/?x=1"), Title: t("title<&>")}}
	s.Subjects = []*auth.WAPFavoriteSubject{{ID: 23, SubjectName: t("category<&>")}}
	f := &myFavoritesRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPMyFavoritesRenderSteps{
		WAPBookLockRenderSteps: b.p,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{slices.Clone(v)}})
			return bookReplyRenderConcat(t("ENC["), v, t("]")), nil
		},
		GetVS: func(wml *auth.WAPWMLContext) (legacy.Text, error) {
			var value legacy.Text
			if wml != nil {
				value = t("wml")
			}
			b.events = append(b.events, bookLockRenderEvent{"vs", []legacy.Text{value}})
			return t("VS"), nil
		},
	}
	return f
}

func myFavoritesEventStages(events []bookLockRenderEvent) []string {
	stages := make([]string, len(events))
	for i, e := range events {
		stages[i] = e.Stage
	}
	return stages
}

// Literal expectations deliberately retain the first template's malformed
// external URL prefix, raw text and SID rather than applying URL/HTML fixes.
func myFavoritesExpectedBody(html, rows, custom, nullLists bool) legacy.Text {
	const source = `<a href="/root/back?x=1&amp;y=2&amp;sid=S&<">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>`
	const detail = `9.<a href="/root/http://remote/?x=1&amp;sid=S&<">title<&></a><br/>`
	const all = `<a href="/root/bbs/favlist.aspx?siteid=1000&amp;classid=0&amp;favtypeid=0&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709</a><br/>`
	const category = `<a href="/root/bbs/favlist.aspx?siteid=1000&amp;classid=0&amp;favtypeid=23&amp;backurl=ENC[back?x=1&amp;y=2]&amp;sid=S&<">category<&></a><br/>`
	const add = `<a href="/root/bbs/favlist_add.aspx?siteid=1000&amp;classid=0&amp;sid=S&<">\u6dfb\u52a0\u6536\u85cf</a> <a href="/root/bbs/myfav_admin.aspx?siteid=1000&amp;classid=0&amp;sid=S&<">\u6dfb\u52a0\u5206\u7c7b</a><br/>`
	const back = `<a href="/root/back?x=1&amp;y=2&amp;sid=S&<">\u8fd4\u56de\u6e90\u6765\u9875</a> `
	const home = `<a href="/root/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=S&<">\u8fd4\u56de\u9996\u9875</a>VS`
	latest, subjects := "", all
	if rows {
		latest, subjects = detail, all+category
	} else if nullLists {
		latest = "\u6ca1\u6709\u8bb0\u5f55<br/>"
		subjects += "\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u5efa\u7acb<br/>"
	}
	var body string
	if html {
		body = "<div class=\"title\">L[\u6211\u7684\u6536\u85cf|\u6211\u7684\u6536\u85cf|my fav]</div><div class=\"subtitle\">" + source + "</div><div class=\"title\">\u6700\u65b0\u6536\u85cf</div><div class=\"content\">" + latest + "</div><div class=\"title\">\u6211\u7684\u5206\u7c7b</div><div class=\"content\">" + subjects + "</div><div class=\"mylink\">" + add + back
		if !custom {
			body += home
		}
		body += "</div>"
	} else {
		body = `<p align="left">` + source + "--\u6700\u65b0\u6536\u85cf--<br/>" + latest + "--\u6211\u7684\u5206\u7c7b--<br/>" + subjects + "----------<br/>" + add + back + home + "</p>"
	}
	// Raw-string constants use escaped Unicode solely to keep this file ASCII.
	for _, pair := range []struct{ escaped, text string }{
		{`\u8fd4\u56de\u6e90\u6765\u9875`, "\u8fd4\u56de\u6e90\u6765\u9875"},
		{`\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709`, "\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709"},
		{`\u6dfb\u52a0\u6536\u85cf`, "\u6dfb\u52a0\u6536\u85cf"},
		{`\u6dfb\u52a0\u5206\u7c7b`, "\u6dfb\u52a0\u5206\u7c7b"},
		{`\u8fd4\u56de\u9996\u9875`, "\u8fd4\u56de\u9996\u9875"},
	} {
		body = strings.ReplaceAll(body, pair.escaped, pair.text)
	}
	return legacy.TextFromString(body)
}

func TestWAPMyFavoritesRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5"} {
		for _, listKind := range []string{"rows", "null", "empty"} {
			t.Run(ver+"/"+listKind, func(t *testing.T) {
				f := newMyFavoritesRenderFixture(ver, "")
				if listKind == "null" {
					f.s.List, f.s.Subjects = nil, nil
				} else if listKind == "empty" {
					f.s.List, f.s.Subjects = []*auth.WAPFavoriteDetail{}, []*auth.WAPFavoriteSubject{}
				}
				ended, err := RenderWAPMyFavorites(f.s, f.p)
				if ended || err != nil {
					t.Fatal(ended, err)
				}
				want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP[L[\u6211\u7684\u6536\u85cf|\u6211\u7684\u6536\u85cf|my fav]]"), myFavoritesExpectedBody(ver != "1", listKind == "rows", false, listKind == "null"), f.s.ERROR, legacy.TextFromString("DOWN\r\n\r\n\r\n"))
				if !reflect.DeepEqual(f.output, want) {
					t.Fatalf("full output differs\ngot %q\nwant %q", f.output.String(), want.String())
				}
				wantIndex := int64(7)
				if listKind == "rows" {
					wantIndex = 9
				}
				if f.s.Index != wantIndex {
					t.Fatal("index mutation", f.s.Index, wantIndex)
				}
				stages := []string{"response", "lang", "top", "write"}
				if ver != "1" {
					stages = append(stages, "lang")
				}
				stages = append(stages, "encode")
				if listKind == "rows" {
					stages = append(stages, "encode")
				}
				if ver != "1" {
					stages = append(stages, "web")
				}
				stages = append(stages, "vs", "response", "write", "response", "write", "response", "down", "write", "response", "write")
				if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
					t.Fatal("callback/response order", myFavoritesEventStages(f.events), stages)
				}
			})
		}
	}
}

func TestWAPMyFavoritesRenderWEBAndRawUTF16(t *testing.T) {
	f := newMyFavoritesRenderFixture("2", "custom")
	raw := legacy.Text{0xd800, '<', '&', 0xdc00}
	f.s.List[0].Title, f.s.Subjects[0].SubjectName, f.s.ERROR = raw, raw, raw
	f.s.SID, f.s.BackURL = raw, raw
	f.p.Convert = func(v legacy.Text, wml *auth.WAPWMLContext) (legacy.Text, error) {
		if !reflect.DeepEqual(v, legacy.TextFromString("custom")) || wml != f.s.WML {
			t.Fatal("convert arguments")
		}
		f.events = append(f.events, bookLockRenderEvent{"convert", []legacy.Text{slices.Clone(v)}})
		return bookReplyRenderConcat(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]"), legacy.Text{0xdc00}), nil
	}
	ended, err := RenderWAPMyFavorites(f.s, f.p)
	if !ended || err != nil {
		t.Fatal(ended, err)
	}
	var body legacy.Text
	for _, e := range f.events {
		if e.Stage == "write" && len(e.Values) == 1 && len(e.Values[0]) > 0 && e.Values[0][0] == 0xd800 {
			v := e.Values[0]
			if !slices.Equal(v, f.output) {
				t.Fatal("clear/write output mismatch")
			}
			half := (len(v) - 3) / 2
			body = slices.Clone(v[1 : 1+half])
			want := bookReplyRenderConcat(legacy.Text{0xd800}, body, legacy.Text{'/'}, body, legacy.Text{0xdc00})
			if !reflect.DeepEqual(v, want) {
				t.Fatal("all UTF16 slots must receive the same raw body")
			}
		}
	}
	if body == nil || !myFavoritesContainsText(body, raw) || myFavoritesContainsText(body, legacy.TextFromString("ERROR")) || myFavoritesContainsText(body, legacy.TextFromString("wapindex.aspx")) || myFavoritesContainsText(body, legacy.TextFromString("VS")) {
		t.Fatal("custom body scope/raw output")
	}
	stages := myFavoritesEventStages(f.events)
	if !reflect.DeepEqual(stages, []string{"response", "lang", "top", "write", "lang", "encode", "encode", "web", "response", "clear", "response", "convert", "write", "response", "end"}) {
		t.Fatal("custom branch callback order", stages)
	}
}

func myFavoritesContainsText(source, pattern legacy.Text) bool {
	for i := 0; i+len(pattern) <= len(source); i++ {
		if slices.Equal(source[i:i+len(pattern)], pattern) {
			return true
		}
	}
	return false
}

func TestWAPMyFavoritesRenderCustomFullBodyAndNoSlot(t *testing.T) {
	for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
		t.Run(web, func(t *testing.T) {
			f := newMyFavoritesRenderFixture("2", web)
			f.p.GetVS, f.p.Down = nil, nil
			ended, err := RenderWAPMyFavorites(f.s, f.p)
			if !ended || err != nil {
				t.Fatal(ended, err)
			}
			want := legacy.TextFromString("C[no-slot]")
			if web != "no-slot" {
				body := myFavoritesExpectedBody(true, true, true, false)
				want = bookReplyRenderConcat(legacy.TextFromString("C[A"), body, legacy.TextFromString("B"), body, legacy.TextFromString("Z]"))
			}
			if !reflect.DeepEqual(f.output, want) {
				t.Fatalf("WEB output got %q want %q", f.output.String(), want.String())
			}
		})
	}
}

func TestWAPMyFavoritesRenderNullRowsAndReachedDependencies(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*myFavoritesRenderFixture)
		index int64
		null  bool
	}{
		{"detail", func(f *myFavoritesRenderFixture) { f.s.List = []*auth.WAPFavoriteDetail{nil} }, 9, true},
		{"subject", func(f *myFavoritesRenderFixture) { f.s.Subjects = []*auth.WAPFavoriteSubject{nil} }, 9, true},
		{"encode", func(f *myFavoritesRenderFixture) { f.p.URLEncode = nil }, 9, false},
		{"WEB", func(f *myFavoritesRenderFixture) { f.p.WEB = nil }, 9, false},
		{"VS", func(f *myFavoritesRenderFixture) { f.p.GetVS = nil }, 9, false},
		{"Down", func(f *myFavoritesRenderFixture) { f.p.Down = nil }, 9, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMyFavoritesRenderFixture("2", "")
			tc.alter(f)
			ended, err := RenderWAPMyFavorites(f.s, f.p)
			if ended || err == nil || f.s.Index != tc.index {
				t.Fatal("failure/mutation boundary", ended, err, f.s.Index)
			}
			if tc.null {
				var e *WAPPersonalRenderError
				if !errors.As(err, &e) || e.Kind != "System.NullReferenceException" {
					t.Fatal("null row exception", err)
				}
			} else if !errors.Is(err, auth.ErrWAPFavoritesPending) {
				t.Fatal("missing dependency must remain pending", err)
			}
		})
	}
	for _, ver := range []string{"1", "2"} {
		f := newMyFavoritesRenderFixture(ver, "")
		if ver == "1" {
			f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil, nil
		} else {
			f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil
		}
		if ended, err := RenderWAPMyFavorites(f.s, f.p); ended || err != nil {
			t.Fatal("unreached dependencies", ver, ended, err)
		}
	}
}

func TestWAPMyFavoritesRenderResponseReceiverAndFailureOrder(t *testing.T) {
	sentinel := errors.New("sentinel")
	for _, mode := range []string{"receiver-error", "nil-receiver", "top-error", "encode-error", "WEB-error", "convert-error", "end-error"} {
		t.Run(mode, func(t *testing.T) {
			f := newMyFavoritesRenderFixture("2", "")
			expected := sentinel
			switch mode {
			case "receiver-error":
				f.p.Response = func() (func(legacy.Text) error, error) { return nil, sentinel }
			case "nil-receiver":
				f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
				expected = nil
			case "top-error":
				f.p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			case "encode-error":
				f.p.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, sentinel }
			case "WEB-error":
				f.p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, sentinel }
			case "convert-error":
				f.web = legacy.TextFromString("custom")
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, sentinel }
			case "end-error":
				f.web = legacy.TextFromString("custom")
				f.p.End = func() error { return sentinel }
			}
			ended, err := RenderWAPMyFavorites(f.s, f.p)
			if err == nil || expected != nil && !errors.Is(err, expected) || ended != (mode == "end-error") {
				t.Fatal("error/end boundary", ended, err)
			}
			if mode == "receiver-error" && len(f.events) != 0 {
				t.Fatal("receiver failure must precede title expression")
			}
			if mode == "nil-receiver" && !reflect.DeepEqual(myFavoritesEventStages(f.events), []string{"lang", "top"}) {
				t.Fatal("nil receiver checked after title expression", f.events)
			}
			for _, e := range f.events {
				if e.Stage == "down" {
					t.Fatal("failure must not continue into Down")
				}
			}
		})
	}
}

func TestWAPMyFavoritesRenderNilStateAndNullStrings(t *testing.T) {
	for _, frame := range []*auth.WAPMyFavoritesState{nil, {}, {WAPLoadBodyState: &auth.WAPLoadBodyState{}}} {
		if ended, err := RenderWAPMyFavorites(frame, WAPMyFavoritesRenderSteps{}); ended || err == nil {
			t.Fatal("nil state", ended, err)
		}
	}
	f := newMyFavoritesRenderFixture("1", "")
	f.s.HTTPStart, f.s.SID, f.s.BackURL, f.s.ERROR = nil, nil, nil, nil
	f.s.List[0].URL, f.s.List[0].Title, f.s.Subjects[0].SubjectName = nil, nil, nil
	if ended, err := RenderWAPMyFavorites(f.s, f.p); ended || err != nil {
		t.Fatal("String.Concat/Append(null) must not become a new gate", ended, err)
	}
	f = newMyFavoritesRenderFixture("2", "")
	f.web = nil
	f.p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		if v != nil {
			t.Fatal("null WEB should reach Convert")
		}
		return nil, nil
	}
	if ended, err := RenderWAPMyFavorites(f.s, f.p); ended || err == nil || len(f.output) != 0 {
		t.Fatal("null WEB is not empty WEB; Clear then Convert/Replace failure", ended, err, f.output)
	}
}

func TestWAPMyFavoritesRenderSubjectEvaluationAroundEncoding(t *testing.T) {
	for _, mode := range []string{"replace-row", "empty-list", "null-list"} {
		t.Run(mode, func(t *testing.T) {
			f := newMyFavoritesRenderFixture("2", "")
			encode, count := f.p.URLEncode, 0
			f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
				count++
				if count == 2 {
					switch mode {
					case "replace-row":
						f.s.Subjects[0] = &auth.WAPFavoriteSubject{ID: 99, SubjectName: legacy.TextFromString("new-name")}
					case "empty-list":
						f.s.Subjects = []*auth.WAPFavoriteSubject{}
					case "null-list":
						f.s.Subjects = nil
					}
				}
				return encode(v)
			}
			ended, err := RenderWAPMyFavorites(f.s, f.p)
			if ended || count != 2 || f.s.Index != 9 {
				t.Fatal("evaluation boundary", ended, err, count, f.s.Index)
			}
			if mode == "replace-row" {
				if err != nil || !myFavoritesContainsText(f.output, legacy.TextFromString("&amp;favtypeid=23&amp;backurl=")) || !myFavoritesContainsText(f.output, legacy.TextFromString("\">new-name</a>")) || myFavoritesContainsText(f.output, legacy.TextFromString("&amp;favtypeid=99")) {
					t.Fatal("ID before encoding, name after encoding", err, f.output)
				}
			} else {
				var e *WAPPersonalRenderError
				kind := "System.ArgumentOutOfRangeException"
				if mode == "null-list" {
					kind = "System.NullReferenceException"
				}
				if !errors.As(err, &e) || e.Kind != kind {
					t.Fatal("post-encoding row access", err)
				}
			}
		})
	}
}
