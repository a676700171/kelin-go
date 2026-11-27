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
	nativeAdminUserBulkLockCSRF        = "NativeAdminUserBulkLock:CSRF"
	nativeAdminUserBulkLockReservation = "NativeAdminUserBulkLock:Reservation"
	nativeAdminUserBulkLockFlashKey    = "NativeAdminUserBulkLock:Flash"
)

var nativeAdminUserBulkQueryFields = []string{
	"DropDownList1", "DropDownList2", "DropDownList3", "TextBox1", "TextBox2", "TextBox3",
	"TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8", "tb_page", "tb_pagecount", "sort", "direction",
}

type NativeAdminUserBulkLockService struct {
	reads   *NativeAdminReads
	command func(auth.NativeAdminUserBulkLockAuthorizer) (auth.NativeAdminUserBulkLockWriter, error)
}

// Only this constructor is exposed for production; its private factory always
// supplies the concrete guarded repository with the real request-bound producer.
func NewNativeAdminUserBulkLockService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema) (*NativeAdminUserBulkLockService, error) {
	if reads == nil {
		return nil, auth.ErrNativeAdminUserBulkLockDependency
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	service := &NativeAdminUserBulkLockService{reads: reads}
	service.command = func(authorizer auth.NativeAdminUserBulkLockAuthorizer) (auth.NativeAdminUserBulkLockWriter, error) {
		return repository.NewNativeAdminDirectUserBulkLocksRepository(pool, schema, authorizer)
	}
	// Construction admission does not execute a DB read/write. Runtime schema,
	// binding, packet, triggers and foreign keys are repeated on the command lease.
	if _, err := service.command(&nativeAdminUserBulkLockAuthorizer{}); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *NativeAdminReads) InstallNativeAdminUserBulkLocks(service *NativeAdminUserBulkLockService) error {
	if s == nil || service == nil || service.reads != s || service.command == nil || s.userBulkLocks != nil {
		return auth.ErrNativeAdminUserBulkLockDependency
	}
	s.userBulkLocks = service
	return nil
}

func nativeAdminUserBulkLockInput(values legacy.RequestValues) (auth.NativeAdminUserBulkLockRequest, error) {
	var request auth.NativeAdminUserBulkLockRequest
	if len(values.Query) != 0 {
		return request, auth.ErrNativeAdminUserBulkLockInput
	}
	seen := map[string]bool{}
	for _, field := range values.Form {
		name := strings.ToLower(field.Name.String())
		allowed := name == "commandtype" || name == "hidhangbiaoshis" || name == "csrf" || name == "chkselect" || name == "chkall" || name == "bt_go" || name == "bt_dosearch"
		for _, queryField := range nativeAdminUserBulkQueryFields {
			allowed = allowed || name == strings.ToLower(queryField)
		}
		if !allowed || seen[name] && name != "chkselect" {
			return request, auth.ErrNativeAdminUserBulkLockInput
		}
		seen[name] = true
	}
	request.Command = strings.ToLower(values.Form.Get("CommandType").String())
	request.Selection = values.Form.Get("hidHangBiaoShis").String()
	if !seen["csrf"] || !seen["hidhangbiaoshis"] || request.Selection == "" || request.Command != "lock" && request.Command != "unlock" {
		return request, auth.ErrNativeAdminUserBulkLockInput
	}
	return request, nil
}

type nativeAdminUserBulkLockAuthorizer struct {
	service            *NativeAdminUserBulkLockService
	page               *adminPageContext
	request            *http.Request
	intent             auth.NativeAdminUserBulkLockRequest
	parts              []string
	proof, reservation string
	batch              *auth.NativeAdminUserBulkLockAdmission
	frozen             bool
}

func (a *nativeAdminUserBulkLockAuthorizer) AuthorizeNativeAdminUserBulkLock(ctx context.Context, index int, userID, lock int64) (auth.NativeAdminUserBulkLockAdmission, error) {
	var result auth.NativeAdminUserBulkLockAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || ctx == nil || a.request.Method != http.MethodPost {
		return result, auth.ErrNativeAdminUserBulkLockDependency
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if a.intent.Command != "lock" && a.intent.Command != "unlock" || index < 0 || index >= len(a.parts) {
		return result, auth.ErrNativeAdminUserBulkLockInput
	}
	expected, err := legacy.ParseInt64(a.parts[index])
	if err != nil || expected != userID || lock != 1 && a.intent.Command == "lock" || lock != 0 && a.intent.Command == "unlock" {
		return result, auth.ErrNativeAdminUserBulkLockInput
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	reservation, _ := a.page.session.GetString(nativeAdminUserBulkLockReservation)
	if a.proof == "" || proof != a.proof || a.reservation == "" || subtle.ConstantTimeCompare([]byte(reservation), []byte(a.reservation)) != 1 {
		return result, auth.ErrNativeAdminUserBulkLockDenied
	}
	if a.batch != nil && a.frozen {
		siteID, actorID, ok := nativeAdminLoginIdentity(a.page.session)
		level, _ := a.page.session.GetString("Cache:ManagerLvl")
		if !ok || siteID != a.batch.ScopeSiteID || actorID != a.batch.ActorID || level != a.batch.ActorRole {
			return result, auth.ErrNativeAdminUserBulkLockDenied
		}
		result = *a.batch
		result.Index, result.UserID, result.Lock = index, userID, lock
		return result, nil
	}
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil {
		return result, err
	}
	if !ok || actor == nil || owner == nil || actor.ManagerLevel != "00" && actor.ManagerLevel != "01" {
		return result, auth.ErrNativeAdminUserBulkLockDenied
	}
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil {
		return result, err
	}
	if services.Identity == nil || services.Identity.SiteID != siteID || services.Identity.UserID != actor.UserID || services.Identity.ManagerLevel.String() != actor.ManagerLevel {
		return result, auth.ErrNativeAdminUserBulkLockDenied
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil {
		return result, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 {
		return result, auth.ErrNativeAdminUserBulkLockDenied
	}
	result = auth.NativeAdminUserBulkLockAdmission{ScopeSiteID: siteID, ActorID: actor.UserID, ActorSiteID: actor.SiteID, OwnerID: owner.UserID,
		ActorRole: actor.ManagerLevel, Index: index, UserID: userID, Lock: lock}
	if !result.Valid() {
		return auth.NativeAdminUserBulkLockAdmission{}, auth.ErrNativeAdminUserBulkLockDenied
	}
	// Capture identity now, but retain full fresh gates until the command lease
	// freezes the batch immediately before its first guarded effect/result.
	batch := result
	a.batch = &batch
	return result, nil
}

func (a *nativeAdminUserBulkLockAuthorizer) FreezeNativeAdminUserBulkLockBatch(ctx context.Context, before auth.NativeAdminUserBulkLockAdmission) error {
	after, err := a.AuthorizeNativeAdminUserBulkLock(ctx, before.Index, before.UserID, before.Lock)
	if err != nil {
		return err
	}
	if after != before {
		return auth.ErrNativeAdminUserBulkLockDenied
	}
	a.frozen = true
	return nil
}

func (a *nativeAdminUserBulkLockAuthorizer) RevalidateNativeAdminUserBulkLock(ctx context.Context, before auth.NativeAdminUserBulkLockAdmission) error {
	after, err := a.AuthorizeNativeAdminUserBulkLock(ctx, before.Index, before.UserID, before.Lock)
	if err != nil {
		return err
	}
	if after != before {
		return auth.ErrNativeAdminUserBulkLockDenied
	}
	return nil
}

type nativeAdminUserBulkLockFlash struct {
	Result auth.NativeAdminUserBulkLockResult `json:"result"`
	Status int                                `json:"status"`
}

func nativeAdminUserBulkLockStatus(result auth.NativeAdminUserBulkLockResult, err error) int {
	if result.Unconfirmed {
		return http.StatusServiceUnavailable
	}
	if err == nil && result.Complete {
		return http.StatusOK
	}
	if errors.Is(err, auth.ErrNativeAdminUserBulkLockInput) {
		return http.StatusBadRequest
	}
	if errors.Is(err, auth.ErrNativeAdminUserBulkLockDenied) {
		return http.StatusForbidden
	}
	if errors.Is(err, auth.ErrNativeAdminUserBulkLockConflict) {
		return http.StatusConflict
	}
	return http.StatusServiceUnavailable
}

func nativeAdminUserBulkLockMessage(result auth.NativeAdminUserBulkLockResult) string {
	matched, changed := 0, 0
	for _, item := range result.Entries {
		if item.Matched {
			matched++
		}
		if item.Changed {
			changed++
		}
	}
	message := "\u5df2\u5904\u7406 " + strconv.Itoa(len(result.Entries)) + " \u9879\uff0c\u5339\u914d " + strconv.Itoa(matched) + " \u9879\uff0c\u5b8c\u6574\u56de\u8bfb\u786e\u8ba4\u4fee\u6539 " + strconv.Itoa(changed) + " \u9879\u3002"
	if result.Unconfirmed {
		return message + "\u540e\u7eed\u5199\u5165\u6216\u56de\u8bfb\u672a\u786e\u8ba4\uff1b\u53ef\u80fd\u5df2\u6539\u53d8\uff0c\u8bf7\u6838\u5bf9\u5b9e\u9645\u72b6\u6001\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002"
	}
	if !result.Complete {
		message += "\u64cd\u4f5c\u5df2\u505c\u6b62\uff0c\u5df2\u786e\u8ba4\u9879\u4e0d\u56de\u6eda\u3002"
		if result.FailedIndex >= 0 {
			message += "\u5931\u8d25\u5e8f\u53f7 " + strconv.Itoa(result.FailedIndex+1) + "\u3002"
		}
		return message
	}
	return message
}

func nativeAdminUserBulkLockTakeFlash(page *adminPageContext) (string, int, error) {
	raw, _ := page.session.GetString(nativeAdminUserBulkLockFlashKey)
	if raw == "" {
		return "", 0, nil
	}
	if !page.session.SetString(nativeAdminUserBulkLockFlashKey, "") {
		return "", 0, auth.ErrNativeAdminUserBulkLockDependency
	}
	var flash nativeAdminUserBulkLockFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		return "", 0, err
	}
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 {
		return "", 0, auth.ErrNativeAdminUserBulkLockDependency
	}
	switch flash.Status {
	case 200, 400, 403, 409, 503:
	default:
		return "", 0, auth.ErrNativeAdminUserBulkLockDependency
	}
	return nativeAdminUserBulkLockMessage(flash.Result), flash.Status, nil
}

func (s *NativeAdminUserBulkLockService) handle(ctx context.Context, r *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.reads == nil || s.command == nil || page == nil || page.session == nil || r == nil || r.Method != http.MethodPost {
		return Response{}, auth.ErrNativeAdminUserBulkLockDependency
	}
	intent, err := nativeAdminUserBulkLockInput(page.values)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u6279\u91cf\u9501\u5b9a\u8868\u5355\u65e0\u6548\uff1b\u672a\u6267\u884c\u5199\u5165\u3002"), nil
	}
	token, _ := page.session.GetString(nativeAdminUserBulkLockCSRF)
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u6267\u884c\u5199\u5165\u3002"), nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if !page.session.SetString(nativeAdminUserBulkLockCSRF, "") || !page.session.SetString(nativeAdminUserBulkLockReservation, token) {
		return Response{}, auth.ErrNativeAdminUserBulkLockDependency
	}
	authorizer := &nativeAdminUserBulkLockAuthorizer{service: s, page: page, request: r, intent: intent, parts: strings.Split(intent.Selection, ","), proof: proof, reservation: token}
	writer, buildErr := s.command(authorizer)
	result := auth.NativeAdminUserBulkLockResult{Version: 1, Command: intent.Command, Entries: []auth.NativeAdminUserBulkLockItem{}, FailedIndex: -1}
	commandErr := buildErr
	if commandErr == nil {
		service, err := auth.NewNativeAdminUserBulkLocks(authorizer, writer)
		commandErr = err
		if commandErr == nil {
			result, commandErr = service.Apply(ctx, intent)
		}
	}
	if !page.session.SetString(nativeAdminUserBulkLockReservation, "") {
		commandErr = errors.Join(commandErr, auth.ErrNativeAdminUserBulkLockDependency)
		result.Complete, result.Unconfirmed = false, result.WriteAttempted
	}
	flash := nativeAdminUserBulkLockFlash{Result: result, Status: nativeAdminUserBulkLockStatus(result, commandErr)}
	encoded, err := json.Marshal(flash)
	if err != nil || !page.session.SetString(nativeAdminUserBulkLockFlashKey, string(encoded)) {
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, nativeAdminUserBulkLockMessage(result)), nil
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
