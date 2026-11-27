package frontend

import (
	"context"
	"net/http"
)

type MemberFavoriteCategoryKind string
type MemberFavoriteCategoryOutcome string

const (
	MemberFavoriteCategoryAdmin          MemberFavoriteCategoryKind    = "ADMIN"
	MemberFavoriteCategoryModify         MemberFavoriteCategoryKind    = "MODIFY"
	MemberFavoriteCategoryDelete         MemberFavoriteCategoryKind    = "DELETE"
	MemberFavoriteCategoryReady          MemberFavoriteCategoryOutcome = "READY"
	MemberFavoriteCategoryConfirm        MemberFavoriteCategoryOutcome = "CONFIRM"
	MemberFavoriteCategoryAdded          MemberFavoriteCategoryOutcome = "ADDOK"
	MemberFavoriteCategoryModified       MemberFavoriteCategoryOutcome = "MODOK"
	MemberFavoriteCategoryDeleted        MemberFavoriteCategoryOutcome = "OK"
	MemberFavoriteCategoryInvalid        MemberFavoriteCategoryOutcome = "INVALID"
	MemberFavoriteCategoryDenied         MemberFavoriteCategoryOutcome = "DENIED"
	MemberFavoriteCategoryPending        MemberFavoriteCategoryOutcome = "PENDING"
	MemberFavoriteCategoryStylesheetPath                               = "/Template/unified/kelin-member-favorite-categories.css"
)

type MemberFavoriteCategoryForm struct {
	SubjectName, OrderNum string
	HiddenFields          []NativeHiddenField
}
type MemberFavoriteCategoryRow struct {
	ID, SubjectName, OrderNum string
	Modify, Delete            BookListLink
}
type MemberFavoriteCategoryView struct {
	PageContext
	Kind                                                  MemberFavoriteCategoryKind
	Outcome                                               MemberFavoriteCategoryOutcome
	Admission                                             *MemberSocialAdmission
	Receipt                                               *MemberSocialReceipt
	CategoryID, OriginalPage, FavTypeID, BackURL, Variant string
	Feedback                                              MemberSocialFeedback
	ErrorText                                             string // Actual original ERROR display, not backend exceptions.
	Form                                                  *MemberFavoriteCategoryForm
	Rows                                                  []MemberFavoriteCategoryRow
	RowsNull                                              bool
	Confirmation                                          *MemberSocialDeleteConfirmation
	Clear                                                 *BookListLink
	SourceReturn, Overview, Home                          BookListLink
	CustomLayout                                          *NativePageLayout
}
type MemberFavoriteCategoryResult struct {
	Status      int
	View        MemberFavoriteCategoryView
	SetCookies  []string
	RedirectURL string
}

// A separate additive service; the sealed social/favorite ABI is unchanged.
// Backend owns real category CRUD, sorting, owner/session admission, CSRF and
// actual commit/read-back receipts. No category mutation is inferred by UI.
type MemberFavoriteCategoryPageService interface {
	LoadMemberFavoriteCategoryPage(context.Context, *http.Request, MemberFavoriteCategoryKind) (MemberFavoriteCategoryResult, error)
	SubmitMemberFavoriteCategoryPage(context.Context, *http.Request, MemberFavoriteCategoryKind) (MemberFavoriteCategoryResult, error)
}
