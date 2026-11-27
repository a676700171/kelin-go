package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToGroupViewRenderSteps struct {
	WAPMobileAdminRenderSteps
	ShowImg     func(legacy.Text) (legacy.Text, error)
	Int64Text   func(int64) (legacy.Text, error)
	SmallCount  func(*auth.WAPSmallTypeList) (int, error)
	SmallItem   func(*auth.WAPSmallTypeList, int) (*auth.WAPSmallTypeModel, error)
	SmallText   func(*auth.WAPSmallTypeModel, string) (legacy.Text, error)
	SmallNumber func(*auth.WAPSmallTypeModel, string) (int64, error)
	ClassCount  func(*auth.WAPClassList) (int, error)
	ClassItem   func(*auth.WAPClassList, int) (*auth.WAPClassModel, error)
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	ClassNumber func(*auth.WAPClassModel, string) (int64, error)
}

func RenderWAPToGroupView(s *auth.WAPToGroupViewState, p WAPToGroupViewRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToGroupViewPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	add := func(values ...legacy.Text) { s.HTML = append(s.HTML, bookReplyRenderConcat(values...)...) }
	literal := func(v string) { add(x(v)) }
	number := func(v int64) legacy.Text {
		if p.Int64Text != nil {
			return personalRenderMust(p.Int64Text(v))
		}
		return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v))
	}
	smallCount := func() int {
		if p.SmallCount != nil {
			return personalRenderMust(p.SmallCount(s.SmallTypes))
		}
		return len(s.SmallTypes.Rows)
	}
	smallItem := func(i int) *auth.WAPSmallTypeModel {
		if p.SmallItem != nil {
			return personalRenderMust(p.SmallItem(s.SmallTypes, i))
		}
		if s.SmallTypes == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.SmallTypes.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return s.SmallTypes.Rows[i]
	}
	smallText := func(m *auth.WAPSmallTypeModel) legacy.Text {
		if p.SmallText != nil {
			return personalRenderMust(p.SmallText(m, "subclassName"))
		}
		if m == nil {
			personalRenderNull()
		}
		return m.SubclassName
	}
	smallID := func(m *auth.WAPSmallTypeModel) int64 {
		if p.SmallNumber != nil {
			return personalRenderMust(p.SmallNumber(m, "id"))
		}
		if m == nil {
			personalRenderNull()
		}
		return m.ID
	}
	classCount := func() int {
		if p.ClassCount != nil {
			return personalRenderMust(p.ClassCount(s.List))
		}
		return len(s.List.Rows)
	}
	classItem := func(i int) *auth.WAPClassModel {
		if p.ClassItem != nil {
			return personalRenderMust(p.ClassItem(s.List, i))
		}
		if s.List == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.List.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return s.List.Rows[i]
	}
	classText := func(m *auth.WAPClassModel) legacy.Text {
		if p.ClassText != nil {
			return personalRenderMust(p.ClassText(m, "classname"))
		}
		if m == nil {
			personalRenderNull()
		}
		return m.Name
	}
	classID := func(m *auth.WAPClassModel) int64 {
		if p.ClassNumber != nil {
			return personalRenderMust(p.ClassNumber(m, "classid"))
		}
		if m == nil {
			personalRenderNull()
		}
		return m.ClassID
	}
	// String.Split('/') takes the final UTF16 segment, including empty tails.
	last := func(value legacy.Text) legacy.Text {
		for i := len(value) - 1; i >= 0; i-- {
			if value[i] == '/' {
				return value[i+1:]
			}
		}
		return value
	}
	options := func() {
		for i := 0; s.SmallTypes != nil && i < smallCount(); i++ {
			name := last(smallText(smallItem(i)))
			add(x("<option value=\""), number(smallID(smallItem(i))), x("\">"), number(smallID(smallItem(i))), x("_"), name, x("</option>"))
		}
		if s.SmallTypes == nil {
			literal("<option value=\"\">\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b</option>")
		}
		literal("<option value=\"0\">0_\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)</option></select><br/>")
	}
	selected := func() {
		if !personalRenderEqual(s.ToID, "0") {
			r.need(p.ShowImg != nil)
			add(x("\u5f53\u524d\u60a8\u6240\u9009\u7684\u8eab\u4efd\u4e3a:"), personalRenderMust(p.ShowImg(s.ToIDName)))
		} else {
			literal("\u5f53\u524d\u60a8\u6240\u9009\u7684\u8eab\u4efd\u4e3a:\u6240\u6709\u8eab\u4efd")
		}
		literal("\uff0c\u4ee5\u4e0b\u680f\u76ee\u53ea\u5141\u8bb8\u6b64\u8eab\u4efd\u8bbf\u95ee\uff1a<br/>")
	}
	rows := func(wml bool) {
		add(s.LinkTOP)
		for i := 0; s.List != nil && i < classCount(); i++ {
			s.Index += s.KK
			if !wml {
				if i%2 == 0 {
					literal("<div class=\"line1\">")
				} else {
					literal("<div class=\"line2\">")
				}
			}
			add(number(s.Index), x(".<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID,
				x("&amp;classid="), number(classID(classItem(i))), x("&amp;sid="), s.SID,
				x("\">"), classText(classItem(i)), x("</a>"))
			if wml {
				literal("<br/>")
			} else {
				literal("</div>")
			}
		}
		if s.List == nil {
			if wml {
				literal("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
			} else {
				literal("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
			}
		}
		add(s.LinkURL)
	}
	home := func() {
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID,
			x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
		add(h.vs())
	}
	r.write(func() legacy.Text {
		return h.top(r.lang(x("\u5141\u8bb8\u8bbf\u95ee\u680f\u76ee|\u6587\u7ae0\u5167\u5bb9\u5ba1\u6838|Check Content of the bbs")))
	})
	if personalRenderEqual(s.Ver, "1") {
		literal("<p align=\"left\">")
		add(x("\u8eab\u4efd\u7ea7\u522b\uff1a<select name=\"toid"), s.R, x("\" value=\""), s.ToID, x("\">"))
		options()
		add(x("<anchor><go href=\""), s.HTTPStart, x("bbs/toGroupView.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
		literal("<postfield name=\"action\" value=\"class\" />")
		add(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\" />"))
		add(x("<postfield name=\"classid\" value=\""), s.ClassID, x("\" />"))
		add(x("<postfield name=\"toid\" value=\"$(toid"), s.R, x(")\" />"))
		add(x("<postfield name=\"sid\" value=\""), s.SID, x("\" />"))
		add(x("</go>"), r.lang(x("\u641c\u7d22|\u641c\u7d22|Search")), x("</anchor> <br/>-----------<br/>"))
		selected()
		literal("-----------<br/>")
		rows(true)
		add(x("<a href=\""), s.HTTPStart, x("bbs/toGroupInfo.aspx?sid="), s.SID,
			x("&amp;siteid="), s.SiteID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		home()
		literal("</p>")
		r.write(func() legacy.Text { return s.HTML })
	} else {
		add(x("<div class=\"title\">"), classText(s.Class), x("</div>"))
		literal("<div class=\"subtitle\">")
		add(x("<form name=\"f\" aciont=\""), s.HTTPStart, x("bbs/toGroupView.aspx\" method=\"post\">"))
		literal("\u8eab\u4efd\u7ea7\u522b\uff1a<select name=\"toid\">")
		name := last(s.ToIDName)
		add(x("<option value=\""), s.ToID, x("\">"), s.ToID, x("_"), name, x("</option>"))
		options()
		literal("<input type=\"hidden\" name=\"action\" value=\"search\" />")
		add(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\" />"))
		add(x("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\" />"))
		add(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />"))
		add(x("<br/><input type=\"submit\" name=\"g\" value=\""), r.lang(x("\u641c\u7d22|\u641c\u7d22|Search")), x("\"/>"))
		literal("</form></div><div class=\"title\">")
		selected()
		literal("</div>")
		rows(false)
		web := h.web(s.ClassID)
		literal("<div class=\"mylink\">")
		add(x("<a href=\""), s.HTTPStart, x("bbs/togroupinfo.aspx?sid="), s.SID,
			x("&amp;siteid="), s.SiteID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		if personalRenderEqual(web, "") {
			home()
		}
		literal("</div>")
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", s.HTML) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return s.HTML })
	}
	r.write(func() legacy.Text { return s.ERROR })
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
