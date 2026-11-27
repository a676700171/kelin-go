package frontend

import (
	"context"
	"net/http"
)

type HorsePageKind string

const (
	HorseIndex   HorsePageKind = "index"
	HorseDoit    HorsePageKind = "doit"
	HorseHistory HorsePageKind = "history"
	HorseBets    HorsePageKind = "book_list"
	HorseInfo    HorsePageKind = "info"
	HorseConfig  HorsePageKind = "classconfigall"
)

type HorsePendingReason string

const (
	HorseOwnerMissing         HorsePendingReason = "NATIVE_OWNER_MISSING"
	HorseOperationUnavailable HorsePendingReason = "BACKEND_OPERATION_UNAVAILABLE"
)

type HorseBinding struct {
	Bound         bool
	PendingReason HorsePendingReason
}

type HorseLink struct {
	HorseBinding
	URL string
}

// Scalars retain the actual source representation; the frontend never performs
// game arithmetic or interprets an INFO string as database readback evidence.
type HorseOutcome struct {
	Info             string
	SuccessConfirmed bool
}

type HorseChatRow struct {
	GameID, GameName, UserID, Time string
	Nickname, Content              *HomepageContent
	Game, User                     HorseLink
}

type HorseLastDraw struct {
	PeriodID, Result, Number, WinAllMoney string
	Winners                               HorseLink
}

type HorseIndexPage struct {
	Balance, TodayTimes, TodayMoney, PeriodID, LeftTime, Refresh, BankBackURL string
	Odds                                                                      [6]string
	PeriodBets                                                                [6]string
	Enter                                                                     [6]HorseLink
	Last                                                                      *HorseLastDraw
	ShowChat                                                                  int
	ChatRows                                                                  []HorseChatRow
	ChatForm                                                                  HorseBinding
	ChatListConfirmed, IsManager, ManagerConfirmed                            bool
	AdTop, AdDown                                                             *HomepageContent
	Bank, Mine, History, RefreshLink, CurrentBets, Rules, ChatMore            HorseLink
	WinnerRank, MoneyRank, Config, Clear, Center, Home                        HorseLink
}

type HorseDoitPage struct {
	HorseOutcome
	Balance, LeftTime, Choice, PeriodID, Min, Max, Percent, WaitSeconds string
	ChoiceConfirmed                                                     bool
	Form                                                                HorseBinding
	SuccessReturn, Return, Home                                         HorseLink
}

type HorseHistoryRow struct {
	PeriodID, Result, Number string
	Record                   HorseLink
}

type HorseHistoryPage struct {
	Rows           []HorseHistoryRow
	ListConfirmed  bool
	Pagination     *HomepageContent
	Return, Center HorseLink
}

type HorseBetRow struct {
	Number, PeriodID, UserID, TypesName, Money, GetMoney string
	State                                                int
	Nickname                                             *HomepageContent
	User                                                 HorseLink
}

type HorseBetsPage struct {
	ToUserID, ToID, ToWin string
	Rows                  []HorseBetRow
	ListConfirmed         bool
	Pagination            *HomepageContent
	Form                  HorseBinding
	Return, Center        HorseLink
}

type HorseInfoPage struct {
	Minutes, Percent, Min, Max, TimesLimit, MoneyLimit string
	Return, Home                                       HorseLink
}

type HorseConfigPage struct {
	HorseOutcome
	Parameters [13]string
	BackType   string
	CheckAll   *string
	Form       HorseBinding
	Return     HorseLink
}

// Exactly one page payload is present. Only SourceVersion == "1" selects the
// original TEXT branch; all other qualified source values select the full else.
type HorsePageView struct {
	PageContext
	Kind                                 HorsePageKind
	SourceVersion, UserID, MoneyName     string
	Position                             string
	AdmissionConfirmed, DisplayConfirmed bool
	Error, VersionSwitch                 *HomepageContent
	VersionSwitchConfirmed               bool
	CustomLayout                         *NativePageLayout
	Index                                *HorseIndexPage
	Doit                                 *HorseDoitPage
	History                              *HorseHistoryPage
	Bets                                 *HorseBetsPage
	Info                                 *HorseInfoPage
	Config                               *HorseConfigPage
	WholeSource                          *HorseWholeSource
}

type HorseTerminalKind string

const (
	HorseTerminalTip      HorseTerminalKind = "SHOW_TIP_INFO"
	HorseTerminalPassword HorseTerminalKind = "SHOW_NEED_PASSWORD"
)

// Captured PageWap password projection, without a submitted credential value.
// Compact ActionURL retains the native transformed query; modern QueryFields
// retain actual ordered source emissions before the separately appended SID.
type HorsePasswordForm struct {
	ActionURL       string
	QueryFields     []NativeHiddenField
	ClientIP        string
	ShowDisableHint bool
}

// This is an actual terminating PageWap projection, never Error-in-game or a
// fabricated authorization grant. Which producer branch reaches it is owned
// and proven by the backend; the frontend does not choose a gate from a role.
type HorseTerminalView struct {
	PageContext
	Page                          HorsePageKind
	Kind                          HorseTerminalKind
	SourceVersion                 string
	Content                       *HomepageContent
	Back, Home                    HorseLink
	Password                      *HorsePasswordForm
	TerminalConfirmed             bool
	OriginalPresentationConfirmed bool
	CustomLayout                  *NativePageLayout
	CustomPasswordShell           *HorsePasswordShellSource
}

type HorsePageResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	View        HorsePageView
	Terminal    *HorseTerminalView
}

// Fixed native routes call once with the identical request pointer/context.
// The service owns raw parsing, admission, password continuation, draws, GET
// action=del, wagering, debit/payout, configuration, persistence and cookies.
type HorsePageService interface {
	ResolveHorsePage(context.Context, *http.Request, HorsePageKind) (HorsePageResult, error)
	ConvertHorseWholeBody(context.Context, HorsePageKind, PageContext, string) (*HomepageContent, error)
}

// Raw slots are original pre-ToWML captures, never response HTML. Their null
// shape and source order bind to the native ledger from the SAME request lease.
type HorseRawChat struct{ Nickname, Content *string }

type HorseRawIndex struct {
	AdTop, AdDown *string
	Chats         []HorseRawChat
}

type HorseRawHistory struct{ Error, Pagination *string }

type HorseRawBets struct {
	Error, Pagination *string
	Nicknames         []*string
}

type HorseWholeSource struct {
	SourceConfirmed bool
	Index           *HorseRawIndex
	History         *HorseRawHistory
	Bets            *HorseRawBets
	Info            bool
}

// Source is the exact nonempty ShowWEB_view replacement input from the same
// terminating original request, not reconstructed native HTML.
type HorsePasswordShellSource struct {
	SourceConfirmed bool
	RawInput        string
}

// This projects the COMPLETE actual post-ToWML custom document, including its
// converted body. It is not a HomepageContent fragment or an unconverted shell.
// Template is a migrated Go document with the three shared chrome calls; its
// own one protected main contains the original converted password presentation.
type HorsePasswordShellDocument struct {
	Template string
	Values   map[string]string
	Lists    map[string][]HomepageItem
	// Exact post-ToWML content from the same prepared claim; empty means no Timer.
	// The complete template emits it at its original head position. The frontend
	// does not derive seconds, resolve URLs, or append a SID.
	RefreshContent string
}

// Implemented on the SAME HorsePageService instance only for the actual
// nonempty ShowWEB_view password branch. Claim the prepared complete conversion
// once, binding the original request context/lease, page, complete PageContext
// and exact RawInput. This method must not execute another request or ToWML.
type HorsePasswordShellService interface {
	ConvertHorseCustomPasswordShell(context.Context, HorsePageKind, PageContext, string) (*HorsePasswordShellDocument, error)
}
