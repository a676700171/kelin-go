package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type nativeAdminRegistrationPolicyBackend interface {
	Read(context.Context, int64) (repository.NativeAdminRegistrationPolicy, error)
	Save(context.Context, int64, repository.NativeAdminRegistrationPolicyInput) (repository.NativeAdminRegistrationPolicySaveResult, error)
}

type nativeAdminRegistrationPolicyServices struct {
	Backend       nativeAdminRegistrationPolicyBackend
	Identity      *auth.NativeAdminOperationIdentity
	Authorization nativeAdminOperationAuthorizer
	Normalize     func(legacy.Text) (legacy.Text, error)
	RequestValue  func(legacy.RequestValues, string) (legacy.Text, error)
}

type nativeAdminRegistrationPolicyFactory func(context.Context, int64, int64, *http.Request) (nativeAdminRegistrationPolicyServices, error)

func (f LegacyFlow) ServeNativeAdminRegistrationPolicy(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveNativeAdminRegistrationPolicy(ctx, r, func(ctx context.Context, siteID, userID int64, request *http.Request) (nativeAdminRegistrationPolicyServices, error) {
		services, err := f.nativeAdminOperationServices(ctx, siteID, userID, request)
		if err != nil {
			return nativeAdminRegistrationPolicyServices{}, err
		}
		return nativeAdminRegistrationPolicyServices{
			Backend:  repository.NativeAdminRegistrationPolicyRepository{Runtime: f.WAPBLL, Instance: services.Instance},
			Identity: services.Identity, Authorization: services.Authorization, Normalize: services.Normalize,
		}, nil
	})
}

func (f LegacyFlow) serveNativeAdminRegistrationPolicy(ctx context.Context, r *http.Request, factory nativeAdminRegistrationPolicyFactory) (Response, error) {
	return serveNativeAdminRegistrationPolicyPage(ctx, r, factory, func(r *http.Request) (*adminPageContext, error) {
		return f.openAdminPageCharset(r, "utf-8")
	}, false)
}

func serveNativeAdminRegistrationPolicyPage(ctx context.Context, r *http.Request, factory nativeAdminRegistrationPolicyFactory,
	openPage func(*http.Request) (*adminPageContext, error), native bool) (Response, error) {
	if r == nil || openPage == nil {
		return Response{}, auth.ErrNativeAdminOperationDependencies
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return Response{Status: http.StatusMethodNotAllowed, Header: http.Header{"Allow": {"GET, POST"}}}, nil
	}
	input, unsupported := r, false
	if r.Method == http.MethodPost {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		unsupported = err != nil || kind != "application/x-www-form-urlencoded"
		if unsupported {
			copy := *r
			copy.Body = io.NopCloser(strings.NewReader(""))
			input = &copy
		}
	}
	page, err := openPage(input)
	if err != nil {
		if native {
			return Response{Status: http.StatusBadRequest}, nil
		}
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if level == "" || siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	if native {
		proofSite, proofUser, completed := nativeAdminLoginIdentity(page.session)
		if !completed || proofSite != siteID || proofUser != userID {
			return page.redirect("/admin/login.html"), nil
		}
		if level != "00" && level != "01" {
			return Response{Status: http.StatusForbidden}, nil
		}
	}
	view := render.AdminNativeRegistrationPolicyPage{SiteID: strconv.FormatInt(siteID, 10)}
	var authorizationCookies []string
	respond := func(status int) Response {
		response := page.htmlResponse(render.NativeAdminRegistrationPolicy(view))
		response.Status = status
		response.Header.Set("Cache-Control", "no-store")
		for _, cookie := range authorizationCookies {
			response.Header.Add("Set-Cookie", cookie)
		}
		return response
	}
	if unsupported {
		view.Error = "仅接受 URL 编码表单；未保存注册设置。"
		return respond(http.StatusUnsupportedMediaType), nil
	}
	if native {
		if len(page.values.Query) != 0 {
			view.Error = "操作仅接受当前页面表单；未保存。"
			return respond(http.StatusBadRequest), nil
		}
		proof, _ := page.session.GetString(nativeAdminLoginProofKey)
		issued, _ := page.session.GetString("NativeAdminRegistrationPolicy:TokenProof")
		if proof != issued {
			if !page.session.SetString("NativeAdminRegistrationPolicy:CSRF", "") || !page.session.SetString("NativeAdminRegistrationPolicy:TokenProof", proof) {
				return Response{}, auth.ErrNativeAdminOperationDependencies
			}
		}
	}
	token, _ := page.session.GetString("NativeAdminRegistrationPolicy:CSRF")
	if token == "" {
		var data [32]byte
		if _, err := rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("NativeAdminRegistrationPolicy:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	post := r.Method == http.MethodPost
	action := ""
	if post {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效；未确认管理密码或保存注册设置。"
			return respond(http.StatusForbidden), nil
		}
		action = page.values.Form.Get("action").String()
		if action != "authorize" && action != "edit" {
			view.Error = "无法识别的操作；未保存注册设置。"
			return respond(http.StatusBadRequest), nil
		}
		names := []string{"needpassword"}
		if action == "edit" {
			names = []string{"isclose", "remark", "revision"}
		}
		for _, name := range names {
			if page.values.Form.Get(name) == nil {
				view.Error = "提交字段不完整；请重新读取，未保存注册设置。"
				return respond(http.StatusBadRequest), nil
			}
		}
		if native {
			if action == "edit" && !nativeDefaultsControllerRevision(page.values.Form.Get("revision").String()) {
				view.Error = "配置版本无效；未保存。"
				return respond(http.StatusBadRequest), nil
			}
			for _, field := range page.values.Form {
				name := strings.ToLower(field.Name.String())
				allowed := name == "csrf" || name == "action" || name == "submit"
				for _, permitted := range names {
					allowed = allowed || name == permitted
				}
				if !allowed {
					view.Error = "提交字段无效；未保存。"
					return respond(http.StatusBadRequest), nil
				}
			}
		}
	}
	if factory == nil {
		view.Pending = "原生注册设置服务尚未接入；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	services, err := factory(ctx, siteID, userID, r)
	if err != nil || nativeMemberLoginMissing(services.Backend) || services.Normalize == nil || native && services.RequestValue == nil || nativeMemberLoginMissing(services.Authorization) {
		view.Pending = "注册设置存储或管理授权依赖不可用；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	identity := services.Identity
	if identity == nil {
		return page.redirect("/admin/login.html"), nil
	}
	if identity.SiteID != siteID || identity.UserID != userID {
		view.Error = "管理身份与当前网站不一致；未保存。"
		return respond(http.StatusForbidden), nil
	}
	if native && identity.ManagerLevel.String() != level {
		nativeAdminClearLoginProof(page.session)
		return page.redirect("/admin/login.html"), nil
	}
	requestValue := func(name string) (legacy.Text, error) {
		if native {
			return services.RequestValue(page.values, name)
		}
		return services.Normalize(page.values.Form.Get(name))
	}
	password := legacy.Text{}
	if post && page.values.Form.Get("needpassword") != nil {
		password, err = requestValue("needpassword")
		if err != nil || password == nil {
			view.Error = "管理密码输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	authorized, err := services.Authorization.Authorize(ctx, identity, legacyIP(r), password)
	if err != nil {
		view.Pending = "管理授权持久化或回读失败；请核对，不自动重试，未保存注册设置。"
		return respond(http.StatusServiceUnavailable), nil
	}
	authorizationCookies = slices.Clone(authorized.SetCookies)
	switch authorized.Outcome {
	case auth.NativeAdminOperationLoginRequired:
		return page.redirect("/admin/login.html"), nil
	case auth.NativeAdminOperationForbidden:
		view.Error = "您没有当前网站的管理权限；未保存。"
		return respond(http.StatusForbidden), nil
	case auth.NativeAdminOperationPasswordRequired, auth.NativeAdminOperationPasswordRejected:
		view.PasswordRequired = true
		status := http.StatusOK
		if authorized.Outcome == auth.NativeAdminOperationPasswordRejected {
			view.Error = "管理密码错误；未保存注册设置。"
			status = http.StatusForbidden
		}
		return respond(status), nil
	case auth.NativeAdminOperationGranted:
		if authorized.SiteID != siteID || authorized.UserID != userID {
			view.Error = "管理授权身份不一致；未保存。"
			return respond(http.StatusForbidden), nil
		}
	default:
		view.Pending = "管理授权结果无法确认；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	// Preserve the latest request helper after admission. A changed action must
	// not fall through to a read or save based only on the raw submitted field.
	if native && post && action == "edit" {
		filteredAction, actionErr := requestValue("action")
		if actionErr != nil || filteredAction == nil || filteredAction.String() != action {
			view.Error = "操作输入处理失败；未读取或保存注册设置。"
			return respond(http.StatusBadRequest), nil
		}
	}
	setPolicy := func(p repository.NativeAdminRegistrationPolicy) bool {
		if p.SiteID != siteID || p.Revision == "" || native && !nativeDefaultsControllerRevision(p.Revision) {
			return false
		}
		view.IsClose, view.Remark, view.Revision, view.Loaded = int64(p.Mode), p.Remark, p.Revision, true
		return true
	}
	readPolicy := func() bool {
		p, err := services.Backend.Read(ctx, siteID)
		return err == nil && setPolicy(p)
	}
	if !post || action == "authorize" {
		if !readPolicy() {
			view.Pending = "当前注册配置读取失败或有重复记录；未展示可保存的配置。"
			return respond(http.StatusServiceUnavailable), nil
		}
		return respond(http.StatusOK), nil
	}
	mode, modeErr := requestValue("isclose")
	remark, remarkErr := requestValue("remark")
	var modeNumber int64
	if modeErr == nil && mode != nil {
		modeNumber, modeErr = legacy.ParseCLRInt64ZhCN(mode)
	}
	if modeErr != nil || mode == nil || modeNumber < 0 || modeNumber > 5 || remarkErr != nil || remark == nil {
		view.Error = "注册模式或说明输入无效；未保存。"
		readPolicy()
		return respond(http.StatusBadRequest), nil
	}
	change := repository.NativeAdminRegistrationPolicyInput{Mode: int32(modeNumber), Remark: remark.String(), Revision: page.values.Form.Get("revision").String()}
	saved, saveErr := services.Backend.Save(ctx, siteID, change)
	if saved.State == repository.NativeAdminRegistrationPolicyUnconfirmed || errors.Is(saveErr, repository.ErrNativeAdminRegistrationPolicyUnconfirmed) {
		view.Pending = "写入结果未确认，数据库可能已有修改；不要重复提交，请重新读取核对。"
		return respond(http.StatusInternalServerError), nil
	}
	if saveErr != nil || (saved.State != repository.NativeAdminRegistrationPolicySaved && saved.State != repository.NativeAdminRegistrationPolicyUnchanged) {
		view.Error = "注册设置未保存；存储依赖或配置版本发生变化，请重新读取。"
		status := http.StatusServiceUnavailable
		if errors.Is(saveErr, repository.ErrNativeAdminRegistrationPolicyInvalid) {
			status = http.StatusBadRequest
		}
		if saved.State == repository.NativeAdminRegistrationPolicyConflict || errors.Is(saveErr, repository.ErrNativeAdminRegistrationPolicyConflict) {
			status = http.StatusConflict
		}
		readPolicy()
		return respond(status), nil
	}
	if !setPolicy(saved.Policy) || saved.Policy.Mode != change.Mode || saved.Policy.RemarkIsNull || saved.Policy.Remark != change.Remark {
		view.ReadOnly = true
		view.Pending = "写操作返回内容与提交不一致；结果未确认，请重新读取。"
		return respond(http.StatusInternalServerError), nil
	}
	view.Message = "注册设置已保存，并已从数据库完整回读确认。"
	if saved.State == repository.NativeAdminRegistrationPolicyUnchanged {
		view.Message = "注册设置没有变化，已核对当前数据库内容。"
	}
	return respond(http.StatusOK), nil
}
