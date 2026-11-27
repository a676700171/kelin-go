package frontend

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func memberMessageRemainingPassword(kind MemberMessageKind, outcome MemberMessageOutcome) MemberMessageView {
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: kind, Outcome: outcome, ReturnLinks: MemberMessageTestReturns(),
		PasswordPrompt: &MemberPasswordPrompt{FormActionURL: memberMessageKindPath(kind), ClientIP: "192.0.2.19", ShowDisableHint: true,
			HiddenFields: []NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "12"}, {Name: "sid", Value: "synthetic-test-only"},
				{Name: "csrf", Value: "actual-synthetic-csrf"}, {Name: "action", Value: "resume"}, {Name: "continuation", Value: "actual-opaque-continuation"}}}}
}

func memberMessageRemainingTerminal(outcome MemberMessageOutcome, kind MemberMessageKind) MemberMessageView {
	terminal := &MemberMessageTerminal{Operation: "send", Message: "Actual original terminal", NoopAcknowledged: true}
	if kind == MemberMessageDeleteKind {
		terminal.Operation = "delall"
	}
	if outcome == MemberMessageTaskCompleted {
		terminal.NoopAcknowledged, terminal.TaskCompleted, terminal.WriteConfirmed, terminal.ReadbackConfirmed = false, true, true, true
	}
	if outcome == MemberMessageNoop && kind == MemberMessageComposeKind {
		terminal.Continue = &MemberMessageLink{Key: "continue", Label: "Actual source Continue", URL: MemberMessageListPath + "?siteid=1000&classid=12&action=class"}
	}
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: kind, Outcome: outcome, Terminal: terminal, ReturnLinks: MemberMessageTestReturns()}
}

func memberMessageRemainingReceipt() MemberMessageView {
	return MemberMessageView{PageContext: MemberMessageTestPage(), Kind: MemberMessageComposeKind, Outcome: MemberMessageOK,
		Receipt: &MemberMessageReceipt{Operation: "send", Message: "Actual confirmed send", WriteConfirmed: true, ReadbackConfirmed: true}, ReturnLinks: MemberMessageTestReturns()}
}

func TestMemberMessageRemainingPasswordAllKindsUseOriginalPromptAndNoPasswordEcho(t *testing.T) {
	for _, kind := range []MemberMessageKind{MemberMessageListKind, MemberMessageComposeKind, MemberMessageDetailKind, MemberMessageDeleteKind} {
		for _, outcome := range []MemberMessageOutcome{MemberMessagePasswordRequired, MemberMessagePasswordRejected} {
			t.Run(string(kind)+"-"+string(outcome), func(t *testing.T) {
				view := memberMessageRemainingPassword(kind, outcome)
				var out bytes.Buffer
				if err := MemberMessageRender(&out, view); err != nil {
					t.Fatal(err)
				}
				body := out.String()
				for _, part := range []string{"data-member-message-slot=\"password-form\"", "name=\"needpassword\" autocomplete=\"current-password\"", "name=\"continuation\" value=\"actual-opaque-continuation\"", "name=\"csrf\" value=\"actual-synthetic-csrf\"", "name=\"go\"", "192.0.2.19", "data-account-link=\"myfile\""} {
					if !strings.Contains(body, part) {
						t.Fatalf("original password prompt missing %s", part)
					}
				}
				if strings.Contains(body, "name=\"needpw\"") || strings.Contains(body, "data-member-message-slot=\"compose-form\"") || strings.Contains(body, "data-member-message-slot=\"receipt\"") || strings.Contains(body, "type=\"password\" id=\"member-message-needpassword\" name=\"needpassword\" value=") {
					t.Fatal("password prompt reflects credentials or private form")
				}
				labels := memberPasswordLabelsFor(view.Lang)
				want := labels.Required
				if outcome == MemberMessagePasswordRejected {
					want = labels.Rejected
				}
				if !strings.Contains(body, want) || view.PasswordPrompt.HiddenFields[5].Value != "actual-opaque-continuation" {
					t.Fatal("prompt fallback or backend continuation was changed")
				}
			})
		}
	}
}

func TestMemberMessageRemainingPasswordRejectsMixedSlotsAndHiddenAdmissions(t *testing.T) {
	mutations := map[string]func(*MemberMessageView){
		"compose": func(v *MemberMessageView) { v.Compose = MemberMessageTestCompose().Compose },
		"list":    func(v *MemberMessageView) { v.List = MemberMessageTestList().List },
		"detail":  func(v *MemberMessageView) { v.Detail = MemberMessageTestDetail().Detail },
		"delete":  func(v *MemberMessageView) { v.Delete = &MemberMessageDelete{} },
		"receipt": func(v *MemberMessageView) { v.Receipt = memberMessageRemainingReceipt().Receipt },
		"terminal": func(v *MemberMessageView) {
			v.Terminal = memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind).Terminal
		},
		"wrong-path": func(v *MemberMessageView) { v.PasswordPrompt.FormActionURL = MemberMessageDetailPath },
		"query":      func(v *MemberMessageView) { v.PasswordPrompt.FormActionURL += "?siteid=1000" },
		"csrf":       func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[3].Value = "" },
		"nonce":      func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[5].Value = " " },
		"action":     func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[4].Value = "gomod" },
		"missing":    func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields = v.PasswordPrompt.HiddenFields[:5] },
		"duplicate": func(v *MemberMessageView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, v.PasswordPrompt.HiddenFields[5])
		},
		"credential": func(v *MemberMessageView) {
			v.PasswordPrompt.HiddenFields = append(v.PasswordPrompt.HiddenFields, NativeHiddenField{Name: "needpassword", Value: "secret-must-not-echo"})
		},
		"noncanonical": func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[5].Name = "Continuation" },
		"site":         func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[0].Value = "1001" },
		"sid":          func(v *MemberMessageView) { v.PasswordPrompt.HiddenFields[2].Value = "other" },
		"guest":        func(v *MemberMessageView) { v.Navigation.State = NativeAccountGuest },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			view := memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired)
			mutate(&view)
			var out bytes.Buffer
			out.WriteString("unchanged")
			if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
				t.Fatal("invalid prompt was not rejected atomically")
			}
		})
	}
}

func TestMemberMessageRemainingTerminalsKeepTruthAndOriginalMemberShell(t *testing.T) {
	for _, item := range []struct {
		outcome MemberMessageOutcome
		kind    MemberMessageKind
	}{{MemberMessageTaskCompleted, MemberMessageComposeKind}, {MemberMessageNoop, MemberMessageComposeKind}, {MemberMessageNoop, MemberMessageDeleteKind}} {
		view := memberMessageRemainingTerminal(item.outcome, item.kind)
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if !strings.Contains(body, "data-member-message-slot=\"terminal\"") || !strings.Contains(body, "Actual original terminal") || !strings.Contains(body, "data-account-link=\"myfile\"") {
			t.Fatal("truthful terminal lost original member shell")
		}
		for _, absent := range []string{"data-member-message-slot=\"compose-form\"", "data-member-message-slot=\"receipt\"", "name=\"needpassword\""} {
			if strings.Contains(body, absent) {
				t.Fatal("terminal fabricated a private form or SQL receipt")
			}
		}
	}
}

func TestMemberMessageRemainingTerminalsRejectFalseFactsAndMixedForms(t *testing.T) {
	for _, mode := range []string{"task-no-readback", "task-no-write", "task-no-completion", "task-noop", "task-delete", "noop-write", "noop-readback", "noop-task", "noop-unacknowledged", "noop-del", "noop-list", "empty", "receipt", "compose", "password"} {
		view := memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind)
		if strings.HasPrefix(mode, "task-") {
			view = memberMessageRemainingTerminal(MemberMessageTaskCompleted, MemberMessageComposeKind)
		}
		switch mode {
		case "task-no-readback":
			view.Terminal.ReadbackConfirmed = false
		case "task-no-write":
			view.Terminal.WriteConfirmed = false
		case "task-no-completion":
			view.Terminal.TaskCompleted = false
		case "task-noop":
			view.Terminal.NoopAcknowledged = true
		case "task-delete":
			view.Kind = MemberMessageDeleteKind
		case "noop-write":
			view.Terminal.WriteConfirmed = true
		case "noop-readback":
			view.Terminal.ReadbackConfirmed = true
		case "noop-task":
			view.Terminal.TaskCompleted = true
		case "noop-unacknowledged":
			view.Terminal.NoopAcknowledged = false
		case "noop-del":
			view.Kind = MemberMessageDeleteKind
			view.Terminal.Operation = "del"
		case "noop-list":
			view.Kind = MemberMessageListKind
		case "empty":
			view.Terminal.Message = ""
		case "receipt":
			view.Receipt = memberMessageRemainingReceipt().Receipt
		case "compose":
			view.Compose = MemberMessageTestCompose().Compose
		case "password":
			view.PasswordPrompt = memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired).PasswordPrompt
		}
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatalf("terminal admitted invalid state %s", mode)
		}
	}
	ordinary := MemberMessageTestCompose()
	ordinary.Terminal = memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageComposeKind).Terminal
	if MemberMessageValidateView(ordinary) == nil {
		t.Fatal("ordinary form admitted terminal")
	}
	ordinary.Terminal = nil
	ordinary.PasswordPrompt = memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired).PasswordPrompt
	if MemberMessageValidateView(ordinary) == nil {
		t.Fatal("ordinary form admitted password continuation")
	}
}

func memberMessageRemainingPagination(mode string, current, pages, total int64) MemberMessageView {
	view := MemberMessageTestList()
	list := view.List
	list.Total = strconv.FormatInt(total, 10)
	list.RowsState, list.EmptyMessage = MemberMessageRecords, ""
	q := url.Values{"siteid": {"1000"}, "classid": {"12"}, "types": {"0"}, "issystem": {"0"}, "backurl": {"/myfile.html?siteid=1000"}, "action": {"class"}, "key": {list.Search.Key}, "gettotal": {list.Total}}
	p := &MemberMessagePagination{Mode: mode, Page: strconv.FormatInt(current, 10), Pages: strconv.FormatInt(pages, 10), Total: list.Total}
	list.Pagination = p
	if mode == "mobile" && pages == 0 {
		return view
	}
	value := current + 1
	if mode == "mobile" {
		value = current
	}
	p.Jump = &MemberMessagePageJump{ActionURL: MemberMessageListPath, Value: strconv.FormatInt(value, 10)}
	for _, name := range []string{"siteid", "classid", "types", "issystem", "backurl", "action", "key", "gettotal"} {
		p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: name, Value: q.Get(name)})
	}
	p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: "sid", Value: view.SID})
	add := func(kind string, n int64, label string) {
		text := strconv.FormatInt(n, 10)
		q.Set("page", text)
		currentLink := kind == "number" && n == current
		target := MemberMessageListPath + "?" + q.Encode()
		if currentLink {
			target = ""
		}
		p.Links = append(p.Links, MemberMessagePageLink{MemberMessageLink: MemberMessageLink{Key: kind + "-" + text, Label: label, URL: target}, Kind: kind, Current: currentLink})
	}
	if mode == "mobile" {
		add("next", current+1, "\u4e0b\u4e00\u9875")
		add("previous", current-1, "\u4e0a\u4e00\u9875")
		return view
	}
	if current > 1 {
		add("previous", current-1, " ")
	}
	start := int64(-7)
	if current > 0 {
		start = ((current-1)/8)*8 + 1
	}
	for n := start; n < start+8 && n <= pages; n++ {
		add("number", n, strconv.FormatInt(n, 10))
	}
	add("next", current+1, "\u4e0b\u4e00\u9875")
	return view
}

func TestMemberMessageRemainingHTMLZeroKeepsMinusSevenThroughZeroNextAndJumpOne(t *testing.T) {
	view := memberMessageRemainingPagination("html", 0, 0, 0)
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	p := view.List.Pagination
	if len(p.Links) != 9 || p.Links[0].Label != "-7" || !p.Links[7].Current || p.Links[7].Label != "0" || p.Links[8].Key != "next-1" || p.Jump.Value != "1" {
		t.Fatal("source zero pagination changed")
	}
	body := out.String()
	for _, part := range []string{"class=\"pgs cl kl-member-message-pagination\"", "data-member-message-link=\"number--7\"", "<strong data-member-message-current=\"0\">0</strong>", "name=\"page\" class=\"px\" size=\"2\"", "value=\"1\"", " / 0 &#x9875;"} {
		if !strings.Contains(body, part) {
			t.Fatalf("zero pagination missing %s", part)
		}
	}
	if strings.Contains(body, "data-member-message-slot=\"empty\"") || strings.Contains(body, "onkeydown=") || strings.Contains(body, "name=\"custompage\"") {
		t.Fatal("zero pagination invented empty hint or left old script")
	}
	jump := strings.Index(body, "data-member-message-slot=\"page-jump\"")
	next := strings.Index(body, "data-member-message-link=\"next-1\"")
	if jump < 0 || next <= jump {
		t.Fatal("next was moved before original HTML jump")
	}
}

func TestMemberMessageRemainingHTMLLastPageKeepsNextAfterJumpAndPreviousIcon(t *testing.T) {
	view := memberMessageRemainingPagination("html", 9, 9, 81)
	var out bytes.Buffer
	if err := MemberMessageRender(&out, view); err != nil {
		t.Fatal(err)
	}
	p := view.List.Pagination
	if len(p.Links) != 3 || p.Links[0].Label != " " || p.Links[1].Label != "9" || !p.Links[1].Current || p.Links[2].Key != "next-10" || p.Jump.Value != "10" {
		t.Fatal("last-page source links changed")
	}
	body := out.String()
	if !strings.Contains(body, "class=\"prev\">&nbsp;&nbsp;</a>") || strings.Index(body, "data-member-message-link=\"next-10\"") < strings.Index(body, "data-member-message-slot=\"page-jump\"") {
		t.Fatal("original HTML icon or ordering changed")
	}
	start := strings.Index(body, "data-member-message-slot=\"page-jump\"")
	end := strings.Index(body[start:], "</form>")
	if end < 0 || strings.Contains(body[start:start+end], "type=\"submit\"") {
		t.Fatal("HTML Enter jump acquired extra submit control")
	}
}

func TestMemberMessageRemainingMobileZeroAndNextPreviousCurrentJump(t *testing.T) {
	for _, current := range []int64{0, 1, 9} {
		pages, total := int64(9), int64(81)
		if current == 0 {
			pages, total = 0, 0
		}
		view := memberMessageRemainingPagination("mobile", current, pages, total)
		var out bytes.Buffer
		if err := MemberMessageRender(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		p := view.List.Pagination
		if current == 0 {
			if p.Jump != nil || len(p.Links) != 0 || strings.Contains(body, "data-member-message-slot=\"pagination\"") {
				t.Fatal("empty mobile invented pagination")
			}
			continue
		}
		if p.Links[0].Kind != "next" || p.Links[1].Kind != "previous" || p.Jump.Value != strconv.FormatInt(current, 10) {
			t.Fatal("mobile source order/jump changed")
		}
		if strings.Index(body, "data-member-message-link=\"next-") > strings.Index(body, "data-member-message-link=\"previous-") || !strings.Contains(body, "class=\"showpage\"") || !strings.Contains(body, "type=\"submit\" name=\"go\" class=\"urlbtn\"") {
			t.Fatal("mobile source form/presentation differs")
		}
		if strings.Contains(body, "<strong data-member-message-current=") {
			t.Fatal("mobile acquired numbered pagination")
		}
	}
}

func TestMemberMessageRemainingPaginationRejectsMutatedMetadataLinksAndHiddenContext(t *testing.T) {
	for _, mode := range []string{"mixed", "mode", "total", "noncanonical", "zero-current", "jump", "path", "query", "missing", "duplicate", "hidden-page", "credential", "sid", "site", "search-key", "gettotal", "return", "order", "label", "pending", "current-url", "false-current", "negative-label", "negative-url", "url-site", "url-sid", "url-credential"} {
		view := memberMessageRemainingPagination("html", 0, 0, 0)
		p := view.List.Pagination
		switch mode {
		case "mixed":
			view.List.PageLinks = []MemberMessageLink{{Key: "old", Label: "Old", URL: "/wapindex.html?siteid=1000"}}
		case "mode":
			p.Mode = "HTML"
		case "total":
			p.Total = "1"
		case "noncanonical":
			p.Page = "00"
		case "zero-current":
			p.Page = "2"
		case "jump":
			p.Jump.Value = "0"
		case "path":
			p.Jump.ActionURL = MemberMessageDetailPath
		case "query":
			p.Jump.ActionURL += "?siteid=1000"
		case "missing":
			p.Jump.HiddenFields = p.Jump.HiddenFields[:8]
		case "duplicate":
			p.Jump.HiddenFields = append(p.Jump.HiddenFields, p.Jump.HiddenFields[8])
		case "hidden-page":
			p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: "page", Value: "0"})
		case "credential":
			p.Jump.HiddenFields = append(p.Jump.HiddenFields, NativeHiddenField{Name: "needpassword", Value: "secret"})
		case "sid":
			p.Jump.HiddenFields[8].Value = "other"
		case "site":
			p.Jump.HiddenFields[0].Value = "1001"
		case "search-key":
			p.Jump.HiddenFields[6].Value = "other"
		case "gettotal":
			p.Jump.HiddenFields[7].Name = "getTotal"
		case "return":
			p.Jump.HiddenFields[4].Value = "/wapindex.html?siteid=1000"
		case "order":
			p.Links[0], p.Links[1] = p.Links[1], p.Links[0]
		case "label":
			p.Links[0].Label = "-6"
		case "pending":
			p.Links[0].PendingReason = "unavailable"
		case "current-url":
			p.Links[7].URL = p.Links[0].URL
		case "false-current":
			p.Links[0].Current = true
		case "negative-label":
			p.Links[0].Label = "-07"
		case "negative-url":
			u, _ := url.Parse(p.Links[0].URL)
			q := u.Query()
			q.Set("page", "-07")
			u.RawQuery = q.Encode()
			p.Links[0].URL = u.String()
		case "url-site":
			p.Links[0].URL = strings.ReplaceAll(p.Links[0].URL, "siteid=1000", "siteid=1001")
		case "url-sid":
			p.Links[0].URL += "&sid=other"
		case "url-credential":
			p.Links[0].URL += "&needpassword=secret"
		}
		var out bytes.Buffer
		out.WriteString("unchanged")
		if MemberMessageRender(&out, view) == nil || out.String() != "unchanged" {
			t.Fatalf("pagination admitted mutation %s", mode)
		}
	}
}

func TestMemberMessageRemainingPaginationMobileRejectsZeroControlsAndWrongOrder(t *testing.T) {
	view := memberMessageRemainingPagination("mobile", 0, 0, 0)
	view.List.Pagination.Jump = &MemberMessagePageJump{}
	if MemberMessageValidateView(view) == nil {
		t.Fatal("mobile zero admitted jump")
	}
	view = memberMessageRemainingPagination("mobile", 1, 9, 81)
	p := view.List.Pagination
	p.Links[0], p.Links[1] = p.Links[1], p.Links[0]
	if MemberMessageValidateView(view) == nil {
		t.Fatal("mobile admitted previous-next order")
	}
	view = memberMessageRemainingPagination("mobile", 1, 9, 81)
	view.List.Pagination.Jump.Value = "2"
	if MemberMessageValidateView(view) == nil {
		t.Fatal("mobile admitted HTML jump offset")
	}
}

func TestMemberMessageRemainingTimer3OKAndNoopAreNativeDelayedHeaders(t *testing.T) {
	for _, outcome := range []MemberMessageOutcome{MemberMessageOK, MemberMessageNoop} {
		view := memberMessageRemainingReceipt()
		if outcome == MemberMessageNoop {
			view = memberMessageRemainingTerminal(outcome, MemberMessageComposeKind)
		}
		target := MemberMessageDetailPath + "?siteid=1000&classid=12&id=7&sid=synthetic-test-only"
		service := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
			return MemberMessageResult{Status: 200, View: view, RefreshSeconds: 3, RefreshURL: target, SetCookies: []string{"fixture=actual; Path=/; HttpOnly"}}, nil
		}}
		service.Submit = service.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, service).ServeHTTP(w, httptest.NewRequest("POST", MemberMessageComposePath, nil))
		if w.Code != 200 || w.Header().Get("Refresh") != "3; url="+target || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 1 {
			t.Fatal("timer3 became instant redirect or dropped cookie")
		}
		if strings.Contains(w.Body.String(), "<script") || strings.Contains(w.Body.String(), "http-equiv=\"refresh\"") {
			t.Fatal("timer3 injected script/meta")
		}
	}
}

func TestMemberMessageRemainingTimer3RejectsWrongOutcomeStatusTargetAndAtoms(t *testing.T) {
	for _, mode := range []string{"zero-url", "seconds", "status", "redirect", "task", "delete", "password", "denied", "target", "id", "site", "sid", "credential", "crlf", "aspx", "cookie", "render", "receipt"} {
		result := MemberMessageResult{Status: 200, View: memberMessageRemainingReceipt(), RefreshSeconds: 3, RefreshURL: MemberMessageDetailPath + "?siteid=1000&id=7", SetCookies: []string{"fixture=actual; Path=/; HttpOnly"}}
		switch mode {
		case "zero-url":
			result.RefreshSeconds = 0
		case "seconds":
			result.RefreshSeconds = 2
		case "status":
			result.Status = 400
		case "redirect":
			result.Status = 303
			result.RedirectURL = MemberMessageListPath + "?siteid=1000"
			result.View = MemberMessageView{}
		case "task":
			result.View = memberMessageRemainingTerminal(MemberMessageTaskCompleted, MemberMessageComposeKind)
		case "delete":
			result.View = memberMessageRemainingTerminal(MemberMessageNoop, MemberMessageDeleteKind)
		case "password":
			result.View = memberMessageRemainingPassword(MemberMessageComposeKind, MemberMessagePasswordRequired)
		case "denied":
			result.View = MemberMessageTestDenied(MemberMessageComposeKind).View
		case "target":
			result.RefreshURL = MemberMessageListPath + "?siteid=1000&id=7"
		case "id":
			result.RefreshURL = MemberMessageDetailPath + "?siteid=1000&id="
		case "site":
			result.RefreshURL = MemberMessageDetailPath + "?siteid=1001&id=7"
		case "sid":
			result.RefreshURL += "&sid=other"
		case "credential":
			result.RefreshURL += "&needpassword=secret"
		case "crlf":
			result.RefreshURL += "\r\nX-Unsafe: 1"
		case "aspx":
			result.RefreshURL = "/bbs/messagelist_view.aspx?siteid=1000&id=7"
		case "cookie":
			result.SetCookies = []string{"bad\r\nheader=unsafe"}
		case "render":
			result.View.TopAd = &BookListFragment{Template: "<div data-member-message-slot=\"compose-form\">fake</div>"}
		case "receipt":
			result.View.Receipt.ReadbackConfirmed = false
		}
		service := &MemberMessageTestService{Load: func(context.Context, *http.Request, MemberMessageKind) (MemberMessageResult, error) {
			return result, nil
		}}
		service.Submit = service.Load
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, service).ServeHTTP(w, httptest.NewRequest("GET", MemberMessageComposePath, nil))
		if w.Code != 503 || w.Header().Get("Refresh") != "" || w.Header().Get("Location") != "" || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatalf("timer/cookie/body were not atomic: %s", mode)
		}
	}
}

func TestMemberMessageRemainingPasswordRoutesPreserveContinuationRequestAndStatus200(t *testing.T) {
	for _, kind := range []MemberMessageKind{MemberMessageListKind, MemberMessageComposeKind, MemberMessageDetailKind, MemberMessageDeleteKind} {
		request := httptest.NewRequest("POST", memberMessageKindPath(kind)+"?original=query-only&id=7", strings.NewReader("action=resume&continuation=actual-original&needpassword=never-reflect&csrf=admitted"))
		calls := 0
		service := &MemberMessageTestService{Submit: func(_ context.Context, r *http.Request, actualKind MemberMessageKind) (MemberMessageResult, error) {
			calls++
			if r != request || actualKind != kind || r.Form != nil || r.PostForm != nil || r.URL.RawQuery != "original=query-only&id=7" {
				t.Fatal("frontend replaced continuation request")
			}
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != "action=resume&continuation=actual-original&needpassword=never-reflect&csrf=admitted" {
				t.Fatal("frontend parsed or changed password request")
			}
			return MemberMessageResult{Status: 200, View: memberMessageRemainingPassword(kind, MemberMessagePasswordRejected)}, nil
		}}
		w := httptest.NewRecorder()
		MemberMessageTestEngine(t, service).ServeHTTP(w, request)
		if w.Code != 200 || calls != 1 || strings.Contains(w.Body.String(), "never-reflect") {
			t.Fatal("password request delegated more than once or leaked password")
		}
	}
	for _, outcome := range []MemberMessageOutcome{MemberMessagePasswordRequired, MemberMessagePasswordRejected, MemberMessageTaskCompleted, MemberMessageNoop} {
		if !MemberMessageStatusMatches(outcome, 200) || MemberMessageStatusMatches(outcome, 400) || MemberMessageStatusMatches(outcome, 403) {
			t.Fatal("remaining native outcomes admitted nonoriginal status")
		}
	}
}
