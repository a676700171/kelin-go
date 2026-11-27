package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// Promote only together with qualified direct providers. These exact existing
// read ABIs deliberately do not expose any write command or Runtime fallback.
type NativeAdminUsersReadProvider interface {
	AdminManagedUsers(context.Context, repository.AdminUserSearch) ([]repository.AdminManagedUser, int, int, error)
	AdminUserIdentities(context.Context, int64) ([]repository.AdminUserIdentity, error)
}

type NativeAdminForumReadProvider interface {
	Classes(context.Context, int64) ([]repository.AdminForumClass, error)
	List(context.Context, int64, repository.AdminForumFilter) (repository.AdminForumList, error)
}

// Only the main-owned registrar can advertise its actually completed route
// batch. This never infers an add capability from actor role or list access.
type NativeAdminUserAddNavigation interface {
	NativeAdminUserAddURL(int64) (string, bool)
}

type NativeAdminReadsDependencies struct {
	Sessions *ASPNETSessionStore
	Accounts nativeAdminOperationAccounts
	Settings *legacy.AppSettings
	Matching auth.WAPCultureSteps
	Now      func() time.Time
	Users    NativeAdminUsersReadProvider
	Forum    NativeAdminForumReadProvider
	UserAdd  NativeAdminUserAddNavigation
}

type NativeAdminReads struct {
	dependencies     NativeAdminReadsDependencies
	userBulkLocks    *NativeAdminUserBulkLockService
	userDeletes      *NativeAdminUserDeleteService
	userAccessExpiry *NativeAdminUserAccessExpiryService
	userModify       *NativeAdminUserModifyService
	forumReview      *NativeAdminForumReviewService
	globalForum      *NativeAdminGlobalForumPageService
}

var errNativeAdminReads = errors.New("native admin qualified read dependency/result is unavailable")

func NewNativeAdminReads(d NativeAdminReadsDependencies) (*NativeAdminReads, error) {
	if d.Sessions == nil || nativeMemberLoginMissing(d.Accounts) || d.Settings == nil || d.Matching.IndexOf == nil || d.Now == nil ||
		nativeMemberLoginMissing(d.Users) || nativeMemberLoginMissing(d.Forum) {
		return nil, errNativeAdminReads
	}
	return &NativeAdminReads{dependencies: d}, nil
}

func (s *NativeAdminReads) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || router == nil {
		return errNativeAdminReads
	}
	if _, err := NewNativeAdminReads(s.dependencies); err != nil {
		return err
	}
	handlers := map[string]func(context.Context, *http.Request) (Response, error){
		"/admin/usermanage.html": s.users, "/admin/forum.html": s.forum,
	}
	if s.globalForum != nil {
		if s.globalForum.reads != s || nativeAdminGlobalForumMissing(s.globalForum.store) || s.globalForum.present == nil {
			return errNativeAdminReads
		}
		handlers["/admin/forum.html"] = s.globalForum.Handle
	}
	for _, route := range router.Routes() {
		if _, exists := handlers[route.Path]; exists {
			return errNativeAdminReads
		}
	}
	// Business POST is available only through an explicitly installed native
	// command service. Otherwise this remains a read/password-authorize route.
	for path, handler := range handlers {
		router.Any(path, nativeAdminResponseHandler(handler))
	}
	return nil
}

func (s *NativeAdminReads) fresh(ctx context.Context, page *adminPageContext) (*auth.UserModel, *auth.UserModel, int64, bool, error) {
	siteID, userID, ok := nativeAdminLoginIdentity(page.session)
	if !ok {
		return nil, nil, 0, false, nil
	}
	account, err := s.dependencies.Accounts.FindAdminByID(ctx, userID)
	if err != nil {
		return nil, nil, 0, false, err
	}
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if account == nil || account.Profile == nil || account.UserID != userID || account.Profile.UserID != userID ||
		account.Profile.ManagerLevel != level || account.LockUser == 1 || account.Profile.LockUser == 1 ||
		(account.Profile.SiteID != siteID && level != "00") {
		nativeAdminClearLoginProof(page.session)
		return nil, nil, 0, false, nil
	}
	owner := account
	if userID != siteID {
		owner, err = s.dependencies.Accounts.FindAdminByID(ctx, siteID)
		if err != nil {
			return nil, nil, 0, false, err
		}
	}
	if owner == nil || owner.Profile == nil || owner.UserID != siteID || owner.Profile.UserID != siteID ||
		owner.Profile.SiteID != siteID || owner.LockUser == 1 || owner.Profile.LockUser == 1 {
		nativeAdminClearLoginProof(page.session)
		return nil, nil, 0, false, nil
	}
	return account.Profile, owner.Profile, siteID, true, nil
}

func nativeAdminReadPending(page *adminPageContext, status int, message string) Response {
	body := render.NativeAdminWelcome("\u540e\u53f0\u53ea\u8bfb\u67e5\u8be2", message)
	response := page.htmlResponse(body)
	response.Status = status
	response.Header.Set("Cache-Control", "no-store")
	return response
}

func nativeAdminReadAction(values legacy.RequestValues) bool {
	for _, key := range []string{"action", "CommandType", "needpassword", "csrf"} {
		if values.Query.Get(key) != nil {
			return true
		}
	}
	return false
}

func nativeAdminReadMethod(r *http.Request) (Response, bool) {
	if response, ok := nativeAdminMethod(r, http.MethodGet, http.MethodPost); !ok {
		return response, false
	}
	if r.Method == http.MethodPost {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "application/x-www-form-urlencoded" {
			return Response{Status: http.StatusUnsupportedMediaType, Header: http.Header{"Cache-Control": {"no-store"}}}, false
		}
	}
	seen := map[string]bool{}
	for _, cookie := range r.Cookies() {
		name := strings.ToLower(cookie.Name)
		if seen[name] {
			return Response{Status: http.StatusBadRequest, Header: http.Header{"Cache-Control": {"no-store"}}}, false
		}
		seen[name] = true
	}
	return Response{}, true
}

func nativeAdminReadCSRF(page *adminPageContext, key string) (string, error) {
	token, _ := page.session.GetString(key)
	if token != "" {
		return token, nil
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	token = hex.EncodeToString(bytes[:])
	if !page.session.SetString(key, token) {
		return "", errNativeAdminReads
	}
	return token, nil
}

func nativeAdminReadPassword(page *adminPageContext, status int, title, path, token, message string, siteID int64) Response {
	response := page.htmlResponse(render.NativeAdminOperationPassword(render.AdminNativeOperationPasswordPage{
		AvailableOnly: true, Title: title, SiteID: strconv.FormatInt(siteID, 10), Action: path, Token: token, Error: message,
	}))
	response.Status = status
	response.Header.Set("Cache-Control", "no-store")
	return response
}

func nativeAdminReadAuthorizeInput(page *adminPageContext, r *http.Request, token string) (int, string) {
	if nativeAdminReadAction(page.values) || (r.Method == http.MethodPost && len(page.values.Query) != 0) {
		return http.StatusBadRequest, "\u5bc6\u7801\u6388\u6743\u4ec5\u63a5\u53d7\u72ec\u7acb\u8868\u5355\uff1b\u4e0d\u6267\u884c\u4e1a\u52a1\u5199\u64cd\u4f5c\u3002"
	}
	if r.Method != http.MethodPost {
		return 0, ""
	}
	if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
		return http.StatusForbidden, "\u8868\u5355\u5df2\u5931\u6548\uff1b\u672a\u786e\u8ba4\u7ba1\u7406\u5bc6\u7801\u3002"
	}
	for _, field := range page.values.Form {
		switch strings.ToLower(field.Name.String()) {
		case "csrf", "action", "needpassword":
		default:
			return http.StatusBadRequest, "\u4e0d\u63a5\u53d7\u4e1a\u52a1\u5199\u64cd\u4f5c\u5b57\u6bb5\u3002"
		}
	}
	if page.values.Form.Get("action").String() != "authorize" || page.values.Form.Get("needpassword") == nil {
		return http.StatusBadRequest, "\u7ba1\u7406\u5bc6\u7801\u8868\u5355\u4e0d\u5b8c\u6574\u6216\u64cd\u4f5c\u65e0\u6548\u3002"
	}
	return 0, ""
}

func nativeAdminUserReadSorting(values legacy.RequestValues, search *repository.AdminUserSearch, fields map[string]string) error {
	if column := values.Query.Get("sort"); column != nil {
		search.Sort, search.Ascending = column.String(), false
	}
	if direction := values.Query.Get("direction"); direction != nil {
		switch strings.ToLower(direction.String()) {
		case "asc":
			search.Ascending = true
		case "desc":
			search.Ascending = false
		default:
			return errNativeAdminReads
		}
	}
	canonical := ""
	for _, column := range []string{"userid", "siteid", "username", "nickname", "managerlvl", "SessionTimeout", "LockUser", "sex", "RMB", "money", "myBankMoney", "expr", "mobile", "LastLoginTime", "RegTime", "endTime", "LoginTimes"} {
		if strings.EqualFold(search.Sort, column) {
			canonical = column
			break
		}
	}
	if canonical == "" {
		return errNativeAdminReads
	}
	search.Sort, fields["sort"] = canonical, canonical
	fields["direction"] = "desc"
	if search.Ascending {
		fields["direction"] = "asc"
	}
	return nil
}

// A successful POST only issues the real gate Cookie and redirects. Private
// user/post queries remain on a subsequent GET, with no business mutation ABI.
func nativeAdminReadAdmission(page *adminPageContext, r *http.Request, result auth.NativeAdminOperationResult, title, path, token string, siteID, userID int64) (Response, bool) {
	switch result.Outcome {
	case auth.NativeAdminOperationLoginRequired:
		return page.redirect("/admin/login.html"), false
	case auth.NativeAdminOperationPasswordRequired, auth.NativeAdminOperationPasswordRejected:
		status, message := http.StatusOK, ""
		if result.Outcome == auth.NativeAdminOperationPasswordRejected {
			status, message = http.StatusForbidden, "\u7ba1\u7406\u5bc6\u7801\u9519\u8bef\uff1b\u672a\u8bfb\u53d6\u79c1\u6709\u5217\u8868\u3002"
		}
		return nativeAdminReadPassword(page, status, title, path, token, message, siteID), false
	case auth.NativeAdminOperationGranted:
		if result.SiteID != siteID || result.UserID != userID {
			return nativeAdminReadPending(page, http.StatusForbidden, "\u7ba1\u7406\u6388\u6743\u8eab\u4efd\u4e0d\u4e00\u81f4\u3002"), false
		}
		if r.Method == http.MethodPost {
			response := page.redirect(path)
			response.Status = http.StatusSeeOther
			response.Header.Set("Cache-Control", "no-store")
			for _, cookie := range result.SetCookies {
				response.Header.Add("Set-Cookie", cookie)
			}
			return response, false
		}
		if len(result.SetCookies) != 0 {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "GET \u4e0d\u5e94\u7eed\u671f\u7ba1\u7406 Cookie\u3002"), false
		}
		return Response{}, true
	case auth.NativeAdminOperationForbidden:
		return nativeAdminReadPending(page, http.StatusForbidden, "\u6ca1\u6709\u5f53\u524d\u7f51\u7ad9\u7684\u7ba1\u7406\u6743\u9650\u3002"), false
	default:
		return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u7ba1\u7406\u6388\u6743\u7ed3\u679c\u672a\u786e\u8ba4\u3002"), false
	}
}

func (s *NativeAdminReads) users(ctx context.Context, r *http.Request) (Response, error) {
	if response, ok := nativeAdminReadMethod(r); !ok {
		return response, nil
	}
	if nativeMemberLoginMissing(s.dependencies.Users) {
		return Response{}, errNativeAdminReads
	}
	page, err := openNativeAdminUserReadPage(s.dependencies.Sessions, r)
	if err != nil {
		if errors.Is(err, errNativeAdminUserRequestMalformed) {
			return nativeAdminUserMalformedResponse(), nil
		}
		return Response{}, err
	}
	defer page.session.LockRequest()()
	actor, _, siteID, ok, err := s.fresh(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !ok {
		return page.redirect("/admin/login.html"), nil
	}
	if actor.ManagerLevel != "00" && actor.ManagerLevel != "01" {
		return nativeAdminReadPending(page, http.StatusForbidden, "\u7528\u6237\u7ba1\u7406\u4ec5\u5141\u8bb8\u8d85\u7ea7\u7ba1\u7406\u5458\u6216\u7ad9\u957f\u3002"), nil
	}
	if err := nativeAdminUserReadBindTokens(page); err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && len(page.values.Form.Get("CommandType")) != 0 {
		if page.values.Form.Get("CommandType").String() == auth.NativeAdminUserDeleteCommand {
			if s.userDeletes == nil {
				return nativeAdminReadPending(page, http.StatusServiceUnavailable, "Ordinary user deletion is unavailable; no write executed."), nil
			}
			return s.userDeletes.handle(ctx, r, page)
		}
		if s.userBulkLocks == nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u6279\u91cf\u7528\u6237\u5199\u64cd\u4f5c\u672a\u63a5\u5165\uff1b\u672a\u6267\u884c\u5199\u5165\u3002"), nil
		}
		return s.userBulkLocks.handle(ctx, r, page)
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminUserRead:CSRF")
	if err != nil {
		return Response{}, err
	}
	authorizing := r.Method == http.MethodPost && page.values.Form.Get("action") != nil
	if authorizing {
		if status, message := nativeAdminReadAuthorizeInput(page, r, token); status != 0 {
			return nativeAdminReadPassword(page, status, "\u7528\u6237\u7ba1\u7406", "/admin/usermanage.html", token, message, siteID), nil
		}
	} else {
		values, err := nativeAdminUserReadValues(page.values, r.Method)
		if err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "Invalid user query."), nil
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(token), []byte(values.Form.Get("csrf").String())) != 1 {
			return nativeAdminReadPending(page, http.StatusForbidden, "User query form expired."), nil
		}
		if err := nativeAdminUserReadGoValues(values); err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "Invalid user Go controls."), nil
		}
		page.values = values
	}
	services, err := newDirectNativeAdminOperationFactory(s.dependencies.Accounts, s.dependencies.Settings, s.dependencies.Matching, s.dependencies.Now)(ctx, siteID, actor.UserID, r)
	if err != nil {
		return Response{}, err
	}
	if services.Identity == nil || services.Identity.SiteID != siteID || services.Identity.UserID != actor.UserID || services.Identity.ManagerLevel.String() != actor.ManagerLevel {
		nativeAdminClearLoginProof(page.session)
		return page.redirect("/admin/login.html"), nil
	}
	password := legacy.Text{}
	if authorizing {
		password, err = services.Normalize(page.values.Form.Get("needpassword"))
		if err != nil || password == nil {
			return nativeAdminReadPassword(page, http.StatusBadRequest, "\u7528\u6237\u7ba1\u7406", "/admin/usermanage.html", token, "\u5bc6\u7801\u8f93\u5165\u5904\u7406\u5931\u8d25\u3002", siteID), nil
		}
	}
	admission, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(r), password)
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && !authorizing && admission.Outcome == auth.NativeAdminOperationGranted {
		if admission.SiteID != siteID || admission.UserID != actor.UserID || len(admission.SetCookies) != 0 {
			return nativeAdminReadPending(page, http.StatusForbidden, "User read authorization changed."), nil
		}
	} else if response, ok := nativeAdminReadAdmission(page, r, admission, "\u7528\u6237\u7ba1\u7406", "/admin/usermanage.html", token, siteID, actor.UserID); !ok {
		return response, nil
	}
	patterns, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		return Response{}, err
	}
	search, fields, err := adminUserSearchInput(page, siteID, actor.ManagerLevel, legacy.InputFilter{KLIn: patterns.String()})
	if err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u67e5\u8be2\u6761\u4ef6\u65e0\u6548\uff1b\u672a\u8bfb\u53d6\u7528\u6237\u3002"), nil
	}
	if err := nativeAdminUserReadSorting(page.values, &search, fields); err != nil {
		return nativeAdminReadPending(page, http.StatusBadRequest, "\u6392\u5e8f\u5217\u6216\u65b9\u5411\u65e0\u6548\uff1b\u672a\u8bfb\u53d6\u7528\u6237\u3002"), nil
	}
	if s.userAccessExpiry == nil || s.userAccessExpiry.reads != s || s.userAccessExpiry.command == nil {
		return Response{}, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	users, total, currentPage, err := s.dependencies.Users.AdminManagedUsers(ctx, search)
	if err != nil {
		return Response{}, err
	}
	if total < 0 || currentPage < 1 || search.PageSize < 1 || len(users) > search.PageSize {
		return Response{}, errNativeAdminReads
	}
	last := 1
	if total > 0 {
		last = (total-1)/search.PageSize + 1
	}
	wantPage := search.Page
	if wantPage > last {
		wantPage = last
	}
	if currentPage != wantPage || len(users) > total {
		return Response{}, errNativeAdminReads
	}
	seen := map[int64]bool{}
	scopedRole := search.Role == "01" || search.Role == "02" || search.Role == "03" || search.Role == "04" || search.Role == "classadmin"
	for _, user := range users {
		if user.UserID <= 0 || user.SiteID <= 0 || seen[user.UserID] || ((!search.Super || scopedRole) && user.SiteID != siteID) ||
			user.Values["userid"] != strconv.FormatInt(user.UserID, 10) || user.Values["siteid"] != strconv.FormatInt(user.SiteID, 10) {
			return Response{}, errNativeAdminReads
		}
		seen[user.UserID] = true
	}
	identities, err := s.dependencies.Users.AdminUserIdentities(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	if !page.session.SetString("Cache:PageSize", strconv.Itoa(search.PageSize)) || !page.session.SetString("AdminUserManagement:Sort", search.Sort) {
		return Response{}, errNativeAdminReads
	}
	ascending := "0"
	if search.Ascending {
		ascending = "1"
	}
	if !page.session.SetString("AdminUserManagement:Ascending", ascending) {
		return Response{}, errNativeAdminReads
	}
	expiry, err := s.userAccessExpiry.project(ctx, r, page, users, siteID, actor.UserID, actor.ManagerLevel)
	if err != nil {
		return Response{}, &NativeAdminUserAccessExpiryError{Result: expiry, Cause: err}
	}
	view := render.AdminUserManagePage{Users: users, Identities: identities, Fields: fields, Total: total, Page: currentPage, PageSize: search.PageSize}
	bulkStatus := 0
	if s.userBulkLocks != nil {
		view.Token, err = nativeAdminReadCSRF(page, nativeAdminUserBulkLockCSRF)
		if err != nil {
			return Response{}, err
		}
		view.Message, bulkStatus, err = nativeAdminUserBulkLockTakeFlash(page)
		if err != nil {
			return Response{}, err
		}
	}
	deleteToken := ""
	if s.userDeletes != nil {
		if s.userDeletes.reads != s || s.userDeletes.command == nil {
			return Response{}, auth.ErrNativeAdminUserDeleteDependency
		}
		if actor.ManagerLevel == "00" {
			deleteToken, err = nativeAdminReadCSRF(page, nativeAdminUserDeleteCSRF)
			if err != nil {
				return Response{}, err
			}
		}
		message, status, err := nativeAdminUserDeleteTakeFlash(page)
		if err != nil {
			return Response{}, err
		}
		if message != "" {
			view.Message, bulkStatus = message, status
		}
	}
	if s.userModify != nil && view.Message == "" {
		message, err := nativeAdminUserModifyTakeFlash(page)
		if err != nil {
			return Response{}, err
		}
		view.Message = message
	}
	var navigation map[string]render.NativeAdminUserReadNavigation
	if s.userModify != nil {
		if target, ready := s.userModify.NativeAdminUserModifyNavigation(siteID); ready {
			navigation = map[string]render.NativeAdminUserReadNavigation{"Button1": target}
		}
	}
	if !nativeMemberLoginMissing(s.dependencies.UserAdd) {
		if target, ready := s.dependencies.UserAdd.NativeAdminUserAddURL(siteID); ready {
			if navigation == nil {
				navigation = make(map[string]render.NativeAdminUserReadNavigation)
			}
			navigation["Button9"] = render.NativeAdminUserReadNavigation{URL: target}
		}
	}
	body := render.NativeAdminUserReadWithScope(view,
		render.NativeAdminUserReadScope{ActorRole: actor.ManagerLevel, SiteID: siteID, AccessExpiry: expiry.Texts, Navigation: navigation, UserDeleteToken: deleteToken})
	response := page.htmlResponse(body)
	if bulkStatus != 0 {
		response.Status = bulkStatus
	}
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}

func (s *NativeAdminReads) forum(ctx context.Context, r *http.Request) (Response, error) {
	if response, ok := nativeAdminReadMethod(r); !ok {
		return response, nil
	}
	if nativeMemberLoginMissing(s.dependencies.Forum) {
		return Response{}, errNativeAdminReads
	}
	page, err := openNativeAdminPage(s.dependencies.Sessions, r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	actor, owner, siteID, ok, err := s.fresh(ctx, page)
	if err != nil {
		return Response{}, err
	}
	if !ok {
		return page.redirect("/admin/login.html"), nil
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminForumRead:CSRF")
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && page.values.Form.Get("CommandType") != nil {
		if _, err := nativeAdminForumReviewInput(page.values); err != nil {
			return nativeAdminReadPending(page, http.StatusBadRequest, "\u5ba1\u6838\u8868\u5355\u65e0\u6548\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		if s.forumReview == nil {
			return nativeAdminReadPending(page, http.StatusServiceUnavailable, "\u5ba1\u6838\u5199\u5165\u4f9d\u8d56\u672a\u63a5\u5165\uff1b\u672a\u5199\u5165\u3002"), nil
		}
		return s.forumReview.handle(ctx, r, page)
	}
	if status, message := nativeAdminReadAuthorizeInput(page, r, token); status != 0 {
		return nativeAdminReadPassword(page, status, "\u8bba\u575b\u7ba1\u7406", "/admin/forum.html", token, message, siteID), nil
	}
	classes, err := s.dependencies.Forum.Classes(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	userText := strconv.FormatInt(actor.UserID, 10) // Native admin login writes canonical IDs, not a member SID text.
	global := actor.ManagerLevel == "00" || actor.ManagerLevel == "01" || actor.ManagerLevel == "04"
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
	operation, err := s.forumCookie(r)
	if err != nil {
		return Response{}, err
	}
	identity := &auth.NativeAdminOperationIdentity{SiteID: siteID, UserID: actor.UserID, ManagerLevel: legacy.TextFromString(actor.ManagerLevel),
		Password: legacy.TextFromString(actor.Password), ClassAdmins: legacy.TextFromString(strings.Join(realAdmins, "|"))}
	password := legacy.Text{}
	if r.Method == http.MethodPost {
		patterns, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return Response{}, err
		}
		all, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_Filter_All"))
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
		patterns, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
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
	list, err := s.dependencies.Forum.List(ctx, siteID, filter)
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
	rendererToken := ""
	rendererMessage := "\u7f16\u8f91\u3001\u7f6e\u9876\u3001\u7cbe\u534e\u3001\u5ba1\u6838\u3001\u9501\u5e16\u548c\u5220\u5e16\u5747\u5f85\u63a5\u5165\uff1b\u5f53\u524d\u4ec5\u63d0\u4f9b\u771f\u5b9e\u67e5\u8be2\u3002"
	reviewStatus := 0
	if s.forumReview != nil && actor.ManagerLevel == "00" {
		rendererToken, err = nativeAdminReadCSRF(page, nativeAdminForumReviewCSRF)
		if err != nil {
			return Response{}, err
		}
		message, status, err := nativeAdminForumReviewTakeFlash(page)
		if err != nil {
			return Response{}, err
		}
		if message != "" {
			rendererMessage, reviewStatus = message, status
		}
	}
	body := render.NativeAdminForumRead(render.AdminForumPage{SiteID: strconv.FormatInt(siteID, 10), Filter: filter, List: list, Classes: visible, CanAudit: actor.ManagerLevel == "00" && s.forumReview != nil,
		Token: rendererToken, Message: rendererMessage})
	response := page.htmlResponse(body)
	if reviewStatus != 0 {
		response.Status = reviewStatus
	}
	response.Header.Set("Cache-Control", "no-store")
	return response, nil
}

func (s *NativeAdminReads) forumCookie(r *http.Request) (nativeAdminCookieOperation, error) {
	code, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_CHECKCODE"))
	if err != nil {
		return nativeAdminCookieOperation{}, err
	}
	disabled, err := s.dependencies.Settings.GetAppString(legacy.TextFromString("KL_WAPAdmin_NeedPassWord"))
	if err != nil {
		return nativeAdminCookieOperation{}, err
	}
	return nativeAdminCookieOperation{Request: r, IndexOf: s.dependencies.Matching.IndexOf,
		Gate: auth.NativeMemberPasswordGate{CheckCode: code, PasswordPromptDisabled: disabled,
			Now: func() (time.Time, error) { return s.dependencies.Now().In(legacy.Shanghai()), nil }}}, nil
}

func nativeAdminForumReadCookie(ctx context.Context, operation nativeAdminCookieOperation, identity *auth.NativeAdminOperationIdentity, global bool, submitted legacy.Text) (auth.NativeAdminOperationResult, error) {
	if identity == nil || identity.SiteID <= 0 || identity.UserID <= 0 {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationLoginRequired}, nil
	}
	if identity.LockUser == 1 || identity.ScopeDenied {
		return auth.NativeAdminOperationResult{Outcome: auth.NativeAdminOperationForbidden}, nil
	}
	if !global || identity.ManagerLevel.String() != "04" {
		return operation.Authorize(ctx, identity, "", submitted)
	}
	// Default-settings role admission is narrower than this proven global04
	// operation. Reuse its actual pure Cookie gate without inventing role01 or
	// fabricating ClassAdmins. The same gate retains its original clock sampling
	// and password/Cookie fallback; only its proven forum role admission differs.
	if operation.Request == nil || operation.IndexOf == nil {
		return auth.NativeAdminOperationResult{}, auth.ErrNativeAdminOperationDependencies
	}
	input := auth.NativeMemberPasswordGateInput{Identity: &auth.NativeMemberPasswordIdentity{
		UserID: identity.UserID, UserIDText: legacy.TextFromString(strconv.FormatInt(identity.UserID, 10)), Password: identity.Password, ManagerLevel: identity.ManagerLevel}, Submitted: submitted}
	if cookie, err := operation.Request.Cookie("GET" + strconv.FormatInt(identity.UserID, 10)); err == nil {
		input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	}
	decision, err := operation.Gate.Evaluate(input)
	if err != nil {
		return auth.NativeAdminOperationResult{}, err
	}
	result := auth.NativeAdminOperationResult{}
	switch decision.Outcome {
	case auth.NativeMemberPasswordLoginRequired:
		result.Outcome = auth.NativeAdminOperationLoginRequired
	case auth.NativeMemberPasswordRequired:
		result.Outcome = auth.NativeAdminOperationPasswordRequired
	case auth.NativeMemberPasswordRejected:
		result.Outcome = auth.NativeAdminOperationPasswordRejected
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		result.Outcome, result.SiteID, result.UserID = auth.NativeAdminOperationGranted, identity.SiteID, identity.UserID
	default:
		return auth.NativeAdminOperationResult{}, auth.ErrNativeAdminOperationUnconfirmed
	}
	if write := decision.CookieWrite; write != nil {
		cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err := nativeMemberLoginCookies([]string{cookie}); err != nil {
			return auth.NativeAdminOperationResult{}, err
		}
		result.SetCookies = []string{cookie}
	}
	return result, nil
}
