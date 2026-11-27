package frontend

import (
	"context"
	"net/http"
)

const (
	RegistrationPath           = "/wapreg.html"
	RegistrationStylesheetPath = "/Template/unified/kelin-registration.css"
)

type RegistrationOutcome string

const (
	RegistrationForm                RegistrationOutcome = "FORM"
	RegistrationCreated             RegistrationOutcome = "OK"
	RegistrationActivationSucceeded RegistrationOutcome = "ACTIVATED"
	RegistrationActivationFailed    RegistrationOutcome = "ACTIVATION_FAILED"
	RegistrationWaiting             RegistrationOutcome = "WAITING"
	RegistrationInvitationError     RegistrationOutcome = "REGCODEERR"
	RegistrationRequiredFields      RegistrationOutcome = "NULL"
	RegistrationEmailError          RegistrationOutcome = "MAILERR"
	RegistrationCaptchaError        RegistrationOutcome = "CHECKERR"
	RegistrationUsernameFormat      RegistrationOutcome = "NOTENORNUM"
	RegistrationUsernameLength      RegistrationOutcome = "MAXLEN"
	RegistrationUsernameExists      RegistrationOutcome = "HASEXISTUSERNAME"
	RegistrationNicknameExists      RegistrationOutcome = "HASEXISTNICKNAME"
	RegistrationEmailExists         RegistrationOutcome = "HASEXISTEMAIL"
	RegistrationClosed              RegistrationOutcome = "CLOSED"
	RegistrationDenied              RegistrationOutcome = "DENIED"
	RegistrationPending             RegistrationOutcome = "PENDING"
	RegistrationReviewRequired      RegistrationOutcome = "REVIEW_REQUIRED"
)

// The real service supplies captcha, request context and CSRF policy. The
// password is submitted by the browser and never copied into this view.
type RegistrationManualForm struct {
	ActionURL                                  string
	HiddenFields                               []NativeHiddenField
	Username, Nickname, Email, Sex             string
	InvitationCode, VerificationCode, Referral string
	InvitationRequired                         bool
	EmailHint, CaptchaText                     string
	CaptchaImage                               *BookViewImage
	Agreement                                  BookListLink
	AgreementText                              []string
}

// Numbers and message contents come from the selected site's real provider.
// No default phone numbers, generated identities or unmasked recent users.
type RegistrationSMSChannel struct {
	Label, Number, Message string
}

// The producer masks names and formats real RegTime as MM-dd HH:mm. The
// renderer never derives identities or invents missing registration times.
type RegistrationRecentAccount struct {
	MaskedName, RegisteredAtDisplay string
}

type RegistrationSMSDisplay struct {
	Message, PendingReason   string
	Channels                 []RegistrationSMSChannel
	StatusImage              *BookViewImage
	Refresh, Errors          BookListLink
	MaskedRecentNames, Notes []string
	// RecentAccounts replaces, rather than duplicates, a supplied names-only list.
	RecentAccounts []RegistrationRecentAccount
}

// OK is a complete backend write/mail outcome, not a form-submit simulation.
// Mode 5 waits for mailbox activation; it does not imply login or activation.
type RegistrationReceipt struct {
	Username, UserID, Email, MailMessage string
	ActivationRequired                   bool
	Continue                             *BookListLink
}

// A confirmed activation terminal is not account creation or login. Failure
// has no identity; Login is the actual selected site's cookie-only capability.
type RegistrationActivationDisplay struct {
	Nickname, UserID string
	Login            BookListLink
}

type RegistrationView struct {
	PageContext
	Outcome         RegistrationOutcome
	Mode            string
	SMSOverride     bool
	Message, Remark string
	Form            *RegistrationManualForm
	SMS             *RegistrationSMSDisplay
	Receipt         *RegistrationReceipt
	Activation      *RegistrationActivationDisplay
	ReturnLinks     []BookListLink
	CustomLayout    *NativePageLayout
}

type RegistrationResult struct {
	Status      int
	View        RegistrationView
	SetCookies  []string
	RedirectURL string
}

// Implemented by the complete native registration service. It owns request
// admission, captcha, invitation, writes, mail and activation dispatch.
type RegistrationPageService interface {
	LoadRegistrationPage(context.Context, *http.Request) (RegistrationResult, error)
}
