package frontend

import (
	"context"
	"net/http"
)

const (
	MemberMessageListPath       = "/bbs/messagelist.html"
	MemberMessageComposePath    = "/bbs/messagelist_add.html"
	MemberMessageDetailPath     = "/bbs/messagelist_view.html"
	MemberMessageDeletePath     = "/bbs/messagelist_del.html"
	MemberMessageStylesheetPath = "/Template/unified/kelin-member-messages.css"
	MemberMessageAssetPath      = "/Template/unified/member-message/"
)

type MemberMessageKind string

const (
	MemberMessageListKind    MemberMessageKind = "LIST"
	MemberMessageComposeKind MemberMessageKind = "COMPOSE"
	MemberMessageDetailKind  MemberMessageKind = "DETAIL"
	MemberMessageDeleteKind  MemberMessageKind = "DELETE"
)

type MemberMessageOutcome string

const (
	MemberMessageReady          MemberMessageOutcome = "READY"
	MemberMessageFormReady      MemberMessageOutcome = "FORM"
	MemberMessageConfirm        MemberMessageOutcome = "CONFIRM"
	MemberMessageOK             MemberMessageOutcome = "OK"
	MemberMessageRepeat         MemberMessageOutcome = "REPEAT"
	MemberMessageRequired       MemberMessageOutcome = "NULL"
	MemberMessageWaiting        MemberMessageOutcome = "WAITING"
	MemberMessagePasswordError  MemberMessageOutcome = "PWERROR"
	MemberMessageBatchLimit     MemberMessageOutcome = "MAX1"
	MemberMessageDailyLimit     MemberMessageOutcome = "MAX"
	MemberMessageLocked         MemberMessageOutcome = "LOCK"
	MemberMessageAllDenied      MemberMessageOutcome = "ALLERR"
	MemberMessageDenied         MemberMessageOutcome = "DENIED"
	MemberMessageNotFound       MemberMessageOutcome = "NOT_FOUND"
	MemberMessagePending        MemberMessageOutcome = "PENDING"
	MemberMessageReviewRequired MemberMessageOutcome = "REVIEW_REQUIRED"
)

type MemberMessageRowsState string

const (
	MemberMessageRecords MemberMessageRowsState = "RECORDS"
	MemberMessageEmpty   MemberMessageRowsState = "EMPTY"
)

type MemberMessageLink struct {
	Key, Label, URL, PendingReason string
}

type MemberMessageTab struct {
	MemberMessageLink
	Selected bool
}

type MemberMessageImage struct{ URL, Alt string }

type MemberMessageRow struct {
	ID, Nickname, Title, Date, URL string
	Unread                         bool
	Avatar                         MemberMessageImage
}

type MemberMessageSearchForm struct {
	ActionURL, Key, Placeholder string
	HiddenFields                []NativeHiddenField
}

type MemberMessageList struct {
	Types, IsSystem, BoxTitle, Total string
	Tabs                             []MemberMessageTab
	Search                           *MemberMessageSearchForm
	SystemNotice                     *MemberMessageRow
	RowsState                        MemberMessageRowsState
	Rows                             []MemberMessageRow
	EmptyMessage                     string
	PageLinks                        []MemberMessageLink
	Pagination                       *MemberMessagePagination
	PaginationFallbackText           string
	SendLink, ClearLink              *MemberMessageLink
}

// HiddenFields are the backend's complete request admission, including the
// original context and independent CSRF. Never infer actor/recipient or tokens.
type MemberMessageForm struct {
	ActionURL                  string
	HiddenFields               []NativeHiddenField
	Recipients, Content, Title string
	NeedPassword               bool
	Reply                      bool
}

type MemberMessageCompose struct {
	Imports []MemberMessageLink
	Form    *MemberMessageForm
}

// ContentHTML is a Go-converted fragment, still checked by the existing inert
// fragment sanitizer. Direction/selected/online are confirmed backend data.
type MemberMessageChatRow struct {
	ID, Date, ContentHTML string
	Outgoing, Selected    bool
	Avatar                MemberMessageImage
	ProfileLink           MemberMessageLink
}

type MemberMessageDetail struct {
	ID, PeerID, PeerNickname string
	Online                   bool
	BackLink, RefreshLink    MemberMessageLink
	ReplyForm                *MemberMessageForm
	ReplyPendingReason       string
	RowsState                MemberMessageRowsState
	Rows                     []MemberMessageChatRow
	ConversationHTML         string
	EmptyMessage             string
	DeleteLinks, ViewLinks   []MemberMessageLink
}

// The original deletion page confirms via a GET link (action=go + operation).
// A backend that admits native POST can keep the same single original visual
// control using Method="POST" and real hidden context/CSRF; no invented action.
type MemberMessageConfirmation struct {
	Method, ActionURL, Label string
	HiddenFields             []NativeHiddenField
}

type MemberMessageDelete struct {
	Operation    string // del, delall, delother only.
	Confirmation *MemberMessageConfirmation
}

// A rendered OK requires this explicit backend write-and-readback receipt.
// Message is the original truthful outcome; rendering never creates success.
type MemberMessageReceipt struct {
	Operation, Message                string
	WriteConfirmed, ReadbackConfirmed bool
	Continue                          *MemberMessageLink
}

type MemberMessageView struct {
	PageContext
	Kind            MemberMessageKind
	Outcome         MemberMessageOutcome
	Message         string
	List            *MemberMessageList
	Compose         *MemberMessageCompose
	Detail          *MemberMessageDetail
	Delete          *MemberMessageDelete
	Receipt         *MemberMessageReceipt
	PasswordPrompt  *MemberPasswordPrompt
	Terminal        *MemberMessageTerminal
	Diagnostic      *MemberMessageDiagnostic
	ReturnLinks     []MemberMessageLink
	TopAd, BottomAd *BookListFragment
	CustomLayout    *NativePageLayout
}

type MemberMessageResult struct {
	Status         int
	View           MemberMessageView
	SetCookies     []string
	RedirectURL    string
	RefreshSeconds int
	RefreshURL     string
}

// Both capabilities are required. Load is not declared read-only: original
// list save/read-mark/confirmation GET branches remain the backend's decision.
// Complete requests, sessions, ownership, nonce/CSRF and storage stay backend.
type MemberMessagePageService interface {
	LoadMemberMessagePage(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error)
	SubmitMemberMessagePage(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error)
}
