package auth

import (
	"context"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

type NativeMemberMessageActionInput struct {
	Scope                           NativeMemberMessageScope
	ActionTime                      time.Time
	ActionState, Version, MoneyName string
}
type NativeMemberMessageActionSteps struct {
	Clock    func() (time.Time, error)
	Progress func(context.Context) (NativeMemberMessageReceipt, error)
	Count    func(context.Context) (int64, error)
	Reward   func(context.Context, int64, int64) (NativeMemberMessageReceipt, error)
	BankLog  func(context.Context, int64, string, string) (NativeMemberMessageReceipt, error)
}

func NativeMemberMessagePart(value string, slot int) string {
	parts := strings.Split(value, "|")
	if slot < 0 || slot >= len(parts) {
		return ""
	}
	return parts[slot]
}

// Latest WapTool.IsNumeric is not the signed variant: even "-0" is rejected
// before long.Parse. Its catch turns overflow/malformed numeric text false.
func NativeMemberMessageIsNumeric(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trim := value.Trim()
	if len(trim) > 0 && trim[0] == '-' {
		return false, nil
	}
	_, e := legacy.ParseCLRInt64ZhCN(value)
	return e == nil, nil
}
func NativeMemberMessageNumeric(value string) (string, error) {
	ok, e := NativeMemberMessageIsNumeric(legacy.TextFromString(value))
	if e != nil {
		return "", e
	}
	if !ok {
		return "0", nil
	}
	return value, nil
}

func NativeMemberMessageAction7(ctx context.Context, in NativeMemberMessageActionInput, p NativeMemberMessageActionSteps) (out NativeMemberMessageActionResult, err error) {
	if ctx == nil || in.Scope.SiteID <= 0 || in.Scope.UserID <= 0 || p.Clock == nil {
		return out, ErrNativeMemberMessage
	}
	now, err := p.Clock()
	if err != nil {
		return out, err
	}
	if in.ActionTime.In(legacy.Shanghai()).Format("2006-01-02") != now.In(legacy.Shanghai()).Format("2006-01-02") {
		return out, nil
	}
	record := func(receipt NativeMemberMessageReceipt, cause error) error {
		out.Receipts = append(out.Receipts, receipt)
		if cause != nil {
			return cause
		}
		if !receipt.Confirmed || !receipt.ReadbackConfirmed {
			return ErrNativeMemberMessage
		}
		return nil
	}
	if p.Progress == nil {
		return out, ErrNativeMemberMessage
	}
	receipt, e := p.Progress(ctx)
	if e := record(receipt, e); e != nil {
		return out, e
	}
	if in.ActionState != "0" {
		return out, nil
	}
	if p.Count == nil {
		return out, ErrNativeMemberMessage
	}
	count, e := p.Count(ctx)
	if e != nil {
		return out, e
	}
	values := make([]string, 3)
	for i, slot := range []int{36, 37, 38} {
		values[i], e = NativeMemberMessageNumeric(NativeMemberMessagePart(in.Version, slot))
		if e != nil {
			return out, e
		}
	}
	if values[0] == "0" || values[0] != strconv.FormatInt(count, 10) {
		return out, nil
	}
	money, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(values[1]))
	if e != nil {
		return out, e
	}
	experience, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(values[2]))
	if e != nil {
		return out, e
	}
	// The bound native banklog has varchar(20). Preserve the actual raw numeric
	// text; an unsupported wider text must fail before the independent reward.
	if len(legacy.TextFromString(values[1])) > 20 {
		return out, ErrNativeMemberMessage
	}
	if p.Reward == nil || p.BankLog == nil {
		return out, ErrNativeMemberMessage
	}
	receipt, e = p.Reward(ctx, money, experience)
	if e := record(receipt, e); e != nil {
		return out, e
	}
	now, e = p.Clock()
	if e != nil {
		return out, e
	}
	civil, e := legacy.CLRBusinessDateTime(now, 0)
	if e != nil {
		return out, e
	}
	text, e := legacy.FormatCLRVisitGeneralDateZhCN(civil)
	if e != nil {
		return out, e
	}
	receipt, e = p.BankLog(ctx, money, values[1], "\u5b8c\u6210\u65f6\u95f4["+text.String()+"]")
	if e := record(receipt, e); e != nil {
		return out, e
	}
	out.Completed = true
	out.Message = "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + values[0] + "\u4e2a\u4efb\u52a1\uff0c\u9001" + in.MoneyName + ":" + values[1] + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + values[2] + "\u4e2a\u3002"
	return out, nil
}
