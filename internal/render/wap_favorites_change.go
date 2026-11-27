package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPFavoritesChangeRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
}

func RenderWAPFavoritesChange(s *auth.WAPFavoritesChangeState, p WAPFavoritesChangeRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPMyFavoritesState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	r.top("\u8f6c\u79fb\u5206\u7c7b|\u8f49\u79fb\u5206\u7c7b|Transfer part")
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), r.lang(t("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation")), t("</div>"))
		put(t("<div class=\"tip\">"))
	} else {
		put(t("<p>"))
	}
	put(s.ERROR)
	link := func(category, page legacy.Text, label, before, after string) {
		// URL operands precede GetLang in the original single Append.
		prefix := cat(t(before+"<a href=\""), s.HTTPStart, t("bbs/favlist.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;favtypeid="), category, t("&amp;page="), page, t("&amp;sid="), s.SID, t("\">"))
		text := r.lang(t(label))
		put(prefix, text, t("</a>"+after))
	}
	if eq(s.INFO, "OK") {
		put(t("<b>"))
		put(r.lang(t("\u8f6c\u79fb\u6210\u529f\uff01|\u8f49\u79fb\u6210\u529f\uff01|Transfer modified")))
		put(t("</b><br/>"))
		link(s.FavoriteTypeID, s.Page, "\u8fd4\u56de\u539f\u5217\u8868|\u8fd4\u56de\u539f\u5217\u8868|Return to Original list", "", "<br/>")
		link(s.ToFavoriteTypeID, t("1"), "\u8fd4\u56de\u8f6c\u79fb\u5217\u8868|\u8fd4\u56de\u5217\u8868|Return to new list", "", "<br/>")
	} else if eq(s.INFO, "NULL") {
		put(t("<b>"))
		put(r.lang(t("\u8bf7\u9009\u62e9\u5206\u7c7b\uff01|\u8acb\u9078\u64c7\u5206\u7c7b\uff01|Please select the part!")))
		put(t("</b>"))
		if !html {
			put(t("<br/>"))
		}
	}
	if html {
		put(t("</div><div class=\"content\">"))
	}
	label := r.lang(t("\u539f\u5206\u7c7bID|\u539f\u5206\u7c7bID|Original classID"))
	put(label, t(": "), s.FavoriteTypeID, t("<br/>"))
	put(r.lang(t("\u8f6c\u79fb\u540e\u5206\u7c7b|\u8f49\u79fb\u5f8c\u5206\u7c7b|Change ClassID")), t("*:<br/>"))
	if html {
		put(t("<form name=\"go\" action=\""), s.HTTPStart, t("bbs/favlist_change.aspx\" method=\"post\">"))
	}
	name := t("tofavtypeid")
	if !html {
		name = cat(name, s.R)
	}
	put(t("<select name=\""), name, t("\" value=\""), s.FavoriteTypeID, t("\">"))
	put(t("<option value=\"0\">0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709</option>"))
	for i := 0; s.ClassList != nil && i < len(s.ClassList); i++ {
		put(t("<option value=\""), num(favoritesRenderSubject(s.ClassList, i).ID), t("\">"), num(favoritesRenderSubject(s.ClassList, i).ID), t("_"), favoritesRenderSubject(s.ClassList, i).SubjectName, t("</option>"))
	}
	put(t("</select><br/>"))
	field := func(name string, value legacy.Text) {
		prefix := "<postfield name=\""
		if html {
			prefix = "<input type=\"hidden\" name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\"/>"))
	}
	if !html {
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/favlist_change.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	}
	field("action", t("gomod"))
	field("id", s.ID)
	field("classid", s.ClassID)
	field("siteid", s.SiteID)
	field("page", s.Page)
	field("favtypeid", s.FavoriteTypeID)
	if !html {
		field("tofavtypeid", cat(t("$(tofavtypeid"), s.R, t(")")))
	}
	field("sid", s.SID)
	label = r.lang(t("\u786e \u5b9a|\u78ba \u5b9a|sure? really"))
	if html {
		put(t("<input type=\"submit\" name=\"bt\" value=\""), label, t("\"/>"))
		put(t("</form></div>"))
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		put(t("<div class=\"mylink\">"))
		link(s.FavoriteTypeID, s.Page, "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "<br/>", "")
		if eq(web, "") {
			r.need(p.GetVS != nil)
			put(personalRenderMust(p.GetVS(s.WML)))
		}
		put(t("</div>"))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
	} else {
		put(t("</go>"), label, t("</anchor><br/><br/>"))
		link(s.FavoriteTypeID, s.Page, "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "<br/>", "")
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
		put(t("</p>"))
	}
	r.write(func() legacy.Text { return slices.Clone(body) })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
