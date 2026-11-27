package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
)

func bookRepliesV4Navigation(state NativeAccountState) *NativeAccountNavigation {
	nav := &NativeAccountNavigation{State: state, LoginURL: LoginPath + "?siteid=1000", RegistrationPendingReason: "No registration capability"}
	if state == NativeAccountMember {
		nav.MyFileURL, nav.LogoutURL = MyFilePath+"?siteid=1000", LogoutPath+"?siteid=1000"
	}
	return nav
}

func bookRepliesV4ShownFixture(success bool) BookRepliesView {
	view := bookRepliesSubmitFixture()
	view.ListPresentation = BookRepliesListShown
	view.ReplyForm.ShowAjax = true
	if success {
		view.Success = bookRepliesSuccessFixture(BookRepliesPath).Success
		view.ReplyForm.Message = ""
	} else {
		view.Message = "Actual INFO failure"
	}
	return view
}

func bookRepliesV4ActionFixture() BookRepliesView {
	view := bookRepliesSuccessFixture(BookRepliesPath)
	view.Success.Kind, view.Success.ContinueURL, view.Success.RefreshSeconds = BookRepliesActionReward, "", 0
	view.Success.Message = "Actual completed daily action reward: 23 money and 19 experience"
	return view
}

func bookRepliesV4PasswordFixture(state BookRepliesPasswordState) BookRepliesView {
	view := bookRepliesSuccessFixture(BookRepliesPath)
	submit := bookRepliesSubmitFixture()
	view.Success, view.SID = nil, submit.SID
	view.Navigation = bookRepliesV4Navigation(NativeAccountMember)
	view.PasswordPrompt = &BookRepliesPasswordPrompt{
		State: state, Message: "Actual password gate message",
		MemberPasswordPrompt: MemberPasswordPrompt{FormActionURL: BookRepliesPath, ClientIP: "127.0.0.1", ShowDisableHint: true},
	}
	for _, key := range []string{"action", "id", "siteid", "lpage", "classid", "reply", "replyid", "touserid", "sid", "csrf"} {
		view.PasswordPrompt.HiddenFields = append(view.PasswordPrompt.HiddenFields, NativeHiddenField{Name: key, Value: submit.ReplyForm.Hidden[key]})
	}
	return view
}

func TestBookRepliesV4Slot47SuccessAndFailureKeepFullOriginalListAndForm(t *testing.T) {
	for _, success := range []bool{false, true} {
		for _, custom := range []bool{false, true} {
			view := bookRepliesV4ShownFixture(success)
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			before := CloneBookRepliesView(view)
			output := renderBookRepliesTemplateFixture(t, view)
			doc := bookRepliesOriginalDocument(t, output)
			for _, slot := range []string{"heading", "counts", "top-tools", "write-capability", "records", "pagination"} {
				bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", slot)
			}
			form := bookRepliesOriginalOne(t, doc.slots["body"], "id", "book-replies-form")
			buttons := bookRepliesOriginalNodes(form, func(n *html.Node) bool { return n.Data == "button" && nodeAttr(n, "id") == "submit" })
			if len(buttons) != 1 || nodeAttr(buttons[0], "type") != "submit" || nodeAttr(form, "method") != "post" {
				t.Fatal("slot47 lost the original button or native POST boundary")
			}
			rows := bookRepliesOriginalNodes(doc.slots["body"], func(n *html.Node) bool { return nodeAttr(n, "data-reply-id") != "" })
			if len(rows) != len(view.Rows) || !reflect.DeepEqual(view, before) {
				t.Fatal("slot47 changed rows or mutated producer facts")
			}
			metas := bookRepliesOriginalNodes(doc.head, func(n *html.Node) bool { return n.Data == "meta" && nodeAttr(n, "http-equiv") == "refresh" })
			if success && len(metas) != 1 || !success && len(metas) != 0 {
				t.Fatal("slot47 success/failure refresh ownership changed")
			}
		}
	}
}

func TestBookRepliesV4ShownStillPreflightsAllOriginalReaderFactsAtomically(t *testing.T) {
	for _, mutate := range []func(*BookRepliesView){
		func(v *BookRepliesView) { v.StoredReplyCount = "" },
		func(v *BookRepliesView) { v.Total = -1 },
		func(v *BookRepliesView) { v.Rows[0].Content = &BookViewContent{HTML: "<script>unsafe</script>"} },
		func(v *BookRepliesView) { v.PageSummary = "" },
		func(v *BookRepliesView) { v.ReplyForm.ShowAjax = false },
		func(v *BookRepliesView) { v.ReplyForm.Hidden["csrf"] = "" },
	} {
		for _, success := range []bool{false, true} {
			view := bookRepliesV4ShownFixture(success)
			mutate(&view)
			var body bytes.Buffer
			if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("shown ordinary result leaked before full preflight")
			}
		}
	}
}

func TestBookRepliesV4HiddenINFOFailureDoesNotExposeCapturedReaderDTO(t *testing.T) {
	view := bookRepliesSuccessFixture(BookRepliesPath)
	view.Success, view.Message = nil, "Actual ordinary INFO failure"
	view.Total, view.StoredReplyCount = -7, "captured hidden count"
	view.Rows = []BookRepliesRow{{BookViewReply: BookViewReply{ID: "captured-hidden-row", Content: &BookViewContent{HTML: "<script>hidden reader DTO</script>"}}}}
	before := CloneBookRepliesView(view)
	output := renderBookRepliesTemplateFixture(t, view)
	if !strings.Contains(output, view.Message) || strings.Contains(output, "captured-hidden") ||
		strings.Contains(output, "http-equiv=\"refresh\"") || strings.Contains(output, "book-replies-form") || !reflect.DeepEqual(view, before) {
		t.Fatal("hidden INFO failure lost tip, exposed hidden DTO, or invented a refresh")
	}
	view.Message = ""
	var body bytes.Buffer
	if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
		t.Fatal("hidden INFO failure accepts no actual INFO")
	}
}

func TestBookRepliesV4Action2IsStandaloneOriginalTipWithoutTimer(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := bookRepliesV4ActionFixture()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
		}
		before := CloneBookRepliesView(view)
		output := renderBookRepliesTemplateFixture(t, view)
		doc := bookRepliesOriginalDocument(t, output)
		title := bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", "action-title")
		tip := bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", "action-success")
		home := bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", "home")
		if !nodeClass(title, "subtitle") || !nodeClass(tip, "tip") || !nodeClass(home, "btBox") ||
			bookRepliesNodeText(tip) != view.Success.Message {
			t.Fatal("Action2 changed the original independent ShowTipInfo layout")
		}
		homeNavs := bookRepliesOriginalNodes(home, func(n *html.Node) bool { return n.Data == "nav" && nodeClass(n, "bt1") })
		homeLinks := bookRepliesOriginalNodes(home, func(n *html.Node) bool { return n.Data == "a" })
		if len(homeNavs) != 1 || len(homeLinks) != 1 || homeLinks[0].Parent != homeNavs[0] || len(homeLinks[0].Attr) != 1 {
			t.Fatal("Action2 lost its original single bt1 home anchor")
		}
		homeURL, err := url.Parse(nodeAttr(homeLinks[0], "href"))
		if err != nil || homeURL.Scheme != "" || homeURL.Host != "" || homeURL.User != nil || homeURL.Opaque != "" ||
			homeURL.Path != HomepagePath || homeURL.RawPath != "" || homeURL.Fragment != "" {
			t.Fatal("Action2 changed its native home destination")
		}
		homeQuery, err := url.ParseQuery(homeURL.RawQuery)
		if err != nil || len(homeQuery) != 2 || len(homeQuery["siteid"]) != 1 || len(homeQuery["sid"]) != 1 ||
			homeQuery.Get("siteid") != view.SiteID || homeQuery.Get("sid") != view.SID {
			t.Fatal("Action2 changed its original home context")
		}
		for _, marker := range []string{"http-equiv=\"refresh\"", "setInterval", "book-replies-form", "data-replies-slot=\"records\"", "data-replies-slot=\"success\"", "data-replies-slot=\"return\""} {
			if strings.Contains(output, marker) {
				t.Fatal("Action2 acquired an ordinary tail, continuation, timer or list")
			}
		}
		if !reflect.DeepEqual(view, before) {
			t.Fatal("Action2 mutated backend task completion evidence")
		}
	}
}

func TestBookRepliesV4Action2GETLoadsOnceAndPOSTSubmitsOnce(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		service := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesV4ActionFixture(), SetCookies: []string{"probe=1; Path=/; HttpOnly"}}}
		front, _ := NewBookRepliesFrontend(service)
		router := gin.New()
		if err := front.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, BookRepliesPath+"?action=add", nil))
		if w.Code != http.StatusOK || w.Header().Get("Set-Cookie") == "" || w.Header().Get("Location") != "" ||
			!strings.Contains(w.Body.String(), "data-replies-slot=\"action-success\"") ||
			method == http.MethodGet && (service.loads != 1 || service.submits != 0) ||
			method == http.MethodPost && (service.loads != 0 || service.submits != 1) {
			t.Fatal("Action2 typed result was rejected or GET invoked a write service")
		}
	}
}

func TestBookRepliesV4KindsAndPresentationRejectInvalidMixturesAtomically(t *testing.T) {
	cases := map[string]func(*BookRepliesView){
		"no-kind":            func(v *BookRepliesView) { v.Success.Kind = "" },
		"unknown-kind":       func(v *BookRepliesView) { v.Success.Kind = "UNKNOWN" },
		"no-visibility":      func(v *BookRepliesView) { v.ListPresentation = "" },
		"unknown-visibility": func(v *BookRepliesView) { v.ListPresentation = "AUTO" },
		"action-timer":       func(v *BookRepliesView) { *v = bookRepliesV4ActionFixture(); v.Success.RefreshSeconds = 4 },
		"action-continuation": func(v *BookRepliesView) {
			target := v.Success.ContinueURL
			*v = bookRepliesV4ActionFixture()
			v.Success.ContinueURL = target
		},
		"action-list": func(v *BookRepliesView) {
			*v = bookRepliesV4ShownFixture(true)
			v.Success.Kind, v.Success.ContinueURL, v.Success.RefreshSeconds = BookRepliesActionReward, "", 0
		},
		"success-plus-info": func(v *BookRepliesView) { v.Message = "INFO" },
		"success-plus-password": func(v *BookRepliesView) {
			v.PasswordPrompt = bookRepliesV4PasswordFixture(BookRepliesPasswordRequired).PasswordPrompt
		},
		"nonready-hidden": func(v *BookRepliesView) { v.Success = nil; v.Outcome, v.Message = BookViewDenied, "Denied" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesSuccessFixture(BookRepliesPath)
			mutate(&view)
			service := &bookRepliesSubmitStub{result: BookRepliesResult{Status: http.StatusOK, View: view, SetCookies: []string{"probe=1; Path=/"}}}
			front, _ := NewBookRepliesFrontend(service)
			router := gin.New()
			if err := front.RegisterNativeRoutes(router); err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, BookRepliesPath, nil))
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" ||
				strings.Contains(w.Body.String(), "data-replies-slot=\"success\"") || strings.Contains(w.Body.String(), "http-equiv=\"refresh\"") {
				t.Fatal("invalid typed result committed cookies, tip or refresh")
			}
		})
	}
}

func TestBookRepliesV4PasswordRequiredRejectedPreserveOriginalEmptyControl(t *testing.T) {
	for _, state := range []BookRepliesPasswordState{BookRepliesPasswordRequired, BookRepliesPasswordRejected} {
		for _, custom := range []bool{false, true} {
			view := bookRepliesV4PasswordFixture(state)
			if custom {
				view.CustomLayout = &NativePageLayout{Template: fixtureMyFileLayout()}
			}
			before := CloneBookRepliesView(view)
			output := renderBookRepliesTemplateFixture(t, view)
			doc := bookRepliesOriginalDocument(t, output)
			prompt := bookRepliesOriginalOne(t, doc.slots["body"], "data-replies-slot", "password-prompt")
			input := bookRepliesOriginalNodes(prompt, func(n *html.Node) bool { return n.Data == "input" && nodeAttr(n, "name") == "needpassword" })
			if len(input) != 1 || nodeAttr(input[0], "type") != "password" || nodeAttr(input[0], "value") != "" || !nodeClass(input[0], "txt") ||
				nodeAttr(prompt, "data-password-state") != string(state) || !strings.Contains(output, view.PasswordPrompt.ClientIP) ||
				strings.Contains(output, "book-replies-form") || strings.Contains(output, "http-equiv=\"refresh\"") || !reflect.DeepEqual(view, before) {
				t.Fatal("password gate lost original controls or leaked another lifecycle")
			}
			hidden := bookRepliesOriginalNodes(prompt, func(n *html.Node) bool { return n.Data == "input" && nodeAttr(n, "type") == "hidden" })
			if len(hidden) != 10 {
				t.Fatal("password prompt context is missing or reflects suspended submission controls")
			}
			clone := CloneBookRepliesView(view)
			clone.PasswordPrompt.HiddenFields[0].Value = "changed"
			clone.PasswordPrompt.Message = "changed"
			if reflect.DeepEqual(clone.PasswordPrompt, view.PasswordPrompt) || view.PasswordPrompt.HiddenFields[0].Value == "changed" {
				t.Fatal("password clone aliases the producer hidden context")
			}
		}
	}
}

func TestBookRepliesV4PasswordRejectsUnsafeContextAndMixedStateAtomically(t *testing.T) {
	cases := map[string]func(*BookRepliesView){
		"guest":            func(v *BookRepliesView) { v.Navigation = bookRepliesV4Navigation(NativeAccountGuest) },
		"missing-identity": func(v *BookRepliesView) { v.Navigation = nil },
		"missing-csrf":     func(v *BookRepliesView) { v.PasswordPrompt.HiddenFields = v.PasswordPrompt.HiddenFields[:9] },
		"empty-csrf":       func(v *BookRepliesView) { v.PasswordPrompt.HiddenFields[9].Value = "" },
		"wrong-post":       func(v *BookRepliesView) { v.PasswordPrompt.HiddenFields[1].Value = "102" },
		"empty-ip":         func(v *BookRepliesView) { v.PasswordPrompt.ClientIP = "" },
		"unsafe-ip":        func(v *BookRepliesView) { v.PasswordPrompt.ClientIP = "127.0.0.1\x00" },
		"unknown-state":    func(v *BookRepliesView) { v.PasswordPrompt.State = "GRANTED" },
		"shown-list":       func(v *BookRepliesView) { v.ListPresentation = BookRepliesListShown },
		"live-form":        func(v *BookRepliesView) { v.ReplyForm = bookRepliesSubmitFixture().ReplyForm },
		"password-query":   func(v *BookRepliesView) { v.PasswordPrompt.FormActionURL += "?needpassword=private" },
		"duplicate-context": func(v *BookRepliesView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, v.PasswordPrompt.HiddenFields[0])
		},
	}
	for _, key := range []string{"needpassword", "password", "logpass", "n", "secret", "content", "face", "sendmsg", "return", "backurl", "csrf-other"} {
		key := key
		cases["hidden-"+key] = func(v *BookRepliesView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: key, Value: "private"})
		}
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			view := bookRepliesV4PasswordFixture(BookRepliesPasswordRequired)
			mutate(&view)
			var body bytes.Buffer
			if err := RenderBookReplies(&body, view); err == nil || body.Len() != 0 {
				t.Fatal("unsafe password prompt leaked a partial page or credentials")
			}
		})
	}
}

func TestBookRepliesV4AnonymousEmptySIDRequiresExplicitGuestAndCSRF(t *testing.T) {
	view := bookRepliesSubmitFixture()
	view.SID, view.ReplyForm.Hidden["sid"], view.ReplyForm.Anonymous = "", "", true
	view.Navigation = bookRepliesV4Navigation(NativeAccountGuest)
	before := CloneBookRepliesView(view)
	output := renderBookRepliesTemplateFixture(t, view)
	if !strings.Contains(output, "name=\"sid\" value=\"\"") || !strings.Contains(output, "name=\"csrf\" value=\"real-service-token\"") || !reflect.DeepEqual(view, before) {
		t.Fatal("explicit anonymous form manufactured identity or lost real CSRF")
	}
	for _, mutate := range []func(*BookRepliesView){
		func(v *BookRepliesView) { v.ReplyForm.Anonymous = false },
		func(v *BookRepliesView) { v.Navigation = nil },
		func(v *BookRepliesView) { v.Navigation = bookRepliesV4Navigation(NativeAccountMember) },
		func(v *BookRepliesView) { v.ReplyForm.Hidden["csrf"] = "" },
		func(v *BookRepliesView) {
			v.SID, v.ReplyForm.Hidden["sid"] = "fabricated-guest-sid", "fabricated-guest-sid"
		},
		func(v *BookRepliesView) { delete(v.ReplyForm.Hidden, "sid") },
	} {
		candidate := CloneBookRepliesView(view)
		mutate(&candidate)
		var body bytes.Buffer
		if err := RenderBookReplies(&body, candidate); err == nil || body.Len() != 0 {
			t.Fatal("anonymous seam weakened member, guest identity, hidden context or CSRF admission")
		}
	}
}

type bookRepliesV4RequestStub struct {
	result         BookRepliesResult
	request        *http.Request
	body           string
	loads, submits int
}

func (s *bookRepliesV4RequestStub) LoadBookRepliesPage(_ context.Context, r *http.Request) (BookRepliesResult, error) {
	s.loads++
	s.request = r
	return s.result, nil
}

func (s *bookRepliesV4RequestStub) SubmitBookRepliesPage(_ context.Context, r *http.Request) (BookRepliesResult, error) {
	s.submits++
	s.request = r
	body, err := io.ReadAll(r.Body)
	s.body = string(body)
	return s.result, err
}

func TestBookRepliesV4RequestAndPasswordBodyCookieCommitStayAtomic(t *testing.T) {
	for _, invalid := range []string{"", "cookie", "layout", "prompt"} {
		service := &bookRepliesV4RequestStub{result: BookRepliesResult{Status: http.StatusOK, View: bookRepliesV4PasswordFixture(BookRepliesPasswordRejected), SetCookies: []string{"gate=actual; Path=/; HttpOnly"}}}
		switch invalid {
		case "cookie":
			service.result.SetCookies = []string{"bad\r\nHeader: value"}
		case "layout":
			service.result.View.CustomLayout = &NativePageLayout{Template: "<main>partial</main>"}
		case "prompt":
			service.result.View.PasswordPrompt.HiddenFields[9].Value = ""
		}
		front, _ := NewBookRepliesFrontend(service)
		router := gin.New()
		if err := front.RegisterNativeRoutes(router); err != nil {
			t.Fatal(err)
		}
		input := "action=add&needpassword=actual-password&secret=actual-secret&content=actual-body&face=smile&sendmsg=1"
		request := httptest.NewRequest(http.MethodPost, BookRepliesPath+"?id=101&siteid=1000&classid=9", strings.NewReader(input))
		request.Header.Set("Cookie", "actual-session=bound")
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		if service.request != request || service.body != input || service.request.Header.Get("Cookie") != "actual-session=bound" || service.loads != 0 || service.submits != 1 {
			t.Fatal("frontend parsed, replaced or replayed the backend-bound request")
		}
		if invalid == "" {
			if w.Code != http.StatusOK || w.Header().Get("Set-Cookie") == "" || !strings.Contains(w.Body.String(), "data-replies-slot=\"password-prompt\"") {
				t.Fatal("valid password prompt did not commit its body and cookie together")
			}
		} else if w.Code != http.StatusServiceUnavailable || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Location") != "" ||
			strings.Contains(w.Body.String(), "data-replies-slot=\"password-prompt\"") {
			t.Fatal("failed password preflight committed body, cookie or redirect")
		}
		if strings.Contains(w.Body.String(), "actual-password") || strings.Contains(w.Body.String(), "actual-secret") || strings.Contains(w.Body.String(), "actual-body") {
			t.Fatal("suspended request data was reflected into the password page")
		}
	}
}
