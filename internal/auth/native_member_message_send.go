package auth

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberMessage = errors.New("native latest member message dependency or proof unavailable")

type NativeMemberMessageScope struct{ SiteID, UserID, ClassID int64 }
type NativeMemberMessageReceipt struct {
	Stage                                         string
	Attempted, Confirmed, ReadbackConfirmed, Noop bool
	Rows, Identity                                int64
}
type NativeMemberMessageSendInput struct {
	Scope                                                 NativeMemberMessageScope
	Title, Content, Recipients, Nickname, Role, ForwardID legacy.Text
	PreviousContent                                       legacy.Text
	IsAdmin, ClassAdmin                                   bool
	WaitText, LimitText                                   legacy.Text
}
type NativeMemberMessageActionResult struct {
	Completed bool
	Message   string
	Receipts  []NativeMemberMessageReceipt
}
type NativeMemberMessageSendSteps struct {
	Clock               func() (time.Time, error)
	Elapsed             func(context.Context) (int64, error)
	CountToday          func(context.Context) (int64, error)
	Locked              func(context.Context) (int64, error)
	Exists, Blacklisted func(context.Context, legacy.Text) (bool, error)
	Insert              func(context.Context, *WAPMessageRecord, bool) (NativeMemberMessageReceipt, error)
	SetSessionContent   func(legacy.Text) error
	Visit               func(context.Context) error
	Action7             func(context.Context) (NativeMemberMessageActionResult, error)
}
type NativeMemberMessageSendResult struct {
	Code, Message                                              string
	Title, Content                                             legacy.Text
	Sent                                                       int64
	Noop, SessionContentWritten, RetryForbidden, TaskCompleted bool
	Receipts                                                   []NativeMemberMessageReceipt
}

func NativeMemberMessageIsAdmin(user, role, classAdmin string) bool {
	return role == "00" || role == "01" || classAdmin != "" && strings.Contains("|"+classAdmin+"|", "|"+user+"|")
}

func NativeMemberMessageSend(ctx context.Context, in NativeMemberMessageSendInput, p NativeMemberMessageSendSteps) (out NativeMemberMessageSendResult, err error) {
	out.Title, out.Content = slices.Clone(in.Title), slices.Clone(in.Content)
	if ctx == nil || in.Scope.SiteID <= 0 || in.Scope.UserID <= 0 || in.Scope.ClassID < 0 || in.Title == nil || in.Content == nil || in.Recipients == nil || in.Nickname == nil || in.Role == nil || in.ForwardID == nil || in.WaitText == nil || in.LimitText == nil {
		return out, ErrNativeMemberMessage
	}
	if len(out.Title.Trim()) == 0 {
		if len(in.Content) > 20 {
			out.Title = append(in.Content[:20].Replace("&", "&amp;"), legacy.TextFromString("...")...)
		} else {
			out.Title = slices.Clone(in.Content)
		}
	}
	forwarded, err := NativeMemberMessageIsNumeric(in.ForwardID)
	if err != nil {
		return out, err
	}
	if !forwarded && in.PreviousContent != nil && slices.Equal(in.Content, in.PreviousContent) {
		out.Code = "REPEAT"
		return out, nil
	}
	// Latest MessageList_add explicitly fixes needpwFlag="0". Its historical
	// flag31 MD5 branch is unreachable here; actual admin password gates run
	// before this algorithm in the admitted native page service.
	if len(in.Content.Trim()) == 0 || len(in.Recipients.Trim()) == 0 {
		out.Code = "NULL"
		return out, nil
	}
	seconds, err := legacy.ParseCLRInt64ZhCN(in.WaitText)
	if err != nil {
		return out, err
	}
	if seconds != 0 {
		if p.Elapsed == nil {
			return out, ErrNativeMemberMessage
		}
		elapsed, e := p.Elapsed(ctx)
		if e != nil {
			return out, e
		}
		if seconds > elapsed {
			out.Code = "WAITING"
			return out, nil
		}
	}
	targets := strings.Split(in.Recipients.String(), ".")
	if !in.IsAdmin && in.LimitText.String() != "0" {
		limit, e := legacy.ParseCLRInt64ZhCN(in.LimitText)
		if e != nil {
			return out, e
		}
		if int64(len(targets)) > limit {
			out.Code = "MAX1"
			return out, nil
		}
	}
	if !in.IsAdmin && !in.ClassAdmin && in.LimitText.String() != "0" {
		if p.CountToday == nil {
			return out, ErrNativeMemberMessage
		}
		count, e := p.CountToday(ctx)
		if e != nil {
			return out, e
		}
		limit, e := legacy.ParseCLRInt64ZhCN(in.LimitText)
		if e != nil {
			return out, e
		}
		if count > limit {
			out.Code = "MAX"
			return out, nil
		}
	}
	if p.Locked == nil {
		return out, ErrNativeMemberMessage
	}
	locked, err := p.Locked(ctx)
	if err != nil {
		return out, err
	}
	if locked > -1 {
		out.Code = "LOCK"
		return out, nil
	}
	if in.Recipients.String() == "all" && !strings.Contains("|00|01|", in.Role.String()) {
		out.Code = "ALLERR"
		return out, nil
	}
	if p.Insert == nil || p.SetSessionContent == nil {
		return out, ErrNativeMemberMessage
	}
	record := func(receipt NativeMemberMessageReceipt, cause error) error {
		out.Receipts = append(out.Receipts, receipt)
		out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		if cause != nil {
			return cause
		}
		if !receipt.Confirmed || !receipt.ReadbackConfirmed {
			return ErrNativeMemberMessage
		}
		return nil
	}
	model := NewWAPMessageRecord()
	model.SiteID = in.Scope.SiteID
	model.UserID = in.Scope.UserID
	model.Nickname = slices.Clone(in.Nickname)
	model.Title = slices.Clone(out.Title)
	model.Content = slices.Clone(in.Content)
	if in.Recipients.String() == "all" && in.IsAdmin {
		receipt, e := p.Insert(ctx, model, true)
		if e := record(receipt, e); e != nil {
			return out, e
		}
		out.Sent = receipt.Rows
		out.Noop = receipt.Rows == 0
		out.Code = "OK"
		if e := p.SetSessionContent(slices.Clone(in.Content)); e != nil {
			return out, e
		}
		out.SessionContentWritten = true
		out.RetryForbidden = true
		return out, nil
	}
	if p.Exists == nil || p.Blacklisted == nil || p.Clock == nil || p.Visit == nil || p.Action7 == nil {
		return out, ErrNativeMemberMessage
	}
	exists, friend := true, true
	out.Code = "OK"
	for _, targetText := range targets {
		target := legacy.TextFromString(targetText)
		valid, e := p.Exists(ctx, target)
		if e != nil {
			return out, e
		}
		if !valid {
			exists = false
		}
		blocked, e := p.Blacklisted(ctx, target)
		if e != nil {
			return out, e
		}
		if blocked && !in.IsAdmin {
			friend = false
		}
		// Preserve the original sticky flags; a failed recipient also suppresses
		// later recipients. Do not reset them or silently "fix" original behavior.
		if !exists || !friend {
			continue
		}
		id, e := legacy.ParseCLRInt64ZhCN(target)
		if e != nil {
			return out, e
		}
		model.UserID = in.Scope.UserID
		model.ToUserID = id
		model.ToNickname = nil
		model.IsNew = 1
		model.IsSystem = 0
		now, e := p.Clock()
		if e != nil {
			return out, e
		}
		model.AddTime, e = legacy.CLRBusinessDateTime(now, 0)
		if e != nil {
			return out, e
		}
		receipt, e := p.Insert(ctx, model, false)
		if e := record(receipt, e); e != nil {
			return out, e
		}
		model.UserID = id
		model.ToUserID = in.Scope.UserID
		model.IsNew = 2
		now, e = p.Clock()
		if e != nil {
			return out, e
		}
		model.AddTime, e = legacy.CLRBusinessDateTime(now, 0)
		if e != nil {
			return out, e
		}
		receipt, e = p.Insert(ctx, model, false)
		if e := record(receipt, e); e != nil {
			return out, e
		}
		out.Sent++
		if e := p.SetSessionContent(slices.Clone(in.Content)); e != nil {
			return out, e
		}
		out.SessionContentWritten = true
		out.RetryForbidden = true
		if e := p.Visit(ctx); e != nil {
			return out, e
		}
		action, e := p.Action7(ctx)
		for _, r := range action.Receipts {
			out.Receipts = append(out.Receipts, r)
			out.RetryForbidden = out.RetryForbidden || r.Attempted
		}
		if e != nil {
			return out, e
		}
		if action.Completed {
			out.TaskCompleted = true
			out.Message = action.Message
			return out, nil
		}
	}
	out.Noop = out.Sent == 0
	return out, nil
}

func NativeMemberMessageResultText(code, wait, limit string) string {
	switch code {
	case "OK":
		return "\u53d1\u9001\u4fe1\u606f\u6210\u529f\uff01"
	case "REPEAT":
		return "\u5185\u5bb9\u8ddf\u4e0a\u6b21\u53d1\u7684\u91cd\u590d\uff01"
	case "NULL":
		return "\u7528\u6237ID\u548c\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01"
	case "WAITING":
		return "\u8bf7\u518d\u8fc7" + wait + "\u79d2\u540e\u64cd\u4f5c\uff01"
	case "PWERROR":
		return "\u5bc6\u7801\u9519\u8bef\uff0c\u8bf7\u91cd\u65b0\u5f55\u5165\u6211\u7684\u5bc6\u7801\uff01"
	case "MAX1":
		return "\u4e00\u6b21\u53ea\u80fd\u53d1 " + limit + " \u6761\u7684\u4fe1\u606f\uff01"
	case "MAX":
		return "\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7 " + limit + " \u6761\u7684\u53d1\u4fe1\u9650\u5236\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01"
	case "LOCK":
		return "\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01"
	case "ALLERR":
		return "\u62b1\u6b49\uff0c\u53ea\u6709\u8d85\u7ea7\u7ba1\u7406\u5458\u548c\u7ad9\u957f\u624d\u80fd\u4e00\u6b21\u6027\u5411\u5168\u7ad9\u4f1a\u5458\u53d1\u7ad9\u5185\u4fe1\u606f\uff01"
	default:
		return code
	}
}

func NativeMemberMessageActorText(scope NativeMemberMessageScope) string {
	return strconv.FormatInt(scope.UserID, 10)
}
