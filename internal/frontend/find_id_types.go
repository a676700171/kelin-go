package frontend

import (
	"context"
	"net/http"
)

const (
	FindIDPath           = "/id.html"
	FindIDStylesheetPath = "/Template/unified/kelin-find-id.css"
)

type FindIDOutcome string

const (
	FindIDForm           FindIDOutcome = "FORM"
	FindIDRequired       FindIDOutcome = "NULL"
	FindIDNotFound       FindIDOutcome = "NOTEXIST"
	FindIDQueryConfirmed FindIDOutcome = "QUERYOK"
	FindIDDenied         FindIDOutcome = "DENIED"
	FindIDPending        FindIDOutcome = "PENDING"
	FindIDReviewRequired FindIDOutcome = "REVIEW_REQUIRED"
)

// A non-nil form is the real service's explicit admission for this request,
// including safe retry policy and independent CSRF. Email renders as txtEmail;
// the submit control is btnQuery. Original context has no hidden classid.
type FindIDManualForm struct {
	ActionURL    string
	HiddenFields []NativeHiddenField
	Email        string
}

// ResultText is the backend-approved public result, not an authentication or
// reset token. The source does not establish ID count, uniqueness or ordering.
type FindIDQueryReceipt struct {
	ResultText     string
	QueryConfirmed bool
}

type FindIDView struct {
	PageContext
	Outcome      FindIDOutcome
	Message      string
	Form         *FindIDManualForm
	Receipt      *FindIDQueryReceipt
	ReturnLinks  []BookListLink
	CustomLayout *NativePageLayout
}

type FindIDResult struct {
	Status      int
	View        FindIDView
	SetCookies  []string
	RedirectURL string
}

// Owns site selection, mailbox matching, public-ID policy, CSRF/admission,
// replay policy and any query/Visit/log effects. Presentation never queries
// accounts or treats an email lookup as proof of identity.
type FindIDPageService interface {
	LoadFindIDPage(context.Context, *http.Request) (FindIDResult, error)
}
