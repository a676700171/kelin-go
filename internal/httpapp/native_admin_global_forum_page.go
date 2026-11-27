package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const (
	nativeAdminGlobalForumStateKey      = "NativeAdminGlobalForum:Controls"
	nativeAdminGlobalForumTokenProofKey = "NativeAdminGlobalForum:TokenProof"
)

// The display owner consumes the actual global view, not a site-scoped list.
// No row, password or page DTO is stored in Session.
type NativeAdminGlobalForumPresentation struct {
	SiteID, ActorID int64
	Page            repository.NativeAdminGlobalForumPage
	Controls        NativeAdminGlobalForumControlState
	QueryToken      string
	ReviewToken     string
	DeleteToken     string
	Message         string
	Query           *NativeAdminGlobalForumQueryPresentation
	LoadTime        string
}

type NativeAdminGlobalForumPresenter func(NativeAdminGlobalForumPresentation) (string, error)

type NativeAdminGlobalForumPageService struct {
	reads    *NativeAdminReads
	store    NativeAdminGlobalForumStore
	present  NativeAdminGlobalForumPresenter
	scoped   *NativeAdminScopedForumPageService
	deletion *NativeAdminForumDeleteService
}

func NewNativeAdminGlobalForumPageService(reads *NativeAdminReads, store NativeAdminGlobalForumStore, present NativeAdminGlobalForumPresenter) (*NativeAdminGlobalForumPageService, error) {
	if reads == nil || nativeAdminGlobalForumMissing(store) || present == nil {
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	return &NativeAdminGlobalForumPageService{reads: reads, store: store, present: present}, nil
}

func (s *NativeAdminReads) InstallNativeAdminGlobalForumPage(service *NativeAdminGlobalForumPageService) error {
	if s == nil || service == nil || service.reads != s || nativeAdminGlobalForumMissing(service.store) || service.present == nil || s.globalForum != nil {
		return auth.ErrNativeAdminForumReviewPending
	}
	s.globalForum = service
	return nil
}

type nativeAdminGlobalForumRequestKey struct{}

type nativeAdminGlobalForumRequest struct {
	service *NativeAdminGlobalForumPageService
	page    *adminPageContext
	request *http.Request
}

// The writer gets the same locked request through a private context binding.
// A caller cannot replace the Session with posted site/actor IDs or reopen it.
func (s *NativeAdminGlobalForumPageService) ReviewBinderFactory() (NativeAdminForumReviewBinderFactory, error) {
	if s == nil || s.reads == nil || nativeAdminGlobalForumMissing(s.store) {
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	return NewNativeAdminGlobalForumReviewBinderFactory(s.store, func(ctx context.Context, values legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		if ctx == nil {
			return repository.NativeAdminGlobalForumFilter{}, auth.ErrNativeAdminForumReviewPending
		}
		bound, ok := ctx.Value(nativeAdminGlobalForumRequestKey{}).(*nativeAdminGlobalForumRequest)
		if !ok || bound == nil || bound.service != s || bound.page == nil || bound.page.session == nil || bound.request == nil || bound.request.Method != http.MethodPost || !reflect.DeepEqual(values, bound.page.values) {
			return repository.NativeAdminGlobalForumFilter{}, auth.ErrNativeAdminForumReviewPending
		}
		filter, _, err := s.inputs(bound.page, bound.request, values)
		return filter, err
	})
}

func nativeAdminGlobalForumControls(settings *legacy.AppSettings, request *http.Request, session *ASPNETSession) (NativeAdminGlobalForumControlState, error) {
	var state NativeAdminGlobalForumControlState
	if session == nil {
		return state, auth.ErrNativeAdminForumReviewPending
	}
	if raw, _ := session.GetString(nativeAdminGlobalForumStateKey); raw != "" {
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			return NativeAdminGlobalForumControlState{}, err
		}
	}
	size, err := nativeAdminGlobalForumPageSizeGet(settings, request, session)
	if err != nil {
		return NativeAdminGlobalForumControlState{}, err
	}
	state.PageSize = size
	return state, nil
}

func nativeAdminGlobalForumBindTokens(page *adminPageContext) error {
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return auth.ErrNativeAdminForumReviewPending
	}
	issuedFor, _ := page.session.GetString(nativeAdminGlobalForumTokenProofKey)
	if issuedFor == proof {
		return nil
	}
	// A new completed login must not inherit actionable forms or old receipts.
	for _, key := range []string{"NativeAdminForumRead:CSRF", nativeAdminForumReviewCSRF, nativeAdminForumReviewReservation, nativeAdminForumReviewFlashKey, nativeAdminForumDeleteCSRF, nativeAdminForumDeleteReservation, nativeAdminForumDeleteFlashKey} {
		if !page.session.SetString(key, "") {
			return auth.ErrNativeAdminForumReviewPending
		}
	}
	if !page.session.SetString(nativeAdminGlobalForumTokenProofKey, proof) {
		return auth.ErrNativeAdminForumReviewPending
	}
	return nil
}

func (s *NativeAdminGlobalForumPageService) inputs(page *adminPageContext, request *http.Request, values legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, NativeAdminGlobalForumControlState, error) {
	filter, controls, _, err := s.displayInputs(page, request, values)
	return filter, controls, err
}

func (s *NativeAdminGlobalForumPageService) displayInputs(page *adminPageContext, request *http.Request, values legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, NativeAdminGlobalForumControlState, NativeAdminGlobalForumQueryPresentation, error) {
	state, err := nativeAdminGlobalForumControls(s.reads.dependencies.Settings, request, page.session)
	if err != nil {
		return repository.NativeAdminGlobalForumFilter{}, state, NativeAdminGlobalForumQueryPresentation{}, err
	}
	patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return repository.NativeAdminGlobalForumFilter{}, state, NativeAdminGlobalForumQueryPresentation{}, err
	}
	return (NativeAdminGlobalForumInputs{Values: values, State: state, ToHTML: (legacy.InputFilter{KLIn: patterns.String()}).Admin}).parseDisplay()
}

func nativeAdminGlobalForumReadValues(values legacy.RequestValues) (legacy.RequestValues, error) {
	values = cloneNativeAdminGlobalForumValues(values)
	allowed := func(name string, form bool) bool {
		for _, field := range nativeAdminForumReviewQueryFields {
			if strings.EqualFold(name, field) {
				return true
			}
		}
		return form && (strings.EqualFold(name, "csrf") || strings.EqualFold(name, "bt_go") || strings.EqualFold(name, "bt_DoSearch") || strings.EqualFold(name, "CommandType") || strings.EqualFold(name, "hidHangBiaoShis") || strings.EqualFold(name, "chkSelect") || strings.EqualFold(name, "chkAll"))
	}
	for _, group := range []struct {
		values legacy.Values
		form   bool
	}{{values.Query, false}, {values.Form, true}} {
		seen := map[string]bool{}
		for _, field := range group.values {
			name := strings.ToLower(field.Name.String())
			if seen[name] && !(group.form && name == "chkselect") || !allowed(name, group.form) {
				return legacy.RequestValues{}, ErrNativeAdminGlobalForumInput
			}
			seen[name] = true
		}
	}
	// Original toolbar forms retain an empty hidden CommandType on searches.
	// Removing only that empty sentinel selects the genuine read event parser.
	form := make(legacy.Values, 0, len(values.Form))
	for _, field := range values.Form {
		if strings.EqualFold(field.Name.String(), "CommandType") {
			if len(field.Value) != 0 {
				return legacy.RequestValues{}, ErrNativeAdminGlobalForumInput
			}
			continue
		}
		if strings.EqualFold(field.Name.String(), "hidHangBiaoShis") || strings.EqualFold(field.Name.String(), "chkSelect") || strings.EqualFold(field.Name.String(), "chkAll") {
			continue
		}
		form = append(form, field)
	}
	values.Form = form
	if values.Form.Get("bt_go") != nil && values.Form.Get("bt_DoSearch") != nil {
		return legacy.RequestValues{}, ErrNativeAdminGlobalForumInput
	}
	if values.Form.Get("bt_go") != nil {
		for _, field := range []string{"tb_page", "tb_pagecount"} {
			value := values.Form.Get(field)
			n, err := legacy.ParseInt64(value.Trim().String())
			if value == nil || len(value.Trim()) == 0 || err != nil || n < 1 || n > 2147483647 {
				return legacy.RequestValues{}, ErrNativeAdminGlobalForumInput
			}
		}
	}
	return values, nil
}

func nativeAdminGlobalForumSaveControls(page *adminPageContext, controls NativeAdminGlobalForumControlState) error {
	encoded, err := json.Marshal(controls)
	if err != nil || !page.session.SetString(nativeAdminGlobalForumStateKey, string(encoded)) {
		return errors.Join(err, auth.ErrNativeAdminForumReviewPending)
	}
	return nil
}

func nativeAdminGlobalForumPeekFlash(page *adminPageContext) (string, int, string, error) {
	raw, _ := page.session.GetString(nativeAdminForumReviewFlashKey)
	if raw == "" {
		return "", 0, "", nil
	}
	var flash nativeAdminForumReviewFlash
	if err := json.Unmarshal([]byte(raw), &flash); err != nil {
		return "", 0, raw, err
	}
	if flash.Result.Version != 1 || flash.Result.Entries == nil || flash.Result.FailedIndex < -1 {
		return "", 0, raw, auth.ErrNativeAdminForumReviewPending
	}
	switch flash.Status {
	case 200, 400, 403, 409, 503:
	default:
		return "", 0, raw, auth.ErrNativeAdminForumReviewPending
	}
	return nativeAdminForumReviewMessage(flash.Result), flash.Status, raw, nil
}

type nativeAdminGlobalForumAdmission struct {
	siteID, actorID, actorSiteID, ownerID int64
	proof                                 string
}

func (s *NativeAdminGlobalForumPageService) authorize(ctx context.Context, page *adminPageContext, r *http.Request, password legacy.Text) (nativeAdminGlobalForumAdmission, auth.NativeAdminOperationResult, error) {
	var out nativeAdminGlobalForumAdmission
	if ctx == nil || page == nil || page.session == nil || r == nil {
		return out, auth.NativeAdminOperationResult{}, auth.ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		return out, auth.NativeAdminOperationResult{}, err
	}
	actor, owner, siteID, ok, err := s.reads.fresh(ctx, page)
	if err != nil {
		return out, auth.NativeAdminOperationResult{}, err
	}
	if !ok {
		return out, auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationLoginRequired}, nil
	}
	if actor.ManagerLevel != "00" {
		return out, auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	services, err := newDirectNativeAdminOperationFactory(s.reads.dependencies.Accounts, s.reads.dependencies.Settings, s.reads.dependencies.Matching, s.reads.dependencies.Now)(ctx, siteID, actor.UserID, r)
	if err != nil {
		return out, auth.NativeAdminOperationResult{}, err
	}
	if proof == "" || services.Identity == nil || services.Authorization == nil || services.Identity.SiteID != siteID || services.Identity.UserID != actor.UserID || services.Identity.ManagerLevel.String() != "00" {
		return out, auth.NativeAdminOperationResult{}, auth.ErrNativeAdminForumReviewPending
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(r), password)
	if err != nil {
		return out, gate, err
	}
	if gate.Outcome == auth.NativeAdminOperationGranted {
		if gate.SiteID != siteID || gate.UserID != actor.UserID {
			return out, gate, auth.ErrNativeAdminForumReviewPending
		}
		out = nativeAdminGlobalForumAdmission{siteID: siteID, actorID: actor.UserID, actorSiteID: actor.SiteID, ownerID: owner.UserID, proof: proof}
	}
	return out, gate, nil
}

func nativeAdminGlobalForumPageValid(page repository.NativeAdminGlobalForumPage, filter repository.NativeAdminGlobalForumFilter) bool {
	bound := auth.NativeAdminForumReviewBinding{Total: page.List.Total, Page: page.List.Page, PageSize: page.List.PageSize, Pages: page.List.Pages, ReturnedRows: len(page.List.Posts), OrderField: page.Filter.OrderField, OrderType: page.Filter.OrderType}
	if !bound.Valid() || !nativeAdminGlobalForumFilterEqual(page.Filter, filter) || len(page.Rows) != len(page.List.Posts) || filter.Page < 1 {
		return false
	}
	pages := int64(1)
	if bound.Total > 0 {
		pages = (bound.Total-1)/int64(bound.PageSize) + 1
	}
	wantPage := filter.Page
	if int64(wantPage) > pages {
		wantPage = int(pages)
	}
	return int64(bound.Pages) == pages && bound.Page == wantPage
}

// Role00 retains the complete global view/presenter. Role01/04 may delegate to
// the separately installed scoped service; role00 never calls the scoped List.
func (s *NativeAdminGlobalForumPageService) Handle(ctx context.Context, r *http.Request) (Response, error) {
	if s == nil || s.reads == nil || s.reads.dependencies.Now == nil || nativeAdminGlobalForumMissing(s.store) || s.present == nil || ctx == nil || r == nil {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	if response, ok := nativeAdminReadMethod(r); !ok {
		return response, nil
	}
	page, err := openNativeAdminGlobalForumPage(s.reads.dependencies.Sessions, r)
	if err != nil {
		if errors.Is(err, errNativeAdminGlobalForumMalformed) {
			return nativeAdminGlobalForumMalformedResponse(), nil
		}
		return Response{}, err
	}
	defer page.session.LockRequest()()
	started := s.reads.dependencies.Now()
	loadTime := ""
	actor, owner, scopeSiteID, loggedIn, err := s.reads.fresh(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !loggedIn {
		return page.redirect("/admin/login.html"), nil
	}
	if actor.ManagerLevel != "00" {
		if (actor.ManagerLevel == "01" || actor.ManagerLevel == "04") && s.scoped != nil {
			return s.scoped.handlePage(ctx, r, page)
		}
		return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u5168\u5c40\u8bba\u575b\u7ba1\u7406\u6743\u9650\u3002"), nil
	}
	if err := nativeAdminGlobalForumBindTokens(page); err != nil {
		return Response{}, err
	}
	// Original Page_Load samples before the later Search/Go event queries.
	if r.Method == http.MethodPost && len(page.values.Form.Get("CommandType")) == 0 {
		loadTime, err = nativeAdminGlobalForumLoadTime(started, s.reads.dependencies.Now())
		if err != nil {
			return Response{}, err
		}
	}
	if r.Method == http.MethodPost && len(page.values.Form.Get("CommandType")) != 0 {
		command := strings.ToLower(page.values.Form.Get("CommandType").String())
		if command == "del" {
			if page.values.Form.Get("action") != nil || page.values.Form.Get("needpassword") != nil {
				return nativeAdminReadPending(page, http.StatusBadRequest, "\u5220\u9664\u547d\u4ee4\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
			}
			if s.deletion == nil {
				return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u5220\u9664\u670d\u52a1\u5c1a\u672a\u63a5\u5165\uff1b\u672a\u5199\u5165\u3002"), nil
			}
			bound := &nativeAdminGlobalForumRequest{service: s, page: page, request: r}
			return s.deletion.handle(context.WithValue(ctx, nativeAdminGlobalForumRequestKey{}, bound), r, page)
		}
		if command != "check" && command != "uncheck" || page.values.Form.Get("action") != nil || page.values.Form.Get("needpassword") != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u8bba\u575b\u547d\u4ee4\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if s.reads.forumReview == nil {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u5ba1\u6838\u670d\u52a1\u5c1a\u672a\u63a5\u5165\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		bound := &nativeAdminGlobalForumRequest{service: s, page: page, request: r}
		return s.reads.forumReview.handle(context.WithValue(ctx, nativeAdminGlobalForumRequestKey{}, bound), r, page)
	}
	queryToken, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil {
		return Response{}, err
	}
	password := legacy.Text{}
	authorizing := r.Method == http.MethodPost && page.values.Form.Get("action") != nil
	if authorizing {
		if status, message := nativeAdminReadAuthorizeInput(page, r, queryToken); status != 0 {
			return nativeAdminReadPassword(page, status, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", queryToken, message, scopeSiteID), nil
		}
		patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return Response{}, err
		}
		all, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_Filter_All"))
		if err != nil {
			return Response{}, err
		}
		password, err = (legacy.InputFilter{KLIn: patterns.String(), KLFilterAll: all.String(), HasSite: true, SiteList: owner.SiteList, SiteFilter: owner.CharFilter, Manager: true}).WAP(page.values.Form.Get("needpassword"))
		if err != nil || password == nil {
			return Response{}, errors.Join(err, ErrNativeAdminGlobalForumInput)
		}
	} else {
		if page.values.Form.Get("bt_go") != nil && page.values.Form.Get("bt_DoSearch") != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u8bba\u575b\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\u3002"), nil
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(queryToken), []byte(page.values.Form.Get("csrf").String())) != 1 {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u67e5\u8be2\u8868\u5355\u5df2\u5931\u6548\u3002"), nil
		}
		values, err := nativeAdminGlobalForumReadValues(page.values)
		if err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u8bba\u575b\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\u3002"), nil
		}
		page.values = values
		if r.Method == http.MethodPost && values.Form.Get("bt_go") == nil && values.Form.Get("bt_DoSearch") == nil {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u67e5\u8be2\u8868\u5355\u5df2\u5931\u6548\u3002"), nil
		}
	}
	before, gate, err := s.authorize(ctx, page, r, password)
	if err != nil {
		return Response{}, err
	}
	if authorizing || gate.Outcome != auth.NativeAdminOperationGranted {
		response, _ := nativeAdminReadAdmission(page, r, gate, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", queryToken, scopeSiteID, actor.UserID)
		return response, nil
	}
	if len(gate.SetCookies) != 0 {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	filter, controls, query, err := s.displayInputs(page, r, page.values)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u8bba\u575b\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\u3002"), nil
	}
	// Original go/sort state changes precede bindData. A failed list must not
	// roll the already selected page size back or replace it with query fallback.
	if err := nativeAdminGlobalForumSaveControls(page, controls); err != nil {
		return Response{}, err
	}
	response := page.htmlResponse("")
	if err := nativeAdminGlobalForumPageSizeSet(s.reads.dependencies.Settings, page.session, &response, controls.PageSize); err != nil {
		return Response{}, err
	}
	result, err := s.store.List(ctx, filter)
	if err != nil {
		return Response{}, err
	}
	if !nativeAdminGlobalForumPageValid(result, filter) {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	after, gate, err := s.authorize(ctx, page, r, legacy.Text{})
	if err != nil {
		return Response{}, err
	}
	if before != after || gate.Outcome != auth.NativeAdminOperationGranted || len(gate.SetCookies) != 0 {
		return Response{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	controls.Page = result.List.Page
	if err := nativeAdminGlobalForumSaveControls(page, controls); err != nil {
		return Response{}, err
	}
	message, status, flashRaw, err := nativeAdminGlobalForumPeekFlash(page)
	if err != nil {
		return Response{}, err
	}
	deleteMessage, deleteStatus, deleteFlashRaw, err := nativeAdminGlobalForumPeekDeleteFlash(page)
	if err != nil {
		return Response{}, err
	}
	if deleteFlashRaw != "" {
		message, status = deleteMessage, deleteStatus
	}
	deleteToken := ""
	if s.deletion != nil {
		deleteToken, err = nativeAdminReadCSRF(page, nativeAdminForumDeleteCSRF)
		if err != nil {
			return Response{}, err
		}
	}
	reviewToken := ""
	if s.reads.forumReview != nil {
		reviewToken, err = nativeAdminReadCSRF(page, nativeAdminForumReviewCSRF)
		if err != nil {
			return Response{}, err
		}
	}
	if r.Method == http.MethodGet {
		loadTime, err = nativeAdminGlobalForumLoadTime(started, s.reads.dependencies.Now())
		if err != nil {
			return Response{}, err
		}
	}
	body, err := s.present(NativeAdminGlobalForumPresentation{SiteID: before.siteID, ActorID: before.actorID, Page: repository.CloneNativeAdminGlobalForumPage(result), Controls: controls, QueryToken: queryToken, ReviewToken: reviewToken, DeleteToken: deleteToken, Message: message, Query: &query, LoadTime: loadTime})
	if err != nil {
		return Response{}, err
	}
	if body == "" {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if flashRaw != "" {
		current, _ := page.session.GetString(nativeAdminForumReviewFlashKey)
		if current != flashRaw || !page.session.SetString(nativeAdminForumReviewFlashKey, "") {
			return Response{}, auth.ErrNativeAdminForumReviewPending
		}
	}
	if deleteFlashRaw != "" {
		current, _ := page.session.GetString(nativeAdminForumDeleteFlashKey)
		if current != deleteFlashRaw || !page.session.SetString(nativeAdminForumDeleteFlashKey, "") {
			return Response{}, auth.ErrNativeAdminForumDelete
		}
	}
	response.Body = []byte(body)
	if status != 0 {
		response.Status = status
	}
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
