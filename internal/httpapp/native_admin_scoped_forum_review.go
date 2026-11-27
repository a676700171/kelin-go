package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const (
	nativeAdminScopedForumReviewCSRF        = "NativeAdminScopedForumReview:CSRF"
	nativeAdminScopedForumReviewReservation = "NativeAdminScopedForumReview:Reservation"
	nativeAdminScopedForumReviewFlashKey    = "NativeAdminScopedForumReview:Flash"
	nativeAdminScopedForumTokenProofKey     = "NativeAdminScopedForumReview:Proof"
)

func nativeAdminScopedForumBindTokens(page *adminPageContext) error {
	if page == nil || page.session == nil {
		return auth.ErrNativeAdminForumReviewPending
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return auth.ErrNativeAdminForumReviewPending
	}
	issued, _ := page.session.GetString(nativeAdminScopedForumTokenProofKey)
	if issued == proof {
		return nil
	}
	for _, key := range []string{"NativeAdminForumRead:CSRF", nativeAdminScopedForumReviewCSRF, nativeAdminScopedForumReviewReservation, nativeAdminScopedForumReviewFlashKey} {
		if !page.session.SetString(key, "") {
			return auth.ErrNativeAdminForumReviewPending
		}
	}
	if !page.session.SetString(nativeAdminScopedForumTokenProofKey, proof) {
		return auth.ErrNativeAdminForumReviewPending
	}
	return nil
}

func nativeAdminScopedForumReviewTakeFlash(page *adminPageContext) (string, int, error) {
	raw, _ := page.session.GetString(nativeAdminScopedForumReviewFlashKey)
	if raw == "" {
		return "", 0, nil
	}
	var flash nativeAdminForumReviewFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		return "", 0, err
	}
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 {
		return "", 0, auth.ErrNativeAdminForumReviewPending
	}
	switch flash.Status {
	case 200, 400, 403, 409, 503:
	default:
		return "", 0, auth.ErrNativeAdminForumReviewPending
	}
	if !page.session.SetString(nativeAdminScopedForumReviewFlashKey, "") {
		return "", 0, auth.ErrNativeAdminForumReviewPending
	}
	return nativeAdminForumReviewMessage(flash.Result), flash.Status, nil
}

type nativeAdminScopedForumReviewAuthorizer struct {
	service            *NativeAdminScopedForumPageService
	page               *adminPageContext
	request            *http.Request
	intent             auth.NativeAdminForumReviewRequest
	parts              []string
	proof, reservation string
}

func (a *nativeAdminScopedForumReviewAuthorizer) fresh(ctx context.Context, index int, postID, desired int64) (auth.NativeAdminScopedForumReviewAdmission, error) {
	var out auth.NativeAdminScopedForumReviewAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || a.request.Method != http.MethodPost || ctx == nil || a.proof == "" || a.reservation == "" {
		return out, auth.ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if a.intent.Command == "check" && desired != 0 || a.intent.Command == "uncheck" && desired != 1 || a.intent.Command != "check" && a.intent.Command != "uncheck" {
		return out, auth.ErrNativeAdminForumReviewInput
	}
	if index == -1 {
		if postID != 0 {
			return out, auth.ErrNativeAdminForumReviewInput
		}
	} else {
		if index < 0 || index >= len(a.parts) {
			return out, auth.ErrNativeAdminForumReviewInput
		}
		id, err := legacy.ParseInt64(a.parts[index])
		if err != nil || id != postID || id <= 0 {
			return out, auth.ErrNativeAdminForumReviewInput
		}
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	reservation, _ := a.page.session.GetString(nativeAdminScopedForumReviewReservation)
	if proof != a.proof || subtle.ConstantTimeCompare([]byte(reservation), []byte(a.reservation)) != 1 {
		return out, repository.ErrNativeAdminDirectForumReviewDenied
	}
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil {
		return out, err
	}
	if !ok || actor == nil || owner == nil || actor.ManagerLevel != "01" || actor.SiteID != siteID || owner.IsCheckSite == 1 {
		return out, repository.ErrNativeAdminDirectForumReviewDenied
	}
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil {
		return out, err
	}
	if services.Identity == nil || services.Identity.UserID != actor.UserID || services.Identity.SiteID != siteID || services.Identity.ManagerLevel.String() != "01" || services.Authorization == nil {
		return out, repository.ErrNativeAdminDirectForumReviewDenied
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil {
		return out, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 {
		return out, repository.ErrNativeAdminDirectForumReviewDenied
	}
	out = auth.NativeAdminScopedForumReviewAdmission{SiteID: siteID, ActorID: actor.UserID, OwnerID: owner.UserID, Role: "01", Index: index, PostID: postID, Desired: desired}
	if !out.ScopeValid() {
		return auth.NativeAdminScopedForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	return out, nil
}

func (a *nativeAdminScopedForumReviewAuthorizer) AuthorizeNativeAdminScopedForumReviewBatch(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminScopedForumReviewAdmission, error) {
	if a == nil || request != a.intent {
		return auth.NativeAdminScopedForumReviewAdmission{}, auth.ErrNativeAdminForumReviewInput
	}
	return a.fresh(ctx, -1, 0, desired)
}

func (a *nativeAdminScopedForumReviewAuthorizer) AuthorizeNativeAdminScopedForumReviewItem(ctx context.Context, index int, id, desired int64) (auth.NativeAdminScopedForumReviewAdmission, error) {
	return a.fresh(ctx, index, id, desired)
}

func (a *nativeAdminScopedForumReviewAuthorizer) RevalidateNativeAdminScopedForumReview(ctx context.Context, before auth.NativeAdminScopedForumReviewAdmission) error {
	after, err := a.fresh(ctx, before.Index, before.PostID, before.Desired)
	if err != nil {
		return err
	}
	if after != before {
		return repository.ErrNativeAdminDirectForumReviewDenied
	}
	return nil
}

func (s *NativeAdminScopedForumPageService) handleReview(ctx context.Context, request *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.reads == nil || s.command == nil || ctx == nil || request == nil || page == nil || page.session == nil || request.Method != http.MethodPost {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	intent, err := nativeAdminForumReviewInput(page.values)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "Invalid scoped review form; no write attempted."), nil
	}
	patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	intent, err = nativeAdminForumReviewFilterIntent(intent, legacy.InputFilter{KLIn: patterns.String()})
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "Invalid scoped review input; no write attempted."), nil
	}
	token, _ := page.session.GetString(nativeAdminScopedForumReviewCSRF)
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 {
		return nativeAdminReadPending(page, http.StatusForbidden, "Review form expired; no write attempted."), nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if !page.session.SetString(nativeAdminScopedForumReviewCSRF, "") || !page.session.SetString(nativeAdminScopedForumReviewReservation, token) {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	defer page.session.SetString(nativeAdminScopedForumReviewReservation, "")
	authorizer := &nativeAdminScopedForumReviewAuthorizer{service: s, page: page, request: request, intent: intent, parts: strings.Split(intent.Selection, ","), proof: proof, reservation: token}
	desired := int64(0)
	if intent.Command == "uncheck" {
		desired = 1
	}
	result := auth.NativeAdminForumReviewResult{Version: 1, Command: intent.Command, Entries: []auth.NativeAdminForumReviewEntry{}, FailedIndex: -1}
	_, commandErr := authorizer.fresh(ctx, -1, 0, desired)
	if commandErr != nil && errors.Is(commandErr, repository.ErrNativeAdminDirectForumReviewDenied) {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u539f\u7248\u5ba1\u6838\u64cd\u4f5c\u4ec5\u5141\u8bb8\u7ad9\u957f\u4e14\u7f51\u7ad9\u672a\u88ab\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbe\u4e3a\u5f3a\u5236\u5ba1\u6838\uff1b\u672a\u5199\u5165\u3002"), nil
	}
	if commandErr == nil {
		writer, err := s.command(authorizer)
		commandErr = err
		if commandErr == nil {
			operation, err := auth.NewNativeAdminScopedForumReview(writer)
			commandErr = err
			if commandErr == nil {
				result, commandErr = operation.Apply(ctx, intent)
			}
		}
	}
	if !page.session.SetString(nativeAdminScopedForumReviewReservation, "") {
		result.Complete = false
		commandErr = errors.Join(commandErr, auth.ErrNativeAdminForumReviewPending)
		if result.FailureStage == "" {
			result.FailureStage = "reservation-cleanup"
		}
	}
	flash := nativeAdminForumReviewFlash{Result: result, Status: nativeAdminForumReviewStatus(result, commandErr)}
	encoded, err := json.Marshal(flash)
	if err != nil || !page.session.SetString(nativeAdminScopedForumReviewFlashKey, string(encoded)) {
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, nativeAdminForumReviewMessage(result)), nil
	}
	query := url.Values{}
	for _, name := range []string{"q", "status", "page", "pagesize", "classid"} {
		value := page.values.Form.Get(name)
		if value == nil {
			value = page.values.Query.Get(name)
		}
		if value != nil {
			query.Set(name, value.String())
		}
	}
	path := "/admin/forum.html"
	if len(query) != 0 {
		path += "?" + query.Encode()
	}
	response := page.redirect(path)
	response.Status = http.StatusSeeOther
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
