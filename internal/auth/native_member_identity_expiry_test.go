package auth

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeExpiryIdentityStore struct{ record NativeMemberIdentityRecord }

func (s nativeExpiryIdentityStore) LoadNativeMemberIdentity(_ context.Context, site, user int64) (*NativeMemberIdentityRecord, error) {
	if site != s.record.SiteID || user != s.record.UserID {
		return nil, nil
	}
	r := cloneNativeMemberIdentityRecord(s.record)
	return &r, nil
}

func nativeExpiryMember(t *testing.T, site, user int64) *NativeMemberIdentity {
	t.Helper()
	digest := "0123456789ABCDEF"
	token, err := legacy.EncodeSIDPayload(fmt.Sprintf("%d_8_%d_0_%s", site, user, digest))
	if err != nil {
		t.Fatal(err)
	}
	verified, err := (NativeMemberIdentityService{Store: nativeExpiryIdentityStore{NativeMemberIdentityRecord{
		SiteID: site, UserID: user, Password: legacy.TextFromString("owned-password"),
		ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString(digest),
	}}}).Verify(context.Background(), site, legacy.TextFromString(token))
	if err != nil || verified.Outcome != NativeMemberIdentityConfirmed || verified.Member == nil {
		t.Fatalf("test-only actual SID verifier fixture failed: %v", err)
	}
	return verified.Member
}

func nativeExpiryCivil(t *testing.T) legacy.CLRDateTimeValue {
	t.Helper()
	now, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	return now
}

func nativeExpiryInput(member *NativeMemberIdentity, end *legacy.CLRDateTimeValue) NativeMemberIdentityExpiryInput {
	r := member.Record()
	return NativeMemberIdentityExpiryInput{Member: member, Expected: NativeMemberIdentityExpirySnapshot{SiteID: r.SiteID, UserID: r.UserID, SessionTimeout: 9, EndTime: end}}
}

type nativeExpiryBank struct {
	calls  int
	result *NativeMemberBankResult
	err    error
}

func (b *nativeExpiryBank) Apply(_ context.Context, input NativeMemberBankInput) (NativeMemberBankResult, error) {
	b.calls++
	if b.result != nil {
		return cloneNativeMemberIdentityExpiryBankResult(*b.result), b.err
	}
	plan, err := PlanNativeMemberBankInterest(input)
	if err != nil {
		return NativeMemberBankResult{}, err
	}
	result := NativeMemberBankResult{Plan: plan, State: "skipped"}
	if input.Days >= 30 {
		result.State = "complete"
		result.Receipts = []NativeMemberBankReceipt{{Stage: "balance", Attempted: true, Confirmed: true, Affected: 1}}
		if input.BankMoney != 0 {
			result.Receipts = append(result.Receipts,
				NativeMemberBankReceipt{Stage: "banklog", Attempted: true, Confirmed: true, Affected: 1, InsertID: 1, LeftMoney: "345", LeftMoneyValid: true},
				NativeMemberBankReceipt{Stage: "message", Attempted: true, Confirmed: true, Affected: 1, InsertID: 7})
		}
	}
	return result, b.err
}

func nativeExpiryBankInput(member *NativeMemberIdentity, days int64) NativeMemberBankInput {
	r := member.Record()
	return NativeMemberBankInput{SiteID: r.SiteID, UserID: r.UserID, BankMoney: 1000, Days: days,
		LevelRegular: legacy.TextFromString("0|0|0|0|0|0|0|7"), SiteNickname: legacy.TextFromString("owned-site"), IP: legacy.TextFromString("127.0.0.1")}
}

func nativeExpiryAuthorization(t *testing.T, member *NativeMemberIdentity, days int64) *NativeMemberIdentityExpiryAuthorization {
	t.Helper()
	bank := &nativeExpiryBank{}
	result, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, bank, nativeExpiryBankInput(member, days))
	if err != nil || token == nil || bank.calls != 1 || result.State != "complete" && result.State != "skipped" {
		t.Fatalf("bank completion fixture failed: %v", err)
	}
	return token
}

type nativeExpiryOperation struct {
	before, after         NativeMemberIdentityExpirySnapshot
	receipt               NativeMemberIdentityExpiryReceipt
	events                []string
	failAt                string
	failure, closeFailure error
	cancelAt              string
	cancel                context.CancelFunc
}

func (o *nativeExpiryOperation) ReadBefore(context.Context) (NativeMemberIdentityExpirySnapshot, error) {
	o.events = append(o.events, NativeMemberIdentityExpiryReadBefore)
	if o.cancelAt == NativeMemberIdentityExpiryReadBefore {
		o.cancel()
	}
	if o.failAt == NativeMemberIdentityExpiryReadBefore {
		return o.before, o.failure
	}
	return o.before, nil
}

func (o *nativeExpiryOperation) ClearIdentity(context.Context) (NativeMemberIdentityExpiryReceipt, error) {
	o.events = append(o.events, NativeMemberIdentityExpiryClear)
	if o.cancelAt == NativeMemberIdentityExpiryClear {
		o.cancel()
	}
	if o.failAt == NativeMemberIdentityExpiryClear {
		return o.receipt, o.failure
	}
	return o.receipt, nil
}

func (o *nativeExpiryOperation) ReadAfter(context.Context) (NativeMemberIdentityExpirySnapshot, error) {
	o.events = append(o.events, NativeMemberIdentityExpiryReadAfter)
	if o.failAt == NativeMemberIdentityExpiryReadAfter {
		return o.after, o.failure
	}
	return o.after, nil
}

func (o *nativeExpiryOperation) Close() error {
	o.events = append(o.events, NativeMemberIdentityExpiryClose)
	return o.closeFailure
}

type nativeExpiryStore struct {
	op         NativeMemberIdentityExpiryOperation
	opens      int
	plan       NativeMemberIdentityExpiryPlan
	err        error
	mutatePlan bool
}

func (s *nativeExpiryStore) OpenIdentityExpiry(_ context.Context, plan NativeMemberIdentityExpiryPlan) (NativeMemberIdentityExpiryOperation, error) {
	s.opens++
	s.plan = cloneNativeMemberIdentityExpiryPlan(plan)
	if s.mutatePlan {
		plan.Input.Expected.EndTime.Ticks++
		plan.DisplayText[0] = '!'
	}
	return s.op, s.err
}

func nativeExpiryStorage(input NativeMemberIdentityExpiryInput) (*nativeExpiryStore, *nativeExpiryOperation) {
	op := &nativeExpiryOperation{before: cloneNativeMemberIdentityExpirySnapshot(input.Expected),
		after:   NativeMemberIdentityExpirySnapshot{SiteID: input.Expected.SiteID, UserID: input.Expected.UserID},
		receipt: NativeMemberIdentityExpiryReceipt{Stage: NativeMemberIdentityExpiryClear, Write: true, Attempted: true, Confirmed: true, Affected: 1},
		failure: errors.New("controlled owned-store error")}
	return &nativeExpiryStore{op: op}, op
}

func TestNativeMemberIdentityExpiryPlanLatestRoundedDaysAndShortcuts(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	const day = int64(864000000000)
	for name, c := range map[string]struct {
		delta, days int64
		clear       bool
	}{
		"future_small_rounds_zero": {day / 4, 0, true}, "half_before": {day/2 - 1, 0, true},
		"half_exact": {day / 2, 1, false}, "half_after": {day/2 + 1, 1, false},
		"expired_small_zero": {-day / 4, 0, true}, "expired_half": {-day / 2, -1, true},
		"expired_negative": {-day, -1, true}, "future_one": {day, 1, false}, "two_half": {day*2 + day/2, 3, false},
	} {
		t.Run(name, func(t *testing.T) {
			end := legacy.CLRDateTimeValue{Ticks: now.Ticks + c.delta, Kind: 0}
			plan, err := PlanNativeMemberIdentityExpiry(nativeExpiryInput(member, &end), &now)
			if err != nil || plan.Unlimited || !plan.DaysEvaluated || plan.RoundedDays != c.days || plan.RequiresClear != c.clear {
				t.Fatalf("latest expiry civil/f0 plan mismatch: %+v %v", plan, err)
			}
			label := " \u8fd8\u6709:"
			if c.clear {
				label = " \u5df2\u8fc7:"
			}
			if !strings.HasSuffix(plan.DisplayText.String(), fmt.Sprintf("%s%d\u5929", label, c.days)) {
				t.Fatal("signed original day text changed")
			}
		})
	}
	for name, input := range map[string]NativeMemberIdentityExpiryInput{
		"NULL": nativeExpiryInput(member, nil), "MinValue": nativeExpiryInput(member, &legacy.CLRDateTimeValue{}),
		"owner": nativeExpiryInput(nativeExpiryMember(t, 1000, 1000), &now),
	} {
		t.Run(name, func(t *testing.T) {
			plan, err := PlanNativeMemberIdentityExpiry(input, nil)
			if err != nil || !plan.Unlimited || plan.RequiresClear || plan.DaysEvaluated || plan.DisplayText.String() != "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650" {
				t.Fatalf("unlimited shortcut sampled or changed time: %v", err)
			}
		})
	}
}

func TestNativeMemberIdentityExpiryPreflightHasNoEffects(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	input := nativeExpiryInput(member, &now)
	store, op := nativeExpiryStorage(input)
	clockCalls := 0
	service := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { clockCalls++; return now, nil }}
	if err := service.Preflight(input); err != nil || clockCalls != 0 || store.opens != 0 || len(op.events) != 0 {
		t.Fatal("preflight sampled clock or touched storage", err)
	}
	var typedNil *nativeExpiryStore
	for _, s := range []NativeMemberIdentityExpiryService{{}, {Store: typedNil, Now: service.Now}, {Store: store}} {
		if err := s.Preflight(input); !errors.Is(err, ErrNativeMemberIdentityExpiryDependencies) {
			t.Fatal("missing/typed nil dependency accepted")
		}
	}
	for _, shortcut := range []NativeMemberIdentityExpiryInput{nativeExpiryInput(member, nil), nativeExpiryInput(member, &legacy.CLRDateTimeValue{}), nativeExpiryInput(nativeExpiryMember(t, 1000, 1000), &now)} {
		if err := (NativeMemberIdentityExpiryService{Store: store}).Preflight(shortcut); err != nil {
			t.Fatal("unlimited now-free preflight failed", err)
		}
	}
	bad := input
	bad.Expected.UserID++
	if err := service.Preflight(bad); err == nil {
		t.Fatal("cross-member expected input accepted")
	}
	if clockCalls != 0 || store.opens != 0 {
		t.Fatal("bad preflight had effects")
	}
	token := nativeExpiryAuthorization(t, member, 1)
	if err := service.Preflight(input); err != nil {
		t.Fatal(err)
	}
	result, err := service.Apply(context.Background(), token, input)
	if err != nil || result.State != "complete" || !result.AuthorizationConsumed {
		t.Fatal("preflight consumed bank token", err)
	}
}

func TestNativeMemberIdentityExpiryBankBarrierRejectsIncompleteEvidence(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	input := nativeExpiryBankInput(member, 61)
	valid, _ := (&nativeExpiryBank{}).Apply(context.Background(), input)
	for name, mutate := range map[string]func(*NativeMemberBankResult){
		"partial": func(r *NativeMemberBankResult) { r.State = "partial" }, "failure": func(r *NativeMemberBankResult) { r.FailureStage = "close" },
		"retry": func(r *NativeMemberBankResult) { r.RetryForbidden = true }, "wrong_plan": func(r *NativeMemberBankResult) { r.Plan.Balance++ },
		"missing_stage": func(r *NativeMemberBankResult) { r.Receipts = r.Receipts[:2] }, "unconfirmed": func(r *NativeMemberBankResult) { r.Receipts[1].Confirmed = false },
		"wrong_stage": func(r *NativeMemberBankResult) { r.Receipts[1].Stage = "message" }, "wrong_affected": func(r *NativeMemberBankResult) { r.Receipts[1].Affected = 0 },
		"wrong_insert": func(r *NativeMemberBankResult) { r.Receipts[1].InsertID = 0 }, "cash_readback_missing": func(r *NativeMemberBankResult) { r.Receipts[1].LeftMoneyValid = false },
	} {
		t.Run(name, func(t *testing.T) {
			result := cloneNativeMemberIdentityExpiryBankResult(valid)
			mutate(&result)
			bank := &nativeExpiryBank{result: &result}
			_, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, bank, input)
			if token != nil || !errors.Is(err, ErrNativeMemberIdentityExpiryAuthorization) || bank.calls != 1 {
				t.Fatal("incomplete bank result authorized expiry", err)
			}
		})
	}
	bank := &nativeExpiryBank{result: &valid, err: errors.New("completed bank close failed")}
	got, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, bank, input)
	if token != nil || !errors.Is(err, bank.err) || got.State != "complete" || len(got.Receipts) != 3 {
		t.Fatal("bank failure/committed evidence lost or authorized")
	}
	wrong := input
	wrong.UserID++
	bank = &nativeExpiryBank{}
	if _, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, bank, wrong); token != nil || err == nil || bank.calls != 0 {
		t.Fatal("foreign bank input executed")
	}
	var typedNil *nativeExpiryBank
	if _, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, typedNil, input); token != nil || !errors.Is(err, ErrNativeMemberIdentityExpiryDependencies) {
		t.Fatal("typed nil bank called")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, token, err := CompleteNativeMemberIdentityExpiryBank(ctx, member, bank, input); token != nil || !errors.Is(err, context.Canceled) || bank.calls != 0 {
		t.Fatal("canceled bank executed")
	}
}

func TestNativeMemberIdentityExpiryApplyOrderedReadbackAndSingleUse(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	end := legacy.CLRDateTimeValue{Ticks: now.Ticks - 864000000000}
	input := nativeExpiryInput(member, &end)
	store, op := nativeExpiryStorage(input)
	store.mutatePlan = true
	clockCalls := 0
	service := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { clockCalls++; return now, nil }}
	token := nativeExpiryAuthorization(t, member, 61)
	alias := *token
	result, err := service.Apply(context.Background(), token, input)
	if err != nil || result.State != "complete" || !result.BankCompleted || !result.BankWritten || !result.AuthorizationConsumed || !result.RetryForbidden || store.opens != 1 || clockCalls != 1 {
		t.Fatalf("ordered expiry failed: %+v %v", result, err)
	}
	if !slices.Equal(op.events, []string{"read_before", "clear_identity", "read_after", "close"}) || len(result.Receipts) != 4 {
		t.Fatal("read/clear/readback/close order changed")
	}
	if result.Plan.Input.Expected.EndTime.Ticks != end.Ticks || result.Plan.DisplayText[0] == '!' || end.Ticks != now.Ticks-864000000000 {
		t.Fatal("provider mutated plan/input buffers")
	}
	for _, r := range result.Receipts {
		if !r.Attempted || !r.Confirmed {
			t.Fatal("complete has unconfirmed stage")
		}
	}
	if result.Receipts[2].Snapshot.SessionTimeout != 0 || result.Receipts[2].Snapshot.EndTime != nil {
		t.Fatal("actual target readback missing")
	}
	if _, err := service.Apply(context.Background(), &alias, input); !errors.Is(err, ErrNativeMemberIdentityExpiryAuthorization) || store.opens != 1 || clockCalls != 1 {
		t.Fatal("copied outer token reused operation")
	}
	op.before.EndTime.Ticks++
	if result.Receipts[0].Snapshot.EndTime.Ticks != end.Ticks {
		t.Fatal("readback snapshot was not frozen")
	}
}

func TestNativeMemberIdentityExpiryApplyFutureAndUnlimitedSkip(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	future := legacy.CLRDateTimeValue{Ticks: now.Ticks + 864000000000}
	for name, input := range map[string]NativeMemberIdentityExpiryInput{"future": nativeExpiryInput(member, &future), "null": nativeExpiryInput(member, nil), "min": nativeExpiryInput(member, &legacy.CLRDateTimeValue{}), "owner": nativeExpiryInput(nativeExpiryMember(t, 1000, 1000), &now)} {
		t.Run(name, func(t *testing.T) {
			store, op := nativeExpiryStorage(input)
			clocks := 0
			s := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { clocks++; return now, nil }}
			result, err := s.Apply(context.Background(), nativeExpiryAuthorization(t, input.Member, 1), input)
			if err != nil || result.State != "skipped" || !result.BankCompleted || result.BankWritten || store.opens != 0 || len(op.events) != 0 || len(result.Receipts) != 0 || result.RetryForbidden {
				t.Fatalf("true no-write skip failed: %+v %v", result, err)
			}
			if (name == "future" && clocks != 1) || (name != "future" && clocks != 0) {
				t.Fatal("future or unlimited clock order changed")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryApplyFailuresPreserveStageAndBank(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	end := now
	input := nativeExpiryInput(member, &end)
	for name, c := range map[string]struct {
		configure    func(*nativeExpiryStore, *nativeExpiryOperation)
		stage, state string
		retry        bool
	}{
		"open":                     {func(s *nativeExpiryStore, o *nativeExpiryOperation) { s.err = o.failure; s.op = nil }, "open", "not_written", false},
		"open_with_lease":          {func(s *nativeExpiryStore, o *nativeExpiryOperation) { s.err = o.failure }, "open", "not_written", false},
		"read_before":              {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.failAt = "read_before" }, "read_before", "not_written", false},
		"changed_session":          {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.before.SessionTimeout++ }, "read_before", "not_written", false},
		"changed_end":              {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.before.EndTime.Ticks++ }, "read_before", "not_written", false},
		"unconfirmed_write":        {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.receipt.Confirmed = false }, "clear_identity", "unconfirmed", true},
		"wrong_affected":           {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.receipt.Affected = 0 }, "clear_identity", "unconfirmed", true},
		"wrong_write_kind":         {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.receipt.Write = false }, "clear_identity", "unconfirmed", true},
		"wrong_stage":              {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.receipt.Stage = "wrong" }, "clear_identity", "unconfirmed", true},
		"confirmed_write_error":    {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.failAt = "clear_identity" }, "clear_identity", "partial", true},
		"read_after":               {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.failAt = "read_after" }, "read_after", "partial", true},
		"read_after_not_cleared":   {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.after.SessionTimeout = 9 }, "read_after", "partial", true},
		"read_after_time_not_NULL": {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.after.EndTime = &legacy.CLRDateTimeValue{} }, "read_after", "partial", true},
		"close_after_complete":     {func(_ *nativeExpiryStore, o *nativeExpiryOperation) { o.closeFailure = errors.New("close error") }, "close", "complete", true},
		"read_and_close_fail": {func(_ *nativeExpiryStore, o *nativeExpiryOperation) {
			o.failAt = "read_before"
			o.closeFailure = errors.New("close error")
		}, "read_before", "not_written", false},
	} {
		t.Run(name, func(t *testing.T) {
			store, op := nativeExpiryStorage(input)
			c.configure(store, op)
			s := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { return now, nil }}
			result, err := s.Apply(context.Background(), nativeExpiryAuthorization(t, member, 61), input)
			if err == nil || result.FailureStage != c.stage || result.State != c.state || result.RetryForbidden != c.retry || !result.BankCompleted || !result.BankWritten {
				t.Fatalf("failure evidence changed: %+v %v", result, err)
			}
			if store.op != nil && op.events[len(op.events)-1] != "close" {
				t.Fatal("owned operation not closed")
			}
			if c.stage == "read_before" && slices.Contains(op.events, "clear_identity") {
				t.Fatal("guard failure reached write")
			}
			if c.stage == "clear_identity" && slices.Contains(op.events, "read_after") {
				t.Fatal("failed update reached fake complete readback")
			}
			if name == "read_and_close_fail" && (!errors.Is(err, op.failure) || !errors.Is(err, op.closeFailure)) {
				t.Fatal("joined failures lost")
			}
		})
	}
}

func TestNativeMemberIdentityExpiryMissingAuthorizationAndCancellation(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	input := nativeExpiryInput(member, &now)
	store, op := nativeExpiryStorage(input)
	clocks := 0
	s := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { clocks++; return now, nil }}
	for _, token := range []*NativeMemberIdentityExpiryAuthorization{nil, {}} {
		if _, err := s.Apply(context.Background(), token, input); !errors.Is(err, ErrNativeMemberIdentityExpiryAuthorization) {
			t.Fatal("absent bank proof accepted")
		}
	}
	foreign := nativeExpiryAuthorization(t, nativeExpiryMember(t, 1000, 1004), 1)
	if _, err := s.Apply(context.Background(), foreign, input); !errors.Is(err, ErrNativeMemberIdentityExpiryAuthorization) {
		t.Fatal("foreign member token accepted")
	}
	if clocks != 0 || store.opens != 0 || len(op.events) != 0 {
		t.Fatal("unauthorized expiry had effects")
	}
	for _, stage := range []string{"read_before", "clear_identity"} {
		t.Run(stage, func(t *testing.T) {
			store, op := nativeExpiryStorage(input)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			op.cancelAt, op.cancel = stage, cancel
			result, err := (NativeMemberIdentityExpiryService{Store: store, Now: s.Now}).Apply(ctx, nativeExpiryAuthorization(t, member, 61), input)
			want := "not_written"
			retry := false
			if stage == "clear_identity" {
				want = "partial"
				retry = true
			}
			if !errors.Is(err, context.Canceled) || result.State != want || result.RetryForbidden != retry || !result.BankWritten {
				t.Fatalf("canceled stage lost real bank/expiry state: %+v %v", result, err)
			}
			if op.events[len(op.events)-1] != "close" {
				t.Fatal("cancellation leaked lease")
			}
		})
	}
	token := nativeExpiryAuthorization(t, member, 61)
	result, err := (NativeMemberIdentityExpiryService{}).Apply(context.Background(), token, input)
	if err == nil || !result.BankWritten || result.AuthorizationConsumed {
		t.Fatal("failed dependency preflight hid committed bank or consumed token")
	}
}

func TestNativeMemberIdentityExpiryAuthorizationConcurrentOneUse(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	input := nativeExpiryInput(member, &now)
	store, _ := nativeExpiryStorage(input)
	s := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { return now, nil }}
	token := nativeExpiryAuthorization(t, member, 1)
	alias := *token
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, a := range []*NativeMemberIdentityExpiryAuthorization{token, &alias} {
		wg.Add(1)
		go func(a *NativeMemberIdentityExpiryAuthorization) {
			defer wg.Done()
			_, err := s.Apply(context.Background(), a, input)
			results <- err
		}(a)
	}
	wg.Wait()
	close(results)
	success, rejected := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrNativeMemberIdentityExpiryAuthorization) {
			rejected++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || rejected != 1 || store.opens != 1 {
		t.Fatal("authorization was copied/reused concurrently")
	}
}

type nativeExpiryRealBankStore struct{ events *[]string }

func (s nativeExpiryRealBankStore) OpenBankInterest(context.Context, NativeMemberBankPlan) (NativeMemberBankOperation, error) {
	return &nativeExpiryRealBankOperation{events: s.events}, nil
}

type nativeExpiryRealBankOperation struct{ events *[]string }

func (o *nativeExpiryRealBankOperation) UpdateBalance(context.Context) (NativeMemberBankReceipt, error) {
	*o.events = append(*o.events, "bank_balance")
	return NativeMemberBankReceipt{Attempted: true, Confirmed: true, Affected: 1}, nil
}

func (o *nativeExpiryRealBankOperation) InsertInterestLog(context.Context) (NativeMemberBankReceipt, error) {
	*o.events = append(*o.events, "bank_log")
	return NativeMemberBankReceipt{Attempted: true, Confirmed: true, Affected: 1, InsertID: 1, LeftMoney: "345", LeftMoneyValid: true}, nil
}

func (o *nativeExpiryRealBankOperation) InsertInterestMessage(context.Context, legacy.Text, legacy.Text) (NativeMemberBankReceipt, error) {
	*o.events = append(*o.events, "bank_message")
	return NativeMemberBankReceipt{Attempted: true, Confirmed: true, Affected: 1, InsertID: 7}, nil
}

func (o *nativeExpiryRealBankOperation) Close() error {
	*o.events = append(*o.events, "bank_close")
	return nil
}

func TestNativeMemberIdentityExpiryBarrierCallsRealBankServiceBeforeClock(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	input := nativeExpiryInput(member, &now)
	var events []string
	bank := NativeMemberBankInterestService{Store: nativeExpiryRealBankStore{events: &events}, Now: func() (time.Time, error) {
		events = append(events, "bank_clock")
		return time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai()), nil
	}}
	store, _ := nativeExpiryStorage(input)
	service := NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) {
		events = append(events, "expiry_clock")
		return now, nil
	}}
	if err := service.Preflight(input); err != nil || len(events) != 0 || store.opens != 0 {
		t.Fatal("read-only preflight executed either service", err)
	}
	bankResult, token, err := CompleteNativeMemberIdentityExpiryBank(context.Background(), member, bank, nativeExpiryBankInput(member, 61))
	if err != nil || token == nil || bankResult.Plan.Balance != 1140 || bankResult.State != "complete" {
		t.Fatal("actual native bank service did not close before authorization", err)
	}
	result, err := service.Apply(context.Background(), token, input)
	if err != nil || result.State != "complete" || !result.BankWritten || !slices.Equal(events, []string{"bank_balance", "bank_clock", "bank_log", "bank_message", "bank_close", "expiry_clock"}) {
		t.Fatalf("bank-before-expiry clock/order changed: %v %v", events, err)
	}
	// Both stores here are explicitly controlled test fixtures, not real SQL.
}

func TestNativeMemberIdentityExpiryInvalidDateClockAndTypedNilOperation(t *testing.T) {
	member := nativeExpiryMember(t, 1000, 1003)
	now := nativeExpiryCivil(t)
	input := nativeExpiryInput(member, &now)
	store, _ := nativeExpiryStorage(input)
	for _, end := range []legacy.CLRDateTimeValue{{Ticks: -1}, {Ticks: legacy.CLRDateTimeMaxTicks + 1}, {Ticks: now.Ticks, Kind: 3}} {
		bad := nativeExpiryInput(member, &end)
		if _, err := PlanNativeMemberIdentityExpiry(bad, &now); err == nil {
			t.Fatal("invalid typed expiry date accepted")
		}
	}
	if _, err := PlanNativeMemberIdentityExpiry(input, nil); !errors.Is(err, ErrNativeMemberIdentityExpiryDependencies) {
		t.Fatal("finite plan fabricated a clock")
	}
	clockError := errors.New("actual clock unavailable")
	result, err := (NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) {
		return legacy.CLRDateTimeValue{}, clockError
	}}).Apply(context.Background(), nativeExpiryAuthorization(t, member, 61), input)
	if !errors.Is(err, clockError) || result.FailureStage != "clock" || !result.BankWritten || store.opens != 0 || !result.AuthorizationConsumed {
		t.Fatal("failed post-bank clock wrote expiry or hid bank effects")
	}
	var nilOperation *nativeExpiryOperation
	store.op = nilOperation
	result, err = (NativeMemberIdentityExpiryService{Store: store, Now: func() (legacy.CLRDateTimeValue, error) { return now, nil }}).Apply(context.Background(), nativeExpiryAuthorization(t, member, 1), input)
	if !errors.Is(err, ErrNativeMemberIdentityExpiryDependencies) || result.State != "not_written" || result.FailureStage != "open" || len(result.Receipts) != 0 {
		t.Fatal("typed nil operation executed or returned complete")
	}
}
