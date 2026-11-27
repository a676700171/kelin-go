package httpapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeMessageTestContinuation(t *testing.T) (nativeMessagePage, string, nativeMessageContinuation) {
	t.Helper()
	p := nativeMessageTestPage(t)
	nonce := strings.Repeat("a", 64)
	draft := nativeMessageContinuation{Path: frontend.MemberMessageComposePath, Method: http.MethodPost, RawQuery: "siteid=1000&id=7&toid=9", SiteID: "1000", ClassID: "0", SID: "current", CSRF: "secret", Actor: 1001, Values: legacy.RequestValues{Query: legacy.Values{{Name: legacy.TextFromString("siteid"), Value: legacy.TextFromString("1000")}, {Name: legacy.TextFromString("id"), Value: legacy.TextFromString("7")}}, Form: legacy.Values{{Name: legacy.TextFromString("action"), Value: legacy.TextFromString("gomod")}, {Name: legacy.TextFromString("content"), Value: legacy.Text{0xd800, 0, 0xdc00}}, {Name: legacy.TextFromString("csrf"), Value: legacy.TextFromString("original-send-token")}}}}
	encoded, e := json.Marshal(draft)
	if e != nil || !p.session.SetString(nativeMessageContinuationKey(nonce), string(encoded)) {
		t.Fatal(e)
	}
	return p, nonce, draft
}

func TestNativeMessageContinuationRestoresOriginalUTF16AndQueryID(t *testing.T) {
	p, nonce, draft := nativeMessageTestContinuation(t)
	form := url.Values{"action": {"resume"}, "continuation": {nonce}, "siteid": {"1000"}, "classid": {"0"}, "sid": {"current"}, "csrf": {"secret"}, "needpassword": {"actual-password"}}
	r := httptest.NewRequest(http.MethodPost, frontend.MemberMessageComposePath, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var e error
	p.values, e = nativeMessageRequest(r)
	if e != nil {
		t.Fatal(e)
	}
	if e := nativeMessageRestoreContinuation(r, &p); e != nil {
		t.Fatal(e)
	}
	if r.URL.RawQuery != draft.RawQuery || !slices.Equal(p.values.Form.Get("content"), draft.Values.Form.Get("content")) || p.values.Query.Get("id").String() != "7" || p.values.Form.Get("csrf").String() != "original-send-token" || p.values.Form.Get("needpassword").String() != "actual-password" {
		t.Fatal("draft was recaptured from the password form")
	}
	if e := nativeMessageConsumeContinuation(&p); e != nil {
		t.Fatal(e)
	}
	p.values, e = legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
	if e != nil {
		t.Fatal(e)
	}
	r = httptest.NewRequest(http.MethodPost, frontend.MemberMessageComposePath, nil)
	if e := nativeMessageRestoreContinuation(r, &p); e == nil {
		t.Fatal("one-use granted continuation replayed")
	}
}

func TestNativeMessageContinuationRejectsBodyScopeAndQueryTampering(t *testing.T) {
	for _, change := range []string{"wrong-csrf", "wrong-site", "foreign-path", "query", "body-id", "unknown-nonce"} {
		t.Run(change, func(t *testing.T) {
			p, nonce, _ := nativeMessageTestContinuation(t)
			form := url.Values{"action": {"resume"}, "continuation": {nonce}, "siteid": {"1000"}, "classid": {"0"}, "sid": {"current"}, "csrf": {"secret"}, "needpassword": {"pw"}}
			path := frontend.MemberMessageComposePath
			switch change {
			case "wrong-csrf":
				form.Set("csrf", "wrong")
			case "wrong-site":
				form.Set("siteid", "2000")
			case "foreign-path":
				path = frontend.MemberMessageDeletePath
			case "query":
				path += "?id=99"
			case "body-id":
				form.Set("id", "99")
			case "unknown-nonce":
				form.Set("continuation", strings.Repeat("b", 64))
			}
			r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			var e error
			p.values, e = nativeMessageRequest(r)
			if e != nil {
				t.Fatal(e)
			}
			if e := nativeMessageRestoreContinuation(r, &p); e == nil {
				t.Fatal("tampering admitted")
			}
		})
	}
}

func TestNativeMessagePasswordDraftExcludesAllPasswordUnits(t *testing.T) {
	query, e := nativeMessageDraftQuery("id=%u0037&NeedPassword=%uD800&key=literal&continuation=bad")
	if e != nil || query != "id=%u0037&key=literal" {
		t.Fatalf("%s %v", query, e)
	}
	values := legacy.Values{{Name: legacy.TextFromString("needpassword"), Value: legacy.Text{0xd800}}, {Name: legacy.TextFromString("content"), Value: legacy.Text{0xdc00}}}
	filtered := nativeMessageWithoutPassword(values)
	if len(filtered) != 1 || !slices.Equal(filtered[0].Value, legacy.Text{0xdc00}) {
		t.Fatal("draft lost original content or stored password")
	}
}

func TestNativeMessageShowTimeKeepsOriginalOddBoundaries(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, legacy.Shanghai())
	for _, item := range []struct {
		date time.Time
		want string
	}{{now.Add(10 * time.Second), "-10\u79d2\u524d"}, {now.Add(-30 * time.Second), "30\u79d2\u524d"}, {now.Add(-time.Minute), "1\u5206\u949f\u524d"}, {now.Add(-time.Hour), "\u4eca\u5929 \u4e0a\u5348"}, {now.AddDate(0, 0, -1), "\u6628\u5929 \u4e2d\u5348"}, {now.AddDate(0, 0, -2), "\u524d\u592911\u670815\u65e5"}, {now.AddDate(0, 0, -3), "11\u670814\u65e5"}} {
		date, e := legacy.CLRBusinessDateTime(item.date, 0)
		if e != nil {
			t.Fatal(e)
		}
		got, e := nativeMessageShowTime(now, date)
		if e != nil || got != item.want {
			t.Fatalf("%s got %q want %q (%v)", item.date, got, item.want, e)
		}
	}
}

func TestNativeMessageHeadImgProducerPreservesOriginalBranches(t *testing.T) {
	for _, item := range []struct{ head, want string }{{"", "/bbs/head/64.gif"}, {"1.gif", "/bbs/head/1.gif"}, {"upload/head.jpg", "/upload/head.jpg"}, {"http://qzapp.qlogo.cn/a", "http://qzapp.qlogo.cn/a"}, {"/leading.jpg", "//leading.jpg"}} {
		if got := nativeMessageHeadImgURL(legacy.TextFromString(item.head)); got != item.want {
			t.Fatalf("%s %s", item.head, got)
		}
	}
}

func TestNativeMessagePaginationKeepsZeroAndLastPageSourceLinks(t *testing.T) {
	p := nativeMessageTestPage(t)
	pageURL := nativeMessageURL(p, frontend.MemberMessageListPath, url.Values{"gettotal": {"0"}})
	got, e := nativeMessagePagination(p, 0, 10, 1, pageURL)
	if e != nil {
		t.Fatal(e)
	}
	if got.Page != "0" || got.Pages != "0" || got.Jump.Value != "1" || len(got.Links) != 9 || got.Links[0].Label != "-7" || got.Links[7].Label != "0" || got.Links[8].Kind != "next" {
		t.Fatalf("original zero-total group was normalized: %+v", got)
	}
	got, e = nativeMessagePagination(p, 81, 10, 9, pageURL)
	if e != nil {
		t.Fatal(e)
	}
	if got.Page != "9" || got.Jump.Value != "10" || got.Links[len(got.Links)-1].Kind != "next" || !strings.Contains(got.Links[len(got.Links)-1].URL, "page=10") {
		t.Fatal("last-page next disabled")
	}
}

func TestNativeMessageTaskTerminalRejectsUnconfirmedReceipts(t *testing.T) {
	p := nativeMessageTestPage(t)
	sent := auth.NativeMemberMessageSendResult{TaskCompleted: true, Sent: 1, Message: "task", Receipts: []auth.NativeMemberMessageReceipt{{Attempted: true, Confirmed: true}}}
	if _, e := nativeMessageTaskTerminal(p, sent); e == nil {
		t.Fatal("task completion without actual readback accepted")
	}
}
