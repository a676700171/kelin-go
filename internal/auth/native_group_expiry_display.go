package auth

import (
	"context"
	"errors"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeGroupExpiryDisplay = errors.New("native group expiry display or effect is unconfirmed")

type NativeGroupExpiryReceipt struct {
	Attempted, Committed, ReadBackVerified bool
	NoOp, Partial, RetryForbidden          bool
	Rows                                   int64
}

type NativeGroupExpiryStore interface {
	ClearGroupExpiredIdentity(context.Context, *NativeMemberRelationOwner) (NativeGroupExpiryReceipt, error)
}

type NativeGroupExpiryDisplay struct {
	Store NativeGroupExpiryStore
	Now   func() time.Time
}

type NativeGroupExpiryResult struct {
	Text                      string
	Confirmed, RetryForbidden bool
	Receipt                   *NativeGroupExpiryReceipt
}

type NativeGroupExpiryFailure struct {
	Receipt NativeGroupExpiryReceipt
	Cause   error
}

func (e *NativeGroupExpiryFailure) Error() string { return "native group expiry display failed" }
func (e *NativeGroupExpiryFailure) Unwrap() error { return e.Cause }

func NewNativeGroupExpiryDisplay(store NativeGroupExpiryStore, now func() time.Time) (*NativeGroupExpiryDisplay, error) {
	if store == nil || now == nil {
		return nil, ErrNativeGroupExpiryDisplay
	}
	return &NativeGroupExpiryDisplay{Store: store, Now: now}, nil
}

func NativeGroupBuyShowsIdentity(info string) bool {
	return info != "OK" && info != "CLOSE" && info != "NOTRIGHT" && info != "MASTERNO"
}

// Latest showIDEndTime's text overload writes before appending the expired
// label. The numeric overload and older pure display helper remain untouched.
func (d *NativeGroupExpiryDisplay) Display(ctx context.Context, owner *NativeMemberRelationOwner, user *UserInfo, lang legacy.Text) (out NativeGroupExpiryResult, err error) {
	site, uid, err := owner.IDs()
	if err != nil || d == nil || ctx == nil || user == nil || user.SiteID != site || user.UserID != uid {
		return out, ErrNativeGroupExpiryDisplay
	}
	if _, err = AdmitNativeMemberRelationOwner(owner.member, &SiteInfo{UserID: site}, user); err != nil {
		return out, err
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	end, err := legacy.CLRBusinessDateTime(user.EndTime, 0)
	if err != nil {
		return out, err
	}
	p := WAPIDEndTimeSteps{
		Int64Text:  legacy.FormatCLRMembershipInt64ZhCN,
		DateText:   legacy.FormatCLRMembershipDateZhCN,
		FixedText:  legacy.FormatCLRMembershipDoubleZhCN,
		ParseInt64: legacy.ParseCLRMembershipInt64ZhCN,
	}
	equal, err := wapIDEndTimeEqual(site, uid, p)
	if err != nil {
		return out, err
	}
	if equal || end.Ticks == 0 {
		out.Text, out.Confirmed = "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650", true
		return out, nil
	}
	date, err := p.DateText(legacy.TextFromString("{0:yyyy-MM-dd}"), end)
	if err != nil {
		return out, err
	}
	if d.Now == nil {
		return out, ErrNativeGroupExpiryDisplay
	}
	p.Now = func() (legacy.CLRDateTimeValue, error) { return legacy.CLRBusinessDateTime(d.Now(), 2) }
	days, err := wapIDEndTimeDays(end, p)
	if err != nil {
		return out, err
	}
	label := " \u8fd8\u6709:"
	if days < 1 {
		if d.Store == nil {
			return out, ErrNativeGroupExpiryDisplay
		}
		receipt, writeErr := d.Store.ClearGroupExpiredIdentity(ctx, owner)
		receipt.RetryForbidden = receipt.RetryForbidden || receipt.Attempted
		out.Receipt, out.RetryForbidden = &receipt, receipt.RetryForbidden
		if writeErr == nil && (!receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified) {
			writeErr = ErrNativeGroupExpiryDisplay
		}
		if writeErr != nil {
			receipt.Partial = receipt.Attempted
			out.Receipt = &receipt
			return out, &NativeGroupExpiryFailure{Receipt: receipt, Cause: writeErr}
		}
		label = " \u5df2\u8fc7:"
	}
	number, err := p.Int64Text(days)
	if err != nil {
		return out, err
	}
	out.Text = "\u6709\u6548\u671f\u81f3:" + date.String() + label + number.String() + "\u5929"
	out.Confirmed = true
	return out, nil
}

// An anonymous common-page model has no admitted actor. Only the real Min
// shortcut can be rendered without one; a non-Min guest never writes a row.
func NativeGroupGuestExpiryDisplay(user *UserInfo) (NativeGroupExpiryResult, error) {
	if user != nil {
		end, err := legacy.CLRBusinessDateTime(user.EndTime, 0)
		if err != nil || user.UserID != 0 || end.Ticks != 0 {
			return NativeGroupExpiryResult{}, ErrNativeGroupExpiryDisplay
		}
	}
	return NativeGroupExpiryResult{Text: "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650", Confirmed: true}, nil
}
