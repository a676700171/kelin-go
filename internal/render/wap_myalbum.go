package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPMyAlbumRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode         func(legacy.Text) (legacy.Text, error)
	GetVS             func(*auth.WAPWMLContext) (legacy.Text, error)
	ReferenceTemplate bool
}

// ReferenceTemplate selects the second package's markup and link transport;
// neither template converts the raw album body before inserting it into WEB.
func RenderWAPMyAlbum(s *auth.WAPMyAlbumState, p WAPMyAlbumRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPMyAlbumPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	encode := func(v legacy.Text) legacy.Text {
		r.need(p.URLEncode != nil)
		return personalRenderMust(p.URLEncode(v))
	}
	sid := func() legacy.Text {
		if p.ReferenceTemplate {
			return t("")
		}
		return cat(t("&amp;sid="), s.SID)
	}
	title := func() legacy.Text {
		return r.lang(cat(s.ToNickname, t("\u7684\u76f8\u518c|\u7684\u76f8\u518c|My ablum")))
	}
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	vs := func() {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
	}
	photo := func(i int) *auth.WAPMyAlbumPhoto {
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
	subject := func(i int) *auth.WAPMyAlbumSubject {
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
			put(t("<a href=\""), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, t("&amp;id="), num(photo(i).ID), sid(),
				t("\"><img src=\""), s.HTTPStart, t("album/"), photo(i).Image,
				t("\" alt=\""), photo(i).Title, t("\"/></a> "))
			if i == len(s.List)-1 {
				put(t("<br/>"))
			}
		}
		if s.List == nil {
			put(t("\u6ca1\u6709\u8bb0\u5f55<br/>"))
		}
	}
	categories := func() {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("album/albumlist.aspx?siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;smalltypeid=0&amp;touserid="), s.ToUserID,
			t("&amp;backurl="))
		encoded := encode(s.BackURL)
		put(prefix, encoded, sid(), t("\">\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709</a><br/>"))
		for i := 0; s.Subjects != nil && i < len(s.Subjects); i++ {
			prefix = cat(t("<a href=\""), s.HTTPStart, t("album/albumlist.aspx?siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, t("&amp;smalltypeid="), num(subject(i).ID),
				t("&amp;touserid="), s.ToUserID, t("&amp;backurl="))
			encoded = encode(s.BackURL)
			put(prefix, encoded, sid(), t("\">"), subject(i).Name, t("</a><br/>"))
		}
		if s.Subjects == nil {
			put(t("\u8fd8\u6ca1\u6709\u5efa\u5206\u7c7b\u3002<br/>"))
		}
	}
	source := func(bracket bool) {
		label := "\u8fd4\u56de\u6e90\u6765\u9875"
		if bracket {
			label = "[" + label + "]"
		}
		put(t("<a href=\""), s.HTTPStart, s.BackURL, sid(), t("\">"+label+"</a><br/>"))
	}
	ownerLinks := func() {
		if bookReplyRenderEqual(s.UserID, s.ToUserID) {
			put(t("<a href=\""), s.HTTPStart, t("album/admin_WAPadd.aspx?siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, sid(), t("\">\u4e0a\u4f20\u76f8\u7247</a> "))
			put(t("<a href=\""), s.HTTPStart, t("album/myalbum_admin.aspx?siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, sid(), t("\">\u6dfb\u52a0\u5206\u7c7b</a><br/>"))
		}
	}
	all := func() {
		put(t("<a href=\""), s.HTTPStart, t("album/book_list.aspx?siteid="), s.SiteID,
			t("&amp;classid=0"), sid(), t("\">\u67e5\u770b\u6240\u6709</a> "))
	}
	home := func() {
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID,
			t("&amp;classid=0"), sid(), t("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	r.write(func() legacy.Text {
		label := title()
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(label, s.WML))
	})
	if eq(s.Ver, "1") {
		put(t("<p align=\"left\">"))
		source(true)
		put(t("--\u6700\u65b0\u4e0a\u4f20--<br/>"))
		latest()
		put(t("--\u76f8\u518c\u5206\u7c7b--<br/>"))
		categories()
		put(t("----------<br/>"))
		ownerLinks()
		all()
		home()
		vs()
		put(t("</p>"))
	} else {
		put(t("<div class=\"title\">"), title(), t("</div>"))
		section := "title"
		if p.ReferenceTemplate {
			section = "subtitle"
		} else {
			put(t("<div class=\"subtitle\">"))
			source(true)
			put(t("</div>"))
		}
		put(t("<div class=\"" + section + "\">\u6700\u65b0\u4e0a\u4f20</div><div class=\"content\">"))
		latest()
		put(t("</div><div class=\"" + section + "\">\u76f8\u518c\u5206\u7c7b</div><div class=\"content\">"))
		categories()
		put(t("</div>"))
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if p.ReferenceTemplate {
			put(t("<div class=\"btBox\"><div class=\"bt1\">"))
		} else {
			put(t("<div class=\"mylink\">"))
		}
		ownerLinks()
		all()
		if p.ReferenceTemplate {
			source(false)
			put(t("</div></div>"))
		} else {
			if eq(web, "") {
				home()
				vs()
			}
			put(t("</div>"))
		}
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
