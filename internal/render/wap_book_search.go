package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookSearchRenderSteps struct {
	WAPMobileAdminRenderSteps
	ReferenceTemplate bool
}

func RenderWAPBookSearch(s *auth.WAPBookSearchState, p WAPBookSearchRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBookSearchPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	html := legacy.Text{}
	add := func(values ...legacy.Text) { html = append(html, bookReplyRenderConcat(values...)...) }
	literal := func(value string) { add(x(value)) }
	post := "\u8d34\u5b50"
	if p.ReferenceTemplate {
		post = "\u5e16\u5b50"
	}
	r.top(post + "\u641c\u7d22|\u8cbc\u5b50\u641c\u7d22|Search")
	options := func(days string) {
		literal("<option value=\"title\">" + post + "\u6807\u9898</option>")
		literal("<option value=\"author\">" + post + "\u4f5c\u8005</option>")
		literal("<option value=\"pub\">\u4f1a\u5458ID</option>")
		literal("<option value=\"days\">N\u5929\u524d(" + days + ")</option></select><br/>")
	}
	link := func(parent bool) {
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID)
		if parent {
			add(x("&amp;classid="), s.ClassID)
		}
		if !p.ReferenceTemplate {
			add(x("&amp;sid="), s.SID)
		}
		label := "\u8fd4\u56de\u9996\u9875"
		if parent {
			label = "\u8fd4\u56de\u4e0a\u7ea7"
		}
		literal("\">" + label + "</a>")
	}
	if personalRenderEqual(s.Ver, "1") {
		literal("<p>\u8bf7\u8f93\u5165\u5173\u952e\u5b57\uff1a<br/><input type=\"text\" title=\"\u8f93\u5165\u5173\u952e\u5b57\" name=\"key\" value=\"\"/><br/>\u9009\u62e9\u641c\u7d22\u9879\uff1a<br/><select name=\"type\" value=\"title\">")
		options("\u8f93\u5165\u5929\u6570")
		add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/book_list.aspx\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"action\" value=\"search\"/><postfield name=\"siteid\" value=\""), s.SiteID,
			x("\"/><postfield name=\"classid\" value=\""), s.ClassID, x("\"/><postfield name=\"key\" value=\"$(key)\"/><postfield name=\"type\" value=\"$(type)\"/><postfield name=\"sid\" value=\""), s.SID,
			x("\"/></go>\u5feb\u901f\u641c\u7d22</anchor><br/>--------<br/>"))
		link(true)
		literal("-")
		link(false)
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return html })
	} else {
		add(x("<form id=\"form1\" action=\""), s.HTTPStart, x("bbs/book_list.aspx\" method=\"get\">"))
		class := "title"
		if p.ReferenceTemplate {
			class = "subtitle"
		}
		literal("<div class=\"" + class + "\">\u8bba\u575b\u641c\u7d22</div><div class=\"content\">\u8bf7\u8f93\u5165\u5173\u952e\u5b57\uff1a<br/><input type=\"text\" name=\"key\" value=\"\"/><br/>\u9009\u62e9\u641c\u7d22\u9879\uff1a<br/><select name=\"type\">")
		options("\u4e0a\u9762\u8f93\u5165\u5929\u6570")
		if p.ReferenceTemplate {
			literal("<input type=\"submit\" value=\"\u5feb\u901f\u641c\u7d22\" class=\"btn\"/>")
		} else {
			literal("<input type=\"submit\" value=\"\u5feb\u901f\u641c\u7d22\" />")
		}
		add(x("<input type=\"hidden\" name=\"action\" value=\"search\" /><input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID,
			x("\" /><input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\" /><input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" /></div>"))
		web := h.web(s.ClassID)
		if p.ReferenceTemplate {
			literal("<div class=\"btBox\"><div class=\"bt2\">")
			link(true)
			literal(" ")
			link(false)
			literal("</div></div>")
		} else {
			literal("<div class=\"mylink\">")
			link(true)
			literal("-")
			if personalRenderEqual(web, "") {
				link(false)
				add(h.vs())
			}
			literal("</div>")
		}
		literal("</form>")
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", html) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return html })
	}
	r.write(h.down)
	return false, nil
}
