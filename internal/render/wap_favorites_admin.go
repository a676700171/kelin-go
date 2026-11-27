package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPFavoritesAdminRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode func(legacy.Text) (legacy.Text, error)
	GetVS     func(*auth.WAPWMLContext) (legacy.Text, error)
}

type WAPFavoritesAdminModRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
}

func RenderWAPFavoritesAdmin(s *auth.WAPFavoritesAdminState, p WAPFavoritesAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPMyFavoritesState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	encode := func(v legacy.Text) legacy.Text {
		r.need(p.URLEncode != nil)
		return personalRenderMust(p.URLEncode(v))
	}
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	const title = "\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|\u6536\u85cf\u5939\u5206\u7c7b\u7ba1\u7406|my fav admin"
	r.top(title)
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), r.lang(t(title)), t("</div><div class=\"tip\">"))
	} else {
		put(t("<p align=\"left\">"))
	}
	if eq(s.INFO, "ADDOK") {
		put(t("<b>"), r.lang(t("\u6dfb\u52a0\u6210\u529f\uff01|\u6dfb\u52a0\u6210\u529f\uff01|add successfully!")), t("</b><br/>"))
	} else if eq(s.INFO, "NULL") {
		put(t("<b>"), r.lang(t("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!")), t("</b><br/>"))
	}
	if html {
		put(t("</div><div class=\"subtitle\">"))
	}
	put(t("<a href=\""), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
	if html {
		put(t("</div><div class=\"content\"><form name=\"f\" action=\""), s.HTTPStart, t("bbs/myfav_admin.aspx\" method=\"post\">"))
	}
	name, order := t("subjectname"), t("ordernum")
	if !html {
		name, order = cat(name, s.R), cat(order, s.R)
	}
	put(t("\u5206\u7c7b\u540d\u79f0:<br/><input type=\"text\" name=\""), name, t("\" value=\""), s.SubjectName, t("\"/><br/>\u6392\u5e8f\u53f7:<br/>"))
	put(t("<input type=\"text\" name=\""), order, t("\" value=\""), s.OrderNum, t("\" size=\"5\"/>"))
	if !html {
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/myfav_admin.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
	}
	field := func(name string, value legacy.Text) {
		prefix := "<postfield name=\""
		if html {
			prefix = "<input type=\"hidden\" name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\" />"))
	}
	field("action", t("goadd"))
	field("siteid", s.SiteID)
	field("classid", s.ClassID)
	if !html {
		field("subjectname", cat(t("$(subjectname"), s.R, t(")")))
		field("ordernum", cat(t("$(ordernum"), s.R, t(")")))
	}
	field("backurl", s.BackURL)
	field("sid", s.SID)
	label := r.lang(t("\u6dfb\u52a0|\u6dfb\u52a0|submit"))
	if html {
		put(t("<input type=\"submit\" name=\"g\" value=\""), label, t("\"/></form><hr/>"))
	} else {
		put(t("</go>"), label, t("</anchor><br/>----------<br/>"))
	}
	put(t("\u6392\u5e8f\u53f7|\u5206\u7c7b\u540d<br/>"))
	for i := 0; s.Subjects != nil && i < len(s.Subjects); i++ {
		put(num(favoritesRenderSubject(s.Subjects, i).OrderNum), t("|"), favoritesRenderSubject(s.Subjects, i).SubjectName)
		// Each URL encodes independently; the second URL rereads the live row.
		links := cat(t("[<a href=\""), s.HTTPStart, t("bbs/myfav_admin_mod.aspx?action=mod&amp;siteid="), s.SiteID,
			t("&amp;classid=0&amp;id="), num(favoritesRenderSubject(s.Subjects, i).ID), t("&amp;backurl="))
		encoded := encode(s.BackURL)
		links = cat(links, encoded, t("&amp;sid="), s.SID,
			t("\">\u4fee</a>.<a href=\""), s.HTTPStart, t("bbs/myfav_admin_del.aspx?action=del&amp;siteid="), s.SiteID,
			t("&amp;classid=0&amp;id="), num(favoritesRenderSubject(s.Subjects, i).ID), t("&amp;backurl="))
		encoded = encode(s.BackURL)
		put(links, encoded, t("&amp;sid="), s.SID,
			t("\">\u5220</a>]<br/>"))
	}
	if s.Subjects == nil {
		put(t("\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u6dfb\u52a0<br/>"))
	}
	web := t("")
	if html {
		put(t("</div>"))
		r.need(p.WEB != nil)
		web = personalRenderMust(p.WEB(s.ClassID))
		put(t("<div class=\"mylink\">"))
	} else {
		put(t("----------<br/>"))
	}
	clearLink := cat(t("<a href=\""), s.HTTPStart, t("bbs/myfav_admin_del.aspx?action=delall&amp;siteid="), s.SiteID,
		t("&amp;classid=0&amp;backurl="))
	encoded := encode(s.BackURL)
	put(clearLink, encoded, t("&amp;sid="), s.SID, t("\">\u6e05\u7a7a\u6211\u7684\u5206\u7c7b</a><br/>"))
	put(t("<a href=\""), s.HTTPStart, t("bbs/myfav.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	if eq(web, "") {
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
	}
	if html {
		put(t("</div>"))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
	} else {
		put(t("</p>"))
	}
	r.write(func() legacy.Text { return slices.Clone(body) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}

func RenderWAPFavoritesAdminMod(s *auth.WAPFavoritesAdminModState, p WAPFavoritesAdminModRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPMyFavoritesState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	book := func() *auth.WAPFavoriteSubject {
		if s.Book == nil {
			personalRenderNull()
		}
		return s.Book
	}
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	const title = "\u4fee\u6539\u5206\u7c7b|\u4fee\u6539\u5206\u7c7b|modify class"
	r.top(title)
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), r.lang(t(title)), t("</div><div class=\"tip\">"))
	} else {
		put(t("<p align=\"left\">"))
	}
	if eq(s.INFO, "MODOK") {
		put(t("<b>"), r.lang(t("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|modify successfully!")), t("</b><br/>"))
	} else if eq(s.INFO, "NULL") {
		put(t("<b>"), r.lang(t("\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u4e0d\u80fd\u4e3a\u7a7a\uff01|not null!")), t("</b><br/>"))
	}
	if html {
		put(t("</div><div class=\"subtitle\">"))
	}
	put(t("<a href=\""), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
	if html {
		put(t("</div><div class=\"content\">"))
	}
	if !eq(s.INFO, "MODOK") {
		if html {
			put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/myfav_admin_mod.aspx\" method=\"post\">"))
		}
		name, order := t("subjectname"), t("ordernum")
		if !html {
			name, order = cat(name, s.R), cat(order, s.R)
		}
		put(t("\u5206\u7c7b\u540d\u79f0:<br/><input type=\"text\" name=\""), name, t("\" value=\""), book().SubjectName, t("\"/><br/>\u6392\u5e8f\u53f7:<br/>"))
		put(t("<input type=\"text\" name=\""), order, t("\" value=\""), num(book().OrderNum), t("\" size=\"5\"/><br/>"))
		if !html {
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/myfav_admin_mod.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		}
		field := func(name string, value legacy.Text) {
			prefix := "<postfield name=\""
			if html {
				prefix = "<input type=\"hidden\" name=\""
			}
			put(t(prefix+name+"\" value=\""), value, t("\" />"))
		}
		field("action", t("gomod"))
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		field("id", s.ID)
		if !html {
			field("subjectname", cat(t("$(subjectname"), s.R, t(")")))
			field("ordernum", cat(t("$(ordernum"), s.R, t(")")))
		}
		field("backurl", s.BackURL)
		field("sid", s.SID)
		label := r.lang(t("\u4fee\u6539|\u4fee\u6539|submit"))
		if html {
			put(t("<input type=\"submit\" name=\"g\" value=\""), label, t("\"/></form>"))
		} else {
			put(t("</go>"), label, t("</anchor><br/>"))
		}
	}
	web := t("")
	if html {
		put(t("</div>"))
		r.need(p.WEB != nil)
		web = personalRenderMust(p.WEB(s.ClassID))
		put(t("<div class=\"mylink\">"))
	} else {
		put(t("----------<br/>"))
	}
	put(t("<a href=\""), s.HTTPStart, t("bbs/myfav_admin.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	if eq(web, "") {
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
	}
	if html {
		put(t("</div>"))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
	} else {
		put(t("</p>"))
	}
	r.write(func() legacy.Text { return slices.Clone(body) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
