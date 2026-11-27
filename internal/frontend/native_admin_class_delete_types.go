package frontend

import (
	"context"
	"net/http"
)

// Resolve owns the original admission, selected class and real deletion. The
// frontend receives the original request once and never parses or executes it.
type AdminClassDeletePageService interface {
	ResolveAdminClassDeletePage(context.Context, *http.Request) (AdminClassDeletePageResult, error)
}

type AdminClassDeletePageResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	View        AdminClassDeletePageView
	Gate        *AdminClassDeleteGateView
}

type AdminClassDeleteLink struct{ URL string }

type AdminClassDeletePageView struct {
	PageContext
	CustomLayout                              *NativePageLayout
	SiteID, ClassID, UserID, SID              string
	SourceVersion, Lang                       string
	ID, LPage, Action, Info                   string
	SelectedClassID, ParentClassID, ClassName string
	AdmissionConfirmed, DisplayConfirmed      bool
	SelectedConfirmed                         bool
	DeletionAttemptConfirmed                  bool
	DeletionConfirmed                         bool
	Error                                     *HomepageContent
	Confirm, Return                           AdminClassDeleteLink
}

type AdminClassDeleteGateState string

const (
	AdminClassDeletePasswordRequired AdminClassDeleteGateState = "password-required"
	AdminClassDeletePasswordRejected AdminClassDeleteGateState = "password-rejected"
	AdminClassDeleteAccessDenied     AdminClassDeleteGateState = "access-denied"
)

// Standalone real gates are exclusive with the zero normal/private View.
type AdminClassDeleteGateView struct {
	PageContext
	CustomLayout  *NativePageLayout
	State         AdminClassDeleteGateState
	SourceVersion string
	Confirmed     bool
	Message       *HomepageContent
	Password      *MemberPasswordPrompt
	Home, Return  AdminClassDeleteLink
}
