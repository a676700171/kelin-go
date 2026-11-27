package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceDelOnlinePending = errors.New("reference DelOnlineIfDue dependency is pending")

type WAPReferenceDelOnlineSteps struct {
	Get       func(legacy.Text) (any, error)
	Set       func(legacy.Text, any) error
	ToString  func(any) (legacy.Text, error)
	Parse     func(legacy.Text) (legacy.CLRDateTimeValue, error)
	Now       func() (legacy.CLRDateTimeValue, error)
	Format    func(legacy.CLRDateTimeValue) (legacy.Text, error)
	Delete    func(any, legacy.Text, legacy.Text) error
	IsPending func(error) bool
}

// S uses Application's five-minute throttle, not F's quarter-hour gate.
// Preserve separate Get/Get and clock reads, and stamp only after Delete.
func RunWAPReferenceDelOnlineIfDue(s *WAPLoadBodyState, p WAPReferenceDelOnlineSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	interval := func() legacy.Text { return *wapPageStaticField(s, "KL_DelOnlineTime") }
	if textEqual(interval(), "0") {
		return nil
	}
	key := concatWAPGateText(legacy.TextFromString("KL_LastDelOnline_"), s.SiteID)
	need := func(ok bool, stage string) {
		if !ok {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPReferenceDelOnlinePending, stage)})
		}
	}
	caught := func() (failure error) {
		defer wapBookActionRecover(&failure)
		need(p.Get != nil, "Application.Get")
		value := wapBookActionMust(p.Get(key))
		if !wapNullModelReference(value) {
			value = wapBookActionMust(p.Get(key))
			if wapNullModelReference(value) {
				return legacy.ErrCLRNullString
			}
			need(p.ToString != nil, "Application value.ToString")
			text := wapBookActionMust(p.ToString(value))
			need(p.Parse != nil, "DateTime.Parse")
			prior := wapBookActionMust(p.Parse(text))
			need(p.Now != nil, "DateTime.Now before difference")
			now := wapBookActionMust(p.Now())
			if float64(now.Ticks-prior.Ticks)*(1.0/600000000.0) < 5 {
				return nil
			}
		}
		owner := s.BLL
		if wapNullModelReference(owner) {
			return legacy.ErrCLRNullString
		}
		need(p.Delete != nil, "MainBll.DelOnline")
		if err := p.Delete(owner, s.SiteID, interval()); err != nil {
			return err
		}
		need(p.Now != nil, "DateTime.Now after Delete")
		now := wapBookActionMust(p.Now())
		need(p.Format != nil, "DateTime.Now.ToString")
		text := wapBookActionMust(p.Format(now))
		need(p.Set != nil, "Application.Set")
		return p.Set(key, text)
	}()
	if caught == nil {
		return nil
	}
	if errors.Is(caught, ErrWAPReferenceDelOnlinePending) {
		return caught
	}
	if p.IsPending != nil && p.IsPending(caught) {
		return fmt.Errorf("%w: %w", ErrWAPReferenceDelOnlinePending, caught)
	}
	return nil
}
