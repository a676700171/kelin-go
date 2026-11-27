package frontend

import (
	"context"
	"net/http"
)

const (
	BookViewPath           = "/bbs/view.html"
	BookViewStylesheetPath = "/Template/unified/kelin-book-view.css"
	BookViewScriptPath     = "/Template/unified/kelin-book-view.js"
)

type BookViewOutcome string

const (
	BookViewReady    BookViewOutcome = "READY"
	BookViewDenied   BookViewOutcome = "DENIED"
	BookViewLocked   BookViewOutcome = "LOCKED"
	BookViewConfirm  BookViewOutcome = "CONFIRM"
	BookViewPending  BookViewOutcome = "PENDING"
	BookViewNotFound BookViewOutcome = "NOT_FOUND"
)

// HTML is already converted by a Go producer. The renderer still validates a
// strict inert rich-content allowlist; this is not a trusted template.HTML slot.
type BookViewContent struct{ HTML string }

type BookViewField struct {
	Key, Label, Text string
	Link             *BookListLink
}

type BookViewImage struct{ URL, Alt string }

type BookViewAuthor struct {
	ID, Nickname, Color, Signature string
	Avatar                         *BookViewImage
	Icons                          []BookViewImage
	Fields                         []BookViewField
	Links                          []BookListLink
}

type BookViewReply struct {
	ID, Floor, Date, Reward string
	Author                  BookViewAuthor
	Content                 *BookViewContent
	Attachments             *BookListLink
	Actions                 []BookListLink
}

type BookViewReplyState string

const (
	BookViewRepliesRecords BookViewReplyState = "RECORDS"
	BookViewRepliesEmpty   BookViewReplyState = "EMPTY"
	BookViewRepliesPending BookViewReplyState = "PENDING"
)

type BookViewVoteOption struct {
	ID, Sequence, Title, Count string
	Action                     BookListLink
}

type BookViewVote struct {
	Title, Message string
	Options        []BookViewVoteOption
}

// A form is rendered only when the complete native action is implemented.
// Policy, canonical SID, CSRF and all hidden values belong to the backend.
type BookViewForm struct {
	ActionURL, SubmitLabel, Message string
	Hidden                          map[string]string
	ContentLabel, SecretLabel       string
	SendMessageLabel                string
	Tools                           []BookListLink
}

type BookViewView struct {
	PageContext
	Outcome                                    BookViewOutcome
	Message, ID, Title, Date, Views, ClassName string
	ClassLink                                  *BookListLink
	Metadata                                   []BookViewField
	Body                                       *BookViewContent
	BodyLinks                                  []BookListLink
	Author                                     *BookViewAuthor
	AuthorPendingReason                        string
	Vote                                       *BookViewVote
	LockReason                                 string
	LockMore                                   *BookListLink
	Actions, PreviousNext                      []BookListLink
	ReplyForm                                  *BookViewForm
	QuickReply                                 *BookViewQuickReply
	ReplyPendingReason                         string
	ReplyState                                 BookViewReplyState
	Replies                                    []BookViewReply
	ReplyMessage, ReplySummary                 string
	ReplyPageLinks, ReplyTools                 []BookListLink
	Confirmation                               *BookViewForm
	ReturnLinks                                []BookListLink
	TopAd, BottomAd, FooterNote                *BookListFragment
	DownNavigation                             *BookListFragment
	CustomLayout                               *NativePageLayout
}

type BookViewResult struct {
	Status      int
	View        BookViewView
	SetCookies  []string
	RedirectURL string
}

type BookViewPageService interface {
	LoadBookViewPage(context.Context, *http.Request) (BookViewResult, error)
}

// Optional native POST capability. Its presence alone never enables a form:
// the corresponding view must also contain a fully admitted native form.
type BookViewSubmitService interface {
	SubmitBookViewPage(context.Context, *http.Request) (BookViewResult, error)
}
