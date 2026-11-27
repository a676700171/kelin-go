package frontend

import (
	"embed"
	"errors"
	"html/template"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
)

//go:embed templates/admin_user_modify.html templates/admin_user_add.html assets/admin_user_editors.css assets/admin_user_editors.js
var adminUserEditorFiles embed.FS

var adminUserModifyTemplate = template.Must(template.ParseFS(adminUserEditorFiles, "templates/admin_user_modify.html"))
var adminUserAddTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).ParseFS(adminUserEditorFiles, "templates/admin_user_add.html"))

type adminUserEditorRow struct {
	Name, Label, Value, Type, Hint string
	Width                          int
	Readonly                       bool
	Options                        []AdminUserEditorOption
}

type adminUserModifyTemplateData struct {
	AdminUserModifyView
	Basic, Card, Other []adminUserEditorRow
	CSSURL, JSURL      string
}

func adminEditorID(value string, zero bool) bool {
	n, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (n > 0 || zero && n == 0) && strconv.FormatInt(n, 10) == value
}

func adminEditorLink(raw, siteID string) error {
	if _, err := NativePageURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" || layoutURLHasLegacyTarget(raw) {
		return ErrNonNativeURL
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["siteid"]) != 1 || q.Get("siteid") != siteID {
		return errors.New("admin editor link changes site context")
	}
	for key, values := range q {
		if len(values) != 1 || strings.EqualFold(key, "sid") {
			return errors.New("admin editor link carries duplicate context or SID")
		}
	}
	return nil
}

func adminEditorText(values ...string) error {
	for _, value := range values {
		if !bookViewContentText(value) {
			return errors.New("admin editor text is invalid")
		}
	}
	return nil
}

func adminEditorRequired(values ...string) error {
	if err := adminEditorText(values...); err != nil {
		return err
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return errors.New("admin editor real display binding is missing")
		}
	}
	return nil
}

func editorRow(name, label, value string, width int, readonly bool, hint string) adminUserEditorRow {
	return adminUserEditorRow{Name: name, Label: label, Value: value, Type: "text", Width: width, Readonly: readonly, Hint: hint}
}

func editorSelect(name, label, value string, options []AdminUserEditorOption) adminUserEditorRow {
	return adminUserEditorRow{Name: name, Label: label, Value: value, Type: "select", Options: append([]AdminUserEditorOption(nil), options...)}
}

func adminUserModifyRows(view AdminUserModifyView) (basic, card, other []adminUserEditorRow) {
	f := view.Fields
	basic = []adminUserEditorRow{
		editorRow("tb_userid", "用户ID：", f.UserID, 145, true, ""),
		editorRow("tb_username", "用户名：", f.Username, 145, true, ""),
		editorRow("tb_nickname", "昵称：", f.Nickname, 145, false, ""),
		{Name: "tb_password", Label: "重置密码：", Type: "password", Width: 145},
		{Name: "tb_repw", Label: "密码确认：", Type: "password", Width: 145},
		editorSelect("ddl_right", "权限级别：", f.Role, []AdminUserEditorOption{{"00", "00_超级管理员"}, {"01", "01_站长"}, {"03", "03_总编辑"}, {"04", "04_总版主"}, {"02", "02_普通"}}),
		editorSelect("ddl_subtype", "会员身份：", f.Identity, view.Identities),
		editorRow("tb_rmb", "RMB￥：", f.RMB, 70, true, " (返回上页有【增减|日志】按钮)"),
		editorRow("tb_money", "虚拟币：", f.Money, 70, true, " (返回上页有【增减|日志】按钮)"),
		editorRow("tb_expr", "经验值：", f.Experience, 70, false, ""),
		editorRow("tb_mybankmoney", "银行存款：", f.BankMoney, 70, false, ""),
		editorRow("tb_moneyname", "勋章：", f.Medals, 118, false, "(1.gif|2.gif|....WAP上【我的地盘】->【奖罚勋章】中查看)"),
		editorSelect("ddl_sex", "性别：", f.Sex, []AdminUserEditorOption{{"1", "男"}, {"0", "女"}}),
		editorRow("tb_age", "年龄：", f.Age, 67, false, ""),
		editorRow("tb_shenggao", "身高：", f.Height, 67, false, "cm"),
		editorRow("tb_tizhong", "体重：", f.Weight, 67, false, "Kg"),
		editorRow("tb_xingzuo", "星座：", f.Constellation, 68, false, ""),
		editorRow("tb_aihao", "爱好：", f.Hobby, 69, false, ""),
		editorSelect("ddl_fenfuo", "婚否：", f.MaritalStatus, []AdminUserEditorOption{{"已婚", "已婚"}, {"未婚", "未婚"}, {" ", " "}}),
		editorRow("tb_city", "城市：", f.City, 133, false, ""),
		editorRow("tb_qq", "QQ：", f.QQ, 133, false, ""),
		editorRow("tb_remark", "个性签名：", f.Remark, 364, false, ""),
		editorRow("tb_MailServerUserName", "手机型号：", f.PhoneModel, 134, false, " (不用填写WAP界面选择自动保存)"),
	}
	card = []adminUserEditorRow{
		editorRow("tb_ltd", "公司全名：", f.Company, 237, false, ""),
		editorRow("tb_realname", "用户姓名：", f.RealName, 133, false, "(输入真实姓名后方可在名片搜索中搜索)"),
		editorRow("tb_zhiye", "职务/称谓：", f.Occupation, 134, false, ""),
		editorRow("tb_tel", "电话号码：", f.Telephone, 134, false, ""),
		editorRow("tb_mobile", "手机号码：", f.Mobile, 133, false, ""),
		editorRow("tb_email", "电子邮箱：", f.Email, 190, false, ""),
		editorRow("tb_website", "网址：", f.Website, 237, false, ""),
		editorRow("tb_address", "公司地址：", f.Address, 309, false, ""),
		editorRow("tb_postcode", "邮政编码：", f.PostalCode, 73, false, ""),
		{Name: "tb_sale", Label: "经营范围：", Value: f.BusinessScope, Type: "textarea", Width: 500},
		editorRow("tb_id", "身份证号码：", f.IdentityNumber, 190, false, "（保密）"),
		editorRow("tb_bank", "开户银行：", f.Bank, 237, false, "（保密）"),
		editorRow("tb_account", "银行帐号/卡号：", f.BankAccount, 191, false, "（保密）"),
	}
	other = []adminUserEditorRow{
		{Name: "lb_regtime", Label: "注册时间：", Value: f.RegisteredAt, Type: "label"},
		{Name: "lb_lastlogintime", Label: "最后登录时间：", Value: f.LastLoginAt, Type: "label"},
		{Name: "lb_loginIP", Label: "最后登录IP：", Value: f.LastLoginIP, Type: "label"},
		editorRow("tb_logintimes", "积时（秒）：", f.LoginSeconds, 83, false, "(秒)"),
		editorSelect("ddl_LockUser", "用户状态：", f.LockState, []AdminUserEditorOption{{"0", "正常"}, {"1", "锁定"}}),
	}
	return
}

func RenderAdminUserModify(w io.Writer, view AdminUserModifyView) error {
	if view.ShowAlert && strings.TrimSpace(view.Message) == "" {
		return errors.New("admin modify original alert lacks its real message")
	}
	if !adminEditorID(view.SiteID, false) || !adminEditorID(view.ClassID, true) || !adminEditorID(view.Fields.UserID, false) {
		return errors.New("admin modify page target context is invalid")
	}
	if view.UpdateMode != "" && view.UpdateMode != "myinfo" {
		return errors.New("admin modify update mode is unknown")
	}
	if err := adminEditorRequired(view.CSRF, view.RenameURL, view.IdentityManagementURL, view.ExecutionMilliseconds); err != nil {
		return err
	}
	for _, raw := range []string{view.RenameURL, view.IdentityManagementURL} {
		if err := adminEditorLink(raw, view.SiteID); err != nil {
			return err
		}
	}
	if err := adminEditorText(view.Message, view.Fields.AccessExpiry, view.Fields.ChangeDate); err != nil {
		return err
	}
	ms, err := strconv.ParseFloat(view.ExecutionMilliseconds, 64)
	if err != nil || math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 || strings.ContainsAny(view.ExecutionMilliseconds, "eE") || ms > 1e12 {
		return errors.New("admin modify elapsed time is not a real finite display")
	}
	if len(view.Identities) == 0 {
		return errors.New("admin modify identity options are missing")
	}
	seen := map[string]bool{}
	for i, option := range view.Identities {
		if !adminEditorID(option.Value, true) || seen[option.Value] {
			return errors.New("admin modify identity options are duplicated or invalid")
		}
		if err := adminEditorRequired(option.Label); err != nil {
			return err
		}
		if option.Value == "0" && (i != len(view.Identities)-1 || option.Label != "0_普通会员") {
			return errors.New("admin modify ordinary identity must be last")
		}
		seen[option.Value] = true
	}
	if !seen["0"] || !seen[view.Fields.Identity] {
		return errors.New("admin modify selected identity lacks a real option")
	}
	basic, card, other := adminUserModifyRows(view)
	for _, group := range [][]adminUserEditorRow{basic, card, other} {
		for _, row := range group {
			if err := adminEditorText(row.Value); err != nil {
				return err
			}
			if row.Type == "select" {
				found := false
				for _, option := range row.Options {
					found = found || option.Value == row.Value
				}
				if !found {
					return errors.New("admin modify selected option is unknown")
				}
			}
		}
	}
	data := adminUserModifyTemplateData{view, basic, card, other, AdminUserEditorsCSSPath + "?v=" + AdminUserEditorsVersion, AdminUserEditorsJSPath + "?v=" + AdminUserEditorsVersion}
	var body layoutBuffer
	if err := adminUserModifyTemplate.Execute(&body, data); err != nil {
		return err
	}
	_, err = w.Write(body.Bytes())
	return err
}

func ValidateAdminUserModifyView(view AdminUserModifyView) error {
	return RenderAdminUserModify(io.Discard, view)
}

type adminUserAddTemplateData struct {
	AdminUserAddView
	Layout  pageLayout
	Message string
	Labels  map[string]string
}

func adminUserAddLabels(lang string) map[string]string {
	labels := map[string]string{"Title": "注册普通会员", "SiteID": "所在网站ID", "Username": "用户名或手机号码", "Nickname": "昵称", "Password": "密码", "Email": "邮箱(很重要取回密码)", "Sex": "性别", "Captcha": "验证码", "Submit": "提 交 注 册"}
	if lang == "2" {
		labels = map[string]string{"Title": "Reg", "SiteID": "siteID", "Username": "username or mobile", "Nickname": "nickname", "Password": "password", "Email": "email", "Sex": "sex ", "Captcha": "code check", "Submit": "reg submit"}
	}
	return labels
}

func adminUserAddMessage(view AdminUserAddView) (string, error) {
	if adminUserAddPasswordOutcome(view.Outcome) {
		labels := adminUserAddPasswordLabels(view.Lang)
		if view.Outcome == AdminUserAddPasswordRejected {
			return labels["Rejected"], nil
		}
		return labels["Required"], nil
	}
	if view.Lang == "2" {
		switch view.Outcome {
		case AdminUserAddRequired:
			return "not null!", nil
		case AdminUserAddCaptchaError:
			return "checkcode error!", nil
		case AdminUserAddUsernameFormat:
			return "username need en or num!", nil
		case AdminUserAddUsernameLength:
			if !adminEditorID(view.MinimumUsernameLength, true) {
				return "", errors.New("admin add username length is missing")
			}
			return "username to more than " + view.MinimumUsernameLength + " words!", nil
		case AdminUserAddUsernameExists:
			return "username exist!", nil
		case AdminUserAddNicknameExists:
			return "nickname exist!", nil
		}
	}
	switch view.Outcome {
	case AdminUserAddForm, AdminUserAddCreated:
		return "", nil
	case AdminUserAddWaiting:
		if !adminEditorID(view.WaitingSeconds, true) {
			return "", errors.New("admin add waiting interval is missing")
		}
		return "请再过" + view.WaitingSeconds + "秒后操作！", nil
	case AdminUserAddRequired:
		return "所有项不能为空！", nil
	case AdminUserAddCaptchaError:
		if view.Lang == "1" {
			return "校验码错误！", nil
		}
		return "校验码错误！(如果一直这样请联系管理员启用文本数字)", nil
	case AdminUserAddUsernameFormat:
		return "用户名只能是英文或数字！", nil
	case AdminUserAddUsernameLength:
		if !adminEditorID(view.MinimumUsernameLength, true) {
			return "", errors.New("admin add username length is missing")
		}
		return "用户名长度要大于" + view.MinimumUsernameLength + "位！", nil
	case AdminUserAddUsernameExists:
		return "用户名已存在！", nil
	case AdminUserAddNicknameExists:
		if view.Lang == "1" {
			return "昵称已存在2字！", nil
		}
		return "昵称已存在！", nil
	default:
		return "", errors.New("admin add outcome is unknown")
	}
}

func RenderAdminUserAdd(w io.Writer, source AdminUserAddView) error {
	view := source
	view.PageContext = ClonePageContext(source.PageContext)
	if !adminEditorID(view.SiteID, false) || !adminEditorID(view.ClassID, true) || view.SID != "" {
		return errors.New("admin add requires native cookie context without raw SID")
	}
	if view.Lang != "0" && view.Lang != "1" && view.Lang != "2" {
		return errors.New("admin add display language is unknown")
	}
	password := adminUserAddPasswordOutcome(view.Outcome)
	if password {
		prompt, err := adminUserAddPasswordPrepare(view)
		if err != nil {
			return err
		}
		view.PasswordPrompt = prompt
	} else if view.PasswordPrompt != nil {
		return errors.New("admin add non-password outcome carries a password prompt")
	}
	if err := adminEditorText(view.ErrorText); err != nil {
		return err
	}
	if view.RegisterOwnerURL != "" {
		if err := adminEditorLink(view.RegisterOwnerURL, view.SiteID); err != nil {
			return err
		}
	}
	message, err := adminUserAddMessage(view)
	if err != nil {
		return err
	}
	if password {
		// The password page must never carry a suspended registration form.
	} else if view.Outcome == AdminUserAddCreated {
		if view.Form != nil || view.Receipt == nil {
			return errors.New("admin add success requires one real write/mail receipt and no retry form")
		}
		r := *view.Receipt
		if !adminEditorID(r.UserID, false) {
			return errors.New("admin add receipt identity is invalid")
		}
		if err := adminEditorRequired(r.Username, r.CreatedPassword, r.Email, r.MailResult, r.SiteName, r.SiteURL); err != nil {
			return err
		}
		view.Receipt = &r
	} else {
		if view.Form == nil || view.Receipt != nil {
			return errors.New("admin add form outcome cannot claim a receipt")
		}
		f := *view.Form
		if err := adminEditorRequired(f.CSRF, f.Challenge); err != nil {
			return err
		}
		if err := adminEditorText(f.SiteID, f.Username, f.Nickname, f.Password, f.Email, f.Sex, f.VerificationCode, f.Referral, f.CaptchaText); err != nil {
			return err
		}
		if f.Sex != "0" && f.Sex != "1" {
			return errors.New("admin add selected sex is unknown")
		}
		if (f.CaptchaImage == nil) == (strings.TrimSpace(f.CaptchaText) == "") {
			return errors.New("admin add requires exactly one real captcha display")
		}
		if f.CaptchaImage != nil {
			img := *f.CaptchaImage
			if err := validateBookViewImage(img); err != nil {
				return err
			}
			f.CaptchaImage = &img
		}
		view.Form = &f
	}
	view.Stylesheets = append(view.Stylesheets, AdminUserEditorsCSSPath+"?v="+AdminUserEditorsVersion)
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	view.PageContext = public
	labels := adminUserAddLabels(view.Lang)
	if password {
		labels = adminUserAddPasswordLabels(view.Lang)
	}
	layout, err := newPageLayout(view.PageContext, labels["Title"])
	if err != nil {
		return err
	}
	data := adminUserAddTemplateData{view, layout, message, labels}
	return renderNativeLayout(w, adminUserAddTemplate, "admin_user_add.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func ValidateAdminUserAddView(view AdminUserAddView) error {
	return RenderAdminUserAdd(io.Discard, view)
}
