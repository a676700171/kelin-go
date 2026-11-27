package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeBankServiceInput() NativeMemberBankInput {
	return NativeMemberBankInput{SiteID: 1000, UserID: 1003, BankMoney: 1000, Days: 61,
		LevelRegular: legacy.TextFromString("91|92|93|94|95|96|97|7|99"),
		SiteNickname: legacy.TextFromString("site 'name"), IP: legacy.TextFromString("127.0.0.1")}
}

func TestNativeMemberBankPlan(t *testing.T) {
	for _, c := range []struct {
		name              string
		bank, days, rate  int64
		interest, balance int64
		months, remainder int64
	}{
		{"day29", 1000, 29, 7, 0, 1000, 0, 0},
		{"negative_days", 1000, -30, 7, 0, 1000, 0, 0},
		{"day30", 1000, 30, 7, 70, 1070, 1, 0},
		{"day59", 1000, 59, 7, 70, 1070, 1, 29},
		{"day60", 1000, 60, 7, 140, 1140, 2, 0},
		{"day61", 1000, 61, 7, 140, 1140, 2, 1},
		{"negative_bank", -101, 30, 7, -7, -108, 1, 0},
		{"negative_rate", 101, 30, -7, -7, 94, 1, 0},
		{"zero_bank", 0, 61, 7, 0, 0, 2, 1},
		{"multiply_wrap", math.MaxInt64, 60, 7, 0, math.MaxInt64, 2, 0},
		{"add_wrap", math.MaxInt64, 30, 1, 92233720368547758, -9131138316486228051, 1, 0},
		{"min_wrap", math.MinInt64, 30, -1, -92233720368547758, 9131138316486228050, 1, 0},
		{"rate_wrap", 1000, 60, math.MaxInt64, -20, 980, 2, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			i := nativeBankServiceInput()
			i.BankMoney, i.Days = c.bank, c.days
			rate, _ := legacy.FormatCLRMembershipInt64ZhCN(c.rate)
			i.LevelRegular = append(legacy.TextFromString("0|1|2|3|4|5|6|"), rate...)
			p, err := PlanNativeMemberBankInterest(i)
			if err != nil || p.Interest != c.interest || p.Balance != c.balance || p.Months != c.months || p.Remainder != c.remainder {
				t.Fatalf("plan=%+v error=%v", p, err)
			}
			if i.Days >= 30 && p.Rate != c.rate {
				t.Fatalf("rate=%d", p.Rate)
			}
		})
	}
}

func TestNativeMemberBankInvalidRateIsZero(t *testing.T) {
	for _, c := range []struct {
		name  string
		value legacy.Text
	}{
		{"null", nil}, {"empty", legacy.Text{}}, {"missing", legacy.TextFromString("1|2")},
		{"invalid", legacy.TextFromString("0|0|0|0|0|0|0|bad")},
		{"overflow", legacy.TextFromString("0|0|0|0|0|0|0|9223372036854775808")},
		{"surrogate", append(legacy.TextFromString("0|0|0|0|0|0|0|"), 0xd800)},
	} {
		t.Run(c.name, func(t *testing.T) {
			i := nativeBankServiceInput()
			i.LevelRegular = c.value
			p, err := PlanNativeMemberBankInterest(i)
			if err != nil || p.Rate != 0 || p.Interest != 0 || p.Balance != 1000 {
				t.Fatalf("plan=%+v error=%v", p, err)
			}
		})
	}
}

func TestNativeMemberBankPlanOwnsText(t *testing.T) {
	i := nativeBankServiceInput()
	p, err := PlanNativeMemberBankInterest(i)
	if err != nil {
		t.Fatal(err)
	}
	i.LevelRegular[0], i.SiteNickname[0], i.IP[0] = 'x', 'x', 'x'
	if p.Input.LevelRegular[0] != '9' || p.Input.SiteNickname[0] != 's' || p.Input.IP[0] != '1' {
		t.Fatal("input text was aliased")
	}
	for _, id := range []int64{0, -1} {
		i := nativeBankServiceInput()
		i.SiteID = id
		if _, err := PlanNativeMemberBankInterest(i); !errors.Is(err, ErrNativeMemberBankDependencies) {
			t.Fatalf("site %d: %v", id, err)
		}
		i = nativeBankServiceInput()
		i.UserID = id
		if _, err := PlanNativeMemberBankInterest(i); !errors.Is(err, ErrNativeMemberBankDependencies) {
			t.Fatalf("user %d: %v", id, err)
		}
	}
}

type nativeBankFake struct {
	events            []string
	plan              NativeMemberBankPlan
	title, content    legacy.Text
	failAt            string
	cause, closeError error
	receipt           NativeMemberBankReceipt
	customReceipt     bool
	nilOperation      bool
}

func (f *nativeBankFake) OpenBankInterest(_ context.Context, p NativeMemberBankPlan) (NativeMemberBankOperation, error) {
	f.events = append(f.events, "open")
	f.plan = p
	if f.failAt == "open" {
		return nil, f.cause
	}
	if f.nilOperation {
		return nil, nil
	}
	return f, nil
}
func (f *nativeBankFake) run(stage string) (NativeMemberBankReceipt, error) {
	f.events = append(f.events, stage)
	if f.failAt == stage {
		r := NativeMemberBankReceipt{Attempted: true}
		if f.customReceipt {
			r = f.receipt
		}
		return r, f.cause
	}
	return NativeMemberBankReceipt{Attempted: true, Confirmed: true, Affected: 1}, nil
}
func (f *nativeBankFake) UpdateBalance(context.Context) (NativeMemberBankReceipt, error) {
	return f.run("balance")
}
func (f *nativeBankFake) InsertInterestLog(context.Context) (NativeMemberBankReceipt, error) {
	return f.run("banklog")
}
func (f *nativeBankFake) InsertInterestMessage(_ context.Context, title, content legacy.Text) (NativeMemberBankReceipt, error) {
	f.title, f.content = slices.Clone(title), slices.Clone(content)
	return f.run("message")
}
func (f *nativeBankFake) Close() error { f.events = append(f.events, "close"); return f.closeError }
func nativeBankFakeService(f *nativeBankFake) NativeMemberBankInterestService {
	return NativeMemberBankInterestService{Store: f, Now: func() (time.Time, error) {
		f.events = append(f.events, "clock")
		if f.failAt == "clock" {
			return time.Time{}, f.cause
		}
		if f.failAt == "clock_range" {
			return time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), nil
		}
		return time.Date(2026, 11, 15, 4, 34, 56, 123456700, time.UTC), nil
	}}
}

func TestNativeMemberBankServiceOrderAndMessage(t *testing.T) {
	for _, bank := range []int64{1000, 0} {
		t.Run(map[bool]string{true: "nonzero", false: "zero"}[bank != 0], func(t *testing.T) {
			f := &nativeBankFake{}
			i := nativeBankServiceInput()
			i.BankMoney = bank
			before := i
			r, err := nativeBankFakeService(f).Apply(context.Background(), i)
			want := []string{"open", "balance", "clock", "close"}
			if bank != 0 {
				want = []string{"open", "balance", "clock", "banklog", "message", "close"}
			}
			if err != nil || r.State != "complete" || r.FailureStage != "" || !reflect.DeepEqual(f.events, want) {
				t.Fatalf("result=%+v events=%v err=%v", r, f.events, err)
			}
			if !reflect.DeepEqual(i, before) {
				t.Fatal("hydrated member was changed")
			}
			if bank != 0 {
				if f.title.String() != "\u60a8\u7684\u94f6\u884c\u6708\u7ed3\u606f:2\u4e2a\u6708\uff0c\u5229\u606f:140" || f.content.String() != "\u6267\u884c\u65f6\u95f42026/11/15 12:34:56" {
					t.Fatalf("title=%q content=%q", f.title.String(), f.content.String())
				}
				if len(r.Receipts) != 3 || f.plan.Interest != 140 {
					t.Fatalf("plan/result=%+v", r)
				}
			} else if len(r.Receipts) != 1 || f.title != nil {
				t.Fatalf("zero wrote notifications: %+v", r)
			}
		})
	}
}

func TestNativeMemberBankServiceSkipAndDependencies(t *testing.T) {
	i := nativeBankServiceInput()
	i.Days = 29
	r, err := (NativeMemberBankInterestService{}).Apply(context.Background(), i)
	if err != nil || r.State != "skipped" || len(r.Receipts) != 0 {
		t.Fatalf("skip=%+v %v", r, err)
	}
	i.Days = 30
	for _, s := range []NativeMemberBankInterestService{{}, {Store: &nativeBankFake{}}, {Now: func() (time.Time, error) { return time.Time{}, nil }}} {
		r, err := s.Apply(context.Background(), i)
		if !errors.Is(err, ErrNativeMemberBankDependencies) || r.State != "not_written" || r.RetryForbidden {
			t.Fatalf("dependencies=%+v %v", r, err)
		}
	}
	f := &nativeBankFake{nilOperation: true}
	r, err = nativeBankFakeService(f).Apply(context.Background(), i)
	if !errors.Is(err, ErrNativeMemberBankDependencies) || r.FailureStage != "open" || !slices.Equal(f.events, []string{"open"}) {
		t.Fatalf("nil=%+v %v", r, err)
	}
}

func TestNativeMemberBankServiceFailureReceipts(t *testing.T) {
	cause := errors.New("controlled bank failure")
	for _, c := range []struct {
		stage, state string
		events       []string
		attempted    bool
	}{
		{"open", "not_written", []string{"open"}, false},
		{"balance", "unconfirmed", []string{"open", "balance", "close"}, true},
		{"clock", "partial", []string{"open", "balance", "clock", "close"}, true},
		{"clock_range", "partial", []string{"open", "balance", "clock", "close"}, true},
		{"banklog", "partial", []string{"open", "balance", "clock", "banklog", "close"}, true},
		{"message", "partial", []string{"open", "balance", "clock", "banklog", "message", "close"}, true},
	} {
		t.Run(c.stage, func(t *testing.T) {
			f := &nativeBankFake{failAt: c.stage, cause: cause}
			r, err := nativeBankFakeService(f).Apply(context.Background(), nativeBankServiceInput())
			stage := c.stage
			if stage == "clock" || stage == "clock_range" {
				stage = "message_clock"
			}
			if err == nil || r.State != c.state || r.FailureStage != stage || r.RetryForbidden != c.attempted || !slices.Equal(f.events, c.events) {
				t.Fatalf("result=%+v events=%v err=%v", r, f.events, err)
			}
			if c.stage != "clock_range" && !errors.Is(err, cause) {
				t.Fatalf("lost original error: %v", err)
			}
			if errors.Is(err, ErrNativeMemberBankUnconfirmed) != c.attempted {
				t.Fatalf("wrong retry marker: %v", err)
			}
		})
	}
	for _, receipt := range []NativeMemberBankReceipt{{}, {Attempted: true}, {Attempted: true, Confirmed: true}} {
		f := &nativeBankFake{failAt: "balance", cause: cause, customReceipt: true, receipt: receipt}
		r, err := nativeBankFakeService(f).Apply(context.Background(), nativeBankServiceInput())
		want := "not_written"
		if receipt.Attempted {
			want = "unconfirmed"
		}
		if receipt.Confirmed {
			want = "partial"
		}
		if err == nil || r.State != want || r.RetryForbidden != receipt.Attempted {
			t.Fatalf("receipt %v result=%+v %v", receipt, r, err)
		}
	}
	for _, receipt := range []NativeMemberBankReceipt{{}, {Attempted: true}} {
		f := &nativeBankFake{failAt: "balance", customReceipt: true, receipt: receipt}
		r, err := nativeBankFakeService(f).Apply(context.Background(), nativeBankServiceInput())
		if err == nil || r.State == "complete" || len(f.events) != 3 {
			t.Fatalf("unproved receipt accepted: %+v %v", r, err)
		}
	}
}

func TestNativeMemberBankServiceClosePreservesWrites(t *testing.T) {
	closeErr := errors.New("controlled close error")
	for _, failed := range []bool{false, true} {
		f := &nativeBankFake{closeError: closeErr}
		if failed {
			f.failAt = "message"
			f.cause = errors.New("controlled message error")
		}
		r, err := nativeBankFakeService(f).Apply(context.Background(), nativeBankServiceInput())
		want, stage := "complete", "close"
		if failed {
			want, stage = "partial", "message"
		}
		if !errors.Is(err, closeErr) || r.State != want || r.FailureStage != stage || !r.RetryForbidden {
			t.Fatalf("result=%+v error=%v", r, err)
		}
		if failed && !errors.Is(err, f.cause) {
			t.Fatal("close hid statement failure")
		}
		for _, receipt := range r.Receipts[:2] {
			if !receipt.Confirmed {
				t.Fatal("close erased confirmed writes")
			}
		}
	}
}

func TestNativeMemberBankServiceInvalidReceipt(t *testing.T) {
	for _, receipt := range []NativeMemberBankReceipt{{}, {Confirmed: true}} {
		f := &nativeBankFake{failAt: "balance", customReceipt: true, receipt: receipt}
		r, err := nativeBankFakeService(f).Apply(context.Background(), nativeBankServiceInput())
		if !errors.Is(err, ErrNativeMemberBankDependencies) || errors.Is(err, ErrNativeMemberBankUnconfirmed) || r.State != "not_written" || r.RetryForbidden {
			t.Fatalf("non-attempted receipt claimed a partial/unknown write: %+v %v", r, err)
		}
	}
}
