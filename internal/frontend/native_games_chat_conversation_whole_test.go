package frontend

import (
	"bytes"
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ordinary source-only tests; NOTRUN. Reuse the predecessor's fixtures rather
// than creating another QA framework or an application service fallback.
func gamesChatConversationVersionFixture(version, userID string) GamesChatView {
	v := gamesChatFixture(GamesChatConversation)
	v.SourceVersion = version
	v.Conversation.Position, v.Conversation.Random, v.Conversation.UserID = "center", "29", userID
	if version == "1" {
		v.Conversation.EncodedBackURL = strings.Replace(v.Conversation.EncodedBackURL, "actoin", "action", 1)
	}
	gamesChatFixtureLinks(&v, true)
	return v
}

func gamesChatConversationWholeRow() GamesChatRow {
	pending := GamesChatControl{UnavailableReason: "actual-game-route-not-installed"}
	return GamesChatRow{ID: "19", GameID: "waBao", GameName: "raw-game", UserID: "9", Time: "11-19 08:09", Game: pending, User: pending}
}

func TestGamesChatConversationAllVersionsDoNotExpandAdminTEXT(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := gamesChatConversationVersionFixture(version, "0")
		body := gamesChatHTML(t, v)
		if !strings.Contains(body, "name=\"content\"") {
			t.Fatal("original speech control missing", version)
		}
		if version == "1" {
			for _, marker := range []string{"class=\"gc-source1\" align=\"center\"", "id=\"con29tent\"", "maxlength=\"300\"", "\u5237\u65b0", "\u767b\u5f55", "\u6682\u65e0\u56de\u590d\u8bb0\u5f55"} {
				if !strings.Contains(body, marker) {
					t.Fatal("Source1 original control/state missing", marker)
				}
			}
			if strings.Contains(body, "class=\"subtitle\"") || strings.Contains(body, "name=\"go\"") || strings.Contains(body, "name=\"g\"") || strings.Contains(body, "<anchor") || strings.Contains(body, "<postfield") {
				t.Fatal("Source1 projection acquired modern submit or executable WML")
			}
		} else if !strings.Contains(body, "class=\"subtitle\"") || strings.Contains(body, "maxlength=\"300\"") || strings.Contains(body, "con29tent") {
			t.Fatal("modern else branch was forced to Source1", version)
		}
	}
	for _, page := range []GamesChatPage{GamesChatLocalList, GamesChatGlobalList, GamesChatLocalDelete, GamesChatGlobalDelete} {
		v := gamesChatFixture(page)
		if err := ValidateGamesChatView(v); err != nil {
			t.Fatal("existing modern admin rejected", err)
		}
		v.SourceVersion = "1"
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("undelivered admin TEXT advertised")
		}
		v.SourceVersion = "2"
		v.ConvertedBody = gamesChatFragment("not-an-admin-body")
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("conversation whole mode expanded into admin")
		}
	}
}

func TestGamesChatSource1InfoRowsNullReturnsAndExactControls(t *testing.T) {
	v := gamesChatConversationVersionFixture("1", "0")
	v.Error, v.Pagination, v.GetVS = gamesChatFragment("original-start-error"), gamesChatFragment("original-pagination"), gamesChatFragment("original-GetVS")
	body := gamesChatHTML(t, v)
	gamesChatOrder(t, body, "original-start-error", "name=\"content\"", "\u5237\u65b0", "\u6682\u65e0\u56de\u590d\u8bb0\u5f55", "original-pagination", "\u8fd4\u56de\u6316\u5b9d\u6e38\u620f", "original-GetVS")
	form := gamesChatForm(t, body)
	gamesChatOrder(t, form, "name=\"action\"", "name=\"nid\"", "name=\"siteid\"", "name=\"lpage\"", "name=\"content\"", "name=\"classid\"", "name=\"sid\"", "name=\"backurl\"")
	refresh, _ := url.Parse(v.Links["refresh"].URL)
	if !reflect.DeepEqual(refresh.Query(), gamesChatQuery(v, "nid", "waBao", "lpage", "3", "rnd", "29", "sid", v.SID)) {
		t.Fatal("refresh context was rebuilt incorrectly")
	}
	login, _ := url.Parse(v.Links["login"].URL)
	if login.Query().Get("backurl") != "/games/chat/book_re.html?action=class&siteid=1000&classid=882&id=waBao" {
		t.Fatal("WML login backurl lost original action/id")
	}
	for code, marker := range map[string]string{"NULL": "\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a", "ERR_FORMAT": "$$(", "REPEAT": "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d", "WAITING": "original-wait-seconds"} {
		v.Info, v.WaitingSeconds = code, "original-wait-seconds"
		body = gamesChatHTML(t, v)
		if !strings.Contains(body, marker) || !strings.Contains(body, "name=\"content\"") || strings.Contains(body, "\u53d1\u8868\u6210\u529f") {
			t.Fatal("Source1 real INFO/form changed", code)
		}
	}
	v.Info = "unknown-source-info"
	if strings.Contains(gamesChatHTML(t, v), v.Info) {
		t.Fatal("unknown INFO acquired a banner")
	}
	v.Info, v.MutationCommitted = "OK", true
	gamesChatFixtureLinks(&v, true)
	body = gamesChatHTML(t, v)
	if !strings.Contains(body, "nid=waBao") || !strings.Contains(body, "id=waBao") || !strings.Contains(body, "name=\"content\"") {
		t.Fatal("success return and normal return conflated or form hidden after OK")
	}
	v.Info, v.MutationCommitted = "", false
	v.Conversation.ListNull = false
	row := gamesChatConversationWholeRow()
	row.Nickname, row.Content = gamesChatFragment("original-nick"), gamesChatFragment("original-content")
	v.Conversation.Rows = []GamesChatRow{row}
	gamesChatFixtureLinks(&v, true)
	body = gamesChatHTML(t, v)
	gamesChatOrder(t, body, "raw-game", "original-nick", "(11-19 08:09)\u8bf4\uff1a", "original-content", "original-pagination")
	if strings.Contains(body, "class=\"right\"") || strings.Contains(body, "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") {
		t.Fatal("Source1 row or nonnull-list state modernized")
	}
	v.Conversation.Rows = nil
	if strings.Contains(gamesChatHTML(t, v), "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") {
		t.Fatal("nonnull empty Source1 list became null")
	}
	v.Conversation.UserID = "9"
	gamesChatFixtureLinks(&v, true)
	if _, ok := v.Links["login"]; ok {
		t.Fatal("member source acquired guest-only login")
	}
}

func TestGamesChatTwoExactBackURLBranchesAndDoubleEncoding(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := gamesChatConversationVersionFixture(version, "0")
		fields := url.Values{"action": {"add"}, "nid": {"waBao"}, "siteid": {v.SiteID}, "classid": {v.ClassID}, "sid": {v.SID}, "content": {" exact text "}, "lpage": {"3"}, "backurl": {v.Conversation.EncodedBackURL}}
		transport := fields.Encode()
		if !strings.Contains(transport, "backurl=%252f") {
			t.Fatal("browser form's second encoding layer missing")
		}
		decoded, err := url.ParseQuery(transport)
		if err != nil {
			t.Fatal(err)
		}
		command, err := gamesChatPostCommand(decoded)
		if err != nil || command.EncodedBackURL != v.Conversation.EncodedBackURL || command.Content != " exact text " || command.SubmitPresent {
			t.Fatal("backurl/content/source submit presence normalized", version, err)
		}
		if err := gamesChatBackURLVersionCheck(command.EncodedBackURL, command.SiteID, command.ClassID, command.GameID, version); err != nil {
			t.Fatal(err)
		}
		wrong := "1"
		if version == "1" {
			wrong = "2"
		}
		if err := gamesChatBackURLVersionCheck(command.EncodedBackURL, command.SiteID, command.ClassID, command.GameID, wrong); err == nil {
			t.Fatal("actual backend source choice cannot distinguish descriptors")
		}
		fields.Set("backurl", strings.Replace(command.EncodedBackURL, "%26id%3d", "%26nid%3d", 1))
		if _, err := gamesChatPostCommand(fields); err == nil {
			t.Fatal("original id silently fixed to nid")
		}
	}
}

func TestGamesChatWholeSourceRawSlotsAndProjectedSource1Controls(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := gamesChatConversationVersionFixture(version, "0")
		v.Conversation.ListNull = false
		v.Conversation.GameName = "<b>raw-current-game</b>"
		row := gamesChatConversationWholeRow()
		row.GameName = "<em>raw-row-game</em>"
		v.Conversation.Rows = []GamesChatRow{row}
		rawContent := "[sid][ubb]<strong>raw-content</strong>" + strings.Repeat("x", 17000)
		source := GamesChatOriginalBodySource{Error: "<i>raw-original-ERROR</i>", GameName: v.Conversation.GameName, Rows: []GamesChatOriginalRowSource{{GameName: row.GameName, Nickname: "<b>raw-nickname</b>", Content: rawContent}}, Pagination: gamesChatFragment("typed-native-pagination")}
		if version == "1" {
			source.GetVS = gamesChatFragment("typed-original-GetVS")
		}
		before := gamesChatConversationVersionFixture(version, "0")
		before.Conversation.ListNull, before.Conversation.GameName = false, v.Conversation.GameName
		before.Conversation.Rows = append([]GamesChatRow(nil), v.Conversation.Rows...)
		var out bytes.Buffer
		if err := NativeGamesChatConversationSource(&out, v, source); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		for _, marker := range []string{source.Error, row.GameName, source.Rows[0].Nickname, rawContent, "\u8fd4\u56de" + source.GameName + "\u6e38\u620f", "typed-native-pagination"} {
			if !strings.Contains(body, marker) {
				t.Fatal("raw slot escaped, dropped or pre-translated", version, marker[:min(len(marker), 40)])
			}
		}
		if !reflect.DeepEqual(v, before) || strings.Contains(body, "<!doctype") || strings.Contains(body, "<anchor") || strings.Contains(body, "<go") || strings.Contains(body, "<postfield") || strings.Contains(body, ".aspx") {
			t.Fatal("builder mutated view or output chrome/legacy/WML")
		}
		if version == "1" && (!strings.Contains(body, "name=\"content\" maxlength=\"300\"") || strings.Contains(body, "name=\"go\"")) {
			t.Fatal("native Source1 POST mapping changed")
		}
		source.Rows[0].GameName = "different-dal-row"
		out.Reset()
		if err := NativeGamesChatConversationSource(&out, v, source); err == nil || out.Len() != 0 {
			t.Fatal("raw source metadata disagreement partly emitted")
		}
	}
}

func TestGamesChatCompleteBodyOneofAndSingleFinalBody(t *testing.T) {
	v := gamesChatConversationVersionFixture("3", "0")
	v.Conversation.ListNull = false
	v.Conversation.Rows = []GamesChatRow{gamesChatConversationWholeRow()}
	v.ConvertedBody = &HomepageContent{Template: "<div>{{index .Values \"whole\"}}</div>", Values: map[string]string{"whole": "already-projected [literal-brackets]"}}
	body := gamesChatHTML(t, v)
	if strings.Count(body, "already-projected [literal-brackets]") != 1 || strings.Contains(body, "raw-game") || strings.Contains(body, "name=\"content\"") {
		t.Fatal("whole output converted/rendered again beside old body")
	}
	for _, slot := range []string{"error", "pagination", "getvs", "nickname", "content"} {
		bad := v
		copy := *v.Conversation
		copy.Rows = append([]GamesChatRow(nil), v.Conversation.Rows...)
		bad.Conversation = &copy
		switch slot {
		case "error":
			bad.Error = gamesChatFragment("old-error")
		case "pagination":
			bad.Pagination = gamesChatFragment("old-page")
		case "getvs":
			bad.GetVS = gamesChatFragment("old-GetVS")
		case "nickname":
			bad.Conversation.Rows[0].Nickname = gamesChatFragment("old-nick")
		case "content":
			bad.Conversation.Rows[0].Content = gamesChatFragment("old-content")
		}
		var out bytes.Buffer
		if err := RenderGamesChatPage(&out, bad); err == nil || out.Len() != 0 {
			t.Fatal("whole/fragment oneof failed", slot)
		}
	}
	v.ConvertedBody = nil
	var out bytes.Buffer
	if err := RenderGamesChatPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("unprojected raw row became a response")
	}
	v.ConvertedBody = gamesChatFragment("already-projected")
	source := GamesChatOriginalBodySource{GameName: v.Conversation.GameName}
	if err := NativeGamesChatConversationSource(&out, v, source); err == nil || out.Len() != 0 {
		t.Fatal("whole body was fed back into original conversion input")
	}
}

type gamesChatConversationOnlyFixture struct {
	Result  GamesChatResult
	Request *http.Request
	Post    GamesChatPostCommand
	Calls   int
}

func (s *gamesChatConversationOnlyFixture) LoadGamesChatPage(_ context.Context, r *http.Request, page GamesChatPage) (GamesChatResult, error) {
	s.Request, s.Calls = r, s.Calls+1
	return s.Result, nil
}

func (s *gamesChatConversationOnlyFixture) PostGamesChat(_ context.Context, r *http.Request, command GamesChatPostCommand) (GamesChatResult, error) {
	s.Request, s.Post, s.Calls = r, command, s.Calls+1
	return s.Result, nil
}

func gamesChatConversationOnlyEngine(t *testing.T, s GamesChatConversationService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	f, err := NewGamesChatConversationFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	if err := f.RegisterNativeConversationRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGamesChatConversationSubsetAndBatchPreflight(t *testing.T) {
	var missing *gamesChatConversationOnlyFixture
	if _, err := NewGamesChatConversationFrontend(missing); err == nil {
		t.Fatal("typed nil conversation owner accepted")
	}
	s := &gamesChatConversationOnlyFixture{Result: GamesChatResult{View: gamesChatConversationVersionFixture("3", "0"), Status: http.StatusOK, ActionResolutionConfirmed: true, EffectiveAction: "class"}}
	f, err := NewGamesChatConversationFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	r := gamesChatConversationOnlyEngine(t, s)
	if len(r.Routes()) != 2 {
		t.Fatal("subset required fake admin owners or added shared assets")
	}
	before := r.Routes()
	if err := f.RegisterNativeConversationRoutes(r); err == nil || len(r.Routes()) != len(before) {
		t.Fatal("duplicate subset changed the engine")
	}
	empty := gin.New()
	if err := f.RegisterNativeRoutes(empty); err == nil || len(empty.Routes()) != 0 {
		t.Fatal("conversation-only service falsely registered admins")
	}
	late := gin.New()
	late.POST(gamesChatPath(GamesChatConversation), func(*gin.Context) {})
	if err := f.RegisterNativeConversationRoutes(late); err == nil || len(late.Routes()) != 1 {
		t.Fatal("late POST duplicate left a partial GET")
	}
	request := httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation)+"?nid=waBao&siteid=1000&classid=882", nil)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Request != request || s.Calls != 1 {
		t.Fatal("same original request did not reach existing Load method")
	}
}

func TestGamesChatGuestAddRedirectOnlyAndSameRequest(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		v := gamesChatConversationVersionFixture(version, "0")
		fields := url.Values{"action": {"add"}, "nid": {"waBao"}, "siteid": {v.SiteID}, "classid": {v.ClassID}, "sid": {v.SID}, "content": {" exact original text "}, "lpage": {"3"}, "backurl": {v.Conversation.EncodedBackURL}}
		backurl, _ := url.QueryUnescape(v.Conversation.EncodedBackURL)
		target := LoginPath + "?" + url.Values{"siteid": {v.SiteID}, "sid": {v.SID}, "backurl": {backurl}}.Encode()
		s := &gamesChatConversationOnlyFixture{Result: GamesChatResult{Status: http.StatusFound, RedirectURL: target, SetCookies: []string{"fixture=1; Path=/; HttpOnly"}, ActionResolutionConfirmed: true, EffectiveAction: "add"}}
		r := gamesChatConversationOnlyEngine(t, s)
		request := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader(fields.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		out := httptest.NewRecorder()
		r.ServeHTTP(out, request)
		if out.Code != http.StatusFound || out.Header().Get("Location") != target || out.Body.Len() != 0 || len(out.Header().Values("Set-Cookie")) != 1 || s.Request != request || s.Calls != 1 || s.Post.Content != fields.Get("content") || s.Post.EncodedBackURL != v.Conversation.EncodedBackURL {
			t.Fatal("guest add redirect mutated request, rendered view or implied commit", version)
		}
		for _, change := range []string{"view", "status", "cookie", "legacy", "scope", "empty", "resolution"} {
			bad := s.Result
			switch change {
			case "view":
				bad.View = v
			case "status":
				bad.Status = http.StatusTemporaryRedirect
			case "cookie":
				bad.SetCookies = []string{"fixture=1\r\nLocation: /"}
			case "legacy":
				bad.RedirectURL = "/waplogin.aspx?siteid=1000"
			case "scope":
				bad.RedirectURL = strings.Replace(target, "siteid=1000", "siteid=2000", 1)
			case "empty":
				bad.RedirectURL = ""
			case "resolution":
				bad.ActionResolutionConfirmed = false
			}
			x := &gamesChatConversationOnlyFixture{Result: bad}
			engine := gamesChatConversationOnlyEngine(t, x)
			q := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader(fields.Encode()))
			q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, q)
			if w.Code < 400 || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("rejected redirect partly emitted headers", change)
			}
		}
		get := httptest.NewRecorder()
		s.Result.EffectiveAction = "class"
		r.ServeHTTP(get, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation), nil))
		if get.Code < 400 || get.Header().Get("Location") != "" {
			t.Fatal("read handler redirected as if add was dispatched")
		}
	}
}

func TestGamesChatPostRawBodySurvivesOriginalMemberReread(t *testing.T) {
	raw := "action=add&nid=waBao&siteid=1000&classid=882&sid=&content=%20raw%2f%2F%26+text%20&g=submit"
	s := &gamesChatConversationOnlyFixture{Result: GamesChatResult{View: gamesChatConversationVersionFixture("3", "0"), Status: http.StatusOK, ActionResolutionConfirmed: true, EffectiveAction: "add"}}
	r := gamesChatConversationOnlyEngine(t, s)
	request := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader(raw))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out := httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Request != request || request.GetBody == nil || s.Post.Content != " raw//& text " {
		t.Fatal("original member raw-body prerequisite or exact content lost")
	}
	for _, reader := range []func() (io.ReadCloser, error){request.GetBody, func() (io.ReadCloser, error) { return request.Body, nil }} {
		body, err := reader()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(body)
		body.Close()
		if err != nil || string(data) != raw {
			t.Fatal("raw percent case/order or full body changed", err)
		}
	}
	if request.URL.RawQuery != "" || request.PostForm.Get("content") != s.Post.Content {
		t.Fatal("query and original PostForm changed during replay")
	}
	before := s.Calls
	large := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader(strings.Repeat("x", (64<<10)+1)))
	large.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, large)
	if w.Code < 400 || s.Calls != before || len(w.Header().Values("Set-Cookie")) != 0 {
		t.Fatal("64KiB transport limit bypassed")
	}
}

func TestGamesChatActualGETAddUsesExistingActionResolution(t *testing.T) {
	v := gamesChatConversationVersionFixture("3", "0")
	v.Info, v.MutationCommitted = "OK", true
	gamesChatFixtureLinks(&v, true)
	s := &gamesChatConversationOnlyFixture{Result: GamesChatResult{View: v, Status: http.StatusOK, ActionResolutionConfirmed: true, EffectiveAction: "add"}}
	r := gamesChatConversationOnlyEngine(t, s)
	request := httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation)+"?action=class&siteid=1000&nid=waBao", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, request)
	if w.Code != http.StatusOK || s.Request != request || !strings.Contains(w.Body.String(), "\u53d1\u8868\u6210\u529f") {
		t.Fatal("frontend overrode the backend's actual filtered add branch")
	}
	s.Result.EffectiveAction = "class"
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation)+"?action=add", nil))
	if w.Code < 400 {
		t.Fatal("raw GET action self-attested a committed add")
	}
	s.Result = GamesChatResult{Status: http.StatusSeeOther, RedirectURL: LoginPath + "?siteid=1000&backurl=&sid=resolved-original-SID", ActionResolutionConfirmed: true, EffectiveAction: "add"}
	w = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation)+"?action=add&siteid=1000&nid=waBao", nil)
	r.ServeHTTP(w, request)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != s.Result.RedirectURL || w.Body.Len() != 0 || s.Request != request {
		t.Fatal("original GET guest add redirect was blocked or given a fake view")
	}
	s.Result.ActionResolutionConfirmed = false
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation)+"?action=add", nil))
	if w.Code < 400 || w.Header().Get("Location") != "" {
		t.Fatal("GET add redirect accepted unconfirmed original action")
	}
}

func TestGamesChatSource1PendingControlsAndFailedSourceEmitNothing(t *testing.T) {
	v := gamesChatConversationVersionFixture("1", "0")
	gamesChatFixtureLinks(&v, false)
	body := gamesChatHTML(t, v)
	if !strings.Contains(body, "<fieldset disabled>") || !strings.Contains(body, "maxlength=\"300\"") || strings.Contains(body, "action=\"/games/chat/book_re.html\"") {
		t.Fatal("pending original form activated or hidden")
	}
	for _, key := range []string{"refresh", "login", "parent", "center"} {
		if !strings.Contains(body, html.EscapeString(v.Links[key].UnavailableReason)) {
			t.Fatal("pending source control disappeared", key)
		}
	}
	v.Conversation.Random = ""
	var out bytes.Buffer
	if err := RenderGamesChatPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("missing actual random source token invented")
	}
	v.Conversation.Random = "29"
	v.Conversation.Rows = []GamesChatRow{gamesChatConversationWholeRow()}
	v.Conversation.ListNull = false
	source := GamesChatOriginalBodySource{GameName: v.Conversation.GameName, Rows: []GamesChatOriginalRowSource{{GameName: "raw-game", Nickname: "raw-nick", Content: "raw-content"}}, Pagination: &HomepageContent{Template: "{{index .Values \"missing\"}}", Values: map[string]string{}}}
	if err := NativeGamesChatConversationSource(&out, v, source); err == nil || out.Len() != 0 {
		t.Fatal("failed typed pagination produced partial original body")
	}
}

func TestGamesChatActualEmptyNIDNeverFallsBackToIDOrWaBao(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := gamesChatConversationVersionFixture(version, "0")
		v.Conversation.GameID, v.Conversation.GameName = "", "\u5f53\u524d"
		v.Conversation.EncodedBackURL = strings.Replace(v.Conversation.EncodedBackURL, "%26id%3dwaBao", "%26id%3d", 1)
		gamesChatFixtureLinks(&v, false)
		body := gamesChatHTML(t, v)
		if !strings.Contains(body, "name=\"nid\" value=\"\"") || !strings.Contains(body, "\u8fd4\u56de\u5f53\u524d\u6e38\u620f") || strings.Contains(body, "/games//") || strings.Contains(body, "waBao") {
			t.Fatal("empty original nid was replaced by another id/game or active empty target", version)
		}
		v.Links["parent"] = GamesChatControl{URL: "/games//index.html?siteid=1000&classid=882&id=&lpage=3", Bound: true}
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("empty-nid nonexistent game target activated")
		}
		v.Info, v.MutationCommitted = "OK", true
		gamesChatFixtureLinks(&v, false)
		if err := ValidateGamesChatView(v); err != nil {
			t.Fatal("actual committed empty-nid result was replaced with fake game", err)
		}
		if v.Links["success-return"].Bound {
			t.Fatal("empty-nid success return invented a target")
		}
	}
}
