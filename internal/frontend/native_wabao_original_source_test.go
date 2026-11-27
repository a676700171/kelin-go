package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeWaBaoIndexWholeSourcePreservesRawAdsAndRowSlots(t *testing.T) {
	view := waBaoFixture(WaBaoIndex)
	view.Index.ChatListNull = false
	pending := WaBaoControl{UnavailableReason: "not-installed"}
	literal := &HomepageContent{Template: `{{index .Values "original"}}`, Values: map[string]string{"original": "row-original"}}
	view.Index.ChatRows = []WaBaoChatRow{{GameID: "waBao", GameName: "game", UserID: "42", Time: "11-19 08:00", Game: pending, User: pending, Nickname: literal, Content: literal}}
	source := WaBaoOriginalBodySource{AdTop: "[bbs=882]1[/bbs]", AdDown: "[sid]", Chat: []WaBaoOriginalChatSource{{Nickname: "[b]nick[/b]", Content: "\uff3dimg\uff3dtext\uff3d/img\uff3d"}}}
	var output bytes.Buffer
	if err := NativeWaBaoConversionSource(&output, view, source); err != nil {
		t.Fatal(err)
	}
	body := output.String()
	for _, text := range []string{source.AdTop, source.AdDown, source.Chat[0].Nickname, source.Chat[0].Content, `name="content"`, `name="nid" value="waBao"`} {
		if !strings.Contains(body, text) {
			t.Fatal("original source slot disappeared", text)
		}
	}
	if strings.Contains(body, "<!doctype") || strings.Contains(body, "row-original") {
		t.Fatal("native chrome or validation-only literal replaced original source", body)
	}
}

func TestNativeWaBaoConvertedBodySuppressesOldBodyAndCannotReconvert(t *testing.T) {
	view := waBaoFixture(WaBaoHistory)
	view.ConvertedBody = &HomepageContent{Template: `<div>{{index .Values "literal"}}</div>`, Values: map[string]string{"literal": "whole<&>[img]literal[/img]"}}
	body := waBaoHTML(t, view)
	if !strings.Contains(body, "whole&lt;&amp;&gt;[img]literal[/img]") || strings.Contains(body, `name="toyears"`) {
		t.Fatal("whole body was repeated or literal UBB re-executed", body)
	}
	var output bytes.Buffer
	if err := NativeWaBaoConversionSource(&output, view, WaBaoOriginalBodySource{}); err == nil || output.Len() != 0 {
		t.Fatal("converted body accepted as raw original source")
	}
	view.Error = &HomepageContent{Template: "duplicate"}
	if err := RenderWaBaoPage(&output, view); err == nil || output.Len() != 0 {
		t.Fatal("whole body duplicated original slots")
	}
}
