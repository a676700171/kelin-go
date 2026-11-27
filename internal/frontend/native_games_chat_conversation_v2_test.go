package frontend

import (
	"bytes"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Ordinary authored NOTRUN regressions reuse the original and whole packet's
// fixtures. No database, actual formatter, HTTP client or fallback service.
func TestGamesChatConversationV2ExactOneAndCompleteElse(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "5", "PC", "01", "1 ", " 1", strings.Repeat("x", 128), strings.Repeat("\u754c", 42)} {
		v := gamesChatConversationVersionFixture(version, "0")
		body := gamesChatHTML(t, v)
		var source bytes.Buffer
		if err := NativeGamesChatConversationSource(&source, v, GamesChatOriginalBodySource{GameName: v.Conversation.GameName}); err != nil {
			t.Fatal(version, err)
		}
		for _, result := range []string{body, source.String()} {
			if version == "1" {
				if !strings.Contains(result, "class=\"gc-source1\"") || strings.Contains(result, "class=\"subtitle\"") || !strings.Contains(result, "maxlength=\"300\"") {
					t.Fatal("exact original ver1 not selected")
				}
			} else if strings.Contains(result, "class=\"gc-source1\"") || !strings.Contains(result, "class=\"subtitle\"") || !strings.Contains(result, "name=\"go\"") {
				t.Fatal("valid complete else version was rejected or normalized", version)
			}
		}
		if v.SourceVersion != version {
			t.Fatal("actual source version mutated")
		}
	}
}

func TestGamesChatConversationV2VersionLimitsAndAdminBoundary(t *testing.T) {
	for _, version := range []string{"", string([]byte{0xff}), "1\n", "2\t", "PC\x00", "2\u0085", strings.Repeat("x", 129), strings.Repeat("\u754c", 43)} {
		v := gamesChatConversationVersionFixture(version, "0")
		var out bytes.Buffer
		if err := RenderGamesChatPage(&out, v); err == nil || out.Len() != 0 {
			t.Fatal("invalid/empty/unbounded actual version rendered")
		}
		if err := NativeGamesChatConversationSource(&out, v, GamesChatOriginalBodySource{GameName: v.Conversation.GameName}); err == nil || out.Len() != 0 {
			t.Fatal("invalid source version partly emitted original body")
		}
	}
	for _, page := range []GamesChatPage{GamesChatLocalList, GamesChatGlobalList, GamesChatLocalDelete, GamesChatGlobalDelete} {
		v := gamesChatFixture(page)
		if err := ValidateGamesChatView(v); err != nil {
			t.Fatal("existing admin version2 rejected", err)
		}
		for _, version := range []string{"1", "3", "5", "PC", "01", "1 "} {
			v.SourceVersion = version
			if err := ValidateGamesChatView(v); err == nil {
				t.Fatal("Conversation complete else expanded the undelivered admin branches", page, version)
			}
		}
	}
}

func TestGamesChatConversationV2POSTWildcardPreflightLeavesNoGET(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, subset := range []bool{true, false} {
		r := gin.New()
		noop := func(*gin.Context) {}
		r.POST("/games/chat/*page", noop)
		before := r.Routes()
		s := &gamesChatServiceFixture{}
		var f *GamesChatFrontend
		var err error
		if subset {
			f, err = NewGamesChatConversationFrontend(s)
		} else {
			f, err = NewGamesChatFrontend(s)
		}
		if err != nil {
			t.Fatal(err)
		}
		if subset {
			err = f.RegisterNativeConversationRoutes(r)
		} else {
			err = f.RegisterNativeRoutes(r)
		}
		if err == nil {
			t.Fatal("existing POST catch-all did not reject the full route-tree overlap")
		}
		after := r.Routes()
		if len(after) != len(before) || len(after) != 1 || after[0].Method != http.MethodPost || after[0].Path != before[0].Path || after[0].Handler != before[0].Handler || reflect.ValueOf(after[0].HandlerFunc).Pointer() != reflect.ValueOf(before[0].HandlerFunc).Pointer() {
			t.Fatal("failed wildcard preflight installed partial GET or replaced the owner")
		}
		if s.Calls != 0 {
			t.Fatal("registration executed a page or required fake business state")
		}
	}
}

func gamesChatConversationV2EmptyDALFixture(version string) GamesChatView {
	v := gamesChatConversationVersionFixture(version, "0")
	v.Conversation.GameID, v.Conversation.GameName, v.Conversation.ListNull = "", "\u5f53\u524d", false
	v.Conversation.EncodedBackURL = strings.Replace(v.Conversation.EncodedBackURL, "%26id%3dwaBao", "%26id%3d", 1)
	row := gamesChatConversationWholeRow()
	// Original add stores its nid verbatim; DAL's string cell mapping preserves
	// empty gameEn. Neither the source builder nor this projection may fill it.
	row.GameID, row.GameName = "", "\u5f53\u524d"
	row.Game = GamesChatControl{UnavailableReason: "actual-empty-game-has-no-installed-target"}
	v.Conversation.Rows = []GamesChatRow{row}
	gamesChatFixtureLinks(&v, false)
	return v
}

func TestGamesChatConversationV2EmptyNIDAndDALRowAllThreeModes(t *testing.T) {
	for _, version := range []string{"1", "2", "5", "PC", "01", "1 "} {
		v := gamesChatConversationV2EmptyDALFixture(version)
		row := &v.Conversation.Rows[0]
		row.Nickname, row.Content = gamesChatFragment("actual-DAL-nickname"), gamesChatFragment("actual-DAL-content-]literal]")
		body := gamesChatHTML(t, v)
		if !strings.Contains(body, "actual-DAL-nickname") || !strings.Contains(body, "actual-DAL-content-]literal]") || strings.Contains(body, "/games//") || strings.Contains(body, "waBao") || strings.Contains(body, "\u6682\u65e0\u804a\u5929\u8bb0\u5f55") || strings.Contains(body, "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") {
			t.Fatal("fragment mode rejected or replaced the actual empty-game row", version)
		}
		row.Nickname, row.Content = nil, nil
		slots := GamesChatOriginalBodySource{GameName: v.Conversation.GameName, Rows: []GamesChatOriginalRowSource{{GameName: row.GameName, Nickname: "<b>actual-DAL-nickname</b>", Content: "\uff3doriginal-DAL-bracket\uff3d"}}}
		var source bytes.Buffer
		if err := NativeGamesChatConversationSource(&source, v, slots); err != nil {
			t.Fatal("raw source rejected the actual empty-game DAL mapping", version, err)
		}
		if !strings.Contains(source.String(), slots.Rows[0].Nickname) || !strings.Contains(source.String(), slots.Rows[0].Content) || strings.Contains(source.String(), "/games//") || strings.Contains(source.String(), "waBao") {
			t.Fatal("original raw source changed empty-game values or pre-converted DAL brackets")
		}
		v.ConvertedBody = &HomepageContent{Template: "<div>{{index .Values \"converted\"}}</div>", Values: map[string]string{"converted": "actual-projected-empty-game-DAL-row"}}
		body = gamesChatHTML(t, v)
		if strings.Count(body, "actual-projected-empty-game-DAL-row") != 1 || strings.Contains(body, "name=\"content\"") || strings.Contains(body, "/games//") || strings.Contains(body, "waBao") {
			t.Fatal("converted mode rejected row metadata or appended original fragments")
		}
		if v.Conversation.GameID != "" || row.GameID != "" || row.Game.Bound || row.Game.URL != "" {
			t.Fatal("mode projection changed original empty nid/gameEn")
		}
	}
}

func TestGamesChatConversationV2EmptyGameOnlyPendingNonemptyStillExact(t *testing.T) {
	for _, mode := range []string{"fragment", "source", "converted"} {
		v := gamesChatConversationV2EmptyDALFixture("5")
		if mode == "fragment" {
			v.Conversation.Rows[0].Nickname, v.Conversation.Rows[0].Content = gamesChatFragment("DAL-nick"), gamesChatFragment("DAL-content")
		}
		if mode == "converted" {
			v.ConvertedBody = gamesChatFragment("actual-converted")
		}
		for _, control := range []GamesChatControl{
			{URL: "/games//index.html?siteid=1000&classid=882", Bound: true},
			{URL: "/games/waBao/index.html?siteid=1000&classid=882", Bound: true},
			{Bound: true, UnavailableReason: "cannot-attest-an-empty-target"},
			{URL: "/games//index.html", UnavailableReason: "URL-must-be-empty"},
			{},
		} {
			v.Conversation.Rows[0].Game = control
			var out bytes.Buffer
			var err error
			if mode == "source" {
				err = NativeGamesChatConversationSource(&out, v, GamesChatOriginalBodySource{GameName: v.Conversation.GameName, Rows: []GamesChatOriginalRowSource{{GameName: v.Conversation.Rows[0].GameName, Nickname: "DAL-nick", Content: "DAL-content"}}})
			} else {
				err = RenderGamesChatPage(&out, v)
			}
			if err == nil || out.Len() != 0 {
				t.Fatal("empty row game was activated, substituted or given no actual pending reason", mode)
			}
		}
	}
	v := gamesChatConversationVersionFixture("5", "0")
	v.Conversation.ListNull = false
	row := gamesChatConversationWholeRow()
	row.Game = GamesChatControl{URL: "/games/waBao/index.html?siteid=1000&classid=882", Bound: true}
	row.Nickname, row.Content = gamesChatFragment("DAL-nick"), gamesChatFragment("DAL-content")
	v.Conversation.Rows = []GamesChatRow{row}
	if err := ValidateGamesChatView(v); err != nil {
		t.Fatal("unchanged nonempty native game guard rejected real target", err)
	}
	v.Conversation.Rows[0].Game.URL += "&nid=waBao"
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("nonempty row gained an invented query field")
	}
	v.Conversation.Rows[0].Game = GamesChatControl{UnavailableReason: "actual-uninstalled"}
	v.Conversation.Rows[0].GameID = "../waBao"
	if err := ValidateGamesChatView(v); err == nil {
		t.Fatal("unsafe nonempty GameID accepted just because it was pending")
	}
}
