package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func adminUserAddTargetSite(source int64, level, proposed string) (int64, error) {
	if source <= 0 || level != "00" && level != "01" {
		return 0, ErrCompatibilityPending
	}
	if level != "00" || proposed == "" {
		return source, nil
	}
	id, valid := legacy.ParseNumeric(proposed)
	if !valid || id <= 0 {
		return 0, ErrCompatibilityPending
	}
	return id, nil
}

func adminUserAddRequiredAndCaptcha(fields map[string]string, image bool, savedCode string, hasSavedCode bool) string {
	for _, name := range []string{"tousername", "tonickname", "topassword", "toemail", "codecheck"} {
		if len(legacy.TextFromString(fields[name]).Trim()) == 0 {
			return "NULL"
		}
	}
	if image {
		if !hasSavedCode || fields["codecheck"] != savedCode {
			return "CHECKERR"
		}
	} else {
		code := legacy.TextFromString(fields["codechecks"])
		if len(code) < 4 || fields["codecheck"] != code[:4].String() {
			return "CHECKERR"
		}
	}
	return ""
}

func adminUserAddNameValidation(username string, policy repository.RegistrationConfig) string {
	if policy.MinimumUsernameSize > 0 && int64(len(legacy.TextFromString(username))) < policy.MinimumUsernameSize {
		return "MAXLEN"
	}
	if !legacyUsername(username) {
		return "NOTENORNUM"
	}
	if strings.Contains("|"+policy.UsernameFilter+"|", "|"+username+"|") {
		return "HASEXISTUSERNAME"
	}
	return ""
}

func adminUserAddMessage(info string) string {
	switch info {
	case "NULL":
		return "请填写用户名、昵称、密码、Email 和验证码。"
	case "CHECKERR":
		return "验证码错误，请重新输入。"
	case "MAXLEN":
		return "用户名长度不足。"
	case "NOTENORNUM":
		return "用户名只能使用英文字母和数字。"
	case "HASEXISTUSERNAME":
		return "用户名已存在或不可使用。"
	case "HASEXISTNICKNAME":
		return "本站昵称已存在。"
	case "OK":
		return "新增会员成功。"
	}
	return ""
}

func (f LegacyFlow) adminUserAddWAPFilter() (legacy.InputFilter, bool, error) {
	if f.WAPSettings == nil {
		return legacy.InputFilter{}, false, ErrCompatibilityPending
	}
	get := func(key string) (string, error) {
		value, err := f.WAPSettings.GetAppString(legacy.TextFromString(key))
		return value.String(), err
	}
	patterns, err := get("KL_In")
	if err != nil {
		return legacy.InputFilter{}, false, err
	}
	all, err := get("KL_Filter_All")
	if err != nil {
		return legacy.InputFilter{}, false, err
	}
	check, err := get("KL_RegUser_CheckCode")
	if err != nil {
		return legacy.InputFilter{}, false, err
	}
	return legacy.InputFilter{KLIn: patterns, KLFilterAll: all, HasSite: true, Manager: true}, check == "1", nil
}

// Original UserManage opens admin_wapregsite, which redirects non-super
// managers to ordinary registration. Do not create a fictional UserAdd URL.
func (f LegacyFlow) ServeAdminWapRegSite(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminUserManagementPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	site, _, level, err := adminUserGate(page)
	if err != nil {
		return Response{}, err
	}
	if level != "00" && level != "01" {
		return adminUserDenied(page, r, "01"), nil
	}
	sid := adminUserSession(page, "Cache:SID")
	if level != "00" {
		q := url.Values{"siteid": {strconv.FormatInt(site, 10)}, "sid": {sid}}
		return page.redirect("/Admin/admin_wapreg.html?" + q.Encode()), nil
	}
	if r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	return page.htmlResponse(render.AdminUserAddSiteEntry(site, sid)), nil
}

func (f LegacyFlow) ServeAdminWapReg(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.Sessions == nil {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminUserManagementPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	cachedSite, actor, level, err := adminUserGate(page)
	if err != nil {
		return Response{}, err
	}
	if level != "00" && level != "01" {
		return adminUserDenied(page, r, "01"), nil
	}
	token, err := adminCSRFToken(page, "AdminUserAdd:CSRF")
	if err != nil {
		return Response{}, err
	}
	if r.Method == http.MethodPost && !adminCSRFValid(page, token) {
		return adminCSRFRejected(page), nil
	}
	liveActor, err := f.Users.AdminManagedUser(ctx, actor)
	if err != nil {
		return Response{}, err
	}
	if liveActor == nil || liveActor.Values["managerlvl"] != level || liveActor.Values["LockUser"] == "1" || level != "00" && liveActor.SiteID != cachedSite {
		return adminUserDenied(page, r, "01"), nil
	}
	source := cachedSite
	if text := page.values.RawValue("siteid").String(); text != "" {
		id, valid := legacy.ParseNumeric(text)
		if !valid || id <= 0 {
			return Response{}, ErrCompatibilityPending
		}
		if level != "00" && id != cachedSite {
			return adminUserDenied(page, r, "06"), nil
		}
		source = id
	}
	site, err := f.Users.GetSiteInfo(ctx, source, f.clock())
	if err != nil {
		return Response{}, err
	}
	if site == nil {
		return Response{}, ErrCompatibilityPending
	}
	policy, err := f.Users.GetRegistrationConfig(ctx, source)
	if err != nil {
		return Response{}, err
	}
	filter, image, err := f.adminUserAddWAPFilter()
	if err != nil {
		return Response{}, err
	}
	random, err := f.newDefaultRandom()
	if err != nil {
		return Response{}, err
	}
	number, err := random.NextRange(5000, 99999)
	if err != nil {
		return Response{}, err
	}
	p := render.AdminUserAddPage{Token: token, SourceSiteID: source, TargetSiteID: source, Super: level == "00", ImageCaptcha: image, SID: adminUserSession(page, "Cache:SID"), R: strconv.Itoa(number), Fields: map[string]string{"tosex": "0"}}
	action, err := page.values.GetRequestValue("action", filter, false)
	if err != nil {
		return Response{}, err
	}
	if action.String() == "" {
		return page.htmlResponse(render.AdminUserAdd(p)), nil
	}
	if action.String() != "goadd" || r.Method != http.MethodPost {
		return Response{}, ErrCompatibilityPending
	}
	fields := map[string]string{}
	for _, name := range []string{"tousername", "tonickname", "topassword", "tomobile", "tosex", "toemail", "tositeid", "codecheck", "codechecks"} {
		value, e := page.values.GetRequestValue(name, filter, false)
		if e != nil {
			return Response{}, e
		}
		fields[name] = value.String()
		if name != "topassword" {
			p.Fields[name] = page.values.RawValue(name).String()
		}
	}
	target, err := adminUserAddTargetSite(source, level, fields["tositeid"])
	if err != nil {
		return Response{}, err
	}
	p.TargetSiteID = target
	check, hasCheck := page.session.GetString("CheckCode")
	p.Info = adminUserAddRequiredAndCaptcha(fields, image, check, hasCheck)
	if p.Info == "" {
		p.Info = adminUserAddNameValidation(fields["tousername"], policy)
	}
	if p.Info != "" {
		p.Message = adminUserAddMessage(p.Info)
		return page.htmlResponse(render.AdminUserAdd(p)), nil
	}
	if fields["tosex"] != "0" && fields["tosex"] != "1" {
		p.Message = "性别资料格式错误。"
		return page.htmlResponse(render.AdminUserAdd(p)), nil
	}
	remark := "这家伙很懒，什么都没留下！"
	version := strings.Split(site.Version, "|")
	if len(version) > 29 && version[29] != "" {
		remark = version[29]
	}
	money := site.MailServerPassWord
	in := repository.RegistrationInput{SiteID: target, Username: fields["tousername"], Nickname: fields["tonickname"], Password: fields["topassword"], Mobile: fields["tomobile"], Sex: fields["tosex"], Email: fields["toemail"], IP: legacyIP(r), Remark: remark, InitialMoneyLiteral: &money, MaxPerPage: site.MaxPerPageContent}
	if referrer, exists := page.session.GetString("TJ"); exists {
		in.ReferrerLiteral = &referrer
	}
	result, writeErr := f.Users.RegisterAdminMember(ctx, in, site)
	p.Created = result.User
	if errors.Is(writeErr, repository.ErrAdminMemberUsernameExists) {
		p.Info = "HASEXISTUSERNAME"
	} else if errors.Is(writeErr, repository.ErrAdminMemberNicknameExists) {
		p.Info = "HASEXISTNICKNAME"
	} else if writeErr != nil {
		p.WriteAttempted = true
		if result.User != nil {
			p.Message = "会员已创建并读回，但后续欢迎 / 推荐写入失败，请勿重复提交。"
		} else if result.UserID > 0 {
			p.Message = "已获得新会员ID，但新状态未完整确认，请先查询，勿重复提交。"
		} else {
			p.Message = "新增写入失败或状态未确认，请先查询用户名后再决定重试。"
		}
		return page.htmlResponse(render.AdminUserAdd(p)), nil
	} else {
		p.Info = "OK"
	}
	p.Message = adminUserAddMessage(p.Info)
	if p.Info == "OK" {
		title, content := registrationEmail(in.Username, result.UserID, in.Password, site.SiteName, "http://"+r.Host+"/")
		if f.SendEmail == nil {
			p.EmailInfo = legacy.EmailClosed
		} else {
			p.EmailInfo = f.SendEmail(in.Email, in.Nickname, site.SiteName, title, content, false)
		}
	}
	return page.htmlResponse(render.AdminUserAdd(p)), nil
}
