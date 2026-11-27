package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeHorseService struct {
	Requests          NativeWaBaoMemberSource
	Repository        repository.NativeHorseRepository
	PresentationStore repository.NativeWaBaoPresentationRepository
	Business          auth.NativeHorseBusiness
	Management        NativeWaBaoMemberManager
	Visits            *NativeMemberVisitExecutor
	Bindings          NativeWaBaoBindings
	WholeBody         *NativeGamesPagePresentation
	ModuleTargets     NativeHomepageModuleTargetSource
	Resources         NativeGamesDirectoryResources
}

var _ frontend.HorsePageService = (*NativeHorseService)(nil)

func NewNativeHorseService(s NativeHorseService) (*NativeHorseService, error) {
	if s.Requests.Sessions == nil || s.Requests.Members.Settings == nil || s.Repository.Pool.ReadDB == nil || s.Repository.Pool.CommandDB == nil || s.Repository.Pool.ReadDB != s.PresentationStore.Pool.ReadDB || s.Repository.Pool.CommandDB != s.PresentationStore.Pool.CommandDB || s.Business.Store == nil || s.Business.Effects == nil || s.Business.Now == nil || s.Business.Tick == nil || s.Visits == nil || s.WholeBody == nil || nativeMemberLoginMissing(s.ModuleTargets) || nativeMemberLoginMissing(s.Resources) || s.Bindings.Engine == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	return &s, nil
}
func nativeHorsePath(kind frontend.HorsePageKind) string {
	return "/games/horse/" + string(kind) + ".html"
}
func nativeHorseQ(p NativeWaBaoRequest, extra ...string) url.Values {
	q := url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}}
	for i := 0; i < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}
func (s *NativeHorseService) link(path string, q url.Values) frontend.HorseLink {
	c := s.Bindings.Control(http.MethodGet, path, q, "")
	if c.Bound {
		return frontend.HorseLink{HorseBinding: frontend.HorseBinding{Bound: true}, URL: c.URL}
	}
	return frontend.HorseLink{HorseBinding: frontend.HorseBinding{PendingReason: frontend.HorseOwnerMissing}}
}
func (s *NativeHorseService) form(path string) frontend.HorseBinding {
	c := s.Bindings.Control(http.MethodPost, path, nil, "")
	if c.Bound {
		return frontend.HorseBinding{Bound: true}
	}
	return frontend.HorseBinding{PendingReason: frontend.HorseOwnerMissing}
}
func nativeHorseRawSlot(raw map[string]string, key, value string) *frontend.HomepageContent {
	raw[key] = value
	return &frontend.HomepageContent{Template: `{{index .Values "raw"}}`, Values: map[string]string{"raw": value}}
}

func (s *NativeHorseService) ResolveHorsePage(ctx context.Context, r *http.Request, kind frontend.HorsePageKind) (result frontend.HorsePageResult, err error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil || r.URL.Path != nativeHorsePath(kind) || s.WholeBody == nil {
		return result, auth.ErrNativeHorseDependency
	}
	if err = s.beginHorseResolve(ctx, r, kind); err != nil {
		return result, err
	}
	if nativeMemberLoginMissing(s.Resources) {
		return result, auth.ErrNativeHorseDependency
	}
	for _, name := range []string{"dm", "1", "2", "3", "4", "5", "6"} {
		path := "/games/horse/" + name + ".gif"
		actual, ok := s.Resources.PublicGETResource(path)
		if !ok || actual != path {
			return result, auth.ErrNativeHorseDependency
		}
	}
	switch kind {
	case frontend.HorseIndex, frontend.HorseDoit, frontend.HorseConfig:
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			return result, auth.ErrNativeHorseDependency
		}
	case frontend.HorseHistory, frontend.HorseBets, frontend.HorseInfo:
		if r.Method != http.MethodGet {
			return result, auth.ErrNativeHorseDependency
		}
	default:
		return result, auth.ErrNativeHorseDependency
	}
	p, err := s.Requests.PrepareWaBaoRequest(ctx, r)
	if err != nil {
		return result, err
	}
	if p.Release != nil {
		defer p.Release()
	}
	result.SetCookies = p.Cookies
	if p.resolved != nil && p.resolved.user != nil {
		p.Actor.ActionTime, p.Actor.ActionState, p.Actor.ActionStateRead = p.resolved.user.ActionTime, p.resolved.user.ActionState, p.resolved.user.LatestProfileFieldsRead
	}
	if p.Denied {
		result.Status = http.StatusForbidden
		return result, nil
	}
	action, err := p.Value("action")
	if err != nil {
		return frontend.HorsePageResult{}, err
	}
	if kind == frontend.HorseIndex && r.Method == http.MethodPost {
		if action != "del" {
			return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
		}
		for _, field := range p.Values.Form {
			name := strings.ToLower(field.Name.String())
			switch name {
			case "action", "siteid", "classid", "sid", "needpassword", "go", "r", "c", "ver", "cs", "lang", "myua", "width", "tj":
			case "n":
				if len(field.Value) != 0 {
					return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
				}
			default:
				return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
			}
		}
		if p.Values.Form.Get("needpassword") == nil {
			return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
		}
	}
	if kind == frontend.HorseDoit || kind == frontend.HorseConfig || kind == frontend.HorseIndex && action == "del" {
		if p.Actor.UserID == 0 {
			return s.login(p, r)
		}
	}
	if kind == frontend.HorseConfig || kind == frontend.HorseIndex && action == "del" {
		managerRequest := p
		if kind == frontend.HorseIndex && p.resolved.class != nil {
			classAdmin := "|" + p.resolved.class.Admin + "|"
			if strings.Contains(classAdmin, "|"+strconv.FormatInt(p.Actor.UserID, 10)+"|") {
				managerRequest.Actor.Manager = true
			}
		}
		cookies, gateError := s.Management.AuthorizeWaBaoManager(ctx, r, managerRequest)
		if gateError != nil {
			var failure *NativeWaBaoManagerFailure
			if !errors.As(gateError, &failure) {
				return frontend.HorsePageResult{}, gateError
			}
			return s.managementTerminal(ctx, r, p, kind, failure)
		}
		result.SetCookies = append(result.SetCookies, cookies...)
		if kind == frontend.HorseIndex {
			if err = s.Repository.ClearHorse(ctx, p.Actor.SiteID); err != nil {
				return frontend.HorsePageResult{}, err
			}
		}
	}
	view := frontend.HorsePageView{PageContext: nativeHorseCloneContext(p.Context), Kind: kind, SourceVersion: p.Version, UserID: strconv.FormatInt(p.Actor.UserID, 10), MoneyName: p.MoneyName, AdmissionConfirmed: true}
	raw := map[string]string{}
	if p.resolved.class != nil {
		view.Position = p.resolved.class.Position
	} else {
		view.Position = p.resolved.envelope.Site.SitePosition
	}
	if p.Version == "1" || kind == frontend.HorseConfig {
		view.VersionSwitchConfirmed = true
		view.VersionSwitch = nativeWaBaoEmptyDisplay()
	}
	if p.Version != "1" {
		class, parseErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.Context.ClassID))
		if parseErr != nil {
			return frontend.HorsePageResult{}, parseErr
		}
		open, settingErr := p.members.setting("KL_Open_Web")
		if settingErr != nil {
			return frontend.HorsePageResult{}, settingErr
		}
		view.CustomLayout, err = (NativeMemberLayoutSource{OpenWeb: open.String(), Templates: p.members.Templates}).Read(ctx, p.Actor.SiteID, class, p.Version, NativeMemberLayoutView)
		if err != nil {
			return frontend.HorsePageResult{}, err
		}
	}
	switch kind {
	case frontend.HorseIndex:
		ads, e := s.PresentationStore.ReadWaBaoGamesAds(ctx, p.Actor.SiteID)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		if ads == nil {
			return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
		}
		state, e := s.Business.Index(ctx, p.Actor)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		data := &frontend.HorseIndexPage{Balance: strconv.FormatInt(p.Actor.Money, 10), TodayTimes: strconv.FormatInt(state.Config.TodayTimes, 10), TodayMoney: strconv.FormatInt(state.Config.TodayMoney, 10), PeriodID: strconv.FormatInt(state.Current.PeriodID, 10), LeftTime: auth.NativeHorseTimeText(state.LeftSeconds), Refresh: p.RefreshToken, ShowChat: int(state.ShowChat), ChatListConfirmed: true, IsManager: p.Actor.Manager, ManagerConfirmed: true}
		if int64(data.ShowChat) != state.ShowChat {
			return frontend.HorsePageResult{}, legacy.ErrCLROverflow
		}
		if ads.ThreeShowTop != nil {
			data.AdTop = nativeHorseRawSlot(raw, "ad-top", ads.ThreeShowTop.String())
		}
		if ads.ThreeShowDown != nil {
			data.AdDown = nativeHorseRawSlot(raw, "ad-down", ads.ThreeShowDown.String())
		}
		for i := range data.Odds {
			data.Odds[i] = auth.NativeHorseSlot(state.Config.Config, i+1)
			data.PeriodBets[i] = strconv.FormatInt(state.Current.Bets[i], 10)
			data.Enter[i] = s.link(nativeHorsePath(frontend.HorseDoit), nativeHorseQ(p, "myhorse", strconv.Itoa(i+1), "id", data.PeriodID))
		}
		data.BankBackURL, data.Bank, e = s.bankLink(p, r, view.UserID)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		data.Mine = s.link(nativeHorsePath(frontend.HorseBets), nativeHorseQ(p, "touserid", view.UserID))
		data.History = s.link(nativeHorsePath(frontend.HorseHistory), nativeHorseQ(p))
		data.RefreshLink = s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p, "r", data.Refresh))
		data.CurrentBets = s.link(nativeHorsePath(frontend.HorseBets), nativeHorseQ(p, "toid", data.PeriodID))
		data.Rules = s.link(nativeHorsePath(frontend.HorseInfo), nativeHorseQ(p))
		if state.Last != nil {
			data.Last = &frontend.HorseLastDraw{PeriodID: strconv.FormatInt(state.Last.PeriodID, 10), Number: strconv.FormatInt(state.Last.Number, 10), Result: state.Last.Result, WinAllMoney: strconv.FormatInt(state.Last.WinAllMoney, 10), Winners: s.link(nativeHorsePath(frontend.HorseBets), nativeHorseQ(p, "towin", "1", "toid", strconv.FormatInt(state.Last.PeriodID, 10)))}
		}
		data.ChatForm = s.form("/games/chat/book_re.html")
		if state.ShowChat > 0 {
			rows, e := s.PresentationStore.ReadWaBaoChat(ctx, p.Actor.SiteID, state.ShowChat)
			if e != nil {
				return frontend.HorsePageResult{}, e
			}
			if rows != nil {
				data.ChatRows = make([]frontend.HorseChatRow, 0, len(rows))
				data.ChatMore = s.link("/games/chat/book_re.html", nativeHorseQ(p, "nid", "horse"))
			}
			for i, row := range rows {
				key := strconv.Itoa(i)
				data.ChatRows = append(data.ChatRows, frontend.HorseChatRow{GameID: row.GameID, GameName: row.GameName, UserID: strconv.FormatInt(row.UserID, 10), Time: row.At.Format("01-02 15:04"), Nickname: nativeHorseRawSlot(raw, "chat-name-"+key, row.Nickname), Content: nativeHorseRawSlot(raw, "chat-content-"+key, row.Content), Game: s.link("/games/"+row.GameID+"/index.html", nativeHorseQ(p)), User: s.link("/bbs/userinfo.html", nativeHorseQ(p, "touserid", strconv.FormatInt(row.UserID, 10)))})
			}
		}
		data.WinnerRank = s.link("/games/rank/book_list.html", nativeHorseQ(p, "nid", "horse", "type", "0"))
		data.MoneyRank = s.link("/games/rank/book_list.html", nativeHorseQ(p, "nid", "horse", "type", "1"))
		if data.IsManager {
			data.Config = s.link(nativeHorsePath(frontend.HorseConfig), nativeHorseQ(p, "backtype", "wap"))
			data.Clear = s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p, "action", "del"))
		}
		data.Center = s.link(frontend.NativeGamesDirectoryPath, nativeHorseQ(p))
		data.Home = s.link("/wapindex.html", url.Values{"siteid": {p.Context.SiteID}, "classid": {"0"}})
		view.Index = data
		flag, e := s.Repository.HorseSubMoneyFlag(ctx, p.Actor.SiteID, p.Actor.UserID, p.Actor.IP)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		if !strings.Contains(flag, "horse") {
			action := legacy.TextFromString("\u5728\u73a9" + `<a href="` + nativeHorsePath(frontend.HorseIndex) + "?siteid=" + p.Context.SiteID + "&amp;classid=" + p.Context.ClassID + `&amp;sid=[sid]">` + auth.NativeHorseGameName + `</a>`)
			frame, e := p.members.VisitFrame(ctx, r, p.Values, p.session, *p.resolved, action, legacy.Text{})
			if e != nil {
				return frontend.HorsePageResult{}, e
			}
			if _, e = s.Visits.ExecuteVisit(ctx, frame); e != nil {
				return frontend.HorsePageResult{}, e
			}
			if e = s.Repository.SetHorseSubMoneyFlag(ctx, p.Actor.SiteID, p.Actor.UserID, p.Actor.IP, flag); e != nil {
				return frontend.HorsePageResult{}, e
			}
		}
	case frontend.HorseDoit:
		id, e := p.Value("id")
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		choice, e := p.Value("myhorse")
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		state, e := s.Business.DoitWithMoney(ctx, p.Actor, id, choice, action, func() (string, error) { return p.Value("mymoney") })
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		if state.Tip != "" {
			return s.tip(ctx, r, p, kind, state.Tip, nativeHorsePath(frontend.HorseIndex)+"?"+nativeHorseQ(p).Encode())
		}
		var notice *auth.NativeWaBaoActionNotice
		if errors.As(state.Error, &notice) {
			return s.tip(ctx, r, p, kind, notice.Message, "")
		}
		data := &frontend.HorseDoitPage{HorseOutcome: frontend.HorseOutcome{Info: state.Info, SuccessConfirmed: state.Info == "OK"}, Balance: strconv.FormatInt(p.Actor.Money, 10), LeftTime: auth.NativeHorseTimeText(state.LeftSeconds), Choice: state.Choice, PeriodID: id, Min: strconv.FormatInt(state.Min, 10), Max: strconv.FormatInt(state.Max, 10), Percent: strconv.FormatInt(state.Percent, 10), WaitSeconds: p.WaitingSeconds, ChoiceConfirmed: true, Return: s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p)), Home: s.link("/wapindex.html", url.Values{"siteid": {p.Context.SiteID}})}
		if state.Info == "OK" {
			data.SuccessReturn = s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p))
		} else {
			data.Form = s.form(nativeHorsePath(frontend.HorseDoit))
		}
		view.Doit = data
		if state.Error != nil {
			view.Error, err = s.sourceError(p, raw, state.Error, false)
			if err != nil {
				return frontend.HorsePageResult{}, err
			}
		}
	case frontend.HorseHistory:
		if err = s.Repository.PruneHorseHistory(ctx, p.Actor.SiteID); err != nil {
			return frontend.HorsePageResult{}, err
		}
		rows, e := s.Repository.HorseHistory(ctx, p.Actor.SiteID)
		data := &frontend.HorseHistoryPage{ListConfirmed: true, Return: s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p)), Center: s.link(frontend.NativeGamesDirectoryPath, nativeHorseQ(p))}
		if e != nil {
			view.Error, err = s.sourceError(p, raw, e, true)
			if err != nil {
				return frontend.HorsePageResult{}, err
			}
		} else {
			if rows != nil {
				data.Rows = make([]frontend.HorseHistoryRow, 0, len(rows))
			}
			for _, row := range rows {
				item := frontend.HorseHistoryRow{PeriodID: strconv.FormatInt(row.PeriodID, 10), Number: strconv.FormatInt(row.Number, 10), Result: row.Result}
				if row.Result != "" {
					item.Record = s.link(nativeHorsePath(frontend.HorseBets), nativeHorseQ(p, "toid", item.PeriodID))
				}
				data.Rows = append(data.Rows, item)
			}
		}
		view.History = data
	case frontend.HorseBets:
		data, e := s.bets(ctx, p, raw)
		if e != nil {
			if data == nil {
				return frontend.HorsePageResult{}, e
			}
			view.Error, err = s.sourceError(p, raw, e, true)
			if err != nil {
				return frontend.HorsePageResult{}, err
			}
		}
		view.Bets = data
	case frontend.HorseInfo:
		config, e := s.Business.Config(ctx, p.Actor.SiteID, false)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		if config == nil {
			return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
		}
		view.Info = &frontend.HorseInfoPage{Minutes: auth.NativeHorseSlot(config.Config, 7), Percent: auth.NativeHorseSlot(config.Config, 0), Min: auth.NativeHorseSlot(config.Config, 8), Max: auth.NativeHorseSlot(config.Config, 9), TimesLimit: auth.NativeHorseSlot(config.Config, 11), MoneyLimit: auth.NativeHorseSlot(config.Config, 12), Return: s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p)), Home: s.link("/wapindex.html", url.Values{"siteid": {p.Context.SiteID}, "classid": {"0"}})}
	case frontend.HorseConfig:
		config, e := s.Business.Config(ctx, p.Actor.SiteID, true)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		back, e := p.Value("backtype")
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		data := &frontend.HorseConfigPage{BackType: back, Form: s.form(nativeHorsePath(frontend.HorseConfig))}
		for i := range data.Parameters {
			data.Parameters[i] = auth.NativeHorseSlot(config.Config, i)
		}
		if p.Version == "1" {
			value := p.Values.Form.Get("chkall").String()
			data.CheckAll = &value
		}
		if action == "gomod" {
			for i := range data.Parameters {
				data.Parameters[i], e = p.Value("par" + strconv.Itoa(i))
				if e != nil {
					break
				}
			}
			if e == nil {
				data.Parameters, data.Info, e = s.Business.SaveConfig(ctx, config, data.Parameters)
			}
			if e != nil {
				view.Error, err = s.sourceError(p, raw, e, false)
				if err != nil {
					return frontend.HorsePageResult{}, err
				}
			}
			data.SuccessConfirmed = data.Info == "OK"
		}
		if back == "wap" {
			data.Return = s.link(nativeHorsePath(frontend.HorseIndex), nativeHorseQ(p))
		} else if back == "gamesadmin" {
			data.Return = s.link("/games/gamesadmin.html", nativeHorseQ(p))
		}
		view.Config = data
	}
	view, err = s.finishHorsePage(ctx, r, p, view, raw)
	if err != nil {
		return frontend.HorsePageResult{}, err
	}
	result.Status = http.StatusOK
	result.View = view
	return result, nil
}
func (s *NativeHorseService) sourceError(p NativeWaBaoRequest, raw map[string]string, cause error, plain bool) (*frontend.HomepageContent, error) {
	show := ""
	if !plain {
		value, err := p.members.setting("KL_ShowAllError")
		if err != nil {
			return nil, err
		}
		show = value.String()
	}
	source, err := nativeMessageSourceErrorHTML(cause, show, plain)
	if err != nil {
		return nil, err
	}
	return nativeHorseRawSlot(raw, "error", source), nil
}
func (s *NativeHorseService) bankLink(p NativeWaBaoRequest, r *http.Request, user string) (string, frontend.HorseLink, error) {
	// Retain the real original request URL, including refresh/action fields.
	// A password-continuation source URL cannot be exposed as a bank backurl;
	// keep its labelled operation explicitly unavailable rather than inventing
	// a shorter source URL or echoing a credential.
	for _, group := range []legacy.Values{p.Values.Query, p.Values.Form} {
		for _, field := range group {
			switch strings.ToLower(field.Name.String()) {
			case "needpassword", "password", "passwd", "logpass", "n", "token", "csrf", "session", "sessionid":
				if len(field.Value) != 0 {
					return "", frontend.HorseLink{HorseBinding: frontend.HorseBinding{PendingReason: frontend.HorseOperationUnavailable}}, nil
				}
			}
		}
	}
	source, err := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(r.URL.Path), p.Values, legacy.TextFromString(p.Context.SiteID), p.members.Matching.IndexOf)
	if err != nil {
		return "", frontend.HorseLink{}, err
	}
	source, err = auth.AdminLayoutURLtoWAP(source)
	if err != nil {
		return "", frontend.HorseLink{}, err
	}
	back := "/" + strings.TrimPrefix(source.Replace("&amp;", "&").String(), "/")
	return back, s.link("/bbs/banklist.html", nativeHorseQ(p, "key", user, "backurl", back)), nil
}
func (s *NativeHorseService) login(p NativeWaBaoRequest, r *http.Request) (frontend.HorsePageResult, error) {
	for _, group := range []legacy.Values{p.Values.Query, p.Values.Form} {
		for _, field := range group {
			switch strings.ToLower(field.Name.String()) {
			case "needpassword", "password", "passwd", "logpass", "n":
				if len(field.Value) != 0 {
					return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
				}
			}
		}
	}
	back, err := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(r.URL.Path), p.Values, legacy.TextFromString(p.Context.SiteID), p.members.Matching.IndexOf)
	if err != nil {
		return frontend.HorsePageResult{}, err
	}
	target := frontend.LoginPath + "?" + nativeHorseQ(p, "backurl", "/"+strings.TrimPrefix(back.Replace("&amp;", "&").String(), "/")).Encode()
	return frontend.HorsePageResult{Status: http.StatusFound, RedirectURL: target, SetCookies: p.Cookies}, nil
}
func (s *NativeHorseService) tip(ctx context.Context, r *http.Request, p NativeWaBaoRequest, kind frontend.HorsePageKind, message, back string) (frontend.HorsePageResult, error) {
	v := frontend.HorseTerminalView{PageContext: frontend.ClonePageContext(p.Context), Page: kind, Kind: frontend.HorseTerminalTip, SourceVersion: p.Version, Content: nativeWaBaoText(message), TerminalConfirmed: true, Home: s.link("/wapindex.html", url.Values{"siteid": {p.Context.SiteID}})}
	if back != "" {
		target, e := url.Parse(back)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		v.Back = s.link(target.Path, target.Query())
	}
	return s.finishTerminal(ctx, r, p, v, message, NativeMemberLayoutListTip)
}
func (s *NativeHorseService) finishTerminal(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.HorseTerminalView, raw string, outcome NativeMemberLayoutOutcome) (frontend.HorsePageResult, error) {
	if p.Version != "1" && v.Kind != frontend.HorseTerminalPassword {
		open, e := p.members.setting("KL_Open_Web")
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		class, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.Context.ClassID))
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
		v.CustomLayout, e = (NativeMemberLayoutSource{OpenWeb: open.String(), Templates: p.members.Templates}).Read(ctx, p.Actor.SiteID, class, p.Version, outcome)
		if e != nil {
			return frontend.HorsePageResult{}, e
		}
	}
	v, e := s.finishHorseTerminal(ctx, r, p, v, raw)
	if e != nil {
		return frontend.HorsePageResult{}, e
	}
	return frontend.HorsePageResult{Status: http.StatusOK, SetCookies: p.Cookies, Terminal: &v}, nil
}
func (s *NativeHorseService) managementTerminal(ctx context.Context, r *http.Request, p NativeWaBaoRequest, kind frontend.HorsePageKind, failure *NativeWaBaoManagerFailure) (frontend.HorsePageResult, error) {
	if failure.Outcome == "ROLE_FORBIDDEN" {
		message := "\u60a8\u6ca1\u6709\u6743\u9650\uff01"
		if p.Context.Lang == "1" {
			message = "\u60a8\u6c92\u6709\u6b0a\u9650\uff01"
		} else if p.Context.Lang == "2" {
			message = "You do not have permission!"
		}
		return s.tip(ctx, r, p, kind, message, nativeHorsePath(frontend.HorseIndex)+"?"+nativeHorseQ(p).Encode())
	}
	if failure.Outcome != auth.NativeMemberPasswordRequired && failure.Outcome != auth.NativeMemberPasswordRejected {
		return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
	}
	// Original needpassword -> n captures are never allowed to disclose a rejected
	// credential. The ABI explicitly requires fail-closed instead of that capture.
	for _, group := range []legacy.Values{p.Values.Query, p.Values.Form} {
		for _, field := range group {
			name := strings.ToLower(field.Name.String())
			if (name == "needpassword" || name == "n") && len(field.Value) != 0 {
				return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
			}
		}
	}
	back, e := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(r.URL.Path), p.Values, legacy.TextFromString(p.Context.SiteID), p.members.Matching.IndexOf)
	if e != nil {
		return frontend.HorsePageResult{}, e
	}
	back, e = p.Filter.ToHtm(back.Replace("needpassword=", "n="))
	if e != nil {
		return frontend.HorsePageResult{}, e
	}
	back, e = auth.AdminLayoutURLtoWAP(back)
	if e != nil {
		return frontend.HorsePageResult{}, e
	}
	path := nativeHorsePath(kind)
	u, e := url.Parse("/" + strings.TrimPrefix(back.Replace("&amp;", "&").String(), "/"))
	if e != nil || u.Path != path {
		return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
	}
	form := &frontend.HorsePasswordForm{ActionURL: u.String()}
	if p.Version != "1" {
		form.ActionURL = path
		seen := map[string]bool{}
		for _, segment := range strings.Split(u.RawQuery, "&") {
			parts := strings.Split(segment, "=")
			if len(parts) < 2 || parts[0] == "" || seen[parts[0]] {
				continue
			}
			seen[parts[0]] = true
			form.QueryFields = append(form.QueryFields, frontend.NativeHiddenField{Name: parts[0], Value: parts[1]})
		}
		form.ClientIP = p.Actor.IP
		if p.PasswordIdentity == nil {
			return frontend.HorsePageResult{}, auth.ErrNativeHorseDependency
		}
		form.ShowDisableHint = strings.Index("|00|01|", p.PasswordIdentity.ManagerLevel.String()) > 0
	}
	message := "\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801\uff1a<br/>"
	if failure.Outcome == auth.NativeMemberPasswordRejected {
		message = "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>"
	}
	v := frontend.HorseTerminalView{PageContext: frontend.ClonePageContext(p.Context), Page: kind, Kind: frontend.HorseTerminalPassword, SourceVersion: p.Version, Content: nativeWaBaoText(message), Password: form, TerminalConfirmed: true, Home: s.link("/wapindex.html", url.Values{"siteid": {p.Context.SiteID}})}
	return s.finishTerminal(ctx, r, p, v, message, NativeMemberLayoutView)
}
