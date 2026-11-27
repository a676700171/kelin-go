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
	nativeAdminUserDeleteCSRF        = "NativeAdminUserDelete:CSRF"
	nativeAdminUserDeleteReservation = "NativeAdminUserDelete:Reservation"
	nativeAdminUserDeleteFlashKey    = "NativeAdminUserDelete:Flash"
)

type NativeAdminUserDeleteService struct {
	reads   *NativeAdminReads
	command func(auth.NativeAdminUserDeleteAuthorizer) (auth.NativeAdminUserDeleteWriter, error)
}

func NewNativeAdminUserDeleteService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserDeleteSchema) (*NativeAdminUserDeleteService, error) {
	if reads == nil {
		return nil, auth.ErrNativeAdminUserDeleteDependency
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	service := &NativeAdminUserDeleteService{reads: reads}
	service.command = func(authorizer auth.NativeAdminUserDeleteAuthorizer) (auth.NativeAdminUserDeleteWriter, error) {
		return repository.NewNativeAdminDirectUserDeleteRepository(pool, schema, authorizer)
	}
	if _, err := service.command(&nativeAdminUserDeleteAuthorizer{}); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *NativeAdminReads) InstallNativeAdminUserDeletes(service *NativeAdminUserDeleteService) error {
	if s == nil || service == nil || service.reads != s || service.command == nil || s.userDeletes != nil {
		return auth.ErrNativeAdminUserDeleteDependency
	}
	s.userDeletes = service
	return nil
}

func nativeAdminUserDeleteInput(values legacy.RequestValues) (auth.NativeAdminUserDeleteRequest, error) {
	var request auth.NativeAdminUserDeleteRequest
	if len(values.Query) != 0 {
		return request, auth.ErrNativeAdminUserDeleteInput
	}
	seen := map[string]bool{}
	for _, field := range values.Form {
		name := strings.ToLower(field.Name.String())
		allowed := name == "commandtype" || name == "hidhangbiaoshis" || name == "csrf" || name == "chkselect" || name == "chkall" || name == "bt_go" || name == "bt_dosearch"
		for _, queryField := range nativeAdminUserBulkQueryFields {
			allowed = allowed || name == strings.ToLower(queryField)
		}
		if !allowed || seen[name] && name != "chkselect" {
			return request, auth.ErrNativeAdminUserDeleteInput
		}
		seen[name] = true
	}
	request.Command, request.Selection = values.Form.Get("CommandType").String(), values.Form.Get("hidHangBiaoShis").String()
	if !seen["csrf"] || !seen["hidhangbiaoshis"] || request.Command != auth.NativeAdminUserDeleteCommand || request.Selection == "" {
		return request, auth.ErrNativeAdminUserDeleteInput
	}
	return request, nil
}

type nativeAdminUserDeleteAuthorizer struct {
	service            *NativeAdminUserDeleteService
	page               *adminPageContext
	request            *http.Request
	parts              []string
	proof, reservation string
	batch              *auth.NativeAdminUserDeleteAdmission
	frozen             bool
}

func (a *nativeAdminUserDeleteAuthorizer) AuthorizeNativeAdminUserDelete(ctx context.Context, index int, raw string, userID int64) (auth.NativeAdminUserDeleteAdmission, error) {
	var result auth.NativeAdminUserDeleteAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || ctx == nil || a.request.Method != http.MethodPost {
		return result, auth.ErrNativeAdminUserDeleteDependency
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if index < 0 || index >= len(a.parts) || a.parts[index] != raw {
		return result, auth.ErrNativeAdminUserDeleteInput
	}
	expected, err := legacy.ParseInt64(raw)
	if err != nil || expected != userID {
		return result, auth.ErrNativeAdminUserDeleteInput
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	reservation, _ := a.page.session.GetString(nativeAdminUserDeleteReservation)
	if a.proof == "" || proof != a.proof || a.reservation == "" || subtle.ConstantTimeCompare([]byte(reservation), []byte(a.reservation)) != 1 {
		return result, auth.ErrNativeAdminUserDeleteDenied
	}
	if a.batch != nil && a.frozen {
		siteID, actorID, ok := nativeAdminLoginIdentity(a.page.session)
		level, _ := a.page.session.GetString("Cache:ManagerLvl")
		if !ok || siteID != a.batch.ScopeSiteID || actorID != a.batch.ActorID || level != "00" {
			return result, auth.ErrNativeAdminUserDeleteDenied
		}
		result = *a.batch
		result.Index, result.RawUserID, result.UserID = index, raw, userID
		return result, nil
	}
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil {
		return result, err
	}
	if !ok || actor == nil || owner == nil || actor.ManagerLevel != "00" {
		return result, auth.ErrNativeAdminUserDeleteDenied
	}
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil {
		return result, err
	}
	if services.Identity == nil || services.Identity.SiteID != siteID || services.Identity.UserID != actor.UserID || services.Identity.ManagerLevel.String() != "00" {
		return result, auth.ErrNativeAdminUserDeleteDenied
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil {
		return result, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 {
		return result, auth.ErrNativeAdminUserDeleteDenied
	}
	result = auth.NativeAdminUserDeleteAdmission{ScopeSiteID: siteID, ActorID: actor.UserID, ActorSiteID: actor.SiteID, OwnerID: owner.UserID, ActorRole: actor.ManagerLevel, Index: index, UserID: userID, RawUserID: raw}
	if !result.Valid() {
		return auth.NativeAdminUserDeleteAdmission{}, auth.ErrNativeAdminUserDeleteDenied
	}
	batch := result
	a.batch = &batch
	return result, nil
}

func (a *nativeAdminUserDeleteAuthorizer) RevalidateNativeAdminUserDelete(ctx context.Context, before auth.NativeAdminUserDeleteAdmission) error {
	after, err := a.AuthorizeNativeAdminUserDelete(ctx, before.Index, before.RawUserID, before.UserID)
	if err != nil {
		return err
	}
	if after != before {
		return auth.ErrNativeAdminUserDeleteDenied
	}
	return nil
}

func (a *nativeAdminUserDeleteAuthorizer) FreezeNativeAdminUserDeleteBatch(ctx context.Context, before auth.NativeAdminUserDeleteAdmission) error {
	if err := a.RevalidateNativeAdminUserDelete(ctx, before); err != nil {
		return err
	}
	a.frozen = true
	return nil
}

type nativeAdminUserDeleteFlash struct {
	Result auth.NativeAdminUserDeleteResult `json:"result"`
	Status int                              `json:"status"`
}

func nativeAdminUserDeleteStatus(result auth.NativeAdminUserDeleteResult, err error) int {
	if result.Unconfirmed {
		return http.StatusServiceUnavailable
	}
	if err == nil && result.Complete {
		return http.StatusOK
	}
	if errors.Is(err, auth.ErrNativeAdminUserDeleteInput) {
		return http.StatusBadRequest
	}
	if errors.Is(err, auth.ErrNativeAdminUserDeleteDenied) {
		return http.StatusForbidden
	}
	if errors.Is(err, auth.ErrNativeAdminUserDeleteConflict) {
		return http.StatusConflict
	}
	return http.StatusServiceUnavailable
}

func nativeAdminUserDeleteMessage(result auth.NativeAdminUserDeleteResult) string {
	deleted, missing, skipped := 0, 0, 0
	for _, item := range result.Entries {
		switch item.Outcome {
		case auth.NativeAdminUserDeleteConfirmed:
			deleted++
		case auth.NativeAdminUserDeleteMissing:
			missing++
		case auth.NativeAdminUserDeleteSkipped:
			skipped++
		}
	}
	message := "\u5df2\u786e\u8ba4\u5220\u9664 " + strconv.Itoa(deleted) + " \u9879\uff0c\u5df2\u4e0d\u5b58\u5728 " + strconv.Itoa(missing) + " \u9879\uff0c\u975e\u666e\u901a\u4f1a\u5458\u6216\u4fdd\u62a4\u8d26\u53f7\u8df3\u8fc7 " + strconv.Itoa(skipped) + " \u9879\u3002"
	if !result.Complete {
		message += "\u64cd\u4f5c\u5df2\u505c\u6b62\uff0c\u5df2\u6267\u884c\u6b65\u9aa4\u4e0d\u56de\u6eda\u3002"
	}
	if result.FailedIndex >= 0 {
		message += "\u5931\u8d25\u5e8f\u53f7 " + strconv.Itoa(result.FailedIndex+1) + "\u3002"
	}
	if result.Unconfirmed {
		message += "\u53ef\u80fd\u5df2\u90e8\u5206\u5220\u9664\u6216\u56de\u8bfb\u672a\u786e\u8ba4\uff0c\u8bf7\u6838\u5bf9\u5b9e\u9645\u72b6\u6001\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002"
	}
	return message
}

func nativeAdminUserDeleteTakeFlash(page *adminPageContext) (string, int, error) {
	raw, _ := page.session.GetString(nativeAdminUserDeleteFlashKey)
	if raw == "" {
		return "", 0, nil
	}
	if !page.session.SetString(nativeAdminUserDeleteFlashKey, "") {
		return "", 0, auth.ErrNativeAdminUserDeleteDependency
	}
	var flash nativeAdminUserDeleteFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		return "", 0, err
	}
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 {
		return "", 0, auth.ErrNativeAdminUserDeleteDependency
	}
	switch flash.Status {
	case 200, 400, 403, 409, 503:
	default:
		return "", 0, auth.ErrNativeAdminUserDeleteDependency
	}
	return nativeAdminUserDeleteMessage(flash.Result), flash.Status, nil
}

func (s *NativeAdminUserDeleteService) handle(ctx context.Context, r *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.reads == nil || s.command == nil || page == nil || page.session == nil || r == nil || r.Method != http.MethodPost {
		return Response{}, auth.ErrNativeAdminUserDeleteDependency
	}
	intent, err := nativeAdminUserDeleteInput(page.values)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "Invalid ordinary user delete form; no write executed."), nil
	}
	token, _ := page.session.GetString(nativeAdminUserDeleteCSRF)
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 {
		return nativeAdminReadPending(page, http.StatusForbidden, "Delete form expired; no write executed."), nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if !page.session.SetString(nativeAdminUserDeleteCSRF, "") || !page.session.SetString(nativeAdminUserDeleteReservation, token) {
		return Response{}, auth.ErrNativeAdminUserDeleteDependency
	}
	authorizer := &nativeAdminUserDeleteAuthorizer{service: s, page: page, request: r, parts: strings.Split(intent.Selection, ","), proof: proof, reservation: token}
	writer, commandErr := s.command(authorizer)
	result := auth.NativeAdminUserDeleteResult{Version: 1, Entries: []auth.NativeAdminUserDeleteItem{}, FailedIndex: -1}
	if commandErr == nil {
		service, err := auth.NewNativeAdminUserDeletes(authorizer, writer)
		commandErr = err
		if commandErr == nil {
			result, commandErr = service.Apply(ctx, intent)
		}
	}
	if !page.session.SetString(nativeAdminUserDeleteReservation, "") {
		commandErr = errors.Join(commandErr, auth.ErrNativeAdminUserDeleteDependency)
		result.Complete, result.Unconfirmed = false, result.WriteAttempted
	}
	flash := nativeAdminUserDeleteFlash{Result: result, Status: nativeAdminUserDeleteStatus(result, commandErr)}
	encoded, err := json.Marshal(flash)
	if err != nil || !page.session.SetString(nativeAdminUserDeleteFlashKey, string(encoded)) {
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, nativeAdminUserDeleteMessage(result)), nil
	}
	query := url.Values{}
	for _, name := range nativeAdminUserBulkQueryFields {
		if value := page.values.Form.Get(name); value != nil {
			query.Set(name, value.String())
		}
	}
	path := "/admin/usermanage.html"
	if len(query) != 0 {
		path += "?" + query.Encode()
	}
	response := page.redirect(path)
	response.Status = http.StatusSeeOther
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
