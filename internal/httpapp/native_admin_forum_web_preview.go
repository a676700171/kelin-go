package httpapp

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeAdminForumWebPreviewRoute = "/bbs/viewUser.html"
const nativeAdminForumWebPreviewCSRF = "NativeAdminForumWebPreview:CSRF"
const nativeAdminForumWebPreviewProof = "NativeAdminForumWebPreview:Proof"
const nativeAdminForumWebPreviewPagerStateKey = "NativeAdminForumWebPreview:PagerState"

type NativeAdminForumWebPreviewStore interface {
	Read(context.Context, repository.NativeAdminForumWebPreviewScope) (repository.NativeAdminForumWebPreviewPage, error)
	IncrementInitialClick(context.Context, repository.NativeAdminForumWebPreviewScope) error
}

type NativeAdminForumWebPreviewPresentation struct {
	SiteID, ActorID      int64
	Page                 repository.NativeAdminForumWebPreviewPage
	PagerToken, LoadTime string
	PagerInput           string
}

type NativeAdminForumWebPreviewPresenter func(NativeAdminForumWebPreviewPresentation) (string, error)

type NativeAdminForumWebPreviewService struct {
	reads      *NativeAdminReads
	store      NativeAdminForumWebPreviewStore
	present    NativeAdminForumWebPreviewPresenter
	registered bool
}

func NewNativeAdminForumWebPreviewService(reads *NativeAdminReads, store NativeAdminForumWebPreviewStore, present NativeAdminForumWebPreviewPresenter) (*NativeAdminForumWebPreviewService, error) {
	if reads == nil || nativeMemberLoginMissing(store) || present == nil {
		return nil, repository.ErrNativeAdminForumWebPreview
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	return &NativeAdminForumWebPreviewService{reads: reads, store: store, present: present}, nil
}

func (s *NativeAdminForumWebPreviewService) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || router == nil || s.reads == nil || nativeMemberLoginMissing(s.store) || s.present == nil || s.registered {
		return repository.ErrNativeAdminForumWebPreview
	}
	for _, route := range router.Routes() {
		if route.Path == nativeAdminForumWebPreviewRoute {
			return repository.ErrNativeAdminForumWebPreview
		}
	}
	handler := nativeAdminResponseHandler(s.Handle)
	router.GET(nativeAdminForumWebPreviewRoute, handler)
	router.POST(nativeAdminForumWebPreviewRoute, handler)
	s.registered = true
	return nil
}

func nativeAdminForumWebPreviewDecimal(raw string, max int64) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n <= 0 || n > max || strconv.FormatInt(n, 10) != raw {
		return 0, repository.ErrNativeAdminForumWebPreview
	}
	return n, nil
}

func nativeAdminForumWebPreviewInputs(values legacy.RequestValues, method string) (int64, int, error) {
	for _, field := range values.Query {
		if !strings.EqualFold(field.Name.String(), "bookid") {
			return 0, 0, repository.ErrNativeAdminForumWebPreview
		}
	}
	book, err := nativeAdminForumWebPreviewDecimal(values.Query.Get("bookid").String(), math.MaxInt64)
	if err != nil {
		return 0, 0, err
	}
	if method == http.MethodGet {
		if len(values.Form) != 0 {
			return 0, 0, repository.ErrNativeAdminForumWebPreview
		}
		return book, 1, nil
	}
	if method != http.MethodPost {
		return 0, 0, repository.ErrNativeAdminForumWebPreview
	}
	for _, field := range values.Form {
		switch strings.ToLower(field.Name.String()) {
		case "bookid", "action", "page", "csrf", "aspnetpager1", "aspnetpager1_input":
		case "commandtype", "hidhangbiaoshis":
			if len(field.Value) != 0 {
				return 0, 0, repository.ErrNativeAdminForumWebPreview
			}
		default:
			return 0, 0, repository.ErrNativeAdminForumWebPreview
		}
	}
	posted, err := nativeAdminForumWebPreviewDecimal(values.Form.Get("bookid").String(), math.MaxInt64)
	if err != nil || posted != book || values.Form.Get("action").String() != "page" {
		return 0, 0, repository.ErrNativeAdminForumWebPreview
	}
	if submitter := values.Form.Get("AspNetPager1"); submitter != nil {
		// Numeric postback supplies an event argument; GO has no argument and uses
		// the separately loaded InputPageNumber. They must not be conflated.
		if submitter.String() != "GO" || values.Form.Get("page") != nil {
			return 0, 0, repository.ErrNativeAdminForumWebPreview
		}
		return book, 0, nil
	}
	index, err := nativeAdminForumWebPreviewDecimal(values.Form.Get("page").String(), math.MaxInt32)
	if err != nil {
		return 0, 0, err
	}
	return book, int(index), nil
}

type nativeAdminForumWebPreviewPagerState struct {
	BookID       int64
	PageCount    int
	Input, Proof string
}

func nativeAdminForumWebPreviewPagerKey(book int64) string {
	return nativeAdminForumWebPreviewPagerStateKey + ":" + strconv.FormatInt(book, 10)
}

func nativeAdminForumWebPreviewPagerInt(raw string) (int64, error) {
	value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
	if err != nil || value < math.MinInt32 || value > math.MaxInt32 {
		return 0, repository.ErrNativeAdminForumWebPreview
	}
	return value, nil
}

// LoadPostData runs before RaisePostBackEvent. Only an in-range parsed integer
// assigns InputPageNumber, preserving the entire ORIGINAL input string. The
// numeric argument remains independent; GO's empty argument uses saved input.
func nativeAdminForumWebPreviewPagerEvent(state nativeAdminForumWebPreviewPagerState, argument int, input legacy.Text) (nativeAdminForumWebPreviewPagerState, int, error) {
	if argument < 0 || state.PageCount < 0 {
		return state, 0, repository.ErrNativeAdminForumWebPreview
	}
	if input != nil && len(input.Trim()) != 0 {
		number, err := nativeAdminForumWebPreviewPagerInt(input.String())
		if err != nil {
			return state, 0, err
		}
		if number > 0 && number <= int64(state.PageCount) {
			state.Input = input.String()
		}
	}
	if argument != 0 {
		return state, argument, nil
	}
	number, err := nativeAdminForumWebPreviewPagerInt(state.Input)
	if err != nil || number <= 0 {
		return state, 0, repository.ErrNativeAdminForumWebPreview
	}
	return state, int(number), nil
}

func nativeAdminForumWebPreviewLoadPagerState(session *ASPNETSession, book int64, proof string) (nativeAdminForumWebPreviewPagerState, error) {
	empty := nativeAdminForumWebPreviewPagerState{BookID: book, Proof: proof}
	if session == nil || book <= 0 || proof == "" {
		return empty, repository.ErrNativeAdminForumWebPreview
	}
	raw, _ := session.GetString(nativeAdminForumWebPreviewPagerKey(book))
	if raw == "" {
		return empty, nil
	}
	var state nativeAdminForumWebPreviewPagerState
	if err := json.Unmarshal([]byte(raw), &state); err != nil || state.BookID <= 0 || state.PageCount < 0 || state.PageCount > math.MaxInt32 {
		return empty, repository.ErrNativeAdminForumWebPreview
	}
	if state.BookID != book || state.Proof != proof {
		return empty, nil
	}
	// Retained input may exceed a NEW smaller PageCount; the original getter
	// never rewrites InputPageNumber after a later RecordCount change.
	if state.Input != "" {
		number, err := nativeAdminForumWebPreviewPagerInt(state.Input)
		if err != nil || number <= 0 {
			return empty, repository.ErrNativeAdminForumWebPreview
		}
	}
	return state, nil
}

func nativeAdminForumWebPreviewSavePagerState(session *ASPNETSession, state nativeAdminForumWebPreviewPagerState) error {
	if session == nil {
		return repository.ErrNativeAdminForumWebPreview
	}
	raw, err := json.Marshal(state)
	if err != nil || !session.SetString(nativeAdminForumWebPreviewPagerKey(state.BookID), string(raw)) {
		return repository.ErrNativeAdminForumWebPreview
	}
	return nil
}

type nativeAdminForumWebPreviewAdmission struct {
	site, actor, actorSite, owner int64
	role, proof, password         string
}

func (s *NativeAdminForumWebPreviewService) admit(ctx context.Context, page *adminPageContext) (out nativeAdminForumWebPreviewAdmission, logged, allowed bool, err error) {
	actor, owner, site, ok, err := s.reads.fresh(ctx, page)
	if err != nil || !ok {
		return out, false, false, err
	}
	logged = true
	// Latest BasePage.CheckManagerLvl("04"), no classadmin or WAP password gate.
	if actor.ManagerLevel != "00" && actor.ManagerLevel != "01" && actor.ManagerLevel != "03" && actor.ManagerLevel != "04" {
		return out, logged, false, nil
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" {
		return out, false, false, nil
	}
	out = nativeAdminForumWebPreviewAdmission{site: site, actor: actor.UserID, actorSite: actor.SiteID, owner: owner.UserID, role: actor.ManagerLevel, proof: proof, password: actor.Password}
	return out, logged, true, nil
}

func nativeAdminForumWebPreviewPageValid(page repository.NativeAdminForumWebPreviewPage, scope repository.NativeAdminForumWebPreviewScope) bool {
	if page.BookID != scope.BookID || page.PageSize != 30 || page.Total < 0 || page.Total > math.MaxInt32 {
		return false
	}
	pages := int64(1)
	if page.Total > 0 {
		pages = (page.Total-1)/30 + 1
	}
	want := scope.Page
	if int64(want) > pages {
		want = int(pages)
	}
	if page.Pages != int(pages) || page.Page != want || len(page.Replies) > 30 {
		return false
	}
	if post := page.Post; post != nil && (post.ID != scope.BookID || post.SiteID <= 0 || scope.Role != "00" && post.SiteID != scope.SiteID) {
		return false
	}
	offset := int64(page.Page-1) * 30
	previous := int64(math.MaxInt64)
	for i, reply := range page.Replies {
		if reply.ID <= 0 || reply.BookID != scope.BookID || reply.Floor != offset+int64(i)+1 || i > 0 && reply.ID >= previous {
			return false
		}
		previous = reply.ID
	}
	return true
}

func (s *NativeAdminForumWebPreviewService) Handle(ctx context.Context, request *http.Request) (Response, error) {
	if s == nil || ctx == nil || request == nil || request.URL == nil || request.URL.Path != nativeAdminForumWebPreviewRoute || s.reads == nil || nativeMemberLoginMissing(s.store) || s.present == nil {
		return Response{}, repository.ErrNativeAdminForumWebPreview
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if response, ok := nativeAdminReadMethod(request); !ok {
		return response, nil
	}
	page, err := openNativeAdminPage(s.reads.dependencies.Sessions, request)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	start := s.reads.dependencies.Now()
	before, logged, allowed, err := s.admit(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !logged {
		return page.redirect("/admin/login.html"), nil
	}
	if !allowed {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u65e0\u6743\u67e5\u770b\u8bba\u575b\u5e16\u5b50\u3002"), nil
	}
	book, index, err := nativeAdminForumWebPreviewInputs(page.values, request.Method)
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u5e16\u5b50\u6216\u5206\u9875\u53c2\u6570\u65e0\u6548\u3002"), nil
	}
	issuedFor, _ := page.session.GetString(nativeAdminForumWebPreviewProof)
	if issuedFor != before.proof {
		if !page.session.SetString(nativeAdminForumWebPreviewCSRF, "") || !page.session.SetString(nativeAdminForumWebPreviewPagerKey(book), "") || !page.session.SetString(nativeAdminForumWebPreviewProof, before.proof) {
			return Response{}, repository.ErrNativeAdminForumWebPreview
		}
	}
	token, err := nativeAdminReadCSRF(page, nativeAdminForumWebPreviewCSRF)
	if err != nil {
		return Response{}, err
	}
	if request.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u5206\u9875\u8868\u5355\u5df2\u5931\u6548\u3002"), nil
	}
	pager := nativeAdminForumWebPreviewPagerState{BookID: book, Proof: before.proof}
	if request.Method == http.MethodPost {
		pager, err = nativeAdminForumWebPreviewLoadPagerState(page.session, book, before.proof)
		if err != nil {
			return Response{}, err
		}
		oldInput := pager.Input
		pager, index, err = nativeAdminForumWebPreviewPagerEvent(pager, index, page.values.Form.Get("AspNetPager1_input"))
		if err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u5206\u9875\u8f93\u5165\u65e0\u6548\u3002"), nil
		}
		if pager.Input != oldInput {
			if err := nativeAdminForumWebPreviewSavePagerState(page.session, pager); err != nil {
				return Response{}, err
			}
		}
	}
	scope := repository.NativeAdminForumWebPreviewScope{SiteID: before.site, ActorID: before.actor, BookID: book, Role: before.role, Page: index, Initial: request.Method == http.MethodGet}
	result, err := s.store.Read(ctx, scope)
	if err != nil {
		return Response{}, err
	}
	if !nativeAdminForumWebPreviewPageValid(result, scope) {
		return Response{}, repository.ErrNativeAdminForumWebPreview
	}
	// Own the entire nullable DTO before any later callback can reuse its storage.
	result = repository.CloneNativeAdminForumWebPreviewPage(result)
	after, logged, allowed, err := s.admit(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !logged || !allowed || before != after {
		nativeAdminClearLoginProof(page.session)
		return page.redirect("/admin/login.html"), nil
	}
	if scope.Initial {
		if err := s.store.IncrementInitialClick(ctx, scope); err != nil {
			return Response{}, err
		}
		after, logged, allowed, err = s.admit(ctx, page)
		if err != nil {
			return Response{}, err
		}
		if !logged || !allowed || before != after {
			nativeAdminClearLoginProof(page.session)
			return page.redirect("/admin/login.html"), nil
		}
	}
	pager.PageCount = int(result.Total / 30)
	if result.Total%30 != 0 {
		pager.PageCount++
	}
	if err := nativeAdminForumWebPreviewSavePagerState(page.session, pager); err != nil {
		return Response{}, err
	}
	elapsed, err := nativeAdminGlobalForumLoadTime(start, s.reads.dependencies.Now())
	if err != nil {
		return Response{}, err
	}
	body, err := s.present(NativeAdminForumWebPreviewPresentation{SiteID: before.site, ActorID: before.actor, Page: result, PagerToken: token, LoadTime: elapsed, PagerInput: pager.Input})
	if err != nil {
		return Response{}, err
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	response := page.htmlResponse(body)
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}

var _ NativeRouteRegistrar = (*NativeAdminForumWebPreviewService)(nil)
var _ NativeAdminForumWebPreviewStore = repository.NativeAdminForumWebPreviewRepository{}
