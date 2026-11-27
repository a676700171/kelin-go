package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type waBaoHTTPRequestSource struct {
	actor    auth.NativeWaBaoActor
	releases *int
}

func (s waBaoHTTPRequestSource) PrepareWaBaoRequest(_ context.Context, r *http.Request) (NativeWaBaoRequest, error) {
	_ = r.ParseForm()
	body := []byte(nil)
	if r.Method == http.MethodPost {
		body = []byte(r.PostForm.Encode())
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	return NativeWaBaoRequest{Context: frontend.PageContext{SiteID: "1000", ClassID: "7", Lang: "0", SiteName: "site", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember, LoginURL: frontend.LoginPath + "?siteid=1000", MyFileURL: frontend.MyFilePath + "?siteid=1000", LogoutURL: frontend.LogoutPath + "?siteid=1000", RegistrationPendingReason: "registration unbound"}}, Actor: s.actor, MoneyName: "coin", WaitingSeconds: "30", Version: "2", PageSize: 10, Values: values, Release: func() { (*s.releases)++ }}, err
}

type waBaoHTTPManager struct {
	calls int
	fail  error
}

func (s *waBaoHTTPManager) AuthorizeWaBaoManager(context.Context, *http.Request, NativeWaBaoRequest) ([]string, error) {
	s.calls++
	return nil, s.fail
}

type waBaoHTTPPresentation struct{ visits int }

func (s *waBaoHTTPPresentation) WaBaoNicknames(_ context.Context, _ NativeWaBaoRequest, values []NativeWaBaoNicknameValue, _ bool) ([]*frontend.HomepageContent, error) {
	result := make([]*frontend.HomepageContent, len(values))
	for i, value := range values {
		result[i] = nativeWaBaoText(value.Nickname)
	}
	return result, nil
}
func (s *waBaoHTTPPresentation) WaBaoError(context.Context, NativeWaBaoRequest, error) (*frontend.HomepageContent, error) {
	return nativeWaBaoText("original error"), nil
}
func (s *waBaoHTTPPresentation) WaBaoIndexSlots(context.Context, NativeWaBaoRequest, int64) (NativeWaBaoIndexSlots, error) {
	return NativeWaBaoIndexSlots{ChatNull: true}, nil
}
func (s *waBaoHTTPPresentation) RecordWaBaoVisit(context.Context, *http.Request, NativeWaBaoRequest) error {
	s.visits++
	return nil
}

type waBaoHTTPStore struct {
	auth.NativeWaBaoStore
	round       auth.NativeWaBaoRound
	config      auth.NativeWaBaoConfig
	rankCalls   int
	rankError   error
	betFilter   auth.NativeWaBaoFilter
	roundFilter auth.NativeWaBaoFilter
	statsCalls  int
}

func (s *waBaoHTTPStore) Config(context.Context, int64) (*auth.NativeWaBaoConfig, error) {
	v := s.config
	return &v, nil
}
func (s *waBaoHTTPStore) Round(context.Context, int64, int64) (*auth.NativeWaBaoRound, error) {
	v := s.round
	return &v, nil
}
func (s *waBaoHTTPStore) LatestRound(context.Context, int64) (*auth.NativeWaBaoRound, error) {
	v := s.round
	return &v, nil
}
func (s *waBaoHTTPStore) CountRounds(_ context.Context, f auth.NativeWaBaoFilter) (int64, error) {
	s.roundFilter = f
	return 0, nil
}
func (s *waBaoHTTPStore) Rounds(_ context.Context, f auth.NativeWaBaoFilter, _ auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoRound, error) {
	s.roundFilter = f
	return nil, nil
}
func (s *waBaoHTTPStore) CountBets(_ context.Context, f auth.NativeWaBaoFilter) (int64, error) {
	s.betFilter = f
	return 0, nil
}
func (s *waBaoHTTPStore) BetTotal(context.Context, auth.NativeWaBaoFilter) (int64, error) {
	return 0, nil
}
func (s *waBaoHTTPStore) Bets(_ context.Context, f auth.NativeWaBaoFilter, _ *auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoBet, error) {
	s.betFilter = f
	return nil, nil
}
func (s *waBaoHTTPStore) Winners(context.Context, auth.NativeWaBaoFilter, auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoBet, error) {
	return nil, nil
}
func (s *waBaoHTTPStore) Statistics(context.Context, auth.NativeWaBaoFilter) (auth.NativeWaBaoStatistics, error) {
	s.statsCalls++
	return auth.NativeWaBaoStatistics{People: "0", Money: "0", Count: "0", Winners: "0", WinningCount: "0", Prize: "0"}, nil
}
func (s *waBaoHTTPStore) CountRanks(context.Context, int64, string) (int64, error) { return 0, nil }
func (s *waBaoHTTPStore) Ranks(context.Context, int64, string, *auth.NativeWaBaoListWindow, int) ([]auth.NativeWaBaoRank, error) {
	s.rankCalls++
	return nil, s.rankError
}

type waBaoHTTPEffects struct{}

func (waBaoHTTPEffects) SaveWaBaoBank(context.Context, auth.NativeWaBaoBankEntry) error  { return nil }
func (waBaoHTTPEffects) SaveWaBaoMessage(context.Context, auth.NativeWaBaoMessage) error { return nil }
func (waBaoHTTPEffects) WaBaoUserAction(context.Context, auth.NativeWaBaoActor, int) error {
	return nil
}

func waBaoHTTPBaseline(t *testing.T) (*NativeWaBaoService, *waBaoHTTPStore, *waBaoHTTPManager, *waBaoHTTPPresentation, *int) {
	t.Helper()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	releases := new(int)
	store := &waBaoHTTPStore{config: auth.NativeWaBaoConfig{SiteID: 1000, Config: auth.NativeWaBaoDefaultConfig}, round: auth.NativeWaBaoRound{ID: 2, SiteID: 1000, Period: 1001, Year: "2026", OpenTime: now.Add(time.Minute)}}
	manager := &waBaoHTTPManager{}
	presentation := &waBaoHTTPPresentation{}
	engine := gin.New()
	for _, page := range []frontend.WaBaoPage{frontend.WaBaoIndex, frontend.WaBaoDoit, frontend.WaBaoInfo, frontend.WaBaoHistory, frontend.WaBaoBets, frontend.WaBaoWinners, frontend.WaBaoRedeem, frontend.WaBaoRank, frontend.WaBaoRanking, frontend.WaBaoRebate} {
		engine.Any(nativeWaBaoPath(page), func(c *gin.Context) { c.Status(200) })
	}
	service, err := NewNativeWaBaoService(NativeWaBaoService{Requests: waBaoHTTPRequestSource{actor: auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Nickname: "member", Money: 1000, Manager: true, Now: now}, releases: releases}, Management: manager, Presentation: presentation, Business: auth.NativeWaBaoBusiness{Store: store, Effects: waBaoHTTPEffects{}, TickCount: legacy.EnvironmentTickCount}, Bindings: NativeWaBaoBindings{Engine: engine}})
	if err != nil {
		t.Fatal(err)
	}
	return service, store, manager, presentation, releases
}

func TestNativeWaBaoServiceTenTypedPageShapes(t *testing.T) {
	for _, page := range []frontend.WaBaoPage{frontend.WaBaoIndex, frontend.WaBaoDoit, frontend.WaBaoInfo, frontend.WaBaoHistory, frontend.WaBaoBets, frontend.WaBaoWinners, frontend.WaBaoRedeem, frontend.WaBaoRank, frontend.WaBaoRanking, frontend.WaBaoRebate} {
		t.Run(string(page), func(t *testing.T) {
			service, _, manager, presentation, releases := waBaoHTTPBaseline(t)
			r := httptest.NewRequest(http.MethodGet, nativeWaBaoPath(page)+"?siteid=1000&classid=7&id=2&mywaBao=2", nil)
			result, err := service.LoadWaBaoPage(context.Background(), r, page)
			v := result.View
			if err != nil || result.Status != 200 || !v.AdmissionConfirmed || !v.DisplayConfirmed || !v.ManagerConfirmed || !v.InfoConfirmed || v.MutationCommitted || v.OriginalNoMutationSuccessConfirmed || *releases != 1 {
				t.Fatal(result, err, *releases)
			}
			count := 0
			for _, present := range []bool{v.Index != nil, v.Bet != nil, v.Rules != nil, v.History != nil, v.Bets != nil, v.Winners != nil, v.Redeem != nil, v.Rank != nil, v.Ranking != nil, v.Rebate != nil} {
				if present {
					count++
				}
			}
			if count != 1 {
				t.Fatal("ten-page DTO payload must contain exactly its own page", v)
			}
			if page == frontend.WaBaoRebate && manager.calls != 1 {
				t.Fatal("password gate missing")
			}
			if page == frontend.WaBaoIndex && presentation.visits != 1 {
				t.Fatal("index original Visit missing")
			}
			if page != frontend.WaBaoIndex && (v.Links["parent"].URL == "" || !v.Links["parent"].Bound) {
				t.Fatal(v.Links)
			}
			if err := frontend.ValidateWaBaoView(v); err != nil {
				t.Fatal("real frontend ABI rejects typed output", err, v)
			}
		})
	}
}

func TestNativeWaBaoServiceSelectionAndOriginalYearSplit(t *testing.T) {
	service, store, _, _, _ := waBaoHTTPBaseline(t)
	r := httptest.NewRequest(http.MethodGet, nativeWaBaoPath(frontend.WaBaoDoit)+"?id=2&mywaBao=2&action=sel&selurl=,9&selcontent=10", nil)
	result, err := service.LoadWaBaoPage(context.Background(), r, frontend.WaBaoDoit)
	if err != nil || result.View.Bet.Selected != ",9,10" || result.View.Bet.Num != "2" || !result.View.Bet.SelectionActive || !result.View.Bet.Form.Bound {
		t.Fatal(result, err)
	}
	r = httptest.NewRequest(http.MethodGet, nativeWaBaoPath(frontend.WaBaoBets)+"?toyear=2025&content=1001", nil)
	result, err = service.LoadWaBaoPage(context.Background(), r, frontend.WaBaoBets)
	if err != nil || store.betFilter.Year != "" || store.statsCalls != 1 || result.View.Bets.Year != "2025" {
		t.Fatal(result, err, store.betFilter)
	}
	r = httptest.NewRequest(http.MethodGet, nativeWaBaoPath(frontend.WaBaoHistory)+"?toyears=2025&content=1001", nil)
	result, err = service.LoadWaBaoPage(context.Background(), r, frontend.WaBaoHistory)
	if err != nil || store.roundFilter.Year != "2025" || result.View.History.Year != "2025" {
		t.Fatal(result, err, store.roundFilter)
	}
}

func TestNativeWaBaoServiceReadCannotDispatchMutationOrAlias(t *testing.T) {
	service, store, _, _, releases := waBaoHTTPBaseline(t)
	for _, target := range []string{nativeWaBaoPath(frontend.WaBaoRedeem) + "?action=add", nativeWaBaoPath(frontend.WaBaoRebate) + "?action=gomod"} {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		page := frontend.WaBaoRedeem
		if strings.Contains(target, "rank_list_back") {
			page = frontend.WaBaoRebate
		}
		if _, err := service.LoadWaBaoPage(context.Background(), r, page); err == nil {
			t.Fatal("read dispatched writes")
		}
	}
	if store.rankCalls != 0 || *releases != 2 {
		t.Fatal(store.rankCalls, *releases)
	}
	r := httptest.NewRequest(http.MethodGet, "/games/wabao/index.html", nil)
	if _, err := service.LoadWaBaoPage(context.Background(), r, frontend.WaBaoIndex); err == nil {
		t.Fatal("case alias accepted")
	}
	bound := service.Bindings.Control(http.MethodGet, "/games/waBao/index.aspx", nil, "")
	if bound.Bound || bound.URL != "" || bound.UnavailableReason == "" {
		t.Fatal(bound)
	}
}

func TestNativeWaBaoServiceRebateActualQueryZeroAndFailures(t *testing.T) {
	for _, failure := range []string{"", "query", "gate"} {
		t.Run(failure, func(t *testing.T) {
			service, store, manager, _, releases := waBaoHTTPBaseline(t)
			sentinel := errors.New("dependency failure")
			if failure == "query" {
				store.rankError = sentinel
			}
			if failure == "gate" {
				manager.fail = sentinel
			}
			r := httptest.NewRequest(http.MethodPost, nativeWaBaoPath(frontend.WaBaoRebate), strings.NewReader("siteid=1000&classid=7&sid=sid&action=gomod&type=1&num=0&per=2&message=reward"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			result, err := service.SubmitWaBaoRebate(context.Background(), r, frontend.WaBaoRebateCommand{SiteID: "1000", ClassID: "7", SID: "sid", Action: "gomod", Type: "1", Num: "0", Percent: "2", Message: "reward"})
			if *releases != 1 {
				t.Fatal(*releases)
			}
			if failure == "gate" {
				if !errors.Is(err, sentinel) || store.rankCalls != 0 {
					t.Fatal(result, err)
				}
				return
			}
			if err != nil || store.rankCalls != 1 || result.View.MutationCommitted {
				t.Fatal(result, err)
			}
			if failure == "" {
				if result.View.Info != "OK" || !result.View.OriginalNoMutationSuccessConfirmed || manager.calls != 1 {
					t.Fatal(result)
				}
				if err := frontend.ValidateWaBaoView(result.View); err != nil {
					t.Fatal("no-op successor ABI", err)
				}
			} else if result.View.Info != "" || result.View.OriginalNoMutationSuccessConfirmed || result.View.Error == nil {
				t.Fatal(result)
			}
		})
	}
}

func TestNativeWaBaoServiceManagerLossAndRegisteredControls(t *testing.T) {
	service, store, manager, _, _ := waBaoHTTPBaseline(t)
	manager.fail = errors.New("password required")
	r := httptest.NewRequest(http.MethodGet, nativeWaBaoPath(frontend.WaBaoRanking)+"?type=2", nil)
	if _, err := service.LoadWaBaoPage(context.Background(), r, frontend.WaBaoRanking); !errors.Is(err, manager.fail) || manager.calls != 1 || store.rankCalls != 0 {
		t.Fatal(err)
	}
	control := service.Bindings.Control(http.MethodPost, nativeWaBaoPath(frontend.WaBaoDoit), url.Values{"siteid": {"1000"}}, "")
	if !control.Bound || control.URL != nativeWaBaoPath(frontend.WaBaoDoit)+"?siteid=1000" {
		t.Fatal(control)
	}
	control = service.Bindings.Control(http.MethodGet, "/games/waBao/admin_bet.html", nil, "")
	if control.Bound || control.URL != "" {
		t.Fatal("unregistered admin falsely live", control)
	}
}
