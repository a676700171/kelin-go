package frontend

import (
	"context"
	"net/http"
)

const (
	MemberProfileDirectoryPath  = "/bbs/modifyuserinfo.html"
	MemberProfileDetailsPath    = "/bbs/modifyinfo.html"
	MemberProfileStylesheetPath = "/Template/unified/kelin-member-profile.css"
)

type MemberProfileOutcome string

const (
	MemberProfileForm             MemberProfileOutcome = "FORM"
	MemberProfileUpdated          MemberProfileOutcome = "OK"
	MemberProfileInvalid          MemberProfileOutcome = "INVALID"
	MemberProfileDenied           MemberProfileOutcome = "DENIED"
	MemberProfilePending          MemberProfileOutcome = "PENDING"
	MemberProfilePasswordRequired MemberProfileOutcome = "PASSWORD_REQUIRED"
	MemberProfilePasswordRejected MemberProfileOutcome = "PASSWORD_REJECTED"
)

// This is a confirmed service admission, not permission inferred from SID or
// the member navigation state. No balances, roles or credentials are carried.
type MemberProfileIdentity struct {
	UserID, Username, Nickname string
}

// Only the admitted member can receive these ordinary editable profile values.
// Passwords, password hashes, cookies and request bodies have no display fields.
type MemberProfileValues struct {
	Sex, Age, Height, Weight, Constellation          string
	Hobbies, MaritalStatus, Occupation, City, Remark string
	Mobile, QQ, Email                                string
}

type MemberProfileDetailsForm struct {
	ActionURL    string
	HiddenFields []NativeHiddenField
	Values       MemberProfileValues
}

// The service maps validation to allowlisted codes, never Exception.ToString,
// SQL errors or rejected input text. Field is an original POST field name.
type MemberProfileFieldError struct {
	Field string
	Code  string // required, integer, invalid, unavailable
}

// Emitted only after the actual admitted write has committed and been read
// back. The frontend cannot produce a receipt merely from action=gomod.
type MemberProfileUpdateReceipt struct {
	UserID                      string
	Committed, ReadBackVerified bool
}

type MemberProfileDirectoryView struct {
	PageContext
	Outcome                    MemberProfileOutcome
	Items                      []BookListLink
	OwnProfile, ReturnToMyFile BookListLink
	ReturnToHome               BookListLink
	DeviceDescription          *BookViewContent
	CustomLayout               *NativePageLayout
}

type MemberProfileDetailsView struct {
	PageContext
	Outcome        MemberProfileOutcome
	Identity       *MemberProfileIdentity
	Form           *MemberProfileDetailsForm
	FieldErrors    []MemberProfileFieldError
	Receipt        *MemberProfileUpdateReceipt
	PasswordPrompt *MemberPasswordPrompt
	ReturnLinks    []BookListLink
	CustomLayout   *NativePageLayout
}

type MemberProfileDirectoryResult struct {
	Status      int
	View        MemberProfileDirectoryView
	SetCookies  []string
	RedirectURL string
}

type MemberProfileDetailsResult struct {
	Status      int
	View        MemberProfileDetailsView
	SetCookies  []string
	RedirectURL string
}

// The real native service owns: site/class/session resolution; original
// directory accessibility; IsLogin then Version54 password gate for details;
// CSRF; action admission; filters and int64 conversion; aihao/QQ storage;
// 200-UTF16-unit remark rule; atomic owner-only write/read-back; safe errors;
// native redirects/cookies. Required protected-form SID/CSRF binding is
// supplied by the service, never guessed or stripped by the adapter.
// Neither adapter consumes the form nor authenticates/updates an account.
type MemberProfilePageService interface {
	LoadMemberProfileDirectory(context.Context, *http.Request) (MemberProfileDirectoryResult, error)
	LoadMemberProfileDetails(context.Context, *http.Request) (MemberProfileDetailsResult, error)
}
