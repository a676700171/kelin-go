package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type BookRankFrontend struct{ service BookRankPageService }
type MoneyRulesFrontend struct{ service MoneyRulesPageService }

func NewBookRankFrontend(service BookRankPageService) (*BookRankFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native ranking page service is required")
	}
	return &BookRankFrontend{service: service}, nil
}

func NewMoneyRulesFrontend(service MoneyRulesPageService) (*MoneyRulesFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native currency rules page service is required")
	}
	return &MoneyRulesFrontend{service: service}, nil
}

func (f *BookRankFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native ranking page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *MoneyRulesFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native currency rules page service is required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

// This explicit entry point depends on the separately sealed member shared
// assets helper. Register serially, and never fall back after a shared error.
func (f *BookRankFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native ranking page service is required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func (f *MoneyRulesFrontend) RegisterNativeRoutesWithSharedAssets(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) {
		return errors.New("native currency rules page service is required")
	}
	return registerMemberNativeRoutesWithSharedAssets(r, f.nativeRoutes())
}

func (f *BookRankFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, BookRankPath, f.handle}}
}

func (f *MoneyRulesFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{{http.MethodGet, MoneyRulesPath, f.handle}}
}

func (f *BookRankFrontend) handle(c *gin.Context) {
	result, err := f.service.LoadBookRankPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, BookRankView{}) {
			unavailable(c, errors.New("native ranking redirect must carry zero page data"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !rankRulesStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("native ranking status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderBookRank(w, result.View) })
}

func (f *MoneyRulesFrontend) handle(c *gin.Context) {
	result, err := f.service.LoadMoneyRulesPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MoneyRulesView{}) {
			unavailable(c, errors.New("native rules redirect must carry zero page data"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !rankRulesStatus(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("native rules status differs from actual outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error { return RenderMoneyRules(w, result.View) })
}
