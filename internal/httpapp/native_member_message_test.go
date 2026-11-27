package httpapp

import (
	"io"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeMessageTestPage(t *testing.T) nativeMessagePage {
	t.Helper()
	store, e := NewASPNETSessionStore(time.Hour, func() time.Time { return time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai()) }, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if e != nil {
		t.Fatal(e)
	}
	session, _, e := store.Open(nil)
	if e != nil {
		t.Fatal(e)
	}
	return nativeMessagePage{session: session, scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, page: nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "current"}}, kind: frontend.MemberMessageDetailKind, back: "/myfile.html?siteid=1000", types: "0", system: "0", pageText: "1", idText: "3", id: 3}
}
func TestNativeMessageFooterControlsFollowEachActualSourcePage(t *testing.T) {
	p := nativeMessageTestPage(t)
	p.page.context.Lang = "0"
	for _, row := range []struct {
		kind frontend.MemberMessageKind
		keys []string
	}{{frontend.MemberMessageListKind, []string{"back", "home"}}, {frontend.MemberMessageComposeKind, []string{"return-parent", "back", "return-list", "home"}}, {frontend.MemberMessageDetailKind, nil}, {frontend.MemberMessageDeleteKind, []string{"return-parent"}}} {
		p.kind = row.kind
		view := nativeMessageBaseView(p)
		if len(view.ReturnLinks) != len(row.keys) {
			t.Fatalf("%s extra footer: %+v", row.kind, view.ReturnLinks)
		}
		for i, key := range row.keys {
			if view.ReturnLinks[i].Key != key {
				t.Fatalf("%s wrong footer order: %+v", row.kind, view.ReturnLinks)
			}
		}
	}
}
func TestNativeMessageSourceOKContinueKeepsRawToIDAndOriginalListAction(t *testing.T) {
	p := nativeMessageTestPage(t)
	p.kind = frontend.MemberMessageComposeKind
	p.toIDText = "+3"
	link := nativeMessageSendContinueLink(p)
	u, e := url.Parse(link.URL)
	if e != nil || u.Path != frontend.MemberMessageDetailPath || u.Query().Get("id") != "+3" {
		t.Fatalf("%+v %v", link, e)
	}
	p.toIDText = ""
	link = nativeMessageSendContinueLink(p)
	u, e = url.Parse(link.URL)
	if e != nil || u.Path != frontend.MemberMessageListPath || u.Query().Get("action") != "class" {
		t.Fatalf("%+v %v", link, e)
	}
}
func TestNativeMessageQuickReplyTokenBindsDestinationComposeContext(t *testing.T) {
	p := nativeMessageTestPage(t)
	reply := nativeMessageReplyContext(p, 3)
	token, e := nativeMessageToken(reply, "send", true)
	if e != nil {
		t.Fatal(e)
	}
	if nativeMessageTokenKey(p, "send") == nativeMessageTokenKey(reply, "send") || reply.kind != frontend.MemberMessageComposeKind || reply.idText != "" || reply.toIDText != "3" {
		t.Fatal("source context was reused")
	}
	values, e := legacy.ParseRequestValues("", []byte("csrf="+token+"&sid=current"), "utf-8")
	if e != nil {
		t.Fatal(e)
	}
	reply.values = values
	if e := nativeMessageCheckToken(reply, "send", false); e != nil {
		t.Fatal(e)
	}
}
func TestNativeMessageDeleteCSRFSeparatesAbsentAndEmptySystem(t *testing.T) {
	p := nativeMessageTestPage(t)
	p.kind = frontend.MemberMessageDeleteKind
	a := nativeMessageTokenKey(p, "delall")
	empty := ""
	p.systemQuery = &empty
	b := nativeMessageTokenKey(p, "delall")
	zero := "0"
	p.systemQuery = &zero
	c := nativeMessageTokenKey(p, "delall")
	if a == b || a == c || b == c {
		t.Fatal("source null and empty branches share token")
	}
}
func TestNativeMessageTokenPendingAndConsumedNeverReplay(t *testing.T) {
	p := nativeMessageTestPage(t)
	token, e := nativeMessageToken(p, "save", true)
	if e != nil || token == "" {
		t.Fatalf("%s %v", token, e)
	}
	if !p.session.SetString(nativeMessageTokenKey(p, "save")+":pending", "1") {
		t.Fatal("pending set failed")
	}
	if _, e := nativeMessageToken(p, "save", false); e == nil {
		t.Fatal("uncertain write replayed")
	}
	if e := nativeMessageConsumeToken(p, "save"); e != nil {
		t.Fatal(e)
	}
	value, e := nativeMessageToken(p, "save", false)
	if e != nil || value != "" {
		t.Fatalf("%s %v", value, e)
	}
}
func TestNativeMessageRequestRetainsBodyForPasswordContinuation(t *testing.T) {
	body := "action=gomod&content=hello%26world&sid=current"
	r := httptest.NewRequest("POST", "/bbs/messagelist_add.html?siteid=1000", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	values, e := nativeMessageRequest(r)
	if e != nil || values.Form.Get("content").String() != "hello&world" {
		t.Fatalf("%+v %v", values, e)
	}
	bytes, e := io.ReadAll(r.Body)
	if e != nil || string(bytes) != body {
		t.Fatalf("%s %v", bytes, e)
	}
}
func TestNativeMessageRequestRejectsConflictingScopesAndDuplicateFields(t *testing.T) {
	for _, body := range []string{"siteid=2000", "content=a&content=b", "types=2"} {
		r := httptest.NewRequest("POST", "/bbs/messagelist_add.html?siteid=1000&types=0", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if _, e := nativeMessageRequest(r); e == nil {
			t.Fatal(body)
		}
	}
}
func TestNativeMessageBackRetainsCurrentNestedSIDButRejectsForeign(t *testing.T) {
	good := "/myfile.html?siteid=1000&sid=current"
	if _, e := nativeMessageBack(good, "1000", "current"); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{"/myfile.html?siteid=2000", "/myfile.html?siteid=1000&sid=old", "/myfile.aspx?siteid=1000", "https://outside.invalid/myfile.html?siteid=1000", "/myfile.html?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D2000"} {
		if _, e := nativeMessageBack(bad, "1000", "current"); e == nil {
			t.Fatal(bad)
		}
	}
	if _, e := nativeMessageBack("/bbs/book_list.html?siteid=1000&key=literal.aspx", "1000", "current"); e != nil {
		t.Fatal(e)
	}
}
func TestNativeMessageCookieYearClampsLeapDayLikeCLR(t *testing.T) {
	now := time.Date(2024, 2, 29, 12, 3, 4, 5, legacy.Shanghai())
	got, e := nativeMessageYearExpiry(now)
	if e != nil || got.Year() != 2025 || got.Month() != 2 || got.Day() != 28 || got.Hour() != 12 || got.Nanosecond() != 5 {
		t.Fatalf("%v %v", got, e)
	}
	if _, e := nativeMessageYearExpiry(time.Date(9999, 1, 1, 0, 0, 0, 0, legacy.Shanghai())); e == nil {
		t.Fatal("DateTime overflow admitted")
	}
}
