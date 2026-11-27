package frontend

import (
	"context"
	"net/http"
)

type WaBaoManagementPasswordPrompt string

const (
	WaBaoManagementPasswordRequired WaBaoManagementPasswordPrompt = "PASSWORD_REQUIRED"
	WaBaoManagementPasswordRejected WaBaoManagementPasswordPrompt = "PASSWORD_REJECTED"
	WaBaoManagementLoginRequired    WaBaoManagementPasswordPrompt = "LOGIN_REQUIRED"
	WaBaoManagementRoleForbidden    WaBaoManagementPasswordPrompt = "ROLE_FORBIDDEN"
)

// This is the terminal PageWap.ShowNeedPassword projection, not WaBaoView.Error.
// QueryFields are the actual ordered safe hidden-field emissions before the
// separately appended SID. They are not rebuilt from a frontend query map.
type WaBaoManagementPasswordView struct {
	PageContext
	Page              WaBaoPage
	SourceVersion     string
	Prompt            WaBaoManagementPasswordPrompt
	FormActionURL     string
	QueryFields       []NativeHiddenField
	HomeURL, ClientIP string
	ShowDisableHint   bool
	DenialTitle       string
	Denial            *HomepageContent
	// Actual safe ver2 ShowTipInfo projection; never inferred from a denied state.
	DenialBackURL, DenialHomeURL               string
	DenialCustomLayout                         *NativePageLayout
	OriginalPromptConfirmed, TerminalConfirmed bool
	CustomLayout                               *NativePageLayout
}

// Same-page password POST only. No credential is copied into a command/result.
// Resume the captured original read or the first still-unexecuted paused command
// after authorization. Never invent a command or retry an already-executed write.
type WaBaoManagementPasswordPageService interface {
	SubmitWaBaoManagementPassword(context.Context, *http.Request, WaBaoPage) (WaBaoResult, error)
}
