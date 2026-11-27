package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const (
	nativeAdminForumReviewCSRF = "NativeAdminForumReview:CSRF"
	nativeAdminForumReviewReservation = "NativeAdminForumReview:Reservation"
	nativeAdminForumReviewFlashKey = "NativeAdminForumReview:Flash"
)

var nativeAdminForumReviewQueryFields = []string{"DropDownList1", "TextBox1", "TextBox2", "TextBox3", "tb_page", "tb_pagecount", "classid", "tositeid", "q", "status", "page", "pagesize", "sort", "direction"}

// The binder must construct the actual backend-only global WEB list query.
// It cannot be substituted with an empty callback, the current site-scoped
// NativeAdminReads.forum, or an HTTP self-call while the Session lock is held.
type NativeAdminForumReviewBinderFactory func(context.Context, legacy.RequestValues, auth.NativeAdminForumReviewRequest, auth.NativeAdminForumReviewAuthorizer) (auth.NativeAdminForumReviewBinder, error)

type NativeAdminForumReviewService struct {
	reads *NativeAdminReads
	command func(auth.NativeAdminForumReviewAuthorizer) (auth.NativeAdminForumReviewWriter, error)
	bind NativeAdminForumReviewBinderFactory
}

func NewNativeAdminForumReviewService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema, bind NativeAdminForumReviewBinderFactory) (*NativeAdminForumReviewService, error) {
	if reads == nil || bind == nil { return nil, auth.ErrNativeAdminForumReviewPending }
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil { return nil, err }
	s := &NativeAdminForumReviewService{reads: reads, bind: bind}
	s.command = func(a auth.NativeAdminForumReviewAuthorizer) (auth.NativeAdminForumReviewWriter, error) { return repository.NewNativeAdminDirectForumReviewRepository(pool, schema, a) }
	if _, err := s.command(&nativeAdminForumReviewAuthorizer{}); err != nil { return nil, err }
	return s, nil
}

func (s *NativeAdminReads) InstallNativeAdminForumReview(service *NativeAdminForumReviewService) error {
	if s == nil || service == nil || service.reads != s || service.command == nil || service.bind == nil || s.forumReview != nil { return auth.ErrNativeAdminForumReviewPending }
	s.forumReview = service
	return nil
}

func nativeAdminForumReviewInput(values legacy.RequestValues) (auth.NativeAdminForumReviewRequest, error) {
	var result auth.NativeAdminForumReviewRequest
	for _, field := range values.Query {
		allowed := false
		for _, name := range nativeAdminForumReviewQueryFields { allowed = allowed || strings.EqualFold(field.Name.String(), name) }
		if !allowed { return result, auth.ErrNativeAdminForumReviewInput }
	}
	seen := map[string]bool{}
	for _, field := range values.Form {
		name := strings.ToLower(field.Name.String())
		allowed := name == "commandtype" || name == "hidhangbiaoshis" || name == "csrf" || name == "chkselect" || name == "chkall" || name == "bt_go" || name == "bt_dosearch"
		for _, permitted := range nativeAdminForumReviewQueryFields { allowed = allowed || name == strings.ToLower(permitted) }
		if !allowed || seen[name] && name != "chkselect" { return result, auth.ErrNativeAdminForumReviewInput }
		seen[name] = true
	}
	result.Command = strings.ToLower(values.Form.Get("CommandType").String())
	result.Selection = values.Form.Get("hidHangBiaoShis").String()
	if !seen["csrf"] || !seen["commandtype"] || !seen["hidhangbiaoshis"] || result.Command != "check" && result.Command != "uncheck" { return result, auth.ErrNativeAdminForumReviewInput }
	return result, nil
}

// GetRequestValue applies BasePage.ToHtm to the entire CSV before splitting.
// The native Admin adapter preserves its UTF-16 regex order on the admitted
// numeric-checkbox domain; it must not filter separate IDs after earlier DML.
func nativeAdminForumReviewFilterIntent(input auth.NativeAdminForumReviewRequest, filter legacy.InputFilter) (auth.NativeAdminForumReviewRequest, error) {
	command, err := filter.Admin(legacy.TextFromString(input.Command))
	if err != nil { return input, err }
	selection, err := filter.Admin(legacy.TextFromString(input.Selection))
	if err != nil { return input, err }
	input.Command, input.Selection = strings.ToLower(command.String()), selection.String()
	if input.Command != "check" && input.Command != "uncheck" { return input, auth.ErrNativeAdminForumReviewInput }
	return input, nil
}

type nativeAdminForumReviewAuthorizer struct {
	service *NativeAdminForumReviewService
	page *adminPageContext
	request *http.Request
	intent auth.NativeAdminForumReviewRequest
	parts []string
	proof, reservation string
}

func (a *nativeAdminForumReviewAuthorizer) fresh(ctx context.Context, index int, postID, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	var out auth.NativeAdminForumReviewAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || a.request.Method != http.MethodPost || ctx == nil || a.proof == "" || a.reservation == "" { return out, auth.ErrNativeAdminForumReviewPending }
	if err := ctx.Err(); err != nil { return out, err }
	if a.intent.Command == "check" && desired != 0 || a.intent.Command == "uncheck" && desired != 1 || a.intent.Command != "check" && a.intent.Command != "uncheck" { return out, auth.ErrNativeAdminForumReviewInput }
	if index == -1 {
		if postID != 0 { return out, auth.ErrNativeAdminForumReviewInput }
	} else {
		if index < 0 || index >= len(a.parts) { return out, auth.ErrNativeAdminForumReviewInput }
		id, err := legacy.ParseInt64(a.parts[index])
		if err != nil || id != postID || id <= 0 { return out, auth.ErrNativeAdminForumReviewInput }
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	reservation, _ := a.page.session.GetString(nativeAdminForumReviewReservation)
	if proof != a.proof || subtle.ConstantTimeCompare([]byte(reservation), []byte(a.reservation)) != 1 { return out, repository.ErrNativeAdminDirectForumReviewDenied }
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil { return out, err }
	if !ok || actor == nil || owner == nil || actor.ManagerLevel != "00" { return out, repository.ErrNativeAdminDirectForumReviewDenied }
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil { return out, err }
	if services.Identity == nil || services.Identity.UserID != actor.UserID || services.Identity.SiteID != siteID || services.Identity.ManagerLevel.String() != "00" || services.Authorization == nil { return out, repository.ErrNativeAdminDirectForumReviewDenied }
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil { return out, err }
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 { return out, repository.ErrNativeAdminDirectForumReviewDenied }
	out = auth.NativeAdminForumReviewAdmission{ScopeSiteID: siteID, ActorID: actor.UserID, ActorSiteID: actor.SiteID, OwnerID: owner.UserID, ActorRole: "00", Index: index, PostID: postID, Desired: desired}
	if !out.ScopeValid() { return auth.NativeAdminForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied }
	return out, nil
}

func (a *nativeAdminForumReviewAuthorizer) AuthorizeNativeAdminForumReviewBatch(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	if a == nil || request != a.intent { return auth.NativeAdminForumReviewAdmission{}, auth.ErrNativeAdminForumReviewInput }
	return a.fresh(ctx, -1, 0, desired)
}

func (a *nativeAdminForumReviewAuthorizer) AuthorizeNativeAdminForumReviewItem(ctx context.Context, index int, id, desired int64) (auth.NativeAdminForumReviewAdmission, error) { return a.fresh(ctx, index, id, desired) }

func (a *nativeAdminForumReviewAuthorizer) RevalidateNativeAdminForumReview(ctx context.Context, before auth.NativeAdminForumReviewAdmission) error {
	after, err := a.fresh(ctx, before.Index, before.PostID, before.Desired)
	if err != nil { return err }
	if after != before { return repository.ErrNativeAdminDirectForumReviewDenied }
	return nil
}

type nativeAdminForumReviewFlash struct { Result auth.NativeAdminForumReviewResult; Status int }

func nativeAdminForumReviewStatus(result auth.NativeAdminForumReviewResult, err error) int {
	if result.Unconfirmed { return http.StatusServiceUnavailable }
	if err == nil && result.Complete { return http.StatusOK }
	if errors.Is(err, auth.ErrNativeAdminForumReviewInput) { return http.StatusBadRequest }
	if errors.Is(err, repository.ErrNativeAdminDirectForumReviewDenied) { return http.StatusForbidden }
	if errors.Is(err, repository.ErrNativeAdminDirectForumReviewConflict) { return http.StatusConflict }
	return http.StatusServiceUnavailable
}

func nativeAdminForumReviewMessage(result auth.NativeAdminForumReviewResult) string {
	matched, changed := 0, 0
	for _, entry := range result.Entries { if entry.Matched { matched++ }; if entry.Changed { changed++ } }
	message := "\u5df2\u5904\u7406 " + strconv.Itoa(len(result.Entries)) + " \u9879\uff0c\u5339\u914d " + strconv.Itoa(matched) + " \u9879\uff0c\u5b8c\u6574\u56de\u8bfb\u786e\u8ba4\u4fee\u6539 " + strconv.Itoa(changed) + " \u9879\u3002"
	if result.Unconfirmed { return message + "\u540e\u7eed\u9879\u53ef\u80fd\u5df2\u6539\u53d8\u4f46\u672a\u786e\u8ba4\uff1b\u5df2\u505c\u6b62\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002" }
	if !result.Complete { message += "\u64cd\u4f5c\u5df2\u505c\u6b62\uff0c\u5df2\u786e\u8ba4\u9879\u4e0d\u56de\u6eda\u3002" }
	return message
}

func nativeAdminForumReviewTakeFlash(page *adminPageContext) (string, int, error) {
	raw, _ := page.session.GetString(nativeAdminForumReviewFlashKey)
	if raw == "" { return "", 0, nil }
	if !page.session.SetString(nativeAdminForumReviewFlashKey, "") { return "", 0, auth.ErrNativeAdminForumReviewPending }
	var flash nativeAdminForumReviewFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil { return "", 0, err }
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 { return "", 0, auth.ErrNativeAdminForumReviewPending }
	switch flash.Status { case 200, 400, 403, 409, 503: default: return "", 0, auth.ErrNativeAdminForumReviewPending }
	return nativeAdminForumReviewMessage(flash.Result), flash.Status, nil
}

func (s *NativeAdminForumReviewService) handle(ctx context.Context, r *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.command == nil || s.bind == nil || page == nil || page.session == nil || r == nil || r.Method != http.MethodPost { return Response{}, auth.ErrNativeAdminForumReviewPending }
	intent, err := nativeAdminForumReviewInput(page.values)
	if err != nil { return nativeAdminReadPending(page, http.StatusBadRequest, "\u5ba1\u6838\u8868\u5355\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil }
	patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil { return Response{}, err }
	intent, err = nativeAdminForumReviewFilterIntent(intent, legacy.InputFilter{KLIn: patterns.String()})
	if err != nil { return nativeAdminReadPending(page, http.StatusBadRequest, "\u5ba1\u6838\u8f93\u5165\u5904\u7406\u5931\u8d25\uff1b\u672a\u5199\u5165\u3002"), nil }
	token, _ := page.session.GetString(nativeAdminForumReviewCSRF)
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 { return nativeAdminReadPending(page, http.StatusForbidden, "\u5ba1\u6838\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u5199\u5165\u3002"), nil }
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" { return page.redirect("/admin/login.html"), nil }
	if !page.session.SetString(nativeAdminForumReviewCSRF, "") || !page.session.SetString(nativeAdminForumReviewReservation, token) { return Response{}, auth.ErrNativeAdminForumReviewPending }
	defer page.session.SetString(nativeAdminForumReviewReservation, "")
	authorizer := &nativeAdminForumReviewAuthorizer{service: s, page: page, request: r, intent: intent, parts: strings.Split(intent.Selection, ","), proof: proof, reservation: token}
	result := auth.NativeAdminForumReviewResult{Version: 1, Command: intent.Command, Entries: []auth.NativeAdminForumReviewEntry{}, FailedIndex: -1}
	desired := int64(0); if intent.Command == "uncheck" { desired = 1 }
	_, commandErr := authorizer.fresh(ctx, -1, 0, desired)
	var writer auth.NativeAdminForumReviewWriter
	if commandErr == nil { writer, commandErr = s.command(authorizer) }
	if commandErr == nil {
		binder, err := s.bind(ctx, page.values, intent, authorizer)
		commandErr = err
		if commandErr == nil {
			service, err := auth.NewNativeAdminForumReview(writer, binder)
			commandErr = err
			if commandErr == nil { result, commandErr = service.Apply(ctx, intent) }
		}
	}
	if !page.session.SetString(nativeAdminForumReviewReservation, "") {
		commandErr = errors.Join(commandErr, auth.ErrNativeAdminForumReviewPending)
		result.Complete = false
		if result.FailureStage == "" { result.FailureStage = "reservation-cleanup" }
	}
	flash := nativeAdminForumReviewFlash{Result: result, Status: nativeAdminForumReviewStatus(result, commandErr)}
	encoded, err := json.Marshal(flash)
	if err != nil || !page.session.SetString(nativeAdminForumReviewFlashKey, string(encoded)) { return nativeAdminReadPending(page, http.StatusServiceUnavailable, nativeAdminForumReviewMessage(result)), nil }
	query := url.Values{}
	for _, name := range nativeAdminForumReviewQueryFields {
		value := page.values.Form.Get(name); if value == nil { value = page.values.Query.Get(name) }
		if value != nil { query.Set(name, value.String()) }
	}
	path := "/admin/forum.html"; if len(query) != 0 { path += "?"+query.Encode() }
	response := page.redirect(path); response.Status = http.StatusSeeOther; response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
