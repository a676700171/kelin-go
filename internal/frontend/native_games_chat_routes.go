package frontend

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type GamesChatFrontend struct {
	service GamesChatConversationService
	admin   GamesChatPageService
}

func NewGamesChatFrontend(service GamesChatPageService) (*GamesChatFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real games/chat page/action service is required")
	}
	return &GamesChatFrontend{service: service, admin: service}, nil
}

func (f *GamesChatFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.admin) {
		return errors.New("real games/chat admin services are required for the full batch")
	}
	return f.register(r, gamesChatPages)
}

func NewGamesChatConversationFrontend(service GamesChatConversationService) (*GamesChatFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("real games/chat conversation service is required")
	}
	return &GamesChatFrontend{service: service}, nil
}

func (f *GamesChatFrontend) RegisterNativeConversationRoutes(r *gin.Engine) error {
	return f.register(r, []GamesChatPage{GamesChatConversation})
}

func (f *GamesChatFrontend) register(r *gin.Engine, pages []GamesChatPage) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("games/chat native engine and real service are required")
	}
	var routes []nativeRoute
	for _, page := range pages {
		p := page
		routes = append(routes, nativeRoute{http.MethodGet, gamesChatPath(p), func(c *gin.Context) { f.handle(c, p) }})
		if p == GamesChatConversation || p == GamesChatGlobalList {
			routes = append(routes, nativeRoute{http.MethodPost, gamesChatPath(p), func(c *gin.Context) { f.handle(c, p) }})
		}
	}
	existing := make(map[string]bool)
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	// No shared asset registrar: check the complete page batch before installing.
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("games/chat route already registered: %s", key)
		}
		existing[key] = true
	}
	if err := memberEditorPreflight(r, routes); err != nil {
		return err
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func gamesChatFields(values url.Values, required, optional []string) error {
	allowed := make(map[string]bool)
	for _, key := range append(append([]string(nil), required...), optional...) {
		allowed[key] = true
	}
	for _, key := range required {
		if len(values[key]) != 1 {
			return fmt.Errorf("games/chat field missing or repeated: %s", key)
		}
	}
	for key, entries := range values {
		if !allowed[key] || len(entries) != 1 || !gamesChatText(entries[0]) {
			return errors.New("games/chat form contains unexpected or invalid fields")
		}
	}
	return nil
}

func gamesChatRequestQuery(r *http.Request) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, err
	}
	for _, values := range q {
		if len(values) != 1 || !gamesChatText(values[0]) {
			return nil, errors.New("games/chat query contains repeated or invalid fields")
		}
	}
	return q, nil
}

func gamesChatPostFields(c *gin.Context, currentQuery bool) (url.Values, error) {
	mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" {
		return nil, errors.New("games/chat form requires urlencoded fields")
	}
	if _, err := gamesChatRequestQuery(c.Request); err != nil {
		return nil, err
	}
	if !currentQuery && c.Request.URL.RawQuery != "" {
		return nil, errors.New("games/chat explicit form action has no source query")
	}
	limited := http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	defer limited.Close()
	raw, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	c.Request.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil }
	c.Request.Body, _ = c.Request.GetBody()
	err = c.Request.ParseForm()
	// The real member source reads GetBody. Keep Body replayable too, after
	// ParseForm consumes its private reader, without changing query/PostForm.
	c.Request.Body, _ = c.Request.GetBody()
	if err != nil {
		return nil, err
	}
	// Never read Request.Form here: aciont means a global POST can still carry
	// the current document query. The real backend receives both original sets.
	return c.Request.PostForm, nil
}

func gamesChatPostCommand(q url.Values) (GamesChatPostCommand, error) {
	detailed := len(q["lpage"]) != 0 || len(q["backurl"]) != 0
	required := []string{"action", "nid", "siteid", "classid", "sid", "content"}
	optional, submitName := []string{"g"}, "g"
	if detailed {
		required = append(required, "lpage", "backurl")
		optional, submitName = []string{"go"}, "go"
	}
	if err := gamesChatFields(q, required, optional); err != nil {
		return GamesChatPostCommand{}, err
	}
	if q.Get("action") != "add" {
		return GamesChatPostCommand{}, errors.New("games/chat speech action must be add")
	}
	// Both source descriptors are transport-valid. Only the real backend's
	// admitted source version chooses which branch this request belongs to.
	if detailed {
		modern := gamesChatBackURLCheck(q.Get("backurl"), q.Get("siteid"), q.Get("classid"), q.Get("nid"))
		text := gamesChatBackURLVersionCheck(q.Get("backurl"), q.Get("siteid"), q.Get("classid"), q.Get("nid"), "1")
		if modern != nil && text != nil {
			return GamesChatPostCommand{}, modern
		}
	}
	return GamesChatPostCommand{SiteID: q.Get("siteid"), ClassID: q.Get("classid"), SID: q.Get("sid"), Action: q.Get("action"), GameID: q.Get("nid"), Content: q.Get("content"), LPage: q.Get("lpage"), EncodedBackURL: q.Get("backurl"), SubmitName: submitName, SubmitValue: q.Get(submitName), Detailed: detailed, SubmitPresent: len(q[submitName]) == 1}, nil
}

func gamesChatAdminCommand(page GamesChatPage, q url.Values) (GamesChatAdminCommand, bool, error) {
	action := q.Get("action")
	list := page == GamesChatLocalList || page == GamesChatGlobalList
	deletion := page == GamesChatLocalDelete || page == GamesChatGlobalDelete
	required := []string{"action", "siteid", "classid", "page"}
	switch {
	case list && action == "gocheck":
		required = append(required, "id", "state", "tositeid")
	case list && action == "gocheckall":
		required = append(required, "state", "tositeid")
	case list && action == "godelall":
		required = append(required, "tositeid")
	case deletion && action == "godel":
		required = append(required, "id")
		if page == GamesChatGlobalDelete {
			required = append(required, "tositeid")
		}
	default:
		if action == "gocheck" || action == "gocheckall" || action == "godelall" || action == "godel" {
			return GamesChatAdminCommand{}, false, errors.New("games/chat action belongs to a different original page")
		}
		return GamesChatAdminCommand{}, false, nil
	}
	if err := gamesChatFields(q, required, nil); err != nil {
		return GamesChatAdminCommand{}, true, err
	}
	// Values (including empty/non-numeric state/id/site inputs) stay unchanged.
	// Actual permission and local/global row scope are checked by backend.
	return GamesChatAdminCommand{Page: page, SiteID: q.Get("siteid"), ClassID: q.Get("classid"), Action: action, ID: q.Get("id"), State: q.Get("state"), ToSiteID: q.Get("tositeid"), CurrentPage: q.Get("page"), IDPresent: len(q["id"]) == 1, StatePresent: len(q["state"]) == 1, ToSiteIDPresent: len(q["tositeid"]) == 1}, true, nil
}

func (f *GamesChatFrontend) handle(c *gin.Context, page GamesChatPage) {
	if f == nil || nativeServiceMissing(f.service) || page != GamesChatConversation && nativeServiceMissing(f.admin) {
		unavailable(c, errors.New("real games/chat page service is unavailable"))
		return
	}
	var result GamesChatResult
	var err error
	var speech *GamesChatPostCommand
	mutation := false
	if c.Request.Method == http.MethodPost {
		var q url.Values
		q, err = gamesChatPostFields(c, page == GamesChatGlobalList)
		if err == nil && page == GamesChatConversation {
			var command GamesChatPostCommand
			command, err = gamesChatPostCommand(q)
			if err == nil {
				speech = &command
				mutation = true
				result, err = f.service.PostGamesChat(c.Request.Context(), c.Request, command)
			}
		} else if err == nil && page == GamesChatGlobalList {
			err = gamesChatFields(q, []string{"action", "siteid", "sid", "tositeid", "ischeck", "gamecn", "key"}, []string{"g"})
			if err == nil && q.Get("action") != "class" {
				err = errors.New("games/chat global search action must be class")
			}
			if err == nil {
				result, err = f.admin.QueryGamesChatGlobal(c.Request.Context(), c.Request, GamesChatGlobalSearchCommand{SiteID: q.Get("siteid"), SID: q.Get("sid"), Action: q.Get("action"), ToSiteID: q.Get("tositeid"), IsCheck: q.Get("ischeck"), GameName: q.Get("gamecn"), Key: q.Get("key"), SubmitValue: q.Get("g"), SubmitPresent: len(q["g"]) == 1})
			}
		}
	} else {
		var q url.Values
		q, err = gamesChatRequestQuery(c.Request)
		if err == nil && page == GamesChatLocalList && q.Get("action") == "class" {
			// The original search form has exactly these five fields. Generated
			// linkTOP/linkURL may have a different read-only query; preserve it in
			// the loader instead of inventing missing CodeBehind pagination rules.
			if len(q) == 5 {
				err = gamesChatFields(q, []string{"action", "siteid", "sid", "gamecn", "key"}, nil)
				if err == nil {
					result, err = f.admin.QueryGamesChatLocal(c.Request.Context(), c.Request, GamesChatLocalSearchCommand{SiteID: q.Get("siteid"), SID: q.Get("sid"), Action: q.Get("action"), Key: q.Get("key"), GameName: q.Get("gamecn")})
				}
			} else {
				result, err = f.service.LoadGamesChatPage(c.Request.Context(), c.Request, page)
			}
		} else if err == nil {
			var command GamesChatAdminCommand
			command, mutation, err = gamesChatAdminCommand(page, q)
			if err == nil && mutation {
				result, err = f.admin.MutateGamesChatAdmin(c.Request.Context(), c.Request, command)
			} else if err == nil {
				if (page == GamesChatLocalDelete || page == GamesChatGlobalDelete) && q.Get("action") == "go" {
					err = gamesChatFields(q, []string{"action", "id", "siteid", "classid", "page"}, nil)
				}
				if err == nil {
					result, err = f.service.LoadGamesChatPage(c.Request.Context(), c.Request, page)
				}
			}
		}
	}
	if err != nil {
		unavailable(c, err)
		return
	}
	if page == GamesChatConversation {
		if !result.ActionResolutionConfirmed || result.EffectiveAction != "class" && result.EffectiveAction != "add" || speech != nil && result.EffectiveAction != "add" {
			unavailable(c, errors.New("games/chat actual filtered conversation action is unconfirmed"))
			return
		}
		mutation = result.EffectiveAction == "add"
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		validTarget := gamesChatResolvedLoginRedirectCheck(result.RedirectURL) == nil
		if speech != nil {
			validTarget = validTarget && gamesChatLoginRedirectCheck(result.RedirectURL, *speech) == nil
		}
		if page != GamesChatConversation || !mutation || !reflect.DeepEqual(result.View, GamesChatView{}) ||
			(result.Status != http.StatusFound && result.Status != http.StatusSeeOther) || !validTarget {
			unavailable(c, errors.New("games/chat redirect differs from the original guest add outcome"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if c.Request.Method == http.MethodPost && page == GamesChatGlobalList {
		if !result.ActionResolutionConfirmed {
			unavailable(c, errors.New("games/chat global self-POST original action resolution is unconfirmed"))
			return
		}
		switch result.EffectiveAction {
		case "class":
			mutation = false
		case "gocheck", "gocheckall", "godelall":
			mutation = true
		default:
			unavailable(c, errors.New("games/chat global self-POST effective action is not an original list action"))
			return
		}
	} else if page != GamesChatConversation && (result.ActionResolutionConfirmed || result.EffectiveAction != "") {
		unavailable(c, errors.New("games/chat action resolution evidence belongs only to global self-POST"))
		return
	}
	status := result.Status
	if result.View.Page != page || status != http.StatusOK && status != http.StatusBadRequest && status != http.StatusUnauthorized && status != http.StatusForbidden && status != http.StatusNotFound && status != http.StatusConflict && status != http.StatusTooManyRequests && status != http.StatusServiceUnavailable || result.View.MutationCommitted && (!mutation || status != http.StatusOK) || (page == GamesChatConversation || page == GamesChatLocalDelete || page == GamesChatGlobalDelete) && result.View.Info == "OK" && (!mutation || status != http.StatusOK) {
		unavailable(c, errors.New("games/chat result page/status/commit differs from actual dispatched outcome"))
		return
	}
	respondNativePage(c, status, result.SetCookies, func(w io.Writer) error { return RenderGamesChatPage(w, result.View) })
}

// GET action comes from the backend's existing filtered action resolution,
// not raw query self-attestation. Its redirect has no view to carry page data;
// validate the exact native login descriptor shape without inventing identity
// or overriding the resolved SID/site with unfiltered request fields.
func gamesChatResolvedLoginRedirectCheck(target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) != 3 || len(q["siteid"]) != 1 || len(q["sid"]) != 1 || len(q["backurl"]) != 1 || !gamesChatID(q.Get("siteid")) {
		return errors.New("games/chat login redirect context is incomplete")
	}
	return gamesChatURLCheck(target, LoginPath, q)
}

func gamesChatLoginRedirectCheck(target string, command GamesChatPostCommand) error {
	backurl, err := url.QueryUnescape(command.EncodedBackURL)
	if err != nil {
		return err
	}
	backurl = strings.ReplaceAll(backurl, "&amp;", "&")
	return gamesChatURLCheck(target, LoginPath, url.Values{"siteid": {command.SiteID}, "backurl": {backurl}, "sid": {command.SID}})
}
