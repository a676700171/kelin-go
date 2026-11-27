package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPFavoritesListRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode    func(legacy.Text) (legacy.Text, error)
	GetVS        func(*auth.WAPWMLContext) (legacy.Text, error)
	IndexOf      auth.WAPCultureIndexOf
	DateTimeText func(legacy.CLRDateTimeValue) (legacy.Text, error)
}

// Preserve the first FavList.aspx's culture search and WEB-before-footer branch.
func RenderWAPFavoritesList(s *auth.WAPFavoritesListState, p WAPFavoritesListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPMyFavoritesState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	encode := func(v legacy.Text) legacy.Text {
		r.need(p.URLEncode != nil)
		return personalRenderMust(p.URLEncode(v))
	}
	date := func(v legacy.CLRDateTimeValue) legacy.Text {
		r.need(p.DateTimeText != nil)
		return personalRenderMust(p.DateTimeText(v))
	}
	detail := func(i int) *auth.WAPFavoriteDetail {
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
	r.literal("\r\n")
	title := t("")
	if eq(s.FavoriteTypeID, "0") {
		title = r.lang(t("\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709||"))
	} else if s.Book != nil {
		title = s.Book.SubjectName
	}
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	r.write(func() legacy.Text {
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), title, t("</div><div class=\"subtitle\">"))
	} else {
		put(t("<p align=\"left\">"))
	}
	put(t("<a href=\""), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
	if html {
		put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/favlist.aspx\" method=\"post\">"))
	}
	put(t("\u5173\u952e\u5b57:<input type=\"text\" name=\"key\" value=\""), s.Key, t("\" size=\"5\"/>"))
	field := func(name string, value legacy.Text) {
		prefix := "<postfield name=\""
		if html {
			prefix = "<input type=\"hidden\" name=\""
		}
		put(t(prefix+name+"\" value=\""), value, t("\" />"))
	}
	if !html {
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/favlist.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
	}
	field("action", t("class"))
	field("siteid", s.SiteID)
	field("classid", s.ClassID)
	if !html {
		field("key", t("$(key)"))
	}
	field("backurl", s.BackURL)
	field("favtypeid", s.FavoriteTypeID)
	field("sid", s.SID)
	search := r.lang(t("\u641c\u7d22|\u641c\u7d22|Search"))
	if html {
		put(t("<input type=\"submit\" name=\"f\" value=\""), search, t("\"/>"))
		put(t("</form></div>"))
	} else {
		put(t("</go>"), search, t("</anchor><br/>"))
		put(t("---------<br/>"))
	}
	put(s.LinkTOP)
	for i := 0; s.List != nil && i < len(s.List); i++ {
		if html {
			if i%2 == 0 {
				put(t("<div class=\"line1\">"))
			} else {
				put(t("<div class=\"line2\">"))
			}
		}
		s.Index += s.KK
		put(num(s.Index), t("."))
		url := detail(i).URL
		if url == nil {
			personalRenderNull()
		}
		r.need(p.IndexOf != nil)
		if personalRenderMust(p.IndexOf(url, t("http://"))) >= 0 {
			put(t("<a href=\""), detail(i).URL, t("\">"), detail(i).Title, t("</a>"))
		} else {
			put(t("<a href=\""), s.HTTPStart, detail(i).URL, t("&amp;sid="), s.SID, t("\">"), detail(i).Title, t("</a>"))
		}
		// Each concatenation snapshots earlier operands before a callback. The
		// original single Append must not publish a partial transfer/delete link.
		links := cat(t("[<a href=\""), s.HTTPStart, t("bbs/favlist_change.aspx?action=del&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), s.FavoriteTypeID, t("&amp;id="), num(detail(i).ID), t("&amp;page="), num(s.CurrentPage), t("&amp;backurl="))
		links = cat(links, encode(s.BackURL))
		links = cat(links, t("&amp;sid="), s.SID, t("\">\u8f6c\u79fb</a>.<a href=\""), s.HTTPStart, t("bbs/favlist_del.aspx?action=del&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), s.FavoriteTypeID, t("&amp;id="), num(detail(i).ID), t("&amp;backurl="))
		links = cat(links, encode(s.BackURL))
		put(links, t("&amp;page="), num(s.CurrentPage), t("&amp;sid="), s.SID, t("\">\u5220\u9664</a>]<br/>"))
		ending := ")<br/>"
		if html {
			ending = ")</div>"
		}
		put(t("("), date(detail(i).AddDate), t(ending))
	}
	if s.List == nil {
		if html {
			put(t("<div class=\"tip\">\u6ca1\u6709\u8bb0\u5f55</div>"))
		} else {
			put(t("\u6ca1\u6709\u8bb0\u5f55<br/>"))
		}
	}
	put(s.LinkURL)
	if html {
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
		put(t("<div class=\"mylink\">"))
	}
	put(t("<a href=\""), s.HTTPStart, t("bbs/favlist_add.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), s.FavoriteTypeID, t("&amp;sid="), s.SID, t("\">\u6dfb\u52a0\u672c\u5206\u7c7b\u6536\u85cf</a><br/>"))
	clear := cat(t("<a href=\""), s.HTTPStart, t("bbs/favlist_del.aspx?action=delall&amp;siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), s.FavoriteTypeID, t("&amp;backurl="))
	clear = cat(clear, encode(s.BackURL))
	put(clear, t("&amp;sid="), s.SID, t("\">\u6e05\u7a7a"), title, t("</a><br/>"))
	upper := cat(t("<a href=\""), s.HTTPStart, t("bbs/myfav.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;backurl="))
	upper = cat(upper, encode(s.BackURL))
	put(upper, t("&amp;sid="), s.SID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
	r.need(p.GetVS != nil)
	put(personalRenderMust(p.GetVS(s.WML)))
	if html {
		put(t("</div>"))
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
