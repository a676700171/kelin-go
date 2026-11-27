package frontend

import (
	"context"
	"net/http"
)

const (
	BookViewAddPath           = "/bbs/book_view_add.html"
	BookViewAddStylesheetPath = "/Template/unified/kelin-book-view-add.css"
	BookViewAddScriptPath     = "/Template/unified/kelin-book-view-add.js"
)

type BookViewAddOutcome string

const (
	BookViewAddForm    BookViewAddOutcome = "FORM"
	BookViewAddCreated BookViewAddOutcome = "OK"
	BookViewAddInvalid BookViewAddOutcome = "INVALID"
	BookViewAddDenied  BookViewAddOutcome = "DENIED"
	BookViewAddPending BookViewAddOutcome = "PENDING"
)

type BookViewAddOption struct {
	Value, Label string
}

// Upload, optional verification and links are explicit real capabilities.
// Nil capability never becomes a working-looking upload/challenge/URL.
type BookViewAddUpload struct {
	Accept, Hint string
}

type BookViewAddChallenge struct {
	FieldName, Label, Text string
	Image                  *BookViewImage
}

type BookViewAddFormData struct {
	ActionURL string
	// Prefix order is action=gomod, siteid, page, sid, nonempty native csrf.
	// classid is rendered first as the actual select or hidden field, not here.
	HiddenFields                                               []NativeHiddenField
	ClassID, Page, EntryAction                                 string
	ClassOptions, FaceOptions, SubTypeOptions, ViewTypeOptions []BookViewAddOption
	Title, Content, Face, SubType                              string
	Reshow, SendMoney, ViewType, ViewMoney, Width, Height      string
	ShowAdminReshow, NeedPassword, NeedSecret                  bool
	// Optional safe initial rich HTML must have exactly Content as its source.
	// Otherwise Content is redisplayed as escaped text, never trusted HTML.
	EditorHTML          *BookViewContent
	Upload              *BookViewAddUpload
	UploadPendingReason string
	Challenge           *BookViewAddChallenge
	// Provider-formatted fees, policy and original validation messages only.
	Notices                     []BookViewField
	ImageUpload, FriendsProfile BookListLink
}

// Only the real service can issue a Created receipt after completed writes.
// Display strings include the actual reward/currency/experience/review result.
type BookViewAddReceipt struct {
	PostID, Message string
	Details         []string
	Continue        BookListLink
}

type BookViewAddView struct {
	PageContext
	Outcome BookViewAddOutcome
	Message string
	Form    *BookViewAddFormData
	Receipt *BookViewAddReceipt
	// Original six alternative-post/UBB controls in original order.
	// Missing native capabilities must be supplied as labeled pending links.
	Tools        []BookListLink
	ReturnLinks  []BookListLink
	CustomLayout *NativePageLayout
}

type BookViewAddResult struct {
	Status      int
	View        BookViewAddView
	SetCookies  []string
	RedirectURL string
}

type BookViewAddPageService interface {
	LoadBookViewAddPage(context.Context, *http.Request) (BookViewAddResult, error)
}

type BookViewAddSubmitService interface {
	SubmitBookViewAddPage(context.Context, *http.Request) (BookViewAddResult, error)
}
