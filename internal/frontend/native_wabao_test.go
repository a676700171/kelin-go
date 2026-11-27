package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ordinary authored tests: NOTRUN. Fixtures never enter production composition.
func waBaoFixture(page WaBaoPage) WaBaoView {
	pending := WaBaoControl{UnavailableReason: "dependency-unimplemented"}
	v := WaBaoView{PageContext: PageContext{SiteID: "1000", ClassID: "882", SID: "fixture-guest-style", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: LoginPath + "?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}},
		Page: page, SourceVersion: "2", Title: "source-title", MoneyName: "\u91d1\u5e01", AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true, ManagerConfirmed: true,
		BackURL: waBaoPath(page) + "?siteid=1000&classid=882"}
	switch page {
	case WaBaoIndex:
		v.Index = &WaBaoIndexData{UserID: "0", RoundID: "19", Period: "008", Money: " -1,234.500 ", LeftTime: "source-timer", RefreshToken: "source-r", LocalMoney: "source-amount", Year: "2026", ChatShown: true, ChatListNull: true, ChatForm: pending}
		for _, id := range waBaoIndexModeOrder {
			v.Index.Plays = append(v.Index.Plays, WaBaoPlay{ID: id, Enabled: true, Control: pending})
		}
	case WaBaoDoit:
		v.Bet = &WaBaoBetData{PlayID: "3", RoundID: "19", Period: "008", Money: " -1,234.500 ", LeftTime: "source-timer", Odds: "source-odds", Min: "source-min", Max: "source-max", Num: "source-num", Selected: "source-selected", SelectionActive: true, FeeShown: true, FeePercent: "source-per", FeeComplement: "source-complement", Form: pending, Reset: pending, Choices: []WaBaoControl{pending, pending}}
	case WaBaoInfo:
		v.Rules = &WaBaoRulesData{Second: "source-second", Percent: "source-per", Min: "source-min", Max: "source-max", LimitCount: "0", LimitMoney: "0", LimitPlayMoney: "0"}
	case WaBaoHistory:
		v.History = &WaBaoHistoryData{Year: "2026", Period: "008", LPage: "3", GameID: "waBao", Form: pending, ListNull: true}
	case WaBaoBets:
		v.Bets = &WaBaoBetsData{Year: "2026", Period: "008", UserID: "0", State: "4", LPage: "3", GameID: "waBao", Form: pending, ListNull: true, Statistics: &WaBaoStatistics{People: "p", Money: "m", Count: "c", Winners: "w", WinningCount: "wc", Prize: "prize"}}
	case WaBaoWinners:
		v.Winners = &WaBaoWinnersData{ListNull: true}
	case WaBaoRedeem:
		v.Redeem = &WaBaoRedeemData{LPage: "3", GameID: "waBao", ListNull: true, Total: "source-f2-total", Redeem: pending}
	case WaBaoRank:
		v.Rank = &WaBaoRankData{}
		for range waBaoModes {
			v.Rank.Choices = append(v.Rank.Choices, pending)
		}
	case WaBaoRanking:
		v.Ranking = &WaBaoRankingData{Type: "1", GameID: "waBao", GameName: "\u6316\u5b9d", ListNull: true}
	case WaBaoRebate:
		v.Rebate = &WaBaoRebateData{Num: "0", Percent: "2", Message: "actual-source-notification[per][money]<&>", Form: pending}
	}
	v.Links = make(map[string]WaBaoControl)
	for key := range waBaoLinkSpecs(v) {
		v.Links[key] = pending
	}
	return v
}

func waBaoHTML(t *testing.T, v WaBaoView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderWaBaoPage(&body, v); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func TestWaBaoAllOriginalHTMLPages(t *testing.T) {
	for _, page := range waBaoPages {
		t.Run(string(page), func(t *testing.T) {
			body := waBaoHTML(t, waBaoFixture(page))
			if !strings.Contains(body, "data-wabao-page=\""+string(page)+"\"") || !strings.Contains(body, "data-native-slot=\"header\"") || !strings.Contains(body, "data-native-slot=\"footer\"") || !strings.Contains(body, "btBox") || strings.Contains(strings.ToLower(body), ".aspx") {
				t.Fatal("original page/common chrome or native controls missing")
			}
		})
	}
}

func TestWaBaoEntryOrderAndNoCommentedBlock(t *testing.T) {
	v := waBaoFixture(WaBaoIndex)
	v.AdTop = &HomepageContent{Template: "<div>source-top-ad</div>"}
	v.AdDown = &HomepageContent{Template: "<div>source-down-ad</div>"}
	v.Error = &HomepageContent{Template: "<div>source-error</div>"}
	v.FinalError = v.Error
	v.Index.Content = &HomepageContent{Template: "<div>source-content</div>"}
	body := waBaoHTML(t, v)
	last := -1
	for _, marker := range []string{"source-error", "source-top-ad", "\u6316\u5b9d\u7adf\u731c", "\u6211\u7684\u6295\u6ce8:", "\u6211\u7684\u5151\u5956:", "source-timer", "\u62bc:", "\u62bc\u603b\u548c:", "source-amount", "\u6211\u7684\u672a\u5f00\u6295\u6ce8", "\u5f80\u671f\u5f00\u5956", "source-content", "\u804a\u5929\u4ea4\u6d41", "name=\"content\"", "\u6682\u65e0\u804a\u5929\u8bb0\u5f55", "\u67e5\u770b\u66f4\u591a...", "source-down-ad", "\u8fd4\u56de\u6e38\u620f\u4e2d\u5fc3"} {
		at := strings.Index(body, marker)
		if at <= last {
			t.Fatalf("original entry order changed at %s", marker)
		}
		last = at
	}
	if strings.Count(body, "source-error") != 2 || strings.Count(body, " -1,234.500 ") != 2 || strings.Contains(body, "\u6295\u6ce8\u53c2\u8003") || strings.Contains(body, "\u804a\u804a\u7ecf\u9a8c\u5427") || strings.Contains(body, "\u73a9\u5bb6\u6392\u884c") || strings.Contains(body, "\u6211\u8981\u4e0b\u6ce8") {
		t.Fatal("source ERROR/balance altered or commented index block restored")
	}
	for _, field := range []string{"content", "action", "classid", "siteid", "sid", "nid", "g"} {
		if !strings.Contains(body, "name=\""+field+"\"") {
			t.Fatalf("chat control disappeared: %s", field)
		}
	}
	if !strings.Contains(body, "<fieldset disabled>") || strings.Contains(body, "action=\"/games/chat/book_re.html\"") {
		t.Fatal("missing shared chat dependency became an active form")
	}
}

func TestWaBaoAllBetModesAndOriginalFields(t *testing.T) {
	for _, mode := range waBaoModes {
		v := waBaoFixture(WaBaoDoit)
		v.Bet.PlayID = mode.ID
		v.Bet.Choices = nil
		for range waBaoSelections(mode.ID) {
			v.Bet.Choices = append(v.Bet.Choices, WaBaoControl{UnavailableReason: "unimplemented"})
		}
		if len(v.Bet.Choices) == 0 {
			v.Bet.SelectionActive = false
			v.Bet.Reset = WaBaoControl{}
		}
		body := waBaoHTML(t, v)
		for _, field := range []string{"action", "classid", "siteid", "id", "mywaBao", "sid", "content", "mymoney", "bt"} {
			if !strings.Contains(body, "name=\""+field+"\"") {
				t.Fatalf("mode %s lost original field %s", mode.ID, field)
			}
		}
		if !strings.Contains(body, mode.BetLabel+"\uff0c\u8d54\u7387source-odds\u500d") || !strings.Contains(body, "source-min-source-max") || !strings.Contains(body, "source-per%") || !strings.Contains(body, "source-complement%") {
			t.Fatal("backend original odds/range/fee strings replaced")
		}
		if mode.ID == "16" && !strings.Contains(body, "type=\"hidden\" name=\"content\"") {
			t.Fatal("any-triple original hidden content changed")
		}
		if mode.ID == "3" || mode.ID == "4" {
			if !strings.Contains(body, "\u5956\u91d18\u5143") {
				t.Fatal("source legacy explanatory text was rewritten")
			}
		}
	}
}

func TestWaBaoQueriesRulesRedemptionAndRanking(t *testing.T) {
	history := waBaoHTML(t, waBaoFixture(WaBaoHistory))
	if !strings.Contains(history, "name=\"toyears\"") || strings.Contains(history, "name=\"toyear\"") {
		t.Fatal("historical query years field silently renamed")
	}
	h := waBaoFixture(WaBaoHistory)
	h.History.GameID = "wabao"
	h.Links["success-return"] = WaBaoControl{URL: waBaoPath(WaBaoIndex) + "?siteid=1000&classid=882&id=wabao&lpage=3", Bound: true}
	h.Info = "OK"
	if !strings.Contains(waBaoHTML(t, h), "id=wabao") {
		t.Fatal("source dynamic game-id spelling was guessed or replaced")
	}
	h.History.GameID = ""
	if err := ValidateWaBaoView(h); err == nil {
		t.Fatal("missing source game id received an invented default")
	}
	bets := waBaoHTML(t, waBaoFixture(WaBaoBets))
	for _, field := range []string{"toyear", "content", "touserid", "tostate", "action", "siteid", "lpage", "classid", "sid", "go"} {
		if !strings.Contains(bets, "name=\""+field+"\"") {
			t.Fatalf("original bet filter missing: %s", field)
		}
	}
	for _, state := range []string{"_\u6240\u6709", "0_\u5f85\u5f00\u5956", "1_\u5df2\u5f00\u5956", "2_\u672a\u4e2d\u5956", "3_\u5df2\u4e2d\u5956", "4_\u672a\u5151\u5956", "5_\u5df2\u5151\u5956"} {
		if !strings.Contains(bets, state) {
			t.Fatal("original state option missing")
		}
	}
	rules := waBaoHTML(t, waBaoFixture(WaBaoInfo))
	for _, original := range []string{"1.\u6bcf\u9694source-second\u5206\u949f\u5f00\u76c5", "2.\u6bcf\u6b21\u8d62\u5bb6\u83b7\u5f97\u5956\u91d1source-per%", "4.\u6bcf\u671f\u4e0d\u9650\u6b21\u6570", "7.\u5c0f:4,5,6,7,8,9,10", "12.\u8c79\u5b50:\u4e09\u4e2a\u70b9\u6570\u76f8\u540c"} {
		if !strings.Contains(rules, original) {
			t.Fatalf("original rules changed: %s", original)
		}
	}
	redeem := waBaoHTML(t, waBaoFixture(WaBaoRedeem))
	if !strings.Contains(redeem, "source-f2-total") || !strings.Contains(redeem, "\u786e\u5b9a\u5151\u5956") {
		t.Fatal("original redemption total/control dropped")
	}
	rank := waBaoHTML(t, waBaoFixture(WaBaoRank))
	for _, mode := range waBaoModes {
		if !strings.Contains(rank, mode.RankLabel) {
			t.Fatal("original rank category dropped")
		}
	}
	rebate := waBaoHTML(t, waBaoFixture(WaBaoRebate))
	for _, field := range []string{"type", "num", "per", "message", "action", "classid", "siteid", "sid", "bt"} {
		if !strings.Contains(rebate, "name=\""+field+"\"") {
			t.Fatal("publicly linked original rebate field dropped")
		}
	}
	if !strings.Contains(rebate, "[per][money]&lt;&amp;&gt;") {
		t.Fatal("notification escaped or replaced incorrectly")
	}
}

func TestWaBaoOriginalBusinessErrorsAndNoFakeSuccess(t *testing.T) {
	for _, code := range []string{"NULL", "WAITING", "NUMBER", "NOMONEY"} {
		v := waBaoFixture(WaBaoDoit)
		v.Info = code
		v.WaitingSeconds = "source-wait"
		body := waBaoHTML(t, v)
		if !strings.Contains(body, "tip") || !strings.Contains(body, "name=\"mymoney\"") || strings.Contains(body, "\u4e0b\u6ce8\u6210\u529f") {
			t.Fatal("actual source failure swallowed or form removed")
		}
	}
	v := waBaoFixture(WaBaoDoit)
	v.Info = "OK"
	var body bytes.Buffer
	if err := RenderWaBaoPage(&body, v); err == nil || body.Len() != 0 {
		t.Fatal("uncommitted request produced fake success")
	}
	v.MutationCommitted = true
	html := waBaoHTML(t, v)
	if !strings.Contains(html, "\u4e0b\u6ce8\u6210\u529f") || strings.Contains(html, "name=\"mymoney\"") {
		t.Fatal("real source OK form suppression changed")
	}
	v = waBaoFixture(WaBaoDoit)
	v.Error = &HomepageContent{Template: "<div>actual-not-logged-in-error</div>"}
	if !strings.Contains(waBaoHTML(t, v), "actual-not-logged-in-error") {
		t.Fatal("real backend login error dropped")
	}
}

func TestWaBaoOriginalRowsNullStateAndPagination(t *testing.T) {
	pending := WaBaoControl{UnavailableReason: "dependency-unimplemented"}
	nick := &HomepageContent{Template: "<span>{{index .Values \"nick\"}}</span>", Values: map[string]string{"nick": "actual-nickname<&>"}}
	v := waBaoFixture(WaBaoHistory)
	v.History.ListNull = false
	v.History.Rows = []WaBaoDraw{{Year: "2026", Period: "008", Waiting: true, StateLabel: "actual-wait-state", Details: pending}, {Year: "2026", Period: "007", Balls: [8]string{"1", "2", "3", "6", "small", "even", "pair", ""}, StateLabel: "actual-open-state", Details: pending}}
	v.Pagination = &HomepageContent{Template: "<div>actual-pagination</div>"}
	body := waBaoHTML(t, v)
	for _, original := range []string{"class=\"line1\"", "class=\"line2\"", "2026\u5e74\u7b2c008\u671f:", "1,2,3|6|small|even pair ", "actual-pagination"} {
		if !strings.Contains(body, original) {
			t.Fatalf("original history row/paging display changed: %s", original)
		}
	}
	if strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55") {
		t.Fatal("non-null original list was rendered as null")
	}
	row := WaBaoBetRow{Time: "19\u65e508:30", Year: "2026", Period: "008", UserID: "42", PlayName: "\u5927\u5c0f", Content: "\u5c0f", Count: "02", BetMoney: " -1.250 ", Result: "actual-backend-result", ShowReturn: true, ReturnMoney: "003.50", User: pending, Nickname: nick}
	v = waBaoFixture(WaBaoBets)
	v.Bets.ListNull = false
	v.Bets.Rows = []WaBaoBetRow{row}
	body = waBaoHTML(t, v)
	for _, original := range []string{"actual-nickname&lt;&amp;&gt;", "\u6295\u6ce8\u5927\u5c0f[\u5c0f]\u517102\u6ce8", " -1.250 ", "actual-backend-result", "\uff0c\u8fd4:003.50"} {
		if !strings.Contains(body, original) {
			t.Fatalf("backend bet display was calculated or changed: %s", original)
		}
	}
	v = waBaoFixture(WaBaoRedeem)
	v.Redeem.ListNull = false
	v.Redeem.Rows = []WaBaoBetRow{row}
	if !strings.Contains(waBaoHTML(t, v), "\u6295\u6ce8[\u5927\u5c0f:\u5c0f]\u517102\u6ce8") {
		t.Fatal("redemption has a distinct original play/content format")
	}
	v = waBaoFixture(WaBaoWinners)
	v.Winners.ListNull = false
	v.Winners.Rows = []WaBaoWinnerRow{{Position: "009", Count: "02", Attribute: "actual-attribute", Nickname: nick}}
	if !strings.Contains(waBaoHTML(t, v), "Top009.") {
		t.Fatal("winner rank was recomputed in frontend")
	}
	v = waBaoFixture(WaBaoRanking)
	v.Ranking.Type = "0"
	v.Ranking.ListNull = false
	v.Ranking.Rows = []WaBaoRankingRow{{Position: "009", UserID: "42", Times: "-003", Money: "actual-money", User: pending, Nickname: nick}}
	body = waBaoHTML(t, v)
	if !strings.Contains(body, "[\u7b2c009\u540d]") || !strings.Contains(body, "\u51c0\u80dc-003\u5c40") || strings.Contains(body, "actual-money") {
		t.Fatal("original rank type branch or source rank/times changed")
	}
}

func TestWaBaoInvalidDataNoPartialOutput(t *testing.T) {
	cases := []func(*WaBaoView){
		func(v *WaBaoView) { v.DisplayConfirmed = false }, func(v *WaBaoView) { v.InfoConfirmed = false }, func(v *WaBaoView) { v.ManagerConfirmed = false },
		func(v *WaBaoView) { v.SourceVersion = "1" }, func(v *WaBaoView) { v.Navigation = nil }, func(v *WaBaoView) { v.Rules = &WaBaoRulesData{} },
		func(v *WaBaoView) { delete(v.Links, "home") }, func(v *WaBaoView) { v.Links["hidden-module"] = WaBaoControl{UnavailableReason: "x"} },
		func(v *WaBaoView) { v.Links["parent"] = WaBaoControl{URL: "/old.aspx", Bound: true} },
		func(v *WaBaoView) {
			v.Links["home"] = WaBaoControl{URL: "/wapindex.html?siteid=999&classid=0", Bound: true}
		},
		func(v *WaBaoView) {
			v.Links["home"] = WaBaoControl{URL: "/wapindex.html?siteid=1000&classid=0&classid=0", Bound: true}
		},
		func(v *WaBaoView) {
			v.Links["home"] = WaBaoControl{URL: "/%77apindex.html?siteid=1000&classid=0", Bound: true}
		},
		func(v *WaBaoView) { v.Bet.Choices = nil }, func(v *WaBaoView) { v.Bet.Odds = string([]byte{0xff}) },
		func(v *WaBaoView) { v.Error = &HomepageContent{Template: "<a href=\"/old.aspx\">legacy</a>"} },
	}
	for _, mutate := range cases {
		v := waBaoFixture(WaBaoDoit)
		mutate(&v)
		var body bytes.Buffer
		if err := RenderWaBaoPage(&body, v); err == nil || body.Len() != 0 {
			t.Fatal("invalid source data accepted or partial body emitted")
		}
	}
}

type waBaoTestService struct {
	result                    WaBaoResult
	err                       error
	load, bet, redeem, rebate int
	betCommand                WaBaoBetCommand
	redeemCommand             WaBaoRedeemCommand
	rebateCommand             WaBaoRebateCommand
}

func (s *waBaoTestService) LoadWaBaoPage(context.Context, *http.Request, WaBaoPage) (WaBaoResult, error) {
	s.load++
	return s.result, s.err
}
func (s *waBaoTestService) SubmitWaBaoBet(_ context.Context, _ *http.Request, c WaBaoBetCommand) (WaBaoResult, error) {
	s.bet++
	s.betCommand = c
	return s.result, s.err
}
func (s *waBaoTestService) RedeemWaBao(_ context.Context, _ *http.Request, c WaBaoRedeemCommand) (WaBaoResult, error) {
	s.redeem++
	s.redeemCommand = c
	return s.result, s.err
}
func (s *waBaoTestService) SubmitWaBaoRebate(_ context.Context, _ *http.Request, c WaBaoRebateCommand) (WaBaoResult, error) {
	s.rebate++
	s.rebateCommand = c
	return s.result, s.err
}

func waBaoTestRequest(t *testing.T, s *waBaoTestService, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	f, err := NewWaBaoFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestWaBaoNativeRegistrarAndTypedCommands(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var typedNil *waBaoTestService
	if _, err := NewWaBaoFrontend(typedNil); err == nil {
		t.Fatal("typed nil service accepted")
	}
	s := &waBaoTestService{}
	f, err := NewWaBaoFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.GET(waBaoPath(WaBaoRebate), func(c *gin.Context) {})
	if err := f.RegisterNativeRoutes(r); err == nil || len(r.Routes()) != 1 {
		t.Fatal("duplicate batch changed engine before preflight")
	}
	r = gin.New()
	if err := f.RegisterNativeRoutes(r); err != nil || len(r.Routes()) != 13 {
		t.Fatal("registrar must add only ten GET/three POST, no shared routes")
	}
	v := waBaoFixture(WaBaoDoit)
	v.Info, v.MutationCommitted = "OK", true
	s.result = WaBaoResult{View: v, Status: 200}
	q := url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"882"}, "id": {"19"}, "mywaBao": {"3"}, "sid": {"fixture-guest-style"}, "content": {"user original value"}, "mymoney": {"not-a-number"}, "bt": {"submit"}}
	w := waBaoTestRequest(t, s, http.MethodPost, waBaoPath(WaBaoDoit), q.Encode())
	if w.Code != 200 || s.bet != 1 || s.betCommand.Money != "not-a-number" || s.betCommand.Content != "user original value" {
		t.Fatal("frontend calculated or rewrote original user wager fields")
	}
	q.Del("content")
	q.Del("mymoney")
	v.Info, v.MutationCommitted = "NULL", false
	s.result.View = v
	w = waBaoTestRequest(t, s, http.MethodPost, waBaoPath(WaBaoDoit), q.Encode())
	if w.Code != 200 || s.betCommand.Content != "" || s.betCommand.Money != "" {
		t.Fatal("original incomplete selection form did not reach real backend NULL logic")
	}
	s.result = WaBaoResult{View: waBaoFixture(WaBaoRedeem), Status: 200}
	w = waBaoTestRequest(t, s, http.MethodGet, waBaoPath(WaBaoRedeem)+"?action=add&siteid=1000&classid=882", "")
	if w.Code != 200 || s.redeem != 1 || s.redeemCommand.Action != "add" {
		t.Fatal("original GET redemption control lost typed backend dispatch")
	}
	s.result = WaBaoResult{View: waBaoFixture(WaBaoRebate), Status: 200}
	q = url.Values{"action": {"gomod"}, "siteid": {"1000"}, "classid": {"882"}, "sid": {"fixture-guest-style"}, "type": {"2"}, "num": {""}, "per": {"source-rate"}, "message": {"notify [per] [money]"}}
	w = waBaoTestRequest(t, s, http.MethodPost, waBaoPath(WaBaoRebate), q.Encode())
	if w.Code != 200 || s.rebate != 1 || s.rebateCommand.Num != "" || s.rebateCommand.Percent != "source-rate" {
		t.Fatal("source rebate fields rewritten or calculated")
	}
}

func TestWaBaoFailuresNoBodyCookieOrProxy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, status := range []int{302, 204, 201} {
		s := &waBaoTestService{result: WaBaoResult{View: waBaoFixture(WaBaoDoit), Status: status, SetCookies: []string{"success=yes; Path=/"}}}
		w := waBaoTestRequest(t, s, http.MethodGet, waBaoPath(WaBaoDoit), "")
		if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Location") != "" {
			t.Fatal("invalid native result emitted cookies or redirect")
		}
	}
	s := &waBaoTestService{err: errors.New("real-backend-unavailable")}
	w := waBaoTestRequest(t, s, http.MethodGet, waBaoPath(WaBaoDoit), "")
	if w.Code != 503 {
		t.Fatal("service error became fake success")
	}
	s = &waBaoTestService{result: WaBaoResult{View: waBaoFixture(WaBaoDoit), Status: 200, SetCookies: []string{"bad=x\r\nInjected: yes"}}}
	w = waBaoTestRequest(t, s, http.MethodGet, waBaoPath(WaBaoDoit), "")
	if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("bad cookie bypassed buffered response preflight")
	}
	s = &waBaoTestService{}
	w = waBaoTestRequest(t, s, http.MethodPost, waBaoPath(WaBaoDoit), "action=gomod&siteid=1000&siteid=1000&classid=882&id=19&mywaBao=3&sid=x")
	if w.Code != 503 || s.bet != 0 {
		t.Fatal("duplicate form field reached backend action")
	}
}
