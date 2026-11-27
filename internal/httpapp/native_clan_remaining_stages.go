package httpapp

import (
	"context"
	"net/http"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Source capture, not a template fallback or a second business producer.
// Parent binds actual already-reached native source/default variable providers.
type NativeClanRemainingStageSource interface {
	PurchaseWEB(context.Context, *http.Request, frontend.ClanPageKind, frontend.PageContext) (legacy.Text, error)
	CompactPurchaseTarget(context.Context, *http.Request, frontend.ClanPageKind, frontend.PageContext) (legacy.Text, error)
	AttackRandom(context.Context, *http.Request, int32, int32) (int32, error)
	ExceptionText(context.Context, *http.Request, error) (legacy.Text, error)
}

type NativeClanRemainingVisitError struct {
	Result NativeMemberVisitResult
	Cause  error
}

func (e *NativeClanRemainingVisitError) Error() string {
	return "native clan reached Visit prefix failed"
}
func (e *NativeClanRemainingVisitError) Unwrap() error { return e.Cause }

func (s *NativeClanService) remainingVisit(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, action string) error {
	if s == nil {
		return ErrNativeMemberVisitUnavailable
	}
	close, err := s.Pages.setting("KL_VisiteCount_Close")
	if err != nil {
		return err
	}
	if close.String() == "1" {
		return nil
	}
	if s.Visits == nil {
		return ErrNativeMemberVisitUnavailable
	}
	frame, err := s.Pages.VisitFrame(ctx, r, values, session, page, legacy.TextFromString(action), nil)
	if err != nil {
		return err
	}
	result, err := s.Visits.ExecuteVisit(ctx, frame)
	if err != nil || !result.Returned {
		return &NativeClanRemainingVisitError{Result: result, Cause: err}
	}
	return nil
}

func (s *NativeClanService) remainingCaughtException(ctx context.Context, r *http.Request, cause error) (string, error) {
	if cause == nil || nativeMemberLoginMissing(s.RemainingStages) {
		return "", ErrNativeClanTerminalSource
	}
	text, err := s.RemainingStages.ExceptionText(ctx, r, cause)
	if err != nil {
		return "", err
	}
	if text == nil {
		return "", ErrNativeClanTerminalSource
	}
	return text.String(), nil
}
