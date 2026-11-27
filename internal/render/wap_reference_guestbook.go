package render

import (
	"reflect"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceGuestbookRenderSteps struct {
	WAPBookLockRenderSteps
	ModelText               func(any, string) (legacy.Text, error)
	ModelNumber             func(any, string) (int64, error)
	IsUserManager           func(legacy.Text, legacy.Text, legacy.Text) (bool, error)
	GetGuestbookActionToken func() (legacy.Text, error)
	GetVS                   func(*auth.WAPWMLContext) (legacy.Text, error)
}

// Keep the source builder, model reads and Response calls in ASPX order.
func RenderWAPReferenceGuestbook(s *auth.WAPReferenceGuestbookState, p WAPReferenceGuestbookRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceGuestbookPending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := personalRenderEqual
	put := func(values ...legacy.Text) { s.StrHTML = append(s.StrHTML, cat(values...)...) }
	num := func(value int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(value)) }
	checkModel := func(model any) {
		if model == nil || reflect.ValueOf(model).Kind() == reflect.Pointer && reflect.ValueOf(model).IsNil() {
			personalRenderNull()
		}
	}
	text := func(model any, field string) legacy.Text {
		checkModel(model)
		r.need(p.ModelText != nil)
		return personalRenderMust(p.ModelText(model, field))
	}
	number := func(model any, field string) int64 {
		checkModel(model)
		r.need(p.ModelNumber != nil)
		return personalRenderMust(p.ModelNumber(model, field))
	}
	token := func() legacy.Text {
		r.need(p.GetGuestbookActionToken != nil)
		return personalRenderMust(p.GetGuestbookActionToken())
	}
	row := func(i int) *auth.WAPReferenceGuestbookItem {
		if s.List == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.List) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		if s.List[i] == nil {
			personalRenderNull()
		}
		return s.List[i]
	}
	r.top("\u7559\u8a00\u677f|\u7559\u8a00\u677f|GuessBook")
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p align=\""), text(s.Class, "position"), t("\">"))
	} else {
		put(t("<div class=\"subtitle\">"), r.lang(t("\u7559\u8a00\u677f|\u7559\u8a00\u677f|GuessBook")), t("</div>"))
	}
	put(s.ERROR)
	if !wml && !eq(s.INFO, "") {
		put(t("<div class=\"tip\">"))
	}
	switch {
	case eq(s.INFO, "OK"):
		put(t("<b>\u7559\u8a00\u6210\u529f\uff01</b><br/> "))
		if number(s.Site, "isCheck") == 1 {
			put(t("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> <br/>"))
		}
	case eq(s.INFO, "NULL"):
		put(t("<b>\u7559\u8a00\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01</b><br/>"))
	case eq(s.INFO, "REPEAT"):
		put(t("<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>"))
	case eq(s.INFO, "WAITING"):
		put(t("<b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, t("\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>"))
	case eq(s.INFO, "MAX"):
		put(t("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u8d85\u8fc7\u4e00\u5929\u7559\u8a00\u603b\u6570"), s.CheckZoneReCount, t("\u6761\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><br/>"))
	case eq(s.INFO, "LOCK"):
		put(t("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01</b><br/>"))
	}
	if !wml && !eq(s.INFO, "") {
		put(t("</div>"))
	}
	back := func() {
		put(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	}
	order := func(kind string) {
		label := "\u6309\u6700\u65b0\u56de\u590d"
		if kind == "1" {
			label = "\u6309\u6700\u65e9\u56de\u590d"
		}
		put(t("href=\""), s.HTTPStart, t("bbs/userguessbook.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), num(s.CurrentPage), t("&amp;touserid="), s.ToUserID, t("&amp;ot="+kind+"&amp;go="), s.R, t("\">"+label+"</a> "))
	}
	if wml {
		back()
		put(t("<a "))
		if eq(s.OT, "1") {
			order("0")
		} else {
			order("1")
		}
		put(t("<br/>"))
	} else {
		put(t("<div class=\"content\">"))
		put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/userguessbook.aspx\" method=\"post\">"))
	}
	put(t("<a href=\""), s.HTTPStart, t("bbs/userguessbook_pic.aspx?action=class&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), num(s.CurrentPage), t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT, t("&amp;go="), s.R, t("\"><img src=\""), s.HTTPStart, t("bbs/face/"), s.Face, t(".gif\" alt=\"\u8868\u60c5\"/></a>"))
	if wml {
		put(t("<input emptyok=\"true\" name=\"con"), s.R, t("tent\" value=\"\" maxlength=\"300\"/><br/>"))
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/userguessbook.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	} else {
		put(t("<textarea name=\"content\" maxlength=\"1000\" rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>"))
	}
	field := func(name string, value legacy.Text) {
		if wml {
			put(t("<postfield name=\""+name+"\" value=\""), value, t("\"/>"))
		} else {
			put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\"/>"))
		}
	}
	field("action", t("add"))
	// Capture the field prefix before the token getter; later fields stay live.
	prefix := t("<input type=\"hidden\" name=\"actiontoken\" value=\"")
	if wml {
		prefix = t("<postfield name=\"actiontoken\" value=\"")
	}
	put(prefix, token(), t("\"/>"))
	field("touserid", s.ToUserID)
	field("siteid", s.SiteID)
	if wml {
		field("content", cat(t("$(con"), s.R, t("tent)")))
	}
	field("face", s.Face)
	field("classid", s.ClassID)
	field("sid", s.SID)
	if wml {
		put(t("</go>\u6211\u8981\u7559\u8a00</anchor> "))
		put(t("<br/>"))
		put(s.LinkTOP)
	} else {
		put(t("<input type=\"submit\" class=\"btn\" name=\"g\" value=\"\u6211\u8981\u7559\u8a00\"/>"))
		put(t("</form></div>"))
		put(t("<div class=\"btBox\"><div class=\"bt2\">"))
		put(t("<a "))
		if !eq(s.OT, "1") {
			put(t("class=\"btSelect\" "))
		}
		order("0")
		put(t("<a "))
		if eq(s.OT, "1") {
			put(t("class=\"btSelect\" "))
		}
		order("1")
		put(t("</div></div>"))
		put(t("<!--listS-->"))
	}
	s.KK = s.KK + (s.CurrentPage-1)*s.PageSize - 1
	for i := 0; s.List != nil && i < len(s.List); i++ {
		if !wml {
			if i%2 == 0 {
				put(t("<div class=\"line1\">"))
			} else {
				put(t("<div class=\"line2\">"))
			}
		}
		if eq(s.OT, "1") {
			s.Index = s.KK + 1
		} else {
			s.Index = s.Total - s.KK
		}
		if wml {
			put(t("["), num(s.Index), t("\u697c]"))
		} else {
			put(t("["), num(s.Index), t("\u697c] "))
		}
		put(t("[<a href=\""), s.HTTPStart, t("bbs/userguessbook_re.aspx?action=go&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), s.ToUserID, t("&amp;page="), num(s.CurrentPage), t("&amp;reid="), num(row(i).ID), t("&amp;ot="), s.OT, t("\">\u56de</a>]"))
		viewer := s.UserID
		spaceOwner := num(row(i).UserID)
		owner := viewer != nil && slices.Equal(viewer, spaceOwner)
		if !owner {
			user := s.UserID
			level := text(s.User, "managerlvl")
			r.need(p.IsUserManager != nil)
			owner = personalRenderMust(p.IsUserManager(user, level, t("")))
		}
		if owner {
			put(t("[<a href=\""), s.HTTPStart, t("bbs/userguessbook_del.aspx?action=go&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;page="), num(s.CurrentPage), t("&amp;reid="), num(row(i).ID), t("&amp;touserid="), s.ToUserID, t("&amp;ot="), s.OT, t("\">\u5220</a>]"))
		}
		if wml {
			put(row(i).Content, t("<br/>----------<br/>"))
		} else {
			put(row(i).Content)
			put(t("</div>"))
		}
		s.KK++
	}
	if s.List == nil {
		if wml {
			put(t("\u6682\u65e0\u7559\u8a00\u8bb0\u5f55\uff01<br/>"))
		} else {
			put(t("<div class=\"tip\">\u6682\u65e0\u7559\u8a00\u8bb0\u5f55\uff01</div>"))
		}
	}
	if !wml {
		put(t("<!--listE-->"))
	}
	put(s.LinkURL)
	if !wml {
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			body := slices.Clone(s.StrHTML)
			r.clear()
			r.write(func() legacy.Text { return r.convert(personalRenderReplace(web, "[view]", body)) })
			return true, r.end()
		}
		put(t("<div class=\"btBox\"><div class=\"bt2\">"))
	}
	back()
	put(t("<a href=\""), s.HTTPStart, t("myfile.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("\">\u6211\u7684\u5730\u76d8</a>"))
	if wml {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
		put(t("</p>"))
	} else {
		put(t("</div></div>"))
	}
	r.write(func() legacy.Text { return r.convert(slices.Clone(s.StrHTML)) })
	r.write(func() legacy.Text { r.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	r.literal("\r\n")
	return false, nil
}
