package frontend

import (
	"context"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type waBaoManagementRouteSpy struct {
	waBaoTestService
	management int
	request    *http.Request
	raw        string
	page       WaBaoPage
}

func (s *waBaoManagementRouteSpy) SubmitWaBaoManagementPassword(_ context.Context, r *http.Request, page WaBaoPage) (WaBaoResult, error) {
	s.management++
	s.request = r
	s.page = page
	reader, err := r.GetBody()
	if err != nil {
		return WaBaoResult{}, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(reader)
	s.raw = string(raw)
	return s.result, err
}

func waBaoManagementRouteResult(page WaBaoPage) WaBaoResult {
	return WaBaoResult{Status: 200, PasswordChallenge: &WaBaoManagementPasswordView{PageContext: waBaoFixture(page).PageContext, Page: page, SourceVersion: "2", Prompt: WaBaoManagementPasswordRequired, FormActionURL: waBaoPath(page), HomeURL: "/wapindex.html?siteid=1000", ClientIP: "127.0.0.1", OriginalPromptConfirmed: true, TerminalConfirmed: true}}
}

func TestWaBaoSingleOwnerManagementCallbackPreservesRequestBodyQueryAndContext(t *testing.T) {
	for _, page := range []WaBaoPage{WaBaoRanking, WaBaoRebate} {
		t.Run(string(page), func(t *testing.T) {
			s := &waBaoManagementRouteSpy{}
			s.result = waBaoManagementRouteResult(page)
			f, err := NewWaBaoFrontend(s)
			if err != nil {
				t.Fatal(err)
			}
			engine := gin.New()
			if err = f.RegisterNativeRoutes(engine); err != nil {
				t.Fatal(err)
			}
			body := "go=GO&message=first&message=second&needpassword=test-memory-only&action=gomod&type=2&siteid=1000&classid=882&sid=fixture-guest-style&num=0&per=2"
			r := httptest.NewRequest(http.MethodPost, waBaoPath(page)+"?type=2&siteid=1000&classid=882&message=query", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			originalContext := r.Context()
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, r)
			if w.Code != 200 || s.management != 1 || s.rebate != 0 || s.load != 0 || s.request != r || s.request.Context() != originalContext || s.raw != body || s.request.URL.RawQuery != "type=2&siteid=1000&classid=882&message=query" {
				t.Fatal(w.Code, s.management, s.raw)
			}
			if !strings.Contains(w.Body.String(), `name="needpassword"`) || strings.Contains(w.Body.String(), `name="per"`) {
				t.Fatal("ordinary body executed before terminal gate", w.Body.String())
			}
		})
	}
}

func TestWaBaoRankPOSTIsOnlyOriginalTypeTwoCallbackNotSecondRegistrar(t *testing.T) {
	s := &waBaoManagementRouteSpy{}
	s.result = waBaoManagementRouteResult(WaBaoRanking)
	f, err := NewWaBaoFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	if err = f.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if len(engine.Routes()) != 13 {
		t.Fatal(engine.Routes())
	}
	r := httptest.NewRequest(http.MethodPost, waBaoPath(WaBaoRanking), strings.NewReader("type=2&siteid=1000&classid=882"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, r)
	if w.Code != 200 || s.management != 1 || s.load != 0 || s.rebate != 0 {
		t.Fatal(w.Code, s)
	}
	for _, target := range []string{"/games/wabao/rank_list.html", "/games/waBao/rank_list.aspx"} {
		w = httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, target, nil))
		if w.Code != 404 || s.management != 1 {
			t.Fatal("native alias published", target, w.Code)
		}
	}
}

func waBaoOriginalLoginRedirect() WaBaoResult {
	back := waBaoPath(WaBaoIndex) + "?siteid=1000&classid=882"
	return WaBaoResult{Status: http.StatusFound, LoginRedirect: LoginPath + "?" + url.Values{"siteid": {"1000"}, "classid": {"882"}, "backurl": {back}}.Encode()}
}

func TestWaBaoOriginalGuestLoginRedirectIs302WithoutDenialOrOrdinaryBody(t *testing.T) {
	s := &waBaoTestService{result: waBaoOriginalLoginRedirect()}
	w := waBaoTestRequest(t, s, http.MethodGet, waBaoPath(WaBaoRebate)+"?siteid=1000&classid=882", "")
	if w.Code != 302 || w.Header().Get("Location") != s.result.LoginRedirect || s.load != 1 || s.rebate != 0 || strings.Contains(w.Body.String(), `class="tip"`) || strings.Contains(w.Body.String(), `data-wabao-page=`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestWaBaoLoginRedirectRejectsStateMixingForeignBackAndCookies(t *testing.T) {
	for _, mutate := range []func(*WaBaoResult){
		func(r *WaBaoResult) { r.Status = 401 },
		func(r *WaBaoResult) { r.View = waBaoFixture(WaBaoRebate) },
		func(r *WaBaoResult) { r.PasswordChallenge = waBaoManagementRouteResult(WaBaoRebate).PasswordChallenge },
		func(r *WaBaoResult) { r.LoginRedirect = "https://outside.invalid/waplogin.html?siteid=1000" },
		func(r *WaBaoResult) {
			r.LoginRedirect = LoginPath + "?siteid=1000&classid=882&backurl=%2Fwapindex.html%3Fsiteid%3D1000"
		},
		func(r *WaBaoResult) { r.SetCookies = []string{"bad=x\r\nInjected: yes"} },
	} {
		r := waBaoOriginalLoginRedirect()
		mutate(&r)
		if err := ValidateWaBaoLoginRedirectResult(r); err == nil {
			t.Fatal("unproven login redirect accepted", r)
		}
	}
}
