package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeClanService struct {
	Pages           NativeMemberPages
	Sessions        *ASPNETSessionStore
	Store           repository.NativeClanRepository
	Presentation    *NativeGamesPagePresentation
	ModuleTargets   NativeHomepageModuleTargetSource
	Controls        NativeGamesOriginalControlSource
	Now             func() time.Time
	Gate            auth.NativeMemberPasswordGate
	Terminals       NativeClanTerminalRuntime
	Visits          *NativeMemberVisitExecutor
	RemainingStages NativeClanRemainingStageSource
	Runtime         *NativeClanRuntime
}

var _ frontend.ClanPageService = (*NativeClanService)(nil)

type NativeClanBusinessError struct {
	Stage          string
	Cause          error
	Common         NativeMemberCommonResult
	Receipts       []repository.NativeClanReceipt
	RetryForbidden bool
}

func (e *NativeClanBusinessError) Error() string { return "native clan failed at " + e.Stage }
func (e *NativeClanBusinessError) Unwrap() error { return e.Cause }

func nativeClanText(value string) frontend.ClanSourceText {
	return frontend.ClanSourceText{Value: &value}
}
func nativeClanInt(n int64) string { return strconv.FormatInt(n, 10) }

func (s *NativeClanService) now() (time.Time, error) {
	if s == nil || s.Now == nil {
		return time.Time{}, repository.ErrNativeClan
	}
	now := s.Now().In(legacy.Shanghai())
	if now.Year() < 1 || now.Year() > 9999 {
		return time.Time{}, repository.ErrNativeClan
	}
	return now, nil
}

func nativeClanLeft(text legacy.Text, count int) string {
	if count < len(text) {
		text = text[:count]
	}
	return text.String()
}

func (s *NativeClanService) link(path string, page frontend.PageContext, extra url.Values) frontend.ClanLink {
	if path == "/games/gamesindex.html" {
		path = frontend.NativeGamesDirectoryPath
	}
	q := url.Values{"siteid": {page.SiteID}, "classid": {page.ClassID}}
	for name, values := range extra {
		q[name] = slices.Clone(values)
	}
	bound := s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodGet, path)
	return frontend.ClanLink{URL: path + "?" + q.Encode(), Bound: bound, UnavailableReason: func() string {
		if bound {
			return ""
		}
		return "\u8be5\u539f\u7248\u529f\u80fd\u7684 Go \u5904\u7406\u5668\u5c1a\u672a\u63a5\u5165"
	}()}
}

func nativeClanClass(page nativeMemberResolvedPage) (auth.ClassInfo, error) {
	if page.envelope.Site == nil {
		return auth.ClassInfo{}, repository.ErrNativeClan
	}
	if page.context.ClassID == "0" {
		return auth.ClassInfo{}, nil
	}
	if page.class == nil || nativeClanInt(page.class.ClassID) != page.context.ClassID || page.class.UserID != page.envelope.Site.SiteID {
		return auth.ClassInfo{}, repository.ErrNativeClan
	}
	return *page.class, nil
}

func nativeClanView(page nativeMemberResolvedPage, kind frontend.ClanPageKind, class auth.ClassInfo) frontend.ClanPageView {
	v := frontend.ClanPageView{PageContext: frontend.ClonePageContext(page.context), Kind: kind, SourceVersion: page.display.Ver.String(), AdmissionConfirmed: true, DisplayConfirmed: true, PermissionConfirmed: true, Error: nativeClanText(""), GetVS: nativeClanText("")}
	if v.SourceVersion == "1" {
		v.Text = &frontend.ClanTextDisplay{Position: class.Position}
	}
	v.Chrome.Introduction = nativeClanText(class.Introduce)
	v.Chrome.DownTip = nativeClanText(class.DownTip)
	v.Chrome.ShowIntroduction = class.Introduce != ""
	if class.SiteImg != "" && class.SiteImg != "UploadFiles/no.gif" && class.SiteImg != "NetImages/no.gif" {
		v.Chrome.ShowLogo = true
		v.Chrome.LogoURL = "/" + strings.TrimPrefix(class.SiteImg, "/")
	}
	return v
}

func nativeClanTerminal(view frontend.ClanPageView, title, message string, layout *frontend.NativePageLayout, back ...string) frontend.ClanPageView {
	v := frontend.ClanPageView{PageContext: frontend.ClonePageContext(view.PageContext), Kind: view.Kind, SourceVersion: view.SourceVersion, AdmissionConfirmed: true, DisplayConfirmed: true, PermissionConfirmed: true}
	values := map[string]string{"message": message}
	if len(back) > 0 {
		values["back"] = back[0]
	}
	v.Denied = &frontend.ClanTerminalPage{Title: title, Layout: layout, Content: &frontend.HomepageContent{Template: "<p>{{.Values.message}}</p>", Values: values, Lists: map[string][]frontend.HomepageItem{}}}
	return v
}

func nativeClanValues(r *http.Request) (legacy.RequestValues, error) {
	var body []byte
	if r.Method == http.MethodPost {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/x-www-form-urlencoded" {
			return legacy.RequestValues{}, repository.ErrNativeClan
		}
		if r.Body != nil {
			var err error
			body, err = io.ReadAll(io.LimitReader(r.Body, (4<<20)+1))
			if err != nil {
				return legacy.RequestValues{}, err
			}
			if len(body) > 4<<20 {
				return legacy.RequestValues{}, repository.ErrNativeClan
			}
		}
	}
	return legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
}

func (s *NativeClanService) ResolveClanPage(ctx context.Context, r *http.Request, kind frontend.ClanPageKind) (out frontend.ClanPageResult, err error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return out, repository.ErrNativeClan
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if kind == frontend.ClanIndex {
		return (NativeClanIndexRedirectService{}).ResolveClanIndexPage(ctx, r)
	}
	if kind == frontend.ClanInfo {
		if r.URL.Path != "/clan/info.html" {
			return out, repository.ErrNativeClan
		}
		// Original Page, not PageWap: no session, member, settings or SQL.
		return frontend.ClanPageResult{Status: http.StatusOK, View: frontend.ClanPageView{Kind: kind, AdmissionConfirmed: true, DisplayConfirmed: true, PermissionConfirmed: true}}, nil
	}
	if !nativeClanSourceKindImplemented(kind) || !nativeClanPathMatches(kind, r.URL.Path) || s.Sessions == nil || s.Presentation == nil || s.Pages.Matching.IndexOf == nil {
		return out, repository.ErrNativeClan
	}
	values, err := nativeClanValues(r)
	if err != nil {
		return out, err
	}
	var token *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		token = &cookie.Value
	} else if !errors.Is(e, http.ErrNoCookie) {
		return out, e
	}
	session, emit, err := s.Sessions.Open(token)
	if err != nil {
		return out, err
	}
	defer session.LockRequest()()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	stage := "shared admission"
	var receipts []repository.NativeClanReceipt
	defer func() {
		if err != nil {
			var visitFailure *NativeClanRemainingVisitError
			if errors.As(err, &visitFailure) && visitFailure.Result.RetryForbidden {
				page.effects.RetryForbidden = true
			}
			out = frontend.ClanPageResult{}
			for _, receipt := range receipts {
				if receipt.Attempted {
					err = &NativeClanBusinessError{Stage: stage, Cause: err, Common: page.effects, Receipts: slices.Clone(receipts), RetryForbidden: true}
					return
				}
			}
			err = &NativeClanBusinessError{Stage: stage, Cause: err, Common: page.effects, RetryForbidden: page.effects.RetryForbidden}
		}
	}()
	out.SetCookies = slices.Clone(page.cookies)
	if emit {
		cookie, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return out, e
		}
		out.SetCookies = append(out.SetCookies, cookie)
	}
	if err = nativeMemberLoginCookies(out.SetCookies); err != nil {
		return out, err
	}
	class, err := nativeClanClass(page)
	if err != nil {
		return out, err
	}
	if s.Runtime != nil {
		if err = s.Runtime.bindRequest(ctx, r, page, values, class, session, kind); err != nil {
			return out, err
		}
	}
	view := nativeClanView(page, kind, class)
	finish := func(view frontend.ClanPageView) (frontend.ClanPageResult, error) {
		if view.Denied != nil {
			if view.Denied.Content == nil {
				return out, ErrNativeClanTerminalSource
			}
			terminal, e := s.prepareClanTerminal(ctx, r, page, values, class, kind, view.Denied.Content.Values["message"], view.Denied.Content.Values["back"], nil)
			if e != nil {
				return out, e
			}
			out.Status, out.View, out.Terminal = http.StatusOK, frontend.ClanPageView{}, terminal
			return out, nil
		}
		out.Status, out.View = http.StatusOK, view
		return out, frontend.ValidateClanPageView(view)
	}
	if page.access == NativeMemberLoginDenied {
		out.Status, out.View = http.StatusForbidden, nativeClanTerminal(view, "\u63d0\u793a", page.message, page.layout)
		return out, frontend.ValidateClanPageView(out.View)
	}
	read := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, name, page.filter)
	}
	if nativeClanRemainingKind(kind) {
		stage = "remaining original Clan producer"
		return s.resolveRemainingClanPage(ctx, r, out, view, page, class, session, values, read, &receipts)
	}
	if slices.Contains([]frontend.ClanPageKind{frontend.ClanMain, frontend.ClanHome, frontend.ClanProfile, frontend.ClanCreate}, kind) && (page.user == nil || page.user.UserID == 0) {
		if kind == frontend.ClanCreate {
			return nativeClanOriginalLoginResult(out, page, s.link("/clan/main.html", view.PageContext, nil).URL)
		}
		if nativeMemberLoginMissing(s.Terminals) {
			return out, ErrNativeClanTerminalSource
		}
		back, e := s.Terminals.LoginContinuation(ctx, r, kind, view.PageContext)
		if e != nil {
			return out, e
		}
		target, e := nativeClanLoginContinuation(back)
		if e != nil {
			return out, e
		}
		return nativeClanOriginalLoginResult(out, page, target)
	}
	if nativeClanNeedsPassword(kind) {
		var lease *repository.NativeClanLease
		defer func() {
			if lease != nil {
				err = errors.Join(err, lease.Close())
			}
		}()
		open := func(action string) (*repository.NativeClanLease, error) {
			if lease != nil {
				return nil, repository.ErrNativeClan
			}
			stage = "original administration DAL lease"
			command := kind == frontend.ClanSetup && action == "gomod" || kind == frontend.ClanDissolve && (action == "godel" || action == "chang") || (kind == frontend.ClanDeleteMember || kind == frontend.ClanQuit) && action == "godel"
			var e error
			lease, e = s.Store.Open(ctx, command)
			return lease, e
		}
		stage = "original administration admission/password/action"
		step, e := s.administrationPage(r, view, page, session, values, read, open, &receipts)
		if e != nil {
			return out, e
		}
		out.SetCookies = append(out.SetCookies, step.Cookies...)
		if e = nativeMemberLoginCookies(out.SetCookies); e != nil {
			return out, e
		}
		switch step.Terminal {
		case nativeClanAdminLogin:
			return nativeClanOriginalLoginResult(out, page, step.BackURL)
		case nativeClanAdminTip, nativeClanAdminPassword:
			terminal, e := s.prepareClanTerminal(ctx, r, page, values, class, kind, step.Message, step.BackURL, step.Password)
			if e != nil {
				return out, e
			}
			out.Status, out.View, out.Terminal = http.StatusOK, frontend.ClanPageView{}, terminal
			return out, nil
		case "":
			s.bindFrame(r, page, values, class, step.View, frontend.ClanBodyDirect)
			return finish(step.View)
		default:
			return out, ErrNativeClanTerminalSource
		}
	}
	if kind != frontend.ClanMain && kind != frontend.ClanList && kind != frontend.ClanCreate && kind != frontend.ClanConfig {
		id, e := read("id")
		if e != nil {
			return out, e
		}
		if kind != frontend.ClanRequests {
			id, e = auth.NativeClanNumeric(id, "0")
			if e != nil {
				return out, e
			}
		}
		view.ID = id.String()
	}
	if kind == frontend.ClanProfile || kind == frontend.ClanRule || kind == frontend.ClanApp {
		target, e := read("touserid")
		if e != nil {
			return out, e
		}
		target, e = auth.NativeClanNumeric(target, "0")
		if e != nil {
			return out, e
		}
		view.ToUserID = target.String()
	}
	if kind == frontend.ClanRule {
		view.Rule = &frontend.ClanSimplePage{Return: s.link("/clan/main.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
		s.bindFrame(r, page, values, class, view, frontend.ClanBodyWhole)
		return finish(view)
	}
	if kind == frontend.ClanApp {
		extra := url.Values{"id": {view.ID}}
		view.App = &frontend.ClanAppPage{BuyMembers: s.link("/clan/buymember.html", view.PageContext, extra), BuyAdminPower: s.link("/clan/buypoweradmin.html", view.PageContext, extra), Return: s.link("/clan/my.html", view.PageContext, extra), Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
		s.bindFrame(r, page, values, class, view, frontend.ClanBodyWhole)
		return finish(view)
	}
	action := legacy.Text{}
	if kind == frontend.ClanJoin || kind == frontend.ClanConfig || kind == frontend.ClanCreate || kind == frontend.ClanRequests {
		var e error
		action, e = read("action")
		if e != nil {
			return out, e
		}
	}
	if kind == frontend.ClanCreate {
		back, e := read("backtype")
		if e != nil {
			return out, e
		}
		view.BackType = back.String()
	}
	if kind == frontend.ClanConfig {
		manager, e := auth.NativeClanSiteManager(page.user, s.Pages.Matching.IndexOf)
		if e != nil {
			return out, e
		}
		if !manager {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u60a8\u6ca1\u6709\u6743\u9650\uff01", page.layout))
		}
		back, e := read("backtype")
		if e != nil {
			return out, e
		}
		view.BackType = back.String()
	}
	command := (kind == frontend.ClanJoin || kind == frontend.ClanCreate) && action.String() == "gomod" || kind == frontend.ClanMembers || kind == frontend.ClanConfig
	if kind == frontend.ClanRequests {
		command = action.String() == "ok" || action.String() == "okall" || action.String() == "no"
	}
	stage = "original clan DAL lease"
	lease, err := s.Store.Open(ctx, command)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	site := page.envelope.Site.SiteID
	switch kind {
	case frontend.ClanMain:
		stage = "setting then games advertisement then hot/mine"
		setting, e := lease.Setting(site)
		if e != nil {
			return out, e
		}
		if setting == nil {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u6b64\u7f51\u7ad9\u8fd8\u6ca1\u6709\u914d\u7f6e\u5bb6\u65cf\u53c2\u6570\u3002", page.layout))
		}
		if view.ClassID == "0" {
			class.Introduce, class.DownTip = "", ""
		}
		ads, e := (repository.NativeWaBaoPresentationRepository{Pool: s.Store.Pool}).ReadWaBaoGamesAds(ctx, site)
		if e != nil {
			return out, e
		}
		if ads == nil {
			return out, repository.ErrNativeClan
		}
		class.Name = "\u5bb6\u65cf\u9996\u9875"
		hot, e := lease.Clans(site, 1, 5, 100, "clan_memberCount")
		if e != nil {
			return out, e
		}
		mine, e := lease.Mine(site, page.user.UserID)
		if e != nil {
			return out, e
		}
		view = nativeClanView(page, kind, class)
		view.Chrome.AdTop = nativeClanText(ads.SecondShowTop.String())
		view.Chrome.AdDown = nativeClanText(ads.SecondShowDown.String())
		manager, e := auth.NativeClanSiteManager(page.user, s.Pages.Matching.IndexOf)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanMainPage{ClassName: class.Name, HotNull: hot == nil, MineNull: mine == nil, IsManager: manager, MaxClan: nativeClanInt(setting.MaxClan), MaxClanAdd: nativeClanInt(setting.MaxClanAdd), DefaultPower: nativeClanInt(setting.Power)}
		for _, row := range hot {
			p.Hot = append(p.Hot, s.clanRow(row, view.PageContext))
		}
		for _, row := range mine {
			p.Mine = append(p.Mine, s.memberClanRow(row, view.PageContext))
		}
		create, rank := url.Values{}, url.Values{}
		if view.SourceVersion != "1" {
			create.Set("sid", view.SID)
			rank.Set("sid", view.SID)
		}
		p.Create = s.link("/clan/addclan.html", view.PageContext, create)
		p.Join = s.link("/clan/book_list.html", view.PageContext, nil)
		p.MyInfo = s.link("/clan/myinfo.html", view.PageContext, url.Values{"touserid": {nativeClanInt(page.user.UserID)}})
		p.Rules = s.link("/clan/rule.html", view.PageContext, url.Values{"touserid": {nativeClanInt(page.user.UserID)}})
		p.Rank = s.link("/clan/book_list.html", view.PageContext, rank)
		p.Arena = s.link("/clan/user_pk_list.html", view.PageContext, nil)
		p.Config = s.link("/clan/classconfigall.html", view.PageContext, nil)
		p.Return = s.link(frontend.HomepagePath, view.PageContext, url.Values{"classid": {nativeClanInt(class.ParentID)}})
		p.Home = s.link(frontend.HomepagePath, view.PageContext, url.Values{"classid": {"0"}})
		view.Main = p
	case frontend.ClanHome:
		id, e := legacy.ParseCLRInt32(legacy.TextFromString(view.ID))
		if e != nil {
			return out, e
		}
		book, e := lease.Clan(int64(id))
		if e != nil {
			return out, e
		}
		if book == nil {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u65e0\u6b64\u5bb6\u65cf\uff01", page.layout))
		}
		if book.SiteID != site {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", page.layout))
		}
		founder, e := s.Pages.Profiles.GetUserInfo(ctx, book.CreateID, site, page.envelope.RequestTime)
		if e != nil {
			return out, e
		}
		joining, e := lease.CountRequests(site, int64(id))
		if e != nil {
			return out, e
		}
		view.Home, e = s.homePage(view, page, class, *book, founder, joining)
		if e != nil {
			return out, e
		}
	case frontend.ClanProfile:
		target, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ToUserID))
		if e != nil {
			return out, e
		}
		rows, e := lease.Mine(site, target)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanProfilePage{ListNull: rows == nil, Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
		for _, row := range rows {
			p.Clans = append(p.Clans, s.memberClanRow(row, view.PageContext))
		}
		if rows != nil {
			if len(rows) == 0 {
				return out, repository.ErrNativeClan
			}
			first := rows[0]
			p.Nickname, p.IsMaster, p.Power, p.Mark, p.Attacks, p.Attacked = first.Nickname, first.IsMaster, nativeClanInt(first.Power), nativeClanInt(first.Mark), nativeClanInt(first.Attacks), nativeClanInt(first.Attacked)
			p.JoinDate, e = nativeClanGeneralDate(first.JoinDate)
			if e != nil {
				return out, e
			}
			p.Details = s.link("/bbs/userinfo.html", view.PageContext, url.Values{"touserid": {nativeClanInt(first.UserID)}, "backurl": {r.URL.RequestURI()}})
		}
		back := "/clan/my.html"
		if view.ID == "0" {
			back = "/clan/main.html"
		}
		p.Return = s.link(back, view.PageContext, url.Values{"id": {view.ID}})
		view.Profile = p
	case frontend.ClanRequests:
		stage = "original clan request review"
		resolved, terminal, e := s.requestsPage(r, view, page, class, session, values, read, lease, action.String(), &receipts)
		if e != nil {
			return out, e
		}
		view = resolved
		if terminal {
			return finish(view)
		}
	case frontend.ClanList:
		if _, e := read("action"); e != nil {
			return out, e
		}
		nid, e := read("nid")
		if e != nil {
			return out, e
		}
		view.ID = nid.String()
		typeText, e := read("type")
		if e != nil {
			return out, e
		}
		typeText, e = auth.NativeClanNumeric(typeText, "2")
		if e != nil {
			return out, e
		}
		p := &frontend.ClanListPage{Type: typeText.String(), ListNull: true, Return: s.link("/clan/main.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
		total, current, size, pager, e := s.pagination(view, page, class, read, func() (int64, error) { return lease.CountClans(site) }, "/clan/book_list.html", url.Values{"nid": {view.ID}, "type": {p.Type}})
		if e != nil {
			return out, e
		}
		view.PageNumber = nativeClanInt(current)
		p.Pagination = nativeClanText(pager)
		orders := map[string]string{"0": "id", "1": "clan_memberCount", "2": "clan_mark"}
		if order := orders[p.Type]; order != "" {
			rows, e := lease.Clans(site, current, size, total, order)
			if e != nil {
				return out, e
			}
			p.ListNull = rows == nil
			for _, row := range rows {
				p.Rows = append(p.Rows, s.clanRow(row, view.PageContext))
			}
		}
		for i := range p.Sort {
			p.Sort[i] = s.link("/clan/book_list.html", view.PageContext, url.Values{"nid": {view.ID}, "type": {strconv.Itoa(i)}})
		}
		view.List = p
	case frontend.ClanJoin:
		id, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ID))
		if e != nil {
			return out, e
		}
		setting, e := lease.Setting(site)
		if e != nil {
			return out, e
		}
		book, e := lease.Clan(id)
		if e != nil {
			return out, e
		}
		if book == nil || book.SiteID != site {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u5bb6\u65cfID\u4e3a:"+view.ID+"\u4e0d\u5b58\u5728", page.layout))
		}
		if !book.OpenJoin {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u672c\u5bb6\u65cf\u5173\u95ed\u52a0\u5165\uff01\u8bf7\u8054\u7cfb\u65cf\u957f\u5f00\u901a\u3002", page.layout))
		}
		if page.user == nil || page.user.UserID == 0 {
			return nativeClanOriginalLoginResult(out, page, s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}).URL)
		}
		back, e := read("backtype")
		if e != nil {
			return out, e
		}
		view.BackType = back.String()
		csrf, e := nativeClanToken(session, page, view, "gomod", true)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanJoinPage{Name: book.Name, JoinMoney: nativeClanInt(book.JoinMoney), Balance: nativeClanInt(page.user.Money), MoneyName: page.display.MoneyName.String(), AlreadyApplied: "0", Form: frontend.ClanFormBinding{URL: "/clan/joinclan.html", CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, "/clan/joinclan.html")}, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}})}
		if setting == nil {
			return out, legacy.ErrCLRNullString
		}
		p.MaxClanAdd = nativeClanInt(setting.MaxClanAdd)
		if command {
			if e = nativeClanCheckToken(session, page, view, "gomod", values, false); e != nil {
				return out, e
			}
			remark, e := read("remark")
			if e != nil {
				return out, e
			}
			p.Remark = remark.String()
			count, e := lease.CountMemberships(site, page.user.UserID)
			if e != nil {
				return out, e
			}
			same, e := lease.CountMember(site, page.user.UserID, id)
			if e != nil {
				return out, e
			}
			p.AlreadyApplied = nativeClanInt(count)
			if setting == nil {
				return out, legacy.ErrCLRNullString
			}
			view.Info = auth.NativeClanJoinInfo(remark, page.user.Money, book.JoinMoney, count, setting.MaxClanAdd, same)
			view.InfoConfirmed = true
			if view.Info == "" {
				if e = nativeClanConsumeToken(session, page, view, "gomod"); e != nil {
					return out, e
				}
				stage = "join request insert"
				now, e := s.now()
				if e != nil {
					return out, e
				}
				receipt, e := lease.AddJoinRequest(site, page.user.UserID, id, remark.String(), now)
				receipts = append(receipts, receipt)
				if e != nil {
					return out, e
				}
				if book.JoinMoney > 0 {
					stage = "join charge then bank log"
					more, e := lease.JoinMoney(site, page.user.UserID, book.JoinMoney, page.ip, book.Name)
					receipts = append(receipts, more...)
					if e != nil {
						return out, e
					}
				}
				if !repository.NativeClanReceiptsVerified(receipts) {
					return out, repository.ErrNativeClan
				}
				view.Info, view.MutationCommitted = "OK", true
			}
		}
		view.Join = p
	case frontend.ClanMembers:
		if _, e := read("action"); e != nil {
			return out, e
		}
		typeText, e := read("type")
		if e != nil {
			return out, e
		}
		typeText, e = auth.NativeClanNumeric(typeText, "0")
		if e != nil {
			return out, e
		}
		id, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ID))
		if e != nil {
			return out, e
		}
		p := &frontend.ClanMembersPage{Type: typeText.String(), Title: auth.NativeClanMemberTitle(typeText.String()), ListNull: true, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link("/games/gamesindex.html", view.PageContext, nil)}
		total, current, size, pager, e := s.pagination(view, page, class, read, func() (int64, error) { return lease.CountMembers(site, id) }, "/clan/user_list.html", url.Values{"id": {view.ID}, "type": {p.Type}})
		if e != nil {
			return out, e
		}
		view.PageNumber = nativeClanInt(current)
		p.Pagination = nativeClanText(pager)
		if current == 1 {
			stage = "first member page count assignment"
			receipt, e := lease.SetObservedMemberCount(site, id, total)
			receipts = append(receipts, receipt)
			if e != nil {
				return out, e
			}
		}
		if p.Type == "0" || p.Type == "1" || p.Type == "2" {
			rows, e := lease.Members(site, id, current, size, total, p.Type == "1")
			if e != nil {
				return out, e
			}
			p.ListNull = rows == nil
			for i, row := range rows {
				display, e := s.memberRow(row, view, page, size*(current-1)+int64(i)+1, p.Type)
				if e != nil {
					return out, e
				}
				p.Rows = append(p.Rows, display)
			}
		}
		view.Members = p
	case frontend.ClanAdmins:
		if _, e := read("action"); e != nil {
			return out, e
		}
		id, e := legacy.ParseCLRInt32(legacy.TextFromString(view.ID))
		if e != nil {
			return out, e
		}
		book, e := lease.Clan(int64(id))
		if e != nil {
			return out, e
		}
		if book == nil {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u65e0\u6b64\u5bb6\u65cf\uff01", page.layout))
		}
		if book.SiteID != site {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", page.layout))
		}
		ids, e := auth.NativeClanAdministratorIDs(legacy.TextFromString(book.Administrators), book.CreateID)
		if e != nil {
			return out, e
		}
		rows, e := lease.Administrators(site, ids)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanAdministratorsPage{NoAdministrator: true, Return: s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}), Home: s.link(frontend.HomepagePath, view.PageContext, nil)}
		for _, row := range rows {
			nickname, e := auth.NativeWaBaoColorNickname(legacy.TextFromString(row.IDName), legacy.TextFromString(row.Nickname), page.display.Lang, page.display.Ver, s.Pages.Matching)
			if e != nil {
				return out, e
			}
			back := s.link("/clan/my.html", view.PageContext, url.Values{"id": {view.ID}}).URL
			display := frontend.ClanMemberRow{UserID: nativeClanInt(row.UserID), Nickname: nativeClanText(nickname.String()), Remark: nativeClanText(row.Remark), IsFounder: row.UserID == book.CreateID, Profile: s.link("/bbs/userinfo.html", view.PageContext, url.Values{"touserid": {nativeClanInt(row.UserID)}, "backurl": {back}})}
			if display.IsFounder {
				p.Founders = append(p.Founders, display)
			} else {
				display.Ordinal = nativeClanInt(int64(len(p.Administrators)) + 1)
				p.Administrators = append(p.Administrators, display)
				p.NoAdministrator = false
			}
		}
		view.Admins = p
	case frontend.ClanConfig:
		model, e := lease.Setting(site)
		if e != nil {
			return out, e
		}
		if model == nil {
			stage = "missing clan setting default insertion"
			value := repository.NativeClanSetting{SiteID: site, CreateMoney: 1000, WeekMember: 50, Power: 1000, TransferMoney: 3000, NeedLevels: 500, AddMemberNeedMoney: 100, MaxClan: 2, MaxClanAdd: 3, AddPowerNeedMoney: 1}
			receipt, saved, e := lease.AddSetting(value)
			receipts = append(receipts, receipt)
			if e != nil {
				return out, e
			}
			model = &saved
		}
		csrf, e := nativeClanToken(session, page, view, "gomod", true)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanConfigPage{Form: frontend.ClanFormBinding{URL: "/clan/classconfigall.html", CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, "/clan/classconfigall.html")}, Return: s.link("/clan/main.html", view.PageContext, nil)}
		if action.String() == "gomod" {
			if e = nativeClanCheckToken(session, page, view, "gomod", values, false); e != nil {
				return out, e
			}
			fields := []string{"createmoney", "weekmenber", "power", "transfermoney", "needlvls", "addMenberNeedMoney", "maxclan", "maxclanadd", "addPowerNeedMoney"}
			numbers := []*int64{&model.CreateMoney, &model.WeekMember, &model.Power, &model.TransferMoney, &model.NeedLevels, &model.AddMemberNeedMoney, &model.MaxClan, &model.MaxClanAdd, &model.AddPowerNeedMoney}
			for i, name := range fields {
				text, e := read(name)
				if e != nil {
					return out, e
				}
				*numbers[i], e = legacy.ParseCLRInt64ZhCN(text)
				if e != nil {
					return out, e
				}
			}
			if e = nativeClanConsumeToken(session, page, view, "gomod"); e != nil {
				return out, e
			}
			stage = "clan setting update"
			receipt, e := lease.UpdateSetting(*model)
			receipts = append(receipts, receipt)
			if e != nil {
				return out, e
			}
			if !repository.NativeClanReceiptsVerified(receipts) {
				return out, repository.ErrNativeClan
			}
			view.Info, view.InfoConfirmed, view.MutationCommitted = "OK", true, true
		}
		p.Parameters = [9]string{nativeClanInt(model.CreateMoney), nativeClanInt(model.WeekMember), nativeClanInt(model.Power), nativeClanInt(model.TransferMoney), nativeClanInt(model.NeedLevels), nativeClanInt(model.AddMemberNeedMoney), nativeClanInt(model.MaxClan), nativeClanInt(model.MaxClanAdd), nativeClanInt(model.AddPowerNeedMoney)}
		view.Config = p
	case frontend.ClanCreate:
		setting, e := lease.Setting(site)
		if e != nil {
			return out, e
		}
		if setting == nil {
			return finish(nativeClanTerminal(view, "\u63d0\u793a", "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u5bb6\u65cf\u53c2\u6570\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u3002", page.layout))
		}
		csrf, e := nativeClanToken(session, page, view, "gomod", true)
		if e != nil {
			return out, e
		}
		p := &frontend.ClanCreatePage{MaxClan: nativeClanInt(setting.MaxClan), AlreadyCreated: "0", CreateMoney: nativeClanInt(setting.CreateMoney), Balance: nativeClanInt(page.user.Money), NeedLevels: nativeClanInt(setting.NeedLevels), Form: frontend.ClanFormBinding{URL: "/clan/addclan.html", CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, "/clan/addclan.html")}, Return: s.link("/clan/main.html", view.PageContext, nil)}
		if action.String() == "gomod" {
			if e = nativeClanCheckToken(session, page, view, "gomod", values, false); e != nil {
				return out, e
			}
			name, e := read("clan_name")
			if e != nil {
				return out, e
			}
			join, e := read("joinmoney")
			if e != nil {
				return out, e
			}
			p.Name, p.JoinMoney = name.String(), join.String()
			created, e := lease.CountCreated(site, page.user.UserID)
			if e != nil {
				return out, e
			}
			p.AlreadyCreated = nativeClanInt(created)
			numeric, e := auth.NativeMemberRelationsIsNumeric(join)
			if e != nil {
				return out, e
			}
			view.Info = auth.NativeClanCreateInfo(name, numeric, page.user.Money, setting.CreateMoney, created, setting.MaxClan)
			view.InfoConfirmed = true
			if view.Info == "" {
				joinMoney, e := legacy.ParseCLRInt64ZhCN(join)
				if e != nil {
					return out, e
				}
				now, e := s.now()
				if e != nil {
					return out, e
				}
				maximum := setting.WeekMember
				if maximum == 0 {
					maximum = 50
				}
				model := repository.NativeClan{SiteID: site, CreateID: page.user.UserID, Name: nativeClanLeft(name, 50), MemberCount: 1, Created: now, JoinMoney: joinMoney, OpenJoin: true, MaxMemberCount: maximum}
				if e = nativeClanConsumeToken(session, page, view, "gomod"); e != nil {
					return out, e
				}
				stage = "create clan insertion"
				receipt, saved, e := lease.AddClan(model)
				receipts = append(receipts, receipt)
				if e != nil {
					return out, e
				}
				stage = "founder membership insertion"
				now, e = s.now()
				if e != nil {
					return out, e
				}
				member := repository.NativeClanMember{SiteID: site, UserID: page.user.UserID, IsMaster: true, ClanID: saved.ID, JoinDate: now, Power: setting.Power}
				receipt, _, e = lease.AddMember(member)
				receipts = append(receipts, receipt)
				if e != nil {
					return out, e
				}
				if setting.CreateMoney > 0 {
					stage = "creation charge and bank log"
					more, e := lease.ChargeMoney(site, page.user.UserID, setting.CreateMoney, page.ip, "\u521b\u5efa\u5bb6\u65cf", nativeClanLeft(name, 6))
					receipts = append(receipts, more...)
					if e != nil {
						return out, e
					}
				}
				if !repository.NativeClanReceiptsVerified(receipts) {
					return out, repository.ErrNativeClan
				}
				view.Info, view.MutationCommitted = "OK", true
			}
		}
		view.Create = p
	}
	mode := frontend.ClanBodyWhole
	if kind == frontend.ClanJoin || kind == frontend.ClanAdmins || kind == frontend.ClanConfig || kind == frontend.ClanCreate {
		mode = frontend.ClanBodyDirect
	}
	s.bindFrame(r, page, values, class, view, mode)
	return finish(view)
}

func (s *NativeClanService) clanRow(row repository.NativeClan, page frontend.PageContext) frontend.ClanClanRow {
	return frontend.ClanClanRow{ID: nativeClanInt(row.ID), Name: row.Name, MemberCount: nativeClanInt(row.MemberCount), MaxMemberCount: nativeClanInt(row.MaxMemberCount), Mark: nativeClanInt(row.Mark), Link: s.link("/clan/my.html", page, url.Values{"id": {nativeClanInt(row.ID)}})}
}
func (s *NativeClanService) memberClanRow(row repository.NativeClanMember, page frontend.PageContext) frontend.ClanClanRow {
	return frontend.ClanClanRow{ID: nativeClanInt(row.ClanID), Name: row.ClanName, MemberCount: nativeClanInt(row.MemberCount), MaxMemberCount: nativeClanInt(row.MaxMemberCount), Mark: nativeClanInt(row.Mark), Link: s.link("/clan/my.html", page, url.Values{"id": {nativeClanInt(row.ClanID)}})}
}

func (s *NativeClanService) memberRow(row repository.NativeClanMember, view frontend.ClanPageView, page nativeMemberResolvedPage, ordinal int64, kind string) (frontend.ClanMemberRow, error) {
	nickname, err := auth.NativeWaBaoColorNickname(legacy.TextFromString(row.IDName), legacy.TextFromString(row.Nickname), page.display.Lang, page.display.Ver, s.Pages.Matching)
	if err != nil {
		return frontend.ClanMemberRow{}, err
	}
	id := row.ClanID
	if kind != "0" && kind != "1" {
		id = row.ID
	}
	return frontend.ClanMemberRow{ID: nativeClanInt(row.ID), UserID: nativeClanInt(row.UserID), ClanID: nativeClanInt(row.ClanID), ClanName: row.ClanName, Mark: nativeClanInt(row.Mark), Ordinal: nativeClanInt(ordinal), Nickname: nativeClanText(nickname.String()), Profile: s.link("/clan/myinfo.html", view.PageContext, url.Values{"touserid": {nativeClanInt(row.UserID)}, "id": {nativeClanInt(id)}}), Delete: s.link("/clan/user_del.html", view.PageContext, url.Values{"id": {view.ID}, "touserid": {nativeClanInt(row.UserID)}, "page": {view.PageNumber}})}, nil
}

func nativeClanGeneralDate(at time.Time) (string, error) {
	value, err := legacy.CLRBusinessDateTime(at, 0)
	if err != nil {
		return "", err
	}
	text, err := legacy.FormatCLRVisitGeneralDateZhCN(value)
	return text.String(), err
}

func (s *NativeClanService) pagination(view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, read func(string) (legacy.Text, error), count func() (int64, error), path string, extra url.Values) (total, current, size int64, pager string, err error) {
	size = class.IsModel
	if size < 1 {
		size = page.envelope.Site.MaxPerPageDefault
	}
	converted, err := legacy.ParseCLRInt32(legacy.TextFromString(nativeClanInt(size)))
	if err != nil {
		return 0, 0, 0, "", err
	}
	size = int64(converted)
	value, err := read("getTotal")
	if err != nil {
		return 0, 0, 0, "", err
	}
	if len(value) != 0 && value.String() != "0" {
		v, e := legacy.ParseCLRInt32(value)
		if e != nil {
			return 0, 0, 0, "", e
		}
		total = int64(v)
	} else {
		total, err = count()
		if err != nil {
			return 0, 0, 0, "", err
		}
	}
	current = 1
	value, err = read("page")
	if err != nil {
		return 0, 0, 0, "", err
	}
	if len(value) != 0 {
		current, err = legacy.ParseCLRInt64ZhCN(value)
		if err != nil {
			return 0, 0, 0, "", err
		}
	}
	current, err = auth.WAPCheckCurrentPage(total, size, current)
	if err != nil {
		return 0, 0, 0, "", err
	}
	q := url.Values{"siteid": {view.SiteID}, "classid": {view.ClassID}, "getTotal": {nativeClanInt(total)}}
	for name, values := range extra {
		q[name] = slices.Clone(values)
	}
	markup, err := auth.WAPGetPageLink(page.display.Ver, page.display.Lang, total, size, current, legacy.TextFromString(path+"?"+q.Encode()))
	return total, current, size, markup.String(), err
}

func nativeClanTokenKey(page nativeMemberResolvedPage, view frontend.ClanPageView, operation string) string {
	password := ""
	userid := int64(0)
	if page.user != nil {
		password = page.user.Password
		userid = page.user.UserID
	}
	digest := sha256.Sum256([]byte(password + "\x00" + view.SID + "\x00" + view.ID + "\x00" + view.BackType))
	return "NativeClan:CSRF:" + view.SiteID + ":" + view.ClassID + ":" + nativeClanInt(userid) + ":" + string(view.Kind) + ":" + operation + ":" + hex.EncodeToString(digest[:])
}
func nativeClanToken(session *ASPNETSession, page nativeMemberResolvedPage, view frontend.ClanPageView, operation string, create bool) (string, error) {
	key := nativeClanTokenKey(page, view, operation)
	value, _ := session.GetString(key)
	if value != "" || !create {
		return value, nil
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	value = hex.EncodeToString(random)
	if !session.SetString(key, value) {
		return "", repository.ErrNativeClan
	}
	return value, nil
}
func nativeClanCheckToken(session *ASPNETSession, page nativeMemberResolvedPage, view frontend.ClanPageView, operation string, values legacy.RequestValues, get bool) error {
	collection := values.Form
	if get {
		collection = values.Query
	}
	var tokens []legacy.Text
	for _, parameter := range collection {
		if strings.EqualFold(parameter.Name.String(), "csrf") {
			tokens = append(tokens, parameter.Value)
		}
	}
	if len(tokens) != 1 {
		return repository.ErrNativeClan
	}
	expected, err := nativeClanToken(session, page, view, operation, false)
	if err != nil {
		return err
	}
	if expected == "" || subtle.ConstantTimeCompare([]byte(expected), []byte(tokens[0].String())) != 1 {
		return repository.ErrNativeClan
	}
	return nil
}
func nativeClanConsumeToken(session *ASPNETSession, page nativeMemberResolvedPage, view frontend.ClanPageView, operation string) error {
	// Remove the one-shot token before the first autocommit write. A subsequent
	// partial failure never leaves the old URL/form authorized for a replay.
	if !session.SetString(nativeClanTokenKey(page, view, operation), "") {
		return repository.ErrNativeClan
	}
	return nil
}

func (s *NativeClanService) homePage(view frontend.ClanPageView, page nativeMemberResolvedPage, class auth.ClassInfo, book repository.NativeClan, founder *auth.UserInfo, joining int64) (*frontend.ClanHomePage, error) {
	q := url.Values{"id": {view.ID}}
	p := &frontend.ClanHomePage{Name: book.Name, MemberCount: nativeClanInt(book.MemberCount), MaxMemberCount: nativeClanInt(book.MaxMemberCount), Joining: nativeClanInt(joining), Money: nativeClanInt(book.Money), Mark: nativeClanInt(book.Mark), CreateID: nativeClanInt(book.CreateID), CreatedDate: book.Created.Format("2006-01-02"), LogoURL: book.Image, Notice: nativeClanText(book.Notice), HasFounder: founder != nil, OpenJoin: book.OpenJoin}
	if founder != nil {
		name, err := auth.NativeWaBaoColorNickname(legacy.TextFromString(founder.IDName), legacy.TextFromString(founder.Nickname), page.display.Lang, page.display.Ver, s.Pages.Matching)
		if err != nil {
			return nil, err
		}
		p.FounderName = nativeClanText(name.String())
	}
	p.Founder = s.link("/clan/myinfo.html", view.PageContext, url.Values{"touserid": {nativeClanInt(book.CreateID)}, "id": {view.ID}})
	p.JoiningList = s.link("/clan/user_join_list.html", view.PageContext, q)
	p.App = s.link("/clan/app.html", view.PageContext, q)
	p.Members = s.link("/clan/user_list.html", view.PageContext, url.Values{"id": {view.ID}, "type": {"0"}})
	p.MemberRank = s.link("/clan/user_list.html", view.PageContext, url.Values{"id": {view.ID}, "type": {"1"}})
	p.Join = s.link("/clan/joinclan.html", view.PageContext, q)
	p.Quit = s.link("/clan/user_out.html", view.PageContext, q)
	p.Setup = s.link("/clan/setclan.html", view.PageContext, q)
	p.Requests = s.link("/clan/user_join_list.html", view.PageContext, q)
	p.ManageMembers = s.link("/clan/user_list.html", view.PageContext, url.Values{"id": {view.ID}, "type": {"2"}})
	p.Dissolve = s.link("/clan/user_del_clan.html", view.PageContext, q)
	p.MyInfo = s.link("/clan/myinfo.html", view.PageContext, url.Values{"id": {view.ID}, "touserid": {nativeClanInt(page.user.UserID)}})
	p.BuyPower = s.link("/clan/buypower.html", view.PageContext, q)
	p.Chat = s.link("/clan/chat_list.html", view.PageContext, q)
	p.Forum = s.link("/bbs/book_list.html", view.PageContext, url.Values{"classid": {nativeClanInt(book.BBS)}})
	p.Admins = s.link("/clan/showadmin.html", view.PageContext, q)
	p.Arena = s.link("/clan/user_pk_list.html", view.PageContext, q)
	p.Return = s.link("/clan/main.html", view.PageContext, url.Values{"classid": {nativeClanInt(class.ParentID)}})
	p.Home = s.link(frontend.HomepagePath, view.PageContext, url.Values{"classid": {"0"}})
	return p, nil
}

// Used by authored tests to compare the private same-request context without
// exposing or persisting SID/password-bearing page state as a public receipt.
func nativeClanSameContext(left, right frontend.PageContext) bool {
	return reflect.DeepEqual(left, right)
}
