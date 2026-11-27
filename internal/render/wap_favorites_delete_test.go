package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type favoritesDeleteRenderFixture struct {
	*bookLockRenderFixture
	s *auth.WAPFavoritesDeleteState
	p WAPFavoritesDeleteRenderSteps
}

func newFavoritesDeleteRenderFixture(ver, info, action, web string) *favoritesDeleteRenderFixture {
	x := legacy.TextFromString
	b := newBookLockRenderFixture(ver, "", "", web)
	s := auth.NewWAPFavoritesDeleteState(x("instance"))
	s.WAPLoadBodyState = b.s.WAPLoadBodyState
	s.SID, s.BackURL, s.ID, s.Page = x("S<&>"), x("back?x=1&amp;y=2"), x("73"), x("4")
	s.INFO, s.Action, s.FavoriteTypeID, s.ERROR = x(info), x(action), x("23"), x("ERROR<&>")
	s.Index = 99
	f := &favoritesDeleteRenderFixture{bookLockRenderFixture: b, s: s}
	f.p = WAPFavoritesDeleteRenderSteps{WAPBookLockRenderSteps: b.p, URLEncode: func(v legacy.Text) (legacy.Text, error) {
		b.events = append(b.events, bookLockRenderEvent{"encode", []legacy.Text{v}})
		return bookReplyRenderConcat(x("U["), v, x("]")), nil
	}}
	return f
}

func favoritesDeleteRenderCall(subject bool) func(*auth.WAPFavoritesDeleteState, WAPFavoritesDeleteRenderSteps) (bool, error) {
	if subject {
		return RenderWAPFavoritesSubjectDelete
	}
	return RenderWAPFavoritesDelete
}

// Independent markup literals, not captured output or renderer helpers.
func favoritesDeleteExpectedBody(html, subject bool, info, action string) string {
	destination, parent := "favlist_del", "favlist"
	if subject {
		destination, parent = "myfav_admin_del", "myfav_admin"
	}
	body := "<p>ERROR<&>"
	if html {
		body = `<div class="title">` + favoritesActionLang("\u5220\u9664|\u5220\u9664|delete") + `</div>ERROR<&><div class="tip">`
	}
	if info == "" {
		body += `<a href="/root/bbs/` + destination + `.aspx?action=go` + action + `&amp;siteid=1000&amp;classid=42&amp;id=73&amp;page=4&amp;favtypeid=23&amp;backurl=U[back?x=1&amp;y=2]&amp;sid=S<&>">`
		body += favoritesActionLang("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES") + `</a><br/>`
	} else if info == "OK" {
		body += `<b>` + favoritesActionLang("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!") + `</b><br/>`
	}
	if html {
		body += `</div><div class="mylink">`
	}
	body += `<a href="/root/bbs/` + parent + `.aspx?siteid=1000&amp;classid=42&amp;favtypeid=23&amp;backurl=U[back?x=1&amp;y=2]&amp;page=4&amp;sid=S<&>">{UP}</a>`
	if html {
		body += `</div>`
	} else {
		body += `</p>`
	}
	return body
}

func TestWAPFavoritesDeleteRenderFirstTemplatesFullBody(t *testing.T) {
	for _, subject := range []bool{false, true} {
		for _, ver := range []string{"1", "2", "5", ""} {
			for _, info := range []string{"", "OK", "OTHER", "NULL"} {
				for _, action := range []string{"del", "delall"} {
					name := ver + "/" + info + "/" + action
					if subject {
						name = "subject/" + name
					}
					t.Run(name, func(t *testing.T) {
						f := newFavoritesDeleteRenderFixture(ver, info, action, "")
						ended, err := favoritesDeleteRenderCall(subject)(f.s, f.p)
						want := bookReplyRenderConcat(legacy.TextFromString("response-prefix:TOP["+favoritesActionLang("\u5220\u9664|\u5220\u9664|delete")+"]"), favoritesActionText(favoritesDeleteExpectedBody(ver != "1", subject, info, action)), legacy.TextFromString("DOWN\r\n\r\n\r\n"))
						if ended || err != nil || !reflect.DeepEqual(f.output, want) || f.s.Index != 99 {
							t.Fatalf("complete first-template output differs: %v/%v\ngot %q\nwant %q", ended, err, f.output.String(), want.String())
						}
						stages := []string{"response", "lang", "top", "write"}
						if ver != "1" {
							stages = append(stages, "lang")
						}
						if info == "" {
							stages = append(stages, "encode", "lang")
						} else if info == "OK" {
							stages = append(stages, "lang")
						}
						stages = append(stages, "encode")
						if ver != "1" {
							stages = append(stages, "web")
						}
						stages = append(stages, "response", "write", "response", "down", "write", "response", "write")
						if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
							t.Fatal("receiver/callback sequence", myFavoritesEventStages(f.events), stages)
						}
					})
				}
			}
		}
	}
}

func TestWAPFavoritesDeleteRenderEncodingAndLanguageSnapshots(t *testing.T) {
	x := legacy.TextFromString
	for _, subject := range []bool{false, true} {
		f := newFavoritesDeleteRenderFixture("2", "", "del", "[view]")
		calls := 0
		f.p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
			calls++
			if calls == 1 {
				if !reflect.DeepEqual(v, x("back?x=1&amp;y=2")) {
					t.Fatal("first encode operand")
				}
				f.s.HTTPStart, f.s.SiteID, f.s.ClassID, f.s.ID = x("/new/"), x("2000"), x("43"), x("74")
				f.s.Page, f.s.FavoriteTypeID, f.s.BackURL, f.s.SID = x("5"), x("24"), x("back2"), x("S2")
				return x("E1"), nil
			}
			if !reflect.DeepEqual(v, x("back2")) {
				t.Fatal("second encode rereads backurl")
			}
			f.s.HTTPStart, f.s.Page, f.s.SID = x("/too-late/"), x("7"), x("S4")
			return x("E2"), nil
		}
		lang := f.p.GetLang
		f.p.GetLang = func(v legacy.Text) (legacy.Text, error) {
			if myFavoritesContainsText(v, x("Are you sure? YES")) {
				f.s.Page, f.s.FavoriteTypeID, f.s.SID = x("6"), x("25"), x("S3")
			}
			return lang(v)
		}
		f.p.Down = nil
		if ended, err := favoritesDeleteRenderCall(subject)(f.s, f.p); !ended || err != nil || calls != 2 {
			t.Fatal(ended, err, calls)
		}
		destination, parent := "favlist_del", "favlist"
		if subject {
			destination, parent = "myfav_admin_del", "myfav_admin"
		}
		for _, want := range []string{
			`<a href="/root/bbs/` + destination + `.aspx?action=godel&amp;siteid=1000&amp;classid=42&amp;id=73&amp;page=4&amp;favtypeid=23&amp;backurl=E1&amp;sid=S2">`,
			`<a href="/new/bbs/` + parent + `.aspx?siteid=2000&amp;classid=43&amp;favtypeid=25&amp;backurl=E2&amp;page=7&amp;sid=S4">`,
		} {
			if !myFavoritesContainsText(f.output, x(want)) {
				t.Fatal("encoding/language snapshot", want, f.output.String())
			}
		}
		if myFavoritesContainsText(f.output, x("/too-late/")) {
			t.Fatal("backlink prefix evaluated after encoding")
		}
	}
}

func TestWAPFavoritesDeleteRenderCustomAndRawUTF16(t *testing.T) {
	x := legacy.TextFromString
	for _, subject := range []bool{false, true} {
		for _, web := range []string{"A[view]B[view]Z", "no-slot"} {
			f := newFavoritesDeleteRenderFixture("2", "", "delall", web)
			f.p.Down = nil
			ended, err := favoritesDeleteRenderCall(subject)(f.s, f.p)
			body := favoritesActionText(favoritesDeleteExpectedBody(true, subject, "", "delall"))
			want := x("C[no-slot]")
			if web != "no-slot" {
				want = bookReplyRenderConcat(x("C[A"), body, x("B"), body, x("Z]"))
			}
			if !ended || err != nil || !reflect.DeepEqual(f.output, want) {
				t.Fatal("custom full body", ended, err, f.output.String(), want.String())
			}
			stages := []string{"response", "lang", "top", "write", "lang", "encode", "lang", "encode", "web", "response", "clear", "response", "convert", "write", "response", "end"}
			if !reflect.DeepEqual(myFavoritesEventStages(f.events), stages) {
				t.Fatal("custom receiver sequence", myFavoritesEventStages(f.events))
			}
		}
	}
	f := newFavoritesDeleteRenderFixture("2", "", "del", "A[view]Z")
	raw := legacy.Text{0xd800, '<', '&', 0, 0xdc00}
	f.s.SID = raw
	parts := strings.Split(favoritesDeleteExpectedBody(true, false, "", "del"), "S<&>")
	body := legacy.Text{}
	for i, part := range parts {
		if i != 0 {
			body = append(body, raw...)
		}
		body = append(body, favoritesActionText(part)...)
	}
	if ended, err := RenderWAPFavoritesDelete(f.s, f.p); !ended || err != nil || !reflect.DeepEqual(f.output, bookReplyRenderConcat(x("C[A"), body, x("Z]"))) {
		t.Fatal("raw SID independently expected body", ended, err, f.output)
	}
}

func TestWAPFavoritesDeleteRenderNullsAndReachedFailures(t *testing.T) {
	marker := errors.New("marker")
	for _, mode := range []string{"encode", "web", "down", "converted", "end"} {
		t.Run(mode, func(t *testing.T) {
			f := newFavoritesDeleteRenderFixture("2", "OK", "godel", "")
			switch mode {
			case "encode":
				f.p.URLEncode = nil
			case "web":
				f.p.WEB = nil
			case "down":
				f.p.Down = nil
			case "converted":
				f.web = legacy.TextFromString("custom")
				f.p.Convert = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return nil, nil }
			case "end":
				f.web = legacy.TextFromString("custom")
				f.p.End = func() error { return marker }
			}
			ended, err := RenderWAPFavoritesDelete(f.s, f.p)
			if mode == "end" {
				if !ended || !errors.Is(err, marker) {
					t.Fatal(ended, err)
				}
			} else if mode == "converted" {
				var clr *WAPPersonalRenderError
				if ended || !errors.As(err, &clr) || clr.Kind != "System.NullReferenceException" || len(f.output) != 0 {
					t.Fatal(ended, err, f.output)
				}
			} else if ended || !errors.Is(err, auth.ErrWAPFavoritesPending) {
				t.Fatal(ended, err)
			}
		})
	}
	f := newFavoritesDeleteRenderFixture("1", "", "del", "ignored")
	f.p.WEB, f.p.Clear, f.p.Convert, f.p.End = nil, nil, nil, nil
	if ended, err := RenderWAPFavoritesDelete(f.s, f.p); ended || err != nil {
		t.Fatal("WML must not reach WEB", ended, err)
	}
	f = newFavoritesDeleteRenderFixture("2", "", "del", "")
	f.s.INFO = nil
	if ended, err := RenderWAPFavoritesDelete(f.s, f.p); ended || err != nil || myFavoritesContainsText(f.output, legacy.TextFromString("action=go")) || myFavoritesContainsText(f.output, legacy.TextFromString("Deleted successfully!")) {
		t.Fatal("nil INFO differs from empty", ended, err)
	}
	f = newFavoritesDeleteRenderFixture("2", "", "del", "")
	f.web = nil
	f.p.Down = nil
	f.p.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if v != nil {
			t.Fatal("nil WEB operand")
		}
		return legacy.TextFromString("null-converted"), nil
	}
	if ended, err := RenderWAPFavoritesDelete(f.s, f.p); !ended || err != nil || !reflect.DeepEqual(f.output, legacy.TextFromString("null-converted")) {
		t.Fatal("nil WEB is custom", ended, err)
	}
	for _, state := range []*auth.WAPFavoritesDeleteState{nil, {}, {WAPMyFavoritesState: &auth.WAPMyFavoritesState{}}} {
		if ended, err := RenderWAPFavoritesDelete(state, WAPFavoritesDeleteRenderSteps{}); ended || err == nil {
			t.Fatal("nil frame", ended, err)
		}
	}
}
