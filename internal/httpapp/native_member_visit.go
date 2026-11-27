package httpapp

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMemberVisitUnavailable = errors.New("native complete member Visit dependency unavailable")
var ErrNativeMemberVisitUnconfirmed = errors.New("native complete member Visit effect unconfirmed")

type NativeMemberVisitBinding struct{ ServerUUID, Schema, Actor string }

type NativeMemberVisitReceipt struct {
	Stage                string
	Attempted, Confirmed bool
	Affected             int64
	Suppressed           bool
}

type NativeMemberVisitResult struct {
	Returned       bool
	Stage          string
	RetryForbidden bool
	Receipts       []NativeMemberVisitReceipt
}

// Errors retain partial effects, but never expose SQL or credentials in Error.
type NativeMemberVisitError struct {
	Stage          string
	RetryForbidden bool
	Cause          error
}

func (e *NativeMemberVisitError) Error() string { return "native member Visit failed at " + e.Stage }
func (e *NativeMemberVisitError) Unwrap() error { return e.Cause }

type NativeMemberCountFrame struct {
	SiteID, UserID, OtherPageCount                    int64
	URL, WelcomeURL, UA, IP, UserStartTime            legacy.Text
	Host, Owner, Mobile, GUID, City, ClassName, Title legacy.Text
	RequestTime                                       time.Time
}

// The real implementation must include daily cleanup/read/write, totals,
// process classification/IP state and configured detail handling. No default
// or online-only implementation is provided here.
type NativeMemberCountExecutor interface {
	ExecuteNativeMemberCount(context.Context, NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error)
}

type NativeMemberOnlineExecutor interface {
	ExecuteNativeMemberOnline(context.Context, NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error)
}

type NativeMemberVisitFrame struct {
	SiteID, UserID, ClassID                                  int64
	SiteText, ClassText, Owner, Nickname, Rule, Action       legacy.Text
	URL, Referer, Host, UA, IP, GUID, City, ClassName, Title legacy.Text
	QueryK, FilteredQR, CallingLine                          legacy.Text
	PageClose, PageDetail, CloseLogInfo                      legacy.Text
	Session                                                  *ASPNETSession
	Application                                              *auth.WAPApplicationState
}

// Reuse one executor per process. The caller already owns Session.LockRequest;
// serializing the whole counter prefix prevents lost Application Get/Set updates
// across different sessions without changing the shared state implementation.
type NativeMemberVisitExecutor struct {
	binding NativeMemberVisitBinding
	count   NativeMemberCountExecutor
	online  NativeMemberOnlineExecutor
	now     func() time.Time
	mu      sync.Mutex
}

func NewNativeMemberVisitExecutor(binding NativeMemberVisitBinding, count NativeMemberCountExecutor, online NativeMemberOnlineExecutor, now func() time.Time) (*NativeMemberVisitExecutor, error) {
	if binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" || nativeMemberLoginMissing(count) || nativeMemberLoginMissing(online) || now == nil {
		return nil, ErrNativeMemberVisitUnavailable
	}
	return &NativeMemberVisitExecutor{binding: binding, count: count, online: online, now: now}, nil
}

func (s *NativeMemberVisitExecutor) ExecuteVisit(ctx context.Context, frame NativeMemberVisitFrame) (out NativeMemberVisitResult, err error) {
	out.Stage = "dependencies"
	defer func() {
		if err != nil {
			for _, receipt := range out.Receipts {
				out.RetryForbidden = out.RetryForbidden || receipt.Attempted
			}
			err = &NativeMemberVisitError{Stage: out.Stage, RetryForbidden: out.RetryForbidden, Cause: err}
		}
	}()
	if s == nil || ctx == nil {
		return out, ErrNativeMemberVisitUnavailable
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	// PageWap's closed Visit does not touch Session, counters or online state.
	if frame.PageClose.String() == "1" {
		out.Returned, out.Stage = true, "closed"
		return out, nil
	}
	if nativeMemberLoginMissing(s.count) || nativeMemberLoginMissing(s.online) || s.now == nil ||
		frame.Session == nil || frame.Application == nil || frame.SiteID <= 0 || frame.UserID < 0 || frame.ClassID < 0 {
		return out, ErrNativeMemberVisitUnavailable
	}
	// Original Count.SaveCount receives the nullable constructor wml title.
	if frame.Title != nil && !slices.Equal(frame.Title, legacy.TextFromString(frame.Title.String())) {
		return out, ErrNativeMemberVisitUnavailable
	}
	for _, value := range []legacy.Text{frame.SiteText, frame.ClassText, frame.Owner, frame.Nickname, frame.Rule, frame.Action,
		frame.URL, frame.Referer, frame.Host, frame.UA, frame.IP, frame.GUID, frame.City, frame.ClassName,
		frame.FilteredQR, frame.PageClose, frame.PageDetail, frame.CloseLogInfo} {
		if value == nil || !slices.Equal(value, legacy.TextFromString(value.String())) {
			return out, ErrNativeMemberVisitUnavailable
		}
	}
	site, e1 := legacy.ParseCLRInt64ZhCN(frame.SiteText)
	class, e2 := legacy.ParseCLRInt64ZhCN(frame.ClassText)
	if e1 != nil || e2 != nil || site != frame.SiteID || class != frame.ClassID {
		return out, ErrNativeMemberVisitUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return out, err
	}
	key := legacy.TextFromString("KLCOUNT" + frame.SiteText.String())
	if frame.ClassText.String() == "0" || frame.PageDetail.String() == "1" {
		out.Stage = "statistics prefix"
		mobile := legacy.Text{}
		encoded := slices.Clone(frame.QueryK)
		if frame.QueryK == nil {
			if prior, found := frame.Session.GetText("_K"); found && prior != nil {
				encoded = prior
			}
		}
		if len(encoded) != 0 {
			if !frame.Session.SetText("_K", encoded) {
				return out, ErrNativeMemberVisitUnconfirmed
			}
			out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{Stage: "session-K", Attempted: true, Confirmed: true})
			if decoded, decodeErr := decodeNativeMemberPhone(encoded); decodeErr == nil {
				mobile = decoded
			}
		}
		if len(mobile) == 0 && frame.CallingLine != nil {
			mobile = slices.Clone(frame.CallingLine[max(0, len(frame.CallingLine)-11):])
		}
		start := legacy.Text{}
		if prior, found := frame.Session.GetText("userStartTime"); found && prior != nil {
			start = prior
		} else {
			now, clockErr := legacy.CLRBusinessDateTime(s.now(), 2)
			if clockErr != nil {
				return out, clockErr
			}
			text, clockErr := legacy.FormatCLRVisitGeneralDateZhCN(now)
			if clockErr != nil {
				return out, clockErr
			}
			if !frame.Session.SetText("userStartTime", text) {
				return out, ErrNativeMemberVisitUnconfirmed
			}
			out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{Stage: "session-start", Attempted: true, Confirmed: true})
			// First request intentionally passes an empty local start to Count.
		}
		other, found, valueErr := frame.Application.Get(key)
		if valueErr != nil {
			return out, valueErr
		}
		var number int64
		if found && other != nil {
			number, valueErr = nativeMemberApplicationNumber(other)
			if valueErr != nil {
				return out, valueErr
			}
		}
		welcome := nativeMemberVisitLeft(frame.Referer, 300)
		if len(frame.FilteredQR) != 0 {
			welcome = append(legacy.TextFromString("_QR="), frame.FilteredQR...)
		} else if prior, found := frame.Session.GetText("_QR"); found && prior != nil {
			welcome = append(legacy.TextFromString("_QR="), prior...)
		}
		out.Stage = "daily and detail Count"
		count, countErr := s.count.ExecuteNativeMemberCount(ctx, s.binding, NativeMemberCountFrame{
			SiteID: frame.SiteID, UserID: frame.UserID, OtherPageCount: number, URL: nativeMemberVisitLeft(frame.URL, 300),
			WelcomeURL: welcome, UA: slices.Clone(frame.UA), IP: slices.Clone(frame.IP), UserStartTime: start,
			Host: slices.Clone(frame.Host), Owner: slices.Clone(frame.Owner), Mobile: mobile, GUID: slices.Clone(frame.GUID),
			City: slices.Clone(frame.City), ClassName: slices.Clone(frame.ClassName), Title: slices.Clone(frame.Title), RequestTime: s.now(),
		})
		out.Receipts = append(out.Receipts, count.Receipts...)
		out.RetryForbidden = count.RetryForbidden
		if countErr != nil || !nativeMemberVisitReturned(count, false) {
			return out, errors.Join(ErrNativeMemberVisitUnconfirmed, countErr)
		}
		if err := frame.Application.Set(key, "0"); err != nil {
			return out, err
		}
		out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{Stage: "application-reset", Attempted: true, Confirmed: true})
	} else {
		out.Stage = "application accumulation"
		prior, found, valueErr := frame.Application.Get(key)
		if valueErr != nil {
			return out, valueErr
		}
		var next int64
		if found && prior != nil {
			number, valueErr := nativeMemberApplicationNumber(prior)
			if valueErr != nil {
				return out, valueErr
			}
			// Preserve the source's unchecked signed Int64 addition.
			next = number + 1
		}
		// Missing Application entry becomes numeric zero, not one.
		if err := frame.Application.Set(key, next); err != nil {
			return out, err
		}
		out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{Stage: "application-increment", Attempted: true, Confirmed: true})
	}
	out.Stage = "online Visit"
	online, onlineErr := s.online.ExecuteNativeMemberOnline(ctx, s.binding, repository.NativeMemberOnlineVisitInput{
		SiteID: frame.SiteID, UserID: frame.UserID, ClassID: frame.ClassID, IP: slices.Clone(frame.IP), Owner: slices.Clone(frame.Owner),
		Nickname: slices.Clone(frame.Nickname), Action: slices.Clone(frame.Action), LevelRegular: slices.Clone(frame.Rule), CloseLogInfo: slices.Clone(frame.CloseLogInfo),
	})
	out.Receipts = append(out.Receipts, online.Receipts...)
	out.RetryForbidden = out.RetryForbidden || online.RetryForbidden
	if onlineErr != nil || !nativeMemberVisitReturned(online, true) {
		return out, errors.Join(ErrNativeMemberVisitUnconfirmed, onlineErr)
	}
	out.Returned, out.Stage, out.RetryForbidden = true, "", false
	return out, nil
}

func nativeMemberVisitReturned(result NativeMemberVisitResult, requireWrite bool) bool {
	if !result.Returned || result.RetryForbidden {
		return false
	}
	confirmed := false
	for _, receipt := range result.Receipts {
		if receipt.Stage == "" || receipt.Affected < 0 || receipt.Confirmed && !receipt.Attempted || receipt.Suppressed && (!receipt.Attempted || receipt.Confirmed) {
			return false
		}
		if receipt.Attempted && !receipt.Confirmed && !receipt.Suppressed {
			return false
		}
		confirmed = confirmed || receipt.Attempted && receipt.Confirmed
	}
	return !requireWrite || confirmed
}

func nativeMemberVisitLeft(value legacy.Text, limit int) legacy.Text {
	// Latest WapTool.left(null, n) returns the non-null empty string. Count
	// applies this before assigning the NVarChar book_title parameter.
	if value == nil {
		return legacy.Text{}
	}
	return slices.Clone(value[:min(len(value), limit)])
}

func nativeMemberApplicationNumber(value any) (int64, error) {
	switch v := value.(type) {
	case string:
		return legacy.ParseCLRInt64ZhCN(legacy.TextFromString(v))
	case legacy.Text:
		return legacy.ParseCLRInt64ZhCN(v)
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case int:
		return int64(v), nil
	default:
		return 0, ErrNativeMemberVisitUnavailable
	}
}

func decodeNativeMemberPhone(value legacy.Text) (legacy.Text, error) {
	if len(value) < 6 {
		return nil, ErrNativeMemberVisitUnavailable
	}
	var number uint64
	for n := 0; n < 6; n++ {
		unit, digit := value[n], uint64(64)
		switch {
		case unit >= 'a' && unit <= 'z':
			digit = uint64(unit - 'a')
		case unit == '.':
			digit = 26
		case unit >= '0' && unit <= '9':
			digit = uint64(unit-'0') + 27
		case unit == '-':
			digit = 37
		case unit >= 'A' && unit <= 'Z':
			digit = uint64(unit-'A') + 38
		}
		number |= (digit & 63) << (6 * n)
	}
	return legacy.TextFromString(strconv.FormatUint(number, 10)), nil
}

// This adapter calls the guarded, parameterized native SQL repository. It does
// not call old VisitAdminOperation or claim that online alone is complete Visit.
type NativeMemberOnlineAdapter struct {
	Storage repository.NativeMemberOnlineVisitRepository
}

func (a NativeMemberOnlineAdapter) ExecuteNativeMemberOnline(ctx context.Context, binding NativeMemberVisitBinding, input repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
	out := NativeMemberVisitResult{Stage: "online binding"}
	actual := a.Storage.Binding
	if binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" ||
		actual.ServerUUID != binding.ServerUUID || actual.Schema != binding.Schema || actual.Actor != binding.Actor {
		return out, ErrNativeMemberVisitUnavailable
	}
	recorded, err := a.Storage.Record(ctx, input)
	out.Stage, out.RetryForbidden = recorded.FailureStage, recorded.RetryForbidden
	for _, receipt := range recorded.Receipts {
		out.Receipts = append(out.Receipts, NativeMemberVisitReceipt{
			Stage: receipt.Stage, Attempted: receipt.Attempted, Confirmed: receipt.Confirmed, Affected: receipt.Affected,
		})
	}
	out.Returned = err == nil
	return out, err
}
