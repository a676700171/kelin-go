package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSmallTypeListRenderSteps struct {
	WAPMobileAdminRenderSteps
	URLEncode   func(legacy.Text) (legacy.Text, error)
	ShowImg     func(legacy.Text) (legacy.Text, error)
	Int64Text   func(int64) (legacy.Text, error)
	Count       func(*auth.WAPSmallTypeList) (int, error)
	Item        func(*auth.WAPSmallTypeList, int) (*auth.WAPSmallTypeModel, error)
	ModelText   func(*auth.WAPSmallTypeModel, string) (legacy.Text, error)
	ModelNumber func(*auth.WAPSmallTypeModel, string) (int64, error)
}

func RenderWAPSmallTypeList(s *auth.WAPSmallTypeListState, p WAPSmallTypeListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPSmallTypeListPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	concat := bookReplyRenderConcat
	count := func(list *auth.WAPSmallTypeList) int {
		if p.Count != nil {
			return personalRenderMust(p.Count(list))
		}
		if list == nil {
			personalRenderNull()
		}
		return len(list.Rows)
	}
	item := func(i int) *auth.WAPSmallTypeModel {
		if p.Item != nil {
			return personalRenderMust(p.Item(s.List, i))
		}
		if s.List == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.List.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return s.List.Rows[i]
	}
	number := func(m *auth.WAPSmallTypeModel, name string) int64 {
		if p.ModelNumber != nil {
			return personalRenderMust(p.ModelNumber(m, name))
		}
		if m == nil {
			personalRenderNull()
		}
		if name == "rank" {
			return m.Rank
		}
		return m.ID
	}
	text := func(m *auth.WAPSmallTypeModel) legacy.Text {
		if p.ModelText != nil {
			return personalRenderMust(p.ModelText(m, "subclassName"))
		}
		if m == nil {
			personalRenderNull()
		}
		return m.SubclassName
	}
	numeric := func(v int64) legacy.Text {
		if p.Int64Text != nil {
			return personalRenderMust(p.Int64Text(v))
		}
		return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v))
	}
	img := func(v legacy.Text) legacy.Text { r.need(p.ShowImg != nil); return personalRenderMust(p.ShowImg(v)) }
	strhtml := legacy.Text{}
	add := func(values ...legacy.Text) { strhtml = append(strhtml, concat(values...)...) }
	literal := func(v string) { add(x(v)) }
	title := x("\u4f1a\u5458\u8eab\u4efd\u5206\u7c7b\u7ba1\u7406|\u4f1a\u5458\u8eab\u4efd\u5206\u7c7b\u7ba1\u7406|my fav admin")
	r.write(func() legacy.Text { return h.top(r.lang(title)) })
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p align=\"left\">")
	} else {
		add(x("<div class=\"title\">"), r.lang(title), x("</div>"))
	}
	if personalRenderEqual(s.INFO, "ADDOK") {
		if !wml {
			literal("<div class=\"tip\">")
		}
		add(x("<b>"), r.lang(x("\u6dfb\u52a0\u6210\u529f\uff01|\u6dfb\u52a0\u6210\u529f\uff01|add successfully!")), x("</b>"))
		if wml {
			literal("<br/>")
		} else {
			literal("</div>")
		}
	} else if personalRenderEqual(s.INFO, "NULL") {
		if !wml {
			literal("<div class=\"tip\">")
		}
		add(x("<b>"), r.lang(x("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!")), x("</b>"))
		if wml {
			literal("<br/>")
		} else {
			literal("</div>")
		}
	}
	if !wml {
		literal("<div class=\"subtitle\">")
	}
	add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
	if !wml {
		literal("</div>")
		literal("<div class=\"content\">")
		add(x("<form name=\"f\" action=\""), s.HTTPStart, x("bbs/smalltypelist.aspx\" method=\"post\">"))
		literal("\u5206\u7c7b\u540d\u79f0\u6216\u56fe\u6807\u5730\u5740:<br/>")
		add(x("<input type=\"text\" name=\"subjectname\" value=\""), s.SubjectName, x("\"/><br/>"))
		literal("\u4e00\u4e2a\u6708(30\u5929)\u8d2d\u4e70\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd):<br/>")
		add(x("<input type=\"text\" name=\"ordernum\" value=\""), s.OrderNum, x("\" size=\"5\"/>"))
		literal("<input type=\"hidden\" name=\"action\" value=\"goadd\" />")
		add(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\" />"))
		add(x("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\" />"))
		add(x("<input type=\"hidden\" name=\"backurl\" value=\""), s.BackURL, x("\" />"))
		add(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />"))
		add(x("<input type=\"submit\" name=\"g\" value=\""), r.lang(x("\u6dfb\u52a0|\u6dfb\u52a0|submit")), x("\"/>"))
		literal("</form>")
		literal("<hr/>")
	} else {
		literal("\u5206\u7c7b\u540d\u79f0\u6216\u56fe\u7247\u5730\u5740:<br/>")
		add(x("<input type=\"text\" name=\"subjectname"), s.R, x("\" value=\""), s.SubjectName, x("\"/><br/>"))
		literal("\u8d2d\u4e70\u4e00\u4e2a\u6708(30\u5929)\u9700\u8981RMB(0\u4e3a\u5173\u95ed\u8d2d\u4e70\u529f\u80fd):<br/>")
		add(x("<input type=\"text\" name=\"ordernum"), s.R, x("\" value=\""), s.OrderNum, x("\" size=\"5\"/>"))
		add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/smalltypelist.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		literal("<postfield name=\"action\" value=\"goadd\" />")
		add(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\" />"))
		add(x("<postfield name=\"classid\" value=\""), s.ClassID, x("\" />"))
		add(x("<postfield name=\"subjectname\" value=\"$(subjectname"), s.R, x(")\" />"))
		add(x("<postfield name=\"ordernum\" value=\"$(ordernum"), s.R, x(")\" />"))
		add(x("<postfield name=\"backurl\" value=\""), s.BackURL, x("\" />"))
		add(x("<postfield name=\"sid\" value=\""), s.SID, x("\" />"))
		add(x("</go>"), r.lang(x("\u6dfb\u52a0|\u6dfb\u52a0|submit")), x("</anchor><br/>"))
		literal("----------<br/>")
	}
	literal("<b>\u8eab\u4efdID_\u5206\u7c7b\u540d_\u9700\u8981RMB</b><br/>")
	literal("0_\u666e\u901a\u4f1a\u5458__\uffe50.00(\u9ed8\u8ba4)<br/>")
	for i := 0; s.List != nil && i < count(s.List); i++ {
		add(x("<b>"), numeric(number(item(i), "id")), x("</b>_"), img(text(item(i))), x("_\uffe5"), numeric(number(item(i), "rank")), x(".00"))
		add(x("[<a href=\""), s.HTTPStart, x("bbs/smalltypelist_mod.aspx?action=mod&amp;siteid="), s.SiteID, x("&amp;classid=0&amp;id="), numeric(number(item(i), "id")), x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">\u4fee</a>.<a href=\""), s.HTTPStart, x("bbs/smalltypelist_del.aspx?action=del&amp;siteid="), s.SiteID, x("&amp;classid=0&amp;id="), numeric(number(item(i), "id")), x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">\u5220</a>.<a href=\""), s.HTTPStart, x("bbs/togroupview.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;toid="), numeric(number(item(i), "id")), x("&amp;sid="), s.SID, x("\">\u67e5\u770b\u6743\u9650</a>]<br/>"))
	}
	if s.List == nil {
		literal("\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u6dfb\u52a0<br/>")
	}
	explanation := "\u8bf4\u660e:\u4e00\u5bf9\u4e00\u5173\u7cfb\uff0c\u5373\u4e00\u4e2a\u7528\u6237\u53ea\u80fd\u5bf9\u5e94\u4e00\u4e2a\u8eab\u4efd\u7ea7\u522b\uff0c\u5efa\u8bae\u8eab\u4efd\u7ea7\u522b\u662f\u6309\u8eab\u4efdID\u9012\u589e\u7684(\u5982VIP1,VIP2)\uff0c\u4f1a\u5458\u53ef\u4ee5\u5728WAP\u4e0a\u7528RMB\u76f4\u63a5\u8d2d\u4e70\uff01<br/><b>\u8bbf\u95ee\u6743\u9650\u8bbe\u7f6e</b>:\u680f\u76ee\u63a7\u5236\u8bbf\u95ee\u8bf7\u5728\u3010\u9875\u9762\u7efc\u5408\u6392\u7248\u3011\u2192\u3010\u4fee\u6539\u3011\u2192\u680f\u76ee\u5c5e\u6027\u4e2d\u7684\u3010\u5141\u8bb8\u4f1a\u5458\u8eab\u4efdID\u3011\u4e2d\u5f55\u5165\u672c\u9875\u9762\u4e2d\u7684\u8eab\u4efdID\u503c\u3002"
	if wml {
		literal("<br/>" + explanation)
		literal("<br/>----------<br/>")
		add(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u7ba1\u7406</a> "))
	} else {
		literal("</div>")
		literal("<div class=\"tip\">")
		literal(explanation)
		literal("</div>")
		web := h.web(s.ClassID)
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", strhtml) })
			return true, r.end()
		}
		literal("<div class=\"mylink\">")
		add(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	}
	add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
	add(h.vs())
	if wml {
		literal("</p>")
	} else {
		literal("</div>")
	}
	r.write(func() legacy.Text { return strhtml })
	// The original appends ERROR after writing this builder; it is not written again.
	add(s.ERROR)
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
