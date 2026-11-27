package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeAdminForumWebContent = errors.New("original WEB forum content service is unavailable")
var ErrNativeAdminForumWebContentFeature = errors.New("original WEB bbs CheckFunction source is not qualified")
var ErrNativeAdminForumWebContentCache = errors.New("original WEB KL_OpenCache source is not qualified")

type NativeAdminForumWebContentService struct {
	reads                       *NativeAdminReads
	store                       NativeAdminForumWebContentStore
	present                     NativeAdminForumWebContentPresenter
	feature                     NativeAdminForumWebContentFeatureGate
	cache                       NativeAdminForumWebContentCacheSource
	scopedCommands              NativeAdminForumWebContentScopedCommandWriter
	deleteWriter                *NativeAdminForumWebDeleteAdapter
	pool                        repository.NativeAdminDirectPool
	schema                      repository.NativeAdminForumReviewSchema
	reviewInstalled, registered bool
	scoped00ReviewInstalled     bool
}

func (s *NativeAdminForumWebContentService) InstallNativeCacheSource(source NativeAdminForumWebContentCacheSource) error {
	if s == nil || source == nil || s.cache != nil || s.registered {
		return ErrNativeAdminForumWebContentCache
	}
	s.cache = source
	return nil
}

// Latest WapTool.cctor reads this exact key once from PubConstant.GetAppString.
// Use the same immutable settings owner as the native main, not page HTML.
func NewNativeAdminForumWebContentCacheSource(settings *legacy.AppSettings) (NativeAdminForumWebContentCacheSource, error) {
	if settings == nil {
		return nil, ErrNativeAdminForumWebContentCache
	}
	value, err := settings.GetAppString(legacy.TextFromString("KL_OpenCache"))
	if err != nil {
		return nil, err
	}
	raw := value.String()
	return func(ctx context.Context, _ *http.Request, _ int64) (string, error) { return raw, ctx.Err() }, nil
}

func (s *NativeAdminForumWebContentService) cacheState(ctx context.Context, request *http.Request, site int64, global bool) (NativeAdminForumWebContentCache, error) {
	if global {
		return NativeAdminForumWebContentCache{}, nil
	}
	if s == nil || s.cache == nil {
		return NativeAdminForumWebContentCache{}, ErrNativeAdminForumWebContentCache
	}
	raw, err := s.cache(ctx, request, site)
	if err != nil {
		return NativeAdminForumWebContentCache{}, err
	}
	if err := ctx.Err(); err != nil {
		return NativeAdminForumWebContentCache{}, err
	}
	return NativeAdminForumWebContentCache{Qualified: true, Raw: raw, Enabled: raw == "1"}, nil
}

func NewNativeAdminForumWebContentService(reads *NativeAdminReads, store NativeAdminForumWebContentStore, present NativeAdminForumWebContentPresenter, feature NativeAdminForumWebContentFeatureGate) (*NativeAdminForumWebContentService, error) {
	if reads == nil || nativeMemberLoginMissing(store) || present == nil {
		return nil, ErrNativeAdminForumWebContent
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	return &NativeAdminForumWebContentService{reads: reads, store: store, present: present, feature: feature}, nil
}

func (s *NativeAdminForumWebContentService) InstallNativeReview(pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema) error {
	if s == nil || s.reviewInstalled || pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || !database.LegacyCommandUsesMatchedRows(pool.CommandDB) {
		return ErrNativeAdminForumWebContent
	}
	var storePool, accountPool repository.NativeAdminDirectPool
	switch value := s.store.(type) {
	case repository.NativeAdminForumWebContentRepository:
		storePool = value.Pool
	case *repository.NativeAdminForumWebContentRepository:
		if value == nil {
			return ErrNativeAdminForumWebContent
		}
		storePool = value.Pool
	default:
		return ErrNativeAdminForumWebContent
	}
	switch value := s.reads.dependencies.Accounts.(type) {
	case repository.NativeAdminDirectAccountsRepository:
		accountPool = value.Pool
	case *repository.NativeAdminDirectAccountsRepository:
		if value == nil {
			return ErrNativeAdminForumWebContent
		}
		accountPool = value.Pool
	default:
		return ErrNativeAdminForumWebContent
	}
	if pool != storePool || pool != accountPool {
		return ErrNativeAdminForumWebContent
	}
	adapter := &nativeAdminForumWebContentReviewAdapter{}
	if _, err := repository.NewNativeAdminDirectForumReviewRepository(pool, schema, adapter); err != nil {
		return err
	}
	if _, err := repository.NewNativeAdminScopedForumReviewRepository(pool, schema, adapter); err != nil {
		return err
	}
	s.pool, s.schema, s.reviewInstalled = pool, schema, true
	return nil
}

func (s *NativeAdminForumWebContentService) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || s.reads == nil || s.present == nil || nativeMemberLoginMissing(s.store) || router == nil || s.registered {
		return ErrNativeAdminForumWebContent
	}
	for _, route := range router.Routes() {
		if route.Path == NativeAdminGlobalForumWebContentPath || route.Path == NativeAdminScopedForumWebContentPath {
			return ErrNativeAdminForumWebContent
		}
	}
	for _, path := range []string{NativeAdminGlobalForumWebContentPath, NativeAdminScopedForumWebContentPath} {
		router.GET(path, nativeAdminResponseHandler(s.Handle))
		router.POST(path, nativeAdminResponseHandler(s.Handle))
	}
	s.registered = true
	return nil
}

type nativeAdminForumWebContentAdmission struct {
	global                                     bool
	site, actor, actorSite, owner, isCheckSite int64
	role, password, proof                      string
}

func (s *NativeAdminForumWebContentService) admit(ctx context.Context, page *adminPageContext, global bool) (nativeAdminForumWebContentAdmission, bool, bool, error) {
	var a nativeAdminForumWebContentAdmission
	actor, owner, site, logged, err := s.reads.fresh(ctx, page)
	if err != nil || !logged {
		return a, logged, false, err
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return a, false, false, nil
	}
	a = nativeAdminForumWebContentAdmission{global: global, site: site, actor: actor.UserID, actorSite: actor.SiteID, owner: owner.UserID, role: actor.ManagerLevel, password: actor.Password, proof: proof, isCheckSite: owner.IsCheckSite}
	allowed := a.role == "00" || !global && (a.role == "01" || a.role == "03" || a.role == "04")
	return a, true, allowed, nil
}

func (a nativeAdminForumWebContentAdmission) reviewAllowed() bool {
	if a.global {
		return a.role == "00"
	}
	return (a.role == "00" || a.role == "01") && (a.role == "00" || a.isCheckSite != 1)
}

func nativeAdminForumWebContentPrefix(global bool) string {
	if global {
		return "NativeAdminGlobalForumWebContent:"
	}
	return "NativeAdminScopedForumWebContent:"
}

func nativeAdminForumWebContentPageValid(p repository.NativeAdminForumWebContentPage, f repository.NativeAdminForumWebContentFilter) bool {
	if p.List.Total < 0 || p.List.Total > 2147483647 || p.List.PageSize != f.PageSize || len(p.Rows) != len(p.List.Posts) || len(p.Rows) > p.List.PageSize || int64(len(p.Rows)) > p.List.Total {
		return false
	}
	pages := int64(1)
	if p.List.Total > 0 {
		pages = (p.List.Total-1)/int64(f.PageSize) + 1
	}
	want := f.Page
	if int64(want) > pages {
		want = int(pages)
	}
	expected := repository.CloneNativeAdminForumWebContentFilter(f)
	expected.Page = want
	return p.List.Page == want && p.List.Pages == int(pages) && reflect.DeepEqual(p.Filter, expected)
}

func (s *NativeAdminForumWebContentService) list(ctx context.Context, request *http.Request, page *adminPageContext, a nativeAdminForumWebContentAdmission, f repository.NativeAdminForumWebContentFilter) (repository.NativeAdminForumWebContentPage, error) {
	// Original Search has its own list producer and does not call CheckFunction.
	if !f.SearchEvent {
		if s.feature == nil {
			return repository.NativeAdminForumWebContentPage{}, ErrNativeAdminForumWebContentFeature
		}
		if err := s.feature(ctx, request, a.site, f.Page); err != nil {
			return repository.NativeAdminForumWebContentPage{}, err
		}
	}
	result, err := s.store.List(ctx, f)
	if err != nil {
		return repository.NativeAdminForumWebContentPage{}, err
	}
	if !nativeAdminForumWebContentPageValid(result, f) {
		return repository.NativeAdminForumWebContentPage{}, ErrNativeAdminForumWebContent
	}
	after, logged, allowed, err := s.admit(ctx, page, a.global)
	if err != nil || !logged || !allowed || after != a {
		return repository.NativeAdminForumWebContentPage{}, errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return result, ctx.Err()
}

func (s *NativeAdminForumWebContentService) commands(a nativeAdminForumWebContentAdmission, token string) []NativeAdminForumWebContentCommandState {
	names := []string{"check", "uncheck", "del"}
	if !a.global {
		names = []string{"check", "uncheck", "del", "top", "canceltop", "good", "cancelgood", "myitem", "mytopic"}
	}
	out := make([]NativeAdminForumWebContentCommandState, len(names))
	for i, name := range names {
		out[i] = NativeAdminForumWebContentCommandState{Command: name, Token: token, PendingReason: "original command dependency has not been composed"}
		if name == "check" || name == "uncheck" {
			if s.reviewInstalled && (a.global || a.role == "01" || a.role == "00" && s.scoped00ReviewInstalled) {
				out[i].Implemented, out[i].PendingReason = true, ""
			} else if !a.global && a.role == "00" {
				out[i].PendingReason = "existing scoped writer admits role01 only; global id-only UPDATE is not a substitute"
			} else {
				out[i].PendingReason = "qualified original review writer is not composed for this scope"
			}
		} else if name == "del" && s.deleteWriter != nil {
			out[i].Implemented, out[i].PendingReason = true, ""
		} else if !a.global && name != "del" && !nativeMemberLoginMissing(s.scopedCommands) {
			out[i].Implemented, out[i].PendingReason = true, ""
		}
	}
	return out
}

func (s *NativeAdminForumWebContentService) Handle(ctx context.Context, request *http.Request) (Response, error) {
	if s == nil || s.reads == nil || s.present == nil || ctx == nil || request == nil || request.URL == nil {
		return Response{}, ErrNativeAdminForumWebContent
	}
	global := request.URL.Path == NativeAdminGlobalForumWebContentPath
	if !global && request.URL.Path != NativeAdminScopedForumWebContentPath {
		return Response{Status: http.StatusNotFound}, nil
	}
	if response, ok := nativeAdminReadMethod(request); !ok {
		return response, nil
	}
	page, err := openNativeAdminGlobalForumPage(s.reads.dependencies.Sessions, request)
	if err != nil {
		if errors.Is(err, errNativeAdminGlobalForumMalformed) {
			return nativeAdminGlobalForumMalformedResponse(), nil
		}
		return Response{}, err
	}
	defer page.session.LockRequest()()
	started := s.reads.dependencies.Now()
	before, logged, allowed, err := s.admit(ctx, page, global)
	if err != nil {
		return Response{}, err
	}
	if !logged {
		return page.redirect("/admin/login.html"), nil
	}
	if !allowed {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u6b64WEB\u8bba\u575b\u5185\u5bb9\u7ba1\u7406\u6743\u9650\u3002"), nil
	}
	prefix := nativeAdminForumWebContentPrefix(global)
	issued, _ := page.session.GetString(prefix + "Proof")
	if issued != before.proof {
		for _, key := range []string{"Controls", "Choices", "QueryCSRF", "CommandCSRF", "Flash"} {
			if !page.session.SetString(prefix+key, "") {
				return Response{}, ErrNativeAdminForumWebContent
			}
		}
		if !page.session.SetString(prefix+"Proof", before.proof) {
			return Response{}, ErrNativeAdminForumWebContent
		}
	}
	queryToken, err := nativeAdminReadCSRF(page, prefix+"QueryCSRF")
	if err != nil {
		return Response{}, err
	}
	commandToken, err := nativeAdminReadCSRF(page, prefix+"CommandCSRF")
	if err != nil {
		return Response{}, err
	}
	klIn, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	commandText, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("CommandType"), klIn.String())
	if err != nil {
		return Response{}, err
	}
	command := strings.ToLower(commandText.String())
	if request.Method == http.MethodPost {
		wantToken := queryToken
		if command != "" {
			wantToken = commandToken
		}
		if subtle.ConstantTimeCompare([]byte(wantToken), []byte(page.values.Form.Get("csrf").String())) != 1 {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if command == "" && page.values.Form.Get("bt_DoSearch") == nil && page.values.Form.Get("bt_go") == nil && page.values.Form.Get("sort") == nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u672a\u9009\u62e9\u771f\u5b9e\u67e5\u8be2\u4e8b\u4ef6\u3002"), nil
		}
	}
	var controls NativeAdminForumWebContentControls
	if raw, _ := page.session.GetString(prefix + "Controls"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &controls); err != nil {
			return Response{}, err
		}
	}
	controls.PageSize, err = nativeAdminGlobalForumPageSizeGet(s.reads.dependencies.Settings, request, page.session)
	if err != nil {
		return Response{}, err
	}
	filter, controls, err := nativeAdminForumWebContentInputs(page.values, controls, global, before.site, klIn.String())
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u8bba\u575b\u5185\u5bb9\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\u3002"), nil
	}
	loadTime := ""
	if request.Method == http.MethodPost && command == "" {
		loadTime, err = nativeAdminGlobalForumLoadTime(started, s.reads.dependencies.Now())
		if err != nil {
			return Response{}, err
		}
	}
	var choices repository.NativeAdminForumWebContentChoices
	if !global {
		if request.Method == http.MethodGet {
			choices, err = s.store.Choices(ctx, before.site, controls.RequestClassID)
			if err != nil {
				return Response{}, err
			}
			if len(choices.Classes) == 0 || len(choices.Topics) == 0 {
				return Response{}, ErrNativeAdminForumWebContent
			}
			controls.TransferClassID, controls.TransferTopicID = choices.Classes[0].Value, choices.Topics[0].Value
			encoded, err := json.Marshal(choices)
			if err != nil || !page.session.SetString(prefix+"Choices", string(encoded)) {
				return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
			}
		} else {
			raw, _ := page.session.GetString(prefix + "Choices")
			if raw == "" {
				return nativeAdminReadPending(page, http.StatusConflict, "\u8bf7\u91cd\u65b0\u6253\u5f00\u672c\u7ad9\u5185\u5bb9\u9875\u3002"), nil
			}
			if err := json.Unmarshal([]byte(raw), &choices); err != nil {
				return Response{}, err
			}
		}
	}
	encoded, err := json.Marshal(controls)
	if err != nil || !page.session.SetString(prefix+"Controls", string(encoded)) {
		return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
	}
	response := page.htmlResponse("")
	if err := nativeAdminGlobalForumPageSizeSet(s.reads.dependencies.Settings, page.session, &response, controls.PageSize); err != nil {
		return Response{}, err
	}
	if command != "" {
		if !nativeAdminForumWebContentValuesAllowed(page.values, global) {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u547d\u4ee4\u5b57\u6bb5\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		known := false
		for _, state := range s.commands(before, commandToken) {
			if state.Command == command {
				known = true
			}
		}
		if !known {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u539fWEB\u9875\u65e0\u6b64\u547d\u4ee4\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if command == "del" {
			return s.deleteResponse(ctx, request, page, before, filter, controls, response)
		}
		if command != "check" && command != "uncheck" {
			return s.scopedCommandResponse(ctx, request, page, before, filter, controls, choices, command, response)
		}
		if !before.reviewAllowed() {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u5ba1\u6838\u6743\u9650\u6216\u672c\u7ad9\u5185\u5bb9\u9700\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u3002"), nil
		}
		if !s.reviewInstalled || !global && before.role != "01" && (before.role != "00" || !s.scoped00ReviewInstalled) {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u5bf9\u5e94\u539fWEB\u4f5c\u7528\u57df\u5199\u5165\u4f9d\u8d56\u5c1a\u672a\u5408\u683c\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		selection, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("hidHangBiaoShis"), klIn.String())
		if err != nil {
			return Response{}, err
		}
		returnURL, err := nativeAdminForumWebContentReturnURL(global, controls)
		if err != nil {
			return Response{}, err
		}
		result, applyErr := s.review(ctx, request, page, before, filter, command, selection.String())
		message := "\u5ba1\u6838\u64cd\u4f5c\u5b8c\u6210\u3002"
		if selection.String() == "" {
			message = "\u672a\u9009\u62e9\u8bb0\u5f55\uff1b\u672a\u5199\u5165\u3002"
		} else if applyErr != nil || !result.Complete {
			message = "\u64cd\u4f5c\u672a\u5168\u90e8\u786e\u8ba4\uff1b\u5df2\u5b8c\u6210\u7684\u9879\u76ee\u4fdd\u7559\u3002"
		}
		flash, err := json.Marshal(struct {
			Message string
			Result  auth.NativeAdminForumReviewResult
		}{message, result})
		if err != nil || !page.session.SetString(prefix+"Flash", string(flash)) || !page.session.SetString(prefix+"CommandCSRF", "") {
			return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
		}
		redirect := page.redirect(returnURL)
		redirect.Status = http.StatusSeeOther
		redirect.Header["Set-Cookie"] = append(redirect.Header["Set-Cookie"], response.Header.Values("Set-Cookie")...)
		return redirect, nil
	}
	result, err := s.list(ctx, request, page, before, filter)
	if err != nil {
		return Response{}, err
	}
	controls.Page = result.List.Page
	encoded, err = json.Marshal(controls)
	if err != nil || !page.session.SetString(prefix+"Controls", string(encoded)) {
		return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
	}
	message, flashRaw := "", ""
	if flashRaw, _ = page.session.GetString(prefix + "Flash"); flashRaw != "" {
		var flash struct {
			Message string
			Result  auth.NativeAdminForumReviewResult
		}
		if err := json.Unmarshal([]byte(flashRaw), &flash); err != nil {
			return Response{}, err
		}
		message = flash.Message
	}
	if request.Method == http.MethodGet {
		loadTime, err = nativeAdminGlobalForumLoadTime(started, s.reads.dependencies.Now())
		if err != nil {
			return Response{}, err
		}
	}
	cache, err := s.cacheState(ctx, request, before.site, global)
	if err != nil {
		return Response{}, err
	}
	body, err := s.present(NativeAdminForumWebContentPresentation{Global: global, SiteID: before.site, ActorID: before.actor, Page: repository.CloneNativeAdminForumWebContentPage(result), Controls: controls, Choices: repository.CloneNativeAdminForumWebContentChoices(choices), Cache: cache, QueryToken: queryToken, Message: message, LoadTime: loadTime, Commands: s.commands(before, commandToken)})
	if err != nil || body == "" {
		return Response{}, errors.Join(err, ErrNativeAdminForumWebContent)
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if flashRaw != "" {
		current, _ := page.session.GetString(prefix + "Flash")
		if current != flashRaw || !page.session.SetString(prefix+"Flash", "") {
			return Response{}, ErrNativeAdminForumWebContent
		}
	}
	response.Body = []byte(body)
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}

// Explicit compile-time identity of the actual provider, not a URL proxy.
var _ NativeAdminForumWebContentStore = repository.NativeAdminForumWebContentRepository{}
