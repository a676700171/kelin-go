package frontend

import (
	"context"
	"net/http"
)

type GamesChatPage string

const (
	GamesChatConversation GamesChatPage = "book_re"
	GamesChatLocalList    GamesChatPage = "admin_userlistWAP"
	GamesChatGlobalList   GamesChatPage = "admin_userlistWAP00"
	GamesChatLocalDelete  GamesChatPage = "admin_WAPdel"
	GamesChatGlobalDelete GamesChatPage = "admin_WAPdel00"
)

// Bound attests an actual native route/service binding, never authorization.
// Pending controls remain visible and forms retain every original field.
type GamesChatControl struct {
	URL, UnavailableReason string
	Bound                  bool
}

type GamesChatRow struct {
	ID, GameID, GameName, UserID, Time string
	Game, User                         GamesChatControl
	Nickname, Content                  *HomepageContent
}

type GamesChatConversationData struct {
	GameID, GameName, LPage string
	// Original Source1 display values, not identity or permission evidence.
	Position, Random, UserID string
	// Backend's HttpUtility-equivalent encoded value after relative ASPX to
	// root-relative native path migration, NOT the original ASPX encoded bytes.
	// It still contains actoin, and is not re-encoded by this display layer.
	EncodedBackURL string
	Form           GamesChatControl
	ListNull       bool
	Rows           []GamesChatRow
}

type GamesChatAdminRow struct {
	ID, SiteID, GameName, UserID, Time, Ordinal, IsCheck string
	Review, Delete                                       GamesChatControl
	Nickname, Content                                    *HomepageContent
}

type GamesChatListData struct {
	ClassName                                     *HomepageContent
	Key, GameName, ToSiteID, IsCheck, CurrentPage string
	Form                                          GamesChatControl
	ListNull                                      bool
	Rows                                          []GamesChatAdminRow
}

type GamesChatDeleteData struct {
	ID, ToSiteID, CurrentPage string
	// Optional migrated definition for an original nonempty, non-OK INFO
	// containing markup; nil renders Info as safe text, not raw HTML.
	InfoContent *HomepageContent
}

type GamesChatView struct {
	PageContext
	Page                                       GamesChatPage
	SourceVersion, Title, Info, WaitingSeconds string
	// These attest real backend resolution, including denial/error outcomes.
	// They do not mean that a guest/member/admin is allowed to mutate anything.
	AdmissionConfirmed, DisplayConfirmed, InfoConfirmed, PermissionConfirmed bool
	MutationCommitted                                                        bool
	Error, LinkTop, Pagination, GetVS                                        *HomepageContent
	// Whole-body native DOM/value projection, exclusive with fragment slots.
	// Backend performs the original conversion once on the same request state.
	ConvertedBody *HomepageContent
	Links         map[string]GamesChatControl
	Conversation  *GamesChatConversationData
	List          *GamesChatListData
	Deletion      *GamesChatDeleteData
}

type GamesChatResult struct {
	View        GamesChatView
	Status      int
	SetCookies  []string
	RedirectURL string
	// Conversation: actual filtered Page_Load action class/add, for GET or POST.
	// Global self-POST: actual original merge/effective admin action. Neither
	// raw action query nor the aciont defect establishes dispatch precedence.
	ActionResolutionConfirmed bool
	EffectiveAction           string
}

type GamesChatPostCommand struct {
	SiteID, ClassID, SID, Action, GameID, Content  string
	LPage, EncodedBackURL, SubmitName, SubmitValue string
	// Detailed distinguishes the Book_Re lpage/backurl pair from inline game
	// forms such as sealed waBao (neither field exists there).
	Detailed, SubmitPresent bool
}

type GamesChatLocalSearchCommand struct {
	SiteID, SID, Action, Key, GameName string
}

type GamesChatGlobalSearchCommand struct {
	SiteID, SID, Action, ToSiteID, IsCheck, GameName, Key, SubmitValue string
	SubmitPresent                                                      bool
}

type GamesChatAdminCommand struct {
	Page                                                      GamesChatPage
	SiteID, ClassID, Action, ID, State, ToSiteID, CurrentPage string
	IDPresent, StatePresent, ToSiteIDPresent                  bool
}

// The backend owns original missing CodeBehind semantics: query/body precedence,
// site/row scope, identity/admission, permission, DBNull, UBB/content migration,
// ordinal/time formatting, throttling, moderation, deletion, commit and cookies.
// No legacy HTTP proxy, C# execution, sample service or success stub belongs here.
type GamesChatConversationService interface {
	LoadGamesChatPage(context.Context, *http.Request, GamesChatPage) (GamesChatResult, error)
	PostGamesChat(context.Context, *http.Request, GamesChatPostCommand) (GamesChatResult, error)
}

type GamesChatPageService interface {
	GamesChatConversationService
	QueryGamesChatLocal(context.Context, *http.Request, GamesChatLocalSearchCommand) (GamesChatResult, error)
	// Resolve the original self-POST query/body action before executing anything.
	// Search alone is read-only; if original resolution yields a list mutation,
	// the backend must use the real authorization/commit path and attest it.
	QueryGamesChatGlobal(context.Context, *http.Request, GamesChatGlobalSearchCommand) (GamesChatResult, error)
	MutateGamesChatAdmin(context.Context, *http.Request, GamesChatAdminCommand) (GamesChatResult, error)
}
