package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func bookRepliesSuccessFixture(target string) BookRepliesView {
	base := bookRepliesTemplateFixture()
	return BookRepliesView{
		PageContext: base.PageContext, Outcome: BookViewReady, PostID: base.PostID, PostTitle: base.PostTitle,
		ClassName: base.ClassName, OriginalQueryURL: base.OriginalQueryURL, ReturnLinks: base.ReturnLinks,
		ListPresentation: BookRepliesListHidden,
		Success: &BookRepliesSuccess{
			Kind:    BookRepliesSubmitted,
			Message: "\u56de\u590d\u6210\u529f\uff01 \u5ba1\u6838\u540e\u663e\u793a\uff01 \u83b7\u5f97QA\u5e01:7,\u7ecf\u9a8c:11\u3002",
			ContinueURL: target + "?" + url.Values{"siteid": {base.SiteID}, "classid": {base.ClassID},
				"id": {base.PostID}, "lpage": {"3"}, "return": {base.OriginalQueryURL}}.Encode(),
			RefreshSeconds: 4,
		},
	}
}

func TestBookRepliesSuccessOriginalTerminalNeedsNoReaderFacts(t *testing.T) {
	for _, target := range []string{BookViewPath, BookRepliesPath} {
		for _, custom := range []bool{false, true} {
			view := bookRepliesSuccessFixture(target)
			view.Header = fixtureNativeHeader()
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			before := CloneBookRepliesView(view)
			output := renderBookRepliesTemplateFixture(t, view)
			doc := bookRepliesOriginalDocument(t, output)
			message := bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", "success")
			if !nodeClass(message, "tip") || strings.Contains(output, "kl-native-card") ||
				!strings.Contains(bookRepliesNodeText(message), view.Success.Message) {
				t.Fatal("actual success reward/audit text lost its original terminal tip")
			}
			bold := bookRepliesOriginalNodes(message, func(n *html.Node) bool { return n.Data == "b" })
			if len(bold) != 2 || bookRepliesNodeText(bold[0]) != "\u56de\u590d\u6210\u529f\uff01" ||
				bookRepliesNodeText(bold[1]) != "\u5ba1\u6838\u540e\u663e\u793a\uff01" {
				t.Fatal("original success/audit bold emphasis changed")
			}
			metas := bookRepliesOriginalNodes(doc.head, func(n *html.Node) bool { return n.Data == "meta" && nodeAttr(n, "http-equiv") == "refresh" })
			if len(metas) != 1 || metas[0].Parent != doc.head || nodeAttr(metas[0], "content") != "4;url="+view.Success.ContinueURL {
				t.Fatal("owned validated HTML refresh is missing, duplicated or not four seconds")
			}
			for _, slot := range []string{"top-tools", "write-capability", "records", "pagination", "heading", "counts"} {
				if strings.Contains(output, `data-replies-slot="`+slot+`"`) {
					t.Fatalf("terminal success emitted UI-hidden list/form slot %s", slot)
				}
			}
			if !reflect.DeepEqual(view, before) {
				t.Fatal("terminal projection mutated real context or success")
			}
		}
	}
}

func TestBookRepliesSuccessIgnoresCapturedReaderFactsWithoutInventingThem(t *testing.T) {
	view := bookRepliesSuccessFixture(BookRepliesPath)
	view.Rows = []BookRepliesRow{{BookViewReply: BookViewReply{ID: "captured-but-not-rendered", Content: &BookViewContent{HTML: "<script>not-rendered</script>"}}}}
	view.Total, view.StoredReplyCount, view.PageSummary = -1, "not-a-read", "not-a-read"
	before := CloneBookRepliesView(view)
	output := renderBookRepliesTemplateFixture(t, view)
	if strings.Contains(output, "captured-but-not-rendered") || strings.Contains(output, "not-a-read") || !reflect.DeepEqual(view, before) {
		t.Fatal("terminal success exposed or mutated UI-hidden reader facts")
	}
	view.Success, view.ReplyPendingReason = nil, "Not writable"
	var body bytes.Buffer
	if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("terminal extension weakened ordinary ready reader safeguards")
	}
}

func TestBookRepliesSuccessRejectsBadTerminalAndContinuationAtomically(t *testing.T) {
	cases := map[string]func(*BookRepliesView){
		"three-second-wml": func(v *BookRepliesView) { v.Success.RefreshSeconds = 3 },
		"zero-delay":       func(v *BookRepliesView) { v.Success.RefreshSeconds = 0 },
		"arbitrary-delay":  func(v *BookRepliesView) { v.Success.RefreshSeconds = 5 },
		"empty-message":    func(v *BookRepliesView) { v.Success.Message = "" },
		"bad-text":         func(v *BookRepliesView) { v.Success.Message = "success\x00private" },
		"non-ready":        func(v *BookRepliesView) { v.Outcome = BookViewPending },
		"live-form":        func(v *BookRepliesView) { v.ReplyForm = bookRepliesSubmitFixture().ReplyForm },
		"pending-form":     func(v *BookRepliesView) { v.ReplyPendingReason = "Still pending" },
		"missing-class":    func(v *BookRepliesView) { v.ClassID = "" },
		"missing-post":     func(v *BookRepliesView) { v.PostID = "" },
		"missing-query":    func(v *BookRepliesView) { v.OriginalQueryURL = "" },
		"missing-return":   func(v *BookRepliesView) { v.ReturnLinks = nil },
		"unsafe-fragment":  func(v *BookRepliesView) { v.TopAd = &BookListFragment{Template: "<script>unsafe</script>"} },
		"external":         func(v *BookRepliesView) { v.Success.ContinueURL = "https://example.test" + v.Success.ContinueURL },
		"fragment":         func(v *BookRepliesView) { v.Success.ContinueURL += "#private" },
		"extra-action":     func(v *BookRepliesView) { v.Success.ContinueURL += "&action=add" },
		"private-sid":      func(v *BookRepliesView) { v.Success.ContinueURL += "&sid=private" },
		"duplicate-id":     func(v *BookRepliesView) { v.Success.ContinueURL += "&id=101" },
		"other-site": func(v *BookRepliesView) {
			v.Success.ContinueURL = strings.Replace(v.Success.ContinueURL, "siteid=1000", "siteid=1001", 1)
		},
		"other-class": func(v *BookRepliesView) {
			v.Success.ContinueURL = strings.Replace(v.Success.ContinueURL, "classid=9", "classid=10", 1)
		},
		"other-post": func(v *BookRepliesView) {
			v.Success.ContinueURL = strings.Replace(v.Success.ContinueURL, "id=101", "id=102", 1)
		},
		"other-lpage": func(v *BookRepliesView) {
			v.Success.ContinueURL = strings.Replace(v.Success.ContinueURL, "lpage=3", "lpage=4", 1)
		},
		"other-query": func(v *BookRepliesView) {
			v.Success.ContinueURL = strings.Replace(v.Success.ContinueURL, "key%3Dtest", "key%3Dchanged", 1)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesSuccessFixture(BookRepliesPath)
			mutate(&view)
			var body bytes.Buffer
			if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("invalid terminal leaked a partial page, refresh or write form")
			}
		})
	}
}

func TestBookRepliesSuccessMessageStaysInertAndCloneIndependent(t *testing.T) {
	view := bookRepliesSuccessFixture(BookRepliesPath)
	view.Success.Message = `<script>alert(1)</script> real backend reward 17`
	clone := CloneBookRepliesView(view)
	clone.Success.Message = "changed"
	if view.Success.Message == clone.Success.Message || view.Success == clone.Success {
		t.Fatal("success pointer was aliased across clone")
	}
	output := renderBookRepliesTemplateFixture(t, view)
	if strings.Contains(output, `<script>alert(1)</script>`) || !strings.Contains(output, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("success message became trusted HTML")
	}
	for _, message := range []string{"\u56de\u590d\u6210\u529f\uff01 \u83b7\u5f97QA:0\u3002", "unknown supplied language text"} {
		parts := bookRepliesOriginalSuccessText(message, "0")
		if parts.Lead+parts.Gap+parts.Audit+parts.Detail != message {
			t.Fatal("success typography invented or normalized backend wording")
		}
	}
}

func TestNativeBookRepliesSuccessPostKeepsBodyCookiesAndSingleSubmit(t *testing.T) {
	service := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesSuccessFixture(BookRepliesPath), SetCookies: []string{"probe=1; Path=/; HttpOnly"}}}
	front, _ := NewBookRepliesFrontend(service)
	router := gin.New()
	if err := front.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookRepliesPath, strings.NewReader("action=add&content=actual")))
	if w.Code != http.StatusOK || w.Header().Get("Location") != "" || w.Header().Get("Set-Cookie") == "" ||
		!strings.Contains(w.Body.String(), `data-replies-slot="success"`) || service.loads != 0 || service.submits != 1 {
		t.Fatal("success swallowed original body, cookies, or executed an extra read lifecycle")
	}
}

func TestNativeBookRepliesSuccessFailuresKeepCookieAndBodyAtomicity(t *testing.T) {
	for _, failure := range []string{"get-success", "bad-message", "bad-cookie", "redirect-with-success", "bad-layout", "duplicate-refresh"} {
		t.Run(failure, func(t *testing.T) {
			service := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesSuccessFixture(BookRepliesPath), SetCookies: []string{"probe=1; Path=/"}}}
			method := http.MethodPost
			switch failure {
			case "get-success":
				method = http.MethodGet
			case "bad-message":
				service.result.View.Success.Message = ""
			case "bad-cookie":
				service.result.SetCookies = []string{"invalid\r\nHeader: value"}
			case "redirect-with-success":
				service.result.Status, service.result.RedirectURL = http.StatusSeeOther, "/wapindex.html?siteid=1000"
			case "bad-layout":
				service.result.View.CustomLayout = &NativePageLayout{Template: "<main>partial</main>"}
			case "duplicate-refresh":
				service.result.View.CustomLayout = &NativePageLayout{Template: strings.Replace(fixtureMyFileLayout(), "</head>", `<meta http-equiv="refresh" content="1;url=/admin/index.html"></head>`, 1)}
			}
			front, _ := NewBookRepliesFrontend(service)
			router := gin.New()
			if err := front.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, BookRepliesPath, nil))
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" ||
				strings.Contains(w.Body.String(), `data-replies-slot="success"`) || strings.Contains(w.Body.String(), `http-equiv="refresh"`) {
				t.Fatal("failed terminal committed cookie, redirect, refresh or partial success")
			}
		})
	}
}
