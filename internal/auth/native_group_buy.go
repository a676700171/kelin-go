package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeGroupBuy = errors.New("native group purchase unavailable or unconfirmed")
var ErrNativeGroupBuyMissing = errors.New("native group purchase identity does not exist")

type NativeGroupBuyReceipt struct {
	Stage                                  string
	Attempted, Committed, ReadBackVerified bool
	Rows, RecordID                         int64
}

type NativeGroupBuyLog struct {
	GroupID, Amount       int64
	OrderID, Nickname, IP string
}

type NativeGroupBuyStore interface {
	ReadGroupBuyIdentity(context.Context, int64) (*WAPSmallTypeModel, error)
	GroupBuyElapsed(context.Context, *NativeMemberRelationOwner, string) (int64, error)
	UpdateGroupBuyIdentity(context.Context, *NativeMemberRelationOwner, legacy.Text) (NativeGroupBuyReceipt, error)
	SaveGroupBuyRMBLog(context.Context, *NativeMemberRelationOwner, NativeGroupBuyLog) (NativeGroupBuyReceipt, error)
}

type NativeGroupBuyInput struct {
	Action, ChangePW, ToID, Num legacy.Text
	QueryBackURL, FormBackURL   legacy.Text
	CheckIPTime                 legacy.Text
	Nickname, IP                string
}

type NativeGroupBuyResult struct {
	Info, Num, BackURL           string
	Price                        int64
	Identity                     *WAPSmallTypeModel
	Receipts                     []NativeGroupBuyReceipt
	VisitReached, RetryForbidden bool
}

type NativeGroupBuyFailure struct {
	Stage          string
	Receipts       []NativeGroupBuyReceipt
	RetryForbidden bool
	Cause          error
}

func (e *NativeGroupBuyFailure) Error() string { return "native group purchase failed at " + e.Stage }
func (e *NativeGroupBuyFailure) Unwrap() error { return e.Cause }

type NativeGroupBuyController struct {
	Store NativeGroupBuyStore
	Now   func() time.Time
	// Latest Page_Load applies ToHtm before URL decoding. The real page's
	// selected filter supplies that policy; this is not a default bypass.
	DecodeBackURL func(legacy.Text) (legacy.Text, error)
}

// Reuse the existing pure-Go price/password/month/expiry algorithm. Its opaque
// receiver is an in-memory marker, never a BLL, old runtime or authorization.
// Replace only its old order command with the latest complete SaveRMBLog.
func (c NativeGroupBuyController) Execute(ctx context.Context, owner *NativeMemberRelationOwner, user *UserInfo, in NativeGroupBuyInput, visit func() error) (out NativeGroupBuyResult, err error) {
	site, uid, e := owner.IDs()
	if e != nil || ctx == nil || user == nil || user.SiteID != site || user.UserID != uid || c.Store == nil || c.Now == nil || c.DecodeBackURL == nil || visit == nil {
		return out, ErrNativeGroupBuy
	}
	if _, e = AdmitNativeMemberRelationOwner(owner.member, &SiteInfo{UserID: site}, user); e != nil {
		return out, ErrNativeGroupBuy
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	stage := "page"
	defer func() {
		for _, receipt := range out.Receipts {
			out.RetryForbidden = out.RetryForbidden || receipt.Attempted
		}
		if err != nil {
			err = &NativeGroupBuyFailure{Stage: stage, Receipts: append([]NativeGroupBuyReceipt(nil), out.Receipts...), RetryForbidden: out.RetryForbidden, Cause: err}
		}
	}()
	x := legacy.TextFromString
	model := &WAPUserModel{SiteID: site, UserID: uid, Password: x(user.Password), RMB: user.RMB, SessionTimeout: user.SessionTimeout, EndTime: user.EndTime}
	marker := &struct{}{}
	s := &WAPToGroupBuyState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: x(strconv.FormatInt(site, 10)), UserID: x(strconv.FormatInt(uid, 10))}, User: model, BLL: marker}, CheckIPTime: in.CheckIPTime, INFO: legacy.Text{}, ERROR: legacy.Text{}}
	commands := 0
	p := WAPToGroupBuyPageSteps{
		Query:     func(legacy.Text) (legacy.Text, error) { return in.QueryBackURL, nil },
		Form:      func(legacy.Text) (legacy.Text, error) { return in.FormBackURL, nil },
		URLDecode: c.DecodeBackURL,
		URLToWAP:  func(v legacy.Text) (legacy.Text, error) { return v, nil },
		IsLogin:   func(legacy.Text, legacy.Text) error { return nil },
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			switch name.String() {
			case "action":
				return in.Action, nil
			case "changePW":
				return in.ChangePW, nil
			case "toid":
				return in.ToID, nil
			case "num":
				return in.Num, nil
			}
			return nil, ErrNativeGroupBuy
		},
		NewSmallTypeBLL: func(legacy.Text) (any, error) { return marker, nil },
		GetModel:        func(_ any, id int64) (*WAPSmallTypeModel, error) { return c.Store.ReadGroupBuyIdentity(ctx, id) },
		ShowTip:         func(legacy.Text, legacy.Text) error { return ErrNativeGroupBuyMissing },
		MD5:             legacy.MD5Text, Lower: legacy.CLRLowerZhCN,
		IsNumeric: nativeGroupBuyLatestNumeric,
		UserDecimal: func(_ any, name string) (legacy.Decimal, error) {
			if name != "RMB" {
				return legacy.Decimal{}, ErrNativeGroupBuy
			}
			return model.RMB, nil
		},
		UserDate: func(_ any, name string) (legacy.CLRDateTimeValue, error) {
			if name != "endTime" {
				return legacy.CLRDateTimeValue{}, ErrNativeGroupBuy
			}
			return legacy.CLRBusinessDateTime(model.EndTime, 0)
		},
		CheckIP: func(seconds int64) (bool, error) {
			if seconds == 0 {
				return false, nil
			}
			elapsed, e := c.Store.GroupBuyElapsed(ctx, owner, in.IP)
			return seconds > elapsed, e
		},
		Now:         func() (legacy.CLRDateTimeValue, error) { return legacy.CLRBusinessDateTime(c.Now(), 2) },
		AddDays:     legacy.CLRDateTimeAddWholeDays,
		GeneralDate: legacy.FormatCLRVisitGeneralDateZhCN,
		OrderDate:   legacy.FormatCLRPostPurchaseDateZhCN,
		UpdateSQL: func(_ any, source legacy.Text) error {
			commands++
			var receipt NativeGroupBuyReceipt
			var e error
			switch commands {
			case 1:
				stage = "identity update"
				receipt, e = c.Store.UpdateGroupBuyIdentity(ctx, owner, source)
			case 2:
				stage = "RMB log"
				order, e2 := nativeGroupBuyOrderID(source, s)
				if e2 != nil {
					return e2
				}
				receipt, e = c.Store.SaveGroupBuyRMBLog(ctx, owner, NativeGroupBuyLog{GroupID: s.Identity.ID, Amount: s.ToNeedMoney, OrderID: order, Nickname: in.Nickname, IP: in.IP})
			default:
				return ErrNativeGroupBuy
			}
			out.Receipts = append(out.Receipts, receipt)
			if e != nil {
				return e
			}
			if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
				return ErrNativeGroupBuy
			}
			return nil
		},
		Visit: func(legacy.Text) error { stage = "Visit"; out.VisitReached = true; return visit() },
	}
	err = LoadWAPToGroupBuyPage(s, p)
	out.Info, out.Num, out.BackURL, out.Price, out.Identity = s.INFO.String(), s.Num.String(), s.BackURL.String(), s.ToNeedMoney, s.Identity
	return out, err
}

// Decode only the exact old pure-Go algorithm's generated second statement.
// It is never executed. Native storage receives the latest typed log instead.
func nativeGroupBuyOrderID(source legacy.Text, s *WAPToGroupBuyState) (string, error) {
	if s == nil || s.Identity == nil || s.ToNeedMoney < 1 {
		return "", ErrNativeGroupBuy
	}
	prefix := "insert into [chinabank_wap_order](siteid,userid,orderid,amount,cardno,cardpwd,frpid,code,codeinfo,banktype)values('" + s.SiteID.String() + "'," + s.UserID.String() + ",'"
	suffix := fmt.Sprintf("',-%d,'','','','1','\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b',-2)", s.ToNeedMoney)
	raw := source.String()
	if !strings.HasPrefix(raw, prefix) || !strings.HasSuffix(raw, suffix) {
		return "", ErrNativeGroupBuy
	}
	id := strings.TrimSuffix(strings.TrimPrefix(raw, prefix), suffix)
	if len(id) < 16 || len(id) > 50 || id[14:] != "-"+s.UserID.String() {
		return "", ErrNativeGroupBuy
	}
	for _, r := range id[:14] {
		if r < '0' || r > '9' {
			return "", ErrNativeGroupBuy
		}
	}
	return id, nil
}

// The latest group page's WapTool.IsNumeric additionally rejects a trimmed
// minus prefix, including "-0". Keep the older shared oracle unchanged.
func nativeGroupBuyLatestNumeric(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed := value.Trim()
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false, nil
	}
	return legacy.CLRIsNumericZhCN(value)
}
