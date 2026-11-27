package httpapp

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func TestBookViewRenderBindingLazyPureDefaultsAndLiveQuery(t *testing.T) {
	text := legacy.TextFromString
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_view.aspx?siteid=1000&id=12", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	f := LegacyFlow{}
	p := f.bindBookViewRender(context.Background(), s, h, auth.WAPHomepageSteps{}, render.WAPBookViewRenderSteps{})
	if h.committed || h.ended || len(h.buffer) != 0 {
		t.Fatal("binding produced output")
	}
	level := text("0|10_初级|高级_L1|L2")
	handle, err := p.Upper.Handle(level, 2, 11, text("1"))
	if err != nil || handle.String() != "高级" {
		t.Fatal("rank default differs", handle, err)
	}
	rank, err := p.Upper.Level(level, 2, 11, text("1"))
	if err != nil || rank.String() != "L2" {
		t.Fatal("level default differs", rank, err)
	}
	medal, err := p.Upper.Medal(nil, text("/"))
	if err != nil || medal == nil || len(medal) != 0 {
		t.Fatal("empty medal performed culture lookup", medal, err)
	}
	s.Lang = text("0")
	label, err := p.Upper.GetLang(text("甲|乙|C"))
	if err != nil || label.String() != "甲" {
		t.Fatal(label, err)
	}
	s.Lang = text("2")
	label, err = p.Upper.GetLang(text("甲|乙|C"))
	if err != nil || label.String() != "C" {
		t.Fatal("language snapshot instead of live read", label, err)
	}
	s.SiteID = text("1000")
	query, err := p.Upper.Query()
	if err != nil || !strings.Contains(query.String(), "book_view.aspx") {
		t.Fatal("real query unavailable", query, err)
	}
	if _, err := p.Upper.SmallType(text("1000"), text("8")); !errors.Is(err, auth.ErrWAPSmallTypeNamePending) {
		t.Fatal("missing cache fabricated topic", err)
	}
	if _, err := p.Upper.ShowWEBView(text("42")); !errors.Is(err, auth.ErrWAPWebTemplatePending) {
		t.Fatal("missing WEB dependency fabricated template", err)
	}
	stop := errors.New("override")
	p = f.bindBookViewRender(context.Background(), s, nil, auth.WAPHomepageSteps{}, render.WAPBookViewRenderSteps{Upper: render.WAPBookViewUpperRenderSteps{Query: func() (legacy.Text, error) { return nil, stop }}, Tail: render.WAPBookViewTailRenderSteps{Write: func(legacy.Text) error { return stop }}})
	if _, err := p.Upper.Query(); err != stop || p.Tail.Response != nil {
		t.Fatal("explicit override replaced or eagerly ran default", err)
	}
}

// This exercises the real request transport and pure/culture helpers with
// controlled chrome/WEB, not a registered route, SQL fixture or login success.
func TestBookViewRenderSharedFrameTransportAndWEBEnd(t *testing.T) {
	text := legacy.TextFromString
	for _, web := range []bool{false, true} {
		f := runtimeWAPRender(t)
		s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
		s.SiteID, s.ClassID, s.ID, s.LPage, s.SID, s.HTTPStart = text("1000"), text("42"), text("101"), text("2"), text("sid"), text("/")
		s.Ver, s.Lang, s.Type, s.ThreePageType = text("2"), text("0"), text("1"), text("1")
		s.Content, s.LinkURL, s.DownLink, s.ERROR, s.STypeLink = text("<raw-body>"), text(""), text(""), text(""), text("")
		s.Book = &auth.WAPBBSModel{BookTitle: text("标题"), BookAuthor: text("楼主"), BookPub: text("99"), WhyLock: text("")}
		user := &auth.WAPUserModel{City: text(" \t"), MoneyName: text("XinZhang.png"), IDName: text("02"), IsOnline: text("0"), Remark: text("签名")}
		s.ToUser = user
		s.Site = &auth.WAPUserModel{LvlNumer: text("0_新手_L1"), LvlTimeImg: text("")}
		s.Class = &auth.WAPClassModel{Name: text("论坛")}
		s.Ad = &auth.WAPAdShowModel{ThreeShowTop: text(""), ThreeShowDown: text("")}
		b, pre := text(""), text("")
		s.HTML, s.PreNextTitle = &b, &pre
		s.WML = &auth.WAPWMLContext{Ver: text("2"), ShowLink: text("0"), ManagerLevel: text("02")}
		wml, builder, book := s.WML, s.HTML, s.Book
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("GET", "http://localhost/bbs/book_view.aspx?siteid=1000&classid=42&id=101", nil)
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		calls := 0
		base := auth.WAPHomepageSteps{}
		base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { calls++; return text("<TOP>"), nil }
		base.Page.Down = func(w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != wml {
				t.Fatal("WML replaced")
			}
			calls++
			return text("<DOWN>"), nil
		}
		base.Page.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			if w != wml {
				t.Fatal("WML replaced")
			}
			return v, nil
		}
		p := render.WAPBookViewRenderSteps{Upper: render.WAPBookViewUpperRenderSteps{ShowWEBView: func(legacy.Text) (legacy.Text, error) {
			if web {
				return text("<WEB>[view]</WEB>"), nil
			}
			return text(""), nil
		}}}
		p = f.bindBookViewRender(context.Background(), s, h, base, p)
		if calls != 0 || len(h.buffer) != 0 {
			t.Fatal("binding invoked chrome")
		}
		ended, err := render.RenderWAPBookView(s, p)
		if s.WML != wml || s.HTML != builder || s.Book != book || s.ToUser != user || user.City.String() != "交友" {
			t.Fatal("shared page/model mutation lost")
		}
		if web {
			if !ended || !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || calls != 1 || !strings.HasPrefix(recorder.Body.String(), "<WEB>") || strings.Contains(recorder.Body.String(), "<TOP>") || strings.Contains(recorder.Body.String(), "<DOWN>") {
				t.Fatal("WEB clear/end/foot order differs", ended, err, calls)
			}
		} else {
			if ended || err != nil || h.ended || calls != 2 || !strings.HasPrefix(h.buffer.String(), "<TOP>") || !strings.HasSuffix(h.buffer.String(), "<DOWN>\r\n") {
				t.Fatal("normal complete render differs", ended, err, calls, h.buffer.String())
			}
		}
	}
}
