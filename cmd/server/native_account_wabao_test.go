package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// All fixtures remain ordinary test-only inputs; no fixture enters main.
type waBaoMainRequests struct{ calls, releases int }

func (s *waBaoMainRequests) PrepareWaBaoRequest(_ context.Context, request *http.Request) (httpapp.NativeWaBaoRequest, error) {
	s.calls++
	if err := request.ParseForm(); err != nil {
		return httpapp.NativeWaBaoRequest{}, err
	}
	var body []byte
	if request.Method == http.MethodPost {
		body = []byte(request.PostForm.Encode())
	}
	values, err := legacy.ParseRequestValues(request.URL.RawQuery, body, "utf-8")
	if err != nil {
		return httpapp.NativeWaBaoRequest{}, err
	}
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	return httpapp.NativeWaBaoRequest{Context: frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "fixture-sid", Lang: "0", SiteName: "fixture-site",
		Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember, LoginURL: frontend.LoginPath + "?siteid=1000",
			MyFileURL: frontend.MyFilePath + "?siteid=1000", LogoutURL: frontend.LogoutPath + "?siteid=1000", RegistrationPendingReason: "test registration absent"}},
		Actor:     auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Money: 1000, Manager: true, Nickname: "fixture-member", Now: now},
		MoneyName: "coin", WaitingSeconds: "30", Version: "2", PageSize: 10, Values: values, Release: func() { s.releases++ }}, nil
}

type waBaoMainManager struct {
	calls int
	err   error
}

func (s *waBaoMainManager) AuthorizeWaBaoManager(context.Context, *http.Request, httpapp.NativeWaBaoRequest) ([]string, error) {
	s.calls++
	return nil, s.err
}

type waBaoMainPresentation struct{}

func (*waBaoMainPresentation) ReadWaBaoIndexAdvertisements(context.Context, httpapp.NativeWaBaoRequest) (*auth.WAPAdShowModel, error) {
	return auth.NewWAPAdShowModel(), nil
}
func (*waBaoMainPresentation) WaBaoManagementPassword(_ context.Context, _ *http.Request, p httpapp.NativeWaBaoRequest, page frontend.WaBaoPage, failure *httpapp.NativeWaBaoManagerFailure) (*frontend.WaBaoManagementPasswordView, error) {
	return &frontend.WaBaoManagementPasswordView{PageContext: frontend.ClonePageContext(p.Context), Page: page, SourceVersion: "2", Prompt: frontend.WaBaoManagementPasswordPrompt(failure.Outcome), FormActionURL: "/games/waBao/" + string(page) + ".html", HomeURL: "/wapindex.html?siteid=1000", ClientIP: "127.0.0.1", OriginalPromptConfirmed: true, TerminalConfirmed: true}, nil
}
func (*waBaoMainPresentation) WaBaoNicknames(_ context.Context, _ httpapp.NativeWaBaoRequest, values []httpapp.NativeWaBaoNicknameValue, _ bool) ([]*frontend.HomepageContent, error) {
	out := make([]*frontend.HomepageContent, len(values))
	for i, value := range values {
		out[i] = &frontend.HomepageContent{Template: "{{.Values.name}}", Values: map[string]string{"name": value.Nickname}}
	}
	return out, nil
}
func (*waBaoMainPresentation) WaBaoError(context.Context, httpapp.NativeWaBaoRequest, error) (*frontend.HomepageContent, error) {
	return &frontend.HomepageContent{Template: "test original error"}, nil
}
func (*waBaoMainPresentation) WaBaoIndexSlots(context.Context, httpapp.NativeWaBaoRequest, int64) (httpapp.NativeWaBaoIndexSlots, error) {
	return httpapp.NativeWaBaoIndexSlots{ChatNull: true}, nil
}
func (*waBaoMainPresentation) RecordWaBaoVisit(context.Context, *http.Request, httpapp.NativeWaBaoRequest) error {
	return nil
}

type waBaoMainStore struct {
	auth.NativeWaBaoStore
	configCalls, rankCalls, credits, betsRead, countBets int
	rankError                                            error
}

func (s *waBaoMainStore) Config(context.Context, int64) (*auth.NativeWaBaoConfig, error) {
	s.configCalls++
	return &auth.NativeWaBaoConfig{SiteID: 1000, Config: auth.NativeWaBaoDefaultConfig}, nil
}
func (s *waBaoMainStore) Ranks(context.Context, int64, string, *auth.NativeWaBaoListWindow, int) ([]auth.NativeWaBaoRank, error) {
	s.rankCalls++
	return nil, s.rankError
}
func (s *waBaoMainStore) ChangeMoney(context.Context, int64, int64, int64) error {
	s.credits++
	return nil
}
func (*waBaoMainStore) Round(context.Context, int64, int64) (*auth.NativeWaBaoRound, error) {
	return &auth.NativeWaBaoRound{SiteID: 1000, ID: 2, Period: 1001, Year: "2026", OpenTime: time.Date(2026, 11, 19, 12, 1, 0, 0, legacy.Shanghai())}, nil
}
func (s *waBaoMainStore) CountBets(context.Context, auth.NativeWaBaoFilter) (int64, error) {
	s.countBets++
	return 0, nil
}
func (s *waBaoMainStore) Bets(context.Context, auth.NativeWaBaoFilter, *auth.NativeWaBaoListWindow) ([]auth.NativeWaBaoBet, error) {
	s.betsRead++
	return nil, nil
}

type waBaoMainEffects struct{ banks, messages, actions int }

func (s *waBaoMainEffects) SaveWaBaoBank(context.Context, auth.NativeWaBaoBankEntry) error {
	s.banks++
	return nil
}
func (s *waBaoMainEffects) SaveWaBaoMessage(context.Context, auth.NativeWaBaoMessage) error {
	s.messages++
	return nil
}
func (s *waBaoMainEffects) WaBaoUserAction(context.Context, auth.NativeWaBaoActor, int) error {
	s.actions++
	return nil
}

type waBaoMainUnusedModuleTargets struct{ t *testing.T }

func (s waBaoMainUnusedModuleTargets) ResolveNativeHomepageModuleTarget(context.Context, string, frontend.PageContext) (string, error) {
	s.t.Helper()
	s.t.Error("non-whole waBao fixture unexpectedly resolved a homepage module")
	return "", httpapp.ErrNativeHomepagePending
}

func waBaoMainFixture(t *testing.T) (*nativeAccountWaBaoRegistrar, *waBaoMainRequests, *waBaoMainStore, *waBaoMainManager, *waBaoMainEffects) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	unexpected := func(stage string) error {
		t.Helper()
		t.Errorf("non-whole waBao fixture unexpectedly reached %s", stage)
		return httpapp.ErrNativeMemberRulesFormatting
	}
	pages := httpapp.NativeMemberPages{Settings: &legacy.AppSettings{}, Matching: auth.WAPCultureSteps{
		IndexOf: func(legacy.Text, legacy.Text) (int, error) { return 0, unexpected("whole-body culture") },
	}}
	// Info, rebate, wager, redemption and gate tests never enter index/history
	// conversion. Bind the concrete constructor, but fail if it is actually used.
	whole, err := httpapp.NewNativeGamesPagePresentation(repository.Users{DB: db, Timeout: time.Second}, pages, httpapp.NativeMemberRulesFormatting{
		WML: func(context.Context, httpapp.NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
			return nil, unexpected("whole-body WML context")
		},
		StepBuilder: func(context.Context, httpapp.NativeMemberRulesFrame) (auth.WAPToWMLSteps, error) {
			return auth.WAPToWMLSteps{}, unexpected("whole-body ToWML steps")
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	requests, store, manager, effects := &waBaoMainRequests{}, &waBaoMainStore{}, &waBaoMainManager{}, &waBaoMainEffects{}
	r := &nativeAccountWaBaoRegistrar{dependencies: nativeAccountWaBaoDependencies{Requests: requests, Management: manager,
		Presentation: &waBaoMainPresentation{}, WholeBody: whole, ModuleTargets: waBaoMainUnusedModuleTargets{t: t},
		Business: auth.NativeWaBaoBusiness{Store: store, Effects: effects, TickCount: legacy.EnvironmentTickCount}}}
	return r, requests, store, manager, effects
}

func TestNativeWaBaoMainFactoryUsesActualMemberGateActionsStoreAndEffects(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second,
		Binding: repository.NativeMemberCommonEffectsBinding{ServerUUID: "test-server", Schema: "test-schema", Actor: "test-actor"}}
	pages := httpapp.NativeMemberPages{Application: &auth.WAPApplicationState{}}
	now := func() time.Time { return time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai()) }
	sessions, err := httpapp.NewASPNETSessionStore(time.Minute, now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	visits := &httpapp.NativeMemberVisitExecutor{}
	gate := auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return now(), nil }}
	called := false
	factory := func(p httpapp.NativeMemberPages, v *httpapp.NativeMemberVisitExecutor, direct repository.NativeAdminDirectPool, clock func() time.Time) (httpapp.NativeWaBaoPresentationSource, error) {
		called = true
		if p.Application != pages.Application || v != visits || direct != pool || !clock().Equal(now()) {
			t.Fatal("presentation did not receive the actual composition")
		}
		return &waBaoMainPresentation{}, nil
	}
	r, err := nativeAccountWaBaoRoutes(pages, sessions, pool, gate, visits, now, factory)
	if err != nil || r == nil || !called || r.active() {
		t.Fatal(r, err)
	}
	source, ok := r.dependencies.Requests.(httpapp.NativeWaBaoMemberSource)
	if !ok || source.Sessions != sessions || source.Members.Application != pages.Application {
		t.Fatal(source)
	}
	action, ok := source.Actions.(repository.NativeForumDetailActionRepository)
	if !ok || action.DB != db || action.Binding != pool.Binding {
		t.Fatal(action)
	}
	if _, ok := r.dependencies.Management.(httpapp.NativeWaBaoMemberManager); !ok {
		t.Fatal("actual member password gate missing")
	}
	store, ok := r.dependencies.Business.Store.(repository.NativeWaBaoRepository)
	if !ok || store.DB != pool.CommandDB {
		t.Fatal(store)
	}
	effects, ok := r.dependencies.Business.Effects.(repository.NativeWaBaoSQLEffects)
	if !ok || effects.Repository.DB != pool.CommandDB {
		t.Fatal(effects)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWaBaoMainAbsentAndTypedNilPresentationNeverPublish(t *testing.T) {
	if r, err := nativeAccountWaBaoRoutes(httpapp.NativeMemberPages{}, nil, repository.NativeAdminDirectPool{}, auth.NativeMemberPasswordGate{}, nil, nil, nil); err != nil || r != nil {
		t.Fatal(r, err)
	}
	r, _, _, _, _ := waBaoMainFixture(t)
	var presentation *waBaoMainPresentation
	r.dependencies.Presentation = presentation
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 || r.active() {
		t.Fatal("typed nil presentation published routes", err)
	}
}

func TestNativeWaBaoMainRealThirteenRouteBatchAndOriginalRuleHTML(t *testing.T) {
	r, requests, store, _, _ := waBaoMainFixture(t)
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if !r.active() || len(engine.Routes()) != 13 || r.service.Bindings.Engine != engine {
		t.Fatal("actual batch is not bound")
	}
	for key := range nativeAccountWaBaoRouteKeys() {
		method, path, ok := strings.Cut(key, " ")
		if !ok || !r.installedControl(method, path) || strings.Contains(strings.ToLower(path), ".aspx") {
			t.Fatal(key)
		}
	}
	request := httptest.NewRequest(http.MethodGet, "/games/waBao/info.html?siteid=1000&classid=7", nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), `data-wabao-page="info"`) || strings.Contains(recorder.Body.String(), ".aspx") || store.configCalls != 1 || requests.calls != 1 || requests.releases != 1 {
		t.Fatal(recorder.Code, recorder.Body.String(), requests, store)
	}
	for _, path := range []string{"/games/wabao/info.html", "/games/waBao/info.aspx", "/games/waBao/Rank.html"} {
		recorder = httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != 404 || requests.calls != 1 {
			t.Fatal("alias reached backend", path, recorder.Code)
		}
	}
}

func TestNativeWaBaoMainBatchPreflightIsAtomicForConflictsAndForeignEngines(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		r, requests, _, _, _ := waBaoMainFixture(t)
		engine := gin.New()
		engine.Handle(method, "/games/waBao/book_list.html", func(c *gin.Context) { c.Status(204) })
		if err := r.RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 1 || r.active() || requests.calls != 0 {
			t.Fatal(method, err)
		}
	}
	r, requests, _, _, _ := waBaoMainFixture(t)
	engine := gin.New()
	source := nativeAccountWaBaoRequests{Owner: r, Source: requests}
	if _, err := source.PrepareWaBaoRequest(context.Background(), httptest.NewRequest(http.MethodGet, "/games/waBao/info.html", nil)); err == nil || requests.calls != 0 {
		t.Fatal("uninstalled owner admitted input")
	}
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	if err := r.RegisterNativeRoutes(gin.New()); err == nil {
		t.Fatal("registrar moved to a foreign engine")
	}
	foreign := gin.New()
	foreign.GET("/games/waBao/info.html", func(c *gin.Context) { c.Status(200) })
	r.service.Bindings.Engine = foreign
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/games/waBao/info.html?siteid=1000&classid=7", nil))
	if recorder.Code != 503 || requests.calls != 0 || r.active() {
		t.Fatal("foreign path established a real game capability", recorder.Code)
	}
}

func TestNativeWaBaoMainRebateDispatchUsesRealQueryAndNoopSuccess(t *testing.T) {
	r, requests, store, manager, effects := waBaoMainFixture(t)
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	q := url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"7"}, "sid": {"fixture-sid"}, "type": {"1"}, "num": {"0"}, "per": {"2"}, "message": {"original [per] [money]"}}
	request := httptest.NewRequest(http.MethodPost, "/games/waBao/rank_list_back.html", strings.NewReader(q.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "\u8fd4\u5229\u6210\u529f") || store.rankCalls != 1 || manager.calls != 1 || requests.releases != 1 || store.credits != 0 || effects.banks != 0 || effects.messages != 0 {
		t.Fatal(recorder.Code, recorder.Body.String(), store, manager, effects)
	}
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/games/waBao/rank_list_back.html?action=gomod&siteid=1000&classid=7", nil))
	if recorder.Code != 503 || store.rankCalls != 1 || manager.calls != 1 || requests.releases != 2 {
		t.Fatal("GET load became a rebate submission", recorder.Code, store, manager)
	}
	manager.err = errors.New("test denied actual gate")
	request = httptest.NewRequest(http.MethodPost, "/games/waBao/rank_list_back.html", strings.NewReader(q.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != 503 || store.rankCalls != 1 || requests.releases != 3 || strings.Contains(recorder.Body.String(), "\u8fd4\u5229\u6210\u529f") {
		t.Fatal("manager error became a success", recorder.Code)
	}
}

func TestNativeWaBaoMainOriginalEmptyBetAndGetRedemptionReachBusinessOnce(t *testing.T) {
	r, requests, store, _, effects := waBaoMainFixture(t)
	engine := gin.New()
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	q := url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"7"}, "sid": {"fixture-sid"}, "id": {"2"}, "mywaBao": {"2"}}
	request := httptest.NewRequest(http.MethodPost, "/games/waBao/doit.html", strings.NewReader(q.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "\u53ea\u80fd\u5f55\u5165\u6570\u503c") || store.countBets != 1 || requests.calls != 1 || requests.releases != 1 || store.credits != 0 || effects.actions != 0 {
		t.Fatal(recorder.Code, recorder.Body.String(), store)
	}
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/games/waBao/book_user_win.html?action=add&siteid=1000&classid=7", nil))
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "\u6682\u65e0\u6211\u8981\u5151\u5956\u8bb0\u5f55") || store.betsRead != 2 || requests.releases != 2 || store.credits != 0 || effects.banks != 0 || effects.messages != 0 {
		t.Fatal(recorder.Code, recorder.Body.String(), store)
	}
	recorder = httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/games/waBao/book_user_win.html", nil))
	if recorder.Code != 404 || requests.calls != 2 {
		t.Fatal("redemption was silently moved to POST", recorder.Code)
	}
}

func TestNativeWaBaoMainTypedPasswordOutcomeIsPresentedNotUnavailable(t *testing.T) {
	r, requests, store, manager, effects := waBaoMainFixture(t)
	engine := gin.New()
	manager.err = &httpapp.NativeWaBaoManagerFailure{Outcome: auth.NativeMemberPasswordRequired}
	if err := r.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/games/waBao/rank_list_back.html?siteid=1000&classid=7", nil)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "needpassword") || strings.Contains(recorder.Body.String(), "FUNCTION_UNAVAILABLE") || strings.Contains(recorder.Body.String(), "\u8fd4\u5229\u6210\u529f") || store.rankCalls != 0 || store.credits != 0 || effects.banks != 0 || effects.messages != 0 || requests.releases != 1 {
		t.Fatal(recorder.Code, recorder.Body.String(), store)
	}
	if strings.Contains(recorder.Body.String(), `name="per"`) {
		t.Fatal("ordinary monetary form appeared before password admission")
	}
}
