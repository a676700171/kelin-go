package httpapp

import (
	"context"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func TestNativeMessageAggregateReplacesNowOnceAcrossAllRows(t *testing.T) {
	in := nativeMessageContentTestInput(`<div class="message-chat">[now]</div><div class="message-chat">[now]</div>`)
	calls := 0
	in.Now = func() (time.Time, error) {
		calls++
		return time.Date(2026, 11, 18, 0, 0, calls, 0, legacy.Shanghai()), nil
	}
	got, e := nativeMessageContentTransform(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if calls != 1 || strings.Count(got, "2026/11/18 0:00:01") != 2 {
		t.Fatalf("per-cell clock semantics leaked into aggregate: %d %s", calls, got)
	}
}

func TestNativeMessageAggregateRepairsOriginalIncomingParagraphLayout(t *testing.T) {
	source := `<div class="message-chat"><p><span class="usertx userlm"><a href="/bbs/userinfo.html?siteid=1000&amp;touserid=1001"><img src="/bbs/head/64.gif" alt="peer"/></a></span><div class="l2">body<span class="date dl">date</span></div></p></div>`
	got, e := nativeMessageCanonicalChatHTML(source)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(got, `class="l2"`) || !strings.Contains(got, `class="usertx userlm"`) || !strings.Contains(got, "body") {
		t.Fatal("original browser-visible body dropped")
	}
}

func TestNativeMessageAggregateRejectsControlsBeforeBrowserRepair(t *testing.T) {
	for _, source := range []string{`<body>drop wrapper</body>`, `<script>bad</script>`, `<div onclick="bad">body</div>`, `<a href="javascript:bad">body</a>`} {
		if _, e := nativeMessageCanonicalChatHTML(source); e == nil {
			t.Fatal(source)
		}
	}
}
