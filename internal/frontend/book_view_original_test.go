package frontend

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

// Staging tests: copy alongside the display helper only when the parent admits
// the complete template/assets/renderer patch. No live-service proof is implied.
func bookViewOriginalNodes(t *testing.T, output, tag string) []*html.Node {
	t.Helper()
	root, err := html.Parse(strings.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	var nodes []*html.Node
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == tag {
			nodes = append(nodes, node)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return nodes
}

func bookViewOriginalHasAttr(node *html.Node, key string) bool {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return true
		}
	}
	return false
}

func TestBookViewOriginalStrictDateAndFloor(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"2024-02-29 23:59:59", "02-29 23:59"},
		{"2026-11-16 09:04:05.123456", "11-16 09:04"},
		{"2026-11-16 09:04:05.000000", "11-16 09:04"},
		{"2023-02-29 09:04:05", "2023-02-29 09:04:05"},
		{"2026-11-16 09:04:05.123", "2026-11-16 09:04:05.123"},
		{"2026-11-16 09:04:05.1234567", "2026-11-16 09:04:05.1234567"},
		{"2026-11-16 9:04:05", "2026-11-16 9:04:05"},
		{"2026-11-16T09:04:05Z", "2026-11-16T09:04:05Z"},
		{"2026-11-16 09:04:05 ", "2026-11-16 09:04:05 "},
		{"Provider date", "Provider date"}, {"", ""},
	} {
		if got := bookViewOriginalReplyDate(test.input); got != test.want {
			t.Errorf("date %q: got %q want %q", test.input, got, test.want)
		}
	}
	for _, test := range []struct{ input, lang, want string }{
		{"1", "0", "\u6c99\u53d1"}, {"1", "1", "\u6c99\u767c"}, {"1", "2", "1F"},
		{"2", "0", "\u6905\u5b50"}, {"3", "0", "\u5730\u677f"},
		{"4", "0", "4\u697c"}, {"4", "1", "4\u6a13"}, {"4", "2", "4F"},
		{"9223372036854775807", "2", "9223372036854775807F"},
		{"9223372036854775808", "0", "9223372036854775808"},
		{"0", "0", "0"}, {"-1", "0", "-1"}, {"01", "0", "01"},
		{"+1", "0", "+1"}, {" 1", "0", " 1"}, {"8F", "0", "8F"},
		{"\u9876\u697c", "0", "\u9876\u697c"}, {"", "0", ""},
	} {
		if got := bookViewOriginalReplyFloor(test.input, test.lang); got != test.want {
			t.Errorf("floor %q lang %q: got %q want %q", test.input, test.lang, got, test.want)
		}
	}
}

func TestBookViewOriginalActionsPreserveCapabilitiesAndPending(t *testing.T) {
	pending := func(key, reason string) BookListLink {
		return BookListLink{Key: key, Label: "label-" + key, PendingReason: reason}
	}
	links := []BookListLink{
		pending("manage", "manage pending"), pending("support", "WML pending"),
		{Key: "unknown-first", Label: "Actual first", URL: "/bbs/actual.html?siteid=1000"},
		pending("favorite", "favorite pending"), pending("report", "report pending"),
		pending("oppose", "WML pending"), pending("reward", "reward pending"),
		{Key: "support", Label: "Actual support", URL: "/bbs/support.html?siteid=1000"},
		{Key: "like", Label: "Actual like", URL: "/bbs/like.html?siteid=1000"},
		pending("unknown-last", "other pending"), pending("follow", "follow pending"),
	}
	before := append([]BookListLink(nil), links...)
	share, more, other, reason := bookViewOriginalActions(links)
	keys := func(actions []bookViewOriginalAction) []string {
		var out []string
		for _, action := range actions {
			out = append(out, action.Key)
			if action.URL == "" && action.PendingReason == "" {
				t.Fatal("projection manufactured an unresolved action without its reason")
			}
		}
		return out
	}
	if !reflect.DeepEqual(keys(share), []string{"favorite", "like"}) ||
		!reflect.DeepEqual(keys(more), []string{"reward", "report", "follow", "manage"}) ||
		!reflect.DeepEqual(keys(other), []string{"unknown-first", "support", "unknown-last"}) || reason != "WML pending" {
		t.Fatal("original order, unknown capability, real support or deduplicated pending reason changed")
	}
	if share[0].URL != "" || share[0].PendingReason != "favorite pending" || share[1].URL != links[8].URL ||
		other[1].BookListLink != links[7] || !reflect.DeepEqual(links, before) {
		t.Fatal("projection changed a native URL, pending reason or caller slice")
	}
	_, _, _, both := bookViewOriginalActions([]BookListLink{pending("support", "first"), pending("oppose", "second")})
	if both != "first / second" {
		t.Fatal("distinct pending reasons were lost")
	}
	share, more, other, reason = bookViewOriginalActions(nil)
	if len(share) != 0 || len(more) != 0 || len(other) != 0 || reason != "" {
		t.Fatal("empty actions created fake capabilities")
	}
}

func TestBookViewOriginalAuthorAndFormProjectionDoNotInventFields(t *testing.T) {
	if bookViewOriginalAuthorDisplay(nil) != nil || bookViewOriginalFormDisplay(nil) != nil {
		t.Fatal("nil provider values became fake author or form")
	}
	author := BookViewAuthor{ID: "7", Nickname: "Actual poster", Links: []BookListLink{
		{Key: "album", Label: "Album", PendingReason: "pending album"},
		{Key: "profile", Label: "Profile", URL: "/bbs/userinfo.html?siteid=1000&touserid=7"},
		{Key: "author-profile", Label: "Additional profile", PendingReason: "pending profile"},
		{Key: "posts", Label: "Posts", URL: "/bbs/book_list.html?siteid=1000&action=search&type=pub&key=7"},
	}}
	projected := bookViewOriginalAuthorDisplay(&author)
	if projected.ProfileLink == nil || *projected.ProfileLink != author.Links[1] ||
		!reflect.DeepEqual(projected.RelatedLinks, []BookListLink{author.Links[0], author.Links[2], author.Links[3]}) ||
		projected.Avatar != nil || projected.Icons != nil || projected.Color != "" || projected.Fields != nil {
		t.Fatal("author projection lost real links/order or invented missing media/rank/color")
	}
	view := fixtureBookViewRender()
	view.ReplyForm = fixtureBookViewRenderForm(view)
	view.ReplyForm.Tools = []BookListLink{
		{Key: "emoji", Label: "Emoji", PendingReason: "pending emoji"},
		{Key: "reply-attachments", Label: "Actual attachments", URL: "/bbs/attachments.html?siteid=1000&id=101"},
		{Key: "unknown", Label: "Unknown", PendingReason: "pending unknown"},
	}
	before := CloneBookViewView(view)
	form := bookViewOriginalFormDisplay(view.ReplyForm)
	if !reflect.DeepEqual(form.BookViewForm, *view.ReplyForm) || len(form.LeadingTools) != 2 ||
		form.LeadingTools[0] != view.ReplyForm.Tools[0] || form.LeadingTools[1] != view.ReplyForm.Tools[2] ||
		len(form.AttachmentTools) != 1 || form.AttachmentTools[0] != view.ReplyForm.Tools[1] || !reflect.DeepEqual(view, before) {
		t.Fatal("form projection changed action/CSRF/hidden values or omitted an unknown tool")
	}
	// Rendering uses a detached view snapshot, not a second database lookup.
	copy := CloneBookViewView(view)
	copyForm := bookViewOriginalFormDisplay(copy.ReplyForm)
	copyAuthor := bookViewOriginalAuthorDisplay(copy.Author)
	copyForm.Hidden["csrf"] = "changed snapshot"
	copyAuthor.Avatar.Alt = "changed snapshot"
	if !reflect.DeepEqual(view, before) {
		t.Fatal("projection of cloned view retained producer aliases")
	}
}

func TestBookViewOriginalReadyTwoColumnsEscapingAndExactScript(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := bookViewTemplateFixture()
		view.Replies[0].Date, view.Replies[0].Floor = "2026-11-16 09:04:05.000000", "1"
		second := view.Replies[0]
		second.ID, second.Floor, second.Date = "206", "provider-floor", "Provider date"
		view.Replies = append(view.Replies, second)
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		before := CloneBookViewView(view)
		output := renderBookViewTemplateFixture(t, view)
		for _, marker := range []string{`class="line4 kl-view-reply"`, `class="line5 kl-view-reply"`,
			`class="kl-view-reply-table"`, `class="kl-view-reply-left"`, `class="kl-view-reply-right"`,
			"11-16 09:04", "\u6c99\u53d1", "provider-floor", "Provider date", "QA &lt;author&gt;", "QA &lt;signature&gt;"} {
			if !strings.Contains(output, marker) {
				t.Fatalf("custom=%v lost %q", custom, marker)
			}
		}
		tables := bookViewOriginalNodes(t, output, "table")
		if len(tables) != 2 {
			t.Fatal("latest reply table count is not actual reply count")
		}
		for _, table := range tables {
			if !nodeClass(table, "kl-view-reply-table") {
				t.Fatal("reply table substituted a different layout")
			}
		}
		if len(bookViewOriginalNodes(t, output, "td")) != 4 || strings.Contains(output, "<author>") || !reflect.DeepEqual(view, before) {
			t.Fatal("reply columns, escaping or clone boundary changed")
		}
		scripts := bookViewOriginalNodes(t, output, "script")
		if len(scripts) != 1 {
			t.Fatal("nil-header READY fixture must contain exactly the detail enhancement")
		}
		script := scripts[0]
		if nodeAttr(script, "src") != BookViewScriptPath+"?v="+BookViewScriptVersion ||
			len(script.Attr) != 2 || !bookViewOriginalHasAttr(script, "defer") || script.FirstChild != nil {
			t.Fatal("detail script is not its exact versioned public asset or carries inline code")
		}
		if script.Parent == nil || nodeAttr(script.Parent, "data-native-slot") != "body" {
			t.Fatal("detail script escaped the complete protected native page body")
		}
	}
}

func TestBookViewOriginalRenderedPendingAndSelectedHeaderScript(t *testing.T) {
	view := bookViewTemplateFixture()
	view.PageContext = fixtureNativeHeaderMemberPage()
	view.Actions = []BookListLink{
		{Key: "support", Label: "WML flower", PendingReason: "Flower action pending"},
		{Key: "oppose", Label: "WML egg", PendingReason: "Egg action pending"},
		{Key: "favorite", Label: "Actual favorite", PendingReason: "Favorite action pending"},
		{Key: "unknown-action", Label: "Actual unknown", URL: "/bbs/actual.html?siteid=1000"},
	}
	output := renderBookViewTemplateFixture(t, view)
	if !strings.Contains(output, "Flower action pending / Egg action pending") ||
		!strings.Contains(output, `data-link-key="unknown-action"`) || strings.Contains(output, `data-link-key="like"`) ||
		strings.Contains(output, `data-link-key="support"`) || strings.Contains(output, `data-link-key="oppose"`) {
		t.Fatal("unimplemented WML pair became a fake HTML capability, or reasons/unknown action were lost")
	}
	favorites := 0
	for _, node := range bookViewOriginalNodes(t, output, "span") {
		if nodeAttr(node, "data-link-key") == "favorite" {
			favorites++
			if nodeAttr(node, "aria-disabled") != "true" || nodeAttr(node, "title") != "Favorite action pending" {
				t.Fatal("actual pending favorite lost its disabled state or reason")
			}
		}
	}
	if favorites != 1 {
		t.Fatal("pending favorite disappeared or was duplicated")
	}
	for _, node := range bookViewOriginalNodes(t, output, "a") {
		if nodeAttr(node, "data-link-key") == "favorite" {
			t.Fatal("pending favorite became an active link")
		}
	}
	want := map[string]bool{
		BookViewScriptPath + "?v=" + BookViewScriptVersion:                   true,
		HeaderInteractionScriptPath + "?v=" + HeaderInteractionScriptVersion: true,
	}
	scripts := bookViewOriginalNodes(t, output, "script")
	if len(scripts) != len(want) {
		t.Fatal("selected header/detail fixture lost or duplicated exact generated scripts")
	}
	for _, script := range scripts {
		if !want[nodeAttr(script, "src")] || script.FirstChild != nil || len(script.Attr) != 2 ||
			!bookViewOriginalHasAttr(script, "defer") {
			t.Fatal("generated script whitelist was generalized to an arbitrary path/version/inline payload")
		}
		delete(want, nodeAttr(script, "src"))
	}
}

func TestBookViewOriginalFormOrderAndConfirmationGate(t *testing.T) {
	for _, confirm := range []bool{false, true} {
		view := fixtureBookViewRender()
		view.SID = "test-form-SID"
		form := fixtureBookViewRenderForm(view)
		form.Tools = []BookListLink{
			{Key: "emoji", Label: "Actual emoji", PendingReason: "native emoji pending"},
			{Key: "reply-attachments", Label: "Actual attachment", PendingReason: "native attachment pending"},
		}
		if confirm {
			view.Outcome, view.Message, view.Confirmation = BookViewConfirm, "Actual confirmation", form
			view.Confirmation.Hidden["action"] = "confirm"
			view.CustomLayout = &NativePageLayout{Template: "INVALID PRIVATE CUSTOM"}
		} else {
			view.ReplyForm, view.ReplyPendingReason = form, ""
		}
		before := CloneBookViewView(view)
		output := renderBookViewTemplateFixture(t, view)
		last := -1
		for _, marker := range []string{`name="content" rows="5"`, `type="text" name="secret"`,
			"Actual emoji", `name="sendmsg" value="1"`, `class="kl-view-reply-submit" type="submit"`, `data-tools="form-attachments"`} {
			at := strings.Index(output, marker)
			if at <= last {
				t.Fatalf("form original control order lost %q", marker)
			}
			last = at
		}
		for key, value := range form.Hidden {
			if !strings.Contains(output, `type="hidden" name="`+key+`" value="`+value+`"`) {
				t.Fatalf("form hidden field %q was rewritten", key)
			}
		}
		forms := bookViewOriginalNodes(t, output, "form")
		postForms := 0
		for _, node := range forms {
			if nodeClass(node, "kl-view-form") {
				postForms++
				if nodeAttr(node, "method") != "post" || nodeAttr(node, "action") != form.ActionURL {
					t.Fatal("form method/action changed")
				}
			}
		}
		if postForms != 1 || !reflect.DeepEqual(view, before) {
			t.Fatal("provider form duplicated or changed")
		}
		if confirm && (strings.Contains(output, BookViewScriptPath) || strings.Contains(output, "QA body") ||
			strings.Contains(output, "QA &lt;author&gt;") || !strings.Contains(output, `data-view-slot="confirmation"`)) {
			t.Fatal("confirmation leaked READY-only enhancement/private slots or lost its validated form")
		}
	}
}

func TestBookViewOriginalNonReadyDoesNotProjectPrivatePayload(t *testing.T) {
	for _, state := range []BookViewOutcome{BookViewDenied, BookViewLocked, BookViewConfirm, BookViewPending, BookViewNotFound} {
		view := fixtureBookViewRender()
		view.Outcome, view.Message = state, "Actual admitted gate"
		view.Author.Nickname = "PRIVATE-AUTHOR"
		view.Body.HTML = "<script>PRIVATE-BODY</script>"
		view.Replies[0].Content.HTML = "<form>PRIVATE-REPLY</form>"
		view.Actions = []BookListLink{{Key: "like", Label: "PRIVATE-ACTION", URL: "javascript:bad()"}}
		view.CustomLayout = &NativePageLayout{Template: "PRIVATE-INVALID-CUSTOM"}
		view.Confirmation = nil
		before := CloneBookViewView(view)
		output := renderBookViewTemplateFixture(t, view)
		if strings.Contains(output, "PRIVATE") || strings.Contains(output, BookViewScriptPath) ||
			strings.Contains(output, `data-view-toggle=`) || strings.Contains(output, `data-reply-id=`) || !reflect.DeepEqual(view, before) {
			t.Fatalf("state %s projected poisoned READY-only data or modified its source", state)
		}
		if !strings.Contains(output, "Actual admitted gate") || !strings.Contains(output, "QA real return") {
			t.Fatal("gate explanation or true return was lost")
		}
	}
}

func TestBookViewOriginalScriptRouteAtomicExactAndReadOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	called := 0
	service := bookViewRouteServiceFunc(func(context.Context, *http.Request) (BookViewResult, error) {
		called++
		return BookViewResult{Status: 200, View: bookViewRouteTestView()}, nil
	})
	frontend, err := NewBookViewFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	conflict := gin.New()
	conflict.GET(BookViewScriptPath, func(*gin.Context) {})
	if err := frontend.RegisterNativeRoutes(conflict); err == nil || len(conflict.Routes()) != 1 {
		t.Fatal("script collision partially mutated the shared route batch")
	}
	routes := bookViewRouteEngine(t, service)
	want := map[string]bool{
		BookViewPath: true, BookViewStylesheetPath: true, BookViewScriptPath: true,
		StylesheetPath: true, HeaderInteractionScriptPath: true, LoginLogoPath: true, LoginBackgroundPath: true,
	}
	if len(routes.Routes()) != len(want) {
		t.Fatal("unexpected detail route capability count")
	}
	for _, route := range routes.Routes() {
		if route.Method != http.MethodGet || !want[route.Path] {
			t.Fatal("read-only provider added unexpected method/asset or duplicated a route")
		}
		delete(want, route.Path)
	}
	asset, err := bookViewAssets.ReadFile("assets/book-view.js")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	routes.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BookViewScriptPath+"?v="+BookViewScriptVersion, nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), asset) ||
		w.Header().Get("Content-Type") != "application/javascript; charset=utf-8" ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "no-cache" ||
		w.Header().Get("Set-Cookie") != "" || called != 0 {
		t.Fatal("public enhancement asset changed its exact bytes/type/headers or invoked business service")
	}
	for _, request := range []struct{ method, path string }{
		{http.MethodPost, BookViewPath}, {http.MethodPost, BookViewScriptPath},
		{http.MethodGet, "/Template/unified/arbitrary-view.js"}, {http.MethodGet, "/bbs/Book_View.aspx"},
	} {
		w = httptest.NewRecorder()
		routes.ServeHTTP(w, httptest.NewRequest(request.method, request.path, nil))
		if w.Code != 404 || called != 0 {
			t.Fatal("missing POST, arbitrary asset or ASPX alias became an active capability")
		}
	}
}
