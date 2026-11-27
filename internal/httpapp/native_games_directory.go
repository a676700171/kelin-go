package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeGamesDirectoryReadStore interface {
	ReadNativeGamesDirectory(context.Context, int64) (repository.NativeGamesDirectoryData, error)
}

// Both sources refer to the actual installed composition, not manifest-only
// file existence or a list of planned route names.
type NativeGamesDirectoryResources interface{ PublicGETResource(string) (string, bool) }
type NativeGamesDirectoryControls interface{ InstalledGamesControl(string) bool }

type NativeGamesDirectoryService struct {
	Pages         NativeMemberPages
	Sessions      *ASPNETSessionStore
	Store         NativeGamesDirectoryReadStore
	Resources     NativeGamesDirectoryResources
	Controls      NativeGamesDirectoryControls
	Presentation  *NativeGamesPagePresentation
	ModuleTargets NativeHomepageModuleTargetSource
}

var _ frontend.NativeGamesDirectoryPageService = (*NativeGamesDirectoryService)(nil)
var _ NativeGamesDirectoryReadStore = repository.NativeGamesDirectoryRepository{}

type NativeGamesDirectoryError struct {
	Stage          string
	Common         *NativeMemberCommonResult
	RetryForbidden bool
	Cause          error
}

func (e *NativeGamesDirectoryError) Error() string {
	return "native games directory failed at " + e.Stage
}
func (e *NativeGamesDirectoryError) Unwrap() error { return e.Cause }

type nativeGamesDirectoryModule struct {
	key, image, primary string
	extra               []string
}

var nativeGamesDirectoryModules = []nativeGamesDirectoryModule{
	{"waBao", "/games/waBao/wabao.gif", "/games/waBao/index.html", []string{"/games/waBao/book_list.html"}},
	{"happyTen", "/games/happyTen/10.gif", "/games/happyTen/index.html", []string{"/games/happyTen/book_list.html"}},
	{"stone", "/games/stone/st.gif", "/games/stone/index.html", []string{"/games/stone/add.html"}},
	{"touzi", "/games/touzi/sz.gif", "/games/touzi/index.html", []string{"/games/touzi/book_list.html"}},
	{"apple", "/games/apple/apple.gif", "/games/apple/index.html", []string{"/games/apple/info.html"}},
	{"quankun", "/games/quankun/qkb.gif", "/games/quankun/index.html", []string{"/games/quankun/info.html"}},
	{"chuiniu", "/games/chuiNiu/dh.gif", "/games/chuiniu/index.html", []string{"/games/chuiniu/add.html"}},
	{"war", "/games/war/jt.gif", "/games/war/index.html", []string{"/games/war/info.html", "/games/rank/book_list.html"}},
	{"lucky28", "/games/lucky28/luck28.gif", "/games/lucky28/index.html", nil},
	{"shoot", "/games/shoot/ball.gif", "/games/shoot/index.html", nil},
	{"horse", "/games/horse/2.gif", "/games/horse/index.html", nil},
	{"egg", "/games/egg/egg.gif", "/games/egg/index.html", nil},
	{"clan", "/NetImages/jz.gif", "/clan/main.html", nil},
}

func nativeGamesTodayState(rows []auth.NativeWaBaoConfig, game string) (string, string) {
	for _, row := range rows {
		if row.GameEN == game {
			return strconv.FormatInt(row.TodayTimes, 10), strconv.FormatInt(row.TodayMoney, 10)
		}
	}
	// Latest GamesWeb.GetTodayState explicitly returns "0" after a complete,
	// successful config-list read with no matching gameEn. Read errors never
	// reach this branch and are not converted to successful zeroes.
	return "0", "0"
}

func nativeGamesClass(page nativeMemberResolvedPage) (auth.ClassInfo, error) {
	if page.envelope.Site == nil {
		return auth.ClassInfo{}, auth.ErrNativeWaBaoDependency
	}
	if page.context.ClassID == "0" {
		// gamesindex only changes these three fields on the original empty
		// class model. In particular, it does not copy the site's logo/body.
		return auth.ClassInfo{Name: "\u6e38\u620f\u5927\u5385"}, nil
	}
	if page.class == nil || strconv.FormatInt(page.class.ClassID, 10) != page.context.ClassID || page.class.UserID != page.envelope.Site.SiteID {
		return auth.ClassInfo{}, auth.ErrNativeWaBaoDependency
	}
	return *page.class, nil
}

func (s *NativeGamesDirectoryService) control(path string, params url.Values) frontend.NativeGamesDirectoryLink {
	if s.Controls == nil || !s.Controls.InstalledGamesControl(path) {
		return frontend.NativeGamesDirectoryLink{PendingReason: "\u8be5\u529f\u80fd\u7684\u771f\u5b9e Go \u5904\u7406\u5668\u5c1a\u672a\u63a5\u5165"}
	}
	return frontend.NativeGamesDirectoryLink{URL: path + "?" + params.Encode(), Registered: true}
}

func (s *NativeGamesDirectoryService) LoadNativeGamesDirectoryPage(ctx context.Context, r *http.Request) (result frontend.NativeGamesDirectoryResult, err error) {
	var page nativeMemberResolvedPage
	stage := "request"
	defer func() {
		if err == nil {
			return
		}
		common := page.effects
		common.Receipts, common.Diagnostics, common.MoneyName = slices.Clone(common.Receipts), slices.Clone(common.Diagnostics), slices.Clone(common.MoneyName)
		forbidden := common.RetryForbidden
		for _, receipt := range common.Receipts {
			forbidden = forbidden || receipt.Attempted
		}
		err = &NativeGamesDirectoryError{Stage: stage, Common: &common, RetryForbidden: forbidden, Cause: err}
		result = frontend.NativeGamesDirectoryResult{}
	}()
	if s == nil || ctx == nil || r == nil || r.URL == nil || r.Method != http.MethodGet || r.URL.Path != frontend.NativeGamesDirectoryPath ||
		s.Sessions == nil || nativeMemberLoginMissing(s.Store) || nativeMemberLoginMissing(s.Resources) || nativeMemberLoginMissing(s.Controls) || s.Presentation == nil {
		return result, auth.ErrNativeWaBaoDependency
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return result, err
	}
	var token *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		token = &cookie.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return result, e
	}
	session, emit, err := s.Sessions.Open(token)
	if err != nil {
		return result, err
	}
	defer session.LockRequest()()
	stage = "shared admission"
	page, err = s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return result, err
	}
	result.SetCookies = slices.Clone(page.cookies)
	if emit {
		cookie, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return result, e
		}
		result.SetCookies = append(result.SetCookies, cookie)
	}
	if err = nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	nonready := func(outcome frontend.NativeGamesDirectoryOutcome, status int, message string) (frontend.NativeGamesDirectoryResult, error) {
		safe := frontend.ClonePageContext(page.context)
		safe.SID, safe.ClassID = "", ""
		safe.Navigation, err = PlanNativeMemberNavigation(safe, false)
		if err != nil {
			return frontend.NativeGamesDirectoryResult{}, err
		}
		result.Status, result.View = status, frontend.NativeGamesDirectoryView{PageContext: safe, Outcome: outcome, Message: message}
		return result, frontend.ValidateNativeGamesDirectoryView(result.View)
	}
	if page.access == NativeMemberLoginDenied {
		return nonready(frontend.NativeGamesDirectoryDenied, http.StatusForbidden, page.message)
	}
	if !slices.Contains([]string{"2", "3", "4"}, page.display.Ver.String()) {
		return nonready(frontend.NativeGamesDirectoryPending, http.StatusServiceUnavailable, "\u539f\u7248\u663e\u793a\u5206\u652f\u5c1a\u672a\u8fc1\u79fb\uff0c\u8bf7\u4f7f\u7528 HTML \u7248\u672c")
	}
	class, err := nativeGamesClass(page)
	if err != nil {
		return result, err
	}
	stage = "games advertisement and original config list"
	data, err := s.Store.ReadNativeGamesDirectory(ctx, page.envelope.Site.SiteID)
	if err != nil {
		return result, err
	}
	if data.Ads == nil {
		return result, auth.ErrNativeWaBaoDependency
	}
	stage = "original manager tip"
	manager, err := auth.IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|"), legacy.Text{}, auth.WAPInputManagerSteps{
		UserID: func() (legacy.Text, error) {
			if page.user == nil {
				return legacy.TextFromString("0"), nil
			}
			return legacy.TextFromString(strconv.FormatInt(page.user.UserID, 10)), nil
		},
		User: func() (any, error) { return page.user, nil },
		ManagerLevel: func(model any) (legacy.Text, error) {
			user, ok := model.(*auth.UserInfo)
			if !ok || user == nil {
				return nil, auth.ErrNativeWaBaoDependency
			}
			return legacy.TextFromString(user.ManagerLevel), nil
		},
		IndexOf: s.Pages.Matching.IndexOf,
	})
	if err != nil {
		return result, err
	}
	userID := "0"
	if page.user != nil {
		userID = strconv.FormatInt(page.user.UserID, 10)
	}
	view := frontend.NativeGamesDirectoryView{PageContext: frontend.ClonePageContext(page.context), Outcome: frontend.NativeGamesDirectoryReady,
		SourceVersion: page.display.Ver.String(), ClassName: class.Name, ParentClassID: strconv.FormatInt(class.ParentID, 10), UserID: userID,
		MoneyName: page.display.MoneyName.String(), ClassConfirmed: true, IdentityConfirmed: true, MetricsConfirmed: true, ManagerConfirmed: true, ShowManagerTip: manager}
	stage = "installed public resources and actual child controls"
	if class.SiteImg != "" && class.SiteImg != "UploadFiles/no.gif" && class.SiteImg != "NetImages/no.gif" {
		view.LogoSourcePath = class.SiteImg
		var found bool
		view.LogoURL, found = s.Resources.PublicGETResource("/" + strings.TrimPrefix(class.SiteImg, "/"))
		if !found {
			return nonready(frontend.NativeGamesDirectoryPending, http.StatusServiceUnavailable, "\u539f\u7248\u680f\u76ee\u56fe\u7247\u5c1a\u672a\u63a5\u5165\u771f\u5b9e\u516c\u5171\u8d44\u6e90\u5904\u7406\u5668")
		}
	}
	for _, module := range nativeGamesDirectoryModules {
		image, found := s.Resources.PublicGETResource(module.image)
		if !found {
			return nonready(frontend.NativeGamesDirectoryPending, http.StatusServiceUnavailable, "\u539f\u7248\u6e38\u620f\u56fe\u7247\u5c1a\u672a\u63a5\u5165\u771f\u5b9e\u516c\u5171\u8d44\u6e90\u5904\u7406\u5668")
		}
		row := frontend.NativeGamesDirectoryRow{Key: module.key, ImageURL: image}
		if module.key != "clan" {
			row.Count, row.Amount = nativeGamesTodayState(data.Configs, module.key)
		}
		query := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}
		row.Primary = s.control(module.primary, query)
		for i, path := range module.extra {
			extra := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}}
			if module.key == "touzi" {
				extra.Set("touserid", view.UserID)
			}
			if module.key == "war" && i == 1 {
				extra.Set("id", "war")
				extra.Set("type", "0")
				extra.Set("sid", view.SID)
			}
			row.Extra = append(row.Extra, s.control(path, extra))
		}
		view.Rows = append(view.Rows, row)
	}
	view.ResourcesConfirmed = true
	view.ReturnParent = s.control(frontend.HomepagePath, url.Values{"siteid": {view.SiteID}, "classid": {view.ParentClassID}})
	view.ReturnHome = s.control(frontend.HomepagePath, url.Values{"siteid": {view.SiteID}, "classid": {"0"}})
	// Latest gamesindex converts its complete body exactly once. Raw stored
	// fragments remain transient conversion inputs, not response HTML.
	stage = "original whole body ToWML and native DOM projection"
	view.ConvertedBody, err = s.Presentation.ConvertDirectory(ctx, r, values, page, class, view,
		nativeGamesDirectoryOriginalBodySlots(class, data.Ads), s.ModuleTargets, s.Controls)
	if err != nil {
		return result, err
	}
	stage = "frontend contract"
	if err = frontend.ValidateNativeGamesDirectoryView(view); err != nil {
		return result, err
	}
	result.Status, result.View = http.StatusOK, view
	return result, nil
}
