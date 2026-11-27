package httpapp

import (
	"context"
	"errors"
	"fmt"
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

var ErrNativeHomepageRankRules = errors.New("native homepage rank/rules dependency is unavailable")

type NativeBookRankReader interface {
	Count(context.Context, int64) (int64, error)
	List(context.Context, int64, int64, int64, int64, string) ([]*auth.WAPLayoutUserModel, error)
}

type NativeHomepageRankRulesService struct {
	Pages                                                       NativeMemberPages
	Sessions                                                    *ASPNETSessionStore
	Ranking                                                     NativeBookRankReader
	ProfileRouteEnabled, PostsRouteEnabled, RepliesRouteEnabled bool
}

var _ frontend.BookRankPageService = NativeHomepageRankRulesService{}
var _ frontend.MoneyRulesPageService = NativeHomepageRankRulesService{}
var _ NativeBookRankReader = repository.NativeBookRankRepository{}

// This is the shared native request/session/admission stack. Ranking calls the
// source's empty ShowWEB_list hook, not the unrelated database view template.
func (s NativeHomepageRankRulesService) prepare(ctx context.Context, r *http.Request, path string, outcome NativeMemberLayoutOutcome) (page nativeMemberResolvedPage, values legacy.RequestValues, cookies []string, unlock func(), err error) {
	unlock = func() {}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Method != http.MethodGet || s.Sessions == nil {
		return page, values, nil, unlock, ErrNativeHomepageRankRules
	}
	values, err = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return page, values, nil, unlock, err
	}
	var cookie *string
	if value, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &value.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return page, values, nil, unlock, e
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return page, values, nil, unlock, err
	}
	unlock = session.LockRequest()
	page, err = s.Pages.resolve(ctx, r, values, session, outcome)
	if err != nil {
		return page, values, nil, unlock, err
	}
	cookies = slices.Clone(page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return page, values, nil, unlock, e
		}
		cookies = append(cookies, header)
	}
	if err = nativeMemberLoginCookies(cookies); err != nil {
		return page, values, nil, unlock, err
	}
	return page, values, cookies, unlock, nil
}

func nativeRankRulesURL(path string, page frontend.PageContext, extra url.Values) string {
	q := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
	for key, values := range extra {
		q[key] = slices.Clone(values)
	}
	return path + "?" + q.Encode()
}

// The latest four-argument nickname overload has no PNG or expiry branch.
// Produce a typed escaped fragment directly; never execute old rendered HTML.
func nativeRankNickname(row *auth.WAPLayoutUserModel, lang, ver string, matching auth.WAPCultureSteps) (*frontend.BookListFragment, error) {
	if row == nil || row.WAPUserModel == nil || matching.IndexOf == nil {
		return nil, ErrNativeHomepageRankRules
	}
	parts := strings.Split(row.IDName.String()+"#", "#")
	image, color := parts[0], strings.Split(parts[1], "_")[0]
	lower, err := legacy.CLRLowerZhCN(legacy.TextFromString(image))
	if err != nil {
		return nil, err
	}
	hasImage := false
	for _, extension := range []string{".gif", ".jpg"} {
		index, err := matching.IndexOf(lower, legacy.TextFromString(extension))
		if err != nil {
			return nil, err
		}
		if index > 0 {
			hasImage = true
			break
		}
	}
	fragment := &frontend.BookListFragment{Template: `{{.Values.nickname}}`, Values: map[string]string{"nickname": row.Nickname.String()}}
	if ver != "1" && color != "" {
		fragment.Template = `<font color="{{.Values.color}}">{{.Values.nickname}}</font>`
		fragment.Values["color"] = "#" + color
	}
	if hasImage {
		label, err := auth.GetWAPLang(legacy.TextFromString("\u56fe|\u5716|PIC"), legacy.TextFromString(lang))
		if err != nil {
			return nil, err
		}
		fragment.Template = `<img src="{{.Values.image}}" alt="{{.Values.label}}"/> ` + fragment.Template
		fragment.Values["image"], fragment.Values["label"] = image, label.String()
	}
	return fragment, nil
}

func (s NativeHomepageRankRulesService) rankView(ctx context.Context, page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.BookRankView, error) {
	if page.envelope.Site == nil || nativeMemberLoginMissing(s.Ranking) {
		return frontend.BookRankView{}, ErrNativeHomepageRankRules
	}
	site := page.envelope.Site
	view := frontend.BookRankView{PageContext: page.context, Outcome: frontend.RankRulesReady,
		SourceVersion: page.display.Ver.String(), MoneyName: site.SiteMoneyName, KK: 1,
		PageSize: site.MaxPerPageDefault, CurrentPage: 1, State: frontend.BookRankNullList}
	if page.class != nil {
		view.ClassName = page.class.Name
		if page.class.IsModel >= 1 {
			view.PageSize = page.class.IsModel
		}
	}
	get := func(key string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, key, page.filter)
	}
	// Read action, then the down override with the initial empty stype, then stype.
	if _, err := get("action"); err != nil {
		return view, err
	}
	down := ""
	if page.class != nil {
		down = auth.BasePageArrayPart(legacy.TextFromString(page.class.SmallImg), '|', 19).Trim().Replace("[stype]", "").String()
	}
	var err error
	view.DownNavigation, err = nativeRankDownFragment(down, page.context)
	if err != nil {
		return view, err
	}
	stype, err := get("stype")
	if err != nil {
		return view, err
	}
	numeric, err := legacy.CLRIsNumericZhCN(stype)
	if err != nil {
		return view, err
	}
	if !numeric {
		stype = legacy.TextFromString("0")
	}
	view.SType = stype.String()
	for i, title := range []string{"\u5e16\u5b50\u6392\u884c", "\u56de\u5e16\u6392\u884c", "\u91d1\u5e01\u6392\u884c", "\u7ecf\u9a8c\u6392\u884c", "\u4eba\u6c14\u6392\u884c", "\u63a8\u8350\u6392\u884c"} {
		if view.SType == strconv.Itoa(i) {
			view.ClassName = title
		}
	}
	if page.class != nil && len(auth.BasePageArrayPart(legacy.TextFromString(page.class.SmallImg), '|', 39)) != 0 {
		view.MasterRanking = &frontend.RankRulesLink{Key: "master", Label: "\u9ad8\u624b\u6392\u884c\u699c", PendingReason: nativeRankRulesPending}
	}
	if view.PageSize <= 0 {
		return view, ErrNativeHomepageRankRules
	}
	query := func() error {
		total, err := get("getTotal")
		if err != nil {
			return err
		}
		if len(total) == 0 {
			view.Total, err = s.Ranking.Count(ctx, site.SiteID)
		} else {
			total, err = get("getTotal")
			if err == nil {
				view.Total, err = legacy.ParseCLRInt64ZhCN(total)
			}
		}
		if err != nil {
			return err
		}
		current, err := get("page")
		if err != nil {
			return err
		}
		if len(current) != 0 {
			current, err = get("page")
			if err == nil {
				view.CurrentPage, err = legacy.ParseCLRInt64ZhCN(current)
			}
			if err != nil {
				return err
			}
		}
		view.CurrentPage, err = auth.WAPCheckCurrentPage(view.Total, view.PageSize, view.CurrentPage)
		if err != nil {
			return err
		}
		view.Index = view.PageSize * (view.CurrentPage - 1)
		rows, err := s.Ranking.List(ctx, site.SiteID, view.PageSize, view.CurrentPage, view.Total, view.SType)
		if err != nil {
			return err
		}
		if rows != nil {
			view.State = frontend.BookRankRows
		}
		back := nativeRankRulesURL(frontend.BookRankPath, page.context, url.Values{"action": {"class"}, "getTotal": {strconv.FormatInt(view.Total, 10)}, "stype": {view.SType}, "page": {strconv.FormatInt(view.CurrentPage, 10)}})
		for _, row := range rows {
			if row == nil || row.WAPUserModel == nil {
				return ErrNativeHomepageRankRules
			}
			nick, err := nativeRankNickname(row, page.display.Lang.String(), view.SourceVersion, s.Pages.Matching)
			if err != nil {
				return err
			}
			item := frontend.BookRankRow{UserID: row.UserID, Nickname: row.Nickname.String(), NicknamePresentation: nick,
				BBSCount: row.BBSCount, BBSReCount: row.BBSReCount, Money: row.Money, Expr: row.Expr, ZoneCount: row.ZoneCount, TJCount: row.TJCount}
			id := strconv.FormatInt(row.UserID, 10)
			if s.ProfileRouteEnabled {
				item.ProfileURL = nativeRankRulesURL("/bbs/userinfo.html", page.context, url.Values{"touserid": {id}, "backurl": {back}})
			} else {
				item.ProfilePendingReason = nativeRankRulesPending
			}
			switch view.SType {
			case "0":
				if s.PostsRouteEnabled {
					item.CountURL = nativeRankRulesURL("/bbs/book_list.html", page.context, url.Values{"classid": {"0"}, "action": {"search"}, "type": {"pub"}, "key": {id}})
				} else {
					item.CountPendingReason = nativeRankRulesPending
				}
			case "1":
				if s.RepliesRouteEnabled {
					item.CountURL = nativeRankRulesURL("/bbs/book_re_my.html", page.context, url.Values{"classid": {"0"}, "action": {"class"}, "touserid": {id}})
				} else {
					item.CountPendingReason = nativeRankRulesPending
				}
			}
			view.Rows = append(view.Rows, item)
		}
		return nil
	}
	if err := query(); err != nil {
		if errors.Is(err, ErrNativeHomepageRankRules) || errors.Is(err, repository.ErrNativeAdminDirectPool) || errors.Is(err, auth.ErrWAPBookListRankPending) || errors.Is(err, auth.ErrWAPLayoutUserPending) {
			return view, err
		}
		view.Rows, view.State, view.SourceMessage = nil, frontend.BookRankNullList, "Operation failed."
	}
	view.PageCount = view.Total / view.PageSize
	if view.Total%view.PageSize != 0 {
		view.PageCount++
	}
	if view.PageCount > 0 {
		view.PageSummary = fmt.Sprintf("\u7b2c %d/%d \u9875,\u5171 %d \u6761", view.CurrentPage, view.PageCount, view.Total)
	}
	for i := 0; i < 6; i++ {
		kind := strconv.Itoa(i)
		filter := frontend.BookRankFilter{SType: kind}
		if kind != view.SType {
			filter.URL = nativeRankRulesURL(frontend.BookRankPath, page.context, url.Values{"stype": {kind}})
		}
		view.Filters = append(view.Filters, filter)
	}
	addPage := func(key, label string, number int64) {
		view.PageLinks = append(view.PageLinks, frontend.RankRulesLink{Key: key, Label: label, URL: nativeRankRulesURL(frontend.BookRankPath, page.context, url.Values{"action": {"class"}, "getTotal": {strconv.FormatInt(view.Total, 10)}, "stype": {view.SType}, "page": {strconv.FormatInt(number, 10)}})})
	}
	if view.CurrentPage != view.PageCount && view.PageCount > 1 {
		addPage("next", "\u4e0b\u4e00\u9875", view.CurrentPage+1)
	}
	if view.CurrentPage > 1 {
		addPage("previous", "\u4e0a\u4e00\u9875", view.CurrentPage-1)
	}
	if view.PageCount > 1 {
		view.PageJump = &frontend.BookRankPageJump{ActionURL: frontend.BookRankPath}
		for _, field := range [][2]string{{"action", "class"}, {"siteid", view.SiteID}, {"classid", view.ClassID}, {"getTotal", strconv.FormatInt(view.Total, 10)}, {"stype", view.SType}} {
			view.PageJump.Fields = append(view.PageJump.Fields, frontend.BookRankJumpField{Name: field[0], Value: field[1]})
		}
	}
	view.ReturnLinks = []frontend.RankRulesLink{
		{Key: "parent", Label: "\u8fd4\u56de\u4e0a\u7ea7", URL: nativeRankRulesURL("/wapindex.html", page.context, nil)},
		{Key: "home", Label: "\u8fd4\u56de\u9996\u9875", URL: nativeRankRulesURL("/wapindex.html", page.context, url.Values{"classid": {"0"}})},
	}
	if view.SourceVersion == "1" {
		view.TextAlignment = "left"
		if page.class != nil {
			view.TextAlignment = page.class.Position
		}
		view.VersionSwitch = nativeRankRulesTextSwitch()
		view.TextTopLinks = slices.Clone(view.PageLinks)
	}
	return view, nil
}

func (s NativeHomepageRankRulesService) LoadBookRankPage(ctx context.Context, r *http.Request) (frontend.BookRankResult, error) {
	page, values, cookies, unlock, err := s.prepare(ctx, r, frontend.BookRankPath, NativeMemberLayoutListTip)
	defer unlock()
	if err != nil {
		return frontend.BookRankResult{}, err
	}
	view := frontend.BookRankView{PageContext: page.context, Outcome: frontend.RankRulesDenied, Message: page.message}
	status := http.StatusForbidden
	if page.access != NativeMemberLoginDenied {
		view, err = s.rankView(ctx, page, values)
		status = http.StatusOK
	}
	if err == nil {
		err = frontend.ValidateBookRankView(view)
	}
	if err != nil {
		return frontend.BookRankResult{}, nativeMemberPageEffectsFailure("ranking source/display", err, page.effects)
	}
	return frontend.BookRankResult{Status: status, View: view, SetCookies: cookies}, nil
}

func (s NativeHomepageRankRulesService) moneyRulesView(page nativeMemberResolvedPage, values legacy.RequestValues) (frontend.MoneyRulesView, error) {
	if page.envelope.Site == nil {
		return frontend.MoneyRulesView{}, ErrNativeHomepageRankRules
	}
	site := page.envelope.Site
	regular := legacy.TextFromString(site.MoneyRegular)
	view := frontend.MoneyRulesView{PageContext: page.context, Outcome: frontend.RankRulesReady,
		SourceVersion: page.display.Ver.String(), MoneyName: site.SiteMoneyName, CustomLayout: page.layout,
		Rewards: &frontend.MoneyRulesRewards{Post: legacy.CLRVisitLevelRegularZhCN(regular, 0), Reply: legacy.CLRVisitLevelRegularZhCN(regular, 1), Good: legacy.CLRVisitLevelRegularZhCN(regular, 2), Pinned: legacy.CLRVisitLevelRegularZhCN(regular, 3), Recommend: legacy.CLRVisitLevelRegularZhCN(regular, 4)}}
	back := values.Query.Get("backurl")
	if len(back) == 0 {
		back = values.Form.Get("backurl")
	}
	if len(back) == 0 {
		back = legacy.TextFromString("/myfile.html?siteid=" + page.context.SiteID)
	}
	decoded, err := legacy.URLDecode([]byte(back.String()), "utf-8")
	if err != nil {
		return view, err
	}
	target := nativeProfileViewReturn(decoded.String(), page.context)
	view.Return = frontend.RankRulesLink{Key: "return", Label: "\u8fd4\u56de\u6e90\u6765\u9875", URL: target}
	// None of these child capabilities are installed by this parent-page batch.
	view.Purchase = frontend.RankRulesLink{Key: "purchase", Label: "\u6211\u8981\u5728\u7ebf\u8d2d\u4e70", PendingReason: nativeRankRulesPending}
	for _, item := range [][2]string{{"time", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"}, {"level", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"}, {"medals", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219"}, {"group", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219"}} {
		view.Related = append(view.Related, frontend.RankRulesLink{Key: item[0], Label: item[1], PendingReason: nativeRankRulesPending})
	}
	if view.SourceVersion == "1" {
		view.VersionSwitch = nativeRankRulesTextSwitch()
		view.CustomLayout = nil
	}
	return view, nil
}

func (s NativeHomepageRankRulesService) LoadMoneyRulesPage(ctx context.Context, r *http.Request) (frontend.MoneyRulesResult, error) {
	page, values, cookies, unlock, err := s.prepare(ctx, r, frontend.MoneyRulesPath, NativeMemberLayoutView)
	defer unlock()
	if err != nil {
		return frontend.MoneyRulesResult{}, err
	}
	view := frontend.MoneyRulesView{PageContext: page.context, Outcome: frontend.RankRulesDenied, Message: page.message}
	status := http.StatusForbidden
	if page.access != NativeMemberLoginDenied {
		view, err = s.moneyRulesView(page, values)
		status = http.StatusOK
	}
	if err == nil {
		err = frontend.ValidateMoneyRulesView(view)
	}
	if err != nil {
		return frontend.MoneyRulesResult{}, nativeMemberPageEffectsFailure("money rules source/display", err, page.effects)
	}
	return frontend.MoneyRulesResult{Status: status, View: view, SetCookies: cookies}, nil
}

const nativeRankRulesPending = "\u6b64\u539f\u751f\u529f\u80fd\u5c1a\u672a\u63a5\u5165"

func nativeRankRulesTextSwitch() *frontend.BookListFragment {
	// Latest GetVS is an actually empty function; keep an explicit projection.
	return &frontend.BookListFragment{Template: `{{.Values.value}}`, Values: map[string]string{"value": ""}}
}
