package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeGamesChatConversationPath = "/games/chat/book_re.html"

type NativeGamesChatStore interface {
	CountNativeGamesChat(context.Context, int64) (int64, error)
	ReadNativeGamesChatList(context.Context, int64, auth.NativeWaBaoListWindow) ([]repository.NativeWaBaoChat, error)
	AddNativeGamesChat(context.Context, repository.NativeWaBaoChat) (int64, error)
}

// One real Conversation owner. The four unimplemented admin pages are neither
// registered nor satisfied by service methods that return a pretend result.
type NativeGamesChatService struct {
	Requests      NativeWaBaoRequestSource
	Store         NativeGamesChatStore
	Users         repository.Users
	Visits        *NativeMemberVisitExecutor
	WholeBody     *NativeGamesPagePresentation
	ModuleTargets NativeHomepageModuleTargetSource
	Bindings      NativeWaBaoBindings
	InstanceName  legacy.Text
	Now           func() time.Time
}

var _ frontend.GamesChatConversationService = (*NativeGamesChatService)(nil)
var _ NativeGamesChatStore = repository.NativeWaBaoPresentationRepository{}

func NewNativeGamesChatService(s NativeGamesChatService) (*NativeGamesChatService, error) {
	if nativeMemberLoginMissing(s.Requests) || nativeMemberLoginMissing(s.Store) || s.Users.DB == nil || s.Users.Timeout <= 0 || s.Visits == nil || s.WholeBody == nil || nativeMemberLoginMissing(s.ModuleTargets) || s.Bindings.Engine == nil || s.InstanceName == nil || s.Now == nil {
		return nil, auth.ErrNativeGamesChatDependency
	}
	return &s, nil
}

type NativeGamesChatServiceFailure struct {
	Stage                            string
	CommandCommitted, RetryForbidden bool
	Visit                            *NativeMemberVisitResult
	Common                           *NativeMemberCommonResult
	Cause                            error
}

func (e *NativeGamesChatServiceFailure) Error() string {
	return "native games chat failed at " + e.Stage
}
func (e *NativeGamesChatServiceFailure) Unwrap() error { return e.Cause }

type nativeGamesChatRequest struct {
	Page                               NativeWaBaoRequest
	Request                            *http.Request
	Site                               *auth.WAPUserModel
	Action, GameID, LPage, ErrorSource string
	Pagination                         *frontend.HomepageContent
	Rows                               []repository.NativeWaBaoChat
	ConversionAttempted                bool
	Visit                              *NativeMemberVisitResult
}

func nativeGamesChatQ(v frontend.GamesChatView, extra ...string) url.Values {
	q := url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}
	for i := 0; i < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return q
}

func (s *NativeGamesChatService) control(method, path string, q url.Values) frontend.GamesChatControl {
	c := s.Bindings.Control(method, path, q, "")
	return frontend.GamesChatControl{URL: c.URL, Bound: c.Bound, UnavailableReason: c.UnavailableReason}
}

// Preserve the source's field order, lower-case percent escapes and actoin.
// This is one HttpUtility-equivalent layer; HTML form encoding is another.
func nativeGamesChatEncodedBack(version, site, class, game string) (string, error) {
	action := "actoin"
	if version == "1" {
		action = "action"
	}
	source := nativeGamesChatConversationPath + "?" + action + "=class&siteid=" + site + "&classid=" + class + "&id=" + game
	return legacy.URLEncode(legacy.TextFromString(source)), nil
}

func (s *NativeGamesChatService) start(ctx context.Context, r *http.Request) (state *nativeGamesChatRequest, result frontend.GamesChatResult, err error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil || r.URL.Path != nativeGamesChatConversationPath || r.Method != http.MethodGet && r.Method != http.MethodPost || nativeMemberLoginMissing(s.Requests) {
		return nil, result, auth.ErrNativeGamesChatDependency
	}
	p, err := s.Requests.PrepareWaBaoRequest(ctx, r)
	if err != nil {
		return nil, result, err
	}
	state = &nativeGamesChatRequest{Page: p, Request: r}
	fail := func(e error) (*nativeGamesChatRequest, frontend.GamesChatResult, error) {
		if p.Release != nil {
			p.Release()
			state.Page.Release = nil
		}
		return state, frontend.GamesChatResult{}, e
	}
	if p.resolved == nil || p.resolved.envelope.Site == nil || p.Actor.SiteID <= 0 || p.Context.Navigation == nil || p.session == nil || p.Denied {
		return fail(auth.ErrNativeGamesChatDependency)
	}
	if !slices.Contains([]string{"2", "3", "4"}, p.Version) {
		return fail(errors.Join(auth.ErrNativeGamesChatDependency, auth.ErrWAPToWMLPending))
	}
	state.Action, err = p.Value("action")
	if err != nil {
		return fail(err)
	}
	state.GameID, err = p.Value("nid")
	if err != nil {
		return fail(err)
	}
	state.LPage, err = p.Value("lpage")
	if err != nil {
		return fail(err)
	}
	name, err := auth.NativeGamesChatGameName(state.GameID)
	if err != nil {
		return fail(err)
	}
	back, err := nativeGamesChatEncodedBack(p.Version, p.Context.SiteID, p.Context.ClassID, state.GameID)
	if err != nil {
		return fail(err)
	}
	title, err := auth.GetWAPLang(legacy.TextFromString("\u67e5\u770b\u804a\u5929|\u67e5\u770b\u804a\u5929|View Reply"), legacy.TextFromString(p.Context.Lang))
	if err != nil {
		return fail(err)
	}
	result.Status = http.StatusOK
	result.SetCookies = slices.Clone(p.Cookies)
	result.ActionResolutionConfirmed = true
	result.EffectiveAction = "class"
	if state.Action == "add" {
		result.EffectiveAction = "add"
	}
	result.View = frontend.GamesChatView{PageContext: frontend.ClonePageContext(p.Context), Page: frontend.GamesChatConversation, SourceVersion: p.Version, Title: title.String(), WaitingSeconds: p.WaitingSeconds,
		AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true, PermissionConfirmed: true, Links: map[string]frontend.GamesChatControl{},
		Conversation: &frontend.GamesChatConversationData{GameID: state.GameID, GameName: name, LPage: state.LPage, EncodedBackURL: back, UserID: strconv.FormatInt(p.Actor.UserID, 10), ListNull: true}}
	return state, result, nil
}

func nativeGamesChatSourceWindow(p NativeWaBaoRequest, siteSize int64, count func() (int64, error)) (w auth.NativeWaBaoListWindow, err error) {
	w = auth.NativeWaBaoListWindow{Size: 10, Page: 1}
	size := siteSize
	// PageWap clamps the selected site model before the page converts it.
	if size < 1 {
		size = 1
	}
	if p.resolved != nil && p.resolved.class != nil && p.resolved.class.IsModel >= 1 {
		size = p.resolved.class.IsModel
	}
	if size < -2147483648 || size > 2147483647 {
		return w, legacy.ErrCLROverflow
	}
	w.Size = size
	raw, err := p.Value("getTotal")
	if err != nil {
		return w, err
	}
	if raw != "" && raw != "0" {
		value, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
		if e == nil && (value < -2147483648 || value > 2147483647) {
			e = legacy.ErrCLROverflow
		}
		if e != nil {
			return w, e
		}
		w.Total = value
	} else {
		value, e := count()
		if e != nil {
			return w, e
		}
		w.Total = value
	}
	raw, err = p.Value("page")
	if err != nil {
		return w, err
	}
	if raw != "" {
		value, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
		if e != nil {
			return w, e
		}
		w.Page = value
	}
	value, e := auth.WAPCheckCurrentPage(w.Total, w.Size, w.Page)
	if e != nil {
		return w, e
	}
	w.Page = value
	return w, nil
}

func (s *NativeGamesChatService) read(ctx context.Context, state *nativeGamesChatRequest, v *frontend.GamesChatView) (err error) {
	defer func() {
		if err == nil {
			return
		}
		if errors.Is(err, auth.ErrNativeGamesChatDependency) || errors.Is(err, auth.ErrNativeWaBaoDependency) || errors.Is(err, ErrNativeHomepagePending) || errors.Is(err, auth.ErrWAPToWMLPending) {
			return
		}
		source, e := nativeMessageSourceErrorHTML(err, "", true)
		if e != nil {
			err = errors.Join(err, e)
			return
		}
		state.ErrorSource = source
		err = nil
	}()
	if state.Site == nil {
		return auth.ErrNativeGamesChatDependency
	}
	w, err := nativeGamesChatSourceWindow(state.Page, state.Site.MaxPerPageDefault, func() (int64, error) { return s.Store.CountNativeGamesChat(ctx, state.Page.Actor.SiteID) })
	if err != nil {
		return err
	}
	q := nativeGamesChatQ(*v, "action", "class", "nid", state.GameID, "lpage", state.LPage, "getTotal", strconv.FormatInt(w.Total, 10))
	state.Pagination = nativeGamesChatPagination(s, state.Page, w, q)
	rows, err := s.Store.ReadNativeGamesChatList(ctx, state.Page.Actor.SiteID, w)
	if err != nil {
		return err
	}
	state.Rows = rows
	v.Conversation.ListNull = rows == nil
	for _, row := range rows {
		// Original site-wide list includes other games and unreviewed rows.
		// Row game/user links bind only genuinely installed target handlers.
		path, e := nativeWaBaoGamePath(row.GameID)
		if e != nil {
			return e
		}
		item := frontend.GamesChatRow{ID: strconv.FormatInt(row.ID, 10), GameID: row.GameID, GameName: row.GameName, UserID: strconv.FormatInt(row.UserID, 10), Time: row.At.Format("01-02 15:04"),
			Game: s.control(http.MethodGet, path, nativeGamesChatQ(*v)), User: s.control(http.MethodGet, "/bbs/userinfo.html", url.Values{"siteid": {v.SiteID}, "touserid": {strconv.FormatInt(row.UserID, 10)}, "id": {strconv.FormatInt(row.ID, 10)}, "backurl": {""}})}
		v.Conversation.Rows = append(v.Conversation.Rows, item)
	}
	return nil
}

func (s *NativeGamesChatService) links(v *frontend.GamesChatView) {
	c := v.Conversation
	c.Form = s.control(http.MethodPost, nativeGamesChatConversationPath, nil)
	path := "/games/" + c.GameID + "/index.html"
	v.Links["parent"] = s.control(http.MethodGet, path, nativeGamesChatQ(*v, "id", c.GameID, "lpage", c.LPage))
	v.Links["center"] = s.control(http.MethodGet, "/Games/gamesindex.html", nativeGamesChatQ(*v))
	if v.Info == "OK" {
		v.Links["success-return"] = s.control(http.MethodGet, path, nativeGamesChatQ(*v, "nid", c.GameID, "lpage", c.LPage))
	}
}

func (s *NativeGamesChatService) add(ctx context.Context, r *http.Request, state *nativeGamesChatRequest, result *frontend.GamesChatResult) error {
	p := state.Page
	content, err := legacy.NativeMemberRequestValue(p.Values, "content", p.Filter)
	if err != nil {
		return err
	}
	back, err := p.Value("backurl")
	if err != nil {
		return err
	}
	if p.Actor.UserID == 0 {
		if !s.control(http.MethodGet, "/waplogin.html", nil).Bound {
			return auth.ErrNativeGamesChatDependency
		}
		// Response.Redirect concatenates the already encoded hidden backurl;
		// do not decode/re-encode it into a different redirect query.
		target := "/waplogin.html?siteid=" + p.Context.SiteID + "&backurl=" + strings.ReplaceAll(back, "&amp;", "&") + "&sid=" + p.Context.SID
		if _, err = frontend.NativePageURL(target); err != nil {
			return err
		}
		result.Status, result.RedirectURL, result.View = http.StatusFound, target, frontend.GamesChatView{}
		return nil
	}
	previous, present := p.session.GetText("content")
	input := auth.NativeGamesChatAddInput{SiteID: p.Actor.SiteID, UserID: p.Actor.UserID, GameID: state.GameID, Nickname: p.Actor.Nickname, Content: content, Previous: previous, PreviousPresent: present, WaitingSeconds: p.WaitingSeconds}
	steps := auth.NativeGamesChatAddSteps{
		IndexOf: p.members.Matching.IndexOf,
		ActionSeconds: func() (int64, error) {
			return auth.UserActionTimeWAPUserDAL(legacy.TextFromString(p.Context.SiteID), legacy.TextFromString(strconv.FormatInt(p.Actor.UserID, 10)), legacy.TextFromString(p.Actor.IP), legacy.TextFromString("ss"), auth.WAPUserVisitDatasetSteps(ctx, &repository.WAPBLLConnection{Users: s.Users, Identity: s.InstanceName}))
		},
		SiteIsCheck: func() (int64, error) {
			if state.Site == nil {
				return 0, auth.ErrNativeGamesChatDependency
			}
			return state.Site.IsCheck, nil
		},
		Now: s.Now,
		Insert: func(row auth.NativeGamesChatSpeech) error {
			_, e := s.Store.AddNativeGamesChat(ctx, repository.NativeWaBaoChat{SiteID: row.SiteID, UserID: row.UserID, IsCheck: row.IsCheck, GameID: row.GameID, GameName: row.GameName, Nickname: row.Nickname, Content: row.Content, At: row.At})
			return e
		},
		Remember: func(value legacy.Text) error {
			if !p.session.SetText("content", value) {
				return auth.ErrNativeGamesChatDependency
			}
			return nil
		},
		Visit: func(text legacy.Text) error {
			name, e := auth.NativeGamesChatGameName(state.GameID)
			if e != nil {
				return e
			}
			action := legacy.TextFromString("\u5728\u73a9" + name + ":<a href=\"/games/" + state.GameID + "/index.html?siteid=" + p.Context.SiteID + "&amp;classid=" + p.Context.ClassID + "&amp;sid=[sid]\">")
			action = append(action, text...)
			action = append(action, legacy.TextFromString("</a>")...)
			// Do not inject the later response-header title into Page_Load Visit.
			frame, e := p.members.VisitFrame(ctx, r, p.Values, p.session, *p.resolved, action, legacy.TextFromString(""))
			if e != nil {
				return e
			}
			receipt, e := s.Visits.ExecuteVisit(ctx, frame)
			state.Visit = &receipt
			if e != nil {
				return e
			}
			if !receipt.Returned {
				return ErrNativeMemberVisitUnconfirmed
			}
			return nil
		},
	}
	out, err := auth.AddNativeGamesChatOriginal(input, steps)
	result.View.Info, result.View.MutationCommitted = out.Info, out.Committed
	return err
}

func (s *NativeGamesChatService) convert(ctx context.Context, r *http.Request, state *nativeGamesChatRequest, v *frontend.GamesChatView) error {
	if s.WholeBody == nil || state == nil || state.Page.resolved == nil || state.Request != r || state.ConversionAttempted || v == nil || v.ConvertedBody != nil || r == nil || r.URL == nil || r.URL.Path != nativeGamesChatConversationPath {
		return auth.ErrNativeGamesChatDependency
	}
	source := frontend.GamesChatOriginalBodySource{Error: state.ErrorSource, GameName: v.Conversation.GameName, Pagination: state.Pagination}
	for _, row := range state.Rows {
		source.Rows = append(source.Rows, frontend.GamesChatOriginalRowSource{GameName: row.GameName, Nickname: row.Nickname, Content: row.Content})
	}
	var raw bytes.Buffer
	if err := frontend.NativeGamesChatConversationSource(&raw, *v, source); err != nil {
		return err
	}
	state.ConversionAttempted = true
	class := auth.ClassInfo{}
	if state.Page.resolved.class != nil {
		class = *state.Page.resolved.class
	}
	converted, err := s.WholeBody.convertWithControls(ctx, r, state.Page.Values, *state.Page.resolved, class, raw.String(), s.ModuleTargets, nativeWaBaoOriginalControls{Bindings: s.Bindings})
	if err != nil {
		return err
	}
	if converted == nil {
		return auth.ErrNativeGamesChatDependency
	}
	v.ConvertedBody = converted
	return nil
}

func (s *NativeGamesChatService) run(ctx context.Context, r *http.Request, command *frontend.GamesChatPostCommand) (result frontend.GamesChatResult, err error) {
	state, result, err := s.start(ctx, r)
	if err != nil {
		return result, err
	}
	if state.Page.Release != nil {
		defer state.Page.Release()
	}
	stage := "request"
	defer func() {
		if err == nil {
			return
		}
		committed := result.View.MutationCommitted
		var add *auth.NativeGamesChatAddFailure
		if errors.As(err, &add) && add != nil {
			committed = committed || add.Outcome.Committed
		}
		common := state.Page.resolved.effects
		forbidden := committed || common.RetryForbidden
		if state.Visit != nil {
			forbidden = forbidden || state.Visit.RetryForbidden
		}
		err = &NativeGamesChatServiceFailure{Stage: stage, CommandCommitted: committed, RetryForbidden: forbidden, Visit: state.Visit, Common: &common, Cause: err}
		result = frontend.GamesChatResult{}
	}()
	if command != nil {
		if r.Method != http.MethodPost || nativeGamesChatRawCommand(state.Page.Values.Form, *command) != nil {
			return result, auth.ErrNativeGamesChatDependency
		}
		if command.Detailed {
			expected, e := nativeGamesChatEncodedBack(state.Page.Version, command.SiteID, command.ClassID, command.GameID)
			if e != nil || expected != command.EncodedBackURL {
				return result, auth.ErrNativeGamesChatDependency
			}
		}
	}
	// Keep the full site's isCheck; list sizing reapplies the already-reached
	// original PageWap MaxPerPage_Default minimum before its Int32 conversion.
	stage = "site model"
	state.Site, err = (NativeMemberRulesService{Store: s.WholeBody.siteStore}).rulesSite(ctx, *state.Page.resolved)
	if err != nil {
		return result, err
	}
	if state.Action == "add" {
		stage = "add"
		err = s.add(ctx, r, state, &result)
		if err != nil {
			return result, err
		}
		if result.RedirectURL != "" {
			return result, nil
		}
	}
	stage = "showclass"
	if err = s.read(ctx, state, &result.View); err != nil {
		return result, err
	}
	s.links(&result.View)
	stage = "whole original ToWML"
	if err = s.convert(ctx, r, state, &result.View); err != nil {
		return result, err
	}
	return result, nil
}

func nativeGamesChatRawCommand(values legacy.Values, c frontend.GamesChatPostCommand) error {
	for key, want := range map[string]string{"siteid": c.SiteID, "classid": c.ClassID, "sid": c.SID, "action": c.Action, "nid": c.GameID, "content": c.Content, "lpage": c.LPage, "backurl": c.EncodedBackURL, c.SubmitName: c.SubmitValue} {
		if values.Get(key).String() != want {
			return auth.ErrNativeGamesChatDependency
		}
	}
	return nil
}

func (s *NativeGamesChatService) LoadGamesChatPage(ctx context.Context, r *http.Request, page frontend.GamesChatPage) (frontend.GamesChatResult, error) {
	if page != frontend.GamesChatConversation || r == nil || r.Method != http.MethodGet {
		return frontend.GamesChatResult{}, auth.ErrNativeGamesChatDependency
	}
	// Page_Load dispatch is not restricted to POST: original GET action=add
	// reaches the same real write/redirect/Visit path.
	return s.run(ctx, r, nil)
}
func (s *NativeGamesChatService) PostGamesChat(ctx context.Context, r *http.Request, c frontend.GamesChatPostCommand) (frontend.GamesChatResult, error) {
	return s.run(ctx, r, &c)
}
