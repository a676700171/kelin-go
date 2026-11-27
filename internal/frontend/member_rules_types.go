package frontend

import (
	"context"
	"net/http"
)

const (
	MemberTimeRulesPath  = "/bbs/totimeinfo.html"
	MemberLevelRulesPath = "/bbs/tolvlinfo.html"
	MemberMedalRulesPath = "/bbs/toxunzhanginfo.html"
)

type MemberRulesFailure string

const (
	MemberRulesCountMismatch      MemberRulesFailure = "COUNT_MISMATCH"
	MemberRulesConfigurationError MemberRulesFailure = "CONFIGURATION_ERROR"
)

// Range and branch selection are captured backend formatter results, not config.
type MemberRulesImage struct{ URL, Alt string }
type MemberRulesImageRow struct {
	Range string
	Image MemberRulesImage
}
type MemberRulesImageSection struct {
	Rows    []MemberRulesImageRow
	Failure MemberRulesFailure
}
type MemberRulesLevelRow struct {
	Range        string
	Title, Level *BookListFragment
}
type MemberRulesLevelSection struct {
	Rows          []MemberRulesLevelRow
	Failure       MemberRulesFailure
	ExceptionText string
}

type MemberRulesPage struct {
	PageContext
	Outcome                             RankRulesOutcome
	SourceVersion, Message, SourceError string
	FormattingConfirmed                 bool
	VersionSwitch                       *BookListFragment
	Related                             []RankRulesLink
	Return                              RankRulesLink
	CustomLayout                        *NativePageLayout
}

type MemberTimeRulesView struct {
	MemberRulesPage
	Rules MemberRulesImageSection
}
type MemberLevelRulesView struct {
	MemberRulesPage
	MoneyName, MinuteReward string
	UseMoneyBasis           bool
	Rewards                 *MoneyRulesRewards
	Rules                   MemberRulesLevelSection
	// Present only after the regular modern complete body crossed ToWML once.
	// Rows then retain range/failure diagnostics, not separately converted cells.
	FormattedBody *BookListFragment
}
type MemberMedalRulesView struct {
	MemberRulesPage
	MoneyName                   string
	MoneyRules, ExperienceRules MemberRulesImageSection
}

type MemberTimeRulesResult struct {
	Status      int
	View        MemberTimeRulesView
	SetCookies  []string
	RedirectURL string
}
type MemberLevelRulesResult struct {
	Status      int
	View        MemberLevelRulesView
	SetCookies  []string
	RedirectURL string
}
type MemberMedalRulesResult struct {
	Status      int
	View        MemberMedalRulesView
	SetCookies  []string
	RedirectURL string
}

type MemberTimeRulesPageService interface {
	LoadMemberTimeRulesPage(context.Context, *http.Request) (MemberTimeRulesResult, error)
}
type MemberLevelRulesPageService interface {
	LoadMemberLevelRulesPage(context.Context, *http.Request) (MemberLevelRulesResult, error)
}
type MemberMedalRulesPageService interface {
	LoadMemberMedalRulesPage(context.Context, *http.Request) (MemberMedalRulesResult, error)
}
