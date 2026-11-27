package frontend

import (
	"context"
	"net/http"
)

const (
	AdminOwnerRenamePath           = "/admin/modifyusername00.html"
	AdminOwnerRenameStylesheetPath = "/Template/unified/kelin-admin-owner-rename.css"
	AdminOwnerRenameVersion        = "20261117-original-owner-rename-v1"
)

type AdminOwnerRenameOutcome string

const (
	AdminOwnerRenameFormReady        AdminOwnerRenameOutcome = "FORM"
	AdminOwnerRenameUpdated          AdminOwnerRenameOutcome = "OK"
	AdminOwnerRenamePasswordRequired AdminOwnerRenameOutcome = "PASSWORD_REQUIRED"
	AdminOwnerRenamePasswordRejected AdminOwnerRenameOutcome = "PASSWORD_REJECTED"
	AdminOwnerRenameScopeDenied      AdminOwnerRenameOutcome = "SCOPE_DENIED"
	AdminOwnerRenameDenied           AdminOwnerRenameOutcome = "DENIED"
	AdminOwnerRenamePending          AdminOwnerRenameOutcome = "PENDING"
	AdminOwnerRenameReviewRequired   AdminOwnerRenameOutcome = "REVIEW_REQUIRED"
)

// Non-nil is explicit backend admission. Par0 is the actual authenticated
// owner's username or this filtered submission, never the edited target user.
// Empty/space/non-English values are presentation data, not validation errors.
type AdminOwnerRenameForm struct {
	Par0, CSRF string
}

// The actual password gate issues this prompt. No password, SID, user/target
// ID or role is carried by the view; gate submissions contain no gomod action.
type AdminOwnerRenamePasswordPrompt struct {
	CSRF, ClientIP  string
	ShowDisableHint bool
}

// This is a truthful two-command receipt, not a frontend success assumption.
// A later failed counter update does not erase an earlier confirmed user write.
type AdminOwnerRenameReceipt struct {
	Attempted, Complete         bool
	ConfirmedCommands           int
	UserMatched, CounterMatched int64
}

type AdminOwnerRenameView struct {
	PageContext
	Outcome        AdminOwnerRenameOutcome
	Message        string
	Form           *AdminOwnerRenameForm
	PasswordPrompt *AdminOwnerRenamePasswordPrompt
	Receipt        *AdminOwnerRenameReceipt
	ReturnURL      string
	CustomLayout   *NativePageLayout
}

type AdminOwnerRenameResult struct {
	Status      int
	View        AdminOwnerRenameView
	SetCookies  []string
	RedirectURL string
}

// These services own the real request parser, session/member admission, exact
// 00/1000/deployment scope, password gate, CSRF, ordered writes and safe return
// capability. The renderer neither repeats those rules nor invents URLs.
type AdminOwnerRenamePageService interface {
	LoadAdminOwnerRenamePage(context.Context, *http.Request) (AdminOwnerRenameResult, error)
}

type AdminOwnerRenameSubmitService interface {
	SubmitAdminOwnerRenamePage(context.Context, *http.Request) (AdminOwnerRenameResult, error)
}
