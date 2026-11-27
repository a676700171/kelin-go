package render

import (
	"html"
	"net/url"
	"strings"
)

// Completed settings target their direct native handlers. Remaining modules
// are still part of the migration backlog, not ASPX aliases.
func AdminSiteBaseTree(siteID, sid string) string {
	query := url.Values{"siteid": {siteID}, "sid": {sid}}.Encode()
	items := []struct{ label, path string }{
		{"\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e", "/admin/siteinfo.html"},
		{"\u7f51\u7ad9\u9ed8\u8ba4\u53c2\u6570", "/admin/sitedefaults.html"},
		{"\u6ce8\u518c\u5f00\u5173\u8bbe\u7f6e", "/admin/sms_close.html"},
		{"\u77ed\u4fe1\u6ce8\u518c\u8bbe\u7f6e", "/bbs/modifysms.html"},
		{"\u7f51\u7ad9\u57df\u540d\u8bbe\u7f6e", "/admin/domain.html"},
		{"\u89d2\u8272\u6743\u9650\u5206\u914d", "/bbs/modifyright.html"},
		{"\u4f1a\u5458\u5206\u7ec4\u8bbe\u7f6e", "/bbs/smalltypelist.html"},
	}
	var nav strings.Builder
	for _, item := range items {
		nav.WriteString(`<li><a target="settings" href="` + html.EscapeString(item.path+"?"+query) + `">` + item.label + `</a></li>`)
	}
	return `<!doctype html><html data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>&#32593;&#31449;&#35774;&#32622;</title><link rel="stylesheet" href="/NetCSS/style.css"><style>body{margin:0;font:14px sans-serif}.settings{display:flex;min-height:90vh}nav{width:190px;flex:none;padding:16px;box-sizing:border-box;border-right:1px solid #ddd;background:#f5f7f9}ul{list-style:none;padding:0}li{margin:0 0 16px}iframe{flex:1;min-width:0;border:0;min-height:90vh}@media(max-width:650px){.settings{display:block}nav{width:auto;border-bottom:1px solid #ddd}li{display:inline-block;margin-right:12px}iframe{width:100%}}</style>` + nativeAdminStyles + `</head><body><div class="settings"><nav><h2>&#32593;&#31449;&#35774;&#32622;</h2><ul>` + nav.String() + `</ul><p>&#20462;&#25913;&#21518;&#37325;&#26032;&#30331;&#24405;&#65292;&#35774;&#32622;&#23558;&#25353;&#21407;&#35268;&#21017;&#29983;&#25928;&#12290;</p></nav><iframe name="settings" title="&#32593;&#31449;&#35774;&#32622;" src="/admin/siteinfo.html"></iframe></div></body></html>`
}

func AdminSessionTimeout() string {
	return `<!doctype html><html data-kelin-unified="1"><head><meta charset="utf-8"><title>&#31649;&#29702;&#21592;&#30331;&#24405;</title></head><body><h2>&#30331;&#24405;&#24050;&#22833;&#25928;&#25110;&#26435;&#38480;&#19981;&#36275;</h2><p><a href="/admin/login.html" target="_top">&#37325;&#26032;&#30331;&#24405;&#21518;&#32487;&#32493;</a></p></body></html>`
}
