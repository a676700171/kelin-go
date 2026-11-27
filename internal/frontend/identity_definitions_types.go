package frontend

import (
	"context"
	"net/http"
)

const (
	IdentityDefinitionsPath       = "/bbs/smalltypelist.html"
	IdentityDefinitionsModifyPath = "/bbs/smalltypelist_mod.html"
	IdentityDefinitionsDeletePath = "/bbs/smalltypelist_del.html"
	IdentityDefinitionsColorPath  = "/bbs/smalltypelist_color.html"
	IdentityDefinitionsCSSPath    = "/Template/unified/kelin-identity-definitions.css"
	IdentityDefinitionsVersion    = "20261117-original-identity-definitions-v1"
)

type IdentityDefinitionsPage string

const (
	IdentityDefinitionsListPage   IdentityDefinitionsPage = "LIST"
	IdentityDefinitionsModifyPage IdentityDefinitionsPage = "MODIFY"
	IdentityDefinitionsDeletePage IdentityDefinitionsPage = "DELETE"
	IdentityDefinitionsColorPage  IdentityDefinitionsPage = "COLOR"
)

type IdentityDefinitionsOutcome string

const (
	IdentityDefinitionsReady            IdentityDefinitionsOutcome = "READY"
	IdentityDefinitionsPasswordRequired IdentityDefinitionsOutcome = "PASSWORD_REQUIRED"
	IdentityDefinitionsPasswordRejected IdentityDefinitionsOutcome = "PASSWORD_REJECTED"
	IdentityDefinitionsDenied           IdentityDefinitionsOutcome = "DENIED"
	IdentityDefinitionsPending          IdentityDefinitionsOutcome = "PENDING"
)

// Non-nil only when the real submit service accepts and processes book_file.
// Nil requires a pending reason; frontend never drops request FileHeaders.
type IdentityDefinitionsUpload struct{ Accept, Hint string }

// Five original text values are already projected by the real business source.
// No trim/color/percent/rank business rules are imposed by this frontend.
type IdentityDefinitionsForm struct {
	ActionURL                                               string
	HiddenFields                                            []NativeHiddenField
	SubjectName, Color, AddPercent, AddPercentExp, OrderNum string
	Upload                                                  *IdentityDefinitionsUpload
	UploadPendingReason                                     string
	ColorLink                                               BookListLink
}

type IdentityDefinitionsInfoForm struct {
	ActionURL    string
	HiddenFields []NativeHiddenField
	Content      string
}

// ID is a definition ID, never the user being edited in AdminUserModify.
// Row order and every composite segment are the actual producer projection.
type IdentityDefinitionRow struct {
	ID, Name, Color, AddPercent, AddPercentExp, Rank string
	Image                                            *BookViewImage
	Modify, Delete, Permission                       BookListLink
}

type IdentityDefinitionsList struct {
	Rows []IdentityDefinitionRow
	// True only for the original null sublistVo branch, not inferred from len.
	NoDefinitions bool
	InfoForm      *IdentityDefinitionsInfoForm
	Preview       BookListLink
}

// Original id/page/favtypeid stay in ActionURL query; mutation is POST+csrf.
// QueryID is original query text (business owns numeric fallback to zero).
type IdentityDefinitionsDeleteForm struct {
	ActionURL, QueryID, Page, FavTypeID string
	HiddenFields                        []NativeHiddenField
}

// Cookie-authenticated native password prompt, never SID query/hidden fields.
// HiddenFields are real backend-selected continuation context, not credentials.
type IdentityDefinitionsPasswordPrompt struct {
	ActionURL       string
	HiddenFields    []NativeHiddenField
	ClientIP        string
	ShowDisableHint bool
}

type IdentityDefinitionsView struct {
	PageContext
	Page    IdentityDefinitionsPage
	Outcome IdentityDefinitionsOutcome
	// Original INFO is supplied only by producer: empty/NULL/ADDOK/MODOK/OK.
	INFO, ErrorText, Message string
	Form                     *IdentityDefinitionsForm
	List                     *IdentityDefinitionsList
	Confirmation             *IdentityDefinitionsDeleteForm
	PasswordPrompt           *IdentityDefinitionsPasswordPrompt
	SourceLink               BookListLink
	ReturnLinks              []BookListLink
	CustomLayout             *NativePageLayout
}

type IdentityDefinitionsResult struct {
	Status      int
	View        IdentityDefinitionsView
	SetCookies  []string
	RedirectURL string
	// Actual original Response.End: status 200, zero View, no body.
	Ended bool
}

type IdentityDefinitionsPageService interface {
	LoadIdentityDefinitionsPage(context.Context, *http.Request) (IdentityDefinitionsResult, error)
}

type IdentityDefinitionsSubmitService interface {
	SubmitIdentityDefinitionsPage(context.Context, *http.Request) (IdentityDefinitionsResult, error)
}
