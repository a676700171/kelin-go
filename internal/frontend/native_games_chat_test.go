package frontend

import (
	"bytes"
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ordinary authored tests: NOTRUN. These fixtures are not application services.
func gamesChatFixture(page GamesChatPage) GamesChatView {
	pending := GamesChatControl{UnavailableReason: "actual-unimplemented-dependency"}
	v := GamesChatView{PageContext: PageContext{SiteID: "1000", ClassID: "882", SID: "guest-with-original-sid", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountGuest, LoginURL: LoginPath + "?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}},
		Page: page, SourceVersion: "2", Title: "actual-source-title", AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true, PermissionConfirmed: true}
	switch page {
	case GamesChatConversation:
		v.Conversation = &GamesChatConversationData{GameID: "waBao", GameName: "\u6316\u5b9d", LPage: "3", Form: pending, ListNull: true,
			EncodedBackURL: "%2fgames%2fchat%2fbook_re.html%3factoin%3dclass%26siteid%3d1000%26classid%3d882%26id%3dwaBao"}
	case GamesChatLocalList, GamesChatGlobalList:
		v.List = &GamesChatListData{ClassName: gamesChatFragment("actual-classname"), Key: "actual-key<&>", GameName: "actual-game-filter", CurrentPage: "3", Form: pending, ListNull: true}
		if page == GamesChatGlobalList {
			v.List.ToSiteID, v.List.IsCheck = "0", "1"
		}
	case GamesChatLocalDelete, GamesChatGlobalDelete:
		v.Deletion = &GamesChatDeleteData{ID: "19", CurrentPage: "3"}
		if page == GamesChatGlobalDelete {
			v.Deletion.ToSiteID = "actual-backend-resolved-scope"
		}
	}
	gamesChatFixtureLinks(&v, false)
	return v
}

func gamesChatFragment(value string) *HomepageContent {
	return &HomepageContent{Template: "<span>{{index .Values \"actual\"}}</span>", Values: map[string]string{"actual": value}}
}

func gamesChatFixtureLinks(v *GamesChatView, bound bool) {
	v.Links = make(map[string]GamesChatControl)
	for key, spec := range gamesChatLinkSpecs(*v) {
		c := GamesChatControl{UnavailableReason: "actual-unimplemented-dependency"}
		if bound {
			c = GamesChatControl{URL: spec.Path, Bound: true}
			if len(spec.Query) != 0 {
				c.URL += "?" + spec.Query.Encode()
			}
		}
		v.Links[key] = c
	}
}

func gamesChatHTML(t *testing.T, v GamesChatView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderGamesChatPage(&body, v); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func gamesChatForm(t *testing.T, body string) string {
	t.Helper()
	begin := strings.Index(body, "<form ")
	end := strings.Index(body, "</form>")
	if begin < 0 || end < begin {
		t.Fatal("original form missing")
	}
	return body[begin : end+len("</form>")]
}

func gamesChatOrder(t *testing.T, body string, markers ...string) {
	t.Helper()
	last := -1
	for _, marker := range markers {
		at := strings.Index(body, marker)
		if at <= last {
			t.Fatalf("original order changed at %s", marker)
		}
		last = at
	}
}

func TestGamesChatFiveOriginalHTMLPages(t *testing.T) {
	for _, page := range gamesChatPages {
		t.Run(string(page), func(t *testing.T) {
			body := gamesChatHTML(t, gamesChatFixture(page))
			for _, marker := range []string{"data-games-chat-page=\"" + string(page) + "\"", "data-native-slot=\"header\"", "data-native-slot=\"footer\""} {
				if !strings.Contains(body, marker) {
					t.Fatal("original page/common chrome missing")
				}
			}
			if strings.Contains(strings.ToLower(body), ".aspx") || strings.Contains(body, "maxlength=\"300\"") || strings.Contains(body, "\u5ba1\u6838\u540e\u663e\u793a") || strings.Contains(body, "\u8bc4\u8bba\u5ba1\u6838") {
				t.Fatal("legacy target, WML-only or commented controls restored")
			}
		})
	}
	var empty bytes.Buffer
	v := gamesChatFixture(GamesChatConversation)
	v.List = gamesChatFixture(GamesChatLocalList).List
	if err := RenderGamesChatPage(&empty, v); err == nil || empty.Len() != 0 {
		t.Fatal("mixed source payload accepted or partly rendered")
	}
}

func TestGamesChatConversationFieldsTyposAndOriginalInfo(t *testing.T) {
	v := gamesChatFixture(GamesChatConversation)
	v.Error = gamesChatFragment("actual-original-error")
	body := gamesChatHTML(t, v)
	form := gamesChatForm(t, body)
	gamesChatOrder(t, form, "name=\"content\"", "name=\"action\"", "name=\"nid\"", "name=\"siteid\"", "name=\"lpage\"", "name=\"classid\"", "name=\"sid\"", "name=\"backurl\"", "name=\"go\"")
	if !strings.Contains(form, v.Conversation.EncodedBackURL) || strings.Contains(form, "action%3dclass") || !strings.Contains(form, "<fieldset disabled>") || strings.Contains(form, "action=\"/games/chat/book_re.html\"") {
		t.Fatal("pre-encoded actoin rewritten or pending speech falsely activated")
	}
	gamesChatOrder(t, body, "actual-original-error", "\u67e5\u770b\u56de\u590d", "name=\"content\"", "\u6682\u65e0\u804a\u5929\u8bb0\u5f55", "\u8fd4\u56de\u6316\u5b9d\u6e38\u620f")
	for code, marker := range map[string]string{"NULL": "\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a", "ERR_FORMAT": "\u53d6\u5230\u975e\u6cd5\u503c", "REPEAT": "\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9", "WAITING": "actual-wait"} {
		v.Info, v.WaitingSeconds = code, "actual-wait"
		body = gamesChatHTML(t, v)
		if !strings.Contains(body, marker) || !strings.Contains(body, "name=\"content\"") || strings.Contains(body, "\u53d1\u8868\u6210\u529f") {
			t.Fatal("real INFO branch swallowed or success fabricated")
		}
	}
	v.Info = "unknown-original-info"
	if strings.Contains(gamesChatHTML(t, v), "unknown-original-info") {
		t.Fatal("Book_Re source has no unknown INFO banner")
	}
	v.Info = "OK"
	gamesChatFixtureLinks(&v, true)
	var out bytes.Buffer
	if err := RenderGamesChatPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("uncommitted speech became original success")
	}
	v.MutationCommitted = true
	body = gamesChatHTML(t, v)
	if !strings.Contains(body, "class=\"urlbtn\"") || !strings.Contains(body, "\u53d1\u8868\u6210\u529f") || !strings.Contains(body, "name=\"content\"") {
		t.Fatal("source OK/form position altered")
	}
	v.Conversation.EncodedBackURL = strings.ReplaceAll(v.Conversation.EncodedBackURL, "actoin", "action")
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("source actoin silently corrected")
	}
	v.Conversation.EncodedBackURL = "/games/chat/book_re.html?actoin=class&siteid=1000&classid=882&id=waBao"
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("source already encoded hidden backurl became raw URL")
	}
}

func TestGamesChatLocalGETGlobalSelfPOSTAndSelectDefect(t *testing.T) {
	local := gamesChatFixture(GamesChatLocalList)
	global := gamesChatFixture(GamesChatGlobalList)
	local.List.Form = GamesChatControl{URL: gamesChatPath(local.Page), Bound: true}
	global.List.Form = GamesChatControl{URL: gamesChatPath(global.Page), Bound: true}
	lf := gamesChatForm(t, gamesChatHTML(t, local))
	gf := gamesChatForm(t, gamesChatHTML(t, global))
	gamesChatOrder(t, lf, "name=\"key\"", "name=\"gamecn\"", "type=\"submit\" value=\"\u641c\u7d22\"", "name=\"action\"", "name=\"siteid\"", "name=\"sid\"", "(ID\u4e3a0\u65f6\u6240\u6709)")
	gamesChatOrder(t, gf, "name=\"tositeid\"", "name=\"ischeck\"", "value=\"\">\u6240\u6709", "value=\"1\">\u672a\u5ba1\u6838", "value=\"0\">\u5df2\u5ba1\u6838", "name=\"gamecn\"", "name=\"key\"", "name=\"action\"", "name=\"siteid\"", "name=\"sid\"", "name=\"g\"")
	if !strings.Contains(lf, "id=\"form1\" action=\"/games/chat/admin_userlistWAP.html\" method=\"get\"") || !strings.Contains(gf, "name=\"f\" aciont=\"/games/chat/admin_userlistWAP00.html\" method=\"post\"") || strings.Contains(gf, " action=") || strings.Contains(gf, "selected") {
		t.Fatal("original methods/aciont/select value defect changed")
	}
	for _, f := range []string{lf, gf} {
		if strings.Contains(f, "name=\"classid\"") {
			t.Fatal("original search gained classid hidden")
		}
	}
	if strings.Contains(lf, "name=\"tositeid\"") || strings.Contains(lf, "name=\"ischeck\"") || strings.Contains(lf, "name=\"g\"") {
		t.Fatal("global controls leaked into local source form")
	}
	global.Lang = "en"
	if !strings.Contains(gamesChatForm(t, gamesChatHTML(t, global)), "name=\"g\" value=\"Search\"") {
		t.Fatal("original search language branch missing")
	}
}

func TestGamesChatAdminRowsNullPagingGetVSAndErrorSlots(t *testing.T) {
	pending := GamesChatControl{UnavailableReason: "actual-unimplemented-dependency"}
	for _, page := range []GamesChatPage{GamesChatLocalList, GamesChatGlobalList} {
		v := gamesChatFixture(page)
		v.List.ListNull = false
		v.List.Rows = []GamesChatAdminRow{{ID: "19", SiteID: "6000", UserID: "9", GameName: "actual-row-game", Ordinal: "backend-ordinal-41", Time: "backend-culture-time", IsCheck: "1", Review: pending, Delete: pending, Nickname: gamesChatFragment("actual-nick<&>"), Content: gamesChatFragment("actual-row-content")}, {ID: "20", SiteID: "7000", UserID: "9", GameName: "row-game-two", Ordinal: "backend-ordinal-45", Time: "backend-time-two", IsCheck: "original-other-state", Review: pending, Delete: pending, Nickname: gamesChatFragment("nick-two"), Content: gamesChatFragment("content-two")}}
		toSiteID, deletePage := v.SiteID, GamesChatLocalDelete
		if page == GamesChatGlobalList {
			toSiteID, deletePage = v.List.ToSiteID, GamesChatGlobalDelete
		}
		for i := range v.List.Rows {
			row := &v.List.Rows[i]
			state := "1"
			if row.IsCheck == "1" {
				state = "0"
			}
			row.Review = GamesChatControl{URL: gamesChatPath(page) + "?" + gamesChatQuery(v, "action", "gocheck", "id", row.ID, "state", state, "tositeid", toSiteID, "page", v.List.CurrentPage).Encode(), Bound: true}
			row.Delete = GamesChatControl{URL: gamesChatPath(deletePage) + "?" + gamesChatQuery(v, "action", "go", "id", row.ID, "page", v.List.CurrentPage).Encode(), Bound: true}
			u, _ := url.Parse(row.Delete.URL)
			if len(u.Query()["tositeid"]) != 0 || len(u.Query()["sid"]) != 0 {
				t.Fatal("original row-delete gained scope or SID")
			}
		}
		v.LinkTop = gamesChatFragment("actual-linkTOP")
		v.Pagination = gamesChatFragment("actual-linkURL")
		v.Error = gamesChatFragment("actual-final-ERROR")
		if page == GamesChatGlobalList {
			v.GetVS = gamesChatFragment("actual-GetVS")
		}
		body := gamesChatHTML(t, v)
		gamesChatOrder(t, body, "actual-classname", "name=\"key\"", "\u5ba1\u6838\u6240\u6709", "actual-linkTOP", "backend-ordinal-41", "actual-row-content", "backend-ordinal-45", "actual-linkURL", "\u8fd4\u56de\u6e38\u620f\u7ba1\u7406", "\u8fd4\u56de\u9996\u9875")
		if page == GamesChatGlobalList {
			gamesChatOrder(t, body, "\u8fd4\u56de\u9996\u9875", "actual-GetVS", "actual-final-ERROR", "data-native-slot=\"footer\"")
		}
		if !strings.Contains(body, "class=\"line1\">backend-ordinal-41.\u00d7[") || !strings.Contains(body, "class=\"line2\">backend-ordinal-45.\u221a[") || !strings.Contains(body, "actual-nick&lt;&amp;&gt;") || strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal("backend ordinal/time/null/markup or source review display changed")
		}
		if page == GamesChatGlobalList && !strings.Contains(body, "[6000/actual-row-game]") || page == GamesChatLocalList && strings.Contains(body, "[6000/") {
			t.Fatal("source row site display differs from local/global page")
		}
		gamesChatOrder(t, body, "backend-culture-time", "actual-final-ERROR", "data-native-slot=\"footer\"")
		v.List.Rows[0].Delete.URL += "&tositeid=6000"
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("row-delete substituted record SiteID for source omitted tositeid")
		}
		v.List.Rows = nil
		if strings.Contains(gamesChatHTML(t, v), "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal("nonnull empty list treated as source null")
		}
		v.List.ListNull = true
		if !strings.Contains(gamesChatHTML(t, v), "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal("source null tip disappeared")
		}
	}
	v := gamesChatFixture(GamesChatLocalList)
	v.GetVS = gamesChatFragment("absent-slot")
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("GetVS added to a source page without it")
	}
}

func TestGamesChatConversationRowsAndExactProfileQuery(t *testing.T) {
	v := gamesChatFixture(GamesChatConversation)
	v.Conversation.ListNull = false
	row := GamesChatRow{ID: "19", UserID: "9", GameID: "waBao", GameName: "actual-game", Time: "11-19 08:09", Game: GamesChatControl{URL: "/games/waBao/index.html?siteid=1000&classid=882", Bound: true}, User: GamesChatControl{URL: "/bbs/userinfo.html?siteid=1000&touserid=9&id=19&backurl=", Bound: true}, Nickname: gamesChatFragment("actual-nickname"), Content: gamesChatFragment("actual-content")}
	v.Conversation.Rows = []GamesChatRow{row}
	v.Pagination = gamesChatFragment("actual-public-pages")
	body := gamesChatHTML(t, v)
	gamesChatOrder(t, body, "actual-game</a>]", "actual-nickname", "class=\"right\">11-19 08:09", "actual-content", "actual-public-pages", "\u8fd4\u56de\u6316\u5b9d\u6e38\u620f")
	if strings.Contains(body, "\u6682\u65e0\u804a\u5929\u8bb0\u5f55") || strings.Contains(body, "actual-content</span><br/>") {
		t.Fatal("source null/row line break changed")
	}
	v.Conversation.Rows[0].User.URL += "&classid=882"
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("Book_Re profile gained classid")
	}
	v.Conversation.Rows = nil
	if strings.Contains(gamesChatHTML(t, v), "\u6682\u65e0\u804a\u5929\u8bb0\u5f55") {
		t.Fatal("nonnull empty public list treated as null")
	}
}

func TestGamesChatExactScopeLinksAndDeleteConfirmation(t *testing.T) {
	for _, page := range []GamesChatPage{GamesChatLocalList, GamesChatGlobalList} {
		v := gamesChatFixture(page)
		gamesChatFixtureLinks(&v, true)
		q, _ := url.Parse(v.Links["check-all"].URL)
		want := v.SiteID
		if page == GamesChatGlobalList {
			want = v.List.ToSiteID
		}
		if q.Query().Get("tositeid") != want || len(q.Query()["sid"]) != 0 {
			t.Fatal("bulk scope or original no-SID role changed")
		}
		v.Links["clear"] = GamesChatControl{URL: v.Links["clear"].URL + "&tositeid=" + want, Bound: true}
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("duplicate scope query accepted")
		}
	}
	for _, page := range []GamesChatPage{GamesChatLocalDelete, GamesChatGlobalDelete} {
		v := gamesChatFixture(page)
		gamesChatFixtureLinks(&v, true)
		if page == GamesChatLocalDelete {
			v.GetVS = gamesChatFragment("local-delete-GetVS")
		}
		body := gamesChatHTML(t, v)
		if !strings.Contains(body, "action=godel") || !strings.Contains(body, "\u786e\u5b9a\u8981\u5220\u9664") {
			t.Fatal("original confirmation missing")
		}
		if page == GamesChatGlobalDelete && !strings.Contains(body, "tositeid=actual-backend-resolved-scope") || page == GamesChatLocalDelete && strings.Contains(body, "tositeid=") {
			t.Fatal("resolved global deletion scope lost or local scope invented")
		}
		if page == GamesChatLocalDelete {
			gamesChatOrder(t, body, "\u8fd4\u56de\u5217\u8868", "local-delete-GetVS", "data-native-slot=\"footer\"")
		}
		v.Info = "OK"
		gamesChatFixtureLinks(&v, true)
		var out bytes.Buffer
		if err := RenderGamesChatPage(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("uncommitted deletion became success")
		}
		v.MutationCommitted = true
		if !strings.Contains(gamesChatHTML(t, v), "\u5220\u9664\u6210\u529f") {
			t.Fatal("real deletion success disappeared")
		}
		v.MutationCommitted = false
		v.Info = "actual-permission-denied<&>"
		gamesChatFixtureLinks(&v, true)
		if !strings.Contains(gamesChatHTML(t, v), "actual-permission-denied&lt;&amp;&gt;") {
			t.Fatal("original non-OK INFO swallowed")
		}
		v.Error = gamesChatFragment("not-an-original-slot")
		if err := ValidateGamesChatView(v); err == nil {
			t.Fatal("delete invented ERROR instead of actual INFO")
		}
	}
}

func TestGamesChatDetailedAndInlinePostCommandsPreserveValues(t *testing.T) {
	detailed := url.Values{"action": {"add"}, "nid": {"waBao"}, "siteid": {"1000"}, "classid": {"882"}, "sid": {""}, "content": {" \r\n$$(<&> "}, "lpage": {" -3 "}, "backurl": {gamesChatFixture(GamesChatConversation).Conversation.EncodedBackURL}, "go": {"\u63d0\u4ea4"}}
	command, err := gamesChatPostCommand(detailed)
	if err != nil || !command.Detailed || !command.SubmitPresent || command.SubmitName != "go" || command.Content != detailed.Get("content") || command.LPage != " -3 " || command.SID != "" || command.EncodedBackURL != detailed.Get("backurl") {
		t.Fatal("detailed original fields normalized or dropped")
	}
	inline := url.Values{"action": {"add"}, "nid": {"waBao"}, "siteid": {"1000"}, "classid": {"882"}, "sid": {"original-sid"}, "content": {""}, "g": {"\u53d1\u8a00"}}
	command, err = gamesChatPostCommand(inline)
	if err != nil || command.Detailed || command.EncodedBackURL != "" || command.LPage != "" || command.Content != "" || command.SubmitName != "g" || command.SubmitValue != inline.Get("g") {
		t.Fatal("sealed waBao inline shape acquired detailed fields or blank speech was guessed")
	}
	delete(inline, "g")
	command, err = gamesChatPostCommand(inline)
	if err != nil || command.SubmitPresent {
		t.Fatal("optional successful submit control presence fabricated")
	}
	inline.Set("lpage", "")
	if _, err := gamesChatPostCommand(inline); err == nil {
		t.Fatal("half detailed backurl/lpage pair accepted")
	}
}

type gamesChatServiceFixture struct {
	Result  GamesChatResult
	Err     error
	Calls   int
	Kind    string
	Post    GamesChatPostCommand
	Local   GamesChatLocalSearchCommand
	Global  GamesChatGlobalSearchCommand
	Admin   GamesChatAdminCommand
	Request *http.Request
}

func (s *gamesChatServiceFixture) record(kind string, r *http.Request) (GamesChatResult, error) {
	s.Calls++
	s.Kind, s.Request = kind, r
	return s.Result, s.Err
}
func (s *gamesChatServiceFixture) LoadGamesChatPage(_ context.Context, r *http.Request, _ GamesChatPage) (GamesChatResult, error) {
	return s.record("load", r)
}
func (s *gamesChatServiceFixture) PostGamesChat(_ context.Context, r *http.Request, command GamesChatPostCommand) (GamesChatResult, error) {
	s.Post = command
	return s.record("post", r)
}
func (s *gamesChatServiceFixture) QueryGamesChatLocal(_ context.Context, r *http.Request, command GamesChatLocalSearchCommand) (GamesChatResult, error) {
	s.Local = command
	return s.record("local-search", r)
}
func (s *gamesChatServiceFixture) QueryGamesChatGlobal(_ context.Context, r *http.Request, command GamesChatGlobalSearchCommand) (GamesChatResult, error) {
	s.Global = command
	return s.record("global-search", r)
}
func (s *gamesChatServiceFixture) MutateGamesChatAdmin(_ context.Context, r *http.Request, command GamesChatAdminCommand) (GamesChatResult, error) {
	s.Admin = command
	return s.record("admin", r)
}

func gamesChatEngine(t *testing.T, s GamesChatPageService) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	f, err := NewGamesChatFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGamesChatSelfPOSTKeepsQueryAndBodySeparate(t *testing.T) {
	s := &gamesChatServiceFixture{Result: GamesChatResult{View: gamesChatFixture(GamesChatGlobalList), Status: http.StatusOK, ActionResolutionConfirmed: true, EffectiveAction: "class"}}
	r := gamesChatEngine(t, s)
	body := url.Values{"action": {"class"}, "siteid": {"1000"}, "sid": {"actual-body-sid"}, "tositeid": {""}, "ischeck": {""}, "gamecn": {"game"}, "key": {"body-key"}, "g": {"Search"}}
	request := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatGlobalList)+"?action=gocheckall&siteid=query-site&classid=882&tositeid=query-scope&page=3&state=1", strings.NewReader(body.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	out := httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "global-search" || s.Calls != 1 || s.Global.SiteID != "1000" || s.Global.ToSiteID != "" || s.Request.URL.Query().Get("action") != "gocheckall" || s.Request.PostForm.Get("action") != "class" {
		t.Fatal("aciont current query/body precedence was guessed or query became mutation")
	}
	// A different proven backend precedence may retain the query action. The
	// frontend does not select it; backend resolution and real commit are required.
	s.Result.EffectiveAction = "gocheckall"
	s.Result.View.MutationCommitted = true
	request = httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatGlobalList)+"?action=gocheckall&siteid=query-site&classid=882&tositeid=query-scope&page=3&state=1", strings.NewReader(body.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "global-search" {
		t.Fatal("backend-confirmed original merge was replaced by frontend body precedence")
	}
	s.Result.ActionResolutionConfirmed = false
	request = httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatGlobalList), strings.NewReader(body.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusServiceUnavailable {
		t.Fatal("missing original action-resolution prerequisite hidden")
	}
	s.Result.ActionResolutionConfirmed, s.Result.EffectiveAction = true, "add"
	s.Result.View = gamesChatFixture(GamesChatConversation)
	inline := url.Values{"action": {"add"}, "siteid": {"1000"}, "classid": {"882"}, "sid": {""}, "nid": {"waBao"}, "content": {""}, "g": {"submit"}}
	request = httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader(inline.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "post" || s.Post.Content != "" || s.Post.SID != "" || s.Post.Detailed {
		t.Fatal("shared inline chat did not reach the actual typed speech service")
	}
}

func TestGamesChatGETSearchAndAdminProtocolRoles(t *testing.T) {
	s := &gamesChatServiceFixture{Result: GamesChatResult{View: gamesChatFixture(GamesChatLocalList), Status: http.StatusOK}}
	r := gamesChatEngine(t, s)
	request := httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatLocalList)+"?action=class&siteid=1000&sid=&key=%20key%20&gamecn=game", nil)
	out := httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "local-search" || s.Local.SID != "" || s.Local.Key != " key " {
		t.Fatal("local original GET search fields changed")
	}
	request = httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatLocalList)+"?action=class&siteid=1000&classid=882&page=3", nil)
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "load" || s.Request.URL.Query().Get("page") != "3" {
		t.Fatal("backend generated pagination query guessed or discarded")
	}
	for _, tc := range []struct {
		Page   GamesChatPage
		Action string
		Extra  url.Values
	}{{GamesChatLocalList, "gocheck", url.Values{"id": {""}, "state": {"source-invalid-state"}, "tositeid": {"other-scope"}}}, {GamesChatGlobalList, "gocheckall", url.Values{"state": {"1"}, "tositeid": {""}}}, {GamesChatLocalList, "godelall", url.Values{"tositeid": {"0"}}}, {GamesChatGlobalDelete, "godel", url.Values{"id": {"19"}, "tositeid": {"backend-resolved"}}}, {GamesChatLocalDelete, "godel", url.Values{"id": {"19"}}}} {
		q := url.Values{"action": {tc.Action}, "siteid": {"1000"}, "classid": {"882"}, "page": {"3"}}
		for key, values := range tc.Extra {
			q[key] = values
		}
		command, mutation, err := gamesChatAdminCommand(tc.Page, q)
		if err != nil || !mutation || command.Page != tc.Page || command.Action != tc.Action || command.ToSiteID != q.Get("tositeid") || command.State != q.Get("state") || command.ID != q.Get("id") {
			t.Fatal("original admin action fields/scopes normalized or frontend-authorized")
		}
	}
	q := url.Values{"action": {"godel"}, "siteid": {"1000"}, "classid": {"882"}, "page": {"3"}, "id": {"19"}, "tositeid": {"invented"}}
	if _, _, err := gamesChatAdminCommand(GamesChatLocalDelete, q); err == nil {
		t.Fatal("local delete gained global scope")
	}
	delete(q, "tositeid")
	if _, _, err := gamesChatAdminCommand(GamesChatGlobalDelete, q); err == nil {
		t.Fatal("global confirmation missing actual resolved scope")
	}
	s.Result.View = gamesChatFixture(GamesChatGlobalDelete)
	request = httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatGlobalDelete)+"?action=go&id=19&siteid=1000&classid=882&page=3", nil)
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if out.Code != http.StatusOK || s.Kind != "load" || len(s.Request.URL.Query()["tositeid"]) != 0 {
		t.Fatal("global row-delete entry invented a tositeid field")
	}
}

func TestGamesChatBindingURLAndNoIdentityInference(t *testing.T) {
	v := gamesChatFixture(GamesChatConversation)
	if err := ValidateGamesChatView(v); err != nil {
		t.Fatal("guest with actual nonempty SID rejected", err)
	}
	v.SID = ""
	if err := ValidateGamesChatView(v); err != nil {
		t.Fatal("guest empty SID rejected", err)
	}
	v.Navigation.State, v.Navigation.MyFileURL, v.Navigation.LogoutURL = NativeAccountMember, MyFilePath+"?siteid=1000", LogoutPath+"?siteid=1000"
	if err := ValidateGamesChatView(v); err != nil {
		t.Fatal("backend member with empty SID rejected", err)
	}
	// Backend navigation supplies identity; the display never converts SID to it.
	for _, flag := range []string{"admission", "display", "info", "permission"} {
		bad := gamesChatFixture(GamesChatGlobalList)
		switch flag {
		case "admission":
			bad.AdmissionConfirmed = false
		case "display":
			bad.DisplayConfirmed = false
		case "info":
			bad.InfoConfirmed = false
		case "permission":
			bad.PermissionConfirmed = false
		}
		if err := ValidateGamesChatView(bad); err == nil {
			t.Fatal("00 suffix or SID fabricated backend confirmation")
		}
	}
	for _, raw := range []string{"https://example.invalid/Games/gamesindex.html?siteid=1000&classid=882", "//example.invalid/Games/gamesindex.html?siteid=1000&classid=882", "/Games/gamesindex.aspx?siteid=1000&classid=882", "/Games/%67amesindex.html?siteid=1000&classid=882", "/Games/gamesindex.html?siteid=1000&siteid=1000&classid=882", "/Games/gamesindex.html?siteid=1000&classid=882&backurl=%2fx.aspx", "/Games/gamesindex.html?siteid=1000&classid=882#fragment", "/games/gamesindex.html?siteid=1000&classid=882"} {
		bad := gamesChatFixture(GamesChatConversation)
		bad.Links["center"] = GamesChatControl{URL: raw, Bound: true}
		if err := ValidateGamesChatView(bad); err == nil {
			t.Fatalf("invalid source role native URL accepted: %s", raw)
		}
	}
	v.Links["center"] = GamesChatControl{URL: "/Games/gamesindex.html?siteid=1000&classid=882"}
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("URL rewrite falsely proved real binding")
	}
	v = gamesChatFixture(GamesChatConversation)
	v.Links["center"] = GamesChatControl{}
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("unbound control missing actual reason")
	}
}

func TestGamesChatTypedNilBatchPreflightAndNoSharedAssets(t *testing.T) {
	var missing *gamesChatServiceFixture
	if _, err := NewGamesChatFrontend(missing); err == nil {
		t.Fatal("typed nil service accepted")
	}
	s := &gamesChatServiceFixture{Result: GamesChatResult{View: gamesChatFixture(GamesChatConversation), Status: http.StatusOK}}
	f, err := NewGamesChatFrontend(s)
	if err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(gamesChatPath(GamesChatGlobalDelete), func(*gin.Context) {})
	before := r.Routes()
	if err := f.RegisterNativeRoutes(r); err == nil || len(before) != len(r.Routes()) {
		t.Fatal("duplicate late in batch partly mutated native routes")
	}
	for i, route := range before {
		after := r.Routes()[i]
		if route.Method != after.Method || route.Path != after.Path || route.Handler != after.Handler {
			t.Fatal("duplicate batch replaced an existing route")
		}
	}
	r = gin.New()
	r.GET(StylesheetPath, func(*gin.Context) {})
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal("page registrar collided with already owned shared assets", err)
	}
	if len(r.Routes()) != 8 {
		t.Fatal("five GET/two POST page routes or existing asset changed")
	}
	for _, route := range r.Routes() {
		if strings.HasSuffix(strings.ToLower(route.Path), ".aspx") {
			t.Fatal("legacy proxy route registered")
		}
	}
}

func TestGamesChatFailuresNoPartialBodyCookiesOrFakeCommit(t *testing.T) {
	s := &gamesChatServiceFixture{Result: GamesChatResult{View: gamesChatFixture(GamesChatConversation), Status: http.StatusOK, SetCookies: []string{"actual-session=changed; Path=/"}, ActionResolutionConfirmed: true, EffectiveAction: "class"}}
	r := gamesChatEngine(t, s)
	s.Result.View.Conversation.EncodedBackURL = "%2flegacy.aspx"
	out := httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation), nil))
	if out.Code != http.StatusServiceUnavailable || out.Header().Get("Set-Cookie") != "" || strings.Contains(out.Body.String(), "data-games-chat-page") {
		t.Fatal("invalid view leaked partial body/cookie")
	}
	s.Result.View = gamesChatFixture(GamesChatConversation)
	s.Err = errors.New("actual-backend-failure")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation), nil))
	if out.Code != http.StatusServiceUnavailable || out.Header().Get("Set-Cookie") != "" || strings.Contains(out.Body.String(), "\u53d1\u8868\u6210\u529f") {
		t.Fatal("backend failure became sample/success response")
	}
	s.Err = nil
	s.Result.View.Info = "OK"
	s.Result.View.MutationCommitted = true
	gamesChatFixtureLinks(&s.Result.View, false)
	out = httptest.NewRecorder()
	r.ServeHTTP(out, httptest.NewRequest(http.MethodGet, gamesChatPath(GamesChatConversation), nil))
	if out.Code != http.StatusServiceUnavailable || out.Header().Get("Set-Cookie") != "" {
		t.Fatal("read-only loader fabricated mutation success")
	}
	s.Result.View = gamesChatFixture(GamesChatConversation)
	calls := s.Calls
	request := httptest.NewRequest(http.MethodPost, gamesChatPath(GamesChatConversation), strings.NewReader("action=add&nid=waBao&siteid=1000&classid=882&sid=&content=one&content=two&g=submit"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out = httptest.NewRecorder()
	r.ServeHTTP(out, request)
	if s.Calls != calls || out.Code != http.StatusServiceUnavailable || out.Header().Get("Set-Cookie") != "" {
		t.Fatal("ambiguous duplicate input reached backend or changed cookies")
	}
	v := gamesChatFixture(GamesChatConversation)
	gamesChatFixtureLinks(&v, true)
	if !strings.Contains(html.UnescapeString(gamesChatHTML(t, v)), "/Games/gamesindex.html?") {
		t.Fatal("actual sealed-directory binding discarded")
	}
}
