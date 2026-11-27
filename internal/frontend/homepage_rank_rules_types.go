package frontend

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const (
	BookRankPath   = "/bbs/book_list_rank.html"
	MoneyRulesPath = "/bbs/tomoneyinfo.html"
)

type RankRulesOutcome string

const (
	RankRulesReady  RankRulesOutcome = "READY"
	RankRulesDenied RankRulesOutcome = "DENIED"
)

// An active target must already be qualified by the real backend capability.
// PendingReason keeps an unimplemented original destination visible, not active.
type RankRulesLink struct {
	Key, Label, URL, PendingReason string
}

type BookRankState string

const (
	BookRankRows     BookRankState = "ROWS"
	BookRankNullList BookRankState = "NULL_LIST"
)

type BookRankFilter struct {
	SType, URL, PendingReason string
}

// Order, all values, initial index and increment come from the actual query.
// NicknamePresentation is a migrated typed Go display fragment, never old HTML.
type BookRankRow struct {
	UserID                                                int64
	Nickname                                              string
	NicknamePresentation                                  *BookListFragment
	ProfileURL, ProfilePendingReason                      string
	CountURL, CountPendingReason                          string
	BBSCount, BBSReCount, Money, Expr, ZoneCount, TJCount int64
}

type BookRankJumpField struct {
	Name, Value string
}

type BookRankPageJump struct {
	ActionURL string
	Fields    []BookRankJumpField
}

type BookRankView struct {
	PageContext
	Outcome                                             RankRulesOutcome
	SourceVersion, TextAlignment                        string
	VersionSwitch                                       *BookListFragment
	TextTopLinks                                        []RankRulesLink
	Message, ClassName, MoneyName, SType, SourceMessage string
	State                                               BookRankState
	Index, KK, Total, PageSize, CurrentPage, PageCount  int64
	Filters                                             []BookRankFilter
	Rows                                                []BookRankRow
	MasterRanking                                       *RankRulesLink
	PageSummary                                         string
	PageLinks                                           []RankRulesLink
	PageJump                                            *BookRankPageJump
	DownNavigation                                      *BookListFragment
	ReturnLinks                                         []RankRulesLink
	CustomLayout                                        *NativePageLayout
}

type BookRankResult struct {
	Status      int
	View        BookRankView
	SetCookies  []string
	RedirectURL string
}

type BookRankPageService interface {
	LoadBookRankPage(context.Context, *http.Request) (BookRankResult, error)
}

// Reward values are the real five getLvLRegular results, including signed values.
// No frontend policy or default reward schedule is substituted for these values.
type MoneyRulesRewards struct {
	Post, Reply, Good, Pinned, Recommend int64
}

type MoneyRulesView struct {
	PageContext
	Outcome                                          RankRulesOutcome
	SourceVersion, Message, MoneyName, SourceMessage string
	VersionSwitch                                    *BookListFragment
	Rewards                                          *MoneyRulesRewards
	Purchase                                         RankRulesLink
	Related                                          []RankRulesLink
	Return                                           RankRulesLink
	CustomLayout                                     *NativePageLayout
}

type MoneyRulesResult struct {
	Status      int
	View        MoneyRulesView
	SetCookies  []string
	RedirectURL string
}

type MoneyRulesPageService interface {
	LoadMoneyRulesPage(context.Context, *http.Request) (MoneyRulesResult, error)
}

func rankRulesText(values ...string) error {
	for _, value := range values {
		if !utf8.ValidString(value) || len(value) > maxLayoutSource {
			return errors.New("ranking/rules text is invalid or exceeds display limit")
		}
	}
	return nil
}

func rankRulesLink(link RankRulesLink, page PageContext, path string, private bool) error {
	if err := rankRulesText(link.Key, link.Label, link.URL, link.PendingReason); err != nil {
		return err
	}
	if link.Key == "" || strings.TrimSpace(link.Label) == "" {
		return errors.New("ranking/rules link identity is missing")
	}
	if link.URL == "" {
		if strings.TrimSpace(link.PendingReason) == "" {
			return errors.New("ranking/rules link has no qualified target or pending reason")
		}
		return nil
	}
	if link.PendingReason != "" {
		return errors.New("ranking/rules pending link must not be active")
	}
	if _, err := NativePageURL(link.URL); err != nil {
		return err
	}
	u, err := url.Parse(link.URL)
	if err != nil {
		return err
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	if path != "" && u.Path != path || len(query["siteid"]) != 1 || query.Get("siteid") != page.SiteID {
		return fmt.Errorf("ranking/rules target path or site differs: %s", link.Key)
	}
	if query.Has("sid") {
		if !private || len(query["sid"]) != 1 || page.Navigation == nil ||
			page.Navigation.State != NativeAccountMember || query.Get("sid") != page.SID || page.SID == "" {
			return errors.New("ranking/rules target carries unconfirmed or forbidden private context")
		}
	}
	return nil
}

func rankRulesStatus(outcome RankRulesOutcome, status int) bool {
	return outcome == RankRulesReady && status == http.StatusOK ||
		outcome == RankRulesDenied && (status == http.StatusUnauthorized || status == http.StatusForbidden)
}

// Response.End skips the original showDown call. Retain only the empty protected
// composition marker and protected classes, with the existing zero-margin reference
// class. No original showDown content or links are restored.
func rankRulesResponseEndTemplate(base *template.Template) (*template.Template, error) {
	clone, err := base.Clone()
	if err != nil {
		return nil, err
	}
	return clone.Parse(`{{define "native-footer"}}<div class="kl-native-footer kl-native-footer--reference" data-native-slot="footer" data-original-response-end="true"></div>{{end}}`)
}

func rankRulesInlineFragment(fragment *BookListFragment, page PageContext, links bool) (template.HTML, error) {
	value, err := renderBookListFragment(fragment, page)
	if err != nil {
		return "", err
	}
	allowed := map[string]bool{"span": true, "font": true, "b": true, "strong": true, "i": true, "em": true,
		"u": true, "s": true, "strike": true, "small": true, "big": true, "br": true, "sub": true, "sup": true, "img": true}
	allowed["a"] = links
	z := html.NewTokenizer(strings.NewReader(string(value)))
	for kind := z.Next(); kind != html.ErrorToken; kind = z.Next() {
		if kind == html.StartTagToken || kind == html.EndTagToken || kind == html.SelfClosingTagToken {
			if !allowed[z.Token().Data] {
				return "", errors.New("ranking/rules TEXT or nickname fragment must remain safe inline content")
			}
		}
	}
	return value, nil
}
