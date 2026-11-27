package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToGroupInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	SmallCount  func(*auth.WAPSmallTypeList) (int, error)
	SmallItem   func(*auth.WAPSmallTypeList, int) (*auth.WAPSmallTypeModel, error)
	SmallNumber func(*auth.WAPSmallTypeModel, string) (int64, error)
	SmallText   func(*auth.WAPSmallTypeModel, string) (legacy.Text, error)
	Int64Text   func(int64) (legacy.Text, error)
	ShowImg     func(legacy.Text) (legacy.Text, error)
	UserText    func(any, string) (legacy.Text, error)
	UserNumber  func(any, string) (int64, error)
	UserDate    func(any, string) (legacy.CLRDateTimeValue, error)
	IDEndTime   func(int64, int64, legacy.CLRDateTimeValue, legacy.Text) (legacy.Text, error)
	MyID        func(legacy.Text, legacy.Text) (legacy.Text, error)
	Manager     func(legacy.Text, legacy.Text) (bool, error)
	URLEncode   func(legacy.Text) (legacy.Text, error)
}

func RenderWAPToGroupInfo(s *auth.WAPToGroupInfoState, p WAPToGroupInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToGroupInfoPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	html := legacy.Text{}
	add := func(values ...legacy.Text) { html = append(html, bookReplyRenderConcat(values...)...) }
	literal := func(value string) { add(x(value)) }
	number := func(value int64) legacy.Text {
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	manager := func() {
		r.need(p.Manager != nil)
		if personalRenderMust(p.Manager(x("|00|01"), legacy.Text{})) {
			add(x("\u3010<a href=\""), s.HTTPStart, x("bbs/smalltypelist.aspx?siteid="), s.SiteID, x("&amp;systype=card&amp;sid="), s.SID, x("\">\u6dfb\u52a0\u5220\u9664\u7ba1\u7406</a>\u3011<br/>"))
		}
	}
	myID := func() legacy.Text {
		read := p.UserText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		id := personalRenderMust(read(s.User, "idname"))
		r.need(p.MyID != nil)
		return personalRenderMust(p.MyID(id, s.Lang))
	}
	endTime := func() legacy.Text {
		read := p.UserNumber
		if read == nil {
			read = auth.WAPUserModelAccessors().UserNumber
		}
		site := personalRenderMust(read(s.User, "siteid"))
		user := personalRenderMust(read(s.User, "userid"))
		r.need(p.UserDate != nil)
		end := personalRenderMust(p.UserDate(s.User, "endTime"))
		r.need(p.IDEndTime != nil)
		return personalRenderMust(p.IDEndTime(site, user, end, s.Lang))
	}
	current := func() {
		add(x("\u6211\u5f53\u524d\u8eab\u4efd\u7ea7\u522b:<b>"), myID(), x("<br/>"), endTime(), x("</b><br/>"))
	}
	item := func(i int) *auth.WAPSmallTypeModel {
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
	smallNumber := func(model *auth.WAPSmallTypeModel, name string) int64 {
		if p.SmallNumber != nil {
			return personalRenderMust(p.SmallNumber(model, name))
		}
		if model == nil {
			personalRenderNull()
		}
		if name == "rank" {
			return model.Rank
		}
		return model.ID
	}
	smallText := func(model *auth.WAPSmallTypeModel) legacy.Text {
		if p.SmallText != nil {
			return personalRenderMust(p.SmallText(model, "subclassName"))
		}
		if model == nil {
			personalRenderNull()
		}
		return model.SubclassName
	}
	rows := func() {
		for i := 0; s.SmallTypes != nil; i++ {
			count := len(s.SmallTypes.Rows)
			if p.SmallCount != nil {
				count = personalRenderMust(p.SmallCount(s.SmallTypes))
			}
			if i >= count {
				break
			}
			// Each original indexer/getter is evaluated separately, before the single Append.
			id := number(smallNumber(item(i), "id"))
			name := smallText(item(i))
			r.need(p.ShowImg != nil)
			image := personalRenderMust(p.ShowImg(name))
			rank := number(smallNumber(item(i), "rank"))
			buy := number(smallNumber(item(i), "id"))
			view := number(smallNumber(item(i), "id"))
			add(x("<b>"), id, x("</b>."), image, x("_\u4e00\u4e2a\u6708(30\u5929)\u9700\uffe5"), rank, x(".00 <br/>[<a href=\""), s.HTTPStart,
				x("bbs/togroupbuy.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;toid="), buy, x("&amp;sid="), s.SID,
				x("\">\u8d2d\u4e70/\u7eed\u8d39</a>][<a href=\""), s.HTTPStart, x("bbs/togroupview.aspx?siteid="), s.SiteID,
				x("&amp;classid="), s.ClassID, x("&amp;toid="), view, x("&amp;sid="), s.SID, x("\">\u67e5\u770b\u6743\u9650</a>]<br/>"))
		}
		if s.SmallTypes == nil {
			literal("\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u6dfb\u52a0<br/>")
		}
	}
	links := func() {
		for i, link := range []struct{ path, label string }{
			{"tomoneyinfo", "\u5145\u503c\u91d1\u5e01\u89c4\u5219"}, {"totimeinfo", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"}, {"tolvlinfo", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"},
		} {
			add(x("("+string(rune('1'+i))+")<a href=\""), s.HTTPStart, x("bbs/"+link.path+".aspx?siteid="), s.SiteID,
				x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">"+link.label+"</a><br/>"))
		}
		literal("(4)\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219<br/>")
		add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))
	}
	title := "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219|\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219|Time online "
	r.top(title)
	if personalRenderEqual(s.Ver, "1") {
		add(x("<p>"), s.ERROR)
		manager()
		current()
		literal("<b>\u8eab\u4efdID.\u5206\u7c7b\u540d_\u9700\u8981RMB</b><br/>")
		literal("<b>0</b>_\u666e\u901a\u4f1a\u5458__\uffe50.00(\u9ed8\u8ba4)<br/>")
		rows()
		literal("<br/>")
		links()
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return html })
	} else {
		add(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		literal("<div class=\"subtitle\">")
		current()
		literal("</div><div class=\"content\">")
		manager()
		literal("<b>\u8eab\u4efdID.\u5206\u7c7b\u540d_\u9700\u8981RMB</b><br/>")
		literal("<b>0</b>.\u666e\u901a\u4f1a\u5458_\uffe50.00(\u9ed8\u8ba4)<br/>")
		rows()
		literal("</div>")
		web := h.web(s.ClassID)
		literal("<div class=\"mylink\">")
		links()
		if personalRenderEqual(web, "") {
			add(h.vs())
		}
		literal("</div>")
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", html) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return html })
	}
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
