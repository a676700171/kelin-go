package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeSigninFake struct {
	NativeSigninStore
	events  []string
	today   *NativeSigninRow
	config  *WAPSigninConfigModel
	total   *NativeSigninTotal
	money   legacy.Text
	failure string
}

func (f *nativeSigninFake) receipt(name string) (NativeSigninReceipt, error) {
	f.events = append(f.events, name)
	r := NativeSigninReceipt{Operation: name, RecordID: 71, Attempted: true, Committed: true, ReadBackVerified: true}
	if f.failure == name {
		r.ReadBackVerified = false
		return r, errors.New("injected readback failure")
	}
	return r, nil
}
func (f *nativeSigninFake) Config(context.Context, int64) (*WAPSigninConfigModel, error) {
	return f.config, nil
}
func (f *nativeSigninFake) CreateConfig(_ context.Context, m WAPSigninConfigModel) (NativeSigninReceipt, error) {
	f.config = &m
	return f.receipt("default-config")
}
func (f *nativeSigninFake) Records(_ context.Context, _ int64, mode string, _, _ int64) ([]NativeSigninRow, error) {
	f.events = append(f.events, mode)
	return nil, nil
}
func (f *nativeSigninFake) CountUser(context.Context, int64) (int64, error) { return 2, nil }
func (f *nativeSigninFake) Total(context.Context, int64) (*NativeSigninTotal, error) {
	if f.total == nil {
		return nil, nil
	}
	copy := *f.total
	return &copy, nil
}
func (f *nativeSigninFake) DayStar(context.Context, int64, time.Time) (*NativeSigninRow, error) {
	return nil, nil
}
func (f *nativeSigninFake) ResetTotal(context.Context, int64, int64, time.Time) (NativeSigninReceipt, error) {
	return f.receipt("reset")
}
func (f *nativeSigninFake) Today(context.Context, int64, time.Time) (*NativeSigninRow, error) {
	f.events = append(f.events, "duplicate")
	return f.today, nil
}
func (f *nativeSigninFake) InsertSignin(context.Context, int64, int64, legacy.Text, time.Time) (NativeSigninReceipt, error) {
	return f.receipt("insert")
}
func (f *nativeSigninFake) User(context.Context, int64) (*WAPSigninUserModel, error) {
	f.events = append(f.events, "user")
	return &WAPSigninUserModel{MoneyName: f.money}, nil
}
func (f *nativeSigninFake) SaveMedal(context.Context, int64, legacy.Text) (NativeSigninReceipt, error) {
	return f.receipt("medal")
}
func (f *nativeSigninFake) MedalMessage(context.Context, int64, int64) (NativeSigninReceipt, error) {
	return f.receipt("message")
}
func (f *nativeSigninFake) IncrementTotal(context.Context, int64, int64, bool, time.Time) (NativeSigninReceipt, error) {
	return f.receipt("streak")
}
func (f *nativeSigninFake) Reward(context.Context, int64, int64, int64) (NativeSigninReceipt, error) {
	return f.receipt("reward")
}
func (f *nativeSigninFake) BankLog(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (NativeSigninReceipt, error) {
	return f.receipt("banklog")
}
func nativeSigninTestNow() time.Time { return time.Date(2026, 11, 18, 12, 0, 0, 0, legacy.Shanghai()) }
func nativeSigninTestFilter(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return legacy.Text{}, nil
	}
	return append(legacy.Text{}, value...), nil
}

func TestNativeSigninRepeatedStillAction13WithoutFiltering(t *testing.T) {
	f := &nativeSigninFake{today: &NativeSigninRow{ID: 1}}
	s := NativeSigninState{Config: NativeSigninDefaults(1000)}
	c := NativeSigninController{Store: f, Now: nativeSigninTestNow}
	err := c.Submit(context.Background(), 1000, 1001, &s, nil, nil, nil, nil, func(legacy.Text) (legacy.Text, error) {
		t.Fatal("duplicate unexpectedly filtered content")
		return nil, nil
	}, func() (legacy.Text, error) { f.events = append(f.events, "action13"); return nil, nil })
	if err != nil || s.Outcome != "REPEATED" || !reflect.DeepEqual(f.events, []string{"duplicate", "action13"}) {
		t.Fatal(s, f.events, err)
	}
}
func TestNativeSigninRejectedStillAction13WithoutFaceOrWrites(t *testing.T) {
	f := &nativeSigninFake{}
	s := NativeSigninState{Config: NativeSigninDefaults(1000)}
	c := NativeSigninController{Store: f, Now: nativeSigninTestNow}
	filtered := 0
	err := c.Submit(context.Background(), 1000, 1001, &s, nil, legacy.TextFromString("face"), nil, nil, func(value legacy.Text) (legacy.Text, error) { filtered++; return nativeSigninTestFilter(value) }, func() (legacy.Text, error) { f.events = append(f.events, "action13"); return nil, nil })
	if err != nil || s.Outcome != "REJECTED" || filtered != 1 || !reflect.DeepEqual(f.events, []string{"duplicate", "action13"}) {
		t.Fatal(s, f.events, filtered, err)
	}
}
func TestNativeSigninClosedContentSkipsFloorAndCap(t *testing.T) {
	f := &nativeSigninFake{money: legacy.TextFromString("43.gif")}
	s := NativeSigninState{Config: NativeSigninDefaults(1000), CloseMessage: true}
	c := NativeSigninController{Store: f, Now: nativeSigninTestNow}
	err := c.Submit(context.Background(), 1000, 1001, &s, nil, nil, nil, nil, nativeSigninTestFilter, func() (legacy.Text, error) { f.events = append(f.events, "action13"); return nil, nil })
	if err != nil || s.Outcome != "SIGNED" || s.SignedID != 71 || !reflect.DeepEqual(f.events, []string{"duplicate", "insert", "user", "streak", "reward", "banklog", "latest", "today", "hot", "action13"}) {
		t.Fatal(s, f.events, err)
	}
}
func TestNativeSigninIndependentWritesAndPartialFailureNoRetry(t *testing.T) {
	f := &nativeSigninFake{money: legacy.Text{}, failure: "reward"}
	s := NativeSigninState{Config: NativeSigninDefaults(1000)}
	c := NativeSigninController{Store: f, Now: nativeSigninTestNow}
	err := c.Submit(context.Background(), 1000, 1001, &s, legacy.TextFromString("mood"), nil, nil, nil, nativeSigninTestFilter, func() (legacy.Text, error) { t.Fatal("action13 ran after original statement failed"); return nil, nil })
	var failed *NativeSigninFailure
	if !errors.As(err, &failed) || failed.Stage != "reward" || len(failed.Receipts) != 5 || !failed.Receipts[0].Committed || failed.Receipts[4].ReadBackVerified || !reflect.DeepEqual(f.events, []string{"duplicate", "insert", "user", "medal", "message", "streak", "reward"}) {
		t.Fatal(f.events, failed, err)
	}
}
func TestNativeSigninFirstDayAndNewBonusesStack(t *testing.T) {
	config := NativeSigninDefaults(1000)
	coin, exp, err := NativeSigninRewards(config, nil, true)
	if err != nil || coin != 400 || exp != 400 {
		t.Fatal(coin, exp, err)
	}
}
func TestNativeSigninExperienceReallyUsesCoinRatio(t *testing.T) {
	config := NativeSigninDefaults(1000)
	config.ExperienceIncrease = legacy.TextFromString("9.99")
	coin, exp, err := NativeSigninRewards(config, &NativeSigninTotal{Total: 3}, false)
	if err != nil || coin != 110 || exp != 110 {
		t.Fatal(coin, exp, err)
	}
}
func TestNativeSigninCapUsesCachedCountNotIncrementedCount(t *testing.T) {
	config := NativeSigninDefaults(1000)
	config.ALLCoinIncrease = 2
	coin, exp, err := NativeSigninRewards(config, &NativeSigninTotal{Total: 30}, false)
	if err != nil || coin != 105 || exp != 105 {
		t.Fatal(coin, exp, err)
	}
}
func TestNativeSigninResetPreservesCachedRewardObject(t *testing.T) {
	config := NativeSigninDefaults(1000)
	f := &nativeSigninFake{config: &config, total: &NativeSigninTotal{Total: 8, Last: nativeSigninTestNow().AddDate(0, 0, -2)}}
	state, err := (NativeSigninController{Store: f, Now: nativeSigninTestNow}).Prefix(context.Background(), 1000, 1001, false)
	if err != nil || state.Streak != 0 || state.CachedTotal == nil || state.CachedTotal.Total != 8 || !reflect.DeepEqual(f.events, []string{"latest", "today", "hot", "reset"}) {
		t.Fatal(state, f.events, err)
	}
}
func TestNativeSigninGuestPrefixCreatesActualDefaultConfig(t *testing.T) {
	f := &nativeSigninFake{}
	state, err := (NativeSigninController{Store: f, Now: nativeSigninTestNow}).Prefix(context.Background(), 1000, 0, false)
	if err != nil || state.Config.Coin != 100 || len(state.Receipts) != 1 || !state.Receipts[0].ReadBackVerified || f.events[0] != "default-config" {
		t.Fatal(state, f.events, err)
	}
}
func TestNativeSigninPasswordOriginalSixteenUnitRule(t *testing.T) {
	input := legacy.TextFromString("PaSs")
	hash, err := legacy.MD5Text(input)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := NativeSigninPassword(hash, input)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = NativeSigninPassword(legacy.TextFromString("Plain"), legacy.TextFromString("pLaIn"))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = NativeSigninPassword(nil, input)
	if err == nil || ok {
		t.Fatal("NULL password was synthesized")
	}
}
func TestNativeSigninAdminPasswordPerformsTwoIndependentUserReads(t *testing.T) {
	reads := 0
	ok, err := NativeSigninPasswordRead(legacy.TextFromString("pass"), func() (legacy.Text, error) { reads++; return legacy.TextFromString("PASS"), nil })
	if err != nil || !ok || reads != 2 {
		t.Fatal(ok, reads, err)
	}
}
