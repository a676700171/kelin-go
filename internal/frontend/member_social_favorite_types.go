package frontend

import (
	"context"
	"net/http"
)

type MemberSocialKind string
type MemberFavoriteKind string

const (
	MemberSocialList           MemberSocialKind   = "LIST"
	MemberSocialRemark         MemberSocialKind   = "REMARK"
	MemberSocialDelete         MemberSocialKind   = "DELETE"
	MemberFavoriteOverview     MemberFavoriteKind = "OVERVIEW"
	MemberFavoriteList         MemberFavoriteKind = "LIST"
	MemberFavoriteAdd          MemberFavoriteKind = "ADD"
	MemberFavoriteMove         MemberFavoriteKind = "MOVE"
	MemberFavoriteDelete       MemberFavoriteKind = "DELETE"
	MemberSocialStylesheetPath                    = "/Template/unified/kelin-member-social-favorites.css"
)

type MemberSocialOutcome string
type MemberFavoriteOutcome = MemberSocialOutcome

const (
	MemberSocialReady     MemberSocialOutcome = "READY"
	MemberSocialConfirm   MemberSocialOutcome = "CONFIRM"
	MemberSocialSucceeded MemberSocialOutcome = "OK"
	MemberSocialAdded     MemberSocialOutcome = "ADDOK"
	MemberSocialInvalid   MemberSocialOutcome = "INVALID"
	MemberSocialDenied    MemberSocialOutcome = "DENIED"
	MemberSocialPending   MemberSocialOutcome = "PENDING"
)

// Actual owner admission and storage receipts are produced by the backend,
// never inferred from SID, a rendered link, or an action string.
type MemberSocialAdmission struct {
	OwnerUserID string
	Granted     bool
}
type MemberSocialReceipt struct {
	OwnerUserID, Operation, RecordID, FromTypeID, ToTypeID string
	Committed, ReadBackVerified                            bool
}
type MemberSocialFeedback struct{ Info, Text string }
type MemberSocialSearch struct {
	Key          string
	HiddenFields []NativeHiddenField
}
type MemberSocialRemarkForm struct {
	Remark       string
	HiddenFields []NativeHiddenField
}
type MemberSocialDeleteConfirmation struct {
	ActionURL, Operation string
	HiddenFields         []NativeHiddenField
}
type MemberSocialPageJump struct {
	ActionURL, PageLabel, SubmitLabel string
	HiddenFields                      []NativeHiddenField
}
type MemberSocialPager struct {
	Summary string
	Links   []BookListLink
	Jump    *MemberSocialPageJump
}
type MemberSocialRow struct {
	ID, IndexText, TargetUserID, Nickname, Remark, Date string
	Profile, Message                                    BookListLink
	Delete, RemarkLink                                  *BookListLink
}
type MemberFavoriteItem struct {
	ID, IndexText, Title, URL, Date string
	Move, Delete                    *BookListLink
}
type MemberFavoriteCategory struct {
	ID, Title string
	Link      BookListLink
}
type MemberFavoriteOption struct {
	Value, Label string
	Selected     bool
}
type MemberFavoriteAddForm struct {
	Title, URL   string
	Options      []MemberFavoriteOption
	HiddenFields []NativeHiddenField
}
type MemberFavoriteMoveForm struct {
	Options      []MemberFavoriteOption
	HiddenFields []NativeHiddenField
}

type MemberSocialBaseView struct {
	PageContext
	Outcome                         MemberSocialOutcome
	Admission                       *MemberSocialAdmission
	RecordID, OriginalPage, BackURL string
	Variant                         string // HTML or TEXT, both rendered as dynamic HTML.
	Feedback                        MemberSocialFeedback
	Receipt                         *MemberSocialReceipt
	TopPager, BottomPager           *MemberSocialPager
	SourceReturn, Home              BookListLink
	CustomLayout                    *NativePageLayout
}
type MemberSocialView struct {
	MemberSocialBaseView
	Kind         MemberSocialKind
	FriendType   string // Original 0/1/2/4/5, not frontend role or permission.
	Search       *MemberSocialSearch
	Rows         []MemberSocialRow
	RowsNull     bool
	RemarkForm   *MemberSocialRemarkForm
	Confirmation *MemberSocialDeleteConfirmation
	Clear        *BookListLink
}
type MemberFavoriteView struct {
	MemberSocialBaseView
	Kind                                        MemberFavoriteKind
	FavTypeID, ToFavTypeID, Title               string
	RecentItems, Items                          []MemberFavoriteItem
	RowsNull, CategoriesNull                    bool
	Categories                                  []MemberFavoriteCategory
	DefaultCategory, Add, AddCategory, Overview BookListLink
	ListForm                                    *MemberSocialSearch
	AddForm                                     *MemberFavoriteAddForm
	MoveForm                                    *MemberFavoriteMoveForm
	Confirmation                                *MemberSocialDeleteConfirmation
	Clear                                       *BookListLink
}
type MemberSocialResult struct {
	Status      int
	View        MemberSocialView
	SetCookies  []string
	RedirectURL string
}
type MemberFavoriteResult struct {
	Status      int
	View        MemberFavoriteView
	SetCookies  []string
	RedirectURL string
}

// Requests are delegated intact once. Backend owns original filtering, target
// lookup, owner rights, cookie/session CSRF, limits and write/read-back effects.
type MemberSocialPageService interface {
	LoadMemberSocialPage(context.Context, *http.Request, MemberSocialKind) (MemberSocialResult, error)
	SubmitMemberSocialPage(context.Context, *http.Request, MemberSocialKind) (MemberSocialResult, error)
}
type MemberFavoritePageService interface {
	LoadMemberFavoritePage(context.Context, *http.Request, MemberFavoriteKind) (MemberFavoriteResult, error)
	SubmitMemberFavoritePage(context.Context, *http.Request, MemberFavoriteKind) (MemberFavoriteResult, error)
}
