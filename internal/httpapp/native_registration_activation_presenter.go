package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

var ErrNativeRegistrationActivationPresentation = errors.Join(
	auth.ErrNativeRegistrationPending,
	errors.New("native activation presentation invalid or unconfirmed; do not retry automatically"),
)

// The registration service calls this only after ActivateNativeRegistration
// returns nil error. Presentation never opens Session, writes SQL or logs in.
type NativeRegistrationActivationPresentation struct{}

var _ NativeRegistrationActivationPresenter = NativeRegistrationActivationPresentation{}

func (NativeRegistrationActivationPresentation) PresentNativeRegistrationActivation(
	ctx context.Context,
	page frontend.PageContext,
	activation repository.NativeRegistrationActivation,
) (frontend.RegistrationResult, error) {
	if ctx == nil {
		return frontend.RegistrationResult{}, ErrNativeRegistrationActivationPresentation
	}
	if err := ctx.Err(); err != nil {
		return frontend.RegistrationResult{}, errors.Join(ErrNativeRegistrationActivationPresentation, err)
	}
	siteID, err := strconv.ParseInt(page.SiteID, 10, 64)
	if err != nil || siteID <= 0 || strconv.FormatInt(siteID, 10) != page.SiteID || page.SID != "" {
		return frontend.RegistrationResult{}, ErrNativeRegistrationActivationPresentation
	}
	view := frontend.RegistrationView{
		PageContext: frontend.ClonePageContext(page),
		Outcome:     frontend.RegistrationActivationFailed,
		Activation: &frontend.RegistrationActivationDisplay{
			Login: frontend.BookListLink{
				Key: "login", Label: "\u70b9\u51fb\u6b64\u767b\u5f55",
				URL: frontend.LoginPath + "?" + url.Values{"siteid": {page.SiteID}}.Encode(),
			},
		},
	}
	mutation := activation.Mutation
	if activation.Matched && activation.Activated {
		// The direct store confirms the single UPDATE then completes readback.
		// AffectedKnown is not required: the sealed store does not set it.
		if activation.UserID <= 0 || !mutation.Attempted || !mutation.Confirmed ||
			mutation.Unknown || mutation.Affected != 1 || mutation.Identity != 0 {
			return frontend.RegistrationResult{}, ErrNativeRegistrationActivationPresentation
		}
		view.Outcome = frontend.RegistrationActivationSucceeded
		view.Activation.UserID = strconv.FormatInt(activation.UserID, 10)
		view.Activation.Nickname = activation.Nickname
	} else if activation != (repository.NativeRegistrationActivation{}) {
		// A nil-error no-match/locked/code-mismatch store return is exactly zero.
		// Any matched, attempted, unknown or readback-incomplete receipt is not
		// that confirmed business-negative branch and must never become FAILED.
		return frontend.RegistrationResult{}, ErrNativeRegistrationActivationPresentation
	}
	if err := frontend.ValidateRegistrationView(view); err != nil {
		// The caller retains typed progress; raw validator inputs stay private.
		return frontend.RegistrationResult{}, ErrNativeRegistrationActivationPresentation
	}
	if err := ctx.Err(); err != nil {
		return frontend.RegistrationResult{}, errors.Join(ErrNativeRegistrationActivationPresentation, err)
	}
	return frontend.RegistrationResult{Status: http.StatusOK, View: view}, nil
}
