package auth

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeAlbumPaymentFixture struct {
	NativeAlbumPaidReadStore
	stages       []string
	flag, amount legacy.Text
	debit        int64
}

func (f *nativeAlbumPaymentFixture) ReadAlbumPaymentFlag(context.Context, NativeAlbumScope, string) (legacy.Text, error) {
	f.stages = append(f.stages, "read-flag")
	return legacy.TextFromString(""), nil
}
func (f *nativeAlbumPaymentFixture) DebitAlbumPayment(_ context.Context, _ NativeAlbumScope, amount int64) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "debit")
	f.debit = amount
	return NativeAlbumReceipt{Stage: "debit", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumPaymentFixture) SetAlbumPaymentFlag(_ context.Context, _ NativeAlbumScope, _ string, flag legacy.Text) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "flag")
	f.flag = flag
	return NativeAlbumReceipt{Stage: "flag", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumPaymentFixture) AlbumPaymentBankLog(_ context.Context, _ NativeAlbumScope, amount legacy.Text, _ string, _ string, _ legacy.Text) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "banklog")
	f.amount = amount
	return NativeAlbumReceipt{Stage: "banklog", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func TestNativeAlbumPaymentRawFlagAndBanklogAmount(t *testing.T) {
	f := &nativeAlbumPaymentFixture{}
	out, e := ChargeNativeAlbumRead(context.Background(), NativeAlbumPaidReadInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, IDText: legacy.TextFromString("+007"), Price: legacy.TextFromString("+001"), InitialMoney: 5, IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}, f)
	if e != nil || !out.RetryForbidden || f.debit != 1 || f.flag.String() != "ALB+007," || f.amount.String() != "-+001" || !slices.Equal(f.stages, []string{"read-flag", "debit", "flag", "banklog"}) {
		t.Fatalf("out=%+v fixture=%+v err=%v", out, f, e)
	}
}
func TestNativeAlbumPaymentNoncanonicalZeroStillRequiresLogin(t *testing.T) {
	f := &nativeAlbumPaymentFixture{}
	out, e := ChargeNativeAlbumRead(context.Background(), NativeAlbumPaidReadInput{Scope: NativeAlbumScope{SiteID: 1000}, IDText: legacy.TextFromString("7"), Price: legacy.TextFromString("+0"), IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }}, f)
	if e != nil || !out.LoginRequired || len(f.stages) != 0 {
		t.Fatalf("out=%+v err=%v", out, e)
	}
}

type nativeAlbumActionFixture struct {
	NativeAlbumActionStore
	stages            []string
	money, experience int64
	raw               string
}

func (f *nativeAlbumActionFixture) ProgressAlbumAction8(context.Context, NativeAlbumScope) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "progress")
	return NativeAlbumReceipt{Stage: "progress", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumActionFixture) CountAlbumCompletedActions(context.Context, NativeAlbumScope) (int64, error) {
	f.stages = append(f.stages, "count")
	return 1, nil
}
func (f *nativeAlbumActionFixture) RewardAlbumAction(_ context.Context, _ NativeAlbumScope, money, experience int64) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "reward")
	f.money, f.experience = money, experience
	return NativeAlbumReceipt{Stage: "reward", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func (f *nativeAlbumActionFixture) AlbumActionBankLog(_ context.Context, _ NativeAlbumScope, _ int64, raw, _ string, _ string, _ legacy.Text) (NativeAlbumReceipt, error) {
	f.stages = append(f.stages, "banklog")
	f.raw = raw
	return NativeAlbumReceipt{Stage: "banklog", Attempted: true, Committed: true, ReadBackVerified: true}, nil
}
func TestNativeAlbumAction8ConsumesInitialSnapshotAndRawReward(t *testing.T) {
	f := &nativeAlbumActionFixture{}
	now := time.Date(2026, 11, 18, 8, 1, 2, 0, legacy.Shanghai())
	version := make([]string, 39)
	version[36], version[37], version[38] = "1", "+001", "2"
	out, e := RunNativeAlbumAction8(context.Background(), NativeAlbumActionInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, ActionTime: now, ActionState: "0", SnapshotRead: true, Version: strings.Join(version, "|")}, f, func() (time.Time, error) { return now, nil })
	if e != nil || !out.Rewarded || !out.RetryForbidden || f.money != 1 || f.experience != 2 || f.raw != "+001" || !slices.Equal(f.stages, []string{"progress", "count", "reward", "banklog"}) {
		t.Fatalf("out=%+v fixture=%+v err=%v", out, f, e)
	}
	f = &nativeAlbumActionFixture{}
	out, e = RunNativeAlbumAction8(context.Background(), NativeAlbumActionInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 42}, ActionTime: now, ActionState: "1", SnapshotRead: true}, f, func() (time.Time, error) { return now, nil })
	if e != nil || out.Rewarded || !slices.Equal(f.stages, []string{"progress"}) {
		t.Fatalf("cached state lost: %+v %v", out, e)
	}
}
