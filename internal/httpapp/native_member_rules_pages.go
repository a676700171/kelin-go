package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Main binds this to the actual final-engine installed capabilities, not a
// list of proposed pages or a raw URL-extension rename.
type NativeMemberRulesCapabilities interface {
	NativeMemberRulesTargetInstalled(context.Context, string) (bool, error)
}

type NativeMemberRulesFrame struct {
	Kind         string
	Request      *http.Request
	Values       legacy.RequestValues
	Page         frontend.PageContext
	Site         *auth.WAPUserModel
	User         *auth.UserInfo
	Class        *auth.ClassInfo
	Display      auth.NativeMemberDisplay
	CustomLayout *frontend.NativePageLayout
}

type NativeMemberRulesService struct {
	Pages        NativeMemberPages
	Sessions     *ASPNETSessionStore
	Store        auth.NativeMemberRulesStore
	Formatting   NativeMemberRulesFormatting
	Capabilities NativeMemberRulesCapabilities
}

var _ frontend.MemberTimeRulesPageService = NativeMemberRulesService{}
var _ frontend.MemberLevelRulesPageService = NativeMemberRulesService{}
var _ frontend.MemberMedalRulesPageService = NativeMemberRulesService{}

func (s NativeMemberRulesService) prepareRules(ctx context.Context, r *http.Request, path string) (nativeMemberResolvedPage, legacy.RequestValues, []string, func(), error) {
	if nativeMemberLoginMissing(s.Store) || nativeMemberLoginMissing(s.Capabilities) {
		return nativeMemberResolvedPage{}, legacy.RequestValues{}, nil, func() {}, auth.ErrNativeMemberRulesSource
	}
	// Preserve the actual native session, selected data set, admission, shared
	// base-page medal/class-tail effects, and original migrated view selection.
	return (NativeHomepageRankRulesService{Pages: s.Pages, Sessions: s.Sessions}).prepare(ctx, r, path, NativeMemberLayoutView)
}

func (s NativeMemberRulesService) rulesSite(ctx context.Context, page nativeMemberResolvedPage) (*auth.WAPUserModel, error) {
	selected := page.envelope.Site
	if selected == nil || selected.UserID != selected.SiteID || selected.SiteID <= 0 {
		return nil, auth.ErrNativeMemberRulesSource
	}
	site, err := s.Store.ReadNativeMemberRulesSite(ctx, selected.SiteID, page.envelope.RequestTime)
	if err != nil {
		return nil, err
	}
	if site == nil || site.UserID != selected.SiteID || site.SiteID != selected.SiteID ||
		site.LvlTimeImg.String() != selected.LvlTimeImg || site.LvlNumer.String() != selected.LvlNumer ||
		site.LvlRegular.String() != selected.LvlRegular || site.Version.String() != selected.Version ||
		site.SiteMoneyName.String() != selected.SiteMoneyName {
		return nil, auth.ErrNativeMemberRulesSource
	}
	return site, nil
}

var nativeMemberRulesLinkKeys = []string{"money", "time", "level", "medals", "group"}
var nativeMemberRulesLinkLabels = []string{
	"\u5145\u503c\u91d1\u5e01\u89c4\u5219", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219",
	"\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219",
}
var nativeMemberRulesLinkPaths = []string{frontend.MoneyRulesPath, frontend.MemberTimeRulesPath, frontend.MemberLevelRulesPath, frontend.MemberMedalRulesPath, "/bbs/togroupinfo.html"}

func (s NativeMemberRulesService) rulesNavigation(ctx context.Context, page nativeMemberResolvedPage, values legacy.RequestValues, current int) (frontend.MemberRulesPage, error) {
	result := frontend.MemberRulesPage{PageContext: frontend.ClonePageContext(page.context), Outcome: frontend.RankRulesReady, SourceVersion: page.display.Ver.String(), CustomLayout: page.layout}
	// All three latest derived Page_Load methods have no own Visit call.
	// Their real order is Query -> Form -> default -> ToHtm -> decode -> URLtoWAP.
	// The old helper has no separate ToHtm slot; compose it into its decode slot.
	state := auth.NewWAPToTimeInfoState()
	state.SiteID = legacy.TextFromString(page.context.SiteID)
	err := auth.LoadWAPToTimeInfoPage(state, auth.WAPToTimeInfoPageSteps{
		Query: func(key legacy.Text) (legacy.Text, error) { return values.Query.Get(key.String()), nil },
		Form:  func(key legacy.Text) (legacy.Text, error) { return values.Form.Get(key.String()), nil },
		URLDecode: func(value legacy.Text) (legacy.Text, error) {
			filtered, err := page.filter.ToHtm(value)
			if err != nil {
				return nil, err
			}
			return legacy.ReferenceURLDecode(filtered)
		},
		URLToWAP: func(value legacy.Text) (legacy.Text, error) {
			original, err := auth.AdminLayoutURLtoWAP(value)
			if err != nil {
				return nil, err
			}
			return legacy.TextFromString(nativeProfileViewReturn(original.String(), page.context)), nil
		},
	})
	if err != nil {
		return result, err
	}
	result.Return = frontend.RankRulesLink{Key: "return", Label: "\u8fd4\u56de\u6e90\u6765\u9875", PendingReason: nativeRankRulesPending}
	target, err := url.Parse(state.BackURL.String())
	if err != nil {
		return result, err
	}
	installed, err := s.Capabilities.NativeMemberRulesTargetInstalled(ctx, target.Path)
	if err != nil {
		return result, err
	}
	if installed {
		result.Return.URL, result.Return.PendingReason = target.String(), ""
	}
	for i, key := range nativeMemberRulesLinkKeys {
		if i == current {
			continue
		}
		link := frontend.RankRulesLink{Key: key, Label: nativeMemberRulesLinkLabels[i], PendingReason: nativeRankRulesPending}
		installed, err := s.Capabilities.NativeMemberRulesTargetInstalled(ctx, nativeMemberRulesLinkPaths[i])
		if err != nil {
			return result, err
		}
		if installed && result.Return.URL != "" {
			q := url.Values{"siteid": {page.context.SiteID}, "backurl": {result.Return.URL}}
			link.URL, link.PendingReason = nativeMemberRulesLinkPaths[i]+"?"+q.Encode(), ""
		}
		result.Related = append(result.Related, link)
	}
	if result.SourceVersion == "1" {
		result.VersionSwitch = nativeRankRulesTextSwitch()
		result.CustomLayout = nil
	}
	return result, nil
}

func nativeMemberRulesFrame(kind string, r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, site *auth.WAPUserModel) NativeMemberRulesFrame {
	frame := NativeMemberRulesFrame{Kind: kind, Request: r, Values: values, Page: frontend.ClonePageContext(page.context), Site: site, Display: page.display, CustomLayout: page.layout}
	if page.user != nil {
		copy := *page.user
		frame.User = &copy
	}
	if page.class != nil {
		copy := *page.class
		frame.Class = &copy
	}
	return frame
}

func nativeMemberRulesRewards(regular legacy.Text) *frontend.MoneyRulesRewards {
	return &frontend.MoneyRulesRewards{
		Post: legacy.CLRVisitLevelRegularZhCN(regular, 0), Reply: legacy.CLRVisitLevelRegularZhCN(regular, 1),
		Good: legacy.CLRVisitLevelRegularZhCN(regular, 2), Pinned: legacy.CLRVisitLevelRegularZhCN(regular, 3), Recommend: legacy.CLRVisitLevelRegularZhCN(regular, 4),
	}
}

func nativeMemberRulesMinuteReward(regular legacy.Text) string {
	return strconv.FormatInt(legacy.CLRVisitLevelRegularZhCN(regular, 10), 10)
}

func nativeMemberRulesCookies(cookies []string) []string { return slices.Clone(cookies) }
