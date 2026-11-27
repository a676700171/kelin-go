package render

import (
	"html/template"
	"net/url"
	"strings"

	"kelin-go/internal/repository"
)

type NativeCharReplaceLink struct{ Label, URL string }
type NativeCharReplaceBulkResult struct {
	Index           int
	Saved, Required bool
}
type AdminNativeCharReplacePage struct {
	Kind, SiteID, Token, Error, BackURL string
	ContextPage                         int64
	Num                                 int32
	BatchRows                           []int
	Loaded, Saved, Required, Deleted    bool
	List                                repository.NativeCharReplacePage
	Record                              repository.NativeCharReplaceRecord
	Results                             []NativeCharReplaceBulkResult
	Top, Bottom                         []NativeCharReplaceLink
}

func nativeCharReplaceCaption(key string) string {
	return map[string]string{
		"addhead": "\u65b0\u589e\u5185\u5bb9", "modhead": "\u4fee\u6539\u5185\u5bb9", "delhead": "\u5220\u9664\u8bb0\u5f55",
		"list": "\u66ff\u6362\u5b57\u7b26\u7ba1\u7406", "example": "\u4f8b\u6587\u7ae0\u3001\u8bba\u575b\u5185\u5bb9\u7b49\u5b57\u7b26\u66ff\u6362\u3002",
		"bulk": "\u6279\u91cf\u65b0\u589e", "key": "\u5173\u952e\u5b57\uff1a", "search": "\u641c\u7d22", "delete": "\u5220", "modify": "\u4fee", "arrow": "\u2192",
		"empty": "\u6682\u65e0\u8bb0\u5f55\uff01", "parent": "\u8fd4\u56de\u4e0a\u7ea7", "back": "\u8fd4\u56de\u5217\u8868",
		"addtitle": "\u65b0\u589e\u64cd\u4f5c", "modtitle": "\u4fee\u6539\u64cd\u4f5c", "deltitle": "\u5220\u9664\u64cd\u4f5c",
		"select": "\u9009\u62e9", "go": "\u786e\u5b9a", "oldadd": "\u539f\u5b57\u7b26*:", "oldmod": "\u65e7\u5b57\u7b26*:", "new": "\u65b0\u5b57\u7b26*:",
		"replace": "\u66ff\u6362", "replacewith": "\u66ff\u6362\u6210", "addbutton": "\u65b0 \u589e", "modbutton": "\u4fee \u6539",
		"modok": "\u4fee\u6539\u6210\u529f\uff01", "delok": "\u5220\u9664\u6210\u529f\uff01", "required": "\u65e7\u5b57\u7b26\u4e0d\u80fd\u4e3a\u7a7a\uff01",
		"bulkrequired": " Failure \u539f\u5b57\u7b26\u4e0d\u80fd\u4e3a\u7a7a!", "confirm": "\u786e\u5b9a\u8981\u5220\u9664\u6b64\u6761\u8bb0\u5f55\u5417\uff1f\u662f\uff01",
	}[key]
}

func NativeCharReplaceNavigationValid(links []NativeCharReplaceLink) bool {
	for _, link := range links {
		u, err := url.Parse(link.URL)
		if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Path != "/admin/charreplace/list.html" || u.Fragment != "" {
			return false
		}
		values, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			return false
		}
		seen := make(map[string]bool, len(values))
		for key, items := range values {
			folded := strings.ToLower(key)
			if seen[folded] || len(items) != 1 || folded == "csrf" || folded == "needpassword" || folded == "commandtype" {
				return false
			}
			seen[folded] = true
		}
		if action := values.Get("action"); action != "" && action != "class" {
			return false
		}
	}
	return true
}

func NativeAdminCharReplace(page AdminNativeCharReplacePage) string {
	if !NativeCharReplaceNavigationValid(page.Top) || !NativeCharReplaceNavigationValid(page.Bottom) {
		return "<!doctype html><html><body>Replacement navigation unavailable.</body></html>"
	}
	var out strings.Builder
	if err := nativeCharReplaceTemplate.Execute(&out, page); err != nil {
		return "<!doctype html><html><body>Unable to render replacement page.</body></html>"
	}
	return out.String()
}

var nativeCharReplaceTemplate = template.Must(template.New("native-char-replace").Funcs(template.FuncMap{"t": nativeCharReplaceCaption, "mod": func(a, b int) int { return a % b }, "add": func(index int64, i int) int64 { return index + int64(i) + 1 }}).Parse(`<!doctype html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{if eq .Kind "list"}}{{t "list"}}{{else if eq .Kind "add"}}{{t "addhead"}}{{else if eq .Kind "mod"}}{{t "modhead"}}{{else}}{{t "delhead"}}{{end}}</title><link rel="stylesheet" href="/Template/default/default.css"><style>` + nativeAdminOriginalDisplayStyles + `</style></head><body><main class="native-char-replace">
<div class="subtitle">{{if eq .Kind "list"}}{{t "list"}}{{else if eq .Kind "add"}}{{t "addtitle"}}{{else if eq .Kind "mod"}}{{t "modtitle"}}{{else}}{{t "deltitle"}}{{end}}</div>
{{if and .Error (ne .Kind "list") (ne .Kind "add") (ne .Kind "mod")}}<div class="tip">{{.Error}}</div>{{end}}
{{if eq .Kind "add"}}<div class="tip">{{.Error}}{{range .Results}}<b>NO.{{.Index}}{{if .Saved}} Success!{{else if .Required}}{{t "bulkrequired"}}{{end}}</b><br>{{end}}{{if .Results}}<a href="/admin/charreplace/list.html?page={{.ContextPage}}">{{t "back"}}</a>{{end}}</div>{{end}}
{{if eq .Kind "mod"}}<div class="tip">{{.Error}}{{if .Loaded}}{{if .Saved}}<b>{{t "modok"}}</b><br><a href="/admin/charreplace/list.html?page={{.ContextPage}}">{{t "back"}}</a><br>{{else if .Required}}<b>{{t "required"}}</b><br>{{end}}{{end}}</div>{{end}}
{{if .Loaded}}
{{if eq .Kind "list"}}
<div class="content">{{t "example"}}<br><a href="/admin/charreplace/add.html?action=go&amp;page={{.List.Page}}">{{t "bulk"}}</a><br>
<form id="form1" action="/admin/charreplace/list.html" method="get">{{t "key"}}<input type="text" name="key" value="{{.List.Key.String}}" size="5"><input type="submit" value="{{t "search"}}"><input type="hidden" name="action" value="class"><input type="hidden" name="siteid" value="{{.SiteID}}"></form></div>
{{range .Top}}<a href="{{.URL}}">{{.Label}}</a> {{end}}
{{$page:=.}}{{$index:=.List.Index}}{{range $i,$row:=.List.Rows}}<div class="{{if eq (mod $i 2) 0}}line1{{else}}line2{{end}}">{{add $index $i}}.[<a href="/admin/charreplace/del.html?action=go&amp;id={{$row.Rule.ID}}&amp;page={{$page.List.Page}}">{{t "delete"}}</a>.<a href="/admin/charreplace/mod.html?action=go&amp;id={{$row.Rule.ID}}&amp;page={{$page.List.Page}}">{{t "modify"}}</a>]{{$row.Rule.Old.String}}{{t "arrow"}}{{$row.Rule.New.String}}<br></div>{{else}}<div class="tip">{{t "empty"}}</div>{{end}}
{{range .Bottom}}<a href="{{.URL}}">{{.Label}}</a> {{end}}
{{else if eq .Kind "add"}}
<div class="content"><form name="g1" action="/admin/charreplace/add.html" method="get">{{t "select"}} <input type="text" name="num" value="{{.Num}}" size="2"><input type="hidden" name="action" value="go"><input type="hidden" name="classid" value="0"><input type="hidden" name="siteid" value="{{.SiteID}}"><input type="hidden" name="page" value="{{.ContextPage}}"> <input type="submit" name="bt" value="{{t "go"}}"></form><br><br>
<form name="gt" action="/admin/charreplace/add.html" method="post">{{range .BatchRows}}----- {{.}} -------<br>{{t "oldadd"}}<br><textarea name="oldchar" rows="5" style="width:100%"></textarea><br>{{t "replace"}}<br>{{t "new"}}<br><textarea name="newchar" rows="5" style="width:100%"></textarea><br>{{end}}<input type="hidden" name="action" value="gomod"><input type="hidden" name="classid" value="0"><input type="hidden" name="siteid" value="{{.SiteID}}"><input type="hidden" name="page" value="{{.ContextPage}}"><input type="hidden" name="csrf" value="{{.Token}}"><input type="submit" name="bt" value="{{t "addbutton"}}"></form></div>
{{else if eq .Kind "mod"}}
<div class="content"><form name="go" action="/admin/charreplace/mod.html" method="post">{{t "oldmod"}}<br><textarea name="oldchar" rows="5" style="width:100%">{{.Record.Rule.Old.String}}</textarea><br><br>{{t "replacewith"}}<br>{{t "new"}}<br><textarea name="newchar" rows="5" style="width:100%">{{.Record.Rule.New.String}}</textarea><br><input type="hidden" name="action" value="gomod"><input type="hidden" name="id" value="{{.Record.Rule.ID}}"><input type="hidden" name="classid" value="0"><input type="hidden" name="siteid" value="{{.SiteID}}"><input type="hidden" name="page" value="{{.ContextPage}}"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Record.Revision}}"><input type="submit" name="bt" value="{{t "modbutton"}}"></form></div>
{{else if eq .Kind "del"}}
{{if .Deleted}}<div class="tip"><b>{{t "delok"}}</b></div>{{else}}<div class="content"><form action="/admin/charreplace/del.html" method="post"><input type="hidden" name="action" value="godel"><input type="hidden" name="id" value="{{.Record.Rule.ID}}"><input type="hidden" name="page" value="{{.ContextPage}}"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Record.Revision}}"><button type="submit">{{t "confirm"}}</button></form></div>{{end}}
{{end}}{{end}}
<div class="btBox"><div class="bt1">{{if eq .Kind "list"}}<a href="/admin/sitebasetree.html">{{t "parent"}}</a>{{else}}<a href="/admin/charreplace/list.html?page={{.ContextPage}}">{{t "back"}}</a>{{end}}</div></div>{{if and (eq .Kind "list") .Error}}<div class="tip">{{.Error}}</div>{{end}}</main></body></html>`))
