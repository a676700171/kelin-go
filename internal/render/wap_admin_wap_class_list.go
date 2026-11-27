package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPAdminWAPClassListRenderSteps struct {
	WAPMobileAdminRenderSteps
	Classes     func() (*auth.WAPClassList, error)
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	ClassNumber func(*auth.WAPClassModel, string) (int64, error)
}

func RenderWAPAdminWAPClassList(s *auth.WAPAdminWAPClassListState, p WAPAdminWAPClassListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAdminWAPClassListPending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	classes := func() *auth.WAPClassList {
		if p.Classes != nil {
			return personalRenderMust(p.Classes())
		}
		return s.ClassList
	}
	count := func() int {
		list := classes()
		if list == nil {
			personalRenderNull()
		}
		return len(list.Rows)
	}
	item := func(i int) *auth.WAPClassModel {
		list := classes()
		if list == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(list.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return list.Rows[i]
	}
	number := func(i int, name string) legacy.Text {
		model := item(i)
		var value int64
		if p.ClassNumber != nil {
			value = personalRenderMust(p.ClassNumber(model, name))
		} else {
			if model == nil {
				personalRenderNull()
			}
			switch name {
			case "classid":
				value = model.ClassID
			case "total":
				value = model.Total
			default:
				r.need(false)
			}
		}
		return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(value))
	}
	name := func(i int) legacy.Text {
		model := item(i)
		if p.ClassText != nil {
			return personalRenderMust(p.ClassText(model, "classname"))
		}
		if model == nil {
			personalRenderNull()
		}
		return model.Name
	}
	vs := func() {
		r.write(func() legacy.Text {
			r.need(p.VS != nil)
			return personalRenderMust(p.VS(s.WML))
		})
	}
	footer := func() {
		r.write(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("admin/admin_waplist.aspx?siteid="), s.SiteID, t("&amp;userid="), s.UserID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
	}
	// The template captures this URL before Top/GetLang, but reads its footer live.
	str := cat(s.HTTPStart, s.GoPath, t("?action=wapAdmin&amp;sid="), s.SID, t("&amp;siteid="), s.SiteID)
	r.top("\u680f\u76ee\u5217\u8868|\u6b04\u76ee\u5217\u8868|menu-list")
	if personalRenderEqual(s.Ver, "1") {
		r.literal("<p>")
		r.literal("\u680f\u76eeID_\u680f\u76ee\u540d\u79f0\uff1a<br />")
		r.write(func() legacy.Text {
			return cat(t("0_<a href=\""), str, t("&amp;classid=0\">\u6240\u6709"), s.GoPathName, t("\u680f\u76ee</a><br />"))
		})
		for i := 0; classes() != nil && i < count(); i++ {
			r.write(func() legacy.Text {
				return cat(number(i, "classid"), t("_<a href=\""), str, t("&amp;classid="), number(i, "classid"), t("\">"), name(i), t("("), number(i, "total"), t("\u6761)</a><br/>"))
			})
		}
		r.literal("<br/>----------<br/>")
		footer()
		vs()
		r.literal("</p>")
	} else {
		r.literal("<div class=\"title\">")
		r.literal("\u680f\u76eeID_\u680f\u76ee\u540d\u79f0\uff1a</div>")
		r.literal("<div class=\"content\">")
		r.write(func() legacy.Text {
			return cat(t("0_<a href=\""), str, t("&amp;classid=0\">\u6240\u6709"), s.GoPathName, t("\u680f\u76ee</a><br/>"))
		})
		for i := 0; classes() != nil && i < count(); i++ {
			r.write(func() legacy.Text {
				return cat(number(i, "classid"), t("_<a href=\""), str, t("&amp;classid="), number(i, "classid"), t("\">"), name(i), t("("), number(i, "total"), t("\u6761)</a><br/>"))
			})
		}
		r.literal("</div>")
		r.literal("<div class=\"mylink\">")
		footer()
		vs()
		r.literal("</div>")
	}
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n")
	return false, nil
}
