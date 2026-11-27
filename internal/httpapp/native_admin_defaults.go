package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"html"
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

type nativeAdminDefaultsBackend interface {
	Read(context.Context, int64) (repository.NativeAdminDefaults, error)
	Save(context.Context, int64, string, auth.NativeAdminDefaultsInput) (repository.NativeAdminDefaultsSaveResult, error)
}

func (f LegacyFlow) ServeNativeAdminDefaults(ctx context.Context, r *http.Request) (Response, error) {
	if f.WAPSettings == nil {
		return Response{}, auth.ErrNativeAdminOperationDependencies
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return Response{}, err
	}
	backend := repository.NativeAdminDefaultsRepository{Runtime: f.WAPBLL, Instance: instance}
	factory := func(ctx context.Context, siteID, userID int64, request *http.Request) (nativeAdminOperationServices, error) {
		services, err := f.nativeAdminOperationServices(ctx, siteID, userID, request)
		if err == nil && !slices.Equal(services.Instance, instance) {
			return nativeAdminOperationServices{}, auth.ErrNativeAdminOperationDependencies
		}
		return services, err
	}
	return f.serveNativeAdminDefaults(ctx, r, backend, factory)
}

func nativeDefaultsControllerRevision(value string) bool {
	digest, err := hex.DecodeString(value)
	return err == nil && len(digest) == 32
}

func nativeDefaultsControllerFields(protocol string) int {
	if protocol == "33" {
		return 33
	}
	if protocol == "67" {
		return 67
	}
	return 0
}

func nativeDefaultsControllerValid(view repository.NativeAdminDefaults, siteID int64) bool {
	count := nativeDefaultsControllerFields(view.Protocol)
	if !view.Supported || count == 0 || view.SiteID != siteID || view.OwnerID != siteID || !nativeDefaultsControllerRevision(view.Revision) || view.Version == nil {
		return false
	}
	fields := strings.Split(view.Version.String(), "|")
	if len(fields) != count || !slices.Equal(legacy.TextFromString(view.Version.String()), view.Version) {
		return false
	}
	for i, field := range fields {
		if view.Params[i] == nil || !slices.Equal(legacy.TextFromString(field), view.Params[i]) {
			return false
		}
	}
	return true
}

func nativeDefaultsControllerFormSafe(protocol string, params [67]legacy.Text) bool {
	count := nativeDefaultsControllerFields(protocol)
	for i := 0; i < count; i++ {
		if protocol == "67" && i == 64 {
			continue // This server-only slot never enters an HTML control.
		}
		if !slices.Equal(legacy.TextFromString(params[i].String()), params[i]) {
			return false
		}
		value := html.UnescapeString(params[i].String())
		if strings.ContainsAny(value, "\x00\r") {
			return false
		}
		if protocol == "33" && (i == 10 || i == 11 || i == 29) {
			if strings.HasPrefix(value, "\n") {
				return false // HTML discards the first LF immediately in textarea.
			}
			continue
		}
		if protocol == "67" {
			// Select and hidden controls retain LF; text inputs sanitize it away.
			switch i {
			case 0, 1, 3, 4, 6, 7, 10, 11, 17, 18, 19, 23, 24, 25, 26, 27, 28, 30, 31, 33, 34, 39, 40, 42, 43, 44, 45, 46, 51, 52, 53, 54, 55, 56, 60, 63, 66:
				continue
			}
		}
		if strings.ContainsRune(value, '\n') {
			return false
		}
	}
	return count != 0
}

func nativeDefaultsControllerExpected(protocol string, input auth.NativeAdminDefaultsInput) (legacy.Text, [67]legacy.Text, error) {
	if protocol == "33" {
		var older auth.NativeAdminDefaults33Input
		copy(older.Params[:], input.Params[:33])
		older.ForceAudit = input.ForceAudit
		normalized, err := auth.NormalizeNativeAdminDefaults33(older)
		var params [67]legacy.Text
		copy(params[:33], normalized.Params[:])
		return normalized.Version, params, err
	}
	normalized, err := auth.NormalizeNativeAdminDefaults(input)
	return normalized.Version, normalized.Params, err
}

func (f LegacyFlow) serveNativeAdminDefaults(ctx context.Context, r *http.Request, backend nativeAdminDefaultsBackend, factory nativeAdminOperationFactory) (Response, error) {
	return serveNativeAdminDefaultsPage(ctx, r, backend, factory, func(request *http.Request) (*adminPageContext, error) {
		return f.openAdminPageCharset(request, "utf-8")
	}, false)
}

// Old callers and the direct native registrar share the exact defaults core.
func serveNativeAdminDefaultsPage(ctx context.Context, r *http.Request, backend nativeAdminDefaultsBackend, factory nativeAdminOperationFactory, openPage func(*http.Request) (*adminPageContext, error), requireNativeProof bool) (Response, error) {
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
		return Response{}, err
	}
	defer page.session.LockRequest()()
	if requireNativeProof {
		if _, _, ok := nativeAdminLoginIdentity(page.session); !ok {
			return page.redirect("/admin/login.html"), nil
		}
	}
	level, _ := page.session.GetString("Cache:ManagerLvl")
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if level == "" || siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	view := render.AdminNativeDefaultsPage{SiteID: strconv.FormatInt(siteID, 10), AvailableOnly: requireNativeProof}
	var current repository.NativeAdminDefaults
	passwordRequired := false
	var authorizationCookies []string
	respond := func(status int) Response {
		body := ""
		if passwordRequired {
			body = render.NativeAdminOperationPassword(render.AdminNativeOperationPasswordPage{Title: "网站默认设置", SiteID: view.SiteID, Action: "/admin/sitedefaults.html", Token: view.Token, Error: view.Error, Pending: view.Pending, AvailableOnly: requireNativeProof})
		} else if current.Protocol == "33" && view.Loaded {
			var params [33]string
			copy(params[:], view.Params[:33])
			older := render.AdminSiteSettingsPage{Title: "网站默认参数", Action: "/admin/sitedefaults.html", SiteID: view.SiteID, Token: view.Token, Revision: view.Revision, Fields: render.AdminSiteDefaultFields(params), ReadOnly: view.ReadOnly || view.Pending != "", Message: view.Message, Error: view.Error, AvailableOnly: requireNativeProof}
			if view.Pending != "" {
				older.Error = view.Pending
			}
			body = render.AdminSiteSettings(older)
		} else {
			body = render.NativeAdminDefaults(view)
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
		view.Error = "仅接受 URL 编码表单；未保存默认参数。"
		return respond(http.StatusUnsupportedMediaType), nil
	}
	token, _ := page.session.GetString("NativeAdminDefaults:CSRF")
	if token == "" {
		var bytes [32]byte
		if _, err := rand.Read(bytes[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(bytes[:])
		if !page.session.SetString("NativeAdminDefaults:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	post := r.Method == http.MethodPost
	action := ""
	if post {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效；未确认管理密码或保存默认参数。"
			return respond(http.StatusForbidden), nil
		}
		action = page.values.Form.Get("action").String()
		if action != "authorize" && action != "gomod" {
			view.Error = "无法识别的操作；未保存默认参数。"
			return respond(http.StatusBadRequest), nil
		}
		if action == "authorize" && page.values.Form.Get("needpassword") == nil {
			view.Error = "管理密码表单不完整；未保存默认参数。"
			return respond(http.StatusBadRequest), nil
		}
		if action == "gomod" {
			if !nativeDefaultsControllerRevision(page.values.Form.Get("revision").String()) {
				view.Error = "配置版本缺失或无效；请重新读取，未保存。"
				return respond(http.StatusBadRequest), nil
			}
			for i := 0; i < 33; i++ {
				if page.values.Form.Get("par"+strconv.Itoa(i)) == nil {
					view.Error = "提交字段不完整；请重新读取，未保存。"
					return respond(http.StatusBadRequest), nil
				}
			}
		}
	}
	if backend == nil || factory == nil {
		view.Pending = "原生默认参数存储或管理授权服务尚未接入；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	services, err := factory(ctx, siteID, userID, r)
	if err != nil || services.Normalize == nil || nativeMemberLoginMissing(services.Authorization) {
		view.Pending = "默认参数管理授权依赖不可用；未保存。"
		return respond(http.StatusServiceUnavailable), nil
	}
	if services.Identity == nil {
		return page.redirect("/admin/login.html"), nil
	}
	if services.Identity.SiteID != siteID || services.Identity.UserID != userID {
		view.Error = "管理身份与当前网站不一致；未保存。"
		return respond(http.StatusForbidden), nil
	}
	if requireNativeProof && services.Identity.ManagerLevel.String() != level {
		nativeAdminClearLoginProof(page.session)
		return page.redirect("/admin/login.html"), nil
	}
	password := legacy.Text{}
	if action == "authorize" {
		password, err = services.Normalize(page.values.Form.Get("needpassword"))
		if err != nil || password == nil {
			view.Error = "管理密码输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	authorized, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(r), password)
	if err != nil {
		view.Pending = "管理授权持久化或回读失败；不要自动重试，未保存默认参数。"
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
		passwordRequired = true
		status := http.StatusOK
		if authorized.Outcome == auth.NativeAdminOperationPasswordRejected {
			view.Error = "管理密码错误；未保存默认参数。"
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
	current, err = backend.Read(ctx, siteID)
	if err != nil && !errors.Is(err, auth.ErrNativeAdminDefaultsUnsupported) && !errors.Is(err, auth.ErrNativeAdminDefaults33Unsupported) {
		view.Pending = "完整默认参数读取失败或 owner 不一致；未展示可保存配置。"
		return respond(http.StatusServiceUnavailable), nil
	}
	if !nativeDefaultsControllerValid(current, siteID) {
		view.ReadOnly = true
		view.Pending = "当前完整参数协议无法无损读取；仅支持明确的 33 或 67 项，不猜测或扩展原值。"
		status := http.StatusOK
		if post && action == "gomod" {
			status = http.StatusConflict
		}
		return respond(status), nil
	}
	view.Loaded, view.Revision, view.ForceAudit, view.MoneyName = true, current.Revision, current.ForceAudit, services.MoneyName
	for i := range view.Params {
		view.Params[i] = current.Params[i].String()
	}
	if current.ForceAudit {
		view.Params[30] = "1"
	}
	if !nativeDefaultsControllerFormSafe(current.Protocol, current.Params) {
		view.ReadOnly = true
		view.Pending = "现有可提交字段含浏览器无法无损回送的字符；已禁止保存，原值未修改。"
		status := http.StatusOK
		if post && action == "gomod" {
			status = http.StatusConflict
		}
		return respond(status), nil
	}
	if !post || action == "authorize" {
		return respond(http.StatusOK), nil
	}
	if page.values.Form.Get("revision").String() != current.Revision {
		view.Error = "完整参数或审核状态已变化；请重新读取，未保存。"
		return respond(http.StatusConflict), nil
	}
	var change auth.NativeAdminDefaultsInput
	change.ForceAudit = current.ForceAudit
	for i := 0; i < nativeDefaultsControllerFields(current.Protocol); i++ {
		if current.Protocol == "67" && i == 64 {
			change.Params[i] = current.Params[i]
			continue
		}
		raw := page.values.Form.Get("par" + strconv.Itoa(i))
		if raw == nil {
			view.Error = "当前协议所需字段不完整；请重新读取，未保存。"
			return respond(http.StatusBadRequest), nil
		}
		change.Params[i], err = services.Normalize(raw)
		if err != nil || change.Params[i] == nil {
			view.Error = "默认参数输入处理失败；未保存。"
			return respond(http.StatusBadRequest), nil
		}
	}
	if !nativeDefaultsControllerFormSafe(current.Protocol, change.Params) {
		view.Error = "提交内容无法通过本页控件无损回送；未保存。"
		return respond(http.StatusBadRequest), nil
	}
	expected, expectedParams, err := nativeDefaultsControllerExpected(current.Protocol, change)
	if err != nil {
		view.Error = "默认参数数字范围、Unicode、长度或分隔符无效；未保存。"
		return respond(http.StatusBadRequest), nil
	}
	saved, saveErr := backend.Save(ctx, siteID, current.Revision, change)
	unknownAttempt := saved.WriteAttempted && saved.State != repository.NativeAdminDefaultsSaved && saved.State != repository.NativeAdminDefaultsConflict
	if saved.State == repository.NativeAdminDefaultsUnconfirmed || errors.Is(saveErr, repository.ErrNativeAdminDefaultsUnconfirmed) || unknownAttempt || (saveErr != nil && saved.WriteAttempted && saved.State != repository.NativeAdminDefaultsConflict) {
		view.Loaded, view.ReadOnly = false, true
		view.Pending = "写入结果未确认，数据库可能已有修改；不要重复提交，请重新读取核对。"
		return respond(http.StatusInternalServerError), nil
	}
	if saveErr != nil || (saved.State != repository.NativeAdminDefaultsSaved && saved.State != repository.NativeAdminDefaultsUnchanged) {
		view.Error = "默认参数未保存；存储依赖或配置版本发生变化，请重新读取。"
		status := http.StatusServiceUnavailable
		if errors.Is(saveErr, repository.ErrNativeAdminDefaultsInvalid) || errors.Is(saveErr, auth.ErrNativeAdminDefaultsInput) || errors.Is(saveErr, auth.ErrNativeAdminDefaultsUnsupported) || errors.Is(saveErr, auth.ErrNativeAdminDefaults33Input) || errors.Is(saveErr, auth.ErrNativeAdminDefaults33Unsupported) {
			status = http.StatusBadRequest
		}
		if saved.State == repository.NativeAdminDefaultsConflict || errors.Is(saveErr, repository.ErrNativeAdminDefaultsConflict) {
			status = http.StatusConflict
		}
		return respond(status), nil
	}
	stateConsistent := saved.State == repository.NativeAdminDefaultsSaved && saved.WriteAttempted && !slices.Equal(current.Version, expected) && saved.Defaults.Revision != current.Revision
	if saved.State == repository.NativeAdminDefaultsUnchanged {
		stateConsistent = !saved.WriteAttempted && slices.Equal(current.Version, expected) && saved.Defaults.Revision == current.Revision
	}
	if !stateConsistent || !nativeDefaultsControllerValid(saved.Defaults, siteID) || saved.Defaults.Protocol != current.Protocol || saved.Defaults.ForceAudit != current.ForceAudit || !slices.Equal(saved.Defaults.Version, expected) {
		view.Loaded, view.ReadOnly = false, true
		view.Pending = "写操作回读的完整内容与目标不一致；结果未确认，请重新读取。"
		return respond(http.StatusInternalServerError), nil
	}
	for i := 0; i < nativeDefaultsControllerFields(current.Protocol); i++ {
		if !slices.Equal(saved.Defaults.Params[i], expectedParams[i]) {
			view.Loaded, view.ReadOnly = false, true
			view.Pending = "写操作回读字段与完整版本不一致；结果未确认，请重新读取。"
			return respond(http.StatusInternalServerError), nil
		}
	}
	current, view.Revision = saved.Defaults, saved.Defaults.Revision
	for i := range view.Params {
		view.Params[i] = current.Params[i].String()
	}
	view.Message = "默认参数已保存，并已从数据库完整回读确认。"
	if saved.State == repository.NativeAdminDefaultsUnchanged {
		view.Message = "默认参数没有变化，已核对当前数据库完整内容。"
	}
	return respond(http.StatusOK), nil
}
