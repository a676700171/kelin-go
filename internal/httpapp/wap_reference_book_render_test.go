package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func referenceHTTPPrepared(t *testing.T) *wapReferenceBookViewFrame {
	t.Helper()
	x := legacy.TextFromString
	r, err := auth.NewWAPReferenceBookViewPreparation(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s := r.Page
	s.SiteID, s.ClassID, s.ID, s.LPage, s.SID, s.HTTPStart = x("1000"), x("873"), x("568"), x("4"), x("sid"), x("/")
	s.UserID, s.Ver, s.Lang, s.Type, s.ThreePageType = x("0"), x("2"), x("0"), x("1"), x("1")
	s.Content, s.LinkURL, s.DownLink, s.ERROR, s.STypeLink = x("<prepared-body/>"), x(""), x(""), x(""), x("")
	s.Book = &auth.WAPBBSModel{ID: 568, BookRe: 1, BookTitle: x("title"), BookPub: x("99"), BookContent: x("RAW-SECRET-DO-NOT-RENDER"), WhyLock: x("")}
	u := auth.NewWAPUserModel()
	u.UserID, u.City, u.IDName, u.Nickname, u.HeadImg, u.MoneyName, u.IsOnline = 99, x("City"), x("02"), x("Author"), x("a.gif"), x(""), x("0")
	s.ToUser = u
	s.Site = &auth.WAPUserModel{Version: x(""), LvlNumer: x("0_Starter_L1"), LvlTimeImg: x(""), SiteMoneyName: x("Coin")}
	s.Class = &auth.WAPClassModel{Name: x("Forum"), Admin: x(""), SmallImg: x(""), TopicID: x("")}
	s.Ad = &auth.WAPAdShowModel{ThreeShowTop: x(""), ThreeShowDown: x("")}
	s.WML = &auth.WAPWMLContext{Ver: x("2"), Lang: x("0"), HTTPStart: x("/"), SiteID: x("1000"), ShowLink: x("0"), ManagerLevel: x("02")}
	s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{ID: 12, UserID: 7, Nickname: x("Reply"), Content: x("<prepared-reply/>"), Reference: &auth.WAPReferenceReplyData{Sex: x("1"), IsOnline: x("0"), HeadImg: x("r.gif")}}}}
	r.ShowAjax, r.ReplyBeforeLogin = x("0"), x("0")
	return &wapReferenceBookViewFrame{Preparation: r, Book: &auth.WAPReferenceBookModel{Model: s.Book, Data: auth.WAPReferenceBookData{MyGetMoney: 3}}, ReplyUsers: &auth.WAPReferenceReplyUsers{Page: s, Prepared: true}}
}

func TestWAPReferenceBookRenderRealTransportProfileAndSession(t *testing.T) {
	for _, web := range []bool{false, true} {
		for _, locked := range []int64{0, 1} {
			x := legacy.TextFromString
			f := runtimeWAPRender(t)
			frame := referenceHTTPPrepared(t)
			s := frame.Preparation.Page
			s.Book.IsLock = locked
			store := bookListLifecycleSession(t, nil)
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_view.aspx?siteid=1000&classid=873&id=568", nil)
			h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
			top, down, converted := 0, 0, 0
			base := auth.WAPHomepageSteps{}
			base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { top++; return x("<TOP>"), nil }
			base.Page.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { down++; return x("<DOWN>"), nil }
			base.Page.Convert = func(v legacy.Text, current *auth.WAPWMLContext) (legacy.Text, error) {
				if current != s.WML {
					t.Fatal("WML cloned")
				}
				converted++
				return v, nil
			}
			p := render.WAPReferenceBookViewRenderSteps{Content: render.WAPReferenceBookViewContentSteps{Common: render.WAPBookViewUpperRenderSteps{ShowWEBView: func(legacy.Text) (legacy.Text, error) {
				if web {
					return x("<WEB>[view]</WEB>"), nil
				}
				return x(""), nil
			}}}}
			p, err = f.bindReferenceBookViewRender(context.Background(), frame, h, session, base, p)
			if err != nil || top != 0 || down != 0 || converted != 0 || len(h.buffer) != 0 {
				t.Fatal("eager binding", err)
			}
			ended, err := render.RenderWAPReferenceBookView(s, p)
			if web {
				if !ended || !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || down != 0 {
					t.Fatal(web, locked, ended, err, down)
				}
			} else {
				if ended || err != nil || h.ended || down != 1 {
					t.Fatal(web, locked, ended, err, down)
				}
				if err := h.Complete(); err != nil {
					t.Fatal(err)
				}
			}
			body := w.Body.String()
			for _, marker := range []string{`class="titleview"`, `class="bbslouzhu"`, `id="bbsviewinfo"`, `id="bbsrelist"`, `<prepared-reply/>`, `src="/bbs/head/a.gif"`} {
				if !strings.Contains(body, marker) {
					t.Fatal("reference marker missing", marker, body)
				}
			}
			// JavaScript contains the input spelling too; inspect actual markup,
			// not a string inside the response-token parser's source.
			var inputs []string
			z := html.NewTokenizer(strings.NewReader(body))
			for z.Next() != html.ErrorToken {
				token := z.Token()
				if (token.Type != html.StartTagToken && token.Type != html.SelfClosingTagToken) || token.Data != "input" {
					continue
				}
				var name, kind, value string
				for _, attr := range token.Attr {
					switch attr.Key {
					case "name":
						name = attr.Val
					case "type":
						kind = attr.Val
					case "value":
						value = attr.Val
					}
				}
				if name == "actiontoken" && kind == "hidden" {
					inputs = append(inputs, value)
				}
			}
			if z.Err() != io.EOF {
				t.Fatal(z.Err())
			}
			wantInputs := 0
			if locked == 0 {
				wantInputs = 1
			}
			if strings.Contains(body, "RAW-SECRET") || strings.Contains(body, "<prepared-body/>") != (locked == 0) || len(inputs) != wantInputs || top != 1 || converted != 1 {
				t.Fatal(web, locked, top, converted, body)
			}
			key := auth.WAPReferenceActionTokenKey(x("bbs_reply_add"), x("568:1000:873"))
			token, found := session.GetText(key.String())
			if found != (locked == 0) || (found && inputs[0] != token.String()) {
				t.Fatal("form did not use actual session token", found)
			}
			if web && (!strings.HasPrefix(body, "<WEB><!--web-->") || strings.Contains(body, "<TOP>") || strings.Contains(body, "<DOWN>")) {
				t.Fatal(body)
			}
		}
	}
}

func TestWAPReferenceBookRenderPreparedIdentityAndPureLeaves(t *testing.T) {
	f := runtimeWAPRender(t)
	frame := referenceHTTPPrepared(t)
	s := frame.Preparation.Page
	x := legacy.TextFromString
	p, err := f.bindReferenceBookViewRender(context.Background(), frame, nil, nil, auth.WAPHomepageSteps{}, render.WAPReferenceBookViewRenderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Content.MyGetMoney(&auth.WAPBBSModel{}); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal(err)
	}
	if n, err := p.Content.MyGetMoney(s.Book); err != nil || n != 3 {
		t.Fatal(n, err)
	}
	sample := legacy.Text{'a', 0xd800, 0xdc00, 'b'}
	got, err := p.Author.Left(sample, 2)
	if err != nil || len(got) != 2 || got[1] != 0xd800 {
		t.Fatal(got, err)
	}
	if got, err := p.Author.Left(nil, -1); err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	if at, err := p.Author.IndexOf(x("a/b"), x("/")); err != nil || at != 1 {
		t.Fatal(at, err)
	}
	frame.ReplyUsers.Prepared = false
	if _, err := p.Replies.ColorNickname(x("7"), x("R")); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal("unprepared users became plain nickname", err)
	}
	frame.Preparation.Page = bookViewLifecycleState(t)
	if _, err := p.Actions.ShowAjax(s); !errors.Is(err, auth.ErrWAPBookViewPending) {
		t.Fatal(err)
	}
}
