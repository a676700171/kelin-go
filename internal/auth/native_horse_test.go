package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Pure unit fixtures assert source order only; they are not database receipts
// or runtime acceptance, and every authored test in this package is NOTRUN.
type horseFixture struct {
	NativeHorseStore
	config          *NativeWaBaoConfig
	current, last   *NativeHorseRound
	bets            []NativeHorseBet
	count, total    int64
	events          []string
	fail            string
	added           *NativeHorseRound
	rankUsers       []int64
	queryDescending bool
}

func (f *horseFixture) event(value string) error {
	f.events = append(f.events, value)
	if f.fail == value {
		return errors.New("fixture failure " + value)
	}
	return nil
}
func (f *horseFixture) HorseConfig(context.Context, int64) (*NativeWaBaoConfig, error) {
	return f.config, f.event("config-read")
}
func (f *horseFixture) AddHorseConfig(_ context.Context, row *NativeWaBaoConfig) error {
	f.config = row
	return f.event("config-add")
}
func (f *horseFixture) UpdateHorseConfig(_ context.Context, row NativeWaBaoConfig) error {
	f.config = &row
	return f.event("config-update")
}
func (f *horseFixture) HorseRound(_ context.Context, _ int64, _ *int64, finished bool) (*NativeHorseRound, error) {
	if finished {
		return f.last, f.event("last-read")
	}
	return f.current, f.event("round-read")
}
func (f *horseFixture) AddHorseRound(_ context.Context, row *NativeHorseRound) error {
	f.added = row
	row.ID = 99
	return f.event("round-add")
}
func (f *horseFixture) UpdateHorseRound(context.Context, NativeHorseRound) error {
	return f.event("round-update")
}
func (f *horseFixture) CountHorseBets(context.Context, NativeHorseFilter) (int64, error) {
	return f.count, f.event("bet-count")
}
func (f *horseFixture) TotalHorseBets(context.Context, NativeHorseFilter) (int64, error) {
	return f.total, f.event("bet-total")
}
func (f *horseFixture) HorseBets(_ context.Context, _ NativeHorseFilter, _ NativeWaBaoListWindow, descending bool) ([]NativeHorseBet, error) {
	f.queryDescending = descending
	return f.bets, f.event("bet-list")
}
func (f *horseFixture) AddHorseBet(context.Context, *NativeHorseBet) error { return f.event("bet-add") }
func (f *horseFixture) UpdateHorseBet(context.Context, NativeHorseBet) error {
	return f.event("bet-update")
}
func (f *horseFixture) ChangeHorseMoney(_ context.Context, _ int64, _ int64, delta int64) error {
	if delta < 0 {
		return f.event("debit")
	}
	return f.event("credit")
}
func (f *horseFixture) MarkHorseLosers(context.Context, int64, int64) error {
	return f.event("losers-update")
}
func (f *horseFixture) SaveHorseRank(_ context.Context, _ int64, user int64, _ string, _ bool, _ int64) error {
	f.rankUsers = append(f.rankUsers, user)
	return f.event("rank")
}
func (f *horseFixture) SaveHorseBank(context.Context, NativeWaBaoBankEntry) error {
	return f.event("bank")
}
func (f *horseFixture) SaveHorseMessage(context.Context, NativeWaBaoMessage) error {
	return f.event("message")
}
func (f *horseFixture) HorseUserAction(context.Context, NativeWaBaoActor) error {
	return f.event("action25")
}
func horseBusinessFixture() (NativeHorseBusiness, *horseFixture, NativeWaBaoActor) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.FixedZone("test", 8*3600))
	f := &horseFixture{config: &NativeWaBaoConfig{SiteID: 1000, Config: "95|5|5|5|5|5|5|5|100|20000|1000000|5|0", UpdateTime: now}, current: &NativeHorseRound{ID: 7, SiteID: 1000, PeriodID: 1001, EndTime: now.Add(60 * time.Second)}}
	b := NativeHorseBusiness{Store: f, Effects: f, Now: func() time.Time { return now }, Tick: func() (int32, error) { return 1, nil }}
	return b, f, NativeWaBaoActor{SiteID: 1000, UserID: 1000, Money: 500, Nickname: "requester", Now: now}
}
func TestNativeHorseStrictSourceTimeBoundaries(t *testing.T) {
	// The source compares truncated minutes strictly > 60 before using hours.
	for input, want := range map[int64]string{-1: "1\u79d2", 0: "0\u79d2", 60: "60\u79d2", 61: "1\u52061\u79d2", 3600: "60\u52060\u79d2", 3601: "60\u52061\u79d2", 3659: "60\u520659\u79d2", 3660: "1\u5c0f\u65f61\u52060\u79d2"} {
		if got := NativeHorseTimeText(input); got != want {
			t.Fatalf("%d: %q != %q", input, got, want)
		}
	}
	if NativeHorseDefaultConfig != "95|5|5|5|5|5|5|5|100|20000|1000000|5|5|0" {
		t.Fatal("source default changed")
	}
}
func TestNativeHorseAddMinutesRoundsMilliseconds(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 123456700, time.FixedZone("test", 8*3600))
	for _, value := range []string{"0.00001", "-0.00001"} {
		got, err := NativeHorseAddMinutes(now, value)
		if err != nil {
			t.Fatal(err)
		}
		want := time.Millisecond
		if strings.HasPrefix(value, "-") {
			want = -want
		}
		if got.Sub(now) != want {
			t.Fatalf("%q delta %v", value, got.Sub(now))
		}
	}
	if _, err := NativeHorseAddMinutes(now, "NaN"); err == nil {
		t.Fatal("NaN date admitted")
	}
}
func TestNativeHorseFinishedPeriodRetainsSourceReset(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.current.Result = "finished"
	f.current.PeriodID = 9001
	got, err := b.Index(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if got.Current.PeriodID != 1001 || f.added == nil || got.ShowChat != 1000000 {
		t.Fatalf("reset/showRe changed: %+v", got)
	}
}
func TestNativeHorseSettlementUsesASCAndRequestUserLoserRank(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.current.EndTime = actor.Now.Add(-time.Second)
	// Framework Random(1).Next(1,7) is 2; no simulated runtime outcome is asserted.
	f.bets = []NativeHorseBet{{UserID: 2000, Type: 2, Money: 100}, {UserID: 2001, Type: 6, Money: 100}}
	f.count = 2
	_, err := b.Index(context.Background(), actor)
	if err != nil {
		t.Fatal(err)
	}
	if f.queryDescending || !reflect.DeepEqual(f.rankUsers, []int64{2000, 1000}) {
		t.Fatalf("ordering/loser owner changed: %v %v", f.queryDescending, f.rankUsers)
	}
	want := []string{"config-read", "round-read", "round-update", "bet-count", "bet-list", "bet-update", "credit", "bank", "rank", "rank", "losers-update", "round-update", "round-add", "last-read"}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatalf("source sequence: %v", f.events)
	}
}
func TestNativeHorseSettlementStopsWithoutCompensationOrNewPeriod(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.current.EndTime = actor.Now.Add(-time.Second)
	f.bets = []NativeHorseBet{{UserID: 2000, Type: 2, Money: 100}}
	f.count = 1
	f.fail = "credit"
	_, err := b.Index(context.Background(), actor)
	if err == nil || f.added != nil {
		t.Fatal("partial failure fabricated new period")
	}
	if strings.Join(f.events, ",") != "config-read,round-read,round-update,bet-count,bet-list,bet-update,credit" {
		t.Fatal(f.events)
	}
}
func TestNativeHorseMoneyReadStaysAfterOriginalTerminalGates(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.current.EndTime = actor.Now.Add(9 * time.Second)
	read := 0
	got, err := b.DoitWithMoney(context.Background(), actor, "1001", "abc", "gomod", func() (string, error) { read++; return "100", nil })
	if err != nil || got.Tip == "" || read != 0 {
		t.Fatalf("read before terminal: %+v %v reads%d", got, err, read)
	}
}
func TestNativeHorseChoiceNormalizationOnlyOnGomod(t *testing.T) {
	b, _, actor := horseBusinessFixture()
	get, err := b.Doit(context.Background(), actor, "1001", "abc", "", "")
	if err != nil || get.Choice != "abc" {
		t.Fatalf("raw GET changed %+v %v", get, err)
	}
	post, err := b.Doit(context.Background(), actor, "1001", "abc", "gomod", "100")
	if err != nil || post.Choice != "1" || post.Info != "OK" {
		t.Fatalf("command normalization %+v %v", post, err)
	}
}
func TestNativeHorseLaterActionFailureKeepsSourceOK(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.fail = "action25"
	got, err := b.Doit(context.Background(), actor, "1001", "1", "gomod", "100")
	if err != nil || got.Info != "OK" || got.Error == nil {
		t.Fatalf("later partial outcome erased %+v %v", got, err)
	}
	want := "config-read,round-read,bet-count,bet-add,debit,bank,config-update,round-update,action25"
	if strings.Join(f.events, ",") != want {
		t.Fatal(f.events)
	}
}
func TestNativeHorseBankFailureRetainsEarlierBetAndDebit(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.fail = "bank"
	got, err := b.Doit(context.Background(), actor, "1001", "1", "gomod", "100")
	if err != nil || got.Info != "" || got.Error == nil {
		t.Fatal(got, err)
	}
	if strings.Join(f.events, ",") != "config-read,round-read,bet-count,bet-add,debit,bank" {
		t.Fatal(f.events)
	}
}
func TestNativeHorseDailyComparisonIsDayOnly(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	prior := time.Date(2025, 1, 19, 12, 0, 0, 0, actor.Now.Location())
	f.config.UpdateTime = prior
	f.config.TodayTimes = 9
	f.config.TodayMoney = 1
	_, err := b.Doit(context.Background(), actor, "1001", "1", "gomod", "100")
	if err != nil || f.config.TodayTimes != 10 || f.config.TodayMoney != 101 || !f.config.UpdateTime.Equal(prior) {
		t.Fatalf("Day-only original comparison repaired: %+v %v", f.config, err)
	}
}
func TestNativeHorseConfigWritesThirteenRawFieldsAndOnlySourceCap(t *testing.T) {
	b, f, _ := horseBusinessFixture()
	parameters := [13]string{"+095", "05", "bad", "5", "5", "5", "5", "5", "100", "20000", "11", "5", "00"}
	got, info, err := b.SaveConfig(context.Background(), f.config, parameters)
	if err != nil || info != "OK" || got[0] != "+095" || got[1] != "05" || got[2] != "0" || got[10] != "10" || got[12] != "00" || len(strings.Split(f.config.Config, "|")) != 13 {
		t.Fatalf("raw config semantics %+v %q %v", got, info, err)
	}
}
func TestNativeHorseZeroLikeMoneyLimitIsNotUnlimited(t *testing.T) {
	b, f, actor := horseBusinessFixture()
	f.config.Config = "95|5|5|5|5|5|5|5|100|20000|1000000|5|00"
	got, err := b.Doit(context.Background(), actor, "1001", "1", "gomod", "100")
	if err != nil || got.Tip == "" || strings.Contains(strings.Join(f.events, ","), "bet-add") {
		t.Fatalf("exact raw zero boundary lost %+v %v %v", got, err, f.events)
	}
}
