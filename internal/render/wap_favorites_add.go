package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPFavoritesAddRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
}

func favoritesRenderSubject(list []*auth.WAPFavoriteSubject, i int) *auth.WAPFavoriteSubject {
	if list == nil {
		personalRenderNull()
	}
	if i < 0 || i >= len(list) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if list[i] == nil {
		personalRenderNull()
	}
	return list[i]
}

// The first add template appends ERROR after body Write, without writing it.
func RenderWAPFavoritesAdd(s *auth.WAPFavoritesAddState, p WAPFavoritesAddRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPMyFavoritesState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	const title = "\u6dfb\u52a0\u6536\u85cf|\u6dfb\u52a0\u6536\u85cf|add favlist"
	r.top(title)
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), r.lang(t(title)), t("</div>"))
		put(t("<div class=\"tip\">"))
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
	put(t("<a href=\""), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a>"))
	if html {
		put(t("</div><div class=\"content\">"))
	} else {
		put(t("<br/>"))
	}
	// INFO is read again after the message's GetLang callback, as in ASPX.
	if !eq(s.INFO, "ADDOK") {
		if html {
			put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/favlist_add.aspx\" method=\"post\">"))
		}
		name := t("favtypeid")
		if !html {
			name = cat(name, s.R)
		}
		put(t("<select name=\""), name, t("\" value=\""), s.FavoriteTypeID, t("\">"))
		put(t("<option value=\"0\">0_\u7cfb\u7edf\u5206\u7c7b\u6240\u6709</option>"))
		for i := 0; s.ClassList != nil && i < len(s.ClassList); i++ {
			put(t("<option value=\""), num(favoritesRenderSubject(s.ClassList, i).ID), t("\">"), num(favoritesRenderSubject(s.ClassList, i).ID), t("_"), favoritesRenderSubject(s.ClassList, i).SubjectName, t("</option>"))
		}
		put(t("</select><br/>\u8bf4\u660e*:<br/>"))
		name = t("title")
		if !html {
			name = cat(name, s.R)
		}
		put(t("<input type=\"text\" name=\""), name, t("\" value=\""), s.Title, t("\"/><br/>\u5730\u5740*:<br/>"))
		name = t("url")
		if !html {
			name = cat(name, s.R)
		}
		put(t("<input type=\"text\" name=\""), name, t("\" value=\""), s.URL, t("\"/><br/>"))
		field := func(name string, value legacy.Text) {
			prefix := "<postfield name=\""
			if html {
				prefix = "<input type=\"hidden\" name=\""
			}
			put(t(prefix+name+"\" value=\""), value, t("\" />"))
		}
		if !html {
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/favlist_add.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		}
		field("action", t("goadd"))
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		if !html {
			field("title", cat(t("$(title"), s.R, t(")")))
			field("url", cat(t("$(url"), s.R, t(")")))
			field("favtypeid", cat(t("$(favtypeid"), s.R, t(")")))
		}
		field("backurl", s.BackURL)
		field("sid", s.SID)
		label := r.lang(t("\u6dfb\u52a0|\u6dfb\u52a0|submit"))
		if html {
			put(t("<input type=\"submit\" name=\"g\" value=\""), label, t("\"/>"))
			put(t("</form>"))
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
	put(t("<a href=\""), s.HTTPStart, t("bbs/favlist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), s.FavoriteTypeID, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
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
	put(s.ERROR)
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
