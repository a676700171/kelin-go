package frontend

import (
	"context"
	"net/http"
)

type MemberProfileEditorKind string

const (
	MemberEditorPassword                  MemberProfileEditorKind = "password"
	MemberEditorNickname                  MemberProfileEditorKind = "nickname"
	MemberEditorAvatar                    MemberProfileEditorKind = "avatar"
	MemberEditorSignature                 MemberProfileEditorKind = "signature"
	MemberEditorCard                      MemberProfileEditorKind = "card"
	MemberEditorFriends                   MemberProfileEditorKind = "friends"
	MemberEditorDevice                    MemberProfileEditorKind = "device"
	MemberProfileEditorsStylesheetPath                            = "/Template/unified/kelin-member-profile-editors.css"
	MemberProfileEditorsStylesheetVersion                         = "20261117-original-editors-v1"
)

type MemberProfileEditorOutcome string

const (
	MemberEditorForm             MemberProfileEditorOutcome = "FORM"
	MemberEditorUpdated          MemberProfileEditorOutcome = "OK"
	MemberEditorAdded            MemberProfileEditorOutcome = "ADDOK"
	MemberEditorInvalid          MemberProfileEditorOutcome = "INVALID"
	MemberEditorDenied           MemberProfileEditorOutcome = "DENIED"
	MemberEditorPending          MemberProfileEditorOutcome = "PENDING"
	MemberEditorPasswordRequired MemberProfileEditorOutcome = "PASSWORD_REQUIRED"
	MemberEditorPasswordRejected MemberProfileEditorOutcome = "PASSWORD_REJECTED"
)

// Password values deliberately have no representation. The service consumes
// the unchanged request and owns the password/session/bookmark invalidation.
type MemberProfilePasswordEditor struct{}
type MemberProfileNicknameEditor struct {
	Nickname      string
	MaxCharacters int
	BackURL       string
}
type MemberProfileSignatureEditor struct {
	Remark        string
	MaxCharacters int
}
type MemberProfileAvatarEditor struct {
	CurrentAvatar              BookViewContent
	SystemIndex                int
	SystemImageURL, HTTPPrefix string
	Male, Female               BookListLink
	Previous, Next             *BookListLink
}
type MemberProfileCardValues struct {
	Company, RealName, Occupation, Mobile, Telephone, Email, Website             string
	Address, PostalCode, BusinessScope, IdentityNumber, Bank, CardNumber, Hidden string
}
type MemberProfileFriendsValues struct {
	Purpose, Name, Sex, Age, Height, Weight, City, Year, Month, Day           string
	Nation, Star, Blood, Education, Profession, MonthlyPay, Religion, Hobbies string
	Nature, Looks, Marriage, QQ, Email, Speciality, Conditions, Aphorism      string
	Clothes, Celebrity, Animal, Food, Color, Music, Other                     string
}

// Exactly one payload, matching Kind, is allowed. Hidden context and CSRF come
// from actual admission; the renderer validates and restores original order.
type MemberProfileEditorForm struct {
	ActionURL    string
	HiddenFields []NativeHiddenField
	Password     *MemberProfilePasswordEditor
	Nickname     *MemberProfileNicknameEditor
	Avatar       *MemberProfileAvatarEditor
	Signature    *MemberProfileSignatureEditor
	Card         *MemberProfileCardValues
	Friends      *MemberProfileFriendsValues
}

// Code names map to the original INFO branches, not client action/query text.
// ErrorText is already privacy-reviewed ordinary display text from the real
// service, never an exception, query, password, or rejected request dump.
type MemberProfileEditorFeedback struct{ Code, ErrorText string }
type MemberProfileEditorReceipt struct {
	Kind                        MemberProfileEditorKind
	UserID                      string
	Committed, ReadBackVerified bool
	PasswordSessionsInvalidated bool
}

type MemberProfileDeviceTab struct {
	Type string
	Link BookListLink
}
type MemberProfileDeviceRow struct {
	Index   int
	Heading string
	Link    BookListLink
}
type MemberProfileDeviceFastGroup struct {
	Brand  BookListLink
	Models []BookListLink
}
type MemberProfileDeviceSearch struct {
	ActionURL, Key, BackURL string
	HiddenFields            []NativeHiddenField
	PagerFields             []NativeHiddenField
	PagerVersion            string
	PagerPageSize           int64
	PagerCurrentPage        int64
}
type MemberProfileDeviceData struct {
	Current, Detected, Type         string
	CurrentContent, DetectedContent *BookViewContent
	Search                          MemberProfileDeviceSearch
	Unset                           BookListLink
	Tabs                            []MemberProfileDeviceTab
	Rows                            []MemberProfileDeviceRow
	NoRecords                       bool
	TopPager, BottomPager           *BookViewContent
	FastGroups                      []MemberProfileDeviceFastGroup
	OtherBrands                     [][]BookListLink
	MoreBrands                      *BookListLink
	Add, Return, Home               BookListLink
	ErrorText                       string
}

type MemberProfileEditorView struct {
	PageContext
	Kind                     MemberProfileEditorKind
	Outcome                  MemberProfileEditorOutcome
	Variant                  MemberProfileViewVariant
	Identity                 *MemberProfileIdentity
	Form                     *MemberProfileEditorForm
	Device                   *MemberProfileDeviceData
	Feedback                 MemberProfileEditorFeedback
	Receipt                  *MemberProfileEditorReceipt
	PasswordPrompt           *MemberPasswordPrompt
	Directory                BookListLink
	SourceReturn, WAP2Editor *BookListLink
	TextTail                 *MemberProfileViewTextTail
	CustomLayout             *NativePageLayout
}
type MemberProfileEditorResult struct {
	Status      int
	View        MemberProfileEditorView
	SetCookies  []string
	RedirectURL string
}

// The producer owns original IsLogin/Version54 gates, nickname limits/filter
// and uniqueness, avatar priority, card/friends owner upserts, UA lookup and
// selection capabilities. It also owns SQL, CSRF, redirects and real receipts.
// This family only projects original displays; no legacy page bridge runs.
type MemberProfileEditorPageService interface {
	LoadMemberProfileEditorPage(context.Context, *http.Request, MemberProfileEditorKind) (MemberProfileEditorResult, error)
}
