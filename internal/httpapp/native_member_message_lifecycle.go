package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s NativeMemberMessageService) clock() (time.Time, error) {
	if s.Now == nil {
		return time.Time{}, auth.ErrNativeMemberMessage
	}
	now, e := s.Now()
	if e != nil {
		return now, e
	}
	if now.In(legacy.Shanghai()).Year() < 1 || now.In(legacy.Shanghai()).Year() > 9999 {
		return time.Time{}, auth.ErrNativeMemberMessage
	}
	return now, nil
}

// A password terminal owns its original native form and continuation; it must
// not call Pages.resolve again in the same admitted request or silently turn
// a prompt into an ordinary successful compose page.
func (s NativeMemberMessageService) gate(ctx context.Context, r *http.Request, p *nativeMessagePage) (*frontend.MemberMessageResult, error) {
	input := auth.NativeMemberPasswordGateInput{Submitted: legacy.Text{}}
	if p.page.envelope.Identity.Member != nil {
		identity := p.page.envelope.Identity.Member.PasswordIdentity()
		if identity == nil {
			return nil, auth.ErrNativeMemberMessage
		}
		input.Identity = identity
		if c, e := r.Cookie("GET" + identity.UserIDText.String()); e == nil {
			input.Cookie = &auth.NativeMemberPasswordCookie{Name: c.Name, Value: legacy.TextFromString(c.Value)}
		} else if !errors.Is(e, http.ErrNoCookie) {
			return nil, e
		}
	}
	var e error
	input.Submitted, e = p.read("needpassword")
	if e != nil {
		return nil, e
	}
	decision, e := s.PasswordGate.Evaluate(input)
	if e != nil {
		return nil, e
	}
	if write := decision.CookieWrite; write != nil {
		header := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if e := nativeMemberLoginCookies([]string{header}); e != nil {
			return nil, e
		}
		p.cookies = append(p.cookies, header)
	}
	switch decision.Outcome {
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		// A granted continuation is one-use before any resumed SQL; uncertain
		// writes can therefore never be replayed by resubmitting the password form.
		if e := nativeMessageConsumeContinuation(p); e != nil {
			return nil, e
		}
		return nil, nil
	case auth.NativeMemberPasswordLoginRequired:
		back := frontend.MemberMessageListPath + "?" + url.Values{"siteid": {p.page.context.SiteID}, "classid": {p.page.context.ClassID}, "types": {"0"}, "page": {p.pageText}}.Encode()
		result := nativeMessageLogin(*p, back)
		return &result, nil
	case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
		result, e := nativeMessagePasswordPrompt(r, p, decision.Outcome)
		if e != nil {
			return nil, e
		}
		return &result, nil
	default:
		return nil, auth.ErrNativeMemberMessage
	}
}

func (s NativeMemberMessageService) LoadMemberMessagePage(ctx context.Context, r *http.Request, kind frontend.MemberMessageKind) (frontend.MemberMessageResult, error) {
	if r == nil || r.Method != http.MethodGet {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	return s.message(ctx, r, kind)
}
func (s NativeMemberMessageService) SubmitMemberMessagePage(ctx context.Context, r *http.Request, kind frontend.MemberMessageKind) (frontend.MemberMessageResult, error) {
	if r == nil || r.Method != http.MethodPost {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	return s.message(ctx, r, kind)
}
func (s NativeMemberMessageService) message(ctx context.Context, r *http.Request, kind frontend.MemberMessageKind) (result frontend.MemberMessageResult, err error) {
	if ctx == nil || r == nil {
		return result, auth.ErrNativeMemberMessage
	}
	r = r.Clone(ctx)
	p, cleanup, e := s.prepare(ctx, r, kind)
	defer cleanup()
	if e != nil {
		return result, nativeMessageFailure(p, e)
	}
	defer func() {
		if err != nil {
			err = nativeMessageFailure(p, err)
		}
	}()
	if p.page.access != NativeMemberLoginAllowed {
		return nativeMessageOutcome(p, frontend.MemberMessageDenied, p.page.message)
	}
	if e := s.identify(&p); e != nil {
		return result, e
	}
	if kind == frontend.MemberMessageComposeKind {
		if e := s.captureCompose(&p); e != nil {
			return result, e
		}
	}
	// Latest compose reaches version slot53 before backurl and IsLogin.
	password53 := auth.NativeMemberMessagePart(p.page.envelope.Site.Version, 53) == "1"
	if kind == frontend.MemberMessageComposeKind && password53 {
		terminal, e := s.gate(ctx, r, &p)
		if e != nil {
			return result, e
		}
		if terminal != nil {
			return *terminal, nil
		}
	}
	if e := s.back(&p); e != nil {
		return result, e
	}
	if p.page.user == nil {
		back := p.back
		if kind == frontend.MemberMessageComposeKind {
			back = nativeMessageURL(p, frontend.MemberMessageListPath, url.Values{"types": {"0"}})
		}
		return nativeMessageLogin(p, back), nil
	}
	if e := nativeMessageVerifyMember(p); e != nil {
		return result, e
	}
	if kind != frontend.MemberMessageComposeKind && password53 {
		terminal, e := s.gate(ctx, r, &p)
		if e != nil {
			return result, e
		}
		if terminal != nil {
			return *terminal, nil
		}
	}
	switch kind {
	case frontend.MemberMessageComposeKind:
		return s.compose(ctx, r, &p)
	case frontend.MemberMessageListKind:
		if p.action == "save" {
			return s.save(ctx, r, &p)
		}
		return s.list(ctx, &p)
	case frontend.MemberMessageDetailKind:
		if r.Method != http.MethodGet {
			return result, auth.ErrNativeMemberMessage
		}
		return s.detail(ctx, r, &p)
	case frontend.MemberMessageDeleteKind:
		return s.delete(ctx, r, &p)
	default:
		return result, auth.ErrNativeMemberMessage
	}
}

func nativeMessageAdmitDisplay(p *nativeMessagePage) error {
	// This is an explicit current frontend ABI limit, not a changed repository
	// predicate. Original other numeric mailbox groups remain unadvertised.
	if p.types == "" {
		p.types = "0"
	}
	if p.system == "" {
		p.system = "0"
	}
	if p.pageText == "" {
		p.pageText = "1"
	}
	if p.types != "0" && p.types != "2" || p.system != "0" && p.system != "1" && p.system != "2" {
		return auth.ErrNativeMemberMessage
	}
	return nil
}
func nativeMessageHidden(p nativeMessagePage, action, token string, extra ...frontend.NativeHiddenField) []frontend.NativeHiddenField {
	out := []frontend.NativeHiddenField{{Name: "action", Value: action}, {Name: "classid", Value: p.page.context.ClassID}, {Name: "siteid", Value: p.page.context.SiteID}, {Name: "types", Value: p.types}, {Name: "issystem", Value: p.system}, {Name: "page", Value: p.pageText}, {Name: "backurl", Value: p.back}, {Name: "sid", Value: p.page.context.SID}}
	if token != "" {
		out = append(out, frontend.NativeHiddenField{Name: "csrf", Value: token})
	}
	return append(out, extra...)
}
func nativeMessageRendered(p nativeMessagePage, view frontend.MemberMessageView) (frontend.MemberMessageResult, error) {
	if e := frontend.MemberMessageValidateView(view); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	return frontend.MemberMessageResult{Status: http.StatusOK, View: view, SetCookies: slices.Clone(p.cookies)}, nil
}
func (s NativeMemberMessageService) form(p nativeMessagePage, title, content, recipients legacy.Text) (*frontend.MemberMessageForm, error) {
	token, e := nativeMessageToken(p, "send", true)
	if e != nil {
		return nil, e
	}
	extra := []frontend.NativeHiddenField{}
	if p.idText != "" {
		extra = append(extra, frontend.NativeHiddenField{Name: "id", Value: p.idText})
	}
	if p.toIDText != "" {
		extra = append(extra, frontend.NativeHiddenField{Name: "toid", Value: p.toIDText})
	}
	return &frontend.MemberMessageForm{ActionURL: nativeMessageURL(p, frontend.MemberMessageComposePath, nil), HiddenFields: nativeMessageHidden(p, "gomod", token, extra...), Title: title.String(), Content: content.String(), Recipients: recipients.String(), NeedPassword: false}, nil
}
func (s NativeMemberMessageService) captureCompose(p *nativeMessagePage) error {
	in := &nativeMessageComposeInput{}
	var e error
	in.Who, e = p.read("who")
	if e != nil {
		return e
	}
	in.Recipients, e = p.read("touseridlist")
	if e != nil {
		return e
	}
	if len(in.Recipients) == 0 {
		in.Recipients, e = p.read("touserid")
		if e != nil {
			return e
		}
	}
	in.Title, e = p.read("title")
	if e != nil {
		return e
	}
	in.Content, e = nativeMessageSingle(p.values.Form, "content", true)
	if e != nil {
		return e
	}
	in.Content, e = p.page.filter.ToHtm(in.Content)
	if e != nil {
		return e
	}
	if _, e := p.read("needpw"); e != nil {
		return e
	}
	p.composeInput = in
	return nil
}
func (s NativeMemberMessageService) compose(ctx context.Context, r *http.Request, p *nativeMessagePage) (frontend.MemberMessageResult, error) {
	if e := nativeMessageAdmitDisplay(p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	need, e := s.Pages.setting("KL_SendMsgNeedPW")
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if need.String() == "1" {
		terminal, e := s.gate(ctx, r, p)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if terminal != nil {
			return *terminal, nil
		}
	}
	admins := ""
	if p.page.class != nil {
		admins = p.page.class.Admin
	}
	identity := p.page.envelope.Identity.Member.PasswordIdentity()
	if identity == nil {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	isAdmin := auth.NativeMemberMessageIsAdmin(identity.UserIDText.String(), p.page.user.ManagerLevel, admins)
	classAdmin := false
	if !isAdmin {
		classAdmin, e = s.Store.MessageClassAdmin(ctx, p.scope)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
	}
	if p.composeInput == nil {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	who, recipients, title, content := p.composeInput.Who, slices.Clone(p.composeInput.Recipients), slices.Clone(p.composeInput.Title), slices.Clone(p.composeInput.Content)
	switch who.String() {
	case "all":
		recipients = legacy.TextFromString("all")
		terminal, e := s.gate(ctx, r, p)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if terminal != nil {
			return *terminal, nil
		}
	case "admin":
		recipients, e = s.Store.MessageImports(ctx, p.scope, "admin")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		terminal, e := s.gate(ctx, r, p)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if terminal != nil {
			return *terminal, nil
		}
	case "friend":
		recipients, e = s.Store.MessageImports(ctx, p.scope, "friend")
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
	}
	forwarded, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(p.idText))
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if forwarded {
		p.id, e = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(p.idText))
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		model, e := s.Store.ReadMessage(ctx, p.scope, p.id)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if model == nil {
			return nativeMessageOutcome(*p, frontend.MemberMessageNotFound, "\u4fe1\u606f\u4e0d\u5b58\u5728\uff01")
		}
		title, content = slices.Clone(model.Title), slices.Clone(model.Content)
	}
	view := nativeMessageBaseView(*p)
	view.Outcome = frontend.MemberMessageFormReady
	form, e := s.form(*p, title, content, recipients)
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	view.Compose = &frontend.MemberMessageCompose{Form: form}
	if isAdmin {
		if strings.Index("|00|01|", p.page.user.ManagerLevel) > 0 {
			view.Compose.Imports = append(view.Compose.Imports, nativeMessageLink(*p, "all", "\u5bfc\u5165\u672c\u7ad9\u6240\u6709\u4f1a\u5458ID", frontend.MemberMessageComposePath, url.Values{"who": {"all"}}))
		}
		view.Compose.Imports = append(view.Compose.Imports, nativeMessageLink(*p, "admin", "\u5bfc\u5165\u680f\u76ee\u7ba1\u7406\u5458/\u7248\u4e3bID", frontend.MemberMessageComposePath, url.Values{"who": {"admin"}}))
	}
	view.Compose.Imports = append(view.Compose.Imports, nativeMessageLink(*p, "friend", "\u5bfc\u5165\u6211\u7684\u597d\u53cbID", frontend.MemberMessageComposePath, url.Values{"who": {"friend"}}))
	if p.action != "gomod" {
		return nativeMessageRendered(*p, view)
	}
	if r.Method != http.MethodPost || nativeMessageCheckToken(*p, "send", false) != nil {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	// Validate the real input form and every advertised target before any send.
	if e := frontend.MemberMessageValidateView(view); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	wait, e := s.Pages.setting("KL_CheckIPTime")
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	limit, e := s.Pages.setting("KL_SendMSGCount")
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	previous, _ := p.session.GetText("content")
	if s.Visits == nil || s.Now == nil {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	// Latest native48cell GetUserInfo populates the ORIGINAL common-phase user
	// cache. Do not replace actionTime/actionState with a later user-table read.
	if p.page.user == nil || !p.page.user.LatestProfileFieldsRead || p.page.user.SiteID != p.scope.SiteID || p.page.user.UserID != p.scope.UserID {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	actionTime, actionState := p.page.user.ActionTime, p.page.user.ActionState
	steps := auth.NativeMemberMessageSendSteps{Clock: s.clock, Elapsed: func(c context.Context) (int64, error) {
		p.progress.Stage = "source send elapsed WAITING read"
		return s.Store.MessageElapsed(c, p.scope, p.page.ip)
	}, CountToday: func(c context.Context) (int64, error) {
		p.progress.Stage = "source send daily MAX read"
		return s.Store.MessageCountToday(c, p.scope)
	}, Locked: func(c context.Context) (int64, error) {
		p.progress.Stage = "source send LOCK read"
		return s.Store.MessageLocked(c, p.scope)
	}, Exists: func(c context.Context, t legacy.Text) (bool, error) {
		p.progress.Stage = "source send recipient exists read"
		return s.Store.MessageRecipientExists(c, p.scope, t)
	}, Blacklisted: func(c context.Context, t legacy.Text) (bool, error) {
		p.progress.Stage = "source send recipient blacklist read"
		return s.Store.MessageRecipientBlocked(c, p.scope, t)
	}}
	steps.Insert = func(c context.Context, m *auth.WAPMessageRecord, all bool) (auth.NativeMemberMessageReceipt, error) {
		p.progress.Stage = "source ordinary inbox insert"
		if all {
			p.progress.Stage = "source ALL AddALL insert"
		} else if m != nil && m.IsNew == 2 {
			p.progress.Stage = "source ordinary outbox insert"
		}
		if !p.session.SetString(nativeMessageTokenKey(*p, "send")+":pending", "1") {
			return auth.NativeMemberMessageReceipt{}, auth.ErrNativeMemberMessage
		}
		return s.Store.InsertMessage(c, p.scope, m, all)
	}
	steps.SetSessionContent = func(t legacy.Text) error {
		p.progress.Stage = "source send Session content write"
		if !p.session.SetText("content", t) {
			return auth.ErrNativeMemberMessage
		}
		p.progress.SessionContentWritten = true
		p.progress.RetryForbidden = true
		return nil
	}
	steps.Visit = func(c context.Context) error {
		p.progress.Stage = "source send VisiteCount"
		frame, e := s.Pages.VisitFrame(c, r, p.values, p.session, p.page, legacy.TextFromString("\u53d1\u4e86\u4e00\u6761\u7ad9\u5185\u4fe1\u606f\uff01"), legacy.TextFromString(p.page.envelope.Site.SiteName))
		if e != nil {
			return e
		}
		visit, e := s.Visits.ExecuteVisit(c, frame)
		p.progress.Visits = append(p.progress.Visits, visit)
		p.progress.RetryForbidden = p.progress.RetryForbidden || visit.RetryForbidden
		return e
	}
	steps.Action7 = func(c context.Context) (auth.NativeMemberMessageActionResult, error) {
		p.progress.Stage = "source cached Action7 decision"
		return auth.NativeMemberMessageAction7(c, auth.NativeMemberMessageActionInput{Scope: p.scope, ActionTime: actionTime, ActionState: actionState, Version: p.page.envelope.Site.Version, MoneyName: p.page.envelope.Site.SiteMoneyName}, auth.NativeMemberMessageActionSteps{Clock: s.clock, Progress: func(c context.Context) (auth.NativeMemberMessageReceipt, error) {
			p.progress.Stage = "source Action7 progress"
			return s.Store.ProgressMessageAction7(c, p.scope)
		}, Count: func(c context.Context) (int64, error) {
			p.progress.Stage = "source Action7 completed count"
			return s.Store.CountMessageCompletedActions(c, p.scope)
		}, Reward: func(c context.Context, m, x int64) (auth.NativeMemberMessageReceipt, error) {
			p.progress.Stage = "source Action7 reward"
			return s.Store.RewardMessageAction(c, p.scope, m, x)
		}, BankLog: func(c context.Context, m int64, amountText, remark string) (auth.NativeMemberMessageReceipt, error) {
			p.progress.Stage = "source Action7 bank log"
			return s.Store.MessageActionBankLog(c, p.scope, m, amountText, p.page.user.Nickname, p.page.ip, remark)
		}})
	}
	p.progress.Stage = "source send title and pre-SQL validation"
	sent, e := auth.NativeMemberMessageSend(ctx, auth.NativeMemberMessageSendInput{Scope: p.scope, Title: title, Content: content, Recipients: recipients, Nickname: legacy.TextFromString(p.page.user.Nickname), Role: legacy.TextFromString(p.page.user.ManagerLevel), ForwardID: legacy.TextFromString(p.idText), PreviousContent: previous, IsAdmin: isAdmin, ClassAdmin: classAdmin, WaitText: wait, LimitText: limit}, steps)
	p.progress.Receipts = append(p.progress.Receipts, sent.Receipts...)
	p.progress.SessionContentWritten = p.progress.SessionContentWritten || sent.SessionContentWritten
	p.progress.RetryForbidden = p.progress.RetryForbidden || sent.RetryForbidden
	if e != nil {
		return s.sendDiagnostic(p, view, sent, wait.String(), limit.String(), e)
	}
	if e := nativeMessageConsumeToken(*p, "send"); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if sent.TaskCompleted {
		return nativeMessageTaskTerminal(*p, sent)
	}
	if sent.Noop {
		return nativeMessageNoopTerminal(*p, "send")
	}
	message := auth.NativeMemberMessageResultText(sent.Code, wait.String(), limit.String())
	if sent.Code != "OK" {
		view.Outcome = frontend.MemberMessageOutcome(sent.Code)
		view.Message = message
		form, e := s.form(*p, sent.Title, content, recipients)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		view.Compose.Form = form
		return nativeMessageRendered(*p, view)
	}
	continueLink := nativeMessageSendContinueLink(*p)
	view = nativeMessageBaseView(*p)
	view.Outcome = frontend.MemberMessageOK
	view.Receipt = &frontend.MemberMessageReceipt{Operation: "send", Message: message, WriteConfirmed: true, ReadbackConfirmed: true, Continue: &continueLink}
	result, e := nativeMessageRendered(*p, view)
	if e != nil {
		return result, e
	}
	return nativeMessageSendTimer(*p, result)
}

func (s NativeMemberMessageService) save(ctx context.Context, r *http.Request, p *nativeMessagePage) (frontend.MemberMessageResult, error) {
	if e := nativeMessageAdmitDisplay(p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if e := nativeMessageCheckToken(*p, "save", r.Method == http.MethodGet); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	numeric, e := auth.NativeMemberMessageIsNumeric(legacy.TextFromString(p.idText))
	if e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if numeric {
		if !p.session.SetString(nativeMessageTokenKey(*p, "save")+":pending", "1") {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		receipt, e := s.Store.SaveMessage(ctx, p.scope, p.id)
		if e := p.receipt(receipt, e); e != nil {
			return frontend.MemberMessageResult{}, e
		}
	}
	if e := nativeMessageConsumeToken(*p, "save"); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	// Preserve redirect-before-Count/List, including original nonnumeric no-op.
	return frontend.MemberMessageResult{Status: http.StatusFound, RedirectURL: nativeMessageURL(*p, frontend.MemberMessageListPath, url.Values{"issystem": {"2"}, "action": {"class"}}), SetCookies: slices.Clone(p.cookies)}, nil
}

func (s NativeMemberMessageService) delete(ctx context.Context, r *http.Request, p *nativeMessagePage) (frontend.MemberMessageResult, error) {
	operation := strings.TrimPrefix(p.action, "go")
	if operation != "del" && operation != "delall" && operation != "delother" {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	// A missing/invalid system parameter is retained for the source no-SQL
	// delete branch; do not canonicalize it into an inbox-wide deletion.
	querySystem := p.systemQuery
	if e := nativeMessageAdmitDisplay(p); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if !strings.HasPrefix(p.action, "go") {
		if r.Method != http.MethodGet {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
		token, e := nativeMessageToken(*p, operation, true)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		view := nativeMessageBaseView(*p)
		view.Outcome = frontend.MemberMessageConfirm
		extra := url.Values{"action": {"go" + operation}, "id": {p.idText}}
		if querySystem == nil {
			extra["issystem"] = nil
		} else {
			extra["issystem"] = []string{*querySystem}
		}
		// Both action URL and hidden fields preserve original QueryString ID/page.
		view.Delete = &frontend.MemberMessageDelete{Operation: operation, Confirmation: &frontend.MemberMessageConfirmation{Method: "POST", ActionURL: nativeMessageURL(*p, frontend.MemberMessageDeletePath, extra), Label: nativeMessageLang("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES", p.page.context.Lang), HiddenFields: nativeMessageHidden(*p, "go"+operation, token, frontend.NativeHiddenField{Name: "id", Value: p.idText})}}
		return nativeMessageRendered(*p, view)
	}
	if e := nativeMessageCheckToken(*p, operation, r.Method == http.MethodGet); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	peer := int64(0)
	if operation == "delother" {
		m, e := s.Store.ReadMessage(ctx, p.scope, p.id)
		if e != nil {
			return frontend.MemberMessageResult{}, e
		}
		if m == nil {
			return nativeMessageOutcome(*p, frontend.MemberMessageNotFound, "\u4fe1\u606f\u4e0d\u5b58\u5728\uff01")
		}
		peer = m.UserID
	}
	if !p.session.SetString(nativeMessageTokenKey(*p, operation)+":pending", "1") {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	receipt, e := s.Store.DeleteMessages(ctx, repository.NativeMemberMessageDelete{Scope: p.scope, ID: p.id, PeerID: peer, Operation: operation, Types: p.types, System: querySystem})
	if e := p.receipt(receipt, e); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if e := nativeMessageConsumeToken(*p, operation); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	if receipt.Noop {
		return nativeMessageNoopTerminal(*p, operation)
	}
	view := nativeMessageBaseView(*p)
	view.Outcome = frontend.MemberMessageOK
	view.Receipt = &frontend.MemberMessageReceipt{Operation: operation, Message: nativeMessageLang("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!", p.page.context.Lang), WriteConfirmed: receipt.Confirmed, ReadbackConfirmed: receipt.ReadbackConfirmed}
	return nativeMessageRendered(*p, view)
}
