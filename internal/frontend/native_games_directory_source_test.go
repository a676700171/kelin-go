package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func TestNativeGamesDirectorySourceIsOneOriginalBody(t *testing.T) {
	view := nativeGamesDirectoryTestView()
	view.ShowManagerTip = true
	slots := NativeGamesDirectorySourceSlots{Introduce: "[bbs=882]1[/bbs]", AdTop: "[sid]", AdDown: "[url=/Games/gamesindex.aspx]hall[/url]", DownTip: "[wap2]tail[/wap2]"}
	var source bytes.Buffer
	if err := NativeGamesDirectoryConversionSource(&source, view, slots); err != nil {
		t.Fatal(err)
	}
	body := source.String()
	last := -1
	for _, marker := range []string{slots.Introduce, slots.AdTop, `data-game-key="waBao"`, `data-game-key="clan"`, slots.AdDown, `class="btBox"`, slots.DownTip, "\u63d0\u793a:\u5728WEB/WAP"} {
		position := strings.Index(body, marker)
		if position <= last {
			t.Fatalf("original conversion input ordering changed: %s", marker)
		}
		last = position
	}
	if strings.Contains(body, "<!doctype") || strings.Contains(body, `data-native-slot="header"`) || strings.Contains(body, "native-head") {
		t.Fatal("conversion source included native chrome")
	}
	if strings.Count(body, "data-game-key=") != 13 {
		t.Fatal("original descriptor rows lost")
	}
}

func TestNativeGamesDirectoryWholeBodyIsExclusiveAndEscaped(t *testing.T) {
	view := nativeGamesDirectoryTestView()
	view.ConvertedBody = &HomepageContent{Template: `<div>{{index .Values "source"}}</div>`, Values: map[string]string{"source": "converted<&>[img]literal[/img]"}}
	body := nativeGamesDirectoryTestHTML(t, view)
	if !strings.Contains(body, "converted&lt;&amp;&gt;[img]literal[/img]") || strings.Contains(body, "data-game-key=") {
		t.Fatal("whole converted body was repeated or literal UBB re-executed")
	}
	view.Introduce = &HomepageContent{Template: "duplicate"}
	var output bytes.Buffer
	if err := RenderNativeGamesDirectory(&output, view); err == nil || output.Len() != 0 {
		t.Fatal("whole body and input fragment rendered together")
	}
	view.Introduce = nil
	if err := NativeGamesDirectoryConversionSource(&output, view, NativeGamesDirectorySourceSlots{}); err == nil || output.Len() != 0 {
		t.Fatal("converted response reused as conversion input")
	}
}
