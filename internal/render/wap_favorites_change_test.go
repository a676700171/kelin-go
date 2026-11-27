package render

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type favoritesChangeRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesChangeState
	p WAPFavoritesChangeRenderSteps
}

func newFavoritesChangeRenderFixture(ver, info, web string) *favoritesChangeRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesChangeState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = x("/root/"), x("1000"), x("42"), x("S<&>")
	s.FavoriteTypeID, s.ToFavoriteTypeID, s.ID, s.Page = x("23"), x("24"), x("73"), x("4")
	s.INFO, s.ERROR, s.Index = x(info), x("ERROR<&>"), 99
	s.ClassList = []*auth.WAPFavoriteSubject{{ID: 29, SubjectName: x("Cat<&>")}}
	f := &favoritesChangeRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesChangeRenderSteps{WAPBookLockRenderSteps: b.p, GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != s.WML {
			panic("wrong live WML")
		}
		b.events = append(b.events, bookLockRenderEvent{"vs", nil})
		return x("VS"), nil
	}}
	return f
}

func favoritesChangeExpectedBody(html bool, info, kind string, custom bool) legacy.Text {
	l := favoritesActionLang
	const oldURL = `/root/bbs/favlist.aspx?siteid=1000&amp;classid=42&amp;favtypeid=23&amp;page=4&amp;sid=S<&>`
	const newURL = `/root/bbs/favlist.aspx?siteid=1000&amp;classid=42&amp;favtypeid=24&amp;page=1&amp;sid=S<&>`
	body := "<p>ERROR<&>"
	if html {
		body = `<div class="title">` + l("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation") + `</div><div class="tip">ERROR<&>`
	}
	if info == "OK" {
		body += `<b>` + l("\u8f6c\u79fb\u6210\u529f\uff01|\u8f49\u79fb\u6210\u529f\uff01|Transfer modified") + `</b><br/>`
		body += `<a href="` + oldURL + `">` + l("\u8fd4\u56de\u539f\u5217\u8868|\u8fd4\u56de\u539f\u5217\u8868|Return to Original list") + `</a><br/>`
		body += `<a href="` + newURL + `">` + l("\u8fd4\u56de\u8f6c\u79fb\u5217\u8868|\u8fd4\u56de\u5217\u8868|Return to new list") + `</a><br/>`
	} else if info == "NULL" {
		body += `<b>` + l("\u8bf7\u9009\u62e9\u5206\u7c7b\uff01|\u8acb\u9078\u64c7\u5206\u7c7b\uff01|Please select the part!") + `</b>`
		if !html {
			body += `<br/>`
		}
	}
	if html {
		body += `</div><div class="content">`
	}
	body += l("\u539f\u5206\u7c7bID|\u539f\u5206\u7c7bID|Original classID") + `: 23<br/>`
	body += l("\u8f6c\u79fb\u540e\u5206\u7c7b|\u8f49\u79fb\u5f8c\u5206\u7c7b|Change ClassID") + `*:<br/>`
	if html {
		body += `<form name="go" action="/root/bbs/favlist_change.aspx" method="post"><select name="tofavtypeid" value="23">`
	} else {
		body += `<select name="tofavtypeidR17" value="23">`
	}
	body += `<option value="0">0_{SYS}</option>`
	if kind == "rows" {
		body += `<option value="29">29_Cat<&></option>`
	}
	body += `</select><br/>`
	if html {
		body += `<input type="hidden" name="action" value="gomod"/><input type="hidden" name="id" value="73"/><input type="hidden" name="classid" value="42"/><input type="hidden" name="siteid" value="1000"/><input type="hidden" name="page" value="4"/><input type="hidden" name="favtypeid" value="23"/><input type="hidden" name="sid" value="S<&>"/>`
		body += `<input type="submit" name="bt" value="` + l("\u786e \u5b9a|\u78ba \u5b9a|sure? really") + `"/></form></div><div class="mylink">`
	} else {
		body += `<anchor><go href="/root/bbs/favlist_change.aspx" method="post" accept-charset="utf-8"><postfield name="action" value="gomod"/><postfield name="id" value="73"/><postfield name="classid" value="42"/><postfield name="siteid" value="1000"/><postfield name="page" value="4"/><postfield name="favtypeid" value="23"/><postfield name="tofavtypeid" value="$(tofavtypeidR17)"/><postfield name="sid" value="S<&>"/>`
		body += `</go>` + l("\u786e \u5b9a|\u78ba \u5b9a|sure? really") + `</anchor><br/><br/>`
	}
	body += `<br/><a href="` + oldURL + `">` + l("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list") + `</a>`
	if !custom {
		body += `VS`
	}
	if html {
		body += `</div>`
	} else {
		body += `</p>`
	}
	return favoritesActionText(body)
}

func TestWAPFavoritesChangeRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5", ""} {
		for _, info := range []string{"", "NULL", "OK", "OTHER"} {
			for _, kind := range []string{"rows", "null", "empty"} {
				t.Run(ver+"/"+info+"/"+kind, func(t *testing.T) {
					f := newFavoritesChangeRenderFixture(ver, info, "")
					if kind == "null" {
						f.s.ClassList = nil
					} else if kind == "empty" {
						f.s.ClassList = []*auth.WAPFavoriteSubject{}
					}
					ended, err := RenderWAPFavoritesChange(f.s, f.p)
					if ended || err != nil {
						t.Fatal(ended, err)
					}
					want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP["+favoritesActionLang("\u8f6c\u79fb\u5206\u7c7b|\u8f49\u79fb\u5206\u7c7b|Transfer part")+"]"), favoritesChangeExpectedBody(ver != "1", info, kind, false), legacy.TextFromString("DOWN\r\n\r\n\r\n"))
					if !reflect.DeepEqual(f.output, want) || f.s.Index != 99 {
						t.Fatalf("full output/index differs\ngot %q\nwant %q", f.output.String(), want.String())
					}
					stages := []string{"response", "lang", "top", "write"}
					if ver != "1" {
						stages = append(stages, "lang")
					}
					if info == "OK" {
						stages = append(stages, "lang", "lang", "lang")
					} else if info == "NULL" {
						stages = append(stages, "lang")
					}
					stages = append(stages, "lang", "lang", "lang")
					if ver != "1" {
						stages = append(stages, "web")
					}
					stages = append(stages, "lang", "vs", "response", "write", "response", "down", "write", "response", "write")
					if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
						t.Fatal("callback/receiver sequence", myFavoritesEventStages(f.events), stages)
					}
				})
			}
		}
	}
}

func TestWAPFavoritesChangeRenderLanguageAndWEBFieldOrdering(t *testing.T) {
	x := legacy.TextFromString
	f := newFavoritesChangeRenderFixture("2", "OK", "[view]")
	originalLang := f.p.GetLang
	f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
		result, err := originalLang(v)
		switch {
		case myFavoritesContainsText(v, x("Return to Original list")):
			f.s.HTTPStart, f.s.SiteID, f.s.ClassID, f.s.FavoriteTypeID = x("/new/"), x("2000"), x("43"), x("25")
			f.s.ToFavoriteTypeID, f.s.Page, f.s.SID = x("26"), x("5"), x("S2")
		case myFavoritesContainsText(v, x("Return to new list")):
			f.s.FavoriteTypeID, f.s.SID = x("27"), x("S3")
		case myFavoritesContainsText(v, x("Original classID")):
			f.s.FavoriteTypeID = x("28")
		case myFavoritesContainsText(v, x("Back to list")):
			f.s.FavoriteTypeID, f.s.SID = x("99"), x("TOO-LATE")
		}
		return result, err
	}
	originalWEB := f.p.WEB
	f.p.WEB = func(column legacy.Text) (legacy.Text, error) {
		if !reflect.DeepEqual(column, x("43")) {
			t.Fatal("WEB must receive current classid")
		}
		f.s.HTTPStart, f.s.Page, f.s.SID = x("/footer/"), x("6"), x("S4")
		return originalWEB(column)
	}
	f.p.GetVS, f.p.Down = nil, nil
	if ended, err := RenderWAPFavoritesChange(f.s, f.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	for _, fragment := range []string{
		`<a href="/root/bbs/favlist.aspx?siteid=1000&amp;classid=42&amp;favtypeid=23&amp;page=4&amp;sid=S<&>">`,
		`<a href="/new/bbs/favlist.aspx?siteid=2000&amp;classid=43&amp;favtypeid=26&amp;page=1&amp;sid=S2">`,
		favoritesActionLang("\u539f\u5206\u7c7bID|\u539f\u5206\u7c7bID|Original classID") + `: 28<br/>`,
		`<select name="tofavtypeid" value="28">`,
		`<br/><a href="/footer/bbs/favlist.aspx?siteid=2000&amp;classid=43&amp;favtypeid=28&amp;page=6&amp;sid=S4">`,
	} {
		if !myFavoritesContainsText(f.output, x(fragment)) {
			t.Fatal("wrong field/callback snapshot", fragment, f.output.String())
		}
	}
}

func TestWAPFavoritesChangeRenderWEBAndRawUTF16(t *testing.T) {
	for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
		t.Run(web, func(t *testing.T) {
			f := newFavoritesChangeRenderFixture("2", "OK", web)
			f.p.GetVS, f.p.Down = nil, nil
			ended, err := RenderWAPFavoritesChange(f.s, f.p)
			if !ended || err != nil {
				t.Fatal(ended, err)
			}
			want := legacy.TextFromString("C[no-slot]")
			if web != "no-slot" {
				body := favoritesChangeExpectedBody(true, "OK", "rows", true)
				want = bookReplyRenderConcat(legacy.TextFromString("C[A"), body, legacy.TextFromString("B"), body, legacy.TextFromString("Z]"))
			}
			if !reflect.DeepEqual(f.output, want) {
				t.Fatal("custom footer/body/ERROR scope", f.output.String(), want.String())
			}
			stages := []string{"response", "lang", "top", "write"}
			stages = append(stages, "lang", "lang", "lang", "lang", "lang", "lang", "lang")
			stages = append(stages, "web", "lang", "response", "clear", "response", "convert", "write", "response", "end")
			if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
				t.Fatal("custom receiver sequence", myFavoritesEventStages(f.events), stages)
			}
		})
	}
	f := newFavoritesChangeRenderFixture("2", "", "raw")
	raw := legacy.Text{0xd800, '<', '&', 0xdc00}
	f.s.FavoriteTypeID, f.s.ID, f.s.Page, f.s.SID, f.s.ERROR, f.s.ClassList[0].SubjectName = raw, raw, raw, raw, raw, raw
	f.s.WML = nil
	f.p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != nil {
			t.Fatal("original nil WML must be forwarded")
		}
		return bookReplyRenderConcat(legacy.Text{0xd800}, legacy.TextFromString("[view]/[view]"), legacy.Text{0xdc00}), nil
	}
	if ended, err := RenderWAPFavoritesChange(f.s, f.p); !ended || err != nil {
		t.Fatal(ended, err)
	}
	n := (len(f.output) - 3) / 2
	body := slices.Clone(f.output[1 : 1+n])
	if !reflect.DeepEqual(f.output, bookReplyRenderConcat(legacy.Text{0xd800}, body, legacy.Text{'/'}, body, legacy.Text{0xdc00})) || !myFavoritesContainsText(body, raw) {
		t.Fatal("raw UTF16/all-slot replacement")
	}
}

func TestWAPFavoritesChangeRenderNullsAndReachedDependencies(t *testing.T) {
	for _, name := range []string{"row", "web", "vs", "down", "convert"} {
		t.Run(name, func(t *testing.T) {
			f := newFavoritesChangeRenderFixture("2", "OK", "")
			switch name {
			case "row":
				f.s.ClassList = []*auth.WAPFavoriteSubject{nil}
			case "web":
				f.p.WEB = nil
			case "vs":
				f.p.GetVS = nil
			case "down":
				f.p.Down = nil
			case "convert":
				f.web, f.p.Convert = legacy.TextFromString("custom"), nil
			}
			ended, err := RenderWAPFavoritesChange(f.s, f.p)
			if ended || err == nil {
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
	f := newFavoritesChangeRenderFixture("1", "OK", "ignored")
	f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesChange(f.s, f.p); ended || err != nil {
		t.Fatal("WML must not reach custom dependencies", ended, err)
	}
	f = newFavoritesChangeRenderFixture("2", "", "")
	f.s.Ver, f.s.INFO, f.s.ClassList[0].SubjectName = nil, nil, nil
	if ended, err := RenderWAPFavoritesChange(f.s, f.p); ended || err != nil || !myFavoritesContainsText(f.output, legacy.TextFromString(`<option value="29">29_</option>`)) {
		t.Fatal("nil Ver/INFO/name handling", ended, err)
	}
	f = newFavoritesChangeRenderFixture("1", "", "")
	originalTop := f.p.Top
	f.p.Top = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		f.s.Ver, f.s.INFO, f.s.ClassList = legacy.TextFromString("2"), legacy.TextFromString("OK"), nil
		return originalTop(v, w)
	}
	if ended, err := RenderWAPFavoritesChange(f.s, f.p); ended || err != nil || !myFavoritesContainsText(f.output, legacy.TextFromString(`<div class="title">`)) || !myFavoritesContainsText(f.output, legacy.TextFromString(`<form name="go"`)) {
		t.Fatal("Top changes Ver/INFO before branch; OK must retain the form", ended, err)
	}
	for _, state := range []*auth.WAPFavoritesChangeState{nil, {}, {WAPMyFavoritesState: &auth.WAPMyFavoritesState{}}} {
		if ended, err := RenderWAPFavoritesChange(state, WAPFavoritesChangeRenderSteps{}); ended || err == nil {
			t.Fatal("null state/base", ended, err)
		}
	}
}

func TestWAPFavoritesChangeRenderResponseAndCustomFailures(t *testing.T) {
	marker := errors.New("marker")
	for _, mode := range []string{"top-expression", "null-web", "null-converted", "end-error"} {
		t.Run(mode, func(t *testing.T) {
			f := newFavoritesChangeRenderFixture("2", "", "custom")
			switch mode {
			case "top-expression":
				f.p.Response = func() (func(legacy.Text) error, error) { return nil, nil }
				f.p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, marker }
			case "null-web":
				f.web = nil
				f.p.GetVS, f.p.Down = nil, nil
				f.p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					if v != nil {
						t.Fatal("null WEB is not empty")
					}
					return legacy.TextFromString("null-converted"), nil
				}
			case "null-converted":
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
			case "end-error":
				f.p.End = func() error { return marker }
			}
			ended, err := RenderWAPFavoritesChange(f.s, f.p)
			if mode == "null-web" {
				if !ended || err != nil || !reflect.DeepEqual(f.output, legacy.TextFromString("null-converted")) {
					t.Fatal(ended, err, f.output)
				}
			} else if mode == "null-converted" {
				var clr *WAPPersonalRenderError
				if ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || len(f.output) != 0 {
					t.Fatal("null replacement fails after Clear", ended, err, f.output)
				}
			} else if !errors.Is(err, marker) || ended != (mode == "end-error") {
				t.Fatal("expression/End ordering", ended, err)
			}
		})
	}
}
