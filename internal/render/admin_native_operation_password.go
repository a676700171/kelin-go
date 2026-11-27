package render

import (
	"html/template"
	"strings"
)

// There is intentionally no password value or persisted configuration here.
type AdminNativeOperationPasswordPage struct {
	AvailableOnly                                bool
	Title, SiteID, Action, Token, Error, Pending string
}

func NativeAdminOperationPassword(p AdminNativeOperationPasswordPage) string {
	validAction := strings.HasPrefix(p.Action, "/admin/") && strings.HasSuffix(p.Action, ".html") && !strings.ContainsAny(p.Action, "\\?#\x00\r\n\t ") && !strings.Contains(p.Action, "//") && !strings.Contains(p.Action, "..")
	view := struct {
		AdminNativeOperationPasswordPage
		CanSubmit bool
	}{p, validAction && p.Token != "" && p.Pending == ""}
	var out strings.Builder
	if err := nativeAdminOperationPasswordTemplate.Execute(&out, view); err != nil {
		return "<!doctype html><html><body>Unable to render operation password.</body></html>"
	}
	return out.String()
}

var nativeAdminOperationPasswordTemplate = template.Must(template.New("native-admin-operation-password").Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}}</title>
<link rel="stylesheet" href="/Template/unified/kelin-compact.css?v=20261115-compact-go-v3"><style>body{margin:12px;font:14px Arial,sans-serif;color:#222}main{max-width:700px}h1{font-size:18px}label{display:block;margin-bottom:6px}input{max-width:100%;box-sizing:border-box}p{overflow-wrap:anywhere}.error{color:#a31414}.pending{color:#765200}</style></head>
<body><main><h1>{{.Title}}</h1><p>网站 ID：{{.SiteID}}</p><p>需要确认管理密码后才能读取和修改本页设置。</p>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}{{if .Pending}}<p class="pending" role="status">{{.Pending}}</p>{{end}}
{{if .CanSubmit}}<form method="post" action="{{.Action}}" accept-charset="utf-8"><input type="hidden" name="action" value="authorize"><input type="hidden" name="csrf" value="{{.Token}}"><label for="needpassword">管理密码</label><input type="password" id="needpassword" name="needpassword" autocomplete="current-password"><button type="submit">确认管理密码</button></form>{{else}}<p class="pending" role="status">未取得可用的管理密码表单，请重新打开本页。</p>{{end}}
<p>{{if .AvailableOnly}}<a href="/admin/index.html" target="_top">返回网站设置</a>{{else}}<a href="/admin/sitebasetree.html">返回网站设置</a>{{end}}</p></main></body></html>`))
