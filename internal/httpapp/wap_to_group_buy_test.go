package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func (f profileDispatchFlow) ServeWAPToGroupBuy(c *gin.Context) error { return f.serve(c) }

func groupBuyHTTPState(t *testing.T) *auth.WAPToGroupBuyState {
	t.Helper()
	s, err := auth.NewWAPToGroupBuyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-buy"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = rightHTTPState(t).WAPLoadBodyState
	s.SelfAuthorization.Active = false
	return s
}

func TestWAPToGroupBuyHTTPRawMethodsCaseAndPrefix(t *testing.T) {
	for _, path := range []string{"/bbs/toGroupBuy.aspx", "/BBS/ToGrOuPbUy.AsPx"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, path+"?toid=100&toid=101&num=2", strings.NewReader("action=add&changePW=raw%26password&num=3"))
			calls := 0
			f := profileDispatchFlow{serve: func(c *gin.Context) error {
				calls++
				body, _ := io.ReadAll(c.Request.Body)
				if c.Request != r || c.Request.URL.Path != path || c.Request.URL.RawQuery != "toid=100&toid=101&num=2" || string(body) != "action=add&changePW=raw%26password&num=3" {
					t.Fatal("raw payment input changed")
				}
				c.Status(200)
				_, _ = c.Writer.WriteString("buy-prefix")
				return errors.New("after-prefix")
			}}
			w := httptest.NewRecorder()
			Router(f, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != 200 || w.Body.String() != "buy-prefix" {
				t.Fatal(calls, w.Code, w.Body.String())
			}
			w = httptest.NewRecorder()
			Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != 503 {
				t.Fatal(w.Code)
			}
		}
		w := httptest.NewRecorder()
		Router(PendingLoginFlow{}, PendingAuthenticator{}).ServeHTTP(w, httptest.NewRequest(http.MethodPut, path, nil))
		if w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
}

func TestWAPToGroupBuyHTTPSharedSessionLazyAndCompleteBindings(t *testing.T) {
	generated, resolves, renders := 0, 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, func() { generated++ }), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("eager provider")
	}}}
	s := groupBuyHTTPState(t)
	h, w := bookAdminTransportHTTP()
	err := f.loadToGroupBuyHTTPWithHooks(h, s, &wapToGroupBuyHTTPHooks{
		Load: func(cur *auth.WAPToGroupBuyState, base auth.WAPHomepageSteps, p auth.WAPToGroupBuyPageSteps) error {
			bookListLifecycleLocked(t, f.Sessions, true)
			a, err := base.Input.SID.Session()
			if err != nil {
				return err
			}
			b, err := base.Completion.Tail.Session()
			if err != nil || a != b || cur != s || resolves != 0 || p.Query == nil || p.Form == nil || p.RequestValue == nil || p.IsLogin == nil || p.ShowTip == nil || p.NewSmallTypeBLL == nil || p.GetModel == nil || p.MD5 == nil || p.Lower == nil || p.CheckIP == nil || p.UserDecimal == nil || p.UserDate == nil || p.Now == nil || p.AddDays == nil || p.GeneralDate == nil || p.OrderDate == nil || p.UpdateSQL == nil || p.Visit == nil {
				t.Fatal("shared/lazy payment bindings", err)
			}
			if err := p.UpdateSQL(nil, legacy.TextFromString("unused")); !errors.Is(err, auth.ErrWAPToGroupBuyPending) {
				t.Fatal("unaccepted payment write enabled", err)
			}
			if date, err := p.AddDays(legacy.CLRDateTimeValue{Ticks: 1234, Kind: 2}, 30); err != nil || date.Ticks != 25920000001234 || date.Kind != 2 {
				t.Fatal("verified Framework date binding differs", date, err)
			}
			if _, err := p.AddDays(legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks}, 1); !errors.Is(err, legacy.ErrLegacyDateRange) {
				t.Fatal("Framework date overflow was hidden", err)
			}
			return nil
		},
		Render: func(cur *auth.WAPToGroupBuyState, p render.WAPToGroupBuyRenderSteps) (bool, error) {
			renders++
			bookListLifecycleLocked(t, f.Sessions, true)
			if cur != s || p.UserDecimal == nil || p.Fixed2 == nil || p.MyID == nil || p.IDEndTime == nil || p.ShowImg == nil || p.WEB == nil {
				t.Fatal("buy renderer bindings")
			}
			write, err := p.Response()
			if err != nil {
				return false, err
			}
			return false, write(legacy.TextFromString("buy-transport"))
		},
	})
	if err != nil || generated != 1 || resolves != 0 || renders != 1 || w.Body.String() != "buy-transport" {
		t.Fatal(err, generated, resolves, renders, w.Body.String())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPToGroupBuyHTTPGuestAdmissionBeforeLookupOrPayment(t *testing.T) {
	resolves, renders := 0, 0
	f := LegacyFlow{WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("guest reached database")
	}}}
	s := groupBuyHTTPState(t)
	s.UserID = legacy.TextFromString("0")
	s.User = nil
	h, w := bookAdminTransportHTTP()
	err := f.loadToGroupBuyHTTPWithHooks(h, s, &wapToGroupBuyHTTPHooks{
		Load: func(s *auth.WAPToGroupBuyState, _ auth.WAPHomepageSteps, p auth.WAPToGroupBuyPageSteps) error {
			p.Query = func(legacy.Text) (legacy.Text, error) { return nil, nil }
			p.Form = func(legacy.Text) (legacy.Text, error) { return nil, nil }
			p.RequestValue = func(legacy.Text) (legacy.Text, error) {
				t.Fatal("request read before original login redirect")
				return nil, nil
			}
			return auth.LoadWAPToGroupBuyPage(s, p)
		},
		Render: func(*auth.WAPToGroupBuyState, render.WAPToGroupBuyRenderSteps) (bool, error) {
			renders++
			return false, nil
		},
	})
	if err != nil || resolves != 0 || renders != 0 || w.Code != 302 || !strings.Contains(w.Header().Get("Location"), "myfile.aspx%3fsiteid%3d") {
		t.Fatal(err, resolves, renders, w.Code, w.Header().Get("Location"))
	}
}

func TestWAPToGroupBuyHTTPModelAndConstructorBoundaries(t *testing.T) {
	f := WAPHomepageRuntime{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/bbs/toGroupBuy.aspx", nil)
	if err := f.ServeWAPToGroupBuy(c); !errors.Is(err, auth.ErrWAPToGroupBuyPending) || w.Body.Len() != 0 {
		t.Fatal(err)
	}
	if err := f.loadToGroupBuyHTTPWithHooks(nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	s := groupBuyHTTPState(t)
	h, _ := bookAdminTransportHTTP()
	p := f.bindToGroupBuyPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPToGroupBuyPageSteps{})
	for _, owner := range []any{nil, "wrong", (*repository.WAPSmallTypeBLL)(nil)} {
		if _, err := p.GetModel(owner, 100); err == nil {
			t.Fatal("wrong saved receiver", owner)
		}
	}
	money, _ := legacy.ParseDecimal("1.235")
	user := &auth.WAPUserModel{RMB: money}
	if got, err := groupBuyUserDecimal(user, "RMB"); err != nil || got.String() != "1.235" {
		t.Fatal(got, err)
	}
	if _, err := groupBuyUserDecimal(user, "userid"); !errors.Is(err, auth.ErrWAPToGroupBuyPending) {
		t.Fatal(err)
	}
}
