package httpapp

import (
	"context"
	"io"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func (s NativeMemberRulesService) timeView(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.MemberTimeRulesView, error) {
	site, err := s.rulesSite(ctx, page)
	if err != nil {
		return frontend.MemberTimeRulesView{}, err
	}
	frame := nativeMemberRulesFrame("time", r, values, page, site)
	wml, err := s.Formatting.context(ctx, frame)
	if err != nil {
		return frontend.MemberTimeRulesView{}, err
	}
	rules, err := nativeMemberRulesImageProjection(auth.ParseNativeMemberTimeRules(site.LvlTimeImg, wml.HTTPStart))
	if err != nil {
		return frontend.MemberTimeRulesView{}, err
	}
	common, err := s.rulesNavigation(ctx, page, values, 1)
	if err != nil {
		return frontend.MemberTimeRulesView{}, err
	}
	// This flag is constructed only after the reached actual raw parser and
	// composite formatter output have been migrated. The caller fully renders.
	common.FormattingConfirmed = true
	return frontend.MemberTimeRulesView{MemberRulesPage: common, Rules: rules}, nil
}

func (s NativeMemberRulesService) levelView(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.MemberLevelRulesView, error) {
	site, err := s.rulesSite(ctx, page)
	if err != nil {
		return frontend.MemberLevelRulesView{}, err
	}
	frame := nativeMemberRulesFrame("level", r, values, page, site)
	common, err := s.rulesNavigation(ctx, page, values, 2)
	if err != nil {
		return frontend.MemberLevelRulesView{}, err
	}
	source := auth.ParseNativeMemberLevelRules(site.LvlNumer)
	view := frontend.MemberLevelRulesView{MemberRulesPage: common, MoneyName: site.SiteMoneyName.String(),
		MinuteReward: nativeMemberRulesMinuteReward(site.LvlRegular), Rewards: nativeMemberRulesRewards(site.LvlRegular),
		UseMoneyBasis: legacy.WAPSiteDefault(site.Version, 27).String() == "1"}
	if frame.Display.Ver.String() != "1" && frame.CustomLayout == nil {
		view.FormattedBody, view.Rules, err = s.Formatting.levelBody(ctx, frame, source, view)
	} else {
		view.Rules, err = s.Formatting.levelProjection(ctx, frame, source)
	}
	if err != nil {
		return frontend.MemberLevelRulesView{}, err
	}
	view.FormattingConfirmed = true
	return view, nil
}

func (s NativeMemberRulesService) medalView(ctx context.Context, r *http.Request, page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.MemberMedalRulesView, error) {
	site, err := s.rulesSite(ctx, page)
	if err != nil {
		return frontend.MemberMedalRulesView{}, err
	}
	moneySource, experienceSource := auth.ParseNativeMemberMedalRules(site.Version)
	money, err := nativeMemberRulesImageProjection(moneySource)
	if err != nil {
		return frontend.MemberMedalRulesView{}, err
	}
	experience, err := nativeMemberRulesImageProjection(experienceSource)
	if err != nil {
		return frontend.MemberMedalRulesView{}, err
	}
	common, err := s.rulesNavigation(ctx, page, values, 3)
	if err != nil {
		return frontend.MemberMedalRulesView{}, err
	}
	common.FormattingConfirmed = true
	return frontend.MemberMedalRulesView{MemberRulesPage: common, MoneyName: site.SiteMoneyName.String(), MoneyRules: money, ExperienceRules: experience}, nil
}

func (s NativeMemberRulesService) LoadMemberTimeRulesPage(ctx context.Context, r *http.Request) (frontend.MemberTimeRulesResult, error) {
	page, values, cookies, unlock, err := s.prepareRules(ctx, r, frontend.MemberTimeRulesPath)
	defer unlock()
	if err != nil {
		return frontend.MemberTimeRulesResult{}, err
	}
	view := frontend.MemberTimeRulesView{MemberRulesPage: frontend.MemberRulesPage{PageContext: page.context, Outcome: frontend.RankRulesDenied, Message: page.message}}
	status := http.StatusForbidden
	if page.access != NativeMemberLoginDenied {
		view, err = s.timeView(ctx, r, page, values)
		status = http.StatusOK
	}
	// Validate alone does not execute the full protected custom layout.
	if err == nil {
		err = frontend.RenderMemberTimeRules(io.Discard, view)
	}
	if err != nil {
		return frontend.MemberTimeRulesResult{}, nativeMemberPageEffectsFailure("time rules source/display", err, page.effects)
	}
	return frontend.MemberTimeRulesResult{Status: status, View: view, SetCookies: nativeMemberRulesCookies(cookies)}, nil
}

func (s NativeMemberRulesService) LoadMemberLevelRulesPage(ctx context.Context, r *http.Request) (frontend.MemberLevelRulesResult, error) {
	page, values, cookies, unlock, err := s.prepareRules(ctx, r, frontend.MemberLevelRulesPath)
	defer unlock()
	if err != nil {
		return frontend.MemberLevelRulesResult{}, err
	}
	view := frontend.MemberLevelRulesView{MemberRulesPage: frontend.MemberRulesPage{PageContext: page.context, Outcome: frontend.RankRulesDenied, Message: page.message}}
	status := http.StatusForbidden
	if page.access != NativeMemberLoginDenied {
		view, err = s.levelView(ctx, r, page, values)
		status = http.StatusOK
	}
	if err == nil {
		err = frontend.RenderMemberLevelRules(io.Discard, view)
	}
	if err != nil {
		return frontend.MemberLevelRulesResult{}, nativeMemberPageEffectsFailure("level rules source/display", err, page.effects)
	}
	return frontend.MemberLevelRulesResult{Status: status, View: view, SetCookies: nativeMemberRulesCookies(cookies)}, nil
}

func (s NativeMemberRulesService) LoadMemberMedalRulesPage(ctx context.Context, r *http.Request) (frontend.MemberMedalRulesResult, error) {
	// Latest original derived Page_Load has no own Visit or DML. The inherited
	// lifecycle/effects remain in the one existing native preparation chain.
	page, values, cookies, unlock, err := s.prepareRules(ctx, r, frontend.MemberMedalRulesPath)
	defer unlock()
	if err != nil {
		return frontend.MemberMedalRulesResult{}, err
	}
	view := frontend.MemberMedalRulesView{MemberRulesPage: frontend.MemberRulesPage{PageContext: page.context, Outcome: frontend.RankRulesDenied, Message: page.message}}
	status := http.StatusForbidden
	if page.access != NativeMemberLoginDenied {
		view, err = s.medalView(ctx, r, page, values)
		status = http.StatusOK
	}
	if err == nil {
		err = frontend.RenderMemberMedalRules(io.Discard, view)
	}
	if err != nil {
		return frontend.MemberMedalRulesResult{}, nativeMemberPageEffectsFailure("medal rules source/display", err, page.effects)
	}
	return frontend.MemberMedalRulesResult{Status: status, View: view, SetCookies: nativeMemberRulesCookies(cookies)}, nil
}
