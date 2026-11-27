package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPMyFavoritesRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode func(legacy.Text) (legacy.Text, error)
	GetVS     func(*auth.WAPWMLContext) (legacy.Text, error)
}

// The first myFav.aspx converts only WEB, before replacing its raw [view] body.
func RenderWAPMyFavorites(s *auth.WAPMyFavoritesState, p WAPMyFavoritesRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPFavoritesPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	encode := func(v legacy.Text) legacy.Text {
		r.need(p.URLEncode != nil)
		return personalRenderMust(p.URLEncode(v))
	}
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	vs := func() {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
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
	subject := func(i int) *auth.WAPFavoriteSubject {
		if s.Subjects == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.Subjects) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		if s.Subjects[i] == nil {
			personalRenderNull()
		}
		return s.Subjects[i]
	}
	latest := func() {
		for i := 0; s.List != nil && i < len(s.List); i++ {
			s.Index += s.KK
			put(num(s.Index), t("."))
			put(t("<a href=\""), s.HTTPStart, detail(i).URL, t("&amp;sid="), s.SID, t("\">"), detail(i).Title, t("</a><br/>"))
		}
		if s.List == nil {
			put(t("\u6ca1\u6709\u8bb0\u5f55<br/>"))
		}
	}
	categories := func() {
		put(t("<a href=\""), s.HTTPStart, t("bbs/favlist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid=0&amp;backurl="), encode(s.BackURL), t("&amp;sid="), s.SID, t("\">\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709</a><br/>"))
		for i := 0; s.Subjects != nil && i < len(s.Subjects); i++ {
			put(t("<a href=\""), s.HTTPStart, t("bbs/favlist.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;favtypeid="), num(subject(i).ID), t("&amp;backurl="), encode(s.BackURL), t("&amp;sid="), s.SID, t("\">"), subject(i).SubjectName, t("</a><br/>"))
		}
		if s.Subjects == nil {
			put(t("\u6ca1\u6709\u5efa\u5206\u7c7b\uff0c\u8bf7\u5148\u5efa\u7acb<br/>"))
		}
	}
	source := func(bracket bool, br bool) {
		label := "\u8fd4\u56de\u6e90\u6765\u9875"
		if bracket {
			label = "[" + label + "]"
		}
		tail := " "
		if br {
			tail = "<br/>"
		}
		put(t("<a href=\""), s.HTTPStart, s.BackURL, t("&amp;sid="), s.SID, t("\">"+label+"</a>"+tail))
	}
	add := func() {
		put(t("<a href=\""), s.HTTPStart, t("bbs/favlist_add.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u6dfb\u52a0\u6536\u85cf</a> "))
		put(t("<a href=\""), s.HTTPStart, t("bbs/myfav_admin.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u6dfb\u52a0\u5206\u7c7b</a><br/>"))
	}
	home := func() {
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	const title = "\u6211\u7684\u6536\u85cf|\u6211\u7684\u6536\u85cf|my fav"
	r.top(title)
	if eq(s.Ver, "1") {
		put(t("<p align=\"left\">"))
		source(true, true)
		put(t("--\u6700\u65b0\u6536\u85cf--<br/>"))
		latest()
		put(t("--\u6211\u7684\u5206\u7c7b--<br/>"))
		categories()
		put(t("----------<br/>"))
		add()
		source(false, false)
		home()
		vs()
		put(t("</p>"))
	} else {
		put(t("<div class=\"title\">"), r.lang(t(title)), t("</div><div class=\"subtitle\">"))
		source(true, true)
		put(t("</div><div class=\"title\">\u6700\u65b0\u6536\u85cf</div><div class=\"content\">"))
		latest()
		put(t("</div><div class=\"title\">\u6211\u7684\u5206\u7c7b</div><div class=\"content\">"))
		categories()
		put(t("</div>"))
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		put(t("<div class=\"mylink\">"))
		add()
		source(false, false)
		if eq(web, "") {
			home()
			vs()
		}
		put(t("</div>"))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			return true, r.end()
		}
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
