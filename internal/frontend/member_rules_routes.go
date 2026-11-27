package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type MemberRulesFrontend struct {
	time   MemberTimeRulesPageService
	level  MemberLevelRulesPageService
	medals MemberMedalRulesPageService
}

func NewMemberRulesFrontend(time MemberTimeRulesPageService, level MemberLevelRulesPageService, medals MemberMedalRulesPageService) (*MemberRulesFrontend, error) {
	f := &MemberRulesFrontend{time: time, level: level, medals: medals}
	if err := f.validateServices(); err != nil {
		return nil, err
	}
	return f, nil
}

func (f *MemberRulesFrontend) validateServices() error {
	if f == nil || nativeServiceMissing(f.time) || nativeServiceMissing(f.level) || nativeServiceMissing(f.medals) {
		return errors.New("all three real member rules page services are required")
	}
	return nil
}

func (f *MemberRulesFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, MemberTimeRulesPath, f.handleTime}, {http.MethodGet, MemberLevelRulesPath, f.handleLevel}, {http.MethodGet, MemberMedalRulesPath, f.handleMedals}}
}

func (f *MemberRulesFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if err := f.validateServices(); err != nil {
		return err
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *MemberRulesFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if err := f.validateServices(); err != nil {
		return err
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func memberRulesRedirect(c *gin.Context, status int, cookies []string, target string, zero bool) {
	if !zero {
		unavailable(c, errors.New("member rules redirect must carry zero page projection"))
		return
	}
	respondNativeRedirect(c, status, cookies, target)
}

func (f *MemberRulesFrontend) handleTime(c *gin.Context) {
	result, err := f.time.LoadMemberTimeRulesPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		memberRulesRedirect(c, result.Status, result.SetCookies, result.RedirectURL, reflect.DeepEqual(result.View, MemberTimeRulesView{}))
		return
	}
	if !rankRulesStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("time rules status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderMemberTimeRules(w, result.View) })
}

func (f *MemberRulesFrontend) handleLevel(c *gin.Context) {
	result, err := f.level.LoadMemberLevelRulesPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		memberRulesRedirect(c, result.Status, result.SetCookies, result.RedirectURL, reflect.DeepEqual(result.View, MemberLevelRulesView{}))
		return
	}
	if !rankRulesStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("level rules status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderMemberLevelRules(w, result.View) })
}

func (f *MemberRulesFrontend) handleMedals(c *gin.Context) {
	result, err := f.medals.LoadMemberMedalRulesPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		memberRulesRedirect(c, result.Status, result.SetCookies, result.RedirectURL, reflect.DeepEqual(result.View, MemberMedalRulesView{}))
		return
	}
	if !rankRulesStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("medal rules status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderMemberMedalRules(w, result.View) })
}
