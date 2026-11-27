package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeWaBaoRequest struct {
	Context                                                  frontend.PageContext
	Actor                                                    auth.NativeWaBaoActor
	MoneyName, WaitingSeconds, Denial, Version, RefreshToken string
	PageSize                                                 int64
	Values                                                   legacy.RequestValues
	Filter                                                   legacy.NativeMemberInputFilter
	Cookies                                                  []string
	Denied                                                   bool
	PasswordIdentity                                         *auth.NativeMemberPasswordIdentity
	session                                                  *ASPNETSession
	resolved                                                 *nativeMemberResolvedPage
	members                                                  NativeMemberPages
	indexAds                                                 *auth.WAPAdShowModel
	bindings                                                 NativeWaBaoBindings
	visit                                                    *nativeWaBaoVisitOnce
	page                                                     frontend.WaBaoPage
	originalBody                                             *nativeWaBaoOriginalBody
	// Release owns only the session opened for this request, never a service.
	Release func()
}

func (p NativeWaBaoRequest) Value(name string) (string, error) {
	value, err := legacy.NativeMemberRequestValue(p.Values, name, p.Filter)
	return value.String(), err
}

type NativeWaBaoRequestSource interface {
	PrepareWaBaoRequest(context.Context, *http.Request) (NativeWaBaoRequest, error)
}
type NativeWaBaoManagerSource interface {
	AuthorizeWaBaoManager(context.Context, *http.Request, NativeWaBaoRequest) ([]string, error)
}

type NativeWaBaoIndexSlots struct {
	Top, Down, Content *frontend.HomepageContent
	ChatNull           bool
	ChatRows           []frontend.WaBaoChatRow
}

type NativeWaBaoNicknameValue struct {
	UserID           int64
	IDName, Nickname string
}

// These are existing native shared services, not raw HTML/old Page fallbacks.
// Nickname must implement the latest original color/lookup branch; index slots
// must read actual game ads/chat and original content; Visit is the real prefix.
type NativeWaBaoPresentationSource interface {
	WaBaoNicknames(context.Context, NativeWaBaoRequest, []NativeWaBaoNicknameValue, bool) ([]*frontend.HomepageContent, error)
	WaBaoError(context.Context, NativeWaBaoRequest, error) (*frontend.HomepageContent, error)
	WaBaoIndexSlots(context.Context, NativeWaBaoRequest, int64) (NativeWaBaoIndexSlots, error)
	RecordWaBaoVisit(context.Context, *http.Request, NativeWaBaoRequest) error
}

type NativeWaBaoManagementPresentationSource interface {
	WaBaoManagementPassword(context.Context, *http.Request, NativeWaBaoRequest, frontend.WaBaoPage, *NativeWaBaoManagerFailure) (*frontend.WaBaoManagementPasswordView, error)
}

// An engine's actual native route table establishes control bindings. Existing
// disk assets or rewritten .aspx strings do not satisfy this check.
type NativeWaBaoBindings struct{ Engine *gin.Engine }

func (s NativeWaBaoBindings) Control(method, path string, q url.Values, reason string) frontend.WaBaoControl {
	if s.Engine != nil {
		for _, route := range s.Engine.Routes() {
			if route.Method == method && route.Path == path {
				target := path
				if q != nil {
					target += "?" + q.Encode()
				}
				return frontend.WaBaoControl{URL: target, Bound: true}
			}
		}
	}
	if reason == "" {
		reason = "\u539f\u751f\u529f\u80fd\u8def\u7531\u5c1a\u672a\u63a5\u5165"
	}
	return frontend.WaBaoControl{UnavailableReason: reason}
}

type NativeWaBaoService struct {
	Requests      NativeWaBaoRequestSource
	Management    NativeWaBaoManagerSource
	Presentation  NativeWaBaoPresentationSource
	WholeBody     *NativeGamesPagePresentation
	ModuleTargets NativeHomepageModuleTargetSource
	Business      auth.NativeWaBaoBusiness
	Bindings      NativeWaBaoBindings
}

var _ frontend.WaBaoPageService = NativeWaBaoService{}
var _ frontend.WaBaoManagementPasswordPageService = NativeWaBaoService{}

func NewNativeWaBaoService(s NativeWaBaoService) (*NativeWaBaoService, error) {
	if nativeMemberLoginMissing(s.Requests) || nativeMemberLoginMissing(s.Management) || nativeMemberLoginMissing(s.Presentation) ||
		nativeMemberLoginMissing(s.Business.Store) || nativeMemberLoginMissing(s.Business.Effects) || s.Business.TickCount == nil || s.Bindings.Engine == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return &s, nil
}

func nativeWaBaoPath(page frontend.WaBaoPage) string { return "/games/waBao/" + string(page) + ".html" }
func nativeWaBaoText(text string) *frontend.HomepageContent {
	if text == "" {
		return nil
	}
	return &frontend.HomepageContent{Template: `{{index .Values "text"}}`, Values: map[string]string{"text": text}}
}
func nativeWaBaoNumber(n int64) string { return strconv.FormatInt(n, 10) }
func nativeWaBaoQ(v frontend.WaBaoView, extra ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}
	for i := 0; i < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

func (s NativeWaBaoService) control(method, path string, q url.Values, denial string) frontend.WaBaoControl {
	if denial != "" {
		return frontend.WaBaoControl{UnavailableReason: denial}
	}
	return s.Bindings.Control(method, path, q, "")
}

type nativeWaBaoManagementStopped struct{ Cause *NativeWaBaoManagerFailure }

func (e *nativeWaBaoManagementStopped) Error() string {
	return "native waBao original management phase stopped"
}
func (e *nativeWaBaoManagementStopped) Unwrap() error { return e.Cause }

func (s NativeWaBaoService) authorize(ctx context.Context, r *http.Request, p NativeWaBaoRequest, result *frontend.WaBaoResult) error {
	cookies, err := s.Management.AuthorizeWaBaoManager(ctx, r, p)
	if err != nil {
		var failure *NativeWaBaoManagerFailure
		if !errors.As(err, &failure) || failure == nil {
			return err
		}
		if failure.Outcome == auth.NativeMemberPasswordLoginRequired {
			back := nativeWaBaoPath(frontend.WaBaoIndex) + "?" + url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}}.Encode()
			result.Status = http.StatusFound
			result.View = frontend.WaBaoView{}
			result.PasswordChallenge = nil
			result.LoginRedirect = "/waplogin.html?" + url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}, "backurl": {back}}.Encode()
			if redirectErr := frontend.ValidateWaBaoLoginRedirectResult(*result); redirectErr != nil {
				return redirectErr
			}
			return &nativeWaBaoManagementStopped{Cause: failure}
		}
		switch failure.Outcome {
		case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
			result.Status = http.StatusOK
		case "ROLE_FORBIDDEN":
			result.Status = http.StatusForbidden
		default:
			return err
		}
		display, ok := s.Presentation.(NativeWaBaoManagementPresentationSource)
		if !ok || nativeMemberLoginMissing(display) {
			return auth.ErrNativeWaBaoDependency
		}
		page := result.View.Page
		challenge, displayErr := display.WaBaoManagementPassword(ctx, r, p, page, failure)
		if displayErr != nil {
			return displayErr
		}
		if challenge == nil {
			return auth.ErrNativeWaBaoDependency
		}
		result.View = frontend.WaBaoView{}
		result.PasswordChallenge = challenge
		if displayErr = frontend.ValidateWaBaoManagementPasswordResult(*result, page); displayErr != nil {
			return displayErr
		}
		return &nativeWaBaoManagementStopped{Cause: failure}
	}
	if err = nativeMemberLoginCookies(cookies); err != nil {
		return err
	}
	result.SetCookies = append(result.SetCookies, cookies...)
	return nil
}

func nativeWaBaoSelf(r *http.Request, p NativeWaBaoRequest, page frontend.WaBaoPage) (string, error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", err
	}
	for _, values := range query {
		if len(values) != 1 {
			return "", auth.ErrNativeWaBaoDependency
		}
	}
	query.Set("siteid", p.Context.SiteID)
	query.Set("classid", p.Context.ClassID)
	target := nativeWaBaoPath(page) + "?" + query.Encode()
	if _, err = frontend.NativePageURL(target); err != nil {
		return "", err
	}
	return target, nil
}

func (s NativeWaBaoService) start(ctx context.Context, r *http.Request, page frontend.WaBaoPage) (NativeWaBaoRequest, frontend.WaBaoResult, error) {
	var result frontend.WaBaoResult
	if r == nil || r.URL == nil || r.URL.Path != nativeWaBaoPath(page) || nativeMemberLoginMissing(s.Requests) {
		return NativeWaBaoRequest{}, result, auth.ErrNativeWaBaoDependency
	}
	p, err := s.Requests.PrepareWaBaoRequest(ctx, r)
	if err != nil {
		return p, result, err
	}
	p.bindings = s.Bindings
	p.page = page
	if page == frontend.WaBaoIndex || page == frontend.WaBaoHistory {
		if s.WholeBody != nil {
			p.originalBody = &nativeWaBaoOriginalBody{Page: page, Request: r}
		}
	}
	fail := func(cause error) (NativeWaBaoRequest, frontend.WaBaoResult, error) {
		if p.Release != nil {
			p.Release()
		}
		p.Release = nil
		return p, result, cause
	}
	if p.Actor.SiteID <= 0 || p.Context.SiteID != nativeWaBaoNumber(p.Actor.SiteID) || p.Context.ClassID == "" || p.Context.Navigation == nil || p.PageSize < 1 || p.Actor.Now.IsZero() {
		return fail(auth.ErrNativeWaBaoDependency)
	}
	self, err := nativeWaBaoSelf(r, p, page)
	if err != nil {
		return fail(err)
	}
	result.Status = http.StatusOK
	result.SetCookies = slices.Clone(p.Cookies)
	result.View = frontend.WaBaoView{PageContext: frontend.ClonePageContext(p.Context), Page: page, SourceVersion: "2", MoneyName: p.MoneyName, WaitingSeconds: p.WaitingSeconds,
		AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true, ManagerConfirmed: true, ShowManagerControls: p.Actor.Manager, BackURL: self, Links: map[string]frontend.WaBaoControl{}}
	if p.Denied {
		result.Status = http.StatusForbidden
		result.View.Error = nativeWaBaoText(p.Denial)
	}
	if p.originalBody != nil {
		result.View.SourceVersion = p.Version
	}
	return p, result, nil
}

func (s NativeWaBaoService) links(v *frontend.WaBaoView) {
	bind := func(key, path string, q url.Values) { v.Links[key] = s.control(http.MethodGet, path, q, "") }
	bind("parent", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v))
	bind("home", "/wapindex.html", nativeWaBaoQ(*v, "classid", "0"))
	switch v.Page {
	case frontend.WaBaoIndex:
		i := v.Index
		bind("parent", "/Games/gamesindex.html", nativeWaBaoQ(*v))
		bind("balance", "/bbs/banklist.html", nativeWaBaoQ(*v, "key", i.UserID, "backurl", v.BackURL))
		for key, state := range map[string]string{"unopened": "0", "opened": "1", "won": "3", "past": "", "unredeemed": "4", "redeemed": "5"} {
			bind(key, nativeWaBaoPath(frontend.WaBaoBets), nativeWaBaoQ(*v, "touserid", i.UserID, "tostate", state))
		}
		bind("redeem", nativeWaBaoPath(frontend.WaBaoRedeem), nativeWaBaoQ(*v, "touserid", i.UserID))
		bind("refresh", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v, "r", i.RefreshToken))
		bind("details", nativeWaBaoPath(frontend.WaBaoBets), nativeWaBaoQ(*v, "toyear", i.Year, "content", i.Period))
		bind("ranking", nativeWaBaoPath(frontend.WaBaoRanking), nativeWaBaoQ(*v, "nid", "waBao", "type", "1"))
		bind("rank", nativeWaBaoPath(frontend.WaBaoRank), nativeWaBaoQ(*v))
		bind("history", nativeWaBaoPath(frontend.WaBaoHistory), nativeWaBaoQ(*v))
		bind("rules", nativeWaBaoPath(frontend.WaBaoInfo), nativeWaBaoQ(*v))
		bind("chat-more", "/games/chat/book_re.html", nativeWaBaoQ(*v, "nid", "waBao"))
	case frontend.WaBaoDoit, frontend.WaBaoRebate:
		bind("home", "/wapindex.html", url.Values{"siteid": {v.SiteID}})
		if v.Page == frontend.WaBaoRebate {
			bind("parent", nativeWaBaoPath(frontend.WaBaoRanking), nativeWaBaoQ(*v))
		}
		v.Links["success-return"] = v.Links["parent"]
	case frontend.WaBaoHistory:
		bind("success-return", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v, "id", v.History.GameID, "lpage", v.History.LPage))
	case frontend.WaBaoBets:
		bind("success-return", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v, "id", v.Bets.GameID, "lpage", v.Bets.LPage))
	case frontend.WaBaoRedeem:
		bind("success-return", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v, "nid", v.Redeem.GameID, "lpage", v.Redeem.LPage))
	case frontend.WaBaoWinners:
		bind("parent", nativeWaBaoPath(frontend.WaBaoRank), nativeWaBaoQ(*v))
	case frontend.WaBaoRanking:
		for _, kind := range []string{"0", "1"} {
			bind("rank-"+kind, nativeWaBaoPath(frontend.WaBaoRanking), nativeWaBaoQ(*v, "type", kind, "id", v.Ranking.GameID))
		}
		if v.ShowManagerControls {
			bind("rank-2", nativeWaBaoPath(frontend.WaBaoRanking), nativeWaBaoQ(*v, "type", "2", "id", v.Ranking.GameID))
		}
		bind("rebate", nativeWaBaoPath(frontend.WaBaoRebate), nativeWaBaoQ(*v))
		bind("parent", nativeWaBaoPath(frontend.WaBaoIndex), nativeWaBaoQ(*v, "nid", v.Ranking.GameID))
		bind("home", "/Games/gamesindex.html", nativeWaBaoQ(*v))
	}
	if v.ShowManagerControls && (v.Page == frontend.WaBaoIndex || v.Page == frontend.WaBaoRanking) {
		bind("configuration", "/games/waBao/classconfigall.html", nativeWaBaoQ(*v, "backtype", "wap"))
		bind("clear", "/games/waBao/admin_bet.html", nativeWaBaoQ(*v))
	}
}

func (s NativeWaBaoService) draws(v frontend.WaBaoView, rows []auth.NativeWaBaoRound) []frontend.WaBaoDraw {
	var result []frontend.WaBaoDraw
	for _, row := range rows {
		item := frontend.WaBaoDraw{Year: row.Year, Period: nativeWaBaoNumber(row.Period), Balls: row.Balls, Waiting: row.State == 0}
		switch row.State {
		case 0:
			item.StateLabel = "\u4e0b\u6ce8\u4e2d"
		case 1:
			item.StateLabel = "\u5f85\u8fd4\u5956"
		case 2:
			item.StateLabel = "\u5df2\u7ed3\u675f"
		default:
			item.StateLabel = "\u5f02\u5e38\u72b6\u6001"
		}
		if v.Page != frontend.WaBaoIndex || !item.Waiting {
			item.Details = s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoBets), nativeWaBaoQ(v, "toyear", row.Year, "content", item.Period), "")
		}
		result = append(result, item)
	}
	return result
}

func (s NativeWaBaoService) betRows(ctx context.Context, p NativeWaBaoRequest, v frontend.WaBaoView, rows []auth.NativeWaBaoBet) ([]frontend.WaBaoBetRow, error) {
	if rows == nil {
		return nil, nil
	}
	var result []frontend.WaBaoBetRow
	values := make([]NativeWaBaoNicknameValue, len(rows))
	for i, row := range rows {
		values[i] = NativeWaBaoNicknameValue{UserID: row.UserID, Nickname: row.Nickname}
	}
	names, err := s.Presentation.WaBaoNicknames(ctx, p, values, true)
	if err != nil {
		return nil, err
	}
	if len(names) != len(rows) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	for i, row := range rows {
		nickname := names[i]
		if nickname == nil {
			return nil, auth.ErrNativeWaBaoDependency
		}
		item := frontend.WaBaoBetRow{Time: row.BetTime.Format("02\u65e515:04"), Year: row.Year, Period: nativeWaBaoNumber(row.Period), UserID: nativeWaBaoNumber(row.UserID), PlayName: auth.WaBaoPlayName(row.Type), Content: row.Content, Count: nativeWaBaoNumber(row.Num), BetMoney: nativeWaBaoNumber(row.BetMoney), ShowReturn: row.GetMoney > 0, ReturnMoney: nativeWaBaoNumber(row.GetMoney), Nickname: nickname}
		if row.State == 0 {
			item.Result = "\u5f85\u5f00\u5956"
		} else if row.State == 1 {
			item.Result = "\u5df2\u5f00\u5956"
		}
		if row.State == 1 && row.GetMoney == 0 {
			item.Result += "\u672a\u4e2d\u5956"
		}
		if row.State == 1 && row.GetMoney > 0 {
			item.Result += "\u4e2d\u5956"
			if row.Attribute == 0 {
				item.Result += "\u672a\u5151\u5956"
			} else if row.Attribute == 1 {
				item.Result += "\u5df2\u5151\u5956"
			}
		}
		item.User = s.control(http.MethodGet, "/bbs/userinfo.html", url.Values{"siteid": {v.SiteID}, "touserid": {item.UserID}, "backurl": {v.BackURL}}, "")
		result = append(result, item)
	}
	return result, nil
}

func nativeWaBaoFilterNumber(p NativeWaBaoRequest, key string) (*int64, error) {
	text, err := p.Value(key)
	if err != nil {
		return nil, err
	}
	if !auth.WaBaoNumeric(text) {
		return nil, nil
	}
	value, err := legacy.ParseInt64(text)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func nativeWaBaoPageWindow(p NativeWaBaoRequest, count func() (int64, error)) (auth.NativeWaBaoListWindow, error) {
	totalText, err := p.Value("getTotal")
	if err != nil {
		return auth.NativeWaBaoListWindow{}, err
	}
	var total int64
	if totalText != "" && totalText != "0" {
		total, err = legacy.ParseInt64(totalText)
		if total > 2147483647 {
			err = legacy.ErrCLROverflow
		}
	} else {
		total, err = count()
	}
	if err != nil || total < 0 {
		if err == nil {
			err = auth.ErrNativeWaBaoDependency
		}
		return auth.NativeWaBaoListWindow{}, err
	}
	pageText, err := p.Value("page")
	if err != nil {
		return auth.NativeWaBaoListWindow{}, err
	}
	page := int64(1)
	if pageText != "" {
		page, err = legacy.ParseInt64(pageText)
		if err != nil {
			return auth.NativeWaBaoListWindow{}, err
		}
	}
	page, err = auth.WAPCheckCurrentPage(total, p.PageSize, page)
	if err != nil {
		return auth.NativeWaBaoListWindow{}, err
	}
	return auth.NativeWaBaoListWindow{Size: p.PageSize, Page: page, Total: total}, nil
}

func (s NativeWaBaoService) pagination(p NativeWaBaoRequest, v frontend.WaBaoView, w auth.NativeWaBaoListWindow, q url.Values) *frontend.HomepageContent {
	// Native translation of the latest six-argument WAPReferenceGetPageLink,
	// including its boundary links and original version-2 jump form. Backend
	// emits values/typed URLs, not source HTML or a reduced four-link redesign.
	pages := w.Total / w.Size
	if w.Total%w.Size != 0 {
		pages++
	}
	link := func(page int64) frontend.WaBaoControl {
		query, _ := url.ParseQuery(q.Encode())
		query.Set("page", nativeWaBaoNumber(page))
		return s.control(http.MethodGet, nativeWaBaoPath(v.Page), query, "")
	}
	previous, next := link(w.Page-1), link(w.Page+1)
	content := &frontend.HomepageContent{Values: map[string]string{"current": nativeWaBaoNumber(w.Page), "pages": nativeWaBaoNumber(pages), "total": nativeWaBaoNumber(w.Total), "next-value": nativeWaBaoNumber(w.Page + 1), "previous": previous.URL, "next": next.URL, "path": nativeWaBaoPath(v.Page), "base": nativeWaBaoPath(v.Page) + "?" + q.Encode()}, Lists: map[string][]frontend.HomepageItem{}}
	if p.Version != "1" && p.Version != "2" {
		items := []frontend.HomepageItem{}
		start := ((w.Page+7)/8-1)*8 + 1
		for page := start; page < start+8 && page <= pages; page++ {
			control := link(page)
			key := nativeWaBaoNumber(page)
			item := frontend.HomepageItem{Key: key, Label: key, URL: control.URL, PendingReason: control.UnavailableReason}
			if page == w.Page {
				item.Detail = "current"
			}
			items = append(items, item)
		}
		content.Lists["pages"] = items
		prior := ""
		if w.Page > 1 {
			prior = `<a href="{{index .Values "previous"}}" class="prev">&nbsp;&nbsp;</a>`
		}
		content.Values["jump-title"] = "\u8f93\u5165\u9875\u7801\uff0c\u6309\u56de\u8f66\u5feb\u901f\u8df3\u8f6c"
		content.Values["pages-title"] = "\u5171 " + nativeWaBaoNumber(pages) + " \u9875"
		content.Values["pages-label"] = " / " + nativeWaBaoNumber(pages) + " \u9875"
		content.Values["next-label"] = "\u4e0b\u4e00\u9875"
		content.Template = `<div class="pgs cl"><div class="pg">` + prior + `{{range .Lists.pages}}{{if eq .Detail "current"}}<strong>{{.Label}}</strong>{{else}}<a href="{{.URL}}">{{.Label}}</a>{{end}}{{end}}<label><input type="text" name="custompage" class="px" size="2" title="{{index .Values "jump-title"}}" value="{{index .Values "next-value"}}" onkeydown="if(event.keyCode==13) {window.location={{index .Values "base"}} + '&amp;page=' + this.value;; doane(event);}"><span title="{{index .Values "pages-title"}}">{{index .Values "pages-label"}}</span></label> <a href="{{index .Values "next"}}" class="nxt">{{index .Values "next-label"}}</a></div></div>`
		return content
	}
	if pages <= 0 {
		return nil
	}
	keys := []string{"action", "siteid", "classid", "content", "lpage", "getTotal"}
	if v.Page == frontend.WaBaoBets {
		keys = []string{"action", "siteid", "classid", "content", "toyear", "touserid", "tostate", "lpage", "getTotal"}
	}
	if v.Page == frontend.WaBaoWinners {
		keys = []string{"action", "siteid", "classid", "typeid", "lpage", "getTotal"}
	}
	if v.Page == frontend.WaBaoRanking {
		keys = []string{"siteid", "classid", "nid", "type", "getTotal"}
	}
	var inputs strings.Builder
	for _, key := range keys {
		content.Values["parameter-"+key] = q.Get(key)
		inputs.WriteString(` <input type="hidden" name="` + key + `" value="{{index .Values "parameter-` + key + `"}}" /> `)
	}
	content.Template = `<div class="btBox"><div class="bt2"><a href="{{index .Values "next"}}">` + "\u4e0b\u4e00\u9875" + `</a> <a href="{{index .Values "previous"}}">` + "\u4e0a\u4e00\u9875" + `</a> </div></div><div class="showpage">` + "\u7b2c " + `{{index .Values "current"}}/{{index .Values "pages"}}` + " \u9875\uff0c\u5171 " + `{{index .Values "total"}}` + " \u6761 " + `<form name="go" method="get" action="{{index .Values "path"}}"><input type="text" name="page" value="{{index .Values "current"}}" style="width:30px" data-role="none"/>` + inputs.String() + `<input type="submit" name="go" class="urlbtn" value="` + "\u7ffb\u9875" + `" data-role="none"/></form></div>`
	return content
}

func (s NativeWaBaoService) prepareBet(ctx context.Context, p NativeWaBaoRequest, v *frontend.WaBaoView) (*auth.NativeWaBaoConfig, *auth.NativeWaBaoRound, error) {
	id, err := p.Value("id")
	if err != nil {
		return nil, nil, err
	}
	roundID, err := legacy.ParseInt64(id)
	if err != nil {
		return nil, nil, err
	}
	play, err := p.Value("mywaBao")
	if err != nil {
		return nil, nil, err
	}
	playID, err := legacy.ParseInt64(play)
	if err != nil || auth.WaBaoPlayName(playID) == " " {
		return nil, nil, auth.ErrNativeWaBaoDependency
	}
	config, err := s.Business.Store.Config(ctx, p.Actor.SiteID)
	if err != nil {
		return nil, nil, err
	}
	if config == nil {
		return nil, nil, errors.New("\u6b64\u6e38\u620f\u8fd8\u6ca1\u6709\u914d\u7f6e\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u914d\u7f6e\uff01")
	}
	min, err := legacy.ParseInt64(config.Slot(8))
	if err != nil {
		return nil, nil, err
	}
	max, err := legacy.ParseInt64(config.Slot(9))
	if err != nil {
		return nil, nil, err
	}
	percent, err := legacy.ParseInt64(config.Slot(0))
	if err != nil {
		return nil, nil, err
	}
	round, err := s.Business.Store.Round(ctx, p.Actor.SiteID, roundID)
	if err != nil {
		return nil, nil, err
	}
	if round == nil {
		return nil, nil, errors.New("\u4e0d\u5b58\u5728\u6b64\u671f\uff01")
	}
	selected, err := p.Value("selurl")
	if err != nil {
		return nil, nil, err
	}
	action, err := p.Value("action")
	if err != nil {
		return nil, nil, err
	}
	if action == "sel" {
		value, err := p.Value("selcontent")
		if err != nil {
			return nil, nil, err
		}
		selected += "," + value
	}
	num := int64(0)
	if action == "sel" {
		num = auth.WaBaoCountNum(selected)
	}
	seconds, err := auth.WaBaoLeftSeconds(round.OpenTime, p.Actor.Now)
	if err != nil {
		return nil, nil, err
	}
	left, err := auth.WAPReferenceDateSecondsText(seconds, legacy.TextFromString(p.Context.Lang), 0)
	if err != nil {
		return nil, nil, err
	}
	b := &frontend.WaBaoBetData{PlayID: play, RoundID: nativeWaBaoNumber(round.ID), Period: nativeWaBaoNumber(round.Period), Money: nativeWaBaoNumber(p.Actor.Money), LeftTime: left.String(), Odds: config.Slot(int(playID)), Min: nativeWaBaoNumber(min), Max: nativeWaBaoNumber(max), Num: nativeWaBaoNumber(num), Selected: selected, SelectionActive: action == "sel", FeeShown: percent != 0, FeePercent: nativeWaBaoNumber(percent), FeeComplement: nativeWaBaoNumber(100 - percent)}
	denial := p.Denial
	if p.Actor.UserID == 0 {
		denial = "\u8bf7\u5148\u767b\u5f55\uff01"
	}
	if round.State != 0 {
		denial = "\u6b64\u671f\u5df2\u7ed3\u675f\u4e0b\u6ce8\uff01"
	} else if seconds < 10 {
		denial = "\u6700\u540e10\u79d2\u4e0d\u80fd\u6295\u6ce8\u4e86\uff01"
	}
	b.Form = s.control(http.MethodPost, nativeWaBaoPath(frontend.WaBaoDoit), nil, denial)
	options := map[string][]string{"2": {"9", "10", "11", "12"}, "3": {"8", "13"}, "4": {"7", "14"}, "5": {"6", "15"}, "6": {"5", "16"}, "13": {"4", "17"}, "14": {"1", "2", "3", "4", "5", "6"}, "15": {"1", "2", "3", "4", "5", "6"}, "16": {"0"}}
	if values := options[play]; len(values) > 0 {
		b.Reset = s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoDoit), nativeWaBaoQ(*v, "action", "", "mywaBao", play, "id", b.RoundID, "selcontent", "", "selurl", ""), denial)
		for _, value := range values {
			b.Choices = append(b.Choices, s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoDoit), nativeWaBaoQ(*v, "action", "sel", "mywaBao", play, "id", b.RoundID, "selcontent", value, "selurl", selected), denial))
		}
	} else {
		b.SelectionActive = false
	}
	v.Bet = b
	v.Title = "\u4e0b\u6ce8" + p.MoneyName
	return config, round, nil
}

func (s NativeWaBaoService) load(ctx context.Context, r *http.Request, p NativeWaBaoRequest, result *frontend.WaBaoResult) error {
	v := &result.View
	switch v.Page {
	case frontend.WaBaoIndex:
		if p.Denied {
			return auth.ErrNativeWaBaoDependency
		}
		config, round, err := s.Business.Index(ctx, p.Actor)
		if err != nil {
			return err
		}
		seconds, err := auth.WaBaoLeftSeconds(round.OpenTime, p.Actor.Now)
		if err != nil {
			return err
		}
		left, err := auth.WAPReferenceDateSecondsText(seconds, legacy.TextFromString(p.Context.Lang), 0)
		if err != nil {
			return err
		}
		filter := auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID, BookID: &round.ID}
		total, err := s.Business.Store.BetTotal(ctx, filter)
		if err != nil {
			return err
		}
		show := int64(5)
		if config.Slot(11) != "" {
			show, err = legacy.ParseInt64(config.Slot(11))
			if err != nil {
				return err
			}
		}
		var slots NativeWaBaoIndexSlots
		phases, phased := s.Presentation.(NativeWaBaoIndexPhaseSource)
		var raw NativeWaBaoIndexRead
		if s.WholeBody != nil && !phased {
			return auth.ErrNativeWaBaoDependency
		}
		// Latest Page_Load reads chat before recent rounds, then records Visit.
		if phased {
			raw, err = phases.ReadWaBaoIndexSlots(ctx, p, show)
		} else {
			slots, err = s.Presentation.WaBaoIndexSlots(ctx, p, show)
		}
		if err != nil {
			return err
		}
		rows, err := s.Business.Store.Rounds(ctx, auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID, Opened: true}, auth.NativeWaBaoListWindow{Size: 5, Page: 1, Total: 5})
		if err != nil {
			return err
		}
		i := &frontend.WaBaoIndexData{UserID: nativeWaBaoNumber(p.Actor.UserID), Money: nativeWaBaoNumber(p.Actor.Money), RoundID: nativeWaBaoNumber(round.ID), Period: nativeWaBaoNumber(round.Period), LeftTime: left.String(), RefreshToken: p.RefreshToken, LocalMoney: nativeWaBaoNumber(total), Year: strconv.Itoa(p.Actor.Now.Year()), Draws: s.draws(*v, rows)}
		for _, play := range []int64{1, 17, 14, 15, 16, 2, 3, 4, 5, 6, 13} {
			item := frontend.WaBaoPlay{ID: nativeWaBaoNumber(play), Enabled: config.Slot(int(play)) != "0"}
			if item.Enabled {
				item.Control = s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoDoit), nativeWaBaoQ(*v, "mywaBao", item.ID, "id", i.RoundID), "")
			}
			i.Plays = append(i.Plays, item)
		}
		if err = s.Presentation.RecordWaBaoVisit(ctx, r, p); err != nil {
			return err
		}
		if s.WholeBody != nil {
			slots, err = s.originalIndexSlots(ctx, p, raw)
		} else if phased {
			slots, err = phases.ProjectWaBaoIndexSlots(ctx, p, raw)
		}
		if err != nil {
			return err
		}
		i.ChatShown, i.ChatListNull, i.ChatRows = show > 0, show > 0 && slots.ChatNull, slots.ChatRows
		i.Content = slots.Content
		i.ChatForm = s.control(http.MethodPost, "/games/chat/book_re.html", nil, "")
		v.Index, v.Title, v.AdTop, v.AdDown = i, "\u6316\u5b9d\u7adf\u731c", slots.Top, slots.Down
		v.FinalError = v.Error
	case frontend.WaBaoDoit:
		config, round, err := s.prepareBet(ctx, p, v)
		if err != nil {
			return err
		}
		if p.Actor.UserID == 0 {
			result.Status = 401
			v.Error = nativeWaBaoText("\u8bf7\u5148\u767b\u5f55\uff01")
		} else if round.State != 0 {
			result.Status = 409
			v.Error = nativeWaBaoText("\u6b64\u671f\u5df2\u7ed3\u675f\u4e0b\u6ce8\uff01")
		} else {
			seconds, err := auth.WaBaoLeftSeconds(round.OpenTime, p.Actor.Now)
			if err != nil {
				return err
			}
			if seconds < 10 {
				result.Status = 409
				v.Error = nativeWaBaoText("\u6700\u540e10\u79d2\u4e0d\u80fd\u6295\u6ce8\u4e86\uff01")
				break
			}
			limit, err := legacy.ParseInt64(config.Slot(18))
			if err != nil {
				return err
			}
			count, err := s.Business.Store.CountBets(ctx, auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID, UserID: &p.Actor.UserID, BookID: &round.ID})
			if err != nil {
				return err
			}
			if limit != 0 && count >= limit {
				result.Status = 429
				v.Error = nativeWaBaoText("\u6bcf\u671f\u6700\u591a\u4e0b" + nativeWaBaoNumber(limit) + "\u6ce8\uff01\u60a8\u5df2\u4e0b" + nativeWaBaoNumber(count) + "\u6ce8\u4e86\uff01")
				v.Bet.Form = frontend.WaBaoControl{UnavailableReason: v.Error.Values["text"]}
			}
		}
	case frontend.WaBaoInfo:
		config, err := s.Business.Store.Config(ctx, p.Actor.SiteID)
		if err != nil {
			return err
		}
		if config == nil {
			config = &auth.NativeWaBaoConfig{}
		}
		percent := config.Slot(0)
		if config.Config == "" {
			percent = "\u672a\u914d\u7f6e"
		}
		v.Rules = &frontend.WaBaoRulesData{Second: config.Slot(7), Percent: percent, Min: config.Slot(8), Max: config.Slot(9), LimitCount: config.Slot(18), LimitMoney: config.Slot(19), LimitPlayMoney: config.Slot(20)}
		v.Title = "\u6316\u5b9d\u6e38\u620f\u89c4\u5219"
		v.Error = nil
	case frontend.WaBaoHistory, frontend.WaBaoBets, frontend.WaBaoWinners:
		filter := auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID}
		period, err := p.Value("content")
		if err != nil {
			return err
		}
		lpage, err := p.Value("lpage")
		if err != nil {
			return err
		}
		filter.Period, err = nativeWaBaoFilterNumber(p, "content")
		if err != nil {
			return err
		}
		query := nativeWaBaoQ(*v, "action", "class", "content", period, "lpage", lpage)
		var count func() (int64, error)
		if v.Page == frontend.WaBaoHistory {
			year, err := p.Value("toyears")
			if err != nil {
				return err
			}
			if auth.WaBaoNumeric(year) {
				filter.Year = year
			}
			if err := s.historyRead(ctx, p, v, filter, year, period, lpage, query); err != nil {
				return err
			}
		} else if v.Page == frontend.WaBaoBets {
			year, err := p.Value("toyear")
			if err != nil {
				return err
			}
			user, err := p.Value("touserid")
			if err != nil {
				return err
			}
			state, err := p.Value("tostate")
			if err != nil {
				return err
			}
			filter.UserID, err = nativeWaBaoFilterNumber(p, "touserid")
			if err != nil {
				return err
			}
			filter.State = state
			// Original list does not filter years even though the form/statistics do.
			count = func() (int64, error) { return s.Business.Store.CountBets(ctx, filter) }
			w, err := nativeWaBaoPageWindow(p, count)
			if err != nil {
				return err
			}
			rows, err := s.Business.Store.Bets(ctx, filter, &w)
			if err != nil {
				return err
			}
			items, err := s.betRows(ctx, p, *v, rows)
			if err != nil {
				return err
			}
			data := &frontend.WaBaoBetsData{Year: year, Period: period, UserID: user, State: state, LPage: lpage, GameID: "waBao", ListNull: rows == nil, Rows: items, Form: s.control(http.MethodGet, nativeWaBaoPath(v.Page), nil, "")}
			if auth.WaBaoNumeric(year) && auth.WaBaoNumeric(period) {
				stats, err := s.Business.Store.Statistics(ctx, auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID, Year: year, Period: filter.Period})
				if err != nil {
					return err
				}
				data.Statistics = &frontend.WaBaoStatistics{People: stats.People, Money: stats.Money, Count: stats.Count, Winners: stats.Winners, WinningCount: stats.WinningCount, Prize: stats.Prize}
			}
			v.Bets, v.Title = data, "\u6295\u6ce8\u660e\u7ec6"
			query.Set("toyear", year)
			query.Set("touserid", user)
			query.Set("tostate", state)
			query.Set("getTotal", nativeWaBaoNumber(w.Total))
			v.Pagination = s.pagination(p, *v, w, query)
		} else {
			filter.Period = nil
			filter.Type, err = nativeWaBaoFilterNumber(p, "typeid")
			if err != nil {
				return err
			}
			typeid, err := p.Value("typeid")
			if err != nil {
				return err
			}
			count = func() (int64, error) { return s.Business.Store.CountBets(ctx, filter) }
			w, err := nativeWaBaoPageWindow(p, count)
			if err != nil {
				return err
			}
			rows, err := s.Business.Store.Winners(ctx, filter, w)
			if err != nil {
				return err
			}
			data := &frontend.WaBaoWinnersData{ListNull: rows == nil}
			values := make([]NativeWaBaoNicknameValue, len(rows))
			for i, row := range rows {
				values[i] = NativeWaBaoNicknameValue{IDName: row.IDName, Nickname: row.Nickname}
			}
			names, err := s.Presentation.WaBaoNicknames(ctx, p, values, false)
			if err != nil {
				return err
			}
			if len(names) != len(rows) {
				return auth.ErrNativeWaBaoDependency
			}
			for i, row := range rows {
				nick := names[i]
				if nick == nil {
					return auth.ErrNativeWaBaoDependency
				}
				data.Rows = append(data.Rows, frontend.WaBaoWinnerRow{Position: strconv.Itoa(i + 1), Count: nativeWaBaoNumber(row.Num), Attribute: nativeWaBaoNumber(row.Attribute), Nickname: nick})
			}
			v.Winners, v.Title = data, "\u9ad8\u624b\u6392\u884c\u699c\u5355"
			query.Del("content")
			query.Set("typeid", typeid)
			query.Set("getTotal", nativeWaBaoNumber(w.Total))
			v.Pagination = s.pagination(p, *v, w, query)
		}
	case frontend.WaBaoRedeem:
		lpage, err := p.Value("lpage")
		if err != nil {
			return err
		}
		data := &frontend.WaBaoRedeemData{LPage: lpage, GameID: "waBao", Redeem: s.control(http.MethodGet, nativeWaBaoPath(v.Page), nativeWaBaoQ(*v, "action", "add"), p.Denial)}
		if p.Actor.UserID == 0 {
			result.Status = 401
			v.Error = nativeWaBaoText("\u8bf7\u5148\u767b\u5f55\uff01")
			data.Redeem = frontend.WaBaoControl{UnavailableReason: "\u8bf7\u5148\u767b\u5f55\uff01"}
		} else if !p.Denied {
			rows, err := s.Business.Store.Bets(ctx, auth.NativeWaBaoFilter{SiteID: p.Actor.SiteID, UserID: &p.Actor.UserID, Redeemable: true}, nil)
			if err != nil {
				return err
			}
			data.ListNull = rows == nil
			data.Rows, err = s.betRows(ctx, p, *v, rows)
			if err != nil {
				return err
			}
			var total int64
			for _, row := range rows {
				total += row.GetMoney
			}
			data.Total = nativeWaBaoNumber(total) + ".00"
		}
		v.Redeem, v.Title = data, "\u6211\u8981\u5151\u5956"
	case frontend.WaBaoRank:
		data := &frontend.WaBaoRankData{}
		for _, play := range []int64{1, 17, 2, 3, 4, 5, 6, 13, 14, 15, 16} {
			data.Choices = append(data.Choices, s.control(http.MethodGet, nativeWaBaoPath(frontend.WaBaoWinners), nativeWaBaoQ(*v, "typeid", nativeWaBaoNumber(play)), ""))
		}
		v.Rank, v.Title, v.Error = data, "\u9ad8\u624b\u6392\u884c\u699c\u5355", nil
	case frontend.WaBaoRanking:
		kind, err := p.Value("type")
		if err != nil {
			return err
		}
		if !auth.WaBaoNumeric(kind) {
			kind = "1"
		}
		v.Ranking = &frontend.WaBaoRankingData{Type: kind, GameID: "waBao", GameName: "\u6316\u5b9d", ListNull: false}
		v.Title = "\u6316\u5b9d\u6392\u884c\u699c"
		if kind == "2" {
			if err = s.authorize(ctx, r, p, result); err != nil {
				return err
			}
		}
		w, err := nativeWaBaoPageWindow(p, func() (int64, error) { return s.Business.Store.CountRanks(ctx, p.Actor.SiteID, kind) })
		if err != nil {
			return err
		}
		rows, err := s.Business.Store.Ranks(ctx, p.Actor.SiteID, kind, &w, 0)
		if err != nil {
			return err
		}
		data := &frontend.WaBaoRankingData{Type: kind, GameID: "waBao", GameName: "\u6316\u5b9d", ListNull: rows == nil}
		values := make([]NativeWaBaoNicknameValue, len(rows))
		for i, row := range rows {
			values[i] = NativeWaBaoNicknameValue{UserID: row.UserID, Nickname: row.Nickname}
		}
		names, err := s.Presentation.WaBaoNicknames(ctx, p, values, false)
		if err != nil {
			return err
		}
		if len(names) != len(rows) {
			return auth.ErrNativeWaBaoDependency
		}
		for i, row := range rows {
			nick := names[i]
			if nick == nil {
				return auth.ErrNativeWaBaoDependency
			}
			user := nativeWaBaoNumber(row.UserID)
			data.Rows = append(data.Rows, frontend.WaBaoRankingRow{Position: nativeWaBaoNumber((w.Page-1)*w.Size + int64(i) + 1), UserID: user, Times: nativeWaBaoNumber(row.RankTimes), Money: nativeWaBaoNumber(row.RankMoney), Nickname: nick, User: s.control(http.MethodGet, "/bbs/userinfo.html", nativeWaBaoQ(*v, "touserid", user, "backurl", v.BackURL), "")})
		}
		v.Ranking, v.Title = data, "\u6316\u5b9d\u6392\u884c\u699c"
		q := nativeWaBaoQ(*v, "nid", "waBao", "type", kind, "getTotal", nativeWaBaoNumber(w.Total))
		v.Pagination = s.pagination(p, *v, w, q)
	case frontend.WaBaoRebate:
		v.Rebate = &frontend.WaBaoRebateData{Num: "0", Percent: "2", Message: "\u6839\u636e\u8fd4\u5229\u6d3b\u52a8\uff0c\u60a8\u83b7\u5f97[per]%\u7684\u8fd4\u5229\u5956\u52b1\uff0c\u5408\u8ba1[money]" + p.MoneyName + "\uff0c\u611f\u8c22\u60a8\u5bf9" + p.Context.SiteName + "\u7684\u652f\u6301\uff01", Form: s.control(http.MethodPost, nativeWaBaoPath(v.Page), nil, p.Denial)}
		v.Title = "\u6316\u5b9d\u8fd4\u5229"
		if err := s.authorize(ctx, r, p, result); err != nil {
			return err
		}
	default:
		return auth.ErrNativeWaBaoDependency
	}
	s.links(v)
	return s.finishOriginalBody(ctx, r, p, v)
}

func (s NativeWaBaoService) LoadWaBaoPage(ctx context.Context, r *http.Request, page frontend.WaBaoPage) (frontend.WaBaoResult, error) {
	p, result, err := s.start(ctx, r, page)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	// Reads must not silently dispatch the original redemption or rebate writes.
	action, err := p.Value("action")
	if err != nil {
		return result, err
	}
	if action == "gomod" || page == frontend.WaBaoRedeem && action == "add" {
		return result, auth.ErrNativeWaBaoDependency
	}
	err = s.load(ctx, r, p, &result)
	var stopped *nativeWaBaoManagementStopped
	if errors.As(err, &stopped) {
		return result, nil
	}
	return result, err
}

func nativeWaBaoCommandContext(p NativeWaBaoRequest, site, class, sid string, withSID bool) error {
	if site != p.Context.SiteID || class != p.Context.ClassID {
		return auth.ErrNativeWaBaoDependency
	}
	if withSID {
		original, err := p.Value("sid")
		if err != nil || original != sid {
			return auth.ErrNativeWaBaoDependency
		}
	}
	if p.Denied {
		return errors.New(p.Denial)
	}
	return nil
}

func (s NativeWaBaoService) outcome(ctx context.Context, p NativeWaBaoRequest, result *frontend.WaBaoResult, out auth.NativeWaBaoOutcome, cause error) error {
	result.Status = out.Status
	result.View.Info = out.Info
	result.View.MutationCommitted = out.Committed
	result.View.OriginalNoMutationSuccessConfirmed = out.OriginalNoMutationSuccessConfirmed
	if out.Message != "" {
		result.View.Error = nativeWaBaoText(out.Message)
	}
	if cause != nil {
		content, err := s.Presentation.WaBaoError(ctx, p, cause)
		if err != nil {
			return err
		}
		if content == nil {
			return auth.ErrNativeWaBaoDependency
		}
		result.View.Error = content
		result.View.Info = ""
		result.View.MutationCommitted = false
		result.View.OriginalNoMutationSuccessConfirmed = false
	}
	return nil
}

func (s NativeWaBaoService) SubmitWaBaoBet(ctx context.Context, r *http.Request, command frontend.WaBaoBetCommand) (frontend.WaBaoResult, error) {
	p, result, err := s.start(ctx, r, frontend.WaBaoDoit)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	if r.Method != http.MethodPost || command.Action != "gomod" {
		return result, auth.ErrNativeWaBaoDependency
	}
	if err = nativeWaBaoCommandContext(p, command.SiteID, command.ClassID, command.SID, true); err != nil {
		return result, err
	}
	config, round, err := s.prepareBet(ctx, p, &result.View)
	if err != nil {
		return result, err
	}
	rawRound, _ := p.Value("id")
	rawPlay, _ := p.Value("mywaBao")
	if rawRound != command.RoundID || rawPlay != command.PlayID {
		return result, auth.ErrNativeWaBaoDependency
	}
	out, cause := s.Business.Bet(ctx, p.Actor, *config, *round, command.PlayID, command.Content, command.Money)
	if out.Status == http.StatusOK {
		result.View.Bet.Num = nativeWaBaoNumber(auth.WaBaoCountNum(command.Content))
	}
	if err = s.outcome(ctx, p, &result, out, cause); err != nil {
		return result, err
	}
	s.links(&result.View)
	return result, nil
}

func (s NativeWaBaoService) RedeemWaBao(ctx context.Context, r *http.Request, command frontend.WaBaoRedeemCommand) (frontend.WaBaoResult, error) {
	p, result, err := s.start(ctx, r, frontend.WaBaoRedeem)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	if r.Method != http.MethodGet || command.Action != "add" {
		return result, auth.ErrNativeWaBaoDependency
	}
	if err = nativeWaBaoCommandContext(p, command.SiteID, command.ClassID, "", false); err != nil {
		return result, err
	}
	out, cause := s.Business.Redeem(ctx, p.Actor)
	if err = s.load(ctx, r, p, &result); err != nil {
		return result, err
	}
	if err = s.outcome(ctx, p, &result, out, cause); err != nil {
		return result, err
	}
	return result, nil
}

func (s NativeWaBaoService) SubmitWaBaoRebate(ctx context.Context, r *http.Request, command frontend.WaBaoRebateCommand) (frontend.WaBaoResult, error) {
	p, result, err := s.start(ctx, r, frontend.WaBaoRebate)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	if r.Method != http.MethodPost || command.Action != "gomod" {
		return result, auth.ErrNativeWaBaoDependency
	}
	if nativeWaBaoRawRebateCommand(p) != command {
		return result, auth.ErrNativeWaBaoDependency
	}
	command, err = nativeWaBaoRebateCommand(p)
	if err != nil {
		return result, err
	}
	if err = nativeWaBaoCommandContext(p, command.SiteID, command.ClassID, command.SID, true); err != nil {
		return result, err
	}
	if err = s.load(ctx, r, p, &result); err != nil {
		var stopped *nativeWaBaoManagementStopped
		if errors.As(err, &stopped) {
			if stopped.Cause.Outcome == auth.NativeMemberPasswordRequired || stopped.Cause.Outcome == auth.NativeMemberPasswordRejected {
				if err = nativeWaBaoPauseRebate(p, command); err != nil {
					return frontend.WaBaoResult{}, err
				}
			}
			return result, nil
		}
		return result, err
	}
	out, cause := s.Business.Rebate(ctx, p.Actor, command.Type, command.Num, command.Percent, command.Message)
	if err = s.outcome(ctx, p, &result, out, cause); err != nil {
		return result, err
	}
	return result, nil
}
