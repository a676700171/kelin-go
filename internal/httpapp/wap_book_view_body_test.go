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
	"kelin-go/internal/repository"
)

func TestBookViewBodyHTTPBindingUsesFilteredFormAndOriginalImage(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: text("101"), CurrentPage: 1}
	s.SiteID, s.UserID, s.ClassID = text("1000"), text("0"), text("42")
	s.IP, s.BLL = text("127.0.0.1"), &repository.WAPUserBLL{}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/bbs/Book_View.aspx?siteid=1000&state=2", strings.NewReader("state=0"))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	requests := 0
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		requests++
		return auth.ReadWAPRequestValue(name, auth.WAPRequestValueFromValues(values, auth.WAPRequestValueSteps{
			Lower: legacy.CLRLowerZhCN, Numeric: auth.WAPRequestNumeric,
			ToHtm: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		}))
	}})
	model := auth.NewWAPBBSModel()
	model.BookClassID, model.BookTitle = 42, text("original title [img]x.gif[/img]")
	owner := &struct{}{}
	var calls []string
	stop := errors.New("explicit continuation boundary")
	p := f.bindBookViewBody(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS: func(legacy.Text) (any, error) { calls = append(calls, "new"); return owner, nil },
		FcountFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			calls = append(calls, "flag")
			if site.String() != "1000" || user.String() != "0" || ip.String() != "127.0.0.1" {
				t.Fatal("flag used another frame")
			}
			return text(""), nil
		},
		UpdateXiNuHan: func(saved any, site, id, typ legacy.Text) error {
			if saved != owner || site.String() != "1000" || id.String() != "101" || typ.String() != "0" {
				t.Fatal("state update lost saved owner/form arguments")
			}
			calls = append(calls, "xi")
			return nil
		},
		UpdateSQL: func(saved any, source legacy.Text) error {
			if saved != s.BLL || source.String() != "update [fcount] set SubMoneyFlag='BBSH101,' where fip='127.0.0.1' and fuserid=1000 and userid=0" {
				t.Fatal("original flag SQL/owner changed", source)
			}
			calls = append(calls, "sql")
			return nil
		},
		GetModel: func(saved any, id int64) (*auth.WAPBBSModel, error) {
			if saved != owner || id != 101 {
				t.Fatal("id-only lookup lost its original owner")
			}
			calls = append(calls, "model")
			return model, nil
		},
		Next: func(frame *auth.WAPBookViewState, saved any) error {
			calls = append(calls, "next")
			if frame != s || saved != owner || frame.Book != model {
				t.Fatal("continuation received a copied frame or model")
			}
			return stop
		},
		IsPending: func(err error) bool { return err == stop },
	})
	if requests != 0 || len(calls) != 0 {
		t.Fatal("binding executed requests/business writes")
	}
	if err := auth.LoadWAPBookViewBodyGate(s, p); err != stop {
		t.Fatal("continuation stop was swallowed by business catch", err)
	}
	if requests != 1 || strings.Join(calls, ",") != "new,flag,xi,sql,xi,model,next" {
		t.Fatal("original form/state0 double click order changed", requests, calls)
	}
	want, err := auth.ShowWAPTitleImage(text("original title [img]x.gif[/img]"), text("200"), text("bbs"), auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRLowerZhCN)
	if err != nil || model.BookTitle.String() != want.String() {
		t.Fatal("HTTP binder did not use original GetShowImg", model.BookTitle, want, err)
	}
}

func TestBookViewBodyBindingPreservesTerminalRequestAndPageOverride(t *testing.T) {
	text := legacy.TextFromString
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/bbs/book_view.aspx?siteid=1000", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	reads, later := 0, 0
	page := (LegacyFlow{}).bindBookViewPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBookViewPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			reads++
			if name.String() != "state" {
				t.Fatal("body used another request callback")
			}
			return nil, h.End()
		},
		Business: auth.WAPBookViewBodySteps{
			NewBBS:          func(legacy.Text) (any, error) { return &struct{}{}, nil },
			GetModel:        func(any, int64) (*auth.WAPBBSModel, error) { later++; return nil, nil },
			ExceptionString: func(error) (legacy.Text, error) { later++; return text("wrong catch"), nil },
		},
	})
	if reads != 0 || later != 0 {
		t.Fatal("binding executed a request")
	}
	if err := auth.LoadWAPBookViewBodyGate(s, page.Business); !errors.Is(err, ErrWAPHomepageResponseEnded) || reads != 1 || later != 0 {
		t.Fatal("real Response.End reached normal business catch/later dependency", err, reads, later)
	}
}

func TestBookViewBodyAbsentAuthorRuntimeNeverReturnsSuccess(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: text("101"), CurrentPage: 2}
	s.ClassID = text("42")
	book := auth.NewWAPBBSModel()
	book.BookClassID, book.BookTitle = 42, text("title")
	p := f.bindBookViewBody(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS:       func(legacy.Text) (any, error) { return &struct{}{}, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		GetModel:     func(any, int64) (*auth.WAPBBSModel, error) { return book, nil },
	})
	if p.ExceptionString != nil || p.CheckManagerLvl == nil {
		t.Fatal("CLR serialization was fabricated or original manager action not bound")
	}
	if err := auth.LoadWAPBookViewBodyGate(s, p); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("missing author runtime became a successful blank detail page", err)
	}
}

func TestBookViewBodyBindsTitleAuthorOnSameFrame(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), ID: text("101"), CurrentPage: 2}
	s.ClassID, s.SiteID, s.WML = text("42"), text("1000"), &auth.WAPWMLContext{}
	book := auth.NewWAPBBSModel()
	book.ID, book.BookClassID, book.BookTitle, book.BookPub = 77, 42, text("title"), text("23")
	user, ad := new(int), new(int)
	stop := errors.New("first ad query boundary")
	p := f.bindBookViewBody(context.Background(), s, nil, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{
		NewBBS:       func(legacy.Text) (any, error) { return &struct{}{}, nil },
		RequestValue: func(legacy.Text) (legacy.Text, error) { return text(""), nil },
		GetModel:     func(any, int64) (*auth.WAPBBSModel, error) { return book, nil },
		IsPending:    func(err error) bool { return errors.Is(err, stop) },
		TitleAuthor: auth.WAPBookViewTitleAuthorSteps{
			NewUser: func(legacy.Text) (any, error) { return user, nil },
			UserInfo: func(owner any, pub, site legacy.Text) (any, error) {
				if owner != user || pub.String() != "23" || site.String() != "1000" {
					t.Fatal("author arguments/owner changed")
				}
				return nil, nil
			},
			NewAd: func(legacy.Text) (any, error) { return ad, nil },
			AdModel: func(owner any, where legacy.Text) (*auth.WAPAdShowModel, error) {
				if owner != ad || where.String() != " and systype='bbs' and siteid=1000" || s.Book != book || s.WML.ID != 77 || s.WML.Title.String() != "title" {
					t.Fatal("title continuation copied model or used route id")
				}
				return nil, stop
			},
		},
	})
	if err := auth.LoadWAPBookViewBodyGate(s, p); !errors.Is(err, stop) {
		t.Fatal("title-author continuation failed or became successful blank page", err)
	}
}

func TestBookViewManagerBindingKeepsOriginalRedirectAndAdminBypass(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.UserID, s.SiteID, s.ClassID, s.SID = text("0"), text("1000"), text("42"), text("sid-original")
	s.HTTPStart = text("/")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/bbs/book_view.aspx?siteid=1000", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	p := f.bindBookViewBody(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPBookViewBodySteps{})
	err := p.CheckManagerLvl(text("04"), text("0"), text("bbs/book_list.aspx?siteid=1000&amp;classid=42"))
	if !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal("class-admin marker bypassed the earlier guest IsLogin", err)
	}
	if err := h.Complete(); err != nil && !errors.Is(err, ErrWAPHomepageResponseEnded) {
		t.Fatal(err)
	}
	if w.Code != 302 || w.Header().Get("Location") != "/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_list.aspx%3fsiteid%3d1000%26classid%3d42&sid=sid-original" {
		t.Fatal("original guest redirect changed", w.Code, w.Header().Get("Location"))
	}
	s.WAPLoadBodyState = auth.NewWAPHomepageState()
	s.UserID = text("8")
	s.User = nil
	if err := p.CheckManagerLvl(text("04"), text("8"), text("back")); err != nil {
		t.Fatal("original explicit class-admin path reached role/password deps or retained old frame", err)
	}
	s.User = auth.NewWAPUserModel()
	s.User.(*auth.WAPUserModel).ManagerLevel = text("00")
	if err := p.CheckManagerLvl(text("04"), text(""), text("back")); !errors.Is(err, auth.ErrWAPLiveVisitPending) {
		t.Fatal("super-admin incorrectly bypassed original admin password boundary", err)
	}
}

func TestBookViewAdminPasswordBindingDoesNotSkipVisitOrExistingFlagReads(t *testing.T) {
	text := legacy.TextFromString
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.SiteID, s.UserID, s.IP = text("1000"), text("7"), text("127.0.0.1")
	var calls []string
	base := auth.WAPHomepageSteps{}
	base.Page.Visit = func(action legacy.Text) error {
		if action.String() != "\u8fdb\u5165\u540e\u53f0\u7ba1\u7406!" {
			t.Fatal("original admin visit action changed", action)
		}
		calls = append(calls, "visit")
		return nil
	}
	body := auth.WAPBookViewBodySteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if name.String() != "needpassword" {
				t.Fatal("original admin request key changed", name)
			}
			calls = append(calls, "request")
			return text(""), nil
		},
		FcountFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			if site.String() != "1000" || user.String() != "7" || ip.String() != "127.0.0.1" {
				t.Fatal("original flag read lost live fields")
			}
			calls = append(calls, "flag")
			return text("ADMPASS,"), nil
		},
		IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf,
	}
	password := f.bookViewAdminPassword(context.Background(), s, nil, base, body)
	if len(calls) != 0 {
		t.Fatal("binding executed admin password checks")
	}
	if err := password(); err != nil || strings.Join(calls, ",") != "visit,request,flag" {
		t.Fatal("existing ADMPASS bypassed earlier original visit/request/flag", err, calls)
	}
	stop := errors.New("visit terminal")
	base.Page.Visit = func(legacy.Text) error { return stop }
	password = f.bookViewAdminPassword(context.Background(), s, nil, base, body)
	if err := password(); err != stop || len(calls) != 3 {
		t.Fatal("terminal visit reached a later password dependency", err, calls)
	}
}
