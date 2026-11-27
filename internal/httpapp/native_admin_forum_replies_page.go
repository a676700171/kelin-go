package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeAdminGlobalForumRepliesPath = "/bbs/admin_guestlist.html"
const NativeAdminScopedForumRepliesPath = "/bbs/guestlist.html"

type NativeAdminForumRepliesControls struct {
	Check, DevID, ClassID, BookID, Keyword string
	OrderField                             string
	OrderType, Page, PageSize              int
}

type NativeAdminForumRepliesPresentation struct {
	Global                                     bool
	SiteID, ActorID                            int64
	Page                                       repository.NativeAdminForumRepliesPage
	Controls                                   NativeAdminForumRepliesControls
	QueryToken, ReviewToken, DeleteToken, Message, LoadTime string
}

type NativeAdminForumRepliesPresenter func(NativeAdminForumRepliesPresentation) (string, error)

type NativeAdminForumRepliesPageService struct {
	reads   *NativeAdminReads
	pool    repository.NativeAdminDirectPool
	userDDL string
	present NativeAdminForumRepliesPresenter
	deleteSchema *repository.NativeAdminForumRepliesDeleteSchema
	deleteFiles auth.NativeAdminForumRepliesDeleteFiles
	deleteScoped bool
}

func NewNativeAdminForumRepliesPageService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, userDDL string, present NativeAdminForumRepliesPresenter) (*NativeAdminForumRepliesPageService, error) {
	if reads == nil || present == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || userDDL == "" {
		return nil, auth.ErrNativeAdminForumRepliesPending
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	return &NativeAdminForumRepliesPageService{reads: reads, pool: pool, userDDL: userDDL, present: present}, nil
}

func (s *NativeAdminForumRepliesPageService) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || s.reads == nil || s.present == nil || router == nil {
		return auth.ErrNativeAdminForumRepliesPending
	}
	for _, route := range router.Routes() {
		if route.Path == NativeAdminGlobalForumRepliesPath || route.Path == NativeAdminScopedForumRepliesPath {
			return auth.ErrNativeAdminForumRepliesPending
		}
	}
	router.Any(NativeAdminGlobalForumRepliesPath, nativeAdminResponseHandler(s.Handle))
	router.Any(NativeAdminScopedForumRepliesPath, nativeAdminResponseHandler(s.Handle))
	return nil
}

func nativeAdminForumRepliesPrefix(global bool) string {
	if global {
		return "NativeAdminGlobalForumReplies:"
	}
	return "NativeAdminScopedForumReplies:"
}

func nativeAdminForumRepliesValuesAllowed(values legacy.RequestValues) bool {
	for _, item := range values.Query {
		switch strings.ToLower(item.Name.String()) {
		case "classid", "bookid", "tositeid", "page", "sort", "id":
		default:
			return false
		}
	}
	for _, item := range values.Form {
		switch strings.ToLower(item.Name.String()) {
		case "dropdownlist1", "textbox1", "textbox2", "textbox3", "textbox4", "tb_page", "tb_pagecount", "bt_go", "bt_dosearch", "commandtype", "hidhangbiaoshis", "chkselect", "chkall", "csrf":
		default:
			return false
		}
	}
	return true
}

func nativeAdminForumRepliesInputs(values legacy.RequestValues, state NativeAdminForumRepliesControls, global bool, siteID int64, klIn string, post bool) (repository.NativeAdminForumRepliesFilter, NativeAdminForumRepliesControls, error) {
	if !nativeAdminForumRepliesValuesAllowed(values) || values.Form.Get("bt_go") != nil && values.Form.Get("bt_DoSearch") != nil {
		return repository.NativeAdminForumRepliesFilter{}, state, auth.ErrNativeAdminForumRepliesInput
	}
	if state.Page == 0 {
		state.Page = 1
	}
	if state.PageSize == 0 {
		state.PageSize = 25
	}
	if state.OrderField == "" {
		state.OrderField, state.OrderType = "id", 1
	}
	for _, item := range []struct {
		key  string
		dest *string
	}{{"DropDownList1", &state.Check}, {"TextBox3", &state.DevID}, {"TextBox1", &state.ClassID}, {"TextBox4", &state.BookID}, {"TextBox2", &state.Keyword}} {
		if value := values.Form.Get(item.key); value != nil {
			*item.dest = value.String()
		}
	}
	queryClass, queryBook := values.Query.Get("classid").String(), values.Query.Get("bookid").String()
	if queryClass != "" {
		state.ClassID = queryClass
	}
	if queryBook != "" {
		state.BookID = queryBook
	}
	if global && values.Query.Get("tositeid").String() != "" {
		state.DevID = values.Query.Get("tositeid").String()
	}
	parsePage := func(raw legacy.Text) (int, error) {
		n, err := legacy.ParseInt64(raw.Trim().String())
		if err != nil || n < 1 || n > 2147483647 {
			return 0, errors.Join(err, auth.ErrNativeAdminForumRepliesInput)
		}
		return int(n), nil
	}
	if value := values.Query.Get("page"); value != nil {
		page, err := parsePage(value)
		if err != nil {
			return repository.NativeAdminForumRepliesFilter{}, state, err
		}
		state.Page = page
	}
	if sort := values.Query.Get("sort"); sort != nil {
		name := strings.ToLower(sort.String())
		if state.OrderField == name {
			if state.OrderType == 0 {
				state.OrderType = 1
			} else {
				state.OrderType = 0
			}
		}
		state.OrderField = name
	}
	if values.Form.Get("bt_go") != nil {
		page, err := parsePage(values.Form.Get("tb_page"))
		if err != nil {
			return repository.NativeAdminForumRepliesFilter{}, state, err
		}
		size, err := parsePage(values.Form.Get("tb_pagecount"))
		if err != nil {
			return repository.NativeAdminForumRepliesFilter{}, state, err
		}
		state.Page, state.PageSize = page, size
	}
	search := post && values.Form.Get("bt_DoSearch") != nil
	f := repository.NativeAdminForumRepliesFilter{Global: global, SiteID: siteID, SearchEvent: search, OrderField: state.OrderField, OrderType: state.OrderType, Page: state.Page, PageSize: state.PageSize}
	clean := func(s string) (string, error) {
		out, err := legacy.NativeAdminForumRepliesToHtm(legacy.TextFromString(s).Trim(), klIn)
		return out.String(), err
	}
	status, err := clean(state.Check)
	if err != nil {
		return f, state, err
	}
	if status != "" {
		if status != "0" && status != "1" {
			return f, state, auth.ErrNativeAdminForumRepliesInput
		}
		n := int64(0)
		if status == "1" {
			n = 1
		}
		f.Check = &n
	}
	if global {
		dev, err := clean(state.DevID)
		if err != nil {
			return f, state, err
		}
		if dev != "" {
			f.DevID = &dev
		}
	}
	classText, bookText := state.ClassID, state.BookID
	if !global && !search {
		classText, bookText = "", ""
		if !post {
			classText, bookText = queryClass, queryBook
		}
	}
	for _, item := range []struct {
		raw  string
		dest **int64
	}{{classText, &f.ClassID}, {bookText, &f.BookID}} {
		text, err := clean(item.raw)
		if err != nil {
			return f, state, err
		}
		if text == "" {
			continue
		}
		n, err := legacy.ParseInt64(text)
		if err != nil {
			return f, state, err
		}
		*item.dest = &n
	}
	if global || search {
		f.Keyword, err = clean(state.Keyword)
		if err != nil {
			return f, state, err
		}
	}
	if f.Page < 1 || f.PageSize < 1 || f.OrderType != 0 && f.OrderType != 1 {
		return f, state, auth.ErrNativeAdminForumRepliesInput
	}
	allowedSort := state.OrderField == "id" || state.OrderField == "ischeck" || state.OrderField == "classid" || state.OrderField == "bookid" || state.OrderField == "nickname" || state.OrderField == "redate" || global && state.OrderField == "devid"
	if !allowedSort {
		return f, state, auth.ErrNativeAdminForumRepliesInput
	}
	return f, state, nil
}

type nativeAdminForumRepliesAdmission struct {
	auth.NativeAdminForumRepliesAdmission
	password string
}

func (s *NativeAdminForumRepliesPageService) authorize(ctx context.Context, page *adminPageContext, global bool) (nativeAdminForumRepliesAdmission, auth.NativeAdminOperationResult, error) {
	actor, owner, siteID, logged, err := s.reads.fresh(ctx, page)
	if err != nil {
		return nativeAdminForumRepliesAdmission{}, auth.NativeAdminOperationResult{}, err
	}
	if !logged {
		return nativeAdminForumRepliesAdmission{}, auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationLoginRequired}, nil
	}
	// Latest WEB producers use CheckManagerLvl, not the independent WAP gate.
	a := nativeAdminForumRepliesAdmission{NativeAdminForumRepliesAdmission: auth.NativeAdminForumRepliesAdmission{Global: global, SiteID: siteID, ActorID: actor.UserID, ActorSiteID: actor.SiteID, OwnerID: owner.UserID, Role: actor.ManagerLevel, IsCheckSite: strconv.FormatInt(owner.IsCheckSite, 10), Index: -1}, password: actor.Password}
	if !a.ReadAllowed() {
		return a, auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	return a, auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationGranted, SiteID: siteID, UserID: actor.UserID}, nil
}

type nativeAdminForumRepliesRequestAdapter struct {
	service   *NativeAdminForumRepliesPageService
	page      *adminPageContext
	request   *http.Request
	base      auth.NativeAdminForumRepliesAdmission
	proof     string
	password  string
	selection string
	filter    repository.NativeAdminForumRepliesFilter
}

func (a *nativeAdminForumRepliesRequestAdapter) fresh(ctx context.Context) error {
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" || proof != a.proof {
		return auth.ErrNativeAdminForumRepliesDenied
	}
	current, gate, err := a.service.authorize(ctx, a.page, a.base.Global)
	want := a.base
	want.Command = ""
	if err != nil || current.NativeAdminForumRepliesAdmission != want || current.password != a.password || gate.Outcome != auth.NativeAdminOperationGranted || len(gate.SetCookies) != 0 {
		return errors.Join(err, auth.ErrNativeAdminForumRepliesDenied)
	}
	return a.base.CommandAllowed()
}

func (a *nativeAdminForumRepliesRequestAdapter) AuthorizeNativeAdminForumRepliesBatch(ctx context.Context, request auth.NativeAdminForumRepliesRequest) (auth.NativeAdminForumRepliesAdmission, error) {
	if a.request.Method != http.MethodPost || request.Global != a.base.Global || request.Command != a.base.Command || request.Selection != a.selection {
		return auth.NativeAdminForumRepliesAdmission{}, auth.ErrNativeAdminForumRepliesDenied
	}
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumRepliesAdmission{}, err
	}
	return a.base, nil
}

func (a *nativeAdminForumRepliesRequestAdapter) AuthorizeNativeAdminForumRepliesItem(ctx context.Context, index int, id int64) (auth.NativeAdminForumRepliesAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumRepliesAdmission{}, err
	}
	current := a.base
	current.Index, current.ReplyID = index, id
	return current, nil
}

func (a *nativeAdminForumRepliesRequestAdapter) RevalidateNativeAdminForumReplies(ctx context.Context, admission auth.NativeAdminForumRepliesAdmission) error {
	want := a.base
	want.Index, want.ReplyID = admission.Index, admission.ReplyID
	if admission != want {
		return auth.ErrNativeAdminForumRepliesDenied
	}
	return a.fresh(ctx)
}

func (a *nativeAdminForumRepliesRequestAdapter) BindNativeAdminForumReplies(ctx context.Context) (auth.NativeAdminForumRepliesBinding, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumRepliesBinding{}, err
	}
	p, err := (repository.NativeAdminForumRepliesRepository{Pool: a.service.pool}).List(ctx, a.filter)
	if err != nil {
		return auth.NativeAdminForumRepliesBinding{}, err
	}
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumRepliesBinding{}, err
	}
	return auth.NativeAdminForumRepliesBinding{Total: p.Total, Page: p.Page, PageSize: p.PageSize, Pages: p.Pages, ReturnedRows: len(p.Rows), OrderField: p.Filter.OrderField, OrderType: p.Filter.OrderType}, nil
}

func (s *NativeAdminForumRepliesPageService) Handle(ctx context.Context, request *http.Request) (Response, error) {
	if s == nil || s.reads == nil || s.present == nil || ctx == nil || request == nil || request.URL == nil {
		return Response{}, auth.ErrNativeAdminForumRepliesPending
	}
	global := request.URL.Path == NativeAdminGlobalForumRepliesPath
	if !global && request.URL.Path != NativeAdminScopedForumRepliesPath {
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
	prefix := nativeAdminForumRepliesPrefix(global)
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return page.redirect("/admin/login.html"), nil
	}
	issued, _ := page.session.GetString(prefix + "Proof")
	if issued != proof {
		for _, key := range []string{"QueryCSRF", "ReviewCSRF", "DeleteCSRF", "Controls", "Flash"} {
			if !page.session.SetString(prefix+key, "") {
				return Response{}, auth.ErrNativeAdminForumRepliesPending
			}
		}
		if !page.session.SetString(prefix+"Proof", proof) {
			return Response{}, auth.ErrNativeAdminForumRepliesPending
		}
	}
	queryToken, err := nativeAdminReadCSRF(page, prefix+"QueryCSRF")
	if err != nil {
		return Response{}, err
	}
	before, gate, err := s.authorize(ctx, page, global)
	if err != nil {
		return Response{}, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted {
		response, _ := nativeAdminReadAdmission(page, request, gate, "\u8bba\u575b\u56de\u590d", request.URL.Path, queryToken, before.SiteID, before.ActorID)
		return response, nil
	}
	if len(gate.SetCookies) != 0 {
		return Response{}, auth.ErrNativeAdminForumRepliesPending
	}
	var controls NativeAdminForumRepliesControls
	if raw, _ := page.session.GetString(prefix + "Controls"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &controls); err != nil {
			return Response{}, err
		}
	}
	if global {
		controls.PageSize, err = nativeAdminGlobalForumPageSizeGet(s.reads.dependencies.Settings, request, page.session)
		if err != nil {
			return Response{}, err
		}
	}
	klIn, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	filter, controls, err := nativeAdminForumRepliesInputs(page.values, controls, global, before.SiteID, klIn.String(), request.Method == http.MethodPost)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u56de\u590d\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\u3002"), nil
	}
	reviewToken, err := nativeAdminReadCSRF(page, prefix+"ReviewCSRF")
	if err != nil {
		return Response{}, err
	}
	deleteToken := ""
	if s.deleteSchema != nil && (global || s.deleteScoped) {
		deleteToken, err = nativeAdminReadCSRF(page, prefix+"DeleteCSRF")
		if err != nil { return Response{}, err }
	}
	commandValue, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("CommandType"), klIn.String())
	if err != nil {
		return Response{}, err
	}
	command := strings.ToLower(commandValue.String())
	if request.Method == http.MethodPost {
		wantToken := queryToken
		if command != "" {
			wantToken = reviewToken
		}
		if command == "del" {
			if deleteToken == "" { return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u56de\u590d\u5220\u9664\u4f9d\u8d56\u5c1a\u672a\u786e\u8ba4\uff1b\u672a\u5220\u9664\u3002"), nil }
			wantToken = deleteToken
		}
		if subtle.ConstantTimeCompare([]byte(wantToken), []byte(page.values.Form.Get("csrf").String())) != 1 {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if command != "" && command != "check" && command != "uncheck" && command != "del" || command == "" && page.values.Form.Get("bt_go") == nil && page.values.Form.Get("bt_DoSearch") == nil || command != "" && (page.values.Form.Get("bt_go") != nil || page.values.Form.Get("bt_DoSearch") != nil || page.values.Form.Get("needpassword") != nil) {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u56de\u590d\u547d\u4ee4\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
	}
	encoded, err := json.Marshal(controls)
	if err != nil || !page.session.SetString(prefix+"Controls", string(encoded)) {
		return Response{}, errors.Join(err, auth.ErrNativeAdminForumRepliesPending)
	}
	sizeResponse := page.htmlResponse("")
	if global {
		if err := nativeAdminGlobalForumPageSizeSet(s.reads.dependencies.Settings, page.session, &sizeResponse, controls.PageSize); err != nil {
			return Response{}, err
		}
	}
	if command != "" {
		before.Command = command
		if err := before.CommandAllowed(); err != nil {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u65e0\u5ba1\u6838\u6743\u9650\u6216\u7ad9\u70b9\u5185\u5bb9\u9700\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u3002"), nil
		}
		selection, err := legacy.NativeAdminForumRepliesToHtm(page.values.Form.Get("hidHangBiaoShis"), klIn.String())
		if err != nil {
			return Response{}, err
		}
		adapter := &nativeAdminForumRepliesRequestAdapter{service: s, page: page, request: request, base: before.NativeAdminForumRepliesAdmission, proof: proof, password: before.password, selection: selection.String(), filter: filter}
		var writer auth.NativeAdminForumRepliesWriter
		if command == "del" {
			// Consume this one-use token before opening the effectful lease.
			if !page.session.SetString(prefix+"DeleteCSRF", "") { return Response{}, auth.ErrNativeAdminForumRepliesPending }
			writer, err = repository.NewNativeAdminForumRepliesDeleteRepository(s.pool, *s.deleteSchema, s.deleteScoped, adapter, s.deleteFiles)
		} else {
			writer, err = repository.NewNativeAdminForumRepliesReviewRepository(s.pool, s.userDDL, adapter)
		}
		if err != nil { return Response{}, err }
		service, err := auth.NewNativeAdminForumReplies(writer, adapter)
		if err != nil {
			return Response{}, err
		}
		result, applyErr := service.Apply(ctx, auth.NativeAdminForumRepliesRequest{Global: global, Command: command, Selection: selection.String()})
		message := "\u5ba1\u6838\u64cd\u4f5c\u5b8c\u6210\u3002"
		if command == "del" { message = "\u5220\u9664\u64cd\u4f5c\u5b8c\u6210\u3002" }
		if applyErr != nil || !result.Complete {
			message = "\u64cd\u4f5c\u672a\u5168\u90e8\u786e\u8ba4\uff1b\u5df2\u5b8c\u6210\u7684\u9879\u76ee\u4fdd\u7559\uff0c\u8bf7\u5237\u65b0\u6838\u5bf9\u3002"
		}
		flash, err := json.Marshal(struct {
			Message string
			Result  auth.NativeAdminForumRepliesResult
		}{message, result})
		if err != nil {
			return Response{}, err
		}
		if !page.session.SetString(prefix+"Flash", string(flash)) || !page.session.SetString(prefix+"ReviewCSRF", "") {
			return Response{}, auth.ErrNativeAdminForumRepliesPending
		}
		response := page.redirect(request.URL.Path)
		response.Status = http.StatusSeeOther
		response.Header["Set-Cookie"] = append(response.Header["Set-Cookie"], sizeResponse.Header.Values("Set-Cookie")...)
		return response, nil
	}
	result, err := (repository.NativeAdminForumRepliesRepository{Pool: s.pool}).List(ctx, filter)
	if err != nil {
		return Response{}, err
	}
	after, gate, err := s.authorize(ctx, page, global)
	if err != nil {
		return Response{}, err
	}
	currentProof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if after != before || currentProof != proof || gate.Outcome != auth.NativeAdminOperationGranted || len(gate.SetCookies) != 0 {
		return Response{}, auth.ErrNativeAdminForumRepliesDenied
	}
	controls.Page = result.Page
	encoded, err = json.Marshal(controls)
	if err != nil || !page.session.SetString(prefix+"Controls", string(encoded)) {
		return Response{}, errors.Join(err, auth.ErrNativeAdminForumRepliesPending)
	}
	flashRaw, _ := page.session.GetString(prefix + "Flash")
	message := ""
	if flashRaw != "" {
		var flash struct {
			Message string
			Result  auth.NativeAdminForumRepliesResult
		}
		if err := json.Unmarshal([]byte(flashRaw), &flash); err != nil {
			return Response{}, err
		}
		if flash.Result.Version != 1 || flash.Result.FailedIndex < -1 || flash.Result.Entries == nil {
			return Response{}, auth.ErrNativeAdminForumRepliesPending
		}
		message = flash.Message
	}
	load, err := nativeAdminGlobalForumLoadTime(started, s.reads.dependencies.Now())
	if err != nil {
		return Response{}, err
	}
	body, err := s.present(NativeAdminForumRepliesPresentation{Global: global, SiteID: before.SiteID, ActorID: before.ActorID, Page: repository.CloneNativeAdminForumRepliesPage(result), Controls: controls, QueryToken: queryToken, ReviewToken: reviewToken, DeleteToken: deleteToken, Message: message, LoadTime: load})
	if err != nil || body == "" {
		return Response{}, errors.Join(err, auth.ErrNativeAdminForumRepliesPending)
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if message != "" && !page.session.SetString(prefix+"Flash", "") {
		return Response{}, auth.ErrNativeAdminForumRepliesPending
	}
	response := sizeResponse
	response.Body = []byte(body)
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}


