package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

// All fixtures are confined to this test file. Production has no fake store.
type waBaoTestStore struct {
	NativeWaBaoStore
	trace              []string
	fail               string
	config             *NativeWaBaoConfig
	round              *NativeWaBaoRound
	bets               []NativeWaBaoBet
	ranks              []NativeWaBaoRank
	rank               *NativeWaBaoRank
	count, total, pass int64
	inserts            []NativeWaBaoBet
	updates            []NativeWaBaoBet
	changes            []int64
	top                int
}

var waBaoTestFailure = errors.New("test command failure")

func (s *waBaoTestStore) command(name string) error {
	s.trace = append(s.trace, name)
	if s.fail == name {
		return waBaoTestFailure
	}
	return nil
}
func (s *waBaoTestStore) Config(context.Context, int64) (*NativeWaBaoConfig, error) {
	if err := s.command("config read"); err != nil {
		return nil, err
	}
	if s.config == nil {
		return nil, nil
	}
	value := *s.config
	return &value, nil
}
func (s *waBaoTestStore) AddConfig(_ context.Context, c *NativeWaBaoConfig) error {
	if err := s.command("config add"); err != nil {
		return err
	}
	c.ID = 1
	value := *c
	s.config = &value
	return nil
}
func (s *waBaoTestStore) UpdateConfig(_ context.Context, c NativeWaBaoConfig) error {
	if err := s.command("config update"); err != nil {
		return err
	}
	s.config = &c
	return nil
}
func (s *waBaoTestStore) LatestRound(context.Context, int64) (*NativeWaBaoRound, error) {
	if err := s.command("round read"); err != nil {
		return nil, err
	}
	if s.round == nil {
		return nil, nil
	}
	value := *s.round
	return &value, nil
}
func (s *waBaoTestStore) AddRound(_ context.Context, r *NativeWaBaoRound) error {
	if err := s.command("round add"); err != nil {
		return err
	}
	r.ID = 2
	value := *r
	s.round = &value
	return nil
}
func (s *waBaoTestStore) UpdateRound(_ context.Context, r NativeWaBaoRound) error {
	if err := s.command("round update"); err != nil {
		return err
	}
	s.round = &r
	return nil
}
func (s *waBaoTestStore) PassCount(context.Context, int64) (int64, error) {
	return s.pass, s.command("pass read")
}
func (s *waBaoTestStore) CountBets(context.Context, NativeWaBaoFilter) (int64, error) {
	return s.count, s.command("bet count")
}
func (s *waBaoTestStore) BetTotal(context.Context, NativeWaBaoFilter) (int64, error) {
	return s.total, s.command("bet total")
}
func (s *waBaoTestStore) Bets(context.Context, NativeWaBaoFilter, *NativeWaBaoListWindow) ([]NativeWaBaoBet, error) {
	return s.bets, s.command("bets read")
}
func (s *waBaoTestStore) AddBet(_ context.Context, b *NativeWaBaoBet) error {
	if err := s.command("bet add"); err != nil {
		return err
	}
	b.ID = 3
	s.inserts = append(s.inserts, *b)
	return nil
}
func (s *waBaoTestStore) UpdateBet(_ context.Context, b NativeWaBaoBet) error {
	if err := s.command("bet update"); err != nil {
		return err
	}
	s.updates = append(s.updates, b)
	return nil
}
func (s *waBaoTestStore) MarkRedeemed(context.Context, int64) error { return s.command("redeem mark") }
func (s *waBaoTestStore) DebitMoney(_ context.Context, site, user, cost int64) error {
	if err := s.command("debit"); err != nil {
		return err
	}
	s.changes = append(s.changes, -cost)
	return nil
}
func (s *waBaoTestStore) ChangeMoney(_ context.Context, site, user, cost int64) error {
	if err := s.command("credit"); err != nil {
		return err
	}
	s.changes = append(s.changes, cost)
	return nil
}
func (s *waBaoTestStore) Rank(context.Context, int64, int64) (*NativeWaBaoRank, error) {
	if err := s.command("rank read"); err != nil {
		return nil, err
	}
	if s.rank == nil {
		return nil, nil
	}
	value := *s.rank
	return &value, nil
}
func (s *waBaoTestStore) AddRank(_ context.Context, r *NativeWaBaoRank) error {
	if err := s.command("rank add"); err != nil {
		return err
	}
	value := *r
	s.rank = &value
	return nil
}
func (s *waBaoTestStore) UpdateRank(_ context.Context, r NativeWaBaoRank) error {
	if err := s.command("rank update"); err != nil {
		return err
	}
	s.rank = &r
	return nil
}
func (s *waBaoTestStore) Ranks(_ context.Context, site int64, kind string, w *NativeWaBaoListWindow, top int) ([]NativeWaBaoRank, error) {
	s.top = top
	return s.ranks, s.command("ranks read")
}

type waBaoTestEffects struct {
	store    *waBaoTestStore
	notice   bool
	messages []NativeWaBaoMessage
	banks    []NativeWaBaoBankEntry
}

func (s *waBaoTestEffects) SaveWaBaoBank(_ context.Context, e NativeWaBaoBankEntry) error {
	if err := s.store.command("bank"); err != nil {
		return err
	}
	s.banks = append(s.banks, e)
	return nil
}
func (s *waBaoTestEffects) SaveWaBaoMessage(_ context.Context, e NativeWaBaoMessage) error {
	if err := s.store.command("message"); err != nil {
		return err
	}
	s.messages = append(s.messages, e)
	return nil
}
func (s *waBaoTestEffects) WaBaoUserAction(_ context.Context, a NativeWaBaoActor, id int) error {
	if id != 14 {
		panic("wrong action")
	}
	if err := s.store.command("action"); err != nil {
		return err
	}
	if s.notice {
		return &NativeWaBaoActionNotice{Message: "daily task finished"}
	}
	return nil
}
func waBaoTestBaseline() (NativeWaBaoBusiness, *waBaoTestStore, *waBaoTestEffects, NativeWaBaoActor, NativeWaBaoConfig, NativeWaBaoRound) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	actor := NativeWaBaoActor{SiteID: 1000, UserID: 1001, Money: 100000, Nickname: "member", Manager: true, Now: now}
	config := NativeWaBaoConfig{ID: 1, SiteID: 1000, Config: NativeWaBaoDefaultConfig, UpdateTime: now, TodayTimes: 4, TodayMoney: 400}
	round := NativeWaBaoRound{ID: 2, SiteID: 1000, Period: 1042, Year: "2026", OpenTime: now.Add(time.Minute)}
	store := &waBaoTestStore{config: &config, round: &round, pass: 1}
	effects := &waBaoTestEffects{store: store}
	business := NativeWaBaoBusiness{Store: store, Effects: effects, TickCount: func() (int32, error) { return 12345, nil }}
	return business, store, effects, actor, config, round
}

func TestNativeWaBaoAllDiceAndOriginalMode15(t *testing.T) {
	for a := 1; a <= 6; a++ {
		for b := 1; b <= 6; b++ {
			for c := 1; c <= 6; c++ {
				sum := a + b + c
				balls := [8]string{strconv.Itoa(a), strconv.Itoa(b), strconv.Itoa(c), strconv.Itoa(sum)}
				triple := a == b && b == c
				if WaBaoIsWin(16, "", balls) != triple {
					t.Fatalf("any triple %v", balls)
				}
				for choice := 1; choice <= 6; choice++ {
					content := strconv.Itoa(choice)
					if WaBaoIsWin(15, content, balls) {
						t.Fatalf("original sum-slot mode15 unexpectedly wins: %v %s", balls, content)
					}
					count := 0
					for _, die := range []int{a, b, c} {
						if die == choice {
							count++
						}
					}
					if WaBaoIsWin(14, content, balls) != (!triple && count == 2) {
						t.Fatalf("pair %v %s", balls, content)
					}
				}
				for play, allowed := range map[int64][]int{2: {9, 10, 11, 12}, 3: {8, 13}, 4: {7, 14}, 5: {6, 15}, 6: {5, 16}, 13: {4, 17}} {
					for choice := 3; choice <= 18; choice++ {
						valid := false
						for _, v := range allowed {
							valid = valid || v == choice
						}
						want := !triple && valid && choice == sum
						if WaBaoIsWin(play, strconv.Itoa(choice), balls) != want {
							t.Fatalf("sum %d %v %d", play, balls, choice)
						}
					}
				}
				if WaBaoIsWin(1, "\u5927", balls) != (!triple && sum >= 11 && sum <= 17) || WaBaoIsWin(1, "\u5c0f", balls) != (!triple && sum >= 4 && sum <= 10) {
					t.Fatalf("big-small %v", balls)
				}
				if WaBaoIsWin(17, "\u5355", balls) != (!triple && sum >= 4 && sum <= 17 && sum%2 == 1) || WaBaoIsWin(17, "\u53cc", balls) != (!triple && sum >= 4 && sum <= 17 && sum%2 == 0) {
					t.Fatalf("odd-even %v", balls)
				}
			}
		}
	}
}

func TestNativeWaBaoDrawSeedChainAndForceThreshold(t *testing.T) {
	for _, tick := range []int32{0, 1, -1, 12345, math.MinInt32, math.MaxInt32} {
		parent := legacy.NewFrameworkRandom(tick)
		var expected [8]string
		var children [3]*legacy.FrameworkRandom
		for i := range children {
			seed, _ := parent.NextRange(1000, 9999999)
			children[i] = legacy.NewFrameworkRandom(int32(seed))
			v, _ := children[i].NextRange(1, 7)
			expected[i] = strconv.Itoa(v)
		}
		if expected[0] == expected[1] && expected[0] == expected[2] {
			for i := 1; i < 3; i++ {
				v, _ := children[i].NextRange(1, 7)
				expected[i] = strconv.Itoa(v)
			}
		}
		normal, replacement, err := WaBaoDraw(tick, 40, 40)
		if err != nil || replacement != "" || normal[0] != expected[0] || normal[1] != expected[1] || normal[2] != expected[2] {
			t.Fatalf("seed chain %d %v %v %s %v", tick, normal, expected, replacement, err)
		}
		next, _ := children[2].NextRange(50, 100)
		for _, pass := range []int64{0, 41} {
			forced, threshold, err := WaBaoDraw(tick, pass, 40)
			if err != nil || forced[0] != expected[0] || forced[1] != forced[0] || forced[2] != forced[0] || forced[7] != "\u8c79" || forced[4] != "" || forced[5] != "" || forced[6] != "" || threshold != strconv.Itoa(next) {
				t.Fatalf("force %d/%d %v %s %v", tick, pass, forced, threshold, err)
			}
		}
	}
}

func TestNativeWaBaoPrizeRoundToEven(t *testing.T) {
	for _, tc := range []struct {
		money         int64
		odds, percent string
		want          int64
	}{{1, "2.5", "100", 2}, {1, "3.5", "100", 4}, {1, "-2.5", "100", -2}, {100, "1.95", "95", 185}, {100, "1,000", "100", 100000}} {
		got, err := waBaoPrize(tc.money, tc.odds, tc.percent)
		if err != nil || got != tc.want {
			t.Fatalf("%+v got %d %v", tc, got, err)
		}
	}
	for _, odds := range []string{"NaN", "+Inf", "1e400", "bad"} {
		if _, err := waBaoPrize(1, odds, "100"); err == nil {
			t.Fatal(odds)
		}
	}
	if WaBaoCountNum(",9,, 10 , ") != 2 {
		t.Fatal("count keeps original trim semantics")
	}
}

func TestNativeWaBaoBetTailsLeaveEarlierCommands(t *testing.T) {
	want := []string{"bet count", "bet add", "debit", "bank", "config update", "action"}
	for failedIndex := -1; failedIndex < len(want); failedIndex++ {
		if failedIndex == 0 {
			continue
		}
		name := "success"
		if failedIndex >= 0 {
			name = want[failedIndex]
		}
		t.Run(name, func(t *testing.T) {
			business, store, effects, actor, config, round := waBaoTestBaseline()
			if failedIndex >= 0 {
				store.fail = name
			}
			out, err := business.Bet(context.Background(), actor, config, round, "2", ",9,10", "100")
			end := len(want)
			if failedIndex >= 0 {
				end = failedIndex + 1
			}
			if !reflect.DeepEqual(store.trace, want[:end]) {
				t.Fatalf("trace %v", store.trace)
			}
			if failedIndex < 0 {
				if err != nil || out.Info != "OK" || !out.Committed || out.Writes != 5 || out.OriginalNoMutationSuccessConfirmed {
					t.Fatal(out, err)
				}
				if store.inserts[0].Num != 2 || store.changes[0] != -200 || effects.banks[0].Money != "-200" || store.config.TodayTimes != 5 || store.config.TodayMoney != 600 {
					t.Fatal(store.inserts, store.changes, store.config)
				}
				return
			}
			var failure *NativeWaBaoFailure
			if !errors.As(err, &failure) || !errors.Is(err, waBaoTestFailure) || out.Info != "" || out.Committed || out.OriginalNoMutationSuccessConfirmed || out.Writes != failedIndex-1 {
				t.Fatal(out, err)
			}
			if failedIndex > 1 && len(store.inserts) != 1 {
				t.Fatal("insert disappeared after failed tail")
			}
		})
	}
}

func TestNativeWaBaoBetRejectionsAndDailyDayOnly(t *testing.T) {
	for _, tc := range []struct {
		name, content, money, info string
		balance, count             int64
		seconds                    int
		state                      int64
		status                     int
	}{{"empty", "", "100", "NUMBER", 100000, 0, 60, 0, 200}, {"non-numeric", ",9", "bad", "NUMBER", 100000, 0, 60, 0, 200}, {"no-money", ",9", "100", "NOMONEY", 0, 0, 60, 0, 200}, {"minimum", ",9", "99", "NUMBER", 100000, 0, 60, 0, 200}, {"maximum", ",9", "20001", "NUMBER", 100000, 0, 60, 0, 200}, {"count", ",9", "100", "", 100000, 3, 60, 0, 429}, {"last-second", ",9", "100", "", 100000, 0, 9, 0, 409}, {"ended", ",9", "100", "", 100000, 0, 60, 2, 409}} {
		t.Run(tc.name, func(t *testing.T) {
			business, store, _, actor, config, round := waBaoTestBaseline()
			actor.Money = tc.balance
			store.count = tc.count
			round.State = tc.state
			round.OpenTime = actor.Now.Add(time.Duration(tc.seconds) * time.Second)
			out, err := business.Bet(context.Background(), actor, config, round, "2", tc.content, tc.money)
			if err != nil || out.Info != tc.info || out.Status != tc.status || out.Writes != 0 || len(store.inserts) != 0 {
				t.Fatal(out, err, store.trace)
			}
		})
	}
	business, store, _, actor, config, round := waBaoTestBaseline()
	config.UpdateTime = actor.Now.AddDate(0, -1, 0)
	if out, err := business.Bet(context.Background(), actor, config, round, "16", "0", "100"); err != nil || out.Info != "OK" || store.inserts[0].Content != "" || store.inserts[0].Num != 1 || store.config.TodayTimes != 5 || !store.config.UpdateTime.Equal(config.UpdateTime) {
		t.Fatal(out, err, store.config)
	}
	business, store, _, actor, config, round = waBaoTestBaseline()
	_ = config.SetSlot(19, "150")
	store.total = 100
	if out, err := business.Bet(context.Background(), actor, config, round, "2", ",9", "100"); err != nil || out.Status != 429 || len(store.inserts) != 0 {
		t.Fatal(out, err)
	}
}

func TestNativeWaBaoTaskNoticeDoesNotForgeBetOK(t *testing.T) {
	business, store, effects, actor, config, round := waBaoTestBaseline()
	effects.notice = true
	out, err := business.Bet(context.Background(), actor, config, round, "2", ",9", "100")
	if err != nil || out.Info != "" || out.Message != "daily task finished" || out.Committed || out.Writes != 4 || len(store.inserts) != 1 || len(store.changes) != 1 {
		t.Fatal(out, err)
	}
}

func TestNativeWaBaoRedeemTailsAndEmpty(t *testing.T) {
	want := []string{"bets read", "redeem mark", "redeem mark", "credit", "bank", "message"}
	for _, failed := range []string{"", "redeem mark", "credit", "bank", "message"} {
		t.Run("failure="+failed, func(t *testing.T) {
			business, store, _, actor, _, _ := waBaoTestBaseline()
			store.bets = []NativeWaBaoBet{{ID: 1, GetMoney: 200}, {ID: 2, GetMoney: 300}}
			store.fail = failed
			out, err := business.Redeem(context.Background(), actor)
			end := len(want)
			if failed != "" {
				for i, s := range want {
					if s == failed {
						end = i + 1
						break
					}
				}
			}
			if !reflect.DeepEqual(store.trace, want[:end]) {
				t.Fatal(store.trace)
			}
			if failed == "" {
				if err != nil || out.Info != "OK" || !out.Committed || out.Writes != 5 || store.changes[0] != 500 {
					t.Fatal(out, err)
				}
				return
			}
			if !errors.Is(err, waBaoTestFailure) || out.Committed || out.Info != "" || out.Writes != end-2 {
				t.Fatal(out, err)
			}
		})
	}
	business, store, _, actor, _, _ := waBaoTestBaseline()
	out, err := business.Redeem(context.Background(), actor)
	if err != nil || out.Info != "NO" || out.Committed || out.OriginalNoMutationSuccessConfirmed || out.Writes != 0 || !reflect.DeepEqual(store.trace, []string{"bets read"}) {
		t.Fatal(out, err)
	}
}

func TestNativeWaBaoRebateZeroQueryAttestationAndPartialTails(t *testing.T) {
	for _, rows := range [][]NativeWaBaoRank{nil, {}, {{UserID: 42, RankMoney: -151}}} {
		business, store, effects, actor, _, _ := waBaoTestBaseline()
		store.ranks = rows
		out, err := business.Rebate(context.Background(), actor, "2", "0", "2", "per=[per] money=[money]")
		if err != nil || out.Info != "OK" || out.Committed != (len(rows) > 0) || out.OriginalNoMutationSuccessConfirmed != (len(rows) == 0) || store.top != 0 {
			t.Fatal(out, err)
		}
		if len(rows) > 0 && (store.changes[0] != 3 || effects.messages[0].Content != "per=2 money=3") {
			t.Fatal(store.changes, effects.messages)
		}
	}
	for _, failed := range []string{"ranks read", "credit", "bank", "message"} {
		business, store, _, actor, _, _ := waBaoTestBaseline()
		store.ranks = []NativeWaBaoRank{{UserID: 42, RankMoney: 100}}
		store.fail = failed
		out, err := business.Rebate(context.Background(), actor, "1", "0", "2", "")
		if !errors.Is(err, waBaoTestFailure) || out.Info != "" || out.Committed || out.OriginalNoMutationSuccessConfirmed {
			t.Fatal(failed, out, err)
		}
	}
	business, store, _, actor, _, _ := waBaoTestBaseline()
	actor.Manager = false
	out, err := business.Rebate(context.Background(), actor, "1", "0", "2", "")
	if err != nil || out.Status != 403 || len(store.trace) != 0 || out.OriginalNoMutationSuccessConfirmed {
		t.Fatal(out, err)
	}
}

func TestNativeWaBaoIndexInitializationResetAndSettlementPartial(t *testing.T) {
	business, store, _, actor, _, _ := waBaoTestBaseline()
	store.config, store.round = nil, nil
	config, round, err := business.Index(context.Background(), actor)
	if err != nil || config.Config != NativeWaBaoDefaultConfig || round.Period != 1001 || round.Year != "2026" || round.OpenTime.Sub(actor.Now) != 5*time.Minute || !reflect.DeepEqual(store.trace, []string{"config read", "config add", "round read", "round add"}) {
		t.Fatal(config, round, err, store.trace)
	}
	business, store, _, actor, _, _ = waBaoTestBaseline()
	store.round.State = 2
	store.round.Period = 5555
	_, round, err = business.Index(context.Background(), actor)
	if err != nil || round.Period != 1001 {
		t.Fatal(round, err)
	}
	business, store, _, actor, _, _ = waBaoTestBaseline()
	store.round.OpenTime = actor.Now
	store.pass = 0
	store.bets = []NativeWaBaoBet{{ID: 7, SiteID: actor.SiteID, UserID: actor.UserID, Num: 2, Type: 2, Content: ",9,10,", BetMoney: 100}}
	_, round, err = business.Index(context.Background(), actor)
	if err != nil || round.Period != 1043 || len(store.updates) != 4 || store.rank.TimesTotal != 2 || store.rank.RankTimes != -2 || store.rank.RankMoney != -200 {
		t.Fatal(round, err, store.updates, store.rank)
	}
	for _, bet := range store.updates {
		if bet.Attribute != 0 || bet.State != 1 {
			t.Fatal(bet)
		}
	}
	business, store, _, actor, _, _ = waBaoTestBaseline()
	store.round.OpenTime = actor.Now
	store.pass = 0
	store.fail = "rank add"
	store.bets = []NativeWaBaoBet{{ID: 7, SiteID: actor.SiteID, UserID: actor.UserID, Num: 1, Type: 16, Content: "", BetMoney: 100}}
	if _, _, err = business.Index(context.Background(), actor); !errors.Is(err, waBaoTestFailure) || store.round.State != 2 || strings.Contains(strings.Join(store.trace, "|"), "round add") {
		t.Fatal(err, store.trace, store.round)
	}
}
