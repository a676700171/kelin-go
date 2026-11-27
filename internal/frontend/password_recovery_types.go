package frontend

import (
	"context"
	"net/http"
)

const (
	PasswordRecoveryPath           = "/wapgetpw.html"
	PasswordRecoveryGeneralPath    = "/wapgetp.html"
	PasswordRecoveryStylesheetPath = "/Template/unified/kelin-password-recovery.css"
)

type PasswordRecoveryVariant string

const (
	PasswordRecoveryMain    PasswordRecoveryVariant = "MAIN"
	PasswordRecoveryGeneral PasswordRecoveryVariant = "GENERAL"
)

type PasswordRecoveryOutcome string

const (
	PasswordRecoveryForm           PasswordRecoveryOutcome = "FORM"
	PasswordRecoveryRequired       PasswordRecoveryOutcome = "NULL"
	PasswordRecoveryNotFound       PasswordRecoveryOutcome = "NOTEXIST"
	PasswordRecoveryMailAttempted  PasswordRecoveryOutcome = "SENDOK"
	PasswordRecoveryExpired        PasswordRecoveryOutcome = "SHOWNOTEXIT"
	PasswordRecoveryResetConfirmed PasswordRecoveryOutcome = "SHOWOK"
	PasswordRecoveryDenied         PasswordRecoveryOutcome = "DENIED"
	PasswordRecoveryPending        PasswordRecoveryOutcome = "PENDING"
	PasswordRecoveryReviewRequired PasswordRecoveryOutcome = "REVIEW_REQUIRED"
)

type PasswordRecoveryMailState string

const (
	PasswordRecoveryMailSent         PasswordRecoveryMailState = "SENT"
	PasswordRecoveryMailFailed       PasswordRecoveryMailState = "FAILED"
	PasswordRecoveryMailUnknown      PasswordRecoveryMailState = "UNKNOWN"
	PasswordRecoveryMailNotAttempted PasswordRecoveryMailState = "NOT_ATTEMPTED"
)

// Only the native service supplies form admission and independent CSRF. There
// is no password, recovery token or server-side captcha answer in this view.
type PasswordRecoveryManualForm struct {
	ActionURL                     string
	HiddenFields                  []NativeHiddenField
	IdentityType, Identity, Email string
}

// Mail submission and a confirmed password reset are separate backend facts.
// Status is sanitized display text, never a raw SMTP error or reset secret.
type PasswordRecoveryReceipt struct {
	RecipientEmail, Status string
	MailState              PasswordRecoveryMailState
	ResetConfirmed         bool
}

type PasswordRecoveryView struct {
	PageContext
	Variant      PasswordRecoveryVariant
	Outcome      PasswordRecoveryOutcome
	Message      string
	Form         *PasswordRecoveryManualForm
	Receipt      *PasswordRecoveryReceipt
	Registration *BookListLink
	FindID       *BookListLink
	ReturnLinks  []BookListLink
	CustomLayout *NativePageLayout
}

type PasswordRecoveryResult struct {
	Status      int
	View        PasswordRecoveryView
	SetCookies  []string
	RedirectURL string
}

// Owns Host selection, account/email matching, reset-token admission, writes,
// mail dispatch, request replay protection and the complete native lifecycle.
type PasswordRecoveryPageService interface {
	LoadPasswordRecoveryPage(context.Context, *http.Request) (PasswordRecoveryResult, error)
}
