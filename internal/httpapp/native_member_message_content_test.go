package httpapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeMessageContentTestInput(content string) NativeMemberMessageContentInput {
	return NativeMemberMessageContentInput{Content: legacy.TextFromString(content), SiteID: "1000", ClassID: "3", ParentID: "0", SID: "current", Ver: "4", Lang: "0", DefaultLang: "0", Path: "/bbs/messagelist_view.html", Now: func() (time.Time, error) { return time.Date(2026, 11, 17, 12, 3, 4, 0, legacy.Shanghai()), nil }}
}

func TestNativeMessageContentUsesLatestCaseSensitiveUBB(t *testing.T) {
	in := nativeMessageContentTestInput("[b]bold[/b][B]literal[/B][quote]unknown[/quote][br]next")
	got, e := NativeMemberMessageOrdinaryContent(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(got, "<b>bold</b>") || !strings.Contains(got, "[B]literal[/B][quote]unknown[/quote]") || !strings.Contains(got, "<br") {
		t.Fatalf("invented basic UBB: %s", got)
	}
}

func TestNativeMessageContentKeepsFullwidthAndSIDPassOrder(t *testing.T) {
	in := nativeMessageContentTestInput("\uff3bbr\uff3d|\uff3bsid\uff3d|[classid]|[parentid]|[filen]|[func]")
	got, e := NativeMemberMessageOrdinaryContent(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if got != "[br]|current|3|0|messagelist_view|bbs" {
		t.Fatal(got)
	}
}

func TestNativeMessageContentAppliesFinalCaseSensitiveFilters(t *testing.T) {
	in := nativeMessageContentTestInput("bad BAD eval Eval atob Atob ogaonxioanroen")
	in.AllFilter = legacy.TextFromString(" bad |")
	got, e := NativeMemberMessageOrdinaryContent(context.Background(), in)
	if e != nil || got != "*** BAD *** Eval *** Atob ***" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentRefusesDataMacrosInsteadOfFakeRows(t *testing.T) {
	for _, source := range []string{"[readhtm]/source.html[/readhtm]", "[code]1[/code]", "[bbs=3_1_10_0_100*/bbs]", "[form2]input[/form2]", "[friend]all[/friend]", "[message]", "[online]"} {
		if got, e := NativeMemberMessageOrdinaryContent(context.Background(), nativeMessageContentTestInput(source)); !errors.Is(e, ErrNativeMemberMessageContentCapability) || got != "" {
			t.Fatalf("%q: %q %v", source, got, e)
		}
	}

	// Latest GetExtendFun replaces [nickname] from the initial common model;
	// it is a scalar branch, unlike GetMessage/GetOnlineCount/GetFriendCount.
	for _, item := range []struct {
		nickname legacy.Text
		want     string
	}{{legacy.TextFromString("actual common fallback"), "actual common fallback"}, {nil, ""}} {
		in := nativeMessageContentTestInput("[nickname]")
		in.CommonNickname = item.nickname
		if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); e != nil || got != item.want {
			t.Fatalf("common fallback: %q %v; want %q", got, e, item.want)
		}
	}

	in := nativeMessageContentTestInput("[nickname]")
	in.Scope = auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}
	in.CommonNickname = legacy.TextFromString("not the actual user nickname")
	in.CommonUser = &auth.UserInfo{SiteID: 1000, UserID: 1001, LatestProfileFieldsRead: true, Nickname: "actual common nick", IDName: "ordinary#ff0000_other", EndTime: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); e != nil || got != `<font color="#ff0000">actual common nick</font>` {
		t.Fatalf("qualified common user: %q %v", got, e)
	}
	in.Ver = "1"
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); e != nil || got != "actual common nick" {
		t.Fatalf("original version-one nickname: %q %v", got, e)
	}
	in.CommonUser.UserID = 1002
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); !errors.Is(e, auth.ErrNativeMemberMessage) || got != "" {
		t.Fatalf("wrong common-user scope: %q %v", got, e)
	}
	in.CommonUser.UserID = 1001
	in.CommonUser.LatestProfileFieldsRead = false
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); !errors.Is(e, auth.ErrNativeMemberMessage) || got != "" {
		t.Fatalf("unqualified common user: %q %v", got, e)
	}

	in = nativeMessageContentTestInput("[nickname]")
	in.CommonNickname = legacy.TextFromString("[message]")
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); !errors.Is(e, ErrNativeMemberMessageContentCapability) || got != "" {
		t.Fatalf("inserted data macro must still reach its refusal: %q %v", got, e)
	}
	in.CommonNickname = legacy.TextFromString(`<font color="not-a-color">bad</font>`)
	if got, e := NativeMemberMessageOrdinaryContent(context.Background(), in); !errors.Is(e, frontend.ErrBookViewContent) || got != "" {
		t.Fatalf("inserted scalar HTML must still reach the final guardian: %q %v", got, e)
	}
}

func TestNativeMessageContentDoesNotSilentlyStripBadHTML(t *testing.T) {
	for _, source := range []string{`<a href="javascript:alert(1)">bad</a>`, `<img src="/head/a.jpg" onerror="bad">`, `<script>body</script>`} {
		if _, e := NativeMemberMessageOrdinaryContent(context.Background(), nativeMessageContentTestInput(source)); e == nil {
			t.Fatal(source)
		}
	}
}

func TestNativeMessageContentConvertsOrdinaryURLAndImage(t *testing.T) {
	in := nativeMessageContentTestInput(`[url=https://example.test/a]go[/url][img]/bbs/head/1.gif[/img]`)
	got, e := NativeMemberMessageOrdinaryContent(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(got, `href="https://example.test/a"`) || !strings.Contains(got, `src="/bbs/head/1.gif"`) {
		t.Fatal(got)
	}
}

func TestNativeMessageContentPolicyInterceptKeepsOriginalCaptionCapture(t *testing.T) {
	in := nativeMessageContentTestInput(`[url=/bbs/book_list.html?siteid=1000]caption[/url]`)
	in.URLFilter = legacy.TextFromString("https://allowed.test")
	got, e := NativeMemberMessageOrdinaryContent(context.Background(), in)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(got, `>/</a>`) || strings.Contains(got, "caption") {
		t.Fatalf("original capture 3 was changed: %s", got)
	}
}
