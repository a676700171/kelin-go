package frontend

import (
	"context"
	"net/http"
)

const GroupViewPermissionPath = "/bbs/togroupview.html"

type GroupViewPermissionOutcome string

const (
	GroupViewPermissionReady  GroupViewPermissionOutcome = "READY"
	GroupViewPermissionDenied GroupViewPermissionOutcome = "DENIED"
)

// Modern source emits the current option first; TEXT source does not. Both
// keep every raw definition, including repeated IDs/names. RawName is not the
// showImg projection.
type GroupViewPermissionDefinition struct{ ID, RawName string }

// IndexText is the actual producer's index + kk display result. The frontend
// neither calculates access permissions nor increments/reorders these rows.
type GroupViewPermissionRow struct {
	IndexText, ClassID, URL string
	Name                    *MyFileDisplayContent
}

// Modern POST uses the effective current native URL, including its query,
// because its original aciont typo is retained. TEXT uses a real GET action.
// Fields preserve action/siteid/classid order: class for GET, search for POST.
// Native csrf replaces the old credential SID field on POST only. TEXT GET
// has no CSRF token; the real provider owns cookie/session admission.
type GroupViewPermissionSearch struct {
	ActionURL, Method string
	HiddenFields      []NativeHiddenField
}

type GroupViewPermissionList struct {
	Subtitle                        *MyFileDisplayContent
	CurrentToID, CurrentToIDNameRaw string
	CurrentIdentity                 *MyFileDisplayContent
	Definitions                     []GroupViewPermissionDefinition
	DefinitionsNull                 bool
	Search                          GroupViewPermissionSearch
	LinkTOP, LinkURL                *HomepageContent
	Rows                            []GroupViewPermissionRow
	RowsNull                        bool
	UpURL, HomeURL                  string
	// Original TEXT GetVS display. Nil with confirmation means an actually
	// empty formatter result, not an invented switch or an unavailable route.
	VersionSwitch          *HomepageContent
	VersionSwitchConfirmed bool
}

type GroupViewPermissionView struct {
	PageContext
	SourceVersion string
	Outcome       GroupViewPermissionOutcome
	// Only a real producer-supplied public denial message; not source ERROR.
	Message                  string
	OriginalDisplayConfirmed bool
	List                     *GroupViewPermissionList
	// The source writes ERROR after the default body, but custom ShowWEB_view
	// ends the response before that write. It is never a computed success.
	Error        *HomepageContent
	CustomLayout *NativePageLayout
}

type GroupViewPermissionResult struct {
	Status      int
	View        GroupViewPermissionView
	SetCookies  []string
	RedirectURL string
	// An actual producer-owned early Response.End, not a pending placeholder.
	Ended bool
}

// Both methods are required before exposing the original searchable form.
// Submit is the original POST search, never a permission-changing operation.
// The real parser owns duplicate/query/form precedence and all authorization.
type GroupViewPermissionPageService interface {
	LoadGroupViewPermissionPage(context.Context, *http.Request) (GroupViewPermissionResult, error)
	SubmitGroupViewPermissionPage(context.Context, *http.Request) (GroupViewPermissionResult, error)
}
