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
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type adminWebSettingsBackend interface {
	Load(context.Context) (*auth.WAPAdminDomainModel, error)
	SaveText(context.Context, repository.AdminWebSettingsText) error
}

func (f LegacyFlow) ServeAdminWebSettings(ctx context.Context, r *http.Request) (Response, error) {
	config := func(key legacy.Text) (legacy.Text, error) {
		if f.WAPSettings == nil {
			return nil, ErrCompatibilityPending
		}
		return f.WAPSettings.GetAppString(key)
	}
	backend := repository.AdminWebSettingsRepository{Runtime: f.WAPBLL, Config: config}
	toHtm := func(v legacy.Text) (legacy.Text, error) {
		return auth.BasePageToHtm(v, auth.BasePageToHtmSteps{Config: config})
	}
	return f.serveAdminWebSettingsWithBackend(ctx, r, backend, toHtm)
}

func (f LegacyFlow) serveAdminWebSettingsWithBackend(ctx context.Context, r *http.Request, backend adminWebSettingsBackend, toHtm func(legacy.Text) (legacy.Text, error)) (Response, error) {
	unsupported := false
	input := r
	if r.Method == http.MethodPost {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		unsupported = err != nil || kind != "application/x-www-form-urlencoded"
		if unsupported {
			// Open only the session, without parsing multipart as URL-encoded text.
			copy := *r
			copy.Body = io.NopCloser(strings.NewReader(""))
			input = &copy
		}
	}
	page, err := f.openAdminPageCharset(input, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if level == "" {
		return page.redirect("/admin/login.html"), nil
	}
	if level != "00" {
		return page.redirect("/admin/sessiontimeout.html?type=01"), nil
	}
	userText, _ := page.session.GetString("Cache:UserID")
	if user, err := legacy.ParseInt64(userText); err != nil || user <= 0 {
		return page.redirect("/admin/login.html"), nil
	}
	view := render.AdminWebSettingsPage{}
	respond := func(status int) Response {
		response := page.htmlResponse(render.AdminWebSettings(view))
		response.Status = status
		return response
	}
	if unsupported {
		view.Error = "本页未接入受控上传；不接受 multipart 或文件提交，未保存任何设置。"
		return respond(http.StatusUnsupportedMediaType), nil
	}
	token, _ := page.session.GetString("AdminWebSettings:CSRF")
	if token == "" {
		var data [32]byte
		if _, err := rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("AdminWebSettings:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	post := r.Method == http.MethodPost
	if post {
		if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
			view.Error = "表单已失效，请重新读取；未保存设置。"
			return respond(http.StatusForbidden), nil
		}
		if page.values.Form.Get("action").String() != "gomod" {
			view.Error = "无法识别的操作；未保存设置。"
			return respond(http.StatusBadRequest), nil
		}
		for _, name := range []string{"file1", "file2", "tb_sitelogo", "tb_sitebar", "siteimg", "sitebanner"} {
			if page.values.Form.Get(name) != nil {
				view.Error = "图片设置只读；不接受图片上传、路径替换或删除，未保存任何设置。"
				return respond(http.StatusBadRequest), nil
			}
		}
		for _, name := range []string{"tb_title", "tb_email", "tb_tel", "tb_copyrigth", "tb_siteid"} {
			if page.values.Form.Get(name) == nil {
				view.Error = "表单字段不完整，请重新读取；未保存设置。"
				return respond(http.StatusBadRequest), nil
			}
		}
	}
	m, err := backend.Load(ctx)
	if err != nil {
		view.Error = "读取 WEB 界面设置失败，未确认任何保存。"
		return respond(http.StatusInternalServerError), nil
	}
	if m == nil || m.ID != 1 {
		view.Error = "固定 DomainName ID 1 不存在；本页不会新增记录。"
		return respond(http.StatusNotFound), nil
	}
	setModel := func(m *auth.WAPAdminDomainModel) {
		view.Title, view.SiteImage, view.SiteBanner = m.Title.String(), m.SiteImg.String(), m.SiteBanner.String()
		view.Email, view.Tel, view.Copyright, view.SiteID = m.Email.String(), m.Tel.String(), m.Copyright.String(), strconv.FormatInt(m.SiteID, 10)
		view.Stored = true
	}
	setModel(m)
	if !post {
		return respond(http.StatusOK), nil
	}
	view.Title = page.values.Form.Get("tb_title").String()
	view.Email, view.Tel = page.values.Form.Get("tb_email").String(), page.values.Form.Get("tb_tel").String()
	view.Copyright, view.SiteID, view.Stored = page.values.Form.Get("tb_copyrigth").String(), page.values.Form.Get("tb_siteid").String(), false
	change, err := adminWebSettingsTextChanges(page.values, toHtm)
	if err != nil {
		view.Error = "字段过滤或存储范围尚未通过；未保存任何设置。"
		return respond(http.StatusBadRequest), nil
	}
	if err := backend.SaveText(ctx, change); err != nil {
		view.Error = "保存未确认，数据库可能已有写入；请重新读取核对，不代表回滚。"
		if errors.Is(err, repository.ErrAdminWebSettingsValidation) {
			view.Error = "字段超出原存储范围，未保存设置。"
			return respond(http.StatusBadRequest), nil
		}
		if current, readErr := backend.Load(ctx); readErr == nil && current != nil && current.ID == 1 {
			setModel(current)
		}
		return respond(http.StatusInternalServerError), nil
	}
	current, err := backend.Load(ctx)
	if err != nil || current == nil || current.ID != 1 {
		view.Error = "写操作已完成，但重新读取失败；未确认保存后的设置，请重新查询。"
		return respond(http.StatusInternalServerError), nil
	}
	setModel(current)
	if current.Title.String() != change.Title.String() || current.Email.String() != change.Email.String() || current.Tel.String() != change.Tel.String() || current.Copyright.String() != change.Copyright.String() || current.SiteID != change.SiteID {
		view.Error = "已重新读取，但字段与本次提交不一致；不宣称保存成功，请核对并发修改。"
		return respond(http.StatusConflict), nil
	}
	view.Message = "文字设置保存成功，已从数据库重新读取；图片未修改。"
	return respond(http.StatusOK), nil
}

func adminWebSettingsTextChanges(values legacy.RequestValues, toHtm func(legacy.Text) (legacy.Text, error)) (repository.AdminWebSettingsText, error) {
	if toHtm == nil {
		return repository.AdminWebSettingsText{}, ErrCompatibilityPending
	}
	trim := func(v legacy.Text) legacy.Text { return v.Trim() }
	v := repository.AdminWebSettingsText{Title: trim(values.Form.Get("tb_title")), SiteID: adminWebSettingsSiteID(values.Form.Get("tb_siteid").String())}
	var err error
	v.Email, err = toHtm(trim(values.Form.Get("tb_email")))
	if err != nil {
		return repository.AdminWebSettingsText{}, err
	}
	v.Tel, err = toHtm(values.Form.Get("tb_tel"))
	if err != nil {
		return repository.AdminWebSettingsText{}, err
	}
	v.Copyright, err = toHtm(values.Form.Get("tb_copyrigth"))
	return v, err
}

func adminWebSettingsSiteID(text string) int64 {
	if text == "0" {
		return 1000
	}
	value, err := legacy.ParseInt64(text)
	if err != nil {
		return 1000
	}
	return value
}
