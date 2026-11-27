package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// NOTRUN here. No CLR process, HTTP client, SQL or server is invoked by author.
func TestNativeMemberProfileViewMissingServiceNoProjection(t *testing.T) {
	result, err := (NativeMemberProfileViewService{}).LoadMemberProfileViewPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://example.test/bbs/userinfomore.html?siteid=1000&touserid=1001", nil))
	if err == nil || result.View.Data != nil || result.View.TextTail != nil || result.RedirectURL != "" {
		t.Fatal("missing service supplied profile or navigation", err)
	}
}

func TestNativeMemberProfileViewSourceTextTailIsObservedEmpty(t *testing.T) {
	tail := nativeProfileSourceTextTail()
	if tail == nil || tail.Parts == nil || len(tail.Parts) != 0 {
		t.Fatal("latest GetVS return changed")
	}
	tail.Parts = append(tail.Parts, frontend.MemberProfileViewTailPart{Text: "local"})
	if len(nativeProfileSourceTextTail().Parts) != 0 {
		t.Fatal("request-local tail was shared")
	}
}

func TestNativeMemberProfileViewSignatureNativeSubset(t *testing.T) {
	value, err := nativeProfileViewSignature(context.Background(), "ordinary\n[b]strong[/b]")
	if err != nil || !strings.Contains(value.HTML, "<br") || !strings.Contains(value.HTML, "strong") {
		t.Fatal("supported signature not inert", value, err)
	}
	if _, err := frontend.RenderBookViewContent(&value); err != nil {
		t.Fatal("native subset failed real frontend guard", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nativeProfileViewSignature(cancelled, "ordinary"); err == nil {
		t.Fatal("cancelled projection continued")
	}
}

func TestNativeMemberProfileViewReturnIsSameSiteNative(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "admitted"}
	for _, raw := range []string{"https://example.test/myfile.aspx", "/myfile.aspx?siteid=2000", "/myfile.aspx?siteid=1000&password=secret", "/myfile.aspx?siteid=1000&sid=other"} {
		got := nativeProfileViewReturn(raw, page)
		u, err := url.Parse(got)
		if err != nil || u.Path != frontend.MyFilePath || u.Query().Get("siteid") != "1000" || u.Query().Has("password") || u.Query().Has("sid") {
			t.Fatal("unsafe source return survived", raw, got, err)
		}
	}
	got := nativeProfileViewReturn("myfile.aspx?siteid=1000&amp;classid=0", page)
	if !strings.HasPrefix(got, frontend.MyFilePath+"?") {
		t.Fatal("source ASPX return not mapped", got)
	}
}

func TestNativeMemberProfileViewProjectionPlainMoneyAgeAndActualUA(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", Lang: "2"}, myUA: legacy.TextFromString("visitor-UA")}
	parts := make([]string, 55)
	parts[27] = "0"
	parts[35] = "0"
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000, SiteMoneyName: "Credits", Version: strings.Join(parts, "|"), LvlNumer: "0_A_L"}
	service := NativeMemberProfileViewService{Now: func() time.Time { return now }, Pages: NativeMemberPages{Matching: auth.WAPCultureSteps{IndexOf: func(haystack, needle legacy.Text) (int, error) {
		return strings.Index(haystack.String(), needle.String()), nil
	}}}}
	target := &auth.UserInfo{SiteID: 1000, UserID: 1002, Money: 27, Expr: 8, Age: 42, Nickname: "target", HeadImg: "1.gif", AiHao: "chess_qq-value", MailServerUserName: "123", Sex: 1, RegTime: now, LastLoginTime: now, IsOnline: "0"}
	got, err := service.project(context.Background(), page, target, legacy.TextFromString("1002"), legacy.TextFromString("Normal"))
	if err != nil {
		t.Fatal("native projection failed", err)
	}
	if got.Money != "27" || got.Age != "42" || got.Device != "visitor-UA" || got.Permissions != "Normal" || got.Hobbies != "chess" || got.Contacts == nil || got.Contacts.Visible == nil || got.Contacts.Visible.QQ != "qq-value" {
		t.Fatal("latest field source replaced by stale mask/UA/QQ", got)
	}
	if target.Money != 27 || target.Age != 42 || target.MailServerUserName != "123" {
		t.Fatal("display mutated target")
	}
}

func TestNativeMemberProfileOwnViewBindsActualOwnerAndAvailability(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0"}}
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000}
	page.envelope.Identity.Member = nativeMemberProfilePageTestIdentity(t, 1001, "1000_1_1001_unused_digest")
	pending := nativeMemberProfileOwnView(page, false)
	if pending.URL != "" || pending.PendingReason == "" {
		t.Fatal("unmounted view activated own-profile")
	}
	active := nativeMemberProfileOwnView(page, true)
	u, err := url.Parse(active.URL)
	if err != nil || u.Path != frontend.MemberProfileViewPath || u.Query().Get("touserid") != "1001" || u.Query().Has("sid") {
		t.Fatal("own profile used request target/leaked SID", active, err)
	}
}

func TestNativeMemberProfileFriendsTextOnlyChangesActualSIDMode(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "untouched-ver1"}, user: &auth.UserInfo{SiteID: 1000, UserID: 1001}, myUA: legacy.TextFromString("217")}
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000}
	page.envelope.Identity.Member = nativeMemberProfilePageTestIdentity(t, 1001, "1000_1_1001_unused_digest")
	page.envelope.SIDFields.CS = legacy.TextFromString("4")
	page.display.Ver = legacy.TextFromString("1")
	page.display.Lang = legacy.TextFromString("2")
	page.display.Width = legacy.TextFromString("240")
	out := nativeMemberProfileResult{editor: frontend.MemberProfileEditorView{Kind: frontend.MemberEditorFriends, Form: &frontend.MemberProfileEditorForm{Friends: &frontend.MemberProfileFriendsValues{Name: "hidden"}}}}
	if err := nativeMemberProfileFriendsText(page, &out); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(out.editor.WAP2Editor.URL)
	want := page.envelope.Identity.Member.SID1().String() + "-2-4-2-217-240"
	if err != nil || out.editor.Form != nil || out.editor.WAP2Editor.Key != "wap2-editor" || u.Query().Get("sid") != want || page.context.SID != "untouched-ver1" || out.editor.TextTail == nil {
		t.Fatal("friends text fabricated form or altered admission", out, err)
	}
}
