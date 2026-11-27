package frontend

import (
	"context"
	"net/http"
)

type ClanPageKind string

const (
	ClanIndex         ClanPageKind = "index"
	ClanInfo          ClanPageKind = "info"
	ClanMain          ClanPageKind = "main"
	ClanList          ClanPageKind = "book_list"
	ClanHome          ClanPageKind = "my"
	ClanProfile       ClanPageKind = "myinfo"
	ClanRule          ClanPageKind = "rule"
	ClanApp           ClanPageKind = "app"
	ClanCreate        ClanPageKind = "addclan"
	ClanJoin          ClanPageKind = "joinclan"
	ClanSetup         ClanPageKind = "setclan"
	ClanAdmins        ClanPageKind = "showadmin"
	ClanMembers       ClanPageKind = "user_list"
	ClanRequests      ClanPageKind = "user_join_list"
	ClanDeleteMember  ClanPageKind = "user_del"
	ClanDissolve      ClanPageKind = "user_del_clan"
	ClanQuit          ClanPageKind = "user_out"
	ClanArena         ClanPageKind = "user_pk_list"
	ClanArenaChat     ClanPageKind = "user_pk_chat"
	ClanChat          ClanPageKind = "chat_list"
	ClanPrivateChat   ClanPageKind = "chat_list_add"
	ClanDeleteChat    ClanPageKind = "chat_list_del"
	ClanAttack        ClanPageKind = "attack"
	ClanBuyMembers    ClanPageKind = "buymember"
	ClanBuyPower      ClanPageKind = "buypower"
	ClanBuyAdminPower ClanPageKind = "buypoweradmin"
	ClanConfig        ClanPageKind = "classconfigall"
)

// Bound describes a real route/action binding, never permission or a write result.
type ClanLink struct {
	URL, UnavailableReason string
	Bound                  bool
}

type ClanFormBinding struct {
	URL, CSRF, UnavailableReason string
	Bound                        bool
}

// Original pre-terminal source fragments, NOT a complete page or converted HTML.
// Nil and an existing empty string remain different source states. The real
// same-request body converter owns original UBB/ToWML/native DOM conversion.
type ClanSourceText struct{ Value *string }

type ClanTextDisplay struct {
	Position, VariableSuffix string
	// Original unresolved WML variables have no visible input. Never fabricate
	// unchecked/zero defaults. The backend supplies their actual bound values.
	ConfigChkAll, PurchaseToUserID *string
}

type ClanPageChrome struct {
	AdTop, AdDown, Introduction, DownTip ClanSourceText
	LogoURL                              string
	ShowLogo, ShowIntroduction           bool
}

type ClanClanRow struct {
	ID, Name, MemberCount, MaxMemberCount, Mark string
	Link                                        ClanLink
}

type ClanMemberRow struct {
	ID, UserID, ClanID, ClanName, Mark, Ordinal, JoinDate string
	RequestTime                                           string
	Nickname, Remark, RequestMessage                      ClanSourceText
	IsFounder                                             bool
	Profile, Delete, Approve, Ignore, Attack              ClanLink
}

type ClanMessageRow struct {
	ID, ActorID, TargetID, Ordinal, Time string
	Type                                 int
	ActorName, TargetName, Content       ClanSourceText
	Actor, Target, Delete                ClanLink
}

type ClanMainPage struct {
	// Actual selected classVo.classname, distinct from the site's display name.
	ClassName                                                      string
	HotNull, MineNull, IsManager                                   bool
	Hot, Mine                                                      []ClanClanRow
	MaxClan, MaxClanAdd, DefaultPower                              string
	Create, Join, MyInfo, Rules, Rank, Arena, Config, Return, Home ClanLink
}

type ClanListPage struct {
	Type         string
	ListNull     bool
	Rows         []ClanClanRow
	Sort         [3]ClanLink
	Pagination   ClanSourceText
	Return, Home ClanLink
}

type ClanHomePage struct {
	Name, MemberCount, MaxMemberCount, Joining, Money, Mark, CreateID string
	CreatedDate, LogoURL                                              string
	Notice, FounderName                                               ClanSourceText
	HasFounder, OpenJoin                                              bool
	Founder, JoiningList, App, Members, MemberRank, Join, Quit        ClanLink
	Setup, Requests, ManageMembers, Dissolve, MyInfo, BuyPower        ClanLink
	Chat, Forum, Admins, Arena, Return, Home                          ClanLink
}

type ClanProfilePage struct {
	ListNull, IsMaster                                 bool
	Nickname, JoinDate, Power, Mark, Attacks, Attacked string
	Clans                                              []ClanClanRow
	Details, Return, Home                              ClanLink
}

type ClanSimplePage struct{ Return, Home ClanLink }
type ClanAppPage struct{ BuyMembers, BuyAdminPower, Return, Home ClanLink }

type ClanCreatePage struct {
	Name, JoinMoney, MaxClan, AlreadyCreated, CreateMoney, Balance, NeedLevels string
	Form                                                                       ClanFormBinding
	Return                                                                     ClanLink
}

type ClanJoinPage struct {
	Name, JoinMoney, Remark, MaxClanAdd, AlreadyApplied, Balance, MoneyName string
	Form                                                                    ClanFormBinding
	Return                                                                  ClanLink
}

type ClanSetupPage struct {
	Name, JoinMoney, Logo, Notice, Administrators, BBS, OpenJoinValue string
	Form                                                              ClanFormBinding
	Return                                                            ClanLink
}

type ClanAdministratorsPage struct {
	Founders, Administrators []ClanMemberRow
	NoAdministrator          bool
	Return, Home             ClanLink
}

type ClanMembersPage struct {
	Type, Title  string
	ListNull     bool
	Rows         []ClanMemberRow
	Pagination   ClanSourceText
	Return, Home ClanLink
}

type ClanRequestsPage struct {
	ListNull                 bool
	Rows                     []ClanMemberRow
	Pagination               ClanSourceText
	ApproveAll, Return, Home ClanLink
}

type ClanConfirmationPage struct{ Confirm, Return ClanLink }

type ClanDissolvePage struct {
	Name, ToUserID, Why, TransferMoney, MoneyName string
	Transfer, Dissolve                            ClanFormBinding
	Return                                        ClanLink
}

type ClanArenaPage struct {
	Messages                        []ClanMessageRow
	Members                         []ClanMemberRow
	ListNull, ShowReturn            bool
	Form                            ClanFormBinding
	More, ChangeGroup, Return, Home ClanLink
	Pagination                      ClanSourceText
}

type ClanConversationPage struct {
	Title                         string
	ChatRob                       ClanSourceText
	Rows                          []ClanMessageRow
	ListNull, IsAdmin, ShowReturn bool
	Form                          ClanFormBinding
	Refresh, Return, Home         ClanLink
	Pagination                    ClanSourceText
}

type ClanPrivateChatPage struct {
	ToUserID, ToNickname           string
	TargetName                     ClanSourceText
	Form                           ClanFormBinding
	Target, BackChat, Return, Home ClanLink
	ShowReturn                     bool
	// INFO OK originally mutates the same request's header timer before showTop.
	TimerSeconds string
	TimerTarget  ClanLink
}

type ClanPurchasePage struct {
	MoneyName, Balance, ClanMoney, MemberCount, MaxMemberCount string
	Power, State, MinimumSpend, ToMoney, BackURL               string
	Form                                                       ClanFormBinding
	Return, Home                                               ClanLink
	// This is the actual original ShowWEB_view template, not a replacement page.
	// Backend converts this shell first; rendered typed body replaces [view].
	WebTemplate ClanSourceText
}

type ClanConfigPage struct {
	// Preserve original names/positions, including weekmenber/addMenberNeedMoney.
	Parameters [9]string
	Form       ClanFormBinding
	Return     ClanLink
}

type ClanTerminalPage struct {
	Title   string
	Content *HomepageContent
	Layout  *NativePageLayout
}

// Exactly one corresponding page data pointer or actual terminal denial exists.
// SourceVersion uses the original equality test: precisely "1" versus else,
// including "3"/"4". It is not collapsed to an invented two-version enum.
type ClanPageView struct {
	PageContext
	Kind                                                      ClanPageKind
	SourceVersion, Info, WaitingSeconds                       string
	ID, ToUserID, PageNumber, BackType                        string
	AdmissionConfirmed, DisplayConfirmed, PermissionConfirmed bool
	InfoConfirmed, MutationCommitted                          bool
	Error, InfoContent, GetVS                                 ClanSourceText
	Chrome                                                    ClanPageChrome
	Text                                                      *ClanTextDisplay
	Main                                                      *ClanMainPage
	List                                                      *ClanListPage
	Home                                                      *ClanHomePage
	Profile                                                   *ClanProfilePage
	Rule                                                      *ClanSimplePage
	App                                                       *ClanAppPage
	Create                                                    *ClanCreatePage
	Join                                                      *ClanJoinPage
	Setup                                                     *ClanSetupPage
	Admins                                                    *ClanAdministratorsPage
	Members                                                   *ClanMembersPage
	Requests                                                  *ClanRequestsPage
	DeleteMember                                              *ClanConfirmationPage
	Dissolve                                                  *ClanDissolvePage
	Quit                                                      *ClanConfirmationPage
	Arena                                                     *ClanArenaPage
	ArenaChat                                                 *ClanConversationPage
	Chat                                                      *ClanConversationPage
	PrivateChat                                               *ClanPrivateChatPage
	DeleteChat                                                *ClanConfirmationPage
	Attack                                                    *ClanSimplePage
	BuyMembers                                                *ClanPurchasePage
	BuyPower                                                  *ClanPurchasePage
	BuyAdminPower                                             *ClanPurchasePage
	Config                                                    *ClanConfigPage
	Denied                                                    *ClanTerminalPage
}

type ClanIndexRedirect struct {
	URL      string
	Resolved bool
}

type ClanPageResult struct {
	Status     int
	SetCookies []string
	View       ClanPageView
	// index is redirect-only. It has no invented main/info body fallback.
	IndexRedirect *ClanIndexRedirect
	Terminal      *ClanTerminalView
	LoginRedirect *ClanLoginRedirect
}

type ClanBodyMode string

const (
	ClanBodyWhole       ClanBodyMode = "WHOLE_TO_WML"
	ClanBodyDirect      ClanBodyMode = "DIRECT_RESPONSE"
	ClanBodyPurchase    ClanBodyMode = "RAW_PURCHASE_BODY"
	ClanBodyPurchaseWeb ClanBodyMode = "CONVERT_WEB_THEN_INSERT_CLEAR_END"
)

type ClanBodyInput struct {
	Kind          ClanPageKind
	SourceVersion string
	Context       PageContext
	Mode          ClanBodyMode
	Body          string
	WebTemplate   ClanSourceText
	// main/my/myinfo/rule/app write ERROR after ToWML; showadmin writes it
	// after its direct body. Neither belongs inside a ToWML input.
	AfterBody ClanSourceText
}

// Backend owns original CodeBehind request/query/body precedence, session/site,
// role/member/admin permissions, data/NULL/order/ordinal/time, all mutations,
// money/power/attack rules, outcomes, password/CSRF, timers and cookies. Passing
// an actual request is intentional; GET is NOT assumed to be a read operation.
// ConvertClanBody receives the complete typed-rendered body on that same
// request, not arbitrary provider page text or already-converted fragment slots.
// Whole: original ToWML once; direct/raw: do not invent ToWML; web: convert the
// original shell then insert raw body, clear previous top, and suppress footer.
type ClanPageService interface {
	ResolveClanPage(context.Context, *http.Request, ClanPageKind) (ClanPageResult, error)
	ConvertClanBody(context.Context, *http.Request, ClanBodyInput) (*HomepageContent, error)
}
