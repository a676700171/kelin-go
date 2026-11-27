package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSmallTypeDelRenderSteps struct {
	WAPMobileAdminRenderSteps
	URLEncode func(legacy.Text) (legacy.Text, error)
}

func RenderWAPSmallTypeDel(s *auth.WAPSmallTypeDelState, p WAPSmallTypeDelRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPSmallTypeListPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	strhtml := legacy.Text{}
	add := func(values ...legacy.Text) { strhtml = append(strhtml, bookReplyRenderConcat(values...)...) }
	literal := func(v string) { add(x(v)) }
	title := x("\u5220\u9664|\u5220\u9664|delete")
	confirm := func() {
		add(x("<a href=\""), s.HTTPStart, x("bbs/smalltypelist_del.aspx?action=go"), s.Action,
			x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;id="), s.ID,
			x("&amp;page="), s.Page, x("&amp;favtypeid="), s.FavTypeID, x("&amp;backurl="), h.url(s.BackURL),
			x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES")), x("</a><br/>"))
	}
	info := func() {
		if personalRenderEqual(s.INFO, "") {
			confirm()
		} else if personalRenderEqual(s.INFO, "OK") {
			add(x("<b>"), r.lang(x("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), x("</b><br/>"))
		}
	}
	up := func() {
		add(x("<a href=\""), s.HTTPStart, x("bbs/smalltypelist.aspx?siteid="), s.SiteID,
			x("&amp;classid="), s.ClassID, x("&amp;favtypeid="), s.FavTypeID, x("&amp;backurl="), h.url(s.BackURL),
			x("&amp;page="), s.Page, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))
	}
	r.write(func() legacy.Text { return h.top(r.lang(title)) })
	if personalRenderEqual(s.Ver, "1") {
		literal("<p>")
		add(s.ERROR)
		info()
		up()
		literal("</p>")
		r.write(func() legacy.Text { return strhtml })
	} else {
		add(x("<div class=\"title\">"), r.lang(title), x("</div>"))
		add(s.ERROR)
		literal("<div class=\"tip\">")
		info()
		literal("</div>")
		literal("<div class=\"mylink\">")
		up()
		literal("</div>")
		// Unlike Mod, the original WEB slot includes the already built mylink.
		web := h.web(s.ClassID)
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", strhtml) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return strhtml })
	}
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
