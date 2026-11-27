package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkSearchRenderSteps struct {
	WAPMobileAdminRenderSteps
	Latest bool
}

func RenderWAPLinkSearch(s *auth.WAPLinkSearchState, p WAPLinkSearchRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPLinkPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	r.top("\u53cb\u60c5\u94fe\u63a5\u641c\u7d22|\u53cb\u60c5\u94fe\u63a5\u641c\u7d22|Search")
	body := legacy.Text{}
	add := func(parts ...legacy.Text) { body = append(body, bookReplyRenderConcat(parts...)...) }
	literal := func(text string) { add(x(text)) }
	options := func(days string) {
		literal("<option value=\"title\">\u53cb\u60c5\u94fe\u63a5\u6807\u9898</option><option value=\"author\">\u53cb\u60c5\u94fe\u63a5\u4f5c\u8005</option><option value=\"days\">N\u5929\u524d(" + days + ")</option></select><br/>")
	}
	link := func(parent bool) {
		add(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID)
		if parent {
			add(x("&amp;classid="), s.ClassID)
		}
		if !p.Latest {
			add(x("&amp;sid="), s.SID)
		}
		if parent {
			literal("\">\u8fd4\u56de\u4e0a\u7ea7</a> ")
		} else {
			literal("\">\u8fd4\u56de\u9996\u9875</a>")
		}
	}
	if personalRenderEqual(s.Ver, "1") {
		literal("<p>\u8bf7\u8f93\u5165\u5173\u952e\u5b57\uff1a<br/><input type=\"text\" title=\"\u8f93\u5165\u5173\u952e\u5b57\" name=\"key\" value=\"\"/><br/>\u9009\u62e9\u641c\u7d22\u9879\uff1a<br/><select name=\"type\" value=\"title\">")
		options("\u8f93\u5165\u5929\u6570")
		add(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"action\" value=\"search\"/><postfield name=\"siteid\" value=\""), s.SiteID,
			x("\"/><postfield name=\"classid\" value=\""), s.ClassID, x("\"/><postfield name=\"key\" value=\"$(key)\"/><postfield name=\"type\" value=\"$(type)\"/><postfield name=\"sid\" value=\""), s.SID,
			x("\"/></go>\u5feb\u901f\u641c\u7d22</anchor><br/>--------<br/>"))
		link(true)
		link(false)
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return body })
	} else {
		add(x("<form id=\"form1\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("\" method=\"get\">"))
		if p.Latest {
			literal("<div class=\"subtitle\">友情链接搜索</div><div class=\"content\">请输入关键字：<br/><input type=\"text\" class=\"txt\" name=\"key\" value=\"\"/><br/>选择搜索项：<br/><select name=\"type\" class=\"sel\"><option value=\"title\">网站标题</option><option value=\"author\">站长昵称</option><option value=\"days\">N天前(上面输入天数)</option></select><br/><input type=\"submit\" class=\"btn\" value=\"快速搜索\" class=\"btn\" />")
		} else {
			literal("<div class=\"title\">友情链接搜索</div><div class=\"content\">请输入关键字：<br/><input type=\"text\" name=\"key\" value=\"\"/><br/>选择搜索项：<br/><select name=\"type\">")
			options("\u4e0a\u9762\u8f93\u5165\u5929\u6570")
			literal("<input type=\"submit\" value=\"快速搜索\" />")
		}
		add(x("<input type=\"hidden\" name=\"action\" value=\"search\" /><input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID,
			x("\" /><input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\" /><input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" /></div>"))
		web := h.web(s.ClassID)
		if p.Latest {
			literal("<div class=\"btBox\"><div class=\"bt2\">")
			link(true)
			link(false)
			literal("</div></div></form>")
		} else {
			literal("<div class=\"mylink\">")
			link(true)
			if personalRenderEqual(web, "") {
				link(false)
				add(h.vs())
			}
			literal("</div></form>")
		}
		if !personalRenderEqual(web, "") {
			r.clear()
			// Unlike List, the original Search converts the wrapper first and
			// then replaces [view] with the complete, unconverted local form.
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return body })
	}
	r.write(h.down)
	return false, nil
}
