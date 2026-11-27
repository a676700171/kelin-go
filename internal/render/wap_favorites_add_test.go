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

type favoritesAddRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesAddState
	p WAPFavoritesAddRenderSteps
}

func newFavoritesAddRenderFixture(ver, info, web string) *favoritesAddRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesAddState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("/root/"), x("1000"), x("42"), x("S<&>")
	s.BackURL, s.Title, s.URL = x("back?x=1&amp;y=2"), x("Title<&>"), x("http://remote/?a=1&b=2")
	s.FavoriteTypeID, s.INFO, s.ERROR, s.Index = x("23"), x(info), x("ERROR<&>"), 99
	s.ClassList = []*auth.WAPFavoriteSubject{{ID: 29, SubjectName: x("Cat<&>")}}
	f := &favoritesAddRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesAddRenderSteps{WAPBookLockRenderSteps: b.p, GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != s.WML {
			panic("wrong live WML")
		}
		b.events = append(b.events, bookLockRenderEvent{"vs", nil})
		return x("VS"), nil
	}}
	return f
}

func favoritesActionLang(v string) string { return "L[" + v + "]" }

// Markup literals and translated fixture tokens are independent of render code.
func favoritesActionText(v string) legacy.Text {
	v = strings.NewReplacer(
		"{SYS}", "\u7cfb\u7edf\u5206\u7c7b\u6240\u6709", "{DESC}", "\u8bf4\u660e", "{ADDR}", "\u5730\u5740",
		"{BACK}", "\u8fd4\u56de\u6e90\u6765\u9875", "{UP}", "\u8fd4\u56de\u4e0a\u7ea7", "{HOME}", "\u8fd4\u56de\u9996\u9875",
	).Replace(v)
	return legacy.TextFromString(v)
}

func favoritesAddExpectedBody(html bool, info, kind string, custom bool) legacy.Text {
	l := favoritesActionLang
	title := l("\u6dfb\u52a0\u6536\u85cf|\u6dfb\u52a0\u6536\u85cf|add favlist")
	body, message := "", ""
	if info == "ADDOK" {
		message = "<b>" + l("\u6dfb\u52a0\u6210\u529f\uff01|\u6dfb\u52a0\u6210\u529f\uff01|add successfully!") + "</b><br/>"
	} else if info == "NULL" {
		message = "<b>" + l("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!") + "</b><br/>"
	}
	const source = `<a href="/root/back?x=1&amp;y=2&amp;sid=S<&>">[{BACK}]</a>`
	if html {
		body = `<div class="title">` + title + `</div><div class="tip">` + message + `</div><div class="subtitle">` + source + `</div><div class="content">`
	} else {
		body = `<p align="left">` + message + source + `<br/>`
	}
	if info != "ADDOK" {
		if html {
			body += `<form name="f" action="/root/bbs/favlist_add.aspx" method="post">`
		}
		name := "favtypeid"
		if !html {
			name += "R17"
		}
		body += `<select name="` + name + `" value="23"><option value="0">0_{SYS}</option>`
		if kind == "rows" {
			body += `<option value="29">29_Cat<&></option>`
		}
		body += `</select><br/>{DESC}*:<br/>`
		if html {
			body += `<input type="text" name="title" value="Title<&>"/><br/>{ADDR}*:<br/><input type="text" name="url" value="http://remote/?a=1&b=2"/><br/>`
			body += `<input type="hidden" name="action" value="goadd" /><input type="hidden" name="siteid" value="1000" /><input type="hidden" name="classid" value="42" /><input type="hidden" name="backurl" value="back?x=1&amp;y=2" /><input type="hidden" name="sid" value="S<&>" />`
			body += `<input type="submit" name="g" value="` + l("\u6dfb\u52a0|\u6dfb\u52a0|submit") + `"/></form>`
		} else {
			body += `<input type="text" name="titleR17" value="Title<&>"/><br/>{ADDR}*:<br/><input type="text" name="urlR17" value="http://remote/?a=1&b=2"/><br/>`
			body += `<anchor><go href="/root/bbs/favlist_add.aspx" method="post" accept-charset="utf-8"><postfield name="action" value="goadd" /><postfield name="siteid" value="1000" /><postfield name="classid" value="42" /><postfield name="title" value="$(titleR17)" /><postfield name="url" value="$(urlR17)" /><postfield name="favtypeid" value="$(favtypeidR17)" /><postfield name="backurl" value="back?x=1&amp;y=2" /><postfield name="sid" value="S<&>" />`
			body += `</go>` + l("\u6dfb\u52a0|\u6dfb\u52a0|submit") + `</anchor><br/>`
		}
	}
	if html {
		body += `</div><div class="mylink">`
	} else {
		body += `----------<br/>`
	}
	body += `<a href="/root/bbs/favlist.aspx?siteid=1000&amp;classid=0&amp;favtypeid=23&amp;sid=S<&>">{UP}</a> `
	if !custom {
		body += `<a href="/root/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=S<&>">{HOME}</a>VS`
	}
	if html {
		body += `</div>`
	} else {
		body += `</p>`
	}
	return favoritesActionText(body)
}

func TestWAPFavoritesAddRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5", ""} {
		for _, info := range []string{"", "NULL", "ADDOK", "OTHER"} {
			for _, kind := range []string{"rows", "null", "empty"} {
				t.Run(ver+"/"+info+"/"+kind, func(t *testing.T) {
					f := newFavoritesAddRenderFixture(ver, info, "")
					if kind == "null" {
						f.s.ClassList = nil
					} else if kind == "empty" {
						f.s.ClassList = []*auth.WAPFavoriteSubject{}
					}
					ended, err := RenderWAPFavoritesAdd(f.s, f.p)
					if ended || err != nil {
						t.Fatal(ended, err)
					}
					want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP["+favoritesActionLang("\u6dfb\u52a0\u6536\u85cf|\u6dfb\u52a0\u6536\u85cf|add favlist")+"]"), favoritesAddExpectedBody(ver != "1", info, kind, false), legacy.TextFromString("DOWN\r\n\r\n\r\n"))
					if !reflect.DeepEqual(f.output, want) || f.s.Index != 99 || myFavoritesContainsText(f.output, f.s.ERROR) {
						t.Fatalf("original body/hidden ERROR/index differ\ngot %q\nwant %q", f.output.String(), want.String())
					}
					stages := []string{"response", "lang", "top", "write"}
					if ver != "1" {
						stages = append(stages, "lang")
					}
					if info == "NULL" || info == "ADDOK" {
						stages = append(stages, "lang")
					}
					if info != "ADDOK" {
						stages = append(stages, "lang")
					}
					if ver != "1" {
						stages = append(stages, "web")
					}
					stages = append(stages, "vs", "response", "write", "response", "down", "write", "response", "write")
					if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
						t.Fatal("callback/receiver sequence", myFavoritesEventStages(f.events), stages)
					}
				})
			}
		}
	}
}

func TestWAPFavoritesAddRenderReevaluatesINFOAndVersion(t *testing.T) {
	for _, initial := range []string{"NULL", "ADDOK"} {
		t.Run(initial, func(t *testing.T) {
			f := newFavoritesAddRenderFixture("2", initial, "[view]")
			original := f.p.GetLang
			f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
				result, err := original(v)
				if myFavoritesContainsText(v, legacy.TextFromString("successfully!")) {
					f.s.INFO = legacy.TextFromString("NULL")
				} else if myFavoritesContainsText(v, legacy.TextFromString("not null!")) {
					f.s.INFO = legacy.TextFromString("ADDOK")
				}
				return result, err
			}
			if ended, err := RenderWAPFavoritesAdd(f.s, f.p); !ended || err != nil {
				t.Fatal(ended, err)
			}
			form := myFavoritesContainsText(f.output, legacy.TextFromString(`<form name="f"`))
			if form != (initial == "ADDOK") {
				t.Fatal("message callback must change the subsequent form condition")
			}
			message := "not null!"
			if initial == "ADDOK" {
				message = "add successfully!"
			}
			if !myFavoritesContainsText(f.output, legacy.TextFromString(message)) {
				t.Fatal("the earlier message must retain its original branch content")
			}
		})
	}
	f := newFavoritesAddRenderFixture("1", "", "")
	original := f.p.Top
	f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		f.s.Ver, f.s.INFO, f.s.ClassList = legacy.TextFromString("2"), legacy.TextFromString("ADDOK"), []*auth.WAPFavoriteSubject{nil}
		return original(v, w)
	}
	if ended, err := RenderWAPFavoritesAdd(f.s, f.p); ended || err != nil || !myFavoritesContainsText(f.output, legacy.TextFromString(`<div class="title">`)) {
		t.Fatal("Ver must be read after Top; suppressed form must not read nil rows", ended, err)
	}
}

func TestWAPFavoritesAddRenderWEBRawUTF16AndFooterScope(t *testing.T) {
	for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
		t.Run(web, func(t *testing.T) {
			f := newFavoritesAddRenderFixture("2", "NULL", web)
			f.p.GetVS, f.p.Down = nil, nil
			ended, err := RenderWAPFavoritesAdd(f.s, f.p)
			if !ended || err != nil {
				t.Fatal(ended, err)
			}
			want := legacy.TextFromString("C[no-slot]")
			if web != "no-slot" {
				body := favoritesAddExpectedBody(true, "NULL", "rows", true)
				want = bookReplyRenderConcat(legacy.TextFromString("C[A"), body, legacy.TextFromString("B"), body, legacy.TextFromString("Z]"))
			}
			if !reflect.DeepEqual(f.output, want) {
				t.Fatal("custom must include upper/mylink but exclude home/VS/ERROR/Down", f.output.String())
			}
			stages := []string{"response", "lang", "top", "write", "lang", "lang", "lang", "web", "response", "clear", "response", "convert", "write", "response", "end"}
			if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
				t.Fatal("custom Response/Clear/Convert/End ordering", myFavoritesEventStages(f.events), stages)
			}
		})
	}
	f := newFavoritesAddRenderFixture("2", "", "raw")
	raw := legacy.Text{0xd800, '<', '&', 0xdc00}
	f.s.Title, f.s.URL, f.s.BackURL, f.s.SID, f.s.ClassList[0].SubjectName = raw, raw, raw, raw, raw
	f.s.WML = nil
	f.p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != nil {
			t.Fatal("original nil WML must be forwarded")
		}
		return bookReplyRenderConcat(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]"), legacy.Text{0xdc00}), nil
	}
	if ended, err := RenderWAPFavoritesAdd(f.s, f.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	n := (len(f.output) - 3) / 2
	body := slices.Clone(f.output[1 : 1+n])
	if !reflect.DeepEqual(f.output, bookReplyRenderConcat(legacy.Text{0xd800}, body, legacy.Text{'/'}, body, legacy.Text{0xdc00})) || !myFavoritesContainsText(body, raw) {
		t.Fatal("raw UTF16/all-slot replacement")
	}
}

func TestWAPFavoritesAddRenderNullWEBAndCustomFailures(t *testing.T) {
	marker := errors.New("marker")
	for _, mode := range []string{"null-web", "null-converted", "convert-error", "end-error"} {
		t.Run(mode, func(t *testing.T) {
			f := newFavoritesAddRenderFixture("2", "ADDOK", "custom")
			f.p.GetVS, f.p.Down = nil, nil
			switch mode {
			case "null-web":
				f.web = nil
				f.p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					if v != nil {
						t.Fatal("null WEB must not be treated as empty")
					}
					return legacy.TextFromString("converted-null"), nil
				}
			case "null-converted":
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
			case "convert-error":
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, marker }
			case "end-error":
				f.p.End = func() error { return marker }
			}
			ended, err := RenderWAPFavoritesAdd(f.s, f.p)
			switch mode {
			case "null-web":
				if !ended || err != nil || !reflect.DeepEqual(f.output, legacy.TextFromString("converted-null")) {
					t.Fatal(ended, err, f.output)
				}
			case "null-converted":
				var clr *WAPPersonalRenderError
				if ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || len(f.output) != 0 {
					t.Fatal("null replacement must fail after Clear", ended, err, f.output)
				}
			case "convert-error":
				if ended || !errors.Is(err, marker) || len(f.output) != 0 {
					t.Fatal("Convert failure after Clear", ended, err, f.output)
				}
			case "end-error":
				if !ended || !errors.Is(err, marker) || !reflect.DeepEqual(f.output, legacy.TextFromString("C[custom]")) {
					t.Fatal("End failure after custom Write", ended, err, f.output)
				}
			}
		})
	}
	f := newFavoritesAddRenderFixture("2", "ADDOK", "[view]")
	original := f.p.WEB
	f.p.WEB = func(v legacy.Text) (legacy.Text, error) {
		f.s.HTTPStart, f.s.SiteID, f.s.FavoriteTypeID, f.s.SID = legacy.TextFromString("/new/"), legacy.TextFromString("2000"), legacy.TextFromString("24"), legacy.TextFromString("S2")
		return original(v)
	}
	if ended, err := RenderWAPFavoritesAdd(f.s, f.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	if !myFavoritesContainsText(f.output, legacy.TextFromString(`<a href="/root/back?x=1&amp;y=2&amp;sid=S<&>">`)) || !myFavoritesContainsText(f.output, legacy.TextFromString(`<a href="/new/bbs/favlist.aspx?siteid=2000&amp;classid=0&amp;favtypeid=24&amp;sid=S2">`)) {
		t.Fatal("WEB must affect later upper link, not earlier source link")
	}
}

func TestWAPFavoritesAddRenderNullsAndFailureOrder(t *testing.T) {
	for _, name := range []string{"row", "web", "vs", "down"} {
		t.Run(name, func(t *testing.T) {
			f := newFavoritesAddRenderFixture("2", "", "")
			switch name {
			case "row":
				f.s.ClassList = []*auth.WAPFavoriteSubject{nil}
			case "web":
				f.p.WEB = nil
			case "vs":
				f.p.GetVS = nil
			case "down":
				f.p.Down = nil
			}
			ended, err := RenderWAPFavoritesAdd(f.s, f.p)
			if ended || err == nil || myFavoritesContainsText(f.output, f.s.ERROR) {
				t.Fatal(ended, err)
			}
			if name == "row" {
				var clr *WAPPersonalRenderError
				if !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
					t.Fatal(err)
				}
			} else if !errors.Is(err, auth.ErrWAPFavoritesPending) {
				t.Fatal(err)
			}
		})
	}
	f := newFavoritesAddRenderFixture("1", "ADDOK", "ignored")
	f.s.ClassList, f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = []*auth.WAPFavoriteSubject{nil}, nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesAdd(f.s, f.p); ended || err != nil {
		t.Fatal("WML/suppressed form must not reach unused dependencies", ended, err)
	}
	marker := errors.New("marker")
	f = newFavoritesAddRenderFixture("1", "", "")
	f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
	f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, marker }
	if ended, err := RenderWAPFavoritesAdd(f.s, f.p); ended || !errors.Is(err, marker) {
		t.Fatal("title expression runs before null Response check", ended, err)
	}
	for _, state := range []*auth.WAPFavoritesAddState{nil, {}, {WAPMyFavoritesState: &auth.WAPMyFavoritesState{}}} {
		if ended, err := RenderWAPFavoritesAdd(state, WAPFavoritesAddRenderSteps{}); ended || err == nil {
			t.Fatal("null state/base", ended, err)
		}
	}
}
