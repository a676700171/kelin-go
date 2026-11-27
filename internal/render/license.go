package render

import (
	"bytes"
	_ "embed"
	"html/template"
	"strings"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

//go:embed assets/license.html
var licenseHTML string
var licenseTemplate = template.Must(template.New("license").Funcs(template.FuncMap{
	"licenseTime": func(unix int64) string {
		if unix == 0 {
			return "永久"
		}
		return time.Unix(unix, 0).In(legacy.Shanghai()).Format("2006-01-02 15:04:05")
	},
	"features": func(features []string) string { return strings.Join(features, ", ") },
}).Parse(licenseHTML))

type LicensePage struct {
	Message, Error, Token, SiteID, SID, ActionURL, MobileURL, OfficialDomain, OfficialURL string
	Mobile                                                                                bool
	Self                                                                                  SelfLicensePage
}

type SelfLicensePage struct {
	Enabled, CanIssue, Active                                                 bool
	KeyID, PublicKey, Host, Status, RequestID, PageURL, NextURL, PreviousURL  string
	Claims                                                                    licensing.SelfClaims
	Records                                                                   []licensing.SelfRecordView
	Total, Page                                                               int
	IssueDomain, IssueSite, IssueVersion, IssueFeatures, IssueDate, IssueNote string
	Permanent                                                                 bool
}

func License(p LicensePage) string {
	var out bytes.Buffer
	if err := licenseTemplate.Execute(&out, p); err != nil {
		panic(err)
	}
	return out.String()
}

func LicensePassword(action, siteID, sid, message string) string {
	var out bytes.Buffer
	if err := licensePasswordTemplate.Execute(&out, struct{ Action, SiteID, SID, Message string }{action, siteID, sid, message}); err != nil {
		panic(err)
	}
	return out.String()
}

var licensePasswordTemplate = template.Must(template.New("password").Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>后台密码核对</title></head><body><h2>后台密码核对</h2><p>{{.Message}}</p><form action="{{.Action}}" method="post"><input type="hidden" name="siteid" value="{{.SiteID}}"><input type="hidden" name="sid" value="{{.SID}}"><label>管理员密码 <input type="password" name="needpassword" autocomplete="current-password" required></label><button type="submit">核对并进入</button></form><p><a href="/Admin/LicenseManage.aspx">返回电脑版授权管理</a></p></body></html>`))

func LicenseWML(p LicensePage) string {
	var out bytes.Buffer
	if err := licenseWMLTemplate.Execute(&out, p); err != nil {
		panic(err)
	}
	return out.String()
}

func LicensePasswordWML(siteID, sid, message string) string {
	var out bytes.Buffer
	if err := licensePasswordWMLTemplate.Execute(&out, struct{ SiteID, SID, Message string }{siteID, sid, message}); err != nil {
		panic(err)
	}
	return out.String()
}

var licensePasswordWMLTemplate = template.Must(template.New("passwordwml").Parse(`<?xml version="1.0" encoding="utf-8"?><!DOCTYPE wml PUBLIC "-//WAPFORUM//DTD WML 1.1//EN" "http://www.wapforum.org/DTD/wml_1.1.xml"><wml><card id="auth" title="后台密码核对"><p>{{.Message}}<br/><input type="password" name="needpassword"/><anchor>核对并进入<go href="/Admin/ModifyDomainREG.aspx" method="post" accept-charset="utf-8"><postfield name="siteid" value="{{.SiteID}}"/><postfield name="sid" value="{{.SID}}"/><postfield name="needpassword" value="$(needpassword)"/></go></anchor></p></card></wml>`))

var licenseWMLTemplate = template.Must(template.New("licensewml").Funcs(template.FuncMap{"licenseTime": func(unix int64) string {
	if unix == 0 {
		return "永久"
	}
	return time.Unix(unix, 0).In(legacy.Shanghai()).Format("2006-01-02 15:04:05")
}}).Parse(`<?xml version="1.0" encoding="utf-8"?><!DOCTYPE wml PUBLIC "-//WAPFORUM//DTD WML 1.1//EN" "http://www.wapforum.org/DTD/wml_1.1.xml"><wml><card id="license" title="自有授权码管理"><p>{{.Message}}{{.Error}}<br/>官方站点：<a href="{{.OfficialURL}}">{{.OfficialDomain}}</a><br/>当前状态：{{.Self.Status}}<br/>站点ID：{{.SiteID}}<br/>访问域名：{{.Self.Host}}<br/>{{if .Self.Active}}授权编号：{{.Self.Claims.ID}}<br/>版本：{{.Self.Claims.Version}}<br/>到期时间：{{licenseTime .Self.Claims.ExpiresAt}}<br/>{{end}}自有授权码：<input type="text" name="self_code"/><br/><anchor>校验并激活<go href="{{.ActionURL}}" method="post" accept-charset="utf-8"><postfield name="action" value="activate-self"/><postfield name="csrf" value="{{.Token}}"/><postfield name="siteid" value="{{.SiteID}}"/><postfield name="sid" value="{{.SID}}"/><postfield name="self_code" value="$(self_code)"/></go></anchor><br/>{{if .Self.Active}}<anchor>确认停用自有授权<go href="{{.ActionURL}}" method="post" accept-charset="utf-8"><postfield name="action" value="deactivate-self"/><postfield name="confirm" value="yes"/><postfield name="csrf" value="{{.Token}}"/><postfield name="siteid" value="{{.SiteID}}"/><postfield name="sid" value="{{.SID}}"/></go></anchor><br/>{{end}}<a href="/Admin/LicenseManage.aspx">完整签发和分发管理</a></p></card></wml>`))
