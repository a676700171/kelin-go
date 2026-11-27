package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func nativeMessageTestInput() NativeMemberMessageSendInput {
	return NativeMemberMessageSendInput{Scope: NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, Title: legacy.Text{}, Content: legacy.TextFromString("hello"), Recipients: legacy.TextFromString("1002"), Nickname: legacy.TextFromString("sender"), Role: legacy.TextFromString("02"), ForwardID: legacy.Text{}, WaitText: legacy.TextFromString("0"), LimitText: legacy.TextFromString("0")}
}
func nativeMessageTestSteps(trace *[]string) NativeMemberMessageSendSteps {
	return NativeMemberMessageSendSteps{Clock: func() (time.Time, error) { return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()), nil }, Elapsed: func(context.Context) (int64, error) { return 100, nil }, CountToday: func(context.Context) (int64, error) { return 0, nil }, Locked: func(context.Context) (int64, error) { return -1, nil }, Exists: func(_ context.Context, id legacy.Text) (bool, error) {
		*trace = append(*trace, "exists:"+id.String())
		return true, nil
	}, Blacklisted: func(_ context.Context, id legacy.Text) (bool, error) {
		*trace = append(*trace, "blacklist:"+id.String())
		return false, nil
	}, Insert: func(_ context.Context, m *WAPMessageRecord, all bool) (NativeMemberMessageReceipt, error) {
		stage := "inbox"
		if m.IsNew == 2 {
			stage = "outbox"
		}
		if all {
			stage = "all"
		}
		*trace = append(*trace, stage)
		return NativeMemberMessageReceipt{Stage: stage, Attempted: true, Confirmed: true, ReadbackConfirmed: true, Rows: 1}, nil
	}, SetSessionContent: func(legacy.Text) error { *trace = append(*trace, "session"); return nil }, Visit: func(context.Context) error { *trace = append(*trace, "visit"); return nil }, Action7: func(context.Context) (NativeMemberMessageActionResult, error) {
		*trace = append(*trace, "action7")
		return NativeMemberMessageActionResult{}, nil
	}}
}
func TestNativeMessageLatestTwoCopiesSessionVisitActionOrder(t *testing.T) {
	var trace []string
	result, e := NativeMemberMessageSend(context.Background(), nativeMessageTestInput(), nativeMessageTestSteps(&trace))
	if e != nil || result.Code != "OK" || result.Sent != 1 || !result.SessionContentWritten || !result.RetryForbidden {
		t.Fatalf("result=%+v error=%v", result, e)
	}
	if !slices.Equal(trace, []string{"exists:1002", "blacklist:1002", "inbox", "outbox", "session", "visit", "action7"}) {
		t.Fatal(trace)
	}
}
func TestNativeMessageStickyRecipientFailureStillQueriesLaterTargets(t *testing.T) {
	in := nativeMessageTestInput()
	in.Recipients = legacy.TextFromString("1002.1003.1004")
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	steps.Exists = func(_ context.Context, id legacy.Text) (bool, error) {
		trace = append(trace, "exists:"+id.String())
		return id.String() != "1003", nil
	}
	result, e := NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || result.Sent != 1 || !slices.Contains(trace, "exists:1004") {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
	if len(result.Receipts) != 2 {
		t.Fatal(result.Receipts)
	}
}
func TestNativeMessageTrailingDotCountsTowardsMax1(t *testing.T) {
	in := nativeMessageTestInput()
	in.Recipients = legacy.TextFromString("1002.")
	in.LimitText = legacy.TextFromString("1")
	var trace []string
	result, e := NativeMemberMessageSend(context.Background(), in, nativeMessageTestSteps(&trace))
	if e != nil || result.Code != "MAX1" || len(trace) != 0 {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageDailyLimitIsStrictGreaterThan(t *testing.T) {
	in := nativeMessageTestInput()
	in.LimitText = legacy.TextFromString("1")
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	steps.CountToday = func(context.Context) (int64, error) { return 1, nil }
	result, e := NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || result.Code != "OK" {
		t.Fatalf("%+v %v", result, e)
	}
	steps.CountToday = func(context.Context) (int64, error) { return 2, nil }
	result, e = NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || result.Code != "MAX" {
		t.Fatalf("%+v %v", result, e)
	}
}
func TestNativeMessageNumericForwardBypassesSessionRepeat(t *testing.T) {
	in := nativeMessageTestInput()
	in.PreviousContent = slices.Clone(in.Content)
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	result, e := NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || result.Code != "REPEAT" || len(trace) != 0 {
		t.Fatalf("%+v %v", result, e)
	}
	in.ForwardID = legacy.TextFromString("01")
	result, e = NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || result.Code != "OK" {
		t.Fatalf("%+v %v", result, e)
	}
}
func TestNativeMessageTitleKeepsUTF16SubstringAndAmpersand(t *testing.T) {
	in := nativeMessageTestInput()
	in.Content = append(legacy.TextFromString("&123456789012345678"), uint16(0xd83d), uint16(0xde00))
	var trace []string
	result, e := NativeMemberMessageSend(context.Background(), in, nativeMessageTestSteps(&trace))
	want := append(in.Content[:20].Replace("&", "&amp;"), legacy.TextFromString("...")...)
	if e != nil || !slices.Equal(result.Title, want) {
		t.Fatalf("%v %v", result.Title, e)
	}
}
func TestNativeMessageAllDoesNotVisitOrRunAction7(t *testing.T) {
	in := nativeMessageTestInput()
	in.Recipients = legacy.TextFromString("all")
	in.Role = legacy.TextFromString("01")
	in.IsAdmin = true
	var trace []string
	result, e := NativeMemberMessageSend(context.Background(), in, nativeMessageTestSteps(&trace))
	if e != nil || result.Code != "OK" || !slices.Equal(trace, []string{"all", "session"}) {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageNoRecipientIsTruthfulOriginalNoop(t *testing.T) {
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	steps.Exists = func(context.Context, legacy.Text) (bool, error) { return false, nil }
	result, e := NativeMemberMessageSend(context.Background(), nativeMessageTestInput(), steps)
	if e != nil || result.Code != "OK" || !result.Noop || result.Sent != 0 || len(result.Receipts) != 0 || result.SessionContentWritten {
		t.Fatalf("%+v %v", result, e)
	}
}
func TestNativeMessageSecondInsertFailureForbidsReplay(t *testing.T) {
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	failure := errors.New("outbox failed")
	steps.Insert = func(_ context.Context, m *WAPMessageRecord, _ bool) (NativeMemberMessageReceipt, error) {
		r := NativeMemberMessageReceipt{Attempted: true, Confirmed: m.IsNew == 1, ReadbackConfirmed: m.IsNew == 1}
		if m.IsNew == 2 {
			return r, failure
		}
		return r, nil
	}
	result, e := NativeMemberMessageSend(context.Background(), nativeMessageTestInput(), steps)
	if !errors.Is(e, failure) || !result.RetryForbidden || len(result.Receipts) != 2 || result.SessionContentWritten {
		t.Fatalf("%+v %v", result, e)
	}
}
func TestNativeMessageTaskCompletedStopsRemainingRecipients(t *testing.T) {
	in := nativeMessageTestInput()
	in.Recipients = legacy.TextFromString("1002.1003")
	var trace []string
	steps := nativeMessageTestSteps(&trace)
	steps.Action7 = func(context.Context) (NativeMemberMessageActionResult, error) {
		return NativeMemberMessageActionResult{Completed: true, Message: "done"}, nil
	}
	result, e := NativeMemberMessageSend(context.Background(), in, steps)
	if e != nil || !result.TaskCompleted || result.Sent != 1 || slices.Contains(trace, "exists:1003") {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func nativeMessageActionTestInput() NativeMemberMessageActionInput {
	parts := make([]string, 39)
	parts[36], parts[37], parts[38] = "1", "01", "2"
	return NativeMemberMessageActionInput{Scope: NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, ActionTime: time.Date(2026, 11, 17, 8, 0, 0, 0, legacy.Shanghai()), ActionState: "0", Version: strings.Join(parts, "|"), MoneyName: "coin"}
}
func nativeMessageActionTestSteps(trace *[]string) NativeMemberMessageActionSteps {
	confirmed := NativeMemberMessageReceipt{Attempted: true, Confirmed: true, ReadbackConfirmed: true}
	return NativeMemberMessageActionSteps{Clock: func() (time.Time, error) { return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()), nil }, Progress: func(context.Context) (NativeMemberMessageReceipt, error) {
		*trace = append(*trace, "progress")
		return confirmed, nil
	}, Count: func(context.Context) (int64, error) { *trace = append(*trace, "count"); return 1, nil }, Reward: func(_ context.Context, m, x int64) (NativeMemberMessageReceipt, error) {
		*trace = append(*trace, "reward")
		if m != 1 || x != 2 {
			return NativeMemberMessageReceipt{}, ErrNativeMemberMessage
		}
		return confirmed, nil
	}, BankLog: func(_ context.Context, _ int64, amount, remark string) (NativeMemberMessageReceipt, error) {
		*trace = append(*trace, "bank:"+amount)
		if !strings.Contains(remark, "2026/11/17") {
			return NativeMemberMessageReceipt{}, ErrNativeMemberMessage
		}
		return confirmed, nil
	}}
}
func TestNativeMessageActionKeepsRawRewardMoneyAndOrder(t *testing.T) {
	var trace []string
	result, e := NativeMemberMessageAction7(context.Background(), nativeMessageActionTestInput(), nativeMessageActionTestSteps(&trace))
	if e != nil || !result.Completed || !strings.Contains(result.Message, "coin:01") || !slices.Equal(trace, []string{"progress", "count", "reward", "bank:01"}) {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageActionNonzeroStateStillProgresses(t *testing.T) {
	in := nativeMessageActionTestInput()
	in.ActionState = "1"
	var trace []string
	result, e := NativeMemberMessageAction7(context.Background(), in, nativeMessageActionTestSteps(&trace))
	if e != nil || result.Completed || !slices.Equal(trace, []string{"progress"}) {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageActionTextualCountIsNotCanonicalized(t *testing.T) {
	in := nativeMessageActionTestInput()
	parts := strings.Split(in.Version, "|")
	parts[36] = "01"
	in.Version = strings.Join(parts, "|")
	var trace []string
	result, e := NativeMemberMessageAction7(context.Background(), in, nativeMessageActionTestSteps(&trace))
	if e != nil || result.Completed || !slices.Equal(trace, []string{"progress", "count"}) {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageActionOtherDateDoesNothing(t *testing.T) {
	in := nativeMessageActionTestInput()
	in.ActionTime = in.ActionTime.AddDate(0, 0, -1)
	var trace []string
	result, e := NativeMemberMessageAction7(context.Background(), in, nativeMessageActionTestSteps(&trace))
	if e != nil || result.Completed || len(trace) != 0 {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
func TestNativeMessageLatestIsNumericRejectsMinusZeroAndSwallowsParseErrors(t *testing.T) {
	for _, value := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("-0"), legacy.TextFromString(" -1 "), legacy.TextFromString("1.0"), legacy.TextFromString("9223372036854775808"), legacy.TextFromString("x")} {
		ok, e := NativeMemberMessageIsNumeric(value)
		if e != nil || ok {
			t.Fatalf("%v %v %v", value, ok, e)
		}
	}
	for _, value := range []string{"0", "01", "+1", " 1 "} {
		ok, e := NativeMemberMessageIsNumeric(legacy.TextFromString(value))
		if e != nil || !ok {
			t.Fatalf("%q %v %v", value, ok, e)
		}
	}
}
func TestNativeMessageMinusForwardDoesNotBypassSessionRepeat(t *testing.T) {
	in := nativeMessageTestInput()
	in.ForwardID = legacy.TextFromString("-1")
	in.PreviousContent = slices.Clone(in.Content)
	var trace []string
	result, e := NativeMemberMessageSend(context.Background(), in, nativeMessageTestSteps(&trace))
	if e != nil || result.Code != "REPEAT" || len(trace) != 0 {
		t.Fatalf("%+v %v %v", result, e, trace)
	}
}
