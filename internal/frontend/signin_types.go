package frontend

import (
	"context"
	"net/http"
)

const SigninPath = "/signin/signin.html"

type SigninKind string

const (
	SigninIndex      SigninKind = "index"
	SigninNew        SigninKind = "New"
	SigninFengYun    SigninKind = "FengYun"
	SigninRules      SigninKind = "Rules"
	SigninAdminIndex SigninKind = "Admin"
	SigninAdminInfo  SigninKind = "InfoSet"
	SigninAdminCoin  SigninKind = "CoinSet"
	SigninAdminOther SigninKind = "OtherSet"
	SigninError      SigninKind = "Error"
)

type SigninOutcome string

const (
	SigninReady    SigninOutcome = "READY"
	SigninSigned   SigninOutcome = "SIGNED"
	SigninRepeated SigninOutcome = "REPEATED"
	SigninRejected SigninOutcome = "REJECTED"
	SigninDeleted  SigninOutcome = "DELETED"
	SigninUpdated  SigninOutcome = "UPDATED"
	SigninDenied   SigninOutcome = "DENIED"
	SigninInvalid  SigninOutcome = "INVALID"
)

type SigninLink struct{ Label, URL string }
type SigninImage struct{ URL, Alt string }

// Exactly one of Text/Image/Break is set. The backend translates the original
// imgubb result into typed safe display, never an arbitrary HTML/ASPX fragment.
type SigninInline struct {
	Text  string
	Image *SigninImage
	Break bool
}

type SigninRow struct {
	Rank, Date, Streak string
	Profile            *SigninLink
	Content            []SigninInline
	Delete             *SigninLink
}
type SigninRows struct {
	Null bool
	Rows []SigninRow
}
type SigninFaceOption struct{ Label, Value string }
type SigninForm struct {
	ActionURL string
	Faces     []SigninFaceOption
}
type SigninPager struct {
	Total, Page, Pages string
	Next, Previous     *SigninLink
	Jump               *SigninForm
}
type SigninHome struct {
	Total, Streak, Greeting string
	CloseMessage            bool
	Form                    SigninForm
	Countdown               string
	DayStar                 *SigninLink
	Latest, Today, Hot      SigninRows
	LatestMore, HotMore     SigninLink
	RulesLink               SigninLink
}
type SigninSettings struct {
	Coin, Experience, CoinIncrease, ExperienceIncrease                             string
	ALLCoinIncrease, FirstSigninCoin, FirstSigninExperience                        string
	ALLFirstSigninCoin, ALLFirstSigninExperience                                   string
	SiteName, Face, Greetings, SigninCap, SigninFloor, NewSigninTop, StarSigninTop string
}
type SigninAdmin struct {
	Form                          *SigninForm
	Settings                      SigninSettings
	InfoLink, CoinLink, OtherLink SigninLink
}
type SigninAdmission struct {
	Granted, Manager bool
	ActorUserID      string
}

// Not serialized as a page slot. Rewards/messages are real service projections,
// only after the service has completed the actual original write/readback chain.
type SigninReceipt struct {
	Operation, ActorUserID, RecordID string
	Committed, ReadBackVerified      bool
}
type SigninView struct {
	PageContext
	Kind    SigninKind
	Outcome SigninOutcome
	// Actual final PageWap version. Body uses ==11; pager independently uses ==1.
	SourceVersion  string
	Admission      *SigninAdmission
	Receipt        *SigninReceipt
	Messages       []string
	Home           *SigninHome
	Rows           *SigninRows
	Pager          *SigninPager
	Settings       *SigninSettings
	Admin          *SigninAdmin
	Back, HomeLink SigninLink
	AdminLink      *SigninLink
}
type SigninResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	View        SigninView
}

// Resolve once per request, preserving original Form-first Action/Mod lookup,
// raw field casing and GET write branches. Normal GET has prefix side effects;
// this API is deliberately not called Load/ReadOnly and supplies no fake service.
type SigninPageService interface {
	ResolveSigninPage(context.Context, *http.Request) (SigninResult, error)
}
