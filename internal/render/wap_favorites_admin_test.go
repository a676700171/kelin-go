package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type favoritesAdminRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesAdminState
	p WAPFavoritesAdminRenderSteps
}

type favoritesAdminModRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesAdminModState
	p WAPFavoritesAdminModRenderSteps
}

func newFavoritesAdminRenderFixture(ver, info, web string) *favoritesAdminRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesAdminState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.SID, s.BackURL, s.INFO, s.ERROR = x("S<&>"), x("back?x=1&amp;y=2"), x(info), x("ERROR<&>")
	s.SubjectName, s.OrderNum, s.Index = x("New<&>"), x("17"), 99
	s.Subjects = []*auth.WAPFavoriteSubject{{ID: 29, OrderNum: 9, SubjectName: x("Cat<&>")}}
	f := &favoritesAdminRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesAdminRenderSteps{WAPBookLockRenderSteps: b.p,
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{v}})
			return bookReplyRenderConcat(x("U["), v, x("]")), nil
		},
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != s.WML {
				panic("wrong live WML")
			}
			b.events = append(b.events, bookLockRenderEvent{"vs", nil})
			return x("VS"), nil
		},
	}
	return f
}

func newFavoritesAdminModRenderFixture(ver, info, web string) *favoritesAdminModRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesAdminModState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.SID, s.BackURL, s.ID, s.INFO, s.ERROR = x("S<&>"), x("back?x=1&amp;y=2"), x("73"), x(info), x("ERROR<&>")
	s.Book, s.Index = &auth.WAPFavoriteSubject{ID: 73, OrderNum: 9, SubjectName: x("Cat<&>")}, 99
	f := &favoritesAdminModRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesAdminModRenderSteps{WAPBookLockRenderSteps: b.p, GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != s.WML {
			panic("wrong live WML")
		}
		b.events = append(b.events, bookLockRenderEvent{"vs", nil})
		return x("VS"), nil
	}}
	return f
}

func favoritesCategoryText(v string) legacy.Text {
	v = strings.NewReplacer(
		"{NAME}", "\u5206\u7c7b\u540d\u79f0", "{ORDER}", "\u6392\u5e8f\u53f7", "{CAT}", "\u5206\u7c7b\u540d",
		"{MOD}", "\u4fee", "{DEL}", "\u5220", "{EMPTY}", "\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u6dfb\u52a0",
		"{CLEAR}", "\u6e05\u7a7a\u6211\u7684\u5206\u7c7b",
	).Replace(v)
	return favoritesActionText(v)
}

// These complete-body expectations are independently transcribed markup.
func favoritesAdminExpectedBody(html bool, info, kind string, custom bool) string {
	l := favoritesActionLang
	body := `<p align="left">`
	if html {
		body = `<div class="title">` + l("\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|my fav admin") + `</div><div class="tip">`
	}
	if info == "ADDOK" {
		body += `<b>` + l("\u6dfb\u52a0\u6210\u529f\uff01|\u6dfb\u52a0\u6210\u529f\uff01|add successfully!") + `</b><br/>`
	} else if info == "NULL" {
		body += `<b>` + l("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!") + `</b><br/>`
	}
	if html {
		body += `</div><div class="subtitle">`
	}
	body += `<a href="/root/back?x=1&amp;y=2&amp;sid=S<&>">[{BACK}]</a><br/>`
	if html {
		body += `</div><div class="content"><form name="f" action="/root/bbs/myfav_admin.aspx" method="post">`
		body += `{NAME}:<br/><input type="text" name="subjectname" value="New<&>"/><br/>{ORDER}:<br/><input type="text" name="ordernum" value="17" size="5"/>`
		body += `<input type="hidden" name="action" value="goadd" /><input type="hidden" name="siteid" value="1000" /><input type="hidden" name="classid" value="42" /><input type="hidden" name="backurl" value="back?x=1&amp;y=2" /><input type="hidden" name="sid" value="S<&>" />`
		body += `<input type="submit" name="g" value="` + l("\u6dfb\u52a0|\u6dfb\u52a0|submit") + `"/></form><hr/>`
	} else {
		body += `{NAME}:<br/><input type="text" name="subjectnameR17" value="New<&>"/><br/>{ORDER}:<br/><input type="text" name="ordernumR17" value="17" size="5"/>`
		body += `<anchor><go href="/root/bbs/myfav_admin.aspx" method="post" accept-charset="utf-8"><postfield name="action" value="goadd" /><postfield name="siteid" value="1000" /><postfield name="classid" value="42" /><postfield name="subjectname" value="$(subjectnameR17)" /><postfield name="ordernum" value="$(ordernumR17)" /><postfield name="backurl" value="back?x=1&amp;y=2" /><postfield name="sid" value="S<&>" />`
		body += `</go>` + l("\u6dfb\u52a0|\u6dfb\u52a0|submit") + `</anchor><br/>----------<br/>`
	}
	body += `{ORDER}|{CAT}<br/>`
	if kind == "rows" {
		body += `9|Cat<&>[<a href="/root/bbs/myfav_admin_mod.aspx?action=mod&amp;siteid=1000&amp;classid=0&amp;id=29&amp;backurl=U[back?x=1&amp;y=2]&amp;sid=S<&>">{MOD}</a>.<a href="/root/bbs/myfav_admin_del.aspx?action=del&amp;siteid=1000&amp;classid=0&amp;id=29&amp;backurl=U[back?x=1&amp;y=2]&amp;sid=S<&>">{DEL}</a>]<br/>`
	} else if kind == "null" {
		body += `{EMPTY}<br/>`
	}
	if html {
		body += `</div><div class="mylink">`
	} else {
		body += `----------<br/>`
	}
	body += `<a href="/root/bbs/myfav_admin_del.aspx?action=delall&amp;siteid=1000&amp;classid=0&amp;backurl=U[back?x=1&amp;y=2]&amp;sid=S<&>">{CLEAR}</a><br/>`
	body += `<a href="/root/bbs/myfav.aspx?siteid=1000&amp;classid=0&amp;sid=S<&>">{UP}</a> `
	if !custom {
		body += `<a href="/root/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=S<&>">{HOME}</a>VS`
	}
	if html {
		body += `</div>`
	} else {
		body += `</p>`
	}
	return body
}

func favoritesAdminModExpectedBody(html bool, info string, custom bool) string {
	l := favoritesActionLang
	body := `<p align="left">`
	if html {
		body = `<div class="title">` + l("\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class") + `</div><div class="tip">`
	}
	if info == "MODOK" {
		body += `<b>` + l("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|modify successfully!") + `</b><br/>`
	} else if info == "NULL" {
		body += `<b>` + l("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!") + `</b><br/>`
	}
	if html {
		body += `</div><div class="subtitle">`
	}
	body += `<a href="/root/back?x=1&amp;y=2&amp;sid=S<&>">[{BACK}]</a><br/>`
	if html {
		body += `</div><div class="content">`
	}
	if info != "MODOK" {
		if html {
			body += `<form name="f" action="/root/bbs/myfav_admin_mod.aspx" method="post">{NAME}:<br/><input type="text" name="subjectname" value="Cat<&>"/><br/>{ORDER}:<br/><input type="text" name="ordernum" value="9" size="5"/><br/>`
			body += `<input type="hidden" name="action" value="gomod" /><input type="hidden" name="siteid" value="1000" /><input type="hidden" name="classid" value="42" /><input type="hidden" name="id" value="73" /><input type="hidden" name="backurl" value="back?x=1&amp;y=2" /><input type="hidden" name="sid" value="S<&>" />`
			body += `<input type="submit" name="g" value="` + l("\u4fee\u6539|\u4fee\u6539|submit") + `"/></form>`
		} else {
			body += `{NAME}:<br/><input type="text" name="subjectnameR17" value="Cat<&>"/><br/>{ORDER}:<br/><input type="text" name="ordernumR17" value="9" size="5"/><br/>`
			body += `<anchor><go href="/root/bbs/myfav_admin_mod.aspx" method="post" accept-charset="utf-8"><postfield name="action" value="gomod" /><postfield name="siteid" value="1000" /><postfield name="classid" value="42" /><postfield name="id" value="73" /><postfield name="subjectname" value="$(subjectnameR17)" /><postfield name="ordernum" value="$(ordernumR17)" /><postfield name="backurl" value="back?x=1&amp;y=2" /><postfield name="sid" value="S<&>" />`
			body += `</go>` + l("\u4fee\u6539|\u4fee\u6539|submit") + `</anchor><br/>`
		}
	}
	if html {
		body += `</div><div class="mylink">`
	} else {
		body += `----------<br/>`
	}
	body += `<a href="/root/bbs/myfav_admin.aspx?siteid=1000&amp;classid=0&amp;sid=S<&>">{UP}</a> `
	if !custom {
		body += `<a href="/root/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=S<&>">{HOME}</a>VS`
	}
	if html {
		body += `</div>`
	} else {
		body += `</p>`
	}
	return body
}

func TestWAPFavoritesAdminRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5", ""} {
		for _, info := range []string{"", "ADDOK", "NULL", "OTHER"} {
			for _, kind := range []string{"rows", "null", "empty"} {
				t.Run(ver+"/"+info+"/"+kind, func(t *testing.T) {
					f := newFavoritesAdminRenderFixture(ver, info, "")
					if kind == "null" {
						f.s.Subjects = nil
					} else if kind == "empty" {
						f.s.Subjects = []*auth.WAPFavoriteSubject{}
					}
					ended, err := RenderWAPFavoritesAdmin(f.s, f.p)
					want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP["+favoritesActionLang("\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|my fav admin")+"]"), favoritesCategoryText(favoritesAdminExpectedBody(ver != "1", info, kind, false)), legacy.TextFromString("ERROR<&>DOWN\r\n\r\n\r\n"))
					if ended || err != nil || !reflect.DeepEqual(f.output, want) || f.s.Index != 99 {
						t.Fatalf("complete admin output %v/%v\ngot %q\nwant %q", ended, err, f.output.String(), want.String())
					}
					stages := []string{"response", "lang", "top", "write"}
					if ver != "1" {
						stages = append(stages, "lang")
					}
					if info == "ADDOK" || info == "NULL" {
						stages = append(stages, "lang")
					}
					stages = append(stages, "lang")
					if kind == "rows" {
						stages = append(stages, "encode", "encode")
					}
					if ver != "1" {
						stages = append(stages, "web")
					}
					stages = append(stages, "encode", "vs", "response", "write", "response", "write", "response", "down", "write", "response", "write")
					if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
						t.Fatal("admin receiver/callback sequence", myFavoritesEventStages(f.events), stages)
					}
				})
			}
		}
	}
}

func TestWAPFavoritesAdminModRenderFirstTemplateFullBody(t *testing.T) {
	for _, ver := range []string{"1", "2", "5", ""} {
		for _, info := range []string{"", "MODOK", "NULL", "OTHER"} {
			t.Run(ver+"/"+info, func(t *testing.T) {
				f := newFavoritesAdminModRenderFixture(ver, info, "")
				ended, err := RenderWAPFavoritesAdminMod(f.s, f.p)
				want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP["+favoritesActionLang("\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class")+"]"), favoritesCategoryText(favoritesAdminModExpectedBody(ver != "1", info, false)), legacy.TextFromString("ERROR<&>DOWN\r\n\r\n\r\n"))
				if ended || err != nil || !reflect.DeepEqual(f.output, want) || f.s.Index != 99 {
					t.Fatalf("complete mod output %v/%v\ngot %q\nwant %q", ended, err, f.output.String(), want.String())
				}
				stages := []string{"response", "lang", "top", "write"}
				if ver != "1" {
					stages = append(stages, "lang")
				}
				if info == "MODOK" || info == "NULL" {
					stages = append(stages, "lang")
				}
				if info != "MODOK" {
					stages = append(stages, "lang")
				}
				if ver != "1" {
					stages = append(stages, "web")
				}
				stages = append(stages, "vs", "response", "write", "response", "write", "response", "down", "write", "response", "write")
				if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
					t.Fatal("mod receiver/callback sequence", myFavoritesEventStages(f.events), stages)
				}
			})
		}
	}
}

func TestWAPFavoritesAdminRenderTwoEncodesAndWEBFieldSnapshots(t *testing.T) {
	x := legacy.TextFromString
	f := newFavoritesAdminRenderFixture("2", "", "[view]")
	calls := 0
	f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		calls++
		switch calls {
		case 1:
			if !reflect.DeepEqual(v, x("back?x=1&amp;y=2")) {
				t.Fatal("first encode input")
			}
			f.s.HTTPStart, f.s.SiteID, f.s.BackURL, f.s.SID = x("/new/"), x("2000"), x("back2"), x("S2")
			f.s.Subjects[0] = &auth.WAPFavoriteSubject{ID: 30, OrderNum: 10, SubjectName: x("Changed")}
			return x("E1"), nil
		case 2:
			if !reflect.DeepEqual(v, x("back2")) {
				t.Fatal("second encode rereads backurl")
			}
			f.s.HTTPStart, f.s.SiteID, f.s.SID = x("/after/"), x("3000"), x("S3")
			return x("E2"), nil
		case 3:
			if !reflect.DeepEqual(v, x("footer-back")) {
				t.Fatal("clear-all encode runs after WEB")
			}
			f.s.HTTPStart, f.s.SiteID, f.s.SID = x("/last/"), x("5000"), x("S5")
			return x("E3"), nil
		default:
			t.Fatal("unexpected encode", calls)
			return nil, nil
		}
	}
	f.p.WEB = func(column legacy.Text) (legacy.Text, error) {
		if !reflect.DeepEqual(column, x("42")) || calls != 2 {
			t.Fatal("WEB ordering/column")
		}
		f.s.HTTPStart, f.s.SiteID, f.s.BackURL, f.s.SID = x("/footer/"), x("4000"), x("footer-back"), x("S4")
		return x("[view]"), nil
	}
	f.p.GetVS, f.p.Down = nil, nil
	if ended, err := RenderWAPFavoritesAdmin(f.s, f.p); !ended || err != nil || calls != 3 {
		t.Fatal(ended, err, calls)
	}
	for _, want := range []string{
		`9|Cat<&>[<a href="/root/bbs/myfav_admin_mod.aspx?action=mod&amp;siteid=1000&amp;classid=0&amp;id=29&amp;backurl=E1&amp;sid=S2">`,
		`<a href="/new/bbs/myfav_admin_del.aspx?action=del&amp;siteid=2000&amp;classid=0&amp;id=30&amp;backurl=E2&amp;sid=S3">`,
		`<a href="/footer/bbs/myfav_admin_del.aspx?action=delall&amp;siteid=4000&amp;classid=0&amp;backurl=E3&amp;sid=S5">`,
		`<a href="/last/bbs/myfav.aspx?siteid=5000&amp;classid=0&amp;sid=S5">`,
	} {
		if !myFavoritesContainsText(f.output, x(want)) {
			t.Fatal("encode/WEB snapshot", want, f.output.String())
		}
	}
}

func TestWAPFavoritesAdminModRenderINFOReevaluationAndNilBook(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2"} {
		for _, start := range []string{"MODOK", "NULL"} {
			f := newFavoritesAdminModRenderFixture(ver, start, "")
			lang := f.p.GetLang
			f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
				if myFavoritesContainsText(v, x("modify successfully!")) {
					f.s.INFO = x("")
				} else if myFavoritesContainsText(v, x("not null!")) {
					f.s.INFO, f.s.Book = x("MODOK"), nil
				}
				return lang(v)
			}
			ended, err := RenderWAPFavoritesAdminMod(f.s, f.p)
			shown := myFavoritesContainsText(f.output, x(`name="subjectname`))
			if ended || err != nil || shown != (start == "MODOK") {
				t.Fatal("form rechecks INFO after message", ver, start, ended, err, shown)
			}
		}
		f := newFavoritesAdminModRenderFixture(ver, "MODOK", "")
		f.s.Book = nil
		if ended, err := RenderWAPFavoritesAdminMod(f.s, f.p); ended || err != nil {
			t.Fatal("MODOK must skip nil Book", ended, err)
		}
		f = newFavoritesAdminModRenderFixture(ver, "", "")
		f.s.Book = nil
		var clr *WAPPersonalRenderError
		if ended, err := RenderWAPFavoritesAdminMod(f.s, f.p); ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || !reflect.DeepEqual(f.output, x("response-prefix:TOP["+favoritesActionLang("\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class")+"]")) {
			t.Fatal("nil Book form fails before body Write", ended, err, f.output)
		}
	}
}

func TestWAPFavoritesCategoryRenderCustomCompleteBodies(t *testing.T) {
	x := legacy.TextFromString
	for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
		for _, mod := range []bool{false, true} {
			var base *bookLockRenderFixture
			var invoke func() (bool, error)
			var body legacy.Text
			if mod {
				f := newFavoritesAdminModRenderFixture("2", "", web)
				f.p.GetVS, f.p.Down = nil, nil
				base, invoke = f.bookLockRenderFixture, func() (bool, error) { return RenderWAPFavoritesAdminMod(f.s, f.p) }
				body = favoritesCategoryText(favoritesAdminModExpectedBody(true, "", true))
			} else {
				f := newFavoritesAdminRenderFixture("2", "ADDOK", web)
				f.p.GetVS, f.p.Down = nil, nil
				base, invoke = f.bookLockRenderFixture, func() (bool, error) { return RenderWAPFavoritesAdmin(f.s, f.p) }
				body = favoritesCategoryText(favoritesAdminExpectedBody(true, "ADDOK", "rows", true))
			}
			ended, err := invoke()
			want := x("C[no-slot]")
			if web != "no-slot" {
				want = bookReplyRenderConcat(x("C[A"), body, x("B"), body, x("Z]"))
			}
			if !ended || err != nil || !reflect.DeepEqual(base.output, want) || myFavoritesContainsText(base.output, x("ERROR<&>")) {
				t.Fatal("custom full body/ERROR scope", mod, ended, err, base.output.String(), want.String())
			}
			stages := []string{"response", "lang", "top", "write", "lang"}
			if !mod {
				stages = append(stages, "lang")
			}
			stages = append(stages, "lang")
			if !mod {
				stages = append(stages, "encode", "encode")
			}
			stages = append(stages, "web")
			if !mod {
				stages = append(stages, "encode")
			}
			stages = append(stages, "response", "clear", "response", "convert", "write", "response", "end")
			if !reflect.DeepEqual(myFavoritesEventStages(base.events), stages) {
				t.Fatal("custom response sequence", mod, myFavoritesEventStages(base.events), stages)
			}
		}
	}
}

func TestWAPFavoritesCategoryRenderLiveSeparateERROR(t *testing.T) {
	x := legacy.TextFromString
	for _, mod := range []bool{false, true} {
		var base *bookLockRenderFixture
		var invoke func() (bool, error)
		var errorField *legacy.Text
		if mod {
			f := newFavoritesAdminModRenderFixture("2", "", "")
			base, errorField = f.bookLockRenderFixture, &f.s.ERROR
			response, calls := f.p.Response, 0
			f.p.Response = func() (func(legacy.Text) error, error) {
				calls++
				if calls == 3 {
					*errorField = x("LATE-ERROR")
				}
				return response()
			}
			invoke = func() (bool, error) { return RenderWAPFavoritesAdminMod(f.s, f.p) }
		} else {
			f := newFavoritesAdminRenderFixture("2", "", "")
			base, errorField = f.bookLockRenderFixture, &f.s.ERROR
			response, calls := f.p.Response, 0
			f.p.Response = func() (func(legacy.Text) error, error) {
				calls++
				if calls == 3 {
					*errorField = x("LATE-ERROR")
				}
				return response()
			}
			invoke = func() (bool, error) { return RenderWAPFavoritesAdmin(f.s, f.p) }
		}
		if ended, err := invoke(); ended || err != nil || !myFavoritesContainsText(base.output, x("LATE-ERRORDOWN\r\n\r\n\r\n")) || myFavoritesContainsText(base.output, x("ERROR<&>")) {
			t.Fatal("ERROR read after its own Response receiver", mod, ended, err, base.output.String())
		}
	}
}

func TestWAPFavoritesCategoryRenderRawUTF16IndependentBodies(t *testing.T) {
	x := legacy.TextFromString
	raw := legacy.Text{0xd800, '<', '&', 0, 0xdc00}
	for _, mod := range []bool{false, true} {
		var base *bookLockRenderFixture
		var steps *WAPBookLockRenderSteps
		var invoke func() (bool, error)
		var markup string
		if mod {
			f := newFavoritesAdminModRenderFixture("2", "", "custom")
			f.s.SID, f.s.Book.SubjectName, f.s.WML = raw, raw, nil
			base, steps = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps
			invoke = func() (bool, error) { return RenderWAPFavoritesAdminMod(f.s, f.p) }
			markup = favoritesAdminModExpectedBody(true, "", true)
		} else {
			f := newFavoritesAdminRenderFixture("2", "", "custom")
			f.s.SID, f.s.SubjectName, f.s.Subjects[0].SubjectName, f.s.WML = raw, raw, raw, nil
			base, steps = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps
			invoke = func() (bool, error) { return RenderWAPFavoritesAdmin(f.s, f.p) }
			markup = favoritesAdminExpectedBody(true, "", "rows", true)
		}
		markup = strings.NewReplacer("S<&>", "{RAW}", "Cat<&>", "{RAW}", "New<&>", "{RAW}").Replace(markup)
		body := legacy.Text{}
		for i, part := range strings.Split(markup, "{RAW}") {
			if i != 0 {
				body = append(body, raw...)
			}
			body = append(body, favoritesCategoryText(part)...)
		}
		steps.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != nil {
				t.Fatal("nil WML must be forwarded")
			}
			return bookReplyRenderConcat(legacy.Text{0xd800}, x("[view]/[view]"), legacy.Text{0xdc00}), nil
		}
		ended, err := invoke()
		want := bookReplyRenderConcat(legacy.Text{0xd800}, body, x("/"), body, legacy.Text{0xdc00})
		if !ended || err != nil || !reflect.DeepEqual(base.output, want) {
			t.Fatal("independent raw name/SID/full body expectation", mod, ended, err, base.output, want)
		}
	}
}

func TestWAPFavoritesCategoryRenderResponseErrorWriteBoundary(t *testing.T) {
	marker := errors.New("marker")
	x := legacy.TextFromString
	for _, mod := range []bool{false, true} {
		var base *bookLockRenderFixture
		var steps *WAPBookLockRenderSteps
		var invoke func() (bool, error)
		var title, markup string
		if mod {
			f := newFavoritesAdminModRenderFixture("2", "", "")
			base, steps = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps
			invoke = func() (bool, error) { return RenderWAPFavoritesAdminMod(f.s, f.p) }
			title, markup = "\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class", favoritesAdminModExpectedBody(true, "", false)
		} else {
			f := newFavoritesAdminRenderFixture("2", "", "")
			base, steps = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps
			invoke = func() (bool, error) { return RenderWAPFavoritesAdmin(f.s, f.p) }
			title, markup = "\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|my fav admin", favoritesAdminExpectedBody(true, "", "rows", false)
		}
		response, calls := steps.Response, 0
		steps.Response = func() (func(legacy.Text) error, error) {
			calls++
			writer, err := response()
			if calls == 3 {
				return func(legacy.Text) error { return marker }, nil
			}
			return writer, err
		}
		ended, err := invoke()
		want := bookReplyRenderConcat(x("response-prefix:TOP["+favoritesActionLang(title)+"]"), favoritesCategoryText(markup))
		if ended || !errors.Is(err, marker) || !reflect.DeepEqual(base.output, want) {
			t.Fatal("separate ERROR Write fails after complete body, before Down", mod, ended, err, base.output.String(), want.String())
		}
	}
}

func TestWAPFavoritesCategoryRenderReachedNullsAndFailures(t *testing.T) {
	marker := errors.New("marker")
	for _, mod := range []bool{false, true} {
		for _, mode := range []string{"web", "vs", "down", "convert", "end", "null-web"} {
			var base *bookLockRenderFixture
			var steps *WAPBookLockRenderSteps
			var vs *func(*auth.WAPWMLContext) (legacy.Text, error)
			var invoke func() (bool, error)
			if mod {
				f := newFavoritesAdminModRenderFixture("2", "", "")
				base, steps, vs = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps, &f.p.GetVS
				invoke = func() (bool, error) { return RenderWAPFavoritesAdminMod(f.s, f.p) }
			} else {
				f := newFavoritesAdminRenderFixture("2", "", "")
				base, steps, vs = f.bookLockRenderFixture, &f.p.WAPBookLockRenderSteps, &f.p.GetVS
				invoke = func() (bool, error) { return RenderWAPFavoritesAdmin(f.s, f.p) }
			}
			switch mode {
			case "web":
				steps.WEB = nil
			case "vs":
				*vs = nil
			case "down":
				steps.Down = nil
			case "convert":
				base.web, steps.Convert = legacy.TextFromString("custom"), nil
			case "end":
				base.web = legacy.TextFromString("custom")
				steps.End = func() error { return marker }
			case "null-web":
				base.web, *vs, steps.Down = nil, nil, nil
				steps.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
					if v != nil {
						t.Fatal("null WEB must remain null")
					}
					return legacy.TextFromString("null-converted"), nil
				}
			}
			ended, err := invoke()
			if mode == "end" {
				if !ended || !errors.Is(err, marker) {
					t.Fatal(mod, mode, ended, err)
				}
			} else if mode == "null-web" {
				if !ended || err != nil || !reflect.DeepEqual(base.output, legacy.TextFromString("null-converted")) {
					t.Fatal(mod, mode, ended, err, base.output)
				}
			} else if ended || !errors.Is(err, auth.ErrWAPFavoritesPending) {
				t.Fatal(mod, mode, ended, err)
			}
		}
	}
	f := newFavoritesAdminRenderFixture("1", "", "ignored")
	f.p.WEB, f.p.Convert, f.p.Clear, f.p.End = nil, nil, nil, nil
	f.s.SubjectName, f.s.OrderNum, f.s.INFO, f.s.Subjects[0].SubjectName = nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesAdmin(f.s, f.p); ended || err != nil || !myFavoritesContainsText(f.output, legacy.TextFromString(`value=""`)) {
		t.Fatal("WML/null concatenation", ended, err)
	}
	f = newFavoritesAdminRenderFixture("2", "", "")
	f.s.Subjects = []*auth.WAPFavoriteSubject{nil}
	var clr *WAPPersonalRenderError
	if ended, err := RenderWAPFavoritesAdmin(f.s, f.p); ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" {
		t.Fatal("null row", ended, err)
	}
	f = newFavoritesAdminRenderFixture("1", "", "")
	f.p.URLEncode = nil
	f.s.Subjects = nil
	if ended, err := RenderWAPFavoritesAdmin(f.s, f.p); ended || !errors.Is(err, auth.ErrWAPFavoritesPending) {
		t.Fatal("clear-all still requires encode with nil subjects", ended, err)
	}
	if ended, err := RenderWAPFavoritesAdmin(nil, WAPFavoritesAdminRenderSteps{}); ended || err == nil {
		t.Fatal("nil admin frame", ended, err)
	}
	if ended, err := RenderWAPFavoritesAdminMod(nil, WAPFavoritesAdminModRenderSteps{}); ended || err == nil {
		t.Fatal("nil mod frame", ended, err)
	}
}
