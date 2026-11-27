package httpapp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type NativeAdminScopedForumPageService struct {
	reads   *NativeAdminReads
	command func(auth.NativeAdminScopedForumReviewAuthorizer) (*repository.NativeAdminScopedForumReviewRepository, error)
}

func NewNativeAdminScopedForumPageService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminForumReviewSchema) (*NativeAdminScopedForumPageService, error) {
	if reads == nil {
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	var accountPool, forumPool repository.NativeAdminDirectPool
	switch value := reads.dependencies.Accounts.(type) {
	case repository.NativeAdminDirectAccountsRepository:
		accountPool = value.Pool
	case *repository.NativeAdminDirectAccountsRepository:
		if value == nil {
			return nil, auth.ErrNativeAdminForumReviewPending
		}
		accountPool = value.Pool
	default:
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	switch value := reads.dependencies.Forum.(type) {
	case repository.NativeAdminDirectForumRepository:
		forumPool = value.Pool
	case *repository.NativeAdminDirectForumRepository:
		if value == nil {
			return nil, auth.ErrNativeAdminForumReviewPending
		}
		forumPool = value.Pool
	default:
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	if pool != accountPool || pool != forumPool {
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	service := &NativeAdminScopedForumPageService{reads: reads}
	service.command = func(a auth.NativeAdminScopedForumReviewAuthorizer) (*repository.NativeAdminScopedForumReviewRepository, error) {
		return repository.NewNativeAdminScopedForumReviewRepository(pool, schema, a)
	}
	if _, err := service.command(&nativeAdminScopedForumReviewAuthorizer{}); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *NativeAdminScopedForumPageService) Handle(ctx context.Context, r *http.Request) (Response, error) {
	if s == nil || s.reads == nil || s.command == nil || ctx == nil || r == nil {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	if response, ok := nativeAdminReadMethod(r); !ok {
		return response, nil
	}
	if nativeMemberLoginMissing(s.reads.dependencies.Forum) {
		return Response{}, errNativeAdminReads
	}
	page, err := openNativeAdminPage(s.reads.dependencies.Sessions, r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	return s.handlePage(ctx, r, page)
}

// The global composition passes its already-parsed page while holding the
// same request lock, so a POST body is never consumed twice or self-locked.
func (s *NativeAdminScopedForumPageService) handlePage(ctx context.Context, r *http.Request, page *adminPageContext) (Response, error) {
	if s == nil || s.reads == nil || s.command == nil || ctx == nil || r == nil || page == nil || page.session == nil {
		return Response{}, auth.ErrNativeAdminForumReviewPending
	}
	actor, owner, siteID, ok, err := s.reads.fresh(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !ok {
		return page.redirect("/admin/login.html"), nil
	}
	if actor.ManagerLevel != "01" && actor.ManagerLevel != "04" {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u5f53\u524d\u7f51\u7ad9\u8bba\u575b\u7ba1\u7406\u6743\u9650\u3002"), nil
	}
	for _, values := range []legacy.Values{page.values.Query, page.values.Form} {
		if target := values.Get("tositeid"); target != nil && target.String() != "" && target.String() != strconv.FormatInt(siteID, 10) {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u4e0d\u5141\u8bb8\u8de8\u7f51\u7ad9\u67e5\u8be2\u8bba\u575b\u5185\u5bb9\u3002"), nil
		}
	}
	if err := nativeAdminScopedForumBindTokens(page); err != nil {
		return Response{}, err
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && page.values.Form.Get("CommandType") != nil {
		if _, err := nativeAdminForumReviewInput(page.values); err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u5ba1\u6838\u8868\u5355\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if s.command == nil {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u5ba1\u6838\u5199\u5165\u4f9d\u8d56\u672a\u63a5\u5165\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		return s.handleReview(ctx, r, page)
	}
	if status, message := nativeAdminReadAuthorizeInput(page, r, token); status != 0 {
		return nativeAdminReadPassword(page, status, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", token, message, siteID), nil
	}
	classes, err := s.reads.dependencies.Forum.Classes(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	userText := strconv.FormatInt(actor.UserID, 10) // Native admin login writes canonical IDs, not a member SID text.
	global := actor.ManagerLevel == "01" || actor.ManagerLevel == "04"
	var visible []repository.AdminForumClass
	filter := repository.AdminForumFilter{Restricted: true, Status: "active", Page: 1, PageSize: 20}
	seen := map[int64]bool{}
	var realAdmins []string
	for _, class := range classes {
		if class.ID <= 0 || seen[class.ID] {
			return Response{}, errNativeAdminReads
		}
		seen[class.ID] = true
		classAdmin := strings.Contains("|"+class.Admin+"|", "|"+userText+"|")
		if global || classAdmin {
			visible = append(visible, class)
			filter.AllowedClasses = append(filter.AllowedClasses, class.ID)
			if classAdmin {
				realAdmins = append(realAdmins, class.Admin)
			}
		}
	}
	if !global && len(visible) == 0 {
		if actor.ManagerLevel == "03" {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "03 \u5168\u7ad9\u8bba\u575b\u6743\u9650\u9700\u6700\u65b0\u65b9\u6cd5\u89c1\u8bc1\uff1b\u672a\u8bfb\u53d6\u5e16\u5b50\u3002"), nil
		}
		return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u771f\u5b9e\u6388\u6743\u7684\u8bba\u575b\u680f\u76ee\u3002"), nil
	}
	operation, err := s.reads.forumCookie(r)
	if err != nil {
		return Response{}, err
	}
	identity := &auth.NativeAdminOperationIdentity{SiteID: siteID, UserID: actor.UserID, ManagerLevel: legacy.TextFromString(actor.ManagerLevel),
		Password: legacy.TextFromString(actor.Password), ClassAdmins: legacy.TextFromString(strings.Join(realAdmins, "|"))}
	password := legacy.Text{}
	if r.Method == http.MethodPost {
		patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return Response{}, err
		}
		all, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_Filter_All"))
		if err != nil {
			return Response{}, err
		}
		filter := legacy.InputFilter{KLIn: patterns.String(), KLFilterAll: all.String(), HasSite: true,
			SiteList: owner.SiteList, SiteFilter: owner.CharFilter, Manager: global || len(realAdmins) != 0}
		password, err = filter.WAP(page.values.Form.Get("needpassword"))
		if err != nil || password == nil {
			return nativeAdminReadPassword(page, http.StatusBadRequest, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", token, "\u5bc6\u7801\u8f93\u5165\u5904\u7406\u5931\u8d25\u3002", siteID), nil
		}
	}
	admission, err := nativeAdminForumReadCookie(ctx, operation, identity, global, password)
	if err != nil {
		return Response{}, err
	}
	if response, ok := nativeAdminReadAdmission(page, r, admission, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", token, siteID, actor.UserID); !ok {
		return response, nil
	}
	query := r.URL.Query()
	filter.Keyword = query.Get("q")
	if query.Get("status") != "" {
		filter.Status = query.Get("status")
	}
	parse := func(name string, fallback int64) (int64, error) {
		if query.Get(name) == "" {
			return fallback, nil
		}
		return strconv.ParseInt(query.Get(name), 10, 64)
	}
	classID, err := parse("classid", 0)
	if err != nil || classID < 0 {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u680f\u76ee ID \u65e0\u6548\u3002"), nil
	}
	filter.ClassID = classID
	if classID > 0 {
		allowed := false
		for _, class := range visible {
			if class.ID == classID {
				allowed = true
			}
		}
		if !allowed {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u65e0\u6743\u8bbf\u95ee\u8be5\u8bba\u575b\u680f\u76ee\u3002"), nil
		}
	}
	pageNumber, err := parse("page", 1)
	if err != nil || pageNumber < 1 || pageNumber > 2147483647 {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u9875\u7801\u65e0\u6548\u3002"), nil
	}
	pageSize, err := parse("pagesize", 20)
	if err != nil || pageSize < 1 || pageSize > 100 {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u6bcf\u9875\u6570\u91cf\u5e94\u4e3a 1 \u5230 100\u3002"), nil
	}
	filter.Page, filter.PageSize = int(pageNumber), int(pageSize)
	if err := repository.ValidateAdminForumFilter(siteID, filter); err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u641c\u7d22\u6761\u4ef6\u65e0\u6548\u3002"), nil
	}
	if filter.Keyword != "" {
		patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return Response{}, err
		}
		// The native admin filter preserves BasePage's replacements and UTF-16
		// regex behavior; the historical ToHtm proof helper lacks a regex adapter.
		filtered, err := (legacy.InputFilter{KLIn: patterns.String()}).Admin(legacy.TextFromString(filter.Keyword))
		if err != nil {
			return Response{}, err
		}
		value := filtered.String()
		filter.StorageKeyword = &value
	}
	list, err := s.reads.dependencies.Forum.List(ctx, siteID, filter)
	if err != nil {
		return Response{}, err
	}
	if list.Total < 0 || list.PageSize != filter.PageSize || len(list.Posts) > filter.PageSize || int64(len(list.Posts)) > list.Total {
		return Response{}, errNativeAdminReads
	}
	pages := int64(1)
	if list.Total > 0 {
		pages = (list.Total-1)/int64(filter.PageSize) + 1
	}
	if pages > 2147483647 || list.Pages != int(pages) {
		return Response{}, errNativeAdminReads
	}
	wantPage := filter.Page
	if wantPage > list.Pages {
		wantPage = list.Pages
	}
	if list.Page != wantPage {
		return Response{}, errNativeAdminReads
	}
	postIDs := map[int64]bool{}
	for i, post := range list.Posts {
		allowed := false
		for _, class := range visible {
			if class.ID == post.ClassID {
				allowed = true
			}
		}
		if post.ID <= 0 || post.SiteID != siteID || !allowed || postIDs[post.ID] || (i > 0 && list.Posts[i-1].ID <= post.ID) ||
			(!global && !strings.Contains("|"+post.ClassAdmin+"|", "|"+userText+"|")) {
			return Response{}, errNativeAdminReads
		}
		postIDs[post.ID] = true
	}
	afterActor, afterOwner, afterSite, stillLoggedIn, err := s.reads.fresh(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !stillLoggedIn || afterActor == nil || afterOwner == nil || afterSite != siteID || afterActor.UserID != actor.UserID || afterActor.ManagerLevel != actor.ManagerLevel || afterOwner.UserID != owner.UserID || afterOwner.IsCheckSite != owner.IsCheckSite {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u8bba\u575b\u7ba1\u7406\u6743\u9650\u5df2\u53d8\u5316\u3002"), nil
	}
	rendererToken := ""
	rendererMessage := ""
	if actor.ManagerLevel == "04" {
		rendererMessage = "\u539f\u7248\u5ba1\u6838\u64cd\u4f5c\u4ec5\u5141\u8bb8\u7ad9\u957f\uff1b\u5f53\u524d\u53ef\u67e5\u770b\u8bba\u575b\u5185\u5bb9\u3002"
	}
	if owner.IsCheckSite == 1 {
		rendererMessage = "\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbe\u7f6e\u60a8\u7f51\u7ad9\u5185\u5bb9\u9700\u8981\u5ba1\u6838\uff0c\u8bf7\u8054\u7cfb\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\uff01"
	}
	reviewStatus := 0
	if s.command != nil && actor.ManagerLevel == "01" && owner.IsCheckSite != 1 {
		rendererToken, err = nativeAdminReadCSRF(page, nativeAdminScopedForumReviewCSRF)
		if err != nil {
			return Response{}, err
		}
	}
	if s.command != nil {
		message, status, err := nativeAdminScopedForumReviewTakeFlash(page)
		if err != nil {
			return Response{}, err
		}
		if message != "" {
			rendererMessage, reviewStatus = message, status
		}
	}
	body := render.NativeAdminScopedForumRead(render.AdminForumPage{SiteID: strconv.FormatInt(siteID, 10), Filter: filter, List: list, Classes: visible, CanAudit: actor.ManagerLevel == "01" && owner.IsCheckSite != 1 && s.command != nil,
		Token: rendererToken, Message: rendererMessage})
	response := page.htmlResponse(body)
	if reviewStatus != 0 {
		response.Status = reviewStatus
	}
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}
