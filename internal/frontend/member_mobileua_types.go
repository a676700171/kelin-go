package frontend

import (
	"context"
	"net/http"
)

const (
	MemberMobileUAViewPath       = "/wapstyle/mobileua_view.html"
	MemberMobileUAAddPath        = "/wapstyle/mobileua_add.html"
	MemberMobileUAStylesheetPath = "/Template/unified/kelin-member-mobileua.css"
	MemberMobileUAScriptPath     = "/Template/unified/kelin-member-mobileua.js"
	MemberMobileUAAssetVersion   = "20261118-mobileua-original-v1"
)

type MemberMobileUAKind string

const (
	MemberMobileUAViewKind MemberMobileUAKind = "view"
	MemberMobileUAAddKind  MemberMobileUAKind = "add"
)

type MemberMobileUAOutcome string

const (
	MemberMobileUAForm      MemberMobileUAOutcome = "FORM"
	MemberMobileUAInvalid   MemberMobileUAOutcome = "INVALID"
	MemberMobileUACommitted MemberMobileUAOutcome = "COMMITTED"
	MemberMobileUADenied    MemberMobileUAOutcome = "DENIED"
	MemberMobileUAMissing   MemberMobileUAOutcome = "NOT_FOUND"
	MemberMobileUAPending   MemberMobileUAOutcome = "PENDING"
)

type MemberMobileUADetail struct {
	ID, Mode, NameCN, NameEN, Series, OSystem, WidthPX, HeightPX, Version string
	Description                                                           *BookViewContent
	SelectScreen, SelectFullWidth, Correct, Reselect                      BookListLink
}
type MemberMobileUAOption struct{ Value, Label string }
type MemberMobileUAAddForm struct {
	ActionURL                                              string
	HiddenFields                                           []NativeHiddenField
	NameCN, NameEN, Mode, Series, OSystem, Screen, Version string
	Brands, Platforms, Screens, Serials                    []MemberMobileUAOption
}
type MemberMobileUAReceipt struct {
	InsertID                    string
	Committed, ReadBackVerified bool
}
type MemberMobileUATimer struct {
	Seconds int
	URL     string
}
type MemberMobileUAFeedback struct{ Code string }
type MemberMobileUAView struct {
	PageContext
	Kind                       MemberMobileUAKind
	Outcome                    MemberMobileUAOutcome
	Variant                    MemberProfileViewVariant
	Data                       *MemberMobileUADetail
	Form                       *MemberMobileUAAddForm
	Receipt                    *MemberMobileUAReceipt
	Feedback                   MemberMobileUAFeedback
	Timer                      *MemberMobileUATimer
	Home, SourceReturn, Parent BookListLink
	TextTail                   *MemberProfileViewTextTail
	CustomLayout               *NativePageLayout
}
type MemberMobileUAResult struct {
	Status      int
	View        MemberMobileUAView
	SetCookies  []string
	RedirectURL string
}

// Source controls and writes remain in the real executor. These original
// detail/add paths do not replace the existing mobileua list frontend.
type MemberMobileUAPageService interface {
	LoadMemberMobileUAViewPage(context.Context, *http.Request) (MemberMobileUAResult, error)
	LoadMemberMobileUAAddPage(context.Context, *http.Request) (MemberMobileUAResult, error)
}
