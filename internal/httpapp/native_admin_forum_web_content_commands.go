package httpapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s *NativeAdminForumWebContentService) InstallNativeScopedCommands(writer NativeAdminForumWebContentScopedCommandWriter) error {
	if s == nil || s.registered || !s.reviewInstalled || !nativeMemberLoginMissing(s.scopedCommands) || nativeMemberLoginMissing(writer) || writer.NativeAdminForumWebContentCommandPool() != s.pool {
		return ErrNativeAdminForumWebContent
	}
	s.scopedCommands = writer
	return nil
}

type nativeAdminForumWebContentCommandAuthorizer struct {
	service *NativeAdminForumWebContentService
	page    *adminPageContext
	base    nativeAdminForumWebContentAdmission
	request NativeAdminForumWebContentScopedCommandRequest
}

func (a *nativeAdminForumWebContentCommandAuthorizer) fresh(ctx context.Context) error {
	if a == nil || a.service == nil || a.page == nil || a.base.global || !slices.Contains([]string{"top", "canceltop", "good", "cancelgood", "myitem", "mytopic"}, a.request.Command) {
		return repository.ErrNativeAdminDirectForumReviewDenied
	}
	current, logged, allowed, err := a.service.admit(ctx, a.page, false)
	if err != nil || !logged || !allowed || current != a.base {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return ctx.Err()
}

func (a *nativeAdminForumWebContentCommandAuthorizer) AuthorizeNativeAdminForumWebContentCommandBatch(ctx context.Context, request NativeAdminForumWebContentScopedCommandRequest) (NativeAdminForumWebContentScopedCommandAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return NativeAdminForumWebContentScopedCommandAdmission{}, err
	}
	if request != a.request {
		return NativeAdminForumWebContentScopedCommandAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	return NativeAdminForumWebContentScopedCommandAdmission{SiteID: a.base.site, ActorID: a.base.actor, ActorSiteID: a.base.actorSite, OwnerID: a.base.owner, Role: a.base.role, Command: request.Command, Value: request.Value, Index: -1}, nil
}

func (a *nativeAdminForumWebContentCommandAuthorizer) AuthorizeNativeAdminForumWebContentCommandItem(ctx context.Context, index int, id, value int64) (NativeAdminForumWebContentScopedCommandAdmission, error) {
	out, err := a.AuthorizeNativeAdminForumWebContentCommandBatch(ctx, a.request)
	if err != nil {
		return NativeAdminForumWebContentScopedCommandAdmission{}, err
	}
	parts := strings.Split(a.request.Selection, ",")
	if index < 0 || index >= len(parts) || id <= 0 || value != a.request.Value {
		return NativeAdminForumWebContentScopedCommandAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	want, err := legacy.ParseInt64(legacy.TextFromString(parts[index]).Trim().String())
	if err != nil || want != id {
		return NativeAdminForumWebContentScopedCommandAdmission{}, errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	out.Index, out.PostID = index, id
	return out, nil
}

func (a *nativeAdminForumWebContentCommandAuthorizer) RevalidateNativeAdminForumWebContentCommand(ctx context.Context, admission NativeAdminForumWebContentScopedCommandAdmission) error {
	want, err := a.AuthorizeNativeAdminForumWebContentCommandItem(ctx, admission.Index, admission.PostID, admission.Value)
	if err != nil || want != admission {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return nil
}

func nativeAdminForumWebContentCommandValue(command string, c NativeAdminForumWebContentControls, choices repository.NativeAdminForumWebContentChoices) (int64, error) {
	switch command {
	case "top", "good":
		return 1, nil
	case "canceltop", "cancelgood":
		return 0, nil
	case "myitem", "mytopic":
		raw, options := c.TransferClassID, choices.Classes
		if command == "mytopic" {
			raw, options = c.TransferTopicID, choices.Topics
		}
		found := false
		for _, option := range options {
			if option.Value == raw {
				found = true
				break
			}
		}
		if !found || raw == "" {
			return 0, ErrNativeAdminForumWebContentInput
		}
		n, err := legacy.ParseInt64(raw)
		if err != nil || n < 0 || command == "myitem" && n == 0 {
			return 0, ErrNativeAdminForumWebContentInput
		}
		return n, nil
	}
	return 0, ErrNativeAdminForumWebContentInput
}

func nativeAdminForumWebContentCommandReceipt(request NativeAdminForumWebContentScopedCommandRequest, result NativeAdminForumWebContentScopedCommandResult) bool {
	parts := strings.Split(request.Selection, ",")
	if request.Selection == "" {
		return len(result.Entries) == 0 && !result.Complete && result.Refreshes == 0
	}
	if len(result.Entries) > len(parts) || result.Refreshes != 0 {
		return false
	}
	for i, entry := range result.Entries {
		id, err := legacy.ParseInt64(legacy.TextFromString(parts[i]).Trim().String())
		if err != nil || entry.Index != i || entry.PostID != id || entry.Value != request.Value || entry.Matched < 0 || entry.Matched > 1 || entry.Confirmed && !entry.Attempted {
			return false
		}
	}
	if result.Complete {
		if len(result.Entries) != len(parts) || result.FailureStage != "" {
			return false
		}
		for _, entry := range result.Entries {
			if !entry.Attempted || !entry.Confirmed {
				return false
			}
		}
	}
	return true
}

func (s *NativeAdminForumWebContentService) scopedCommandResponse(ctx context.Context, request *http.Request, page *adminPageContext, base nativeAdminForumWebContentAdmission, filter repository.NativeAdminForumWebContentFilter, controls NativeAdminForumWebContentControls, choices repository.NativeAdminForumWebContentChoices, command string, cookies Response) (Response, error) {
	if base.global || command == "del" || nativeMemberLoginMissing(s.scopedCommands) {
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u8be5\u539f\u7248\u547d\u4ee4\u5c1a\u672a\u6574\u5408\u8d44\u683c\uff1b\u672a\u5199\u5165\u3002"), nil
	}
	returnURL, err := nativeAdminForumWebContentReturnURL(false, controls)
	if err != nil {
		return Response{}, err
	}
	klIn, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	selection, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("hidHangBiaoShis"), klIn.String())
	if err != nil {
		return Response{}, err
	}
	value := int64(0)
	if selection.String() != "" {
		value, err = nativeAdminForumWebContentCommandValue(command, controls, choices)
		if err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u539f\u8868\u5355\u9009\u9879\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
	}
	input := NativeAdminForumWebContentScopedCommandRequest{Command: command, Selection: selection.String(), Value: value}
	authorizer := &nativeAdminForumWebContentCommandAuthorizer{service: s, page: page, base: base, request: input}
	var result NativeAdminForumWebContentScopedCommandResult
	var applyErr error
	if input.Selection != "" {
		if err := authorizer.fresh(ctx); err != nil {
			return Response{}, err
		}
		result, applyErr = s.scopedCommands.ApplyNativeAdminForumWebContentCommand(ctx, input, authorizer)
		result.Entries = slices.Clone(result.Entries)
		if !nativeAdminForumWebContentCommandReceipt(input, result) {
			result.Complete = false
			result.FailureStage = "receipt"
			applyErr = errors.Join(applyErr, ErrNativeAdminForumWebContent)
		}
	}
	if input.Selection != "" || nativeAdminForumWebTransferCommand(command) {
		// Original scoped commands bind once after the ordered loop, including
		// a partial failure. This refresh cannot replay any completed DML.
		filter.SearchEvent = false
		if _, err := s.list(ctx, request, page, base, filter); err != nil {
			result.Complete = false
			if result.FailureStage == "" {
				result.FailureStage = "refresh"
			}
			applyErr = errors.Join(applyErr, err)
		} else {
			result.Refreshes = 1
		}
	}
	message := "\u64cd\u4f5c\u5b8c\u6210\u3002"
	if nativeAdminForumWebTransferCommand(command) {
		message = nativeAdminForumWebTransferMessage(input, result)
		if applyErr != nil || input.Selection != "" && !result.Complete {
			if message != "" {
				message += "\n"
			}
			message += "\u64cd\u4f5c\u672a\u5168\u90e8\u786e\u8ba4\uff1b\u5df2\u5b8c\u6210\u7684\u9879\u76ee\u4fdd\u7559\u3002"
		}
	} else if input.Selection == "" {
		message = "\u672a\u9009\u62e9\u8bb0\u5f55\uff1b\u672a\u5199\u5165\u3002"
	} else if applyErr != nil || !result.Complete {
		message = "\u64cd\u4f5c\u672a\u5168\u90e8\u786e\u8ba4\uff1b\u5df2\u5b8c\u6210\u7684\u9879\u76ee\u4fdd\u7559\u3002"
	}
	flash, err := json.Marshal(struct {
		Message       string
		CommandResult NativeAdminForumWebContentScopedCommandResult
	}{message, result})
	prefix := nativeAdminForumWebContentPrefix(false)
	if err != nil || !page.session.SetString(prefix+"Flash", string(flash)) || !page.session.SetString(prefix+"CommandCSRF", "") {
		return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
	}
	redirect := page.redirect(returnURL)
	redirect.Status = http.StatusSeeOther
	redirect.Header["Set-Cookie"] = append(redirect.Header["Set-Cookie"], cookies.Header.Values("Set-Cookie")...)
	return redirect, nil
}
