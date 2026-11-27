package httpapp

import (
	"context"
	"kelin-go/internal/repository"
	"net/http"
)

const NativeAdminGlobalForumWebContentPath = "/bbs/admin_userlist.html"
const NativeAdminScopedForumWebContentPath = "/bbs/userlist.html"

type NativeAdminForumWebContentControls struct {
	Check, SiteID, ClassID, TopicID, Keyword string
	RequestClassID                           string
	// RequestSiteID is the request alias echo, not editable TextBox3.
	RequestSiteID                    string
	TransferClassID, TransferTopicID string
	OrderField                       string
	OrderType, Page, PageSize        int
}

// Unavailable commands remain visible original controls, with an explicit
// failure contract. No disabled/deleted control counts as implemented.
type NativeAdminForumWebContentCommandState struct {
	Command, Token string
	Implemented    bool
	PendingReason  string
}

// Qualified means Raw came from the actual read-only KL_OpenCache source,
// including a genuine empty value. Unknown is not a guessed closed default.
type NativeAdminForumWebContentCache struct {
	Qualified bool
	Raw       string
	Enabled   bool
}

type NativeAdminForumWebContentPresentation struct {
	Global                        bool
	SiteID, ActorID               int64
	Page                          repository.NativeAdminForumWebContentPage
	Controls                      NativeAdminForumWebContentControls
	Choices                       repository.NativeAdminForumWebContentChoices
	Cache                         NativeAdminForumWebContentCache
	QueryToken, Message, LoadTime string
	Commands                      []NativeAdminForumWebContentCommandState
}

type NativeAdminForumWebContentPresenter func(NativeAdminForumWebContentPresentation) (string, error)

// Must be bound to the main owner's actual native feature/registration source.
// It implements the original bindData-only CheckFunction("bbs", page) branch.
type NativeAdminForumWebContentFeatureGate func(context.Context, *http.Request, int64, int) error

// Returns the actual original property value, not a cached display label.
type NativeAdminForumWebContentCacheSource func(context.Context, *http.Request, int64) (string, error)

type NativeAdminForumWebContentScopedCommandRequest struct {
	Command, Selection string
	Value              int64
}

type NativeAdminForumWebContentScopedCommandAdmission struct {
	SiteID, ActorID, ActorSiteID, OwnerID int64
	Role, Command                         string
	Value                                 int64
	Index                                 int
	PostID                                int64
}

type NativeAdminForumWebContentScopedCommandEntry struct {
	Index                  int
	PostID, Value, Matched int64
	Attempted, Confirmed   bool
}

type NativeAdminForumWebContentScopedCommandResult struct {
	Entries      []NativeAdminForumWebContentScopedCommandEntry
	Complete     bool
	FailureStage string
	Refreshes    int
}

type NativeAdminForumWebContentScopedCommandAuthorizer interface {
	AuthorizeNativeAdminForumWebContentCommandBatch(context.Context, NativeAdminForumWebContentScopedCommandRequest) (NativeAdminForumWebContentScopedCommandAdmission, error)
	AuthorizeNativeAdminForumWebContentCommandItem(context.Context, int, int64, int64) (NativeAdminForumWebContentScopedCommandAdmission, error)
	RevalidateNativeAdminForumWebContentCommand(context.Context, NativeAdminForumWebContentScopedCommandAdmission) error
}

// A separately owned genuine command adapter implements this seam. It must
// acquire a matched-row command lease, perform full guards and revalidate each
// ordered item immediately before DML; it never handles page HTML or refresh.
type NativeAdminForumWebContentScopedCommandWriter interface {
	NativeAdminForumWebContentCommandPool() repository.NativeAdminDirectPool
	ApplyNativeAdminForumWebContentCommand(context.Context, NativeAdminForumWebContentScopedCommandRequest, NativeAdminForumWebContentScopedCommandAuthorizer) (NativeAdminForumWebContentScopedCommandResult, error)
}

type NativeAdminForumWebContentStore interface {
	List(context.Context, repository.NativeAdminForumWebContentFilter) (repository.NativeAdminForumWebContentPage, error)
	Choices(context.Context, int64, string) (repository.NativeAdminForumWebContentChoices, error)
}
