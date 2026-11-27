package frontend

import (
	"context"
	"net/http"
)

type WaBaoPage string

const (
	WaBaoIndex   WaBaoPage = "index"
	WaBaoDoit    WaBaoPage = "doit"
	WaBaoInfo    WaBaoPage = "info"
	WaBaoHistory WaBaoPage = "book_list"
	WaBaoBets    WaBaoPage = "book_list_bet"
	WaBaoWinners WaBaoPage = "book_list_win"
	WaBaoRedeem  WaBaoPage = "book_user_win"
	WaBaoRank    WaBaoPage = "rank"
	WaBaoRanking WaBaoPage = "rank_list"
	WaBaoRebate  WaBaoPage = "rank_list_back"
)

// Binding is evidence from the actual native registrar/service, not a URL rewrite.
// Unbound controls remain present; forms keep all fields inside a disabled fieldset.
type WaBaoControl struct {
	URL, UnavailableReason string
	Bound                  bool
}

type WaBaoDraw struct {
	Year, Period, StateLabel string
	Balls                    [8]string
	Waiting                  bool
	Details                  WaBaoControl
}

type WaBaoPlay struct {
	ID      string
	Enabled bool
	Control WaBaoControl
}

type WaBaoChatRow struct {
	GameID, GameName, UserID, Time string
	Game, User                     WaBaoControl
	Nickname, Content              *HomepageContent
}

type WaBaoIndexData struct {
	UserID, Money, RoundID, Period, LeftTime, RefreshToken, LocalMoney, Year string
	Plays                                                                    []WaBaoPlay
	Draws                                                                    []WaBaoDraw
	ChatShown, ChatListNull                                                  bool
	ChatRows                                                                 []WaBaoChatRow
	ChatForm                                                                 WaBaoControl
	Content                                                                  *HomepageContent
}

type WaBaoBetData struct {
	PlayID, RoundID, Period, Money, LeftTime, Odds, Min, Max, Num, Selected string
	SelectionActive, FeeShown                                               bool
	FeePercent, FeeComplement                                               string
	Form                                                                    WaBaoControl
	Reset                                                                   WaBaoControl
	Choices                                                                 []WaBaoControl
}

type WaBaoRulesData struct {
	Second, Percent, Min, Max, LimitCount, LimitMoney, LimitPlayMoney string
}

type WaBaoHistoryData struct {
	Year, Period, LPage, GameID string
	Form                        WaBaoControl
	ListNull                    bool
	Rows                        []WaBaoDraw
}

type WaBaoStatistics struct {
	People, Money, Count, Winners, WinningCount, Prize string
}

// Result and ReturnMoney are source-resolved display strings. No frontend
// comparison, summation, payout or conversion is permitted.
type WaBaoBetRow struct {
	Time, Year, Period, UserID, PlayName, Content, Count, BetMoney, Result, ReturnMoney string
	ShowReturn                                                                          bool
	User                                                                                WaBaoControl
	Nickname                                                                            *HomepageContent
}

type WaBaoBetsData struct {
	Year, Period, UserID, State, LPage, GameID string
	Form                                       WaBaoControl
	Statistics                                 *WaBaoStatistics
	ListNull                                   bool
	Rows                                       []WaBaoBetRow
}

type WaBaoWinnerRow struct {
	Position, Count, Attribute string
	Nickname                   *HomepageContent
}

type WaBaoWinnersData struct {
	ListNull bool
	Rows     []WaBaoWinnerRow
}

type WaBaoRedeemData struct {
	LPage, GameID string
	ListNull      bool
	Rows          []WaBaoBetRow
	Total         string
	Redeem        WaBaoControl
}

type WaBaoRankData struct{ Choices []WaBaoControl }

type WaBaoRankingRow struct {
	Position, UserID, Times, Money string
	User                           WaBaoControl
	Nickname                       *HomepageContent
}

type WaBaoRankingData struct {
	Type, GameID, GameName string
	ListNull               bool
	Rows                   []WaBaoRankingRow
}

type WaBaoRebateData struct {
	Num, Percent, Message string
	Form                  WaBaoControl
}

type WaBaoView struct {
	PageContext
	Page                                                                  WaBaoPage
	SourceVersion, Title, MoneyName, Info, WaitingSeconds, BackURL        string
	AdmissionConfirmed, DisplayConfirmed, InfoConfirmed, ManagerConfirmed bool
	ShowManagerControls                                                   bool
	// MutationCommitted must only follow a real backend commit. INFO=OK alone
	// cannot prove a successful wager/redemption/rebate.
	MutationCommitted bool
	// Only a real rebate submission may attest a completed original recipient
	// query with zero recipients and no mutation; never infer this from display.
	OriginalNoMutationSuccessConfirmed           bool
	Error, FinalError, Pagination, AdTop, AdDown *HomepageContent
	ConvertedBody                                *HomepageContent
	Links                                        map[string]WaBaoControl
	Index                                        *WaBaoIndexData
	Bet                                          *WaBaoBetData
	Rules                                        *WaBaoRulesData
	History                                      *WaBaoHistoryData
	Bets                                         *WaBaoBetsData
	Winners                                      *WaBaoWinnersData
	Redeem                                       *WaBaoRedeemData
	Rank                                         *WaBaoRankData
	Ranking                                      *WaBaoRankingData
	Rebate                                       *WaBaoRebateData
}

type WaBaoResult struct {
	View              WaBaoView
	Status            int
	SetCookies        []string
	PasswordChallenge *WaBaoManagementPasswordView
	LoginRedirect     string
}

type WaBaoBetCommand struct {
	SiteID, ClassID, SID, Action, RoundID, PlayID, Content, Money string
}

type WaBaoRedeemCommand struct{ SiteID, ClassID, Action string }

type WaBaoRebateCommand struct {
	SiteID, ClassID, SID, Action, Type, Num, Percent, Message string
}

// Real backend only: admission, config, original error/INFO, SQL/DBNull/display
// formatting, balances, odds, timer, wager selection, permissions and commits.
// Shared chat/bank/profile/admin targets remain separately bound dependencies.
type WaBaoPageService interface {
	LoadWaBaoPage(context.Context, *http.Request, WaBaoPage) (WaBaoResult, error)
	SubmitWaBaoBet(context.Context, *http.Request, WaBaoBetCommand) (WaBaoResult, error)
	RedeemWaBao(context.Context, *http.Request, WaBaoRedeemCommand) (WaBaoResult, error)
	SubmitWaBaoRebate(context.Context, *http.Request, WaBaoRebateCommand) (WaBaoResult, error)
}
