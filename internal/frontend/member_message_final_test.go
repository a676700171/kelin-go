package frontend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

func memberMessageFinalDiagnostic(info string) MemberMessageView {
	view := MemberMessageTestCompose()
	view.Outcome = MemberMessageSourceError
	view.Message = "Actual original INFO text"
	view.Diagnostic = &MemberMessageDiagnostic{Operation: "send", Info: info, HTML: "Actual driver &lt;error&gt;\r<br/>", Placement: "before-info", RetryForbidden: true}
	if info == "OK" {
		view.Compose = nil
		view.Diagnostic.Continue = &MemberMessageLink{Key: "continue", Label: "Actual original Continue", URL: MemberMessageDetailPath + "?siteid=1000&classid=12&id=7"}
	}
	return view
}

func memberMessageFinalListDiagnostic() MemberMessageView {
	view := MemberMessageTestList()
	view.Outcome = MemberMessageSourceError
	view.Diagnostic = &MemberMessageDiagnostic{Operation: "list", HTML: "Actual count driver error", Placement: "after-page"}
	return view
}

type memberMessageFinalMarkedError struct {
	cause    error
	rendered bool
}

func (e *memberMessageFinalMarkedError) Error() string { return e.cause.Error() }
func (e *memberMessageFinalMarkedError) Unwrap() error { return e.cause }
func (e *memberMessageFinalMarkedError) MemberMessageDiagnosticRendered() bool {
	return e != nil && e.rendered
}

func TestMemberMessageFinalActualDoubleClampThroughCountBeforeRowsAndRenderer(t *testing.T) {
	countCalls, beforeCalls := 0, 0
	count := func() int64 { countCalls++; return 0 }
	total, size, requested := count(), int64(10), int64(1)
	dataPage, err := auth.WAPCheckCurrentPage(total, size, requested)
	if err != nil || dataPage != 0 {
		t.Fatal("actual first source clamp is not data page0")
	}
	var view MemberMessageView
	beforeRows := func(actualTotal, actualSize, actualDataPage int64) error {
		beforeCalls++
		// Six-argument GetPageLink independently executes this same clamp.
		pagerPage, err := auth.WAPCheckCurrentPage(actualTotal, actualSize, actualDataPage)
		if err != nil {
			return err
		}
		if actualDataPage != 0 || pagerPage != 1 {
			t.Fatal("second source clamp was normalized away")
		}
		view = memberMessageRemainingPagination("html", pagerPage, 0, actualTotal)
		view.List.RowsState, view.List.EmptyMessage = MemberMessageEmpty, "Actual original null-list tip"
		return nil
	}
	if err := beforeRows(total, size, dataPage); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	p := view.List.Pagination
	if countCalls != 1 || beforeCalls != 1 || p.Page != "1" || p.Pages != "0" || p.Jump.Value != "2" || len(p.Links) != 1 || p.Links[0].Key != "next-2" {
		t.Fatal("actual caller-produced empty pager differs")
	}
	body := out.String()
	if strings.Contains(body, "data-member-message-current=") || strings.Contains(body, "data-member-message-link=\"number-") || strings.Contains(body, "class=\"prev\"") || !strings.Contains(body, "data-member-message-link=\"next-2\"") || !strings.Contains(body, "Actual original null-list tip") {
		t.Fatal("real empty caller manufactured numbers or hid original null tip")
	}
	view = memberMessageRemainingPagination("mobile", 1, 0, 0)
	out.Reset()
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "data-member-message-slot=\"pagination\"") {
		t.Fatal("mobile empty caller invented pager controls")
	}
}

func TestMemberMessageFinalDirectSixArgumentZeroShapeRemainsDistinctFromCaller(t *testing.T) {
	for _, pagerPage := range []int64{0, 1} {
		view := memberMessageRemainingPagination("html", pagerPage, 0, 0)
		if err := MemberMessageValidateView(view); err != nil {
			t.Fatal(err)
		}
		if pagerPage == 0 && len(view.List.Pagination.Links) != 9 || pagerPage == 1 && len(view.List.Pagination.Links) != 1 {
			t.Fatal("two actual six-argument source inputs were conflated")
		}
	}
	view := memberMessageRemainingPagination("html", 1, 0, 0)
	view.List.Pagination.Page = "2"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("caller exception admits arbitrary zero-total pages")
	}
}

func TestMemberMessageFinalSearchStaysBlankWhileRealFilterRemainsInPager(t *testing.T) {
	view := memberMessageRemainingPagination("html", 1, 3, 21)
	filter := "Actual filter & original"
	p := view.List.Pagination
	for i := range p.Jump.HiddenFields {
		if p.Jump.HiddenFields[i].Name == "key" {
			p.Jump.HiddenFields[i].Value = filter
		}
	}
	for i := range p.Links {
		if p.Links[i].URL != "" {
			u, _ := url.Parse(p.Links[i].URL)
			q := u.Query()
			q.Set("key", filter)
			u.RawQuery = q.Encode()
			p.Links[i].URL = u.String()
		}
	}
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	start := strings.Index(body, "<input id=\"message-search-word\"")
	end := strings.Index(body[start:], ">")
	if start < 0 || end < 0 || strings.Contains(body[start:start+end], "value=") || !strings.Contains(body, "name=\"key\" value=\"Actual filter &amp; original\"") {
		t.Fatal("visible search was filled or genuine filter was dropped")
	}
	view.List.Search.Key = "Visible input must not become filter proof"
	if err := MemberMessageValidateView(view); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(p.Links[len(p.Links)-1].URL)
	q := u.Query()
	q.Set("key", "wrong filter")
	u.RawQuery = q.Encode()
	p.Links[len(p.Links)-1].URL = u.String()
	if MemberMessageValidateView(view) == nil {
		t.Fatal("separating visible input weakened actual pager filter guard")
	}
}

func TestMemberMessageFinalReadyDetailHasOnlyOriginalInternalControlsNoGlobalFooter(t *testing.T) {
	view := MemberMessageTestDetail()
	view.ReturnLinks = nil
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if strings.Contains(body, "data-member-message-slot=\"return\"") || !strings.Contains(body, "data-member-message-link=\"delete-current\"") || !strings.Contains(body, "data-member-message-link=\"save\"") {
		t.Fatal("ready detail acquired footer or lost original controls")
	}
	view.ReturnLinks = MemberMessageTestReturns()
	out.Reset()
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "data-member-message-slot=\"return\"") {
		t.Fatal("old fixture return links became an extra original detail footer")
	}
	view.ReturnLinks[0].URL = "/bbs/messagelist.aspx?siteid=1000"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("omitted detail footer bypassed supplied-link validation")
	}
}

func TestMemberMessageFinalNilFooterExceptionIsOnlyReadyDetailAndIsolatedEarlyComposePassword(t *testing.T) {
	for _, outcome := range []MemberMessageOutcome{MemberMessagePasswordRequired, MemberMessagePasswordRejected} {
		view := memberMessageRemainingPassword(MemberMessageComposeKind, outcome)
		view.ReturnLinks = nil
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "data-member-message-slot=\"password-form\"") || strings.Contains(out.String(), "data-member-message-slot=\"return\"") {
			t.Fatal("early source prompt manufactured footer")
		}
	}
	for _, view := range []MemberMessageView{MemberMessageTestList(), MemberMessageTestCompose(), memberMessageRemainingReceipt(), memberMessageFinalDiagnostic("OK"), memberMessageRemainingPassword(MemberMessageListKind, MemberMessagePasswordRequired)} {
		view.ReturnLinks = nil
		if MemberMessageValidateView(view) == nil {
			t.Fatal("nil footer exception broadened to unrelated page/outcome")
		}
	}
	view := memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired)
	view.ReturnLinks = nil
	view.Compose = MemberMessageTestCompose().Compose
	if MemberMessageValidateView(view) == nil {
		t.Fatal("early nil footer bypassed prompt isolation")
	}
}

func TestMemberMessageFinalConversationRendersWholeAggregateWithOriginalHTML5ParagraphRepair(t *testing.T) {
	view := MemberMessageTestDetail()
	view.ReturnLinks = nil
	view.Detail.Rows = nil
	view.Detail.ConversationHTML = `<div class="message-chat"><p><span class="usertx userlm"><a href="/bbs/userinfo.html?siteid=1000&amp;touserid=123"><img src="/bbs/head/64.gif" alt="peer"/></a></span><div class="l2">Actual whole converted conversation<span class="date dl">original date</span></div></p></div>`
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, part := range []string{"Actual whole converted conversation", "class=\"usertx userlm\"", "class=\"l2\"", "class=\"date dl\"", "data-member-message-slot=\"reply-form\""} {
		if !strings.Contains(body, part) {
			t.Fatalf("aggregate source slot missing %s", part)
		}
	}
	if strings.Count(body, "class=\"message-chat\"") != 1 || strings.Contains(body, "data-member-message-row=") {
		t.Fatal("aggregate was rebuilt into per-row bubbles")
	}
	if view.Detail.ConversationHTML != `<div class="message-chat"><p><span class="usertx userlm"><a href="/bbs/userinfo.html?siteid=1000&amp;touserid=123"><img src="/bbs/head/64.gif" alt="peer"/></a></span><div class="l2">Actual whole converted conversation<span class="date dl">original date</span></div></p></div>` {
		t.Fatal("aggregate input was mutated")
	}
}

func TestMemberMessageFinalConversationRejectsMixedRowsUnsafeDiscardedMarkupAndCrossIdentity(t *testing.T) {
	for _, source := range []string{`<body><p>discard wrapper</p></body>`, `<script>bad</script>`, `<div onclick="bad">text</div>`, `<form><input name="content"></form>`, `<a href="javascript:bad">text</a>`, `<a href="/bbs/userinfo.html?siteid=1001&amp;touserid=123">peer</a>`, `<a href="/bbs/userinfo.html?siteid=1000&amp;sid=other">peer</a>`, `<span id="member-message-content">slot</span>`, `<p>truncated<span`} {
		view := MemberMessageTestDetail()
		view.Detail.Rows = nil
		view.Detail.ConversationHTML = source
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatal("aggregate stripped an unsafe control or committed partial output")
		}
	}
	view := MemberMessageTestDetail()
	view.Detail.ConversationHTML = "<p>aggregate</p>"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("aggregate mixed with existing per-row collection")
	}
	view.Detail.Rows = []MemberMessageChatRow{}
	if MemberMessageValidateView(view) == nil {
		t.Fatal("aggregate accepted non-nil empty per-row shadow")
	}
	view.Detail.Rows = nil
	view.Detail.RowsState = MemberMessageEmpty
	if MemberMessageValidateView(view) == nil {
		t.Fatal("nonempty aggregate asserted null collection")
	}
}

func TestMemberMessageFinalRawDetailAndReplyIDsArePreservedNotCanonicalizedForHighlight(t *testing.T) {
	view := MemberMessageTestDetail()
	view.ReturnLinks = nil
	view.Detail.ID = "+7"
	view.Detail.Rows = nil
	view.Detail.ConversationHTML = `<div class="message-chat"><div class="l">Source raw +7 is not row7 highlight</div></div>`
	for i := range view.Detail.ReplyForm.HiddenFields {
		if view.Detail.ReplyForm.HiddenFields[i].Name == "toid" {
			view.Detail.ReplyForm.HiddenFields[i].Value = "+7"
		}
	}
	for i := range view.Detail.DeleteLinks {
		u, _ := url.Parse(view.Detail.DeleteLinks[i].URL)
		q := u.Query()
		q.Set("id", "+7")
		u.RawQuery = q.Encode()
		view.Detail.DeleteLinks[i].URL = u.String()
	}
	refresh, _ := url.Parse(view.Detail.RefreshLink.URL)
	refreshQuery := refresh.Query()
	refreshQuery.Set("id", "+7")
	refresh.RawQuery = refreshQuery.Encode()
	view.Detail.RefreshLink.URL = refresh.String()
	u, _ := url.Parse(view.Detail.ViewLinks[0].URL)
	q := u.Query()
	q.Set("id", "+7")
	u.RawQuery = q.Encode()
	view.Detail.ViewLinks[0].URL = u.String()
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `name="toid" value="&#43;7"`) || strings.Contains(out.String(), `class="l2"`) || view.Detail.ID != "+7" {
		t.Fatal("raw query/destination ID was normalized or per-row highlight rebuilt")
	}
	view.Detail.ID = "-7"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("raw ID exception admitted negative selected message")
	}
	view.Detail.ID = "+7"
	view.Detail.PeerID = "0"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("raw ID support falsely enabled uninstalled guest0 target")
	}
}

func TestMemberMessageFinalOriginalLocalNamedAnchorAndFragmentBothSurvive(t *testing.T) {
	content := BookViewContent{HTML: `<a name="source-section"></a><p>text <a href="#source-section">jump</a></p>`}
	got, err := RenderBookViewContent(&content)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `name="source-section"`) || !strings.Contains(string(got), `href="#source-section"`) {
		t.Fatal("source local anchor or real jump was stripped")
	}
	view := MemberMessageTestDetail()
	view.Detail.Rows = nil
	view.Detail.ConversationHTML = content.HTML
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `name="source-section"`) || !strings.Contains(out.String(), `href="#source-section"`) {
		t.Fatal("aggregate lost actual local control")
	}
	for _, source := range []string{`<div name="section">bad</div>`, `<a name="section" href="#section"></a>`, `<a name="section">not source empty anchor</a>`, `<a name="member-message-content"></a>`, `<a name="section"></a><a name="section"></a>`, `<a href="#needpassword">bad</a>`, `<a name="section" onclick="bad"></a>`} {
		if _, err := RenderBookViewContent(&BookViewContent{HTML: source}); err == nil {
			t.Fatal("non-source name/fragment capability admitted")
		}
	}
}

func TestMemberMessageFinalSendSourceErrorBeforeRetainedINFOOrDraftWithoutSQLReceipt(t *testing.T) {
	for _, info := range []string{"OK", "MAX", ""} {
		view := memberMessageFinalDiagnostic(info)
		if info == "" {
			view.Message = ""
		}
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		diagnostic := strings.Index(body, `data-member-message-slot="diagnostic"`)
		message := strings.Index(body, `data-member-message-slot="message"`)
		if diagnostic < 0 || message < diagnostic || !strings.Contains(body, "Actual driver &lt;error&gt;\r<br/>") || strings.Contains(body, `data-member-message-slot="receipt"`) {
			t.Fatal("caught ERROR suppressed original INFO or fabricated SQL receipt")
		}
		if info == "OK" {
			if strings.Contains(body, `data-member-message-slot="compose-form"`) || !strings.Contains(body, "Actual original Continue") {
				t.Fatal("retained OK acquired replay form or lost Continue")
			}
		} else {
			if !strings.Contains(body, `data-member-message-slot="compose-form"`) || !strings.Contains(body, "Actual request text") || strings.Contains(body, "Actual original Continue") {
				t.Fatal("non-OK diagnostic lost actual draft or fabricated Continue")
			}
		}
		if !view.Diagnostic.RetryForbidden {
			t.Fatal("renderer changed actual replay guard fact")
		}
	}
}

func TestMemberMessageFinalListSourceErrorKeepsPartialAssignmentsAndOriginalFooterPlacement(t *testing.T) {
	view := memberMessageFinalListDiagnostic()
	view.List.SystemNotice.Title = "Actual title assigned before date failure"
	view.List.SystemNotice.Date = "Actual constructor time"
	view.List.SystemNotice.Unread = true
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	errorAt := strings.Index(body, `data-member-message-slot="diagnostic"`)
	returnAt := strings.Index(body, `data-member-message-slot="return"`)
	if errorAt <= returnAt || !strings.Contains(body, "Actual title assigned before date failure") || !strings.Contains(body, "Actual constructor time") || !strings.Contains(body, "data-member-message-unread") || !strings.Contains(body, `data-member-message-slot="empty"`) {
		t.Fatal("source list partial assignments or error/footer order were reconstructed")
	}
	if strings.Contains(body, `data-member-message-slot="pagination"`) || strings.Contains(body, `data-member-message-slot="compose-form"`) {
		t.Fatal("pre-pager list catch fabricated page controls or unrelated form")
	}
	view.List.RowsState, view.List.EmptyMessage, view.List.Total = MemberMessageRecords, "", "1"
	view.List.Rows = []MemberMessageRow{{ID: "7", Nickname: "Completed actual row", Title: "Actual subject", Date: "Assigned date", URL: MemberMessageDetailPath + "?siteid=1000&types=0&issystem=0&id=7", Avatar: MemberMessageImage{URL: MemberMessageAssetPath + "xttz.png"}}}
	out.Reset()
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Completed actual row") || strings.Contains(out.String(), `data-member-message-slot="empty"`) {
		t.Fatal("after-row catch discarded complete source rows")
	}
}

func TestMemberMessageFinalPaginationFallbackIsOnlyEscapedSourceURLInCaughtListSlot(t *testing.T) {
	view := memberMessageFinalListDiagnostic()
	q := url.Values{"siteid": {"1000"}, "classid": {"12"}, "types": {"0"}, "issystem": {"0"}, "page": {"0"}, "backurl": {"/myfile.html?siteid=1000"}, "action": {"class"}, "key": {"actual <filter>"}, "gettotal": {"0"}}
	view.List.PaginationFallbackText = MemberMessageListPath + "?" + q.Encode()
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	start := strings.Index(body, `data-member-message-slot="pagination-fallback"`)
	end := strings.Index(body[start:], "</div>")
	if start < 0 || end < 0 || strings.Contains(body[start:start+end], "<a") || !strings.Contains(body[start:start+end], "&amp;") {
		t.Fatal("raw source URL became clickable markup or lost escaping")
	}
	if strings.Index(body, `data-member-message-slot="diagnostic"`) < start {
		t.Fatal("fallback moved out of original pager position")
	}
	view.Outcome = MemberMessageReady
	view.Diagnostic = nil
	if MemberMessageValidateView(view) == nil {
		t.Fatal("fallback manufactured normal READY instead of caught source error")
	}
	view = memberMessageFinalListDiagnostic()
	view.List.PaginationFallbackText = MemberMessageListPath + "?" + q.Encode()
	view.List.Pagination = memberMessageRemainingPagination("html", 1, 0, 0).List.Pagination
	if MemberMessageValidateView(view) == nil {
		t.Fatal("fallback mixed with typed pager")
	}
	view.List.Pagination = nil
	view.List.PaginationFallbackText += "&needpassword=secret"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("fallback permitted credential URL")
	}
}

func TestMemberMessageFinalDiagnosticMarkupRejectsUnsafeTextWithoutStrippingOrNormalizingCR(t *testing.T) {
	for _, source := range []string{"real &lt;driver&gt;\r<br/>", "real\r\nsecond line", "real\ttext"} {
		got, err := memberMessageDiagnosticHTML(source)
		if err != nil || string(got) != source {
			t.Fatal("real diagnostic text or original CR was normalized")
		}
	}
	for _, source := range []string{"", `<script>driver</script>`, `<b>driver</b>`, `<br class="fake"/>`, `<br>`, `driver <!-- hidden -->`, "driver\x00text", `driver <unclosed`, "raw < markup", `control &#1;`} {
		if _, err := memberMessageDiagnosticHTML(source); err == nil {
			t.Fatalf("diagnostic stripped/admitted unsafe source %q", source)
		}
	}
}

func TestMemberMessageFinalDiagnosticRejectsMixedSlotsWrongPlacementAndFalseContinue(t *testing.T) {
	for _, mode := range []string{"receipt", "terminal", "password", "kind", "placement", "operation", "ok-form", "ok-no-continue", "nonok-continue", "nonok-no-form", "list-info", "list-continue", "list-compose", "unsafe", "outside-outcome"} {
		view := memberMessageFinalDiagnostic("OK")
		switch mode {
		case "receipt":
			view.Receipt = memberMessageRemainingReceipt().Receipt
		case "terminal":
			view.Terminal = memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind).Terminal
		case "password":
			view.PasswordPrompt = memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired).PasswordPrompt
		case "kind":
			view.Kind = MemberMessageDeleteKind
		case "placement":
			view.Diagnostic.Placement = "after-page"
		case "operation":
			view.Diagnostic.Operation = "save"
		case "ok-form":
			view.Compose = MemberMessageTestCompose().Compose
		case "ok-no-continue":
			view.Diagnostic.Continue = nil
		case "nonok-continue":
			view = memberMessageFinalDiagnostic("MAX")
			view.Diagnostic.Continue = &MemberMessageLink{Key: "continue", Label: "fake", URL: MemberMessageListPath + "?siteid=1000"}
		case "nonok-no-form":
			view = memberMessageFinalDiagnostic("MAX")
			view.Compose = nil
		case "list-info":
			view = memberMessageFinalListDiagnostic()
			view.Diagnostic.Info = "OK"
		case "list-continue":
			view = memberMessageFinalListDiagnostic()
			view.Diagnostic.Continue = &MemberMessageLink{Key: "continue", Label: "fake", URL: MemberMessageListPath + "?siteid=1000"}
		case "list-compose":
			view = memberMessageFinalListDiagnostic()
			view.Compose = MemberMessageTestCompose().Compose
		case "unsafe":
			view.Diagnostic.HTML = `<div onclick="bad">driver</div>`
		case "outside-outcome":
			view = MemberMessageTestCompose()
			view.Diagnostic = memberMessageFinalDiagnostic("OK").Diagnostic
		}
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatalf("source error admitted invalid state %s", mode)
		}
	}
}

func TestMemberMessageFinalNoopContinueAppearsOnlyInOriginalSendTip(t *testing.T) {
	view := memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind)
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	if strings.Index(out.String(), "Actual source Continue") < strings.Index(out.String(), `data-member-message-slot="terminal"`) {
		t.Fatal("no-op Continue moved outside its original tip")
	}
	view.Terminal.Continue = nil
	if MemberMessageValidateView(view) == nil {
		t.Fatal("send no-op silently lost original Continue")
	}
	for _, item := range []struct {
		outcome MemberMessageOutcome
		kind    MemberMessageKind
	}{{MemberMessageTaskCompleted, MemberMessageComposeKind}, {MemberMessageNoop, MemberMessageDeleteKind}} {
		view = memberMessageRemainingTerminal(item.outcome, item.kind)
		view.Terminal.Continue = &MemberMessageLink{Key: "continue", Label: "fake", URL: MemberMessageListPath + "?siteid=1000"}
		if MemberMessageValidateView(view) == nil {
			t.Fatal("task/delete terminal fabricated Continue")
		}
	}
}

func TestMemberMessageFinalCloneKeepsDiagnosticTerminalAndContinueSeparateFromBackendInput(t *testing.T) {
	source := memberMessageFinalDiagnostic("OK")
	copy := memberMessageCloneFinalView(source)
	copy.Diagnostic.Info = "changed"
	copy.Diagnostic.Continue.Label = "changed"
	if source.Diagnostic.Info != "OK" || source.Diagnostic.Continue.Label != "Actual original Continue" {
		t.Fatal("diagnostic or Continue shared mutable pointer with source")
	}
	source = memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind)
	copy = memberMessageCloneFinalView(source)
	copy.Terminal.Continue.Label = "changed"
	if source.Terminal.Continue.Label != "Actual source Continue" {
		t.Fatal("terminal Continue shared mutable pointer")
	}
}

func TestMemberMessageFinalMarkedSourceErrorUsesActualCauseLogAndRetainedOKTimer3(t *testing.T) {
	view := memberMessageFinalDiagnostic("OK")
	cause := &memberMessageFinalMarkedError{cause: errors.New("actual driver failure"), rendered: true}
	target := MemberMessageDetailPath + "?siteid=1000&id=7"
	service := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
		return MemberMessageResult{Status: 200, View: view, RefreshSeconds: 3, RefreshURL: target, SetCookies: []string{"actual=fixture; Path=/; HttpOnly"}}, fmt.Errorf("actual wrapped request: %w", cause)
	}}
	service.Submit = service.Load
	gin.SetMode(gin.TestMode)
	r := gin.New()
	logged := false
	r.Use(func(c *gin.Context) {
		c.Next()
		for _, item := range c.Errors {
			if errors.Is(item.Err, cause) {
				logged = true
			}
		}
	})
	f, err := NewMemberMessageFrontend(service)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.RegisterNativeRoutes(r); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", MemberMessageComposePath, nil))
	if w.Code != 200 || w.Header().Get("Refresh") != "3; url="+target || w.Header().Get("Location") != "" || !logged || len(w.Header().Values("Set-Cookie")) != 1 {
		t.Fatal("validated real source error was hidden or lost its delayed timer/log/cookie")
	}
	if !strings.Contains(w.Body.String(), `data-member-message-slot="diagnostic"`) || !strings.Contains(w.Body.String(), "Actual original INFO text") || strings.Contains(w.Body.String(), `data-member-message-slot="receipt"`) {
		t.Fatal("caught INFO=OK was converted to ordinary SQL success")
	}
}

func TestMemberMessageFinalUnmarkedFalseMarkerDirtyOrMissingCauseErrorsRemainAtomic(t *testing.T) {
	for _, mode := range []string{"unmarked", "false-marker", "no-cause", "wrong-outcome", "wrong-kind", "wrong-status", "redirect", "dirty", "cookie", "render", "timer-info", "timer-list", "timer-target"} {
		view := memberMessageFinalDiagnostic("OK")
		result := MemberMessageResult{Status: 200, View: view, SetCookies: []string{"actual=fixture; Path=/; HttpOnly"}}
		var cause error = &memberMessageFinalMarkedError{cause: errors.New("actual cause"), rendered: true}
		switch mode {
		case "unmarked":
			cause = errors.New("actual unmarked storage failure")
		case "false-marker":
			cause = &memberMessageFinalMarkedError{cause: errors.New("actual unvalidated failure"), rendered: false}
		case "no-cause":
			cause = nil
		case "wrong-outcome":
			result.View = MemberMessageTestCompose()
		case "wrong-kind":
			result.View.Kind = MemberMessageDeleteKind
		case "wrong-status":
			result.Status = 400
		case "redirect":
			result.Status = 303
			result.RedirectURL = MemberMessageListPath + "?siteid=1000"
		case "dirty":
			result.View.Receipt = memberMessageRemainingReceipt().Receipt
		case "cookie":
			result.SetCookies = []string{"bad\r\nheader=unsafe"}
		case "render":
			result.View.TopAd = &BookListFragment{Template: `<div data-member-message-slot="compose-form">fake</div>`}
		case "timer-info":
			result.View = memberMessageFinalDiagnostic("MAX")
			result.RefreshSeconds = 3
			result.RefreshURL = MemberMessageDetailPath + "?siteid=1000&id=7"
		case "timer-list":
			result.View = memberMessageFinalListDiagnostic()
			result.RefreshSeconds = 3
			result.RefreshURL = MemberMessageDetailPath + "?siteid=1000&id=7"
		case "timer-target":
			result.RefreshSeconds = 3
			result.RefreshURL = MemberMessageDetailPath + "?siteid=1001&id=7"
		}
		service := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
			return result, cause
		}}
		service.Submit = service.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, service).ServeHTTP(w, httptest.NewRequest("GET", MemberMessageComposePath, nil))
		if w.Code != 503 || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("Refresh") != "" || w.Header().Get("Location") != "" {
			t.Fatalf("invalid diagnostic result committed side-effect headers: %s", mode)
		}
	}
}

func TestMemberMessageFinalSourceTimerPreservesActualUnparsedComposeToid(t *testing.T) {
	for _, rawID := range []string{"+7", "07", "unparsed-original-toid"} {
		query := url.Values{"siteid": {"1000"}, "id": {rawID}}
		target := MemberMessageDetailPath + "?" + query.Encode()
		view := memberMessageFinalDiagnostic("OK")
		view.Diagnostic.Continue.URL = target
		cause := &memberMessageFinalMarkedError{cause: errors.New("actual source SQL transport error"), rendered: true}
		service := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
			return MemberMessageResult{Status: 200, View: view, RefreshSeconds: 3, RefreshURL: target}, cause
		}}
		service.Submit = service.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, service).ServeHTTP(w, httptest.NewRequest("POST", MemberMessageComposePath, nil))
		if w.Code != 200 || w.Header().Get("Refresh") != "3; url="+target || view.Diagnostic.Continue.URL != target {
			t.Fatal("source compose raw toid was parsed/canonicalized as a fabricated navigation rule")
		}
	}
	if !MemberMessageStatusMatches(MemberMessageSourceError, 200) || MemberMessageStatusMatches(MemberMessageSourceError, 400) {
		t.Fatal("actual caught source error changed original status")
	}
}
