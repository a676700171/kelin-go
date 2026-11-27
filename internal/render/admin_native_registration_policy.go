package render

import (
	"fmt"
	"html/template"
	"strings"
)

type AdminNativeRegistrationPolicyPage struct {
	SiteID, Token, Revision, Remark, Message, Error, Pending string
	IsClose                                                  int64
	Loaded, ReadOnly                                         bool
	PasswordRequired                                         bool
}

type nativeAdminRegistrationPolicyView struct {
	AdminNativeRegistrationPolicyPage
	ModeLabel, FormUnavailable string
	CanSave, ShowMessage       bool
}

// The controller supplies authenticated state and confirmed result text.
// This renderer neither loads SMS secrets nor implements registration flows.
func NativeAdminRegistrationPolicy(p AdminNativeRegistrationPolicyPage) string {
	view := nativeAdminRegistrationPolicyView{AdminNativeRegistrationPolicyPage: p}
	labels := [...]string{
		"0_只开手动注册", "1_只开短信注册", "2_关闭所有注册",
		"3_显示短信注册和手动注册", "4_只开手动注册+邀请码验证",
		"5_只开手动注册+邮件验证",
	}
	validMode := p.IsClose >= 0 && p.IsClose < int64(len(labels))
	if validMode {
		view.ModeLabel = labels[p.IsClose]
	} else {
		view.ModeLabel = fmt.Sprintf("未识别的注册模式（%d）", p.IsClose)
	}
	view.ShowMessage = p.Loaded && p.Message != "" && p.Error == "" && p.Pending == ""
	view.CanSave = p.Loaded && !p.ReadOnly && !p.PasswordRequired && p.Pending == "" && validMode && p.Token != "" && p.Revision != ""
	if p.Loaded && !p.ReadOnly && p.Pending == "" {
		if !validMode {
			view.FormUnavailable = "当前存储模式不在 0 到 5 的范围内；本页只展示现有内容，不擅自改为默认模式。"
		} else if p.Token == "" {
			view.FormUnavailable = "未取得有效表单令牌，暂不能保存；请重新读取本页。"
		} else if p.Revision == "" {
			view.FormUnavailable = "未取得配置版本，暂不能保存；请重新读取本页。"
		}
	}
	var out strings.Builder
	if err := nativeAdminRegistrationPolicyTemplate.Execute(&out, view); err != nil {
		return "<!doctype html><html><body>Unable to render registration settings.</body></html>"
	}
	return out.String()
}

var nativeAdminRegistrationPolicyTemplate = template.Must(template.New("native-admin-registration-policy").Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>注册开关设置</title><link rel="stylesheet" href="/Template/default/default.css"><link rel="stylesheet" href="/Template/unified/kelin-compact.css?v=20261115-compact-go-v3">
<style>html,body{margin:0;padding:0}.native-registration-settings{width:100%;overflow-wrap:anywhere}.native-registration-settings select,.native-registration-settings input:not([type=hidden]){max-width:100%;box-sizing:border-box;height:32px}.native-registration-settings .stored-remark{white-space:pre-wrap}.native-registration-settings .error{color:#a31414}.native-registration-settings .pending{color:#765200}</style>
</head><body><main class="native-registration-settings" data-siteid="{{.SiteID}}"><div class="subtitle">注册开关设置</div>
{{if .Error}}<div class="tip error" role="alert">{{.Error}}</div>{{end}}{{if .Pending}}<div class="tip pending" role="status">{{.Pending}}</div>{{end}}{{if .ShowMessage}}<div class="tip" role="status"><b>{{.Message}}</b></div>{{end}}
{{if .PasswordRequired}}{{if .Token}}<div class="content"><form name="go" method="post" action="/admin/sms_close.html" accept-charset="utf-8"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="action" value="authorize"><label for="needpassword">输入密码:</label><br><input id="needpassword" name="needpassword" type="password" autocomplete="current-password" required><br><input type="submit" value="确定"></form></div>{{end}}{{end}}
{{if .Loaded}}<div class="content">
{{if .ReadOnly}}<div class="tip pending">当前配置只读；本页不提供保存操作。</div>{{end}}{{if .FormUnavailable}}<div class="tip pending" role="status">{{.FormUnavailable}}</div>{{end}}
{{if .CanSave}}<form name="f" method="post" action="/admin/sms_close.html" accept-charset="utf-8"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Revision}}"><input type="hidden" name="action" value="edit">
<label for="isclose">是否开启：</label><br><select id="isclose" name="isclose"><option value="{{.IsClose}}" selected>{{.IsClose}}</option>
<option value="0">0_只开手动注册</option>
<option value="1">1_只开短信注册</option>
<option value="2">2_关闭所有注册</option>
<option value="3">3_显示短信注册和手动注册</option>
<option value="4">4_只开手动注册+邀请码验证</option>
<option value="5">5_只开手动注册+邮件验证</option></select><br>
<label for="remark">详细说明：</label><br><input type="text" id="remark" name="remark" value="{{.Remark}}"><br>
<input type="submit" name="submit" value="确 定"><br></form>
{{else}}是否开启：<br>{{.ModeLabel}}<br>详细说明：<br><span class="stored-remark">{{.Remark}}</span><br>{{end}}
<br>说明：如果关闭网站注册请选 2 ，并写上关闭注册说明！<br></div>
{{else}}{{if not .Pending}}<div class="tip pending" role="status">尚未读取注册配置；未展示默认配置或保存操作。</div>{{end}}{{end}}
<div class="btBox"><div class="bt1"><a href="/admin/sitebasetree.html" target="main">返回上级</a></div></div>
</main></body></html>`))
