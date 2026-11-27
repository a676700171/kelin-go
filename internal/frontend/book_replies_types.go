package frontend

import (
	"context"
	"net/http"
)

const (
	BookRepliesPath           = "/bbs/book_re.html"
	BookRepliesStylesheetPath = "/Template/unified/kelin-book-replies.css"
)

type BookRepliesSort string

const (
	BookRepliesLatest   BookRepliesSort = "LATEST"
	BookRepliesEarliest BookRepliesSort = "EARLIEST"
)

// Rows are already merged and numbered by the real service, including pinned
// displacement. Rendering must not reorder them or derive floors from IDs.
type BookRepliesRow struct {
	BookViewReply
	Pinned bool
}

// A jump is a real GET query. Page and maximum come from the view's verified
// pagination, while all remaining query values come from the native service.
type BookRepliesPageJump struct {
	ActionURL, PageLabel, SubmitLabel string
	Hidden                            map[string]string
}

// Value retains the original face successful-control value. The admitted
// producer supplies both the actual image URL and the literal addubb argument.
type BookRepliesFaceOption struct{ Value, Label, ImageURL, InsertText string }

type BookRepliesSuccessKind string

const (
	BookRepliesSubmitted    BookRepliesSuccessKind = "REPLY_SUBMITTED"
	BookRepliesActionReward BookRepliesSuccessKind = "ACTION_REWARD"
)

type BookRepliesListPresentation string

const (
	BookRepliesListShown  BookRepliesListPresentation = "SHOWN"
	BookRepliesListHidden BookRepliesListPresentation = "HIDDEN"
)

type BookRepliesPasswordState string

const (
	BookRepliesPasswordRequired BookRepliesPasswordState = "REQUIRED"
	BookRepliesPasswordRejected BookRepliesPasswordState = "REJECTED"
)

// Original submission data and credentials stay in the backend session, not
// in hidden fields. This DTO reports the real needPassWordToAdmin gate only.
type BookRepliesPasswordPrompt struct {
	MemberPasswordPrompt
	State   BookRepliesPasswordState
	Message string
}

// Only the actual write tail supplies this terminal success. Message is inert
// text including confirmed reward/audit wording; the renderer derives neither.
type BookRepliesSuccess struct {
	Kind                 BookRepliesSuccessKind
	Message, ContinueURL string
	RefreshSeconds       int
}

// Hidden is produced after real admission, including canonical SID and CSRF.
// Content/Face/notifications may redisplay a rejected submission; secret never does.
type BookRepliesForm struct {
	ActionURL, Title, SubmitLabel, Message               string
	ContentLabel, Content, SecretLabel                   string
	FaceLabel, Face, SendMessageLabel, SendMessage2Label string
	ReplyLabel                                           string
	Hidden                                               map[string]string
	FaceOptions                                          []BookRepliesFaceOption
	SendMessage, SendMessage2                            bool
	Anonymous, ShowAjax                                  bool
	Tools                                                []BookListLink
}

type BookRepliesView struct {
	PageContext
	Outcome                                        BookViewOutcome
	Message, PostID, PostTitle, ClassName          string
	OriginalQueryURL                               string
	Sort                                           BookRepliesSort
	FilterAuthorID, FilterAuthorLabel              string
	State                                          BookViewReplyState
	ReplyMessage, ReplySummary, ReplyPendingReason string
	ReplyForm                                      *BookRepliesForm
	Success                                        *BookRepliesSuccess
	ListPresentation                               BookRepliesListPresentation
	PasswordPrompt                                 *BookRepliesPasswordPrompt
	Page, Pages, Size, Total                       int64
	StoredReplyCount, CountMessage, PageSummary    string
	Rows                                           []BookRepliesRow
	TopToolbar, PageLinks, ReturnLinks             []BookListLink
	PageJump                                       *BookRepliesPageJump
	TopAd, BottomAd, FooterNote, DownNavigation    *BookListFragment
	CustomLayout                                   *NativePageLayout
}

type BookRepliesResult struct {
	Status      int
	View        BookRepliesView
	SetCookies  []string
	RedirectURL string
}

// Load is read-only even when a GET query contains an action.
type BookRepliesPageService interface {
	LoadBookRepliesPage(context.Context, *http.Request) (BookRepliesResult, error)
}

// Presence registers native POST, but never fabricates permission or a form.
// The real producer owns directed reply admission, failures and original returns.
type BookRepliesSubmitService interface {
	SubmitBookRepliesPage(context.Context, *http.Request) (BookRepliesResult, error)
}
