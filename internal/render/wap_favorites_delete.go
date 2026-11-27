package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPFavoritesDeleteRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode func(legacy.Text) (legacy.Text, error)
}

func RenderWAPFavoritesDelete(s *auth.WAPFavoritesDeleteState, p WAPFavoritesDeleteRenderSteps) (bool, error) {
	return renderWAPFavoritesDelete(s, p, false)
}

func RenderWAPFavoritesSubjectDelete(s *auth.WAPFavoritesDeleteState, p WAPFavoritesDeleteRenderSteps) (bool, error) {
	return renderWAPFavoritesDelete(s, p, true)
}

func renderWAPFavoritesDelete(s *auth.WAPFavoritesDeleteState, p WAPFavoritesDeleteRenderSteps, subject bool) (ended bool, err error) {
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
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	action, parent := "favlist_del", "favlist"
	if subject {
		action, parent = "myfav_admin_del", "myfav_admin"
	}
	const title = "\u5220\u9664|\u5220\u9664|delete"
	r.top(title)
	html := !eq(s.Ver, "1")
	if html {
		put(t("<div class=\"title\">"), r.lang(t(title)), t("</div>"))
	} else {
		put(t("<p>"))
	}
	put(s.ERROR)
	if html {
		put(t("<div class=\"tip\">"))
	}
	if eq(s.INFO, "") {
		// Encoding can mutate later operands; the label runs after the URL.
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/"+action+".aspx?action=go"), s.Action,
			t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID,
			t("&amp;page="), s.Page, t("&amp;favtypeid="), s.FavoriteTypeID,
			t("&amp;backurl="))
		encoded := encode(s.BackURL)
		prefix = cat(prefix, encoded, t("&amp;sid="), s.SID, t("\">"))
		label := r.lang(t("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES"))
		put(prefix, label, t("</a><br/>"))
	} else if eq(s.INFO, "OK") {
		put(t("<b>"), r.lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!")), t("</b><br/>"))
	}
	if html {
		put(t("</div><div class=\"mylink\">"))
	}
	back := cat(t("<a href=\""), s.HTTPStart, t("bbs/"+parent+".aspx?siteid="), s.SiteID,
		t("&amp;classid="), s.ClassID, t("&amp;favtypeid="), s.FavoriteTypeID,
		t("&amp;backurl="))
	encoded := encode(s.BackURL)
	put(back, encoded, t("&amp;page="), s.Page, t("&amp;sid="), s.SID,
		t("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))
	if html {
		put(t("</div>"))
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
	} else {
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
