package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type adminSiteSettingsBackend interface {
	Site(context.Context, int64) (*auth.WAPUserModel, error)
	SiteTypes(context.Context) (*auth.WAPSiteTypeList, error)
	SaveInfo(context.Context, int64, int32, legacy.Text, []*auth.WAPBaseSiteModifyWMLInfoParameter) error
	SaveDefaults(context.Context, int64, legacy.Text) error
}

func (f LegacyFlow) ServeAdminSiteInfo(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveAdminSiteSettings(ctx, r, false)
}

func (f LegacyFlow) ServeAdminSiteDefaults(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveAdminSiteSettings(ctx, r, true)
}

func (f LegacyFlow) serveAdminSiteSettings(ctx context.Context, r *http.Request, defaults bool) (Response, error) {
	if f.WAPSettings == nil {
		return Response{}, ErrCompatibilityPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return Response{}, err
	}
	backend := repository.AdminSiteSettingsRepository{Users: f.Users, Runtime: f.WAPBLL, Instance: instance, Now: f.clock}
	return f.serveAdminSiteSettingsWithBackend(ctx, r, defaults, instance, backend, auth.NewWAPCultureSteps(f.Culture).IndexOf)
}

func (f LegacyFlow) serveAdminSiteSettingsWithBackend(ctx context.Context, r *http.Request, defaults bool, instance legacy.Text, backend adminSiteSettingsBackend, index auth.WAPCultureIndexOf) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if level == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if level != "00" && level != "01" {
		response := page.htmlResponse("无权修改网站设置，请使用站长或超级管理员账号。")
		response.Status = http.StatusForbidden
		return response, nil
	}
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	token, _ := page.session.GetString("AdminSiteSettings:CSRF")
	if token == "" {
		var data [32]byte
		if _, err = rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("AdminSiteSettings:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view := render.AdminSiteSettingsPage{Title: "网站基本信息", Action: "/admin/siteinfo.html", Token: token, SiteID: strconv.FormatInt(siteID, 10)}
	if defaults {
		view.Title, view.Action = "网站默认参数", "/admin/sitedefaults.html"
	}
	respond := func(status int) Response {
		response := page.htmlResponse(render.AdminSiteSettings(view))
		response.Status = status
		return response
	}
	if r.Method == http.MethodPost {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效，请重新打开页面后保存。"
			return respond(http.StatusForbidden), nil
		}
		if page.values.Form.Get("action").String() != "gomod" {
			view.Error = "无法识别的保存操作。"
			return respond(http.StatusBadRequest), nil
		}
		for _, name := range adminSiteSettingsFormNames(defaults) {
			if page.values.Form.Get(name) == nil {
				view.Error = "表单字段不完整，请重新读取后再保存。"
				return respond(http.StatusBadRequest), nil
			}
		}
	}
	if !defaults && index == nil {
		return Response{}, auth.ErrWAPBaseSiteModifyWMLInfoPending
	}
	site, err := backend.Site(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	if site == nil || site.UserID != siteID || site.SiteID != siteID {
		view.Error = "当前网站不存在。"
		return respond(http.StatusNotFound), nil
	}
	// This tranche only implements the old 33-field protocol. Reject extended
	// or ambiguous data rather than truncating a newer site's persisted values.
	if defaults && len(strings.Split(site.Version.String(), "|")) > 33 {
		view.ReadOnly = true
		view.Error = "当前网站参数格式超出本页支持的 33 项，仅显示前 33 项供查看。完整新版参数尚未原生迁移，已禁止保存，原数据未修改。"
		var params [33]string
		for i := range params {
			params[i] = legacy.WAPSiteDefault(site.Version, int32(i)).String()
		}
		view.Fields = render.AdminSiteDefaultFields(params)
		status := http.StatusOK
		if r.Method == http.MethodPost {
			status = http.StatusConflict
		}
		return respond(status), nil
	}
	user := auth.NewWAPUserModel()
	user.UserID, user.SiteID, user.ManagerLevel = userID, siteID, legacy.TextFromString(level)
	inputConfig := func(name legacy.Text) (legacy.Text, error) {
		if f.WAPSettings == nil {
			return nil, auth.ErrWAPRequestValuePending
		}
		return f.WAPSettings.GetAppString(name)
	}
	accessors := auth.WAPUserModelAccessors()
	filter := auth.WAPInputFilterSteps{
		Class:      func() (any, error) { return site, nil },
		ClassAdmin: func(any) (legacy.Text, error) { return legacy.Text{}, nil },
		// The accepted desktop levels 00/01 are original input-filter managers.
		Manager: func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
		Site:    func() (any, error) { return site, nil }, SiteNumber: accessors.UserNumber, SiteText: accessors.UserText,
		Config: inputConfig,
	}
	input := auth.WAPRequestValueFromValues(legacy.RequestValues{Form: page.values.Form}, auth.WAPRequestValueSteps{
		Lower: legacy.CLRLowerZhCN, Numeric: auth.WAPRequestNumeric,
		ToHtm: func(value legacy.Text) (legacy.Text, error) { return auth.FilterWAPRequest(value, filter) },
	})
	request := func(name legacy.Text) (legacy.Text, error) {
		if r.Method != http.MethodPost {
			return legacy.Text{}, nil
		}
		return auth.ReadWAPRequestValue(name, input)
	}
	config := func(legacy.Text) (legacy.Text, error) { return instance, nil }
	status := http.StatusOK
	var info legacy.Text
	var writeErr error
	if defaults {
		s, initErr := auth.NewWAPSiteSetDefaultState(config)
		if initErr != nil {
			return Response{}, initErr
		}
		adminSiteSettingsState(s.WAPLoadBodyState, site, user, siteID, userID)
		showLink := legacy.WAPSiteDefault(site.Version, 6)
		steps := auth.WAPSiteSetDefaultPageSteps{
			RequestValue: request, IsNumeric: legacy.CLRIsNumericZhCN,
			SiteDefault: func(value legacy.Text, slot int32) (legacy.Text, error) {
				return legacy.WAPSiteDefault(value, slot), nil
			},
			GetShowLink:        func() (legacy.Text, error) { return showLink, nil },
			SetShowLink:        func(value legacy.Text) error { showLink = value; return nil },
			IsCheckUserManager: adminSiteSettingsAuthorized,
			UpdateSQL: func(source legacy.Text) error {
				if err := repository.ValidateAdminSiteDefaults(siteID, source); err != nil {
					return err
				}
				writeErr = backend.SaveDefaults(ctx, siteID, source)
				return writeErr
			},
			IsPending: func(error) bool { return true },
		}
		err = auth.LoadWAPSiteSetDefaultPage(s, steps)
		info = s.INFO
		if err == nil && info.String() == "OK" {
			site, err = backend.Site(ctx, siteID)
			if err == nil && site != nil {
				s.Site = site
				steps.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
				showLink = legacy.WAPSiteDefault(site.Version, 6)
				err = auth.LoadWAPSiteSetDefaultPage(s, steps)
			} else if err == nil {
				err = errors.New("site disappeared after settings save")
			}
		}
		var params [33]string
		for i, v := range s.Params {
			params[i] = v.String()
		}
		view.Fields = render.AdminSiteDefaultFields(params)
	} else {
		s, initErr := auth.NewWAPBaseSiteModifyWMLInfoState(config)
		if initErr != nil {
			return Response{}, initErr
		}
		adminSiteSettingsState(s.WAPLoadBodyState, site, user, siteID, userID)
		types, typeErr := backend.SiteTypes(ctx)
		if typeErr != nil {
			return Response{}, typeErr
		}
		steps := auth.WAPBaseSiteModifyWMLInfoPageSteps{
			RequestValue: request, IndexOf: index, GetLang: func(value legacy.Text) (legacy.Text, error) {
				return auth.GetWAPLang(value, legacy.TextFromString("0"))
			},
			IsCheckUserManager: adminSiteSettingsAuthorized, Config: config,
			GetConnectionString: func(legacy.Text) (any, error) { return backend, nil },
			ExecuteNonQuery: func(_ any, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
				if err := repository.ValidateAdminSiteInfo(siteID, command, source, parameters); err != nil {
					return 0, err
				}
				writeErr = backend.SaveInfo(ctx, siteID, command, source, parameters)
				return 0, writeErr
			},
			NewSiteTypeBLL: func(legacy.Text) (any, error) { return backend, nil },
			GetSiteTypes:   func(any) (*auth.WAPSiteTypeList, error) { return types, nil },
			IsPending:      func(error) bool { return true },
		}
		err = auth.LoadWAPBaseSiteModifyWMLInfoPage(s, steps)
		info = s.INFO
		if err == nil && info.String() == "OK" {
			site, err = backend.Site(ctx, siteID)
			if err == nil && site != nil {
				s.Site = site
				steps.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
				err = auth.LoadWAPBaseSiteModifyWMLInfoPage(s, steps)
			} else if err == nil {
				err = errors.New("site disappeared after settings save")
			}
		}
		view.Fields = adminSiteInfoFields(s, types)
	}
	if err != nil {
		status = http.StatusBadRequest
		view.Error = "保存失败，请检查数字范围、文本长度及参数内容。未确认保存成功。"
		if writeErr != nil && !errors.Is(writeErr, repository.ErrAdminSiteSettingsValidation) || r.Method == http.MethodGet || info.String() == "OK" {
			status = http.StatusInternalServerError
			view.Error = "读取或保存失败，请重新读取并检查服务器日志。"
		}
	} else if r.Method == http.MethodPost {
		if info.String() == "OK" {
			view.Message = "保存成功，已从数据库重新读取。"
		} else {
			status = http.StatusBadRequest
			view.Error = "网站名称、币名、分页数量和上传大小不能为空。"
		}
	}
	return respond(status), nil
}

func adminSiteSettingsState(s *auth.WAPLoadBodyState, site, user *auth.WAPUserModel, siteID, userID int64) {
	s.Site, s.User = site, user
	s.SiteID, s.UserID = legacy.TextFromString(strconv.FormatInt(siteID, 10)), legacy.TextFromString(strconv.FormatInt(userID, 10))
}

// The desktop session guard already ran before any backend read or write.
func adminSiteSettingsAuthorized(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error {
	return nil
}

func adminSiteSettingsFormNames(defaults bool) []string {
	if !defaults {
		return []string{"sitename", "sitemoneyname", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "charfilter", "UAFilter", "IPFilter", "MailServer", "MailServerPassWord", "sitetype"}
	}
	names := make([]string, 33)
	for i := range names {
		names[i] = "par" + strconv.Itoa(i)
	}
	return names
}

func adminSiteInfoFields(s *auth.WAPBaseSiteModifyWMLInfoState, types *auth.WAPSiteTypeList) []render.AdminSiteSettingsField {
	typeHint := "网站分类 ID"
	if types != nil {
		var names []string
		for _, item := range types.Values {
			if item != nil {
				names = append(names, fmt.Sprintf("%d %s", item.ID, item.ClassName.String()))
			}
		}
		if len(names) > 0 {
			typeHint += "：" + strings.Join(names, "；")
		}
	}
	return []render.AdminSiteSettingsField{
		{Name: "sitename", Label: "网站名称", Value: s.SiteName.String(), Hint: "必填，最多 50 个 UTF-16 单位"},
		{Name: "sitemoneyname", Label: "虚拟币名称", Value: s.SiteMoneyName.String(), Hint: "必填，最多 10 个 UTF-16 单位"},
		{Name: "MaxPerPage_Default", Label: "栏目每页数量", Value: s.MaxPerPageDefault.String(), Hint: "必填，整数"},
		{Name: "MaxPerPage_Content", Label: "内容每页数量", Value: s.MaxPerPageContent.String(), Hint: "必填，整数"},
		{Name: "MaxFileSize", Label: "最大上传文件大小", Value: s.MaxFileSize.String(), Hint: "必填，保留原单位与整数范围"},
		{Name: "UpFileType", Label: "允许上传文件类型", Value: s.UpFileType.String()},
		{Name: "charfilter", Label: "内容过滤词", Value: s.CharFilter.String(), Multiline: true},
		{Name: "UAFilter", Label: "UA 过滤", Value: s.UAFilter.String(), Multiline: true},
		{Name: "IPFilter", Label: "IP 过滤", Value: s.IPFilter.String(), Multiline: true},
		{Name: "MailServer", Label: "邮件服务器", Value: s.MailServer.String()},
		{Name: "MailServerPassWord", Label: "邮件服务器密码", Value: s.MailServerPassWord.String(), Password: true},
		{Name: "sitetype", Label: "网站分类", Value: s.SiteType.String(), Hint: typeHint},
	}
}
