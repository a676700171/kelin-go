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
	nativeAdminForumDeleteCSRF        = "NativeAdminForumDelete:CSRF"
	nativeAdminForumDeleteReservation = "NativeAdminForumDelete:Reservation"
	nativeAdminForumDeleteFlashKey    = "NativeAdminForumDelete:Flash"
)

var nativeAdminForumDeleteQueryFields = []string{"DropDownList1", "TextBox1", "TextBox2", "TextBox3", "tb_page", "tb_pagecount", "classid", "tositeid", "q", "status", "page", "pagesize", "sort", "direction"}

// The binder must construct the actual backend-only global WEB list query.
// It cannot be substituted with an empty callback, the current site-scoped
// NativeAdminReads.forum, or an HTTP self-call while the Session lock is held.
type NativeAdminForumDeleteBinderFactory func(context.Context, legacy.RequestValues, auth.NativeAdminForumDeleteRequest, auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteBinder, error)

type NativeAdminForumDeleteService struct {
	reads   *NativeAdminReads
	command func(auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteWriter, error)
	bind    NativeAdminForumDeleteBinderFactory
}

func NewNativeAdminForumDeleteService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumDeleteSchema, files auth.NativeAdminForumDeleteFiles, bind NativeAdminForumDeleteBinderFactory) (*NativeAdminForumDeleteService, error) {
	if reads == nil || bind == nil {
		return nil, auth.ErrNativeAdminForumDelete
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	s := &NativeAdminForumDeleteService{reads: reads, bind: bind}
	s.command = func(a auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteWriter, error) {
		return repository.NewNativeAdminDirectForumDeleteRepository(pool, schema, a, files)
	}
	if _, err := s.command(&nativeAdminForumDeleteAuthorizer{}); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *NativeAdminGlobalForumPageService) InstallNativeAdminForumDelete(service *NativeAdminForumDeleteService) error {
	if s == nil || service == nil || service.reads != s.reads || service.command == nil || service.bind == nil || s.deletion != nil {
		return auth.ErrNativeAdminForumDelete
	}
	s.deletion = service
	return nil
}

func nativeAdminForumDeleteInput(values legacy.RequestValues) (auth.NativeAdminForumDeleteRequest, error) {
	var result auth.NativeAdminForumDeleteRequest
	for _, field := range values.Query {
		allowed := false
		for _, name := range nativeAdminForumDeleteQueryFields {
			allowed = allowed || strings.EqualFold(field.Name.String(), name)
		}
		if !allowed {
			return result, auth.ErrNativeAdminForumDeleteInput
		}
	}
	seen := map[string]bool{}
	for _, field := range values.Form {
		name := strings.ToLower(field.Name.String())
		allowed := name == "commandtype" || name == "hidhangbiaoshis" || name == "csrf" || name == "chkselect" || name == "chkall" || name == "bt_go" || name == "bt_dosearch"
		for _, permitted := range nativeAdminForumDeleteQueryFields {
			allowed = allowed || name == strings.ToLower(permitted)
		}
		if !allowed || seen[name] && name != "chkselect" {
			return result, auth.ErrNativeAdminForumDeleteInput
		}
		seen[name] = true
	}
	result.Command = strings.ToLower(values.Form.Get("CommandType").String())
	result.Selection = values.Form.Get("hidHangBiaoShis").String()
	if !seen["csrf"] || !seen["commandtype"] || !seen["hidhangbiaoshis"] || result.Command != "del" {
		return result, auth.ErrNativeAdminForumDeleteInput
	}
	return result, nil
}

// GetRequestValue applies BasePage.ToHtm to the entire CSV before splitting.
// The native Admin adapter preserves its UTF-16 regex order on the admitted
// numeric-checkbox domain; it must not filter separate IDs after earlier DML.
func nativeAdminForumDeleteFilterIntent(input auth.NativeAdminForumDeleteRequest, filter legacy.InputFilter) (auth.NativeAdminForumDeleteRequest, error) {
	command, err := filter.Admin(legacy.TextFromString(input.Command))
	if err != nil {
		return input, err
	}
	selection, err := filter.Admin(legacy.TextFromString(input.Selection))
	if err != nil {
		return input, err
	}
	input.Command, input.Selection = strings.ToLower(command.String()), selection.String()
	if input.Command != "del" {
		return input, auth.ErrNativeAdminForumDeleteInput
	}
	return input, nil
}

type nativeAdminForumDeleteAuthorizer struct {
	service            *NativeAdminForumDeleteService
	page               *adminPageContext
	request            *http.Request
	intent             auth.NativeAdminForumDeleteRequest
	parts              []string
	proof, reservation string
}

func (a *nativeAdminForumDeleteAuthorizer) fresh(ctx context.Context, index int, postID int64) (auth.NativeAdminForumDeleteAdmission, error) {
	var out auth.NativeAdminForumDeleteAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || a.request.Method != http.MethodPost || ctx == nil || a.proof == "" || a.reservation == "" {
		return out, auth.ErrNativeAdminForumDelete
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if a.intent.Command != "del" {
		return out, auth.ErrNativeAdminForumDeleteInput
	}
	if index == -1 {
		if postID != 0 {
			return out, auth.ErrNativeAdminForumDeleteInput
		}
	} else {
		if index < 0 || index >= len(a.parts) {
			return out, auth.ErrNativeAdminForumDeleteInput
		}
		id, err := legacy.ParseInt64(a.parts[index])
		if err != nil || id != postID || id <= 0 {
			return out, auth.ErrNativeAdminForumDeleteInput
		}
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	reservation, _ := a.page.session.GetString(nativeAdminForumDeleteReservation)
	if proof != a.proof || subtle.ConstantTimeCompare([]byte(reservation), []byte(a.reservation)) != 1 {
		return out, repository.ErrNativeAdminForumDeleteDenied
	}
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil {
		return out, err
	}
	if !ok || actor == nil || owner == nil || actor.ManagerLevel != "00" {
		return out, repository.ErrNativeAdminForumDeleteDenied
	}
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil {
		return out, err
	}
	if services.Identity == nil || services.Identity.UserID != actor.UserID || services.Identity.SiteID != siteID || services.Identity.ManagerLevel.String() != "00" || services.Authorization == nil {
		return out, repository.ErrNativeAdminForumDeleteDenied
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil {
		return out, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 {
		return out, repository.ErrNativeAdminForumDeleteDenied
	}
	out = auth.NativeAdminForumDeleteAdmission{ScopeSiteID: siteID, ActorID: actor.UserID, ActorSiteID: actor.SiteID, OwnerID: owner.UserID, ActorRole: "00", Index: index, PostID: postID}
	if !out.ScopeValid() {
		return auth.NativeAdminForumDeleteAdmission{}, repository.ErrNativeAdminForumDeleteDenied
	}
	return out, nil
}

func (a *nativeAdminForumDeleteAuthorizer) AuthorizeNativeAdminForumDeleteBatch(ctx context.Context, request auth.NativeAdminForumDeleteRequest) (auth.NativeAdminForumDeleteAdmission, error) {
	if a == nil || request != a.intent {
		return auth.NativeAdminForumDeleteAdmission{}, auth.ErrNativeAdminForumDeleteInput
	}
	return a.fresh(ctx, -1, 0)
}

func (a *nativeAdminForumDeleteAuthorizer) AuthorizeNativeAdminForumDeleteItem(ctx context.Context, index int, id int64) (auth.NativeAdminForumDeleteAdmission, error) {
	return a.fresh(ctx, index, id)
}

func (a *nativeAdminForumDeleteAuthorizer) RevalidateNativeAdminForumDelete(ctx context.Context, before auth.NativeAdminForumDeleteAdmission) error {
	after, err := a.fresh(ctx, before.Index, before.PostID)
	if err != nil {
		return err
	}
	if after != before {
		return repository.ErrNativeAdminForumDeleteDenied
	}
	return nil
}

type nativeAdminForumDeleteFlash struct {
	Result auth.NativeAdminForumDeleteResult
	Status int
}

func nativeAdminForumDeleteStatus(result auth.NativeAdminForumDeleteResult, err error) int {
	if result.Unconfirmed {
		return http.StatusServiceUnavailable
	}
	if err == nil && result.Complete {
		return http.StatusOK
	}
	if errors.Is(err, auth.ErrNativeAdminForumDeleteInput) {
		return http.StatusBadRequest
	}
	if errors.Is(err, repository.ErrNativeAdminForumDeleteDenied) {
		return http.StatusForbidden
	}
	if errors.Is(err, repository.ErrNativeAdminForumDeleteConflict) {
		return http.StatusConflict
	}
	return http.StatusServiceUnavailable
}

func nativeAdminForumDeleteMessage(result auth.NativeAdminForumDeleteResult) string {
	posts, attachments, replies := int64(0), int64(0), int64(0)
	for _, entry := range result.Entries {
		posts += entry.Posts
		attachments += entry.Attachments
		replies += entry.Replies
	}
	message := "\u5df2\u786e\u8ba4\u5904\u7406 " + strconv.Itoa(len(result.Entries)) + " \u9879\uff0c\u5220\u9664\u5e16\u5b50 " + strconv.FormatInt(posts, 10) + " \u6761\uff0c\u9644\u4ef6 " + strconv.FormatInt(attachments, 10) + " \u6761\uff0c\u56de\u590d " + strconv.FormatInt(replies, 10) + " \u6761\u3002"
	if result.Unconfirmed {
		return message + "\u540e\u7eed\u9879\u53ef\u80fd\u5df2\u6539\u53d8\u4f46\u672a\u786e\u8ba4\uff1b\u5df2\u505c\u6b62\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002"
	}
	if !result.Complete {
		message += "\u64cd\u4f5c\u5df2\u505c\u6b62\uff0c\u5df2\u786e\u8ba4\u9879\u4e0d\u56de\u6eda\u3002"
	}
	return message
}

func nativeAdminForumDeleteTakeFlash(page *adminPageContext) (string, int, error) {
	raw, _ := page.session.GetString(nativeAdminForumDeleteFlashKey)
	if raw == "" {
		return "", 0, nil
	}
	if !page.session.SetString(nativeAdminForumDeleteFlashKey, "") {
		return "", 0, auth.ErrNativeAdminForumDelete
	}
	return nativeAdminForumDeleteDecodeFlash(raw)
}

func nativeAdminForumDeleteDecodeFlash(raw string) (string, int, error) {
	var flash nativeAdminForumDeleteFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		return "", 0, err
	}
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 {
		return "", 0, auth.ErrNativeAdminForumDelete
	}
	switch flash.Status {
	case 200, 400, 403, 409, 503:
	default:
		return "", 0, auth.ErrNativeAdminForumDelete
	}
	return nativeAdminForumDeleteMessage(flash.Result), flash.Status, nil
}

func (s *NativeAdminForumDeleteService) handle(ctx context.Context, r *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.command == nil || s.bind == nil || page == nil || page.session == nil || r == nil || r.Method != http.MethodPost {
		return Response{}, auth.ErrNativeAdminForumDelete
	}
	intent, err := nativeAdminForumDeleteInput(page.values)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u5220\u9664\u8868\u5355\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
	}
	patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	intent, err = nativeAdminForumDeleteFilterIntent(intent, legacy.InputFilter{KLIn: patterns.String()})
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u5220\u9664\u8f93\u5165\u5904\u7406\u5931\u8d25\uff1b\u672a\u5199\u5165\u3002"), nil
	}
	token, _ := page.session.GetString(nativeAdminForumDeleteCSRF)
	if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u5220\u9664\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if !page.session.SetString(nativeAdminForumDeleteCSRF, "") || !page.session.SetString(nativeAdminForumDeleteReservation, token) {
		return Response{}, auth.ErrNativeAdminForumDelete
	}
	defer page.session.SetString(nativeAdminForumDeleteReservation, "")
	authorizer := &nativeAdminForumDeleteAuthorizer{service: s, page: page, request: r, intent: intent, parts: strings.Split(intent.Selection, ","), proof: proof, reservation: token}
	result := auth.NativeAdminForumDeleteResult{Version: 1, Command: intent.Command, Entries: []auth.NativeAdminForumDeleteEntry{}, FailedIndex: -1}
	_, commandErr := authorizer.fresh(ctx, -1, 0)
	var writer auth.NativeAdminForumDeleteWriter
	if commandErr == nil {
		writer, commandErr = s.command(authorizer)
	}
	if commandErr == nil {
		binder, err := s.bind(ctx, page.values, intent, authorizer)
		commandErr = err
		if commandErr == nil {
			service, err := auth.NewNativeAdminForumDelete(writer, binder)
			commandErr = err
			if commandErr == nil {
				result, commandErr = service.Apply(ctx, intent)
			}
		}
	}
	if !page.session.SetString(nativeAdminForumDeleteReservation, "") {
		commandErr = errors.Join(commandErr, auth.ErrNativeAdminForumDelete)
		result.Complete = false
		if result.FailureStage == "" {
			result.FailureStage = "reservation-cleanup"
		}
	}
	flash := nativeAdminForumDeleteFlash{Result: result, Status: nativeAdminForumDeleteStatus(result, commandErr)}
	encoded, err := json.Marshal(flash)
	if err != nil || !page.session.SetString(nativeAdminForumDeleteFlashKey, string(encoded)) {
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, nativeAdminForumDeleteMessage(result)), nil
	}
	query := url.Values{}
	for _, name := range nativeAdminForumDeleteQueryFields {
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
