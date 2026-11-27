package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type NativeAdminSiteInfoStore interface {
	Read(context.Context, int64) (repository.NativeAdminSiteInfo, error)
	Save(context.Context, int64, string, auth.NativeAdminSiteInfoInput) (repository.NativeAdminSiteInfoSaveResult, error)
}

func nativeSiteInfoControllerValid(site repository.NativeAdminSiteInfo, siteID int64) bool {
	if site.SiteID != siteID || site.OwnerID != siteID || !nativeDefaultsControllerRevision(site.Revision) {
		return false
	}
	for _, value := range site.Fields {
		if !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') {
			return false
		}
	}
	for _, option := range site.Types {
		if !utf8.ValidString(option.Name) {
			return false
		}
	}
	return true
}

func nativeSiteInfoControllerFormSafe(fields [12]string) bool {
	for i, value := range fields {
		value = html.UnescapeString(value)
		if !utf8.ValidString(value) || strings.ContainsRune(value, '\x00') ||
			(i != 9 && strings.ContainsAny(value, "\r\n")) {
			return false
		}
	}
	return true
}

func (s *NativeAdminSite) siteInfo(ctx context.Context, r *http.Request) (Response, error) {
	return serveNativeAdminSiteInfoPageWithCharReplace(ctx, r, s.dependencies.SiteInfo, s.factory, s.open, s.nativeCharReplaceBound())
}

// The native page uses only a completed Session proof and the current direct
// operation factory. It never constructs the original Page/Flow/BLL lifecycle.
func serveNativeAdminSiteInfoPage(ctx context.Context, r *http.Request, store NativeAdminSiteInfoStore,
	factory nativeAdminOperationFactory, openPage func(*http.Request) (*adminPageContext, error)) (Response, error) {
	return serveNativeAdminSiteInfoPageWithCharReplace(ctx,r,store,factory,openPage,false)
}

func serveNativeAdminSiteInfoPageWithCharReplace(ctx context.Context,r *http.Request,store NativeAdminSiteInfoStore,
	factory nativeAdminOperationFactory,openPage func(*http.Request)(*adminPageContext,error),charReplaceBound bool)(Response,error){
	if response, ok := nativeAdminReadMethod(r); !ok {
		return response, nil
	}
	if openPage == nil {
		return Response{}, auth.ErrNativeAdminOperationDependencies
	}
	page, err := openPage(r)
	if err != nil {
		return Response{Status: http.StatusBadRequest}, nil
	}
	defer page.session.LockRequest()()
	siteID, userID, proof := nativeAdminLoginIdentity(page.session)
	if !proof {
		return page.redirect("/admin/login.html"), nil
	}
	view := render.AdminNativeSiteInfoPage{SiteID: strconv.FormatInt(siteID, 10), BackURL: "/admin/sitebasetree.html"}
	view.CharReplaceBound=charReplaceBound
	var cookies []string
	respond := func(status int) Response {
		response := page.htmlResponse(render.NativeAdminSiteInfo(view))
		response.Status = status
		response.Header.Set("Cache-Control", "no-store")
		for _, cookie := range cookies {
			response.Header.Add("Set-Cookie", cookie)
		}
		return response
	}
	if nativeAdminReadAction(page.values) {
		view.Error = "操作字段只能通过本页表单提交；未保存。"
		return respond(http.StatusBadRequest), nil
	}
	token, err := nativeAdminReadCSRF(page, "NativeAdminSiteInfo:CSRF")
	if err != nil {
		return Response{}, err
	}
	view.Token = token
	action := ""
	if r.Method == http.MethodPost {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效；未确认管理密码或保存资料。"
			return respond(http.StatusForbidden), nil
		}
		action = page.values.Form.Get("action").String()
		if action != "authorize" && action != "gomod" {
			view.Error = "无法识别的操作；未保存。"
			return respond(http.StatusBadRequest), nil
		}
		if action == "authorize" && page.values.Form.Get("needpassword") == nil {
			view.Error = "管理密码表单不完整；未保存。"
			return respond(http.StatusBadRequest), nil
		}
		if action == "gomod" {
			if !nativeDefaultsControllerRevision(page.values.Form.Get("revision").String()) {
				view.Error = "资料版本缺失或无效；请重新读取，未保存。"
				return respond(http.StatusBadRequest), nil
			}
			for _, name := range auth.NativeAdminSiteInfoFieldNames() {
				if page.values.Form.Get(name) == nil {
					view.Error = "提交字段不完整；请重新读取，未保存。"
					return respond(http.StatusBadRequest), nil
				}
			}
		}
	}
	if nativeMemberLoginMissing(store) || factory == nil {
		view.Error = "原生资料存储或管理授权服务不可用；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	services, err := factory(ctx, siteID, userID, r)
	if err != nil || services.SiteInfoRequestValue == nil || nativeMemberLoginMissing(services.Authorization) {
		view.Error = "资料管理授权依赖不可用；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	if services.Identity == nil {
		return page.redirect("/admin/login.html"), nil
	}
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if services.Identity.SiteID != siteID || services.Identity.UserID != userID ||
		services.Identity.ManagerLevel.String() != level {
		nativeAdminClearLoginProof(page.session)
		return page.redirect("/admin/login.html"), nil
	}
	password := legacy.Text{}
	if action == "authorize" {
		password, err = services.SiteInfoRequestValue(page.values, "needpassword")
		if err != nil || password == nil {
			view.Error = "管理密码输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	authorized, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(r), password)
	if err != nil {
		view.Error = "管理授权结果未确认；不要自动重试，未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	cookies = slices.Clone(authorized.SetCookies)
	switch authorized.Outcome {
	case auth.NativeAdminOperationLoginRequired:
		return page.redirect("/admin/login.html"), nil
	case auth.NativeAdminOperationForbidden:
		view.Error = "您没有当前网站的管理权限；未保存。"
		return respond(http.StatusForbidden), nil
	case auth.NativeAdminOperationPasswordRequired, auth.NativeAdminOperationPasswordRejected:
		passwordView := render.AdminNativeOperationPasswordPage{
			AvailableOnly: true, Title: "网站基本设置", SiteID: view.SiteID, Action: "/admin/siteinfo.html", Token: token,
		}
		if authorized.Outcome == auth.NativeAdminOperationPasswordRejected {
			passwordView.Error = "管理密码错误；未保存资料。"
		}
		response := page.htmlResponse(render.NativeAdminOperationPassword(passwordView))
		response.Header.Set("Cache-Control", "no-store")
		for _, cookie := range cookies {
			response.Header.Add("Set-Cookie", cookie)
		}
		if authorized.Outcome == auth.NativeAdminOperationPasswordRejected {
			response.Status = http.StatusForbidden
		}
		return response, nil
	case auth.NativeAdminOperationGranted:
		if authorized.SiteID != siteID || authorized.UserID != userID {
			view.Error = "管理授权身份不一致；未保存。"
			return respond(http.StatusForbidden), nil
		}
	default:
		view.Error = "管理授权结果无法确认；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	if action == "gomod" {
		filteredAction, actionErr := services.SiteInfoRequestValue(page.values, "action")
		if actionErr != nil || filteredAction == nil {
			view.Error = "原操作输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
		if filteredAction.String() != "gomod" {
			view.Error = "操作已被原输入过滤规则处理；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	current, err := store.Read(ctx, siteID)
	if err != nil || !nativeSiteInfoControllerValid(current, siteID) {
		view.Error = "资料读取失败或 owner 不一致；未展示可保存资料。"
		return respond(http.StatusServiceUnavailable), nil
	}
	view.Loaded, view.Site = true, current
	if !nativeSiteInfoControllerFormSafe(current.Fields) {
		view.ReadOnly, view.Error = true, "现有字段不能由原控件无损回送；未保存。"
		return respond(http.StatusConflict), nil
	}
	if action != "gomod" {
		return respond(http.StatusOK), nil
	}
	if current.Revision != page.values.Form.Get("revision").String() {
		view.Error = "网站资料已变化；请重新读取，未保存。"
		return respond(http.StatusConflict), nil
	}
	var input auth.NativeAdminSiteInfoInput
	for i, name := range auth.NativeAdminSiteInfoFieldNames() {
		input.Fields[i], err = services.SiteInfoRequestValue(page.values, name)
		if err != nil || input.Fields[i] == nil {
			view.Error = "资料输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	expected, err := repository.NativeAdminSiteInfoExpectedFields(siteID, input)
	if errors.Is(err, auth.ErrNativeAdminSiteInfoRequired) {
		view.Required, view.Loaded = true, false
		return respond(http.StatusBadRequest), nil
	}
	if err != nil || !nativeSiteInfoControllerFormSafe(expected) {
		view.Error = "资料数字范围、Unicode或字段无效；未保存。"
		return respond(http.StatusBadRequest), nil
	}
	saved, saveErr := store.Save(ctx, siteID, current.Revision, input)
	if saved.State == repository.NativeAdminSiteInfoUnconfirmed || errors.Is(saveErr, repository.ErrNativeAdminSiteInfoUnconfirmed) ||
		(saved.WriteAttempted && saved.State != repository.NativeAdminSiteInfoSaved && saved.State != repository.NativeAdminSiteInfoConflict) {
		view.Loaded = false
		view.Error = "写入结果未确认，数据库可能已有修改；不要重复提交，请重新读取核对。"
		return respond(http.StatusInternalServerError), nil
	}
	if saveErr != nil || (saved.State != repository.NativeAdminSiteInfoSaved && saved.State != repository.NativeAdminSiteInfoUnchanged) {
		view.Error = "资料未保存；依赖或资料版本发生变化，请重新读取。"
		status := http.StatusServiceUnavailable
		if errors.Is(saveErr, repository.ErrNativeAdminSiteInfoInvalid) || errors.Is(saveErr, auth.ErrNativeAdminSiteInfoInput) {
			status = http.StatusBadRequest
		}
		if saved.State == repository.NativeAdminSiteInfoConflict || errors.Is(saveErr, repository.ErrNativeAdminSiteInfoConflict) {
			status = http.StatusConflict
		}
		return respond(status), nil
	}
	consistent := saved.State == repository.NativeAdminSiteInfoSaved && saved.WriteAttempted && saved.Site.Revision != current.Revision
	if saved.State == repository.NativeAdminSiteInfoUnchanged {
		consistent = !saved.WriteAttempted && saved.Site.Revision == current.Revision
	}
	if !consistent || !nativeSiteInfoControllerValid(saved.Site, siteID) || saved.Site.Fields != expected ||
		saved.Site.VIP != current.VIP || saved.Site.Audit != current.Audit || saved.Site.Space != current.Space ||
		saved.Site.UsedSpace != current.UsedSpace || saved.Site.EndTimeRaw != current.EndTimeRaw || !slices.Equal(saved.Site.Types, current.Types) {
		view.Loaded = false
		view.Error = "写操作回读与目标不一致；结果未确认，请重新读取。"
		return respond(http.StatusInternalServerError), nil
	}
	view.Site, view.Saved, view.Loaded = saved.Site, true, false
	return respond(http.StatusOK), nil
}
