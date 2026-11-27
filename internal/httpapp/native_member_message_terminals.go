package httpapp

import (
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func nativeMessageTaskTerminal(p nativeMessagePage, sent auth.NativeMemberMessageSendResult) (frontend.MemberMessageResult, error) {
	if !sent.TaskCompleted || sent.Noop || sent.Sent <= 0 || sent.Message == "" || len(sent.Receipts) == 0 {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	for _, receipt := range sent.Receipts {
		if !receipt.Confirmed || !receipt.ReadbackConfirmed {
			return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
		}
	}
	view := nativeMessageBaseView(p)
	view.Outcome = frontend.MemberMessageOutcome("TASK_COMPLETED")
	view.Terminal = &frontend.MemberMessageTerminal{Operation: "send", Message: sent.Message, TaskCompleted: true, WriteConfirmed: true, ReadbackConfirmed: true}
	return nativeMessageRendered(p, view)
}

func nativeMessageNoopTerminal(p nativeMessagePage, operation string) (frontend.MemberMessageResult, error) {
	if operation != "send" && operation != "delall" {
		return frontend.MemberMessageResult{}, auth.ErrNativeMemberMessage
	}
	message := nativeMessageLang("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!", p.page.context.Lang)
	if operation == "send" {
		message = auth.NativeMemberMessageResultText("OK", "", "")
	}
	view := nativeMessageBaseView(p)
	view.Outcome = frontend.MemberMessageOutcome("NOOP")
	view.Terminal = &frontend.MemberMessageTerminal{Operation: operation, Message: message, NoopAcknowledged: true}
	if operation == "send" {
		link := nativeMessageSendContinueLink(p)
		view.Terminal.Continue = &link
	}
	result, e := nativeMessageRendered(p, view)
	if e != nil || operation != "send" {
		return result, e
	}
	return nativeMessageSendTimer(p, result)
}

func nativeMessageSendContinueLink(p nativeMessagePage) frontend.MemberMessageLink {
	if p.toIDText != "" {
		return nativeMessageLink(p, "continue", "\u8fd4\u56de\u4e0a\u7ea7", frontend.MemberMessageDetailPath, url.Values{"id": {p.toIDText}})
	}
	return nativeMessageLink(p, "continue", "\u8fd4\u56de\u4e0a\u7ea7", frontend.MemberMessageListPath, url.Values{"action": {"class"}})
}

func nativeMessageSendTimer(p nativeMessagePage, result frontend.MemberMessageResult) (frontend.MemberMessageResult, error) {
	if p.toIDText == "" {
		return result, nil
	}
	link := nativeMessageURL(p, frontend.MemberMessageDetailPath, url.Values{"id": {p.toIDText}})
	if e := frontend.MemberMessageURL(link, p.page.context); e != nil {
		return frontend.MemberMessageResult{}, e
	}
	result.RefreshSeconds = 3
	result.RefreshURL = link
	return result, nil
}
