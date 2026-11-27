package render

import (
	"html/template"
	"strings"
)

type AdminNativeDomainPage struct {
	SiteID, Domain, RealPath, ServerIP, Token string
	Message, Error, Version                   string
	Loaded, ShowForm, Enabled                 bool
}

func NativeAdminDomain(p AdminNativeDomainPage) string {
	var out strings.Builder
	if err := nativeAdminDomainTemplate.Execute(&out, p); err != nil {
		return "<!doctype html><html><body>Unable to render domain settings.</body></html>"
	}
	return out.String()
}

var nativeAdminDomainTemplate = template.Must(template.New("native-admin-domain").Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>网站域名绑定设置</title><link rel="stylesheet" href="/Template/default/default.css"><link rel="stylesheet" href="/Template/unified/kelin-compact.css?v=20261115-compact-go-v3">
<style>html,body{margin:0;padding:0}.native-domain{width:100%;overflow-wrap:anywhere}.native-domain input[type=text]{max-width:100%;box-sizing:border-box;height:32px}.native-domain input[type=submit]{height:32px}.native-domain .error{color:#a31414}</style>
</head><body><main class="native-domain" data-siteid="{{.SiteID}}" data-real-path="{{.RealPath}}" data-binding-enabled="{{.Enabled}}"><div class="subtitle">网站域名绑定设置</div>
{{if .Error}}<div class="tip error" role="alert">{{.Error}}</div>{{end}}{{if .Message}}<div class="tip" role="status"><b>{{.Message}}</b></div>{{end}}
{{if .Loaded}}{{if .ShowForm}}<div class="content"><form name="f" method="post" action="/admin/domain.html" accept-charset="utf-8"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="action" value="gomod">
<label for="domain">我的域名：</label><br><input type="text" id="domain" name="domain" value="{{.Domain}}" autocomplete="off"><br><input type="submit" name="submit" value="确 定"><br></form></div>
<div class="tip">说明:将我的域名解析IP至 {{.ServerIP}}后提交绑定并联系管理员微信:JX980603添加</div>
{{else}}<div class="content">说明:将我的域名解析IP至 {{.ServerIP}}，然后登录空间管理后台，绑定域名。<br></div>{{end}}{{end}}
<div class="btBox"><div class="bt1"><a href="/admin/sitebasetree.html" target="main">返回上级</a></div></div>
</main></body></html>`))
