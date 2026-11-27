package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// Promotion target: internal/httpapp/admin_forum_edit.go.
// Original desktop URL: /bbs/addUser.aspx?bookid=<id> (userlist.DoEdit).
type adminForumEditBackend interface {
	Classes(context.Context, int64) ([]repository.AdminForumClass, error)
	Model(context.Context, int64, int64) (*auth.WAPBBSModel, error)
	Save(context.Context, repository.AdminForumEditExpected, *auth.WAPBBSModel) (bool, error)
}

func (f LegacyFlow) ServeAdminForumEdit(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveAdminForumEditWithBackend(ctx, r, repository.AdminForumEditRepository{DB: f.Users.DB, Timeout: f.Users.Timeout})
}

func adminForumEditModel(current *auth.WAPBBSModel, siteID int64, nickname string, form map[string]string, config func(legacy.Text) (legacy.Text, error), now func() time.Time) (*auth.WAPBBSModel, error) {
	if current == nil || current.UserID != siteID || current.ID <= 0 || config == nil || now == nil {
		return nil, repository.ErrAdminForumInput
	}
	model := *current
	filter := func(value legacy.Text) (legacy.Text, error) {
		return auth.BasePageToHtm(value, auth.BasePageToHtmSteps{Config: config})
	}
	title, err := filter(legacy.TextFromString(form["tb_title"]).Trim())
	if err != nil {
		return nil, err
	}
	if len(title) > 200 {
		title = append(legacy.Text{}, title[:200]...)
	}
	model.BookTitle = title
	author := legacy.TextFromString(form["tb_author"]).Trim()
	if len(author) == 0 {
		author = legacy.TextFromString(nickname)
	}
	model.BookAuthor, err = filter(author)
	if err != nil {
		return nil, err
	}
	parse := func(name string, blank int64) (int64, error) {
		value := legacy.TextFromString(form[name]).Trim()
		if len(value) == 0 {
			return blank, nil
		}
		return legacy.ParseCLRInt64ZhCN(value)
	}
	model.ReShow, err = parse("tb_source", 0)
	if err != nil {
		return nil, err
	}
	model.SendMoney, err = parse("tb_sendmoney", 0)
	if err != nil {
		return nil, err
	}
	model.BookClassID, err = parse("ddl_type", model.BookClassID)
	if err != nil {
		return nil, err
	}
	model.SmallType, err = parse("ddl_subtype", model.SmallType)
	if err != nil {
		return nil, err
	}
	model.BookContent, err = filter(legacy.TextFromString(form["FreeTextBox1"]))
	if err != nil {
		return nil, err
	}
	model.BookContent, err = auth.AdminLayoutURLtoWAP(model.BookContent)
	if err != nil {
		return nil, err
	}
	model.BookContent = model.BookContent.Replace("&amp;amp;", "&amp;")
	model.BookDate, err = legacy.CLRBusinessDateTime(now(), 0)
	if err != nil {
		return nil, err
	}
	model.ReDate, err = legacy.CLRBusinessDateTime(now(), 0)
	if err != nil {
		return nil, err
	}
	model.UserID = siteID
	return &model, nil
}

func (f LegacyFlow) serveAdminForumEditWithBackend(ctx context.Context, r *http.Request, backend adminForumEditBackend) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	siteText, _ := page.session.GetString("Cache:SiteId")
	userText, _ := page.session.GetString("Cache:UserID")
	level, _ := page.session.GetString("Cache:ManagerLvl")
	siteID, siteErr := legacy.ParseInt64(siteText)
	userID, userErr := legacy.ParseInt64(userText)
	if siteErr != nil || userErr != nil || siteID <= 0 || userID <= 0 || level == "" {
		return page.redirect("/admin/login.html"), nil
	}
	view := render.AdminForumEditPage{SiteID: strconv.FormatInt(siteID, 10)}
	respond := func(status int) Response {
		response := page.htmlResponse(render.AdminForumEdit(view))
		response.Status = status
		return response
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		view.Error = "仅支持 GET 和 POST。"
		return respond(http.StatusMethodNotAllowed), nil
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("bookid"), 10, 64)
	if err != nil || id <= 0 {
		view.Error = "本批只支持编辑已有帖子，请提供有效 bookid；新建入口未接入。"
		return respond(http.StatusBadRequest), nil
	}
	view.BookID = strconv.FormatInt(id, 10)
	classes, err := backend.Classes(ctx, siteID)
	if err != nil {
		return Response{}, err
	}
	for _, c := range classes {
		if adminForumManager(userText, level, c.Admin) {
			view.Classes = append(view.Classes, c)
		}
	}
	if len(view.Classes) == 0 {
		view.Error = "无权管理当前网站的论坛。"
		return respond(http.StatusForbidden), nil
	}
	current, err := backend.Model(ctx, siteID, id)
	if err != nil {
		return Response{}, err
	}
	if current == nil || current.ID != id || current.UserID != siteID {
		view.Error = "帖子不存在于当前网站。"
		return respond(http.StatusNotFound), nil
	}
	authorized := func(classID int64) bool {
		for _, c := range view.Classes {
			if c.ID == classID {
				return true
			}
		}
		return false
	}
	if !authorized(current.BookClassID) {
		view.Error = "无权编辑该论坛帖子。"
		return respond(http.StatusForbidden), nil
	}
	view.Model = current
	token, _ := page.session.GetString("AdminForumEdit:CSRF")
	if token == "" {
		var data [32]byte
		if _, err = rand.Read(data[:]); err != nil {
			return Response{}, err
		}
		token = hex.EncodeToString(data[:])
		if !page.session.SetString("AdminForumEdit:CSRF", token) {
			return Response{}, ErrCompatibilityPending
		}
	}
	view.Token = token
	if r.Method == http.MethodGet {
		return respond(http.StatusOK), nil
	}
	if subtle.ConstantTimeCompare([]byte(page.values.Form.Get("csrf").String()), []byte(token)) != 1 {
		view.Error = "表单已失效，请重新读取。"
		return respond(http.StatusForbidden), nil
	}
	if page.values.Form.Get("action").String() != "save" {
		view.Error = "无法识别的保存操作。"
		return respond(http.StatusBadRequest), nil
	}
	if page.values.Form.Get("ddl_systype").String() != "" {
		view.Error = "加入论坛资源库尚未接入，此次未保存。"
		return respond(http.StatusBadRequest), nil
	}
	form := map[string]string{}
	for _, name := range []string{"tb_title", "tb_author", "tb_source", "tb_sendmoney", "ddl_type", "ddl_subtype", "FreeTextBox1"} {
		value := page.values.Form.Get(name)
		if value == nil {
			view.Error = "表单字段不完整，请重新读取。"
			return respond(http.StatusBadRequest), nil
		}
		form[name] = value.String()
	}
	view.RawForm = form
	if f.WAPSettings == nil {
		return Response{}, ErrCompatibilityPending
	}
	nickname, _ := page.session.GetString("Cache:NickName")
	model, err := adminForumEditModel(current, siteID, nickname, form, f.WAPSettings.GetAppString, f.clock)
	if err != nil {
		view.Error = "标题、正文或数字参数转换失败，此次未保存。"
		return respond(http.StatusBadRequest), nil
	}
	if !authorized(model.BookClassID) {
		view.Error = "无权把帖子保存到所选栏目。"
		return respond(http.StatusForbidden), nil
	}
	changed, saveErr := backend.Save(ctx, repository.AdminForumEditExpected{SiteID: siteID, ID: id, ClassID: current.BookClassID}, model)
	var partial *repository.AdminForumPartialError
	if saveErr != nil {
		if errors.Is(saveErr, repository.ErrAdminForumState) {
			view.Error = "帖子栏目或状态已变化，请重新读取后再编辑。"
			return respond(http.StatusConflict), nil
		}
		if !errors.As(saveErr, &partial) {
			view.Error = "保存失败，未确认写入成功，请重新读取。"
			return respond(http.StatusInternalServerError), nil
		}
	}
	if !changed && saveErr == nil {
		view.Error = "未确认帖子已保存，请重新读取。"
		return respond(http.StatusConflict), nil
	}
	fresh, readErr := backend.Model(ctx, siteID, id)
	if readErr != nil || fresh == nil || fresh.UserID != siteID || fresh.ID != id {
		view.RawForm = nil
		view.Model = nil
		view.Error = "保存命令已执行，但重新读取失败；不要直接重试。"
		return respond(http.StatusInternalServerError), nil
	}
	if !authorized(fresh.BookClassID) {
		view.Model = nil
		view.RawForm = nil
		view.Error = "保存后帖子栏目权限已变化，请返回列表。"
		return respond(http.StatusConflict), nil
	}
	view.Model, view.RawForm = fresh, nil
	if partial != nil {
		view.Error = "保存命令已执行，但影响行数不明，可能已经写入；已重新读取，请核对后再操作。"
		return respond(http.StatusInternalServerError), nil
	}
	view.Message = "保存成功，已从数据库重新读取。"
	return respond(http.StatusOK), nil
}
