package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type nativeAdminDomainBackend interface {
	Root(context.Context) (*auth.WAPAdminDomainModel, error)
	Site(context.Context, int64) (*auth.WAPAdminDomainModel, error)
	Count(context.Context, int64) (int32, error)
	Conflict(context.Context, int64, legacy.Text) (bool, error)
	Save(context.Context, repository.NativeAdminDomainChange) error
	Confirm(context.Context, repository.NativeAdminDomainChange) (bool, error)
}

type nativeAdminDomainServices struct {
	Backend       nativeAdminDomainBackend
	Reset         func() error
	Normalize     func(legacy.Text) (legacy.Text, error)
	IndexOf       auth.WAPCultureIndexOf
	Version       string
	Identity      *auth.NativeAdminOperationIdentity
	Authorization nativeAdminOperationAuthorizer
	RequestValue  func(legacy.RequestValues, string) (legacy.Text, error)
}

type nativeAdminDomainFactory func(context.Context, int64, int64, *http.Request) (nativeAdminDomainServices, error)

func (f LegacyFlow) ServeNativeAdminDomain(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveNativeAdminDomain(ctx, r, func(siteID int64) (nativeAdminDomainServices, error) {
		if f.WAPSettings == nil || f.WAPBLL == nil || f.WAPCache == nil || f.WAPStatics == nil || f.WAPStatics.DomainCache == nil {
			return nativeAdminDomainServices{}, ErrCompatibilityPending
		}
		instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
		if err != nil || len(instance) == 0 {
			return nativeAdminDomainServices{}, ErrCompatibilityPending
		}
		patterns, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return nativeAdminDomainServices{}, err
		}
		all, err := f.WAPSettings.GetAppString(legacy.TextFromString("KL_Filter_All"))
		if err != nil {
			return nativeAdminDomainServices{}, err
		}
		filter := legacy.InputFilter{Manager: true, HasSite: true, KLIn: patterns.String(), KLFilterAll: all.String()}
		version := "0"
		if f.SelfLicenses != nil {
			if claims, err := f.SelfLicenses.Active(licenseHost(r), siteID, f.clock()); err == nil {
				version = claims.Version
			}
		}
		return nativeAdminDomainServices{
			Backend: repository.NativeAdminDomainRepository{Runtime: f.WAPBLL, Instance: instance, Cache: f.WAPCache},
			Reset:   f.resetWAPDefaultDomain, IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, Version: version,
			Normalize: func(v legacy.Text) (legacy.Text, error) {
				if v == nil {
					return nil, legacy.ErrCLRNullString
				}
				v, err := filter.WAP(v)
				if err != nil {
					return nil, err
				}
				return legacy.CLRLowerZhCN(v.Trim())
			},
		}, nil
	})
}

func (f LegacyFlow) serveNativeAdminDomain(ctx context.Context, r *http.Request, factory func(int64) (nativeAdminDomainServices, error)) (Response, error) {
	var adapted nativeAdminDomainFactory
	if factory != nil {
		adapted = func(_ context.Context, siteID, _ int64, _ *http.Request) (nativeAdminDomainServices, error) {
			return factory(siteID)
		}
	}
	return serveNativeAdminDomainPage(ctx, r, adapted, func(r *http.Request) (*adminPageContext, error) {
		return f.openAdminPageCharset(r, "utf-8")
	}, false)
}

func serveNativeAdminDomainPage(ctx context.Context, r *http.Request, factory nativeAdminDomainFactory,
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
	if level == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if level != "00" && level != "01" {
		if native {
			return Response{Status: http.StatusForbidden}, nil
		}
		return page.redirect("/admin/sessiontimeout.html?type=01"), nil
	}
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	if native {
		proofSite, proofUser, complete := nativeAdminLoginIdentity(page.session)
		if !complete || proofSite != siteID || proofUser != userID {
			return page.redirect("/admin/login.html"), nil
		}
	}
	view := render.AdminNativeDomainPage{SiteID: strconv.FormatInt(siteID, 10), ServerIP: nativeAdminDomainServerIP(r)}
	var authorizationCookies []string
	passwordRequired := false
	respond := func(status int) Response {
		body := render.NativeAdminDomain(view)
		if passwordRequired {
			body = render.NativeAdminOperationPassword(render.AdminNativeOperationPasswordPage{
				Title: "网站域名绑定设置", SiteID: view.SiteID, Action: "/admin/domain.html", Token: view.Token,
				Error: view.Error, AvailableOnly: true,
			})
		}
		response := page.htmlResponse(body)
		response.Status = status
		response.Header.Set("Cache-Control", "no-store")
		for _, cookie := range authorizationCookies {
			response.Header.Add("Set-Cookie", cookie)
		}
		return response
	}
	if unsupported {
		view.Error = "仅接受 URL 编码表单；未保存域名设置。"
		return respond(http.StatusUnsupportedMediaType), nil
	}
	if native {
		if len(page.values.Query) != 0 {
			view.Error = "操作仅接受当前页面表单；未保存域名设置。"
			return respond(http.StatusBadRequest), nil
		}
		proof, _ := page.session.GetString(nativeAdminLoginProofKey)
		issued, _ := page.session.GetString("NativeAdminDomain:TokenProof")
		if proof != issued {
			if !page.session.SetString("NativeAdminDomain:CSRF", "") || !page.session.SetString("NativeAdminDomain:TokenProof", proof) {
				return Response{}, auth.ErrNativeAdminOperationDependencies
			}
		}
	}
	token, _ := page.session.GetString("NativeAdminDomain:CSRF")
	if token == "" {
		var data [32]byte
		if _, err := rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("NativeAdminDomain:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	post := r.Method == http.MethodPost
	action := ""
	if post {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效，请重新读取；未保存域名设置。"
			return respond(http.StatusForbidden), nil
		}
		action = page.values.Form.Get("action").String()
		if action != "gomod" && !(native && action == "authorize") || action == "gomod" && page.values.Form.Get("domain") == nil || action == "authorize" && page.values.Form.Get("needpassword") == nil {
			view.Error = "提交字段不完整或操作无法识别；未保存域名设置。"
			return respond(http.StatusBadRequest), nil
		}
		if native {
			for _, field := range page.values.Form {
				name := strings.ToLower(field.Name.String())
				allowed := name == "csrf" || name == "action" || name == "submit" || action == "gomod" && name == "domain" || action == "authorize" && name == "needpassword"
				if !allowed {
					view.Error = "提交字段无效；未保存域名设置。"
					return respond(http.StatusBadRequest), nil
				}
			}
		}
	}
	if factory == nil {
		view.Error = "原生域名服务尚未接入；未保存设置。"
		return respond(http.StatusServiceUnavailable), nil
	}
	services, err := factory(ctx, siteID, userID, r)
	if err != nil || nativeMemberLoginMissing(services.Backend) || services.Normalize == nil || services.Reset == nil || services.IndexOf == nil || native && (nativeMemberLoginMissing(services.Authorization) || services.RequestValue == nil) {
		view.Error = "原生域名存储、缓存或文化校验依赖尚未就绪；未保存设置。"
		return respond(http.StatusServiceUnavailable), nil
	}
	view.Version, view.ShowForm = services.Version, services.Version == "2" || services.Version == "3"
	if native {
		// The latest bbs/ModifyDomain source sets pd for 2/3, and both template
		// branches render the form only when pd is false. Keep legacy tests isolated.
		view.ShowForm = services.Version != "2" && services.Version != "3"
		identity := services.Identity
		if identity == nil {
			return page.redirect("/admin/login.html"), nil
		}
		if identity.SiteID != siteID || identity.UserID != userID {
			view.Error = "管理身份与当前网站不一致；未保存域名设置。"
			return respond(http.StatusForbidden), nil
		}
		if identity.ManagerLevel.String() != level {
			nativeAdminClearLoginProof(page.session)
			return page.redirect("/admin/login.html"), nil
		}
		password := legacy.Text{}
		if post && action == "authorize" {
			password, err = services.RequestValue(page.values, "needpassword")
			if err != nil || password == nil {
				view.Error = "管理密码输入处理失败；未读取或保存域名设置。"
				return respond(http.StatusBadRequest), nil
			}
		}
		authorized, err := services.Authorization.Authorize(ctx, identity, legacyIP(r), password)
		if err != nil {
			view.Error = "管理授权未确认；未读取或保存域名设置。"
			return respond(http.StatusServiceUnavailable), nil
		}
		authorizationCookies = slices.Clone(authorized.SetCookies)
		switch authorized.Outcome {
		case auth.NativeAdminOperationLoginRequired:
			return page.redirect("/admin/login.html"), nil
		case auth.NativeAdminOperationForbidden:
			view.Error = "没有当前网站的管理权限；未读取或保存域名设置。"
			return respond(http.StatusForbidden), nil
		case auth.NativeAdminOperationPasswordRequired, auth.NativeAdminOperationPasswordRejected:
			passwordRequired = true
			status := http.StatusOK
			if authorized.Outcome == auth.NativeAdminOperationPasswordRejected {
				view.Error = "管理密码错误；未读取或保存域名设置。"
				status = http.StatusForbidden
			}
			return respond(status), nil
		case auth.NativeAdminOperationGranted:
			if authorized.SiteID != siteID || authorized.UserID != userID {
				view.Error = "管理授权身份不一致；未读取或保存域名设置。"
				return respond(http.StatusForbidden), nil
			}
		default:
			view.Error = "管理授权结果无法确认；未读取或保存域名设置。"
			return respond(http.StatusServiceUnavailable), nil
		}
		if post {
			filtered, filterErr := services.RequestValue(page.values, "action")
			if filterErr != nil || filtered == nil || filtered.String() != action {
				view.Error = "操作输入处理失败；未读取或保存域名设置。"
				return respond(http.StatusBadRequest), nil
			}
		}
		post = post && action == "gomod"
	}
	b := services.Backend
	var current *auth.WAPAdminDomainModel
	setCurrent := func(m *auth.WAPAdminDomainModel) bool {
		if m != nil && (m.ID <= 1 || m.SiteID != siteID) {
			return false
		}
		view.Domain, view.RealPath, view.Loaded = "", "", true
		current = m
		if m != nil {
			view.Domain, view.RealPath = m.Domain.String(), m.RealPath.String()
		}
		return true
	}
	readCurrent := func() bool {
		m, err := b.Site(ctx, siteID)
		return err == nil && setCurrent(m)
	}
	failBeforeSave := func(status int, message string) (Response, error) {
		view.Error = message
		readCurrent()
		return respond(status), nil
	}
	var domain legacy.Text
	if post {
		// Preserve reset-before-filter/read ordering; CSRF and identity checks
		// happen before any of these business effects.
		if err := services.Reset(); err != nil {
			return failBeforeSave(http.StatusServiceUnavailable, "重置域名缓存失败；未保存设置。")
		}
		raw := page.values.Form.Get("domain")
		if native {
			raw, err = services.RequestValue(page.values, "domain")
		}
		if err == nil {
			domain, err = services.Normalize(raw)
		}
		if err != nil || domain == nil {
			return failBeforeSave(http.StatusBadRequest, "域名输入过滤失败；未保存设置。")
		}
	}
	root, err := b.Root(ctx)
	if err != nil {
		return failBeforeSave(http.StatusInternalServerError, "读取平台根域名失败；未保存设置。")
	}
	if root == nil || root.ID != 1 || root.Domain == nil {
		return failBeforeSave(http.StatusNotFound, "平台根域名配置不存在或不完整；未保存设置。")
	}
	view.Enabled = root.IsUseDNS == 1
	if !post {
		if !readCurrent() {
			view.Error = "读取当前网站域名失败，未确认绑定状态。"
			return respond(http.StatusInternalServerError), nil
		}
		return respond(http.StatusOK), nil
	}
	exists, err := auth.WAPDomainIsExistString(domain, root.Domain, services.IndexOf)
	if err != nil {
		return failBeforeSave(http.StatusServiceUnavailable, "根域名冲突校验失败；未保存设置。")
	}
	if !exists {
		index, indexErr := services.IndexOf(domain, root.Domain)
		if indexErr != nil {
			return failBeforeSave(http.StatusServiceUnavailable, "根域名冲突校验失败；未保存设置。")
		}
		exists = index >= 0
	}
	if exists {
		return failBeforeSave(http.StatusConflict, "该域名与平台根域名冲突，不能绑定。")
	}
	exists, err = b.Conflict(ctx, siteID, domain)
	if err != nil {
		return failBeforeSave(http.StatusServiceUnavailable, "其他网站域名冲突校验失败；未保存设置。")
	}
	if exists {
		return failBeforeSave(http.StatusConflict, "该域名已被其他网站绑定，不能重复使用。")
	}
	if !view.Enabled {
		return failBeforeSave(http.StatusForbidden, "管理员尚未开放域名绑定；未保存设置。")
	}
	change := repository.NativeAdminDomainChange{SiteID: siteID, UserID: userID, Domain: domain}
	if len(domain) != 0 {
		change.Existing, err = b.Count(ctx, siteID)
		if err != nil || change.Existing < 0 {
			return failBeforeSave(http.StatusInternalServerError, "读取绑定数量失败；未保存设置。")
		}
	}
	saveErr := b.Save(ctx, change)
	readOK := readCurrent()
	if saveErr != nil {
		view.Error = "保存未确认，数据库可能已有写入；已尝试回读，请核对，不代表回滚。"
		if errors.Is(saveErr, repository.ErrNativeAdminDomainValidation) {
			view.Error = "域名超出原存储范围；未保存设置。"
			return respond(http.StatusBadRequest), nil
		}
		return respond(http.StatusInternalServerError), nil
	}
	confirmed, confirmErr := b.Confirm(ctx, change)
	if !readOK || confirmErr != nil {
		view.Error = "写操作已完成，但保存后的回读失败；未确认结果，请重新查询。"
		return respond(http.StatusInternalServerError), nil
	}
	visibleMatch := len(domain) == 0 && current == nil
	if len(domain) != 0 && current != nil {
		storedDomain, conversionErr := legacy.SQLVarCharCP936(domain)
		realpath := "http://" + storedDomain.String() + "/?siteid=" + strconv.FormatInt(siteID, 10)
		visibleMatch = conversionErr == nil && current.Domain.String() == storedDomain.String() && current.RealPath.String() == realpath && current.Title.String() == strconv.FormatInt(userID, 10)
	}
	if !confirmed || !visibleMatch {
		view.Error = "回读内容或数量与本次提交不一致；请核对并发修改，不宣称保存成功。"
		return respond(http.StatusConflict), nil
	}
	if len(domain) == 0 {
		view.Message = "域名绑定已解除，已从数据库重新读取确认。"
	} else {
		view.Message = "域名设置保存成功，已从数据库重新读取确认；外部 DNS 仍需自行核对。"
	}
	return respond(http.StatusOK), nil
}

func nativeAdminDomainServerIP(r *http.Request) string {
	addr, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if addr == nil {
		return ""
	}
	if tcp, ok := addr.(*net.TCPAddr); ok {
		if tcp == nil || tcp.IP.To16() == nil || tcp.Zone != "" {
			return ""
		}
		return tcp.IP.String()
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	return ip.String()
}
