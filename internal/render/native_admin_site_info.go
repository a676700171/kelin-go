package render

import (
	"html"
	"html/template"
	"strings"

	"kelin-go/internal/repository"
)

type AdminNativeSiteInfoPage struct {
	SiteID, Token, BackURL, Error     string
	CharReplaceBound                  bool
	Site                              repository.NativeAdminSiteInfo
	Loaded, ReadOnly, Saved, Required bool
}

type nativeAdminSiteInfoView struct {
	AdminNativeSiteInfoPage
	Fields  [12]string
	CanSave bool
}

func NativeAdminSiteInfo(page AdminNativeSiteInfoPage) string {
	view := nativeAdminSiteInfoView{AdminNativeSiteInfoPage: page}
	if page.BackURL != "/admin/sitebasetree.html" {
		view.BackURL = ""
	}
	for i, value := range page.Site.Fields {
		view.Fields[i] = html.UnescapeString(value)
	}
	view.Site.Types = append([]repository.NativeAdminSiteInfoType(nil), page.Site.Types...)
	for i := range view.Site.Types {
		view.Site.Types[i].Name = html.UnescapeString(view.Site.Types[i].Name)
	}
	view.CanSave = page.Loaded && !page.ReadOnly && page.Token != "" && page.Site.Revision != ""
	var out strings.Builder
	if err := nativeAdminSiteInfoTemplate.Execute(&out, view); err != nil {
		return "<!doctype html><html><body>Unable to render site information.</body></html>"
	}
	return out.String()
}

// The latest WAP2 body and control order are retained. Only the direct HTML
// address, native CSRF/revision, and verified desktop parent target differ.
var nativeAdminSiteInfoTemplate = template.Must(template.New("native-admin-site-info").Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>网站基本设置</title><link rel="stylesheet" href="/Template/default/default.css"><link rel="stylesheet" href="/Template/unified/kelin-compact.css?v=20261115-compact-go-v3">
<style>` + nativeAdminOriginalDisplayStyles + `</style>
</head><body><main class="native-site-info"><div class="subtitle">网站基本设置</div>
{{if .Error}}<div class="tip error">{{.Error}}</div>{{end}}
{{if .Saved}}<div class="tip"><b>更新成功！</b></div>
{{else if .Required}}<div class="tip"><b>带*号不能为空！</b></div>
{{else if .Loaded}}
{{if .CanSave}}<form name="f" action="/admin/siteinfo.html" method="post" accept-charset="utf-8">{{end}}
<div class="content">
{{if .Site.VIP}}<img src="/NetImages/vip.gif" alt="VIP">{{end}}{{if .Site.Audit}}内容需要审核<br>{{else}}内容无需审核<br>{{end}}
空间大小:{{.Site.Space}} M<br>已用空间:{{.Site.UsedSpace}} KB<br>过期时间:{{.Site.EndTime}}
<br>网站标题*：<br><input type="text" format="*m" name="sitename" value="{{index .Fields 0}}" {{if not .CanSave}}disabled{{end}}>
<br>网站使用币种*：<br><input type="text" format="*m" name="sitemoneyname" value="{{index .Fields 1}}" {{if not .CanSave}}disabled{{end}}>
<br>优先级二每页列表数(30内)*：<br><input type="text" format="*N" name="MaxPerPage_Default" value="{{index .Fields 2}}" maxlength="3" size="5" {{if not .CanSave}}disabled{{end}}>
<br>优先级一在【页面综合排版】修改栏目中的【行数】。<br>
每页内容显示数(30000内)*：<br><input type="text" format="*N" name="MaxPerPage_Content" value="{{index .Fields 3}}" maxlength="5" size="5" {{if not .CanSave}}disabled{{end}}>
<br>上传文件大小限制*：<br><input type="text" format="*N" name="MaxFileSize" value="{{index .Fields 4}}" maxlength="9" {{if not .CanSave}}disabled{{end}}> KB
<br>允许的上传文件类型：<br><input type="text" format="*m" name="UpFileType" value="{{index .Fields 5}}" {{if not .CanSave}}disabled{{end}}>
<br>提交时过滤字符，不能有特殊字符：<br><input type="text" format="*m" name="charfilter" value="{{index .Fields 6}}" {{if not .CanSave}}disabled{{end}}>
<br>显示后过滤字符点击【{{if .CharReplaceBound}}<a href="/admin/charreplace/list.html">内容过滤替换字符</a>{{else}}<span aria-disabled="true">内容过滤替换字符</span>{{end}}】
<br>--------<br>过滤手机UA关键字：<br><input type="text" format="*m" name="UAFilter" value="{{index .Fields 7}}" {{if not .CanSave}}disabled{{end}}>
<br>过滤IP访问：<br><input type="text" format="*m" name="IPFilter" value="{{index .Fields 8}}" {{if not .CanSave}}disabled{{end}}>
<br>如果多个请用"|"号分开<br><b>正站长身份访问不过滤</b>
<br>--------<br>新会员注册短信息(250字)：<br><textarea name="MailServer" rows="6" style="width:100%" {{if not .CanSave}}disabled{{end}}>{{index .Fields 9}}</textarea>
<br>(支持UBB方法)<br>新会员注册送币(4位):<br><input type="text" format="*m" name="MailServerPassWord" value="{{index .Fields 10}}" {{if not .CanSave}}disabled{{end}}>
<br>网站类别:<select name="sitetype" {{if not .CanSave}}disabled{{end}}><option value="{{index .Fields 11}}">{{index .Fields 11}}</option>
{{range .Site.Types}}<option value="{{.ID}}">{{.ID}}_{{.Name}}</option>{{end}}</select><br>
{{if .CanSave}}<input type="hidden" name="action" value="gomod"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Site.Revision}}"><input type="submit" name="g" class="btn" value="确定更新">{{end}}
</div>{{if .CanSave}}</form>{{end}}{{end}}
<div class="btBox"><div class="bt1">{{if .BackURL}}<a href="{{.BackURL}}">返回上级</a>{{else}}<span aria-disabled="true">返回上级</span>{{end}}</div></div>
</main></body></html>`))
