package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WEB binds ShowWEB_list. The two date callbacks are distinct CLR formats.
type WAPAlbumBookListRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS                     func(*auth.WAPWMLContext) (legacy.Text, error)
	DateText, GeneralDateText func(legacy.CLRDateTimeValue) (legacy.Text, error)
	RewriteOpen               func() (legacy.Text, error)
	StartsWith                auth.WAPCultureStartsWith
	Lower                     func(legacy.Text) (legacy.Text, error)
	GetListLayout             func([]*auth.WAPListLayoutItem, legacy.Text, *auth.WAPWMLContext, legacy.Text) (legacy.Text, error)
	IndexOf                   auth.WAPCultureIndexOf
	ReferenceTemplate         bool
}

type wapAlbumBookListRenderRuntime struct {
	s   *auth.WAPAlbumBookListState
	p   WAPAlbumBookListRenderSteps
	r   wapPersonalRenderRuntime
	wml bool
}

func (r wapAlbumBookListRenderRuntime) class() *auth.WAPClassModel {
	if r.s.Class == nil {
		personalRenderNull()
	}
	return r.s.Class
}

func (r wapAlbumBookListRenderRuntime) ad() *auth.WAPAdShowModel {
	if r.s.Ad == nil {
		personalRenderNull()
	}
	return r.s.Ad
}

func (r wapAlbumBookListRenderRuntime) photo(i int) *auth.WAPAlbumBook {
	if r.s.List == nil {
		personalRenderNull()
	}
	if i < 0 || i >= len(r.s.List) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.List[i] == nil {
		personalRenderNull()
	}
	return r.s.List[i]
}

func (r wapAlbumBookListRenderRuntime) category(i int) *auth.WAPClassModel {
	if r.s.ClassList == nil {
		personalRenderNull()
	}
	if i < 0 || i >= len(r.s.ClassList) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.ClassList[i] == nil {
		personalRenderNull()
	}
	return r.s.ClassList[i]
}

// Append captures the original StringBuilder before evaluating callbacks.
func (r wapAlbumBookListRenderRuntime) append(build func() legacy.Text) {
	receiver := r.s.HTML
	value := build()
	if receiver == nil {
		personalRenderNull()
	}
	*receiver = append(*receiver, value...)
}

func (r wapAlbumBookListRenderRuntime) raw(value string) {
	r.append(func() legacy.Text { return legacy.TextFromString(value) })
}

func (r wapAlbumBookListRenderRuntime) body() legacy.Text {
	if r.s.HTML == nil {
		personalRenderNull()
	}
	return append(legacy.Text{}, (*r.s.HTML)...)
}

func (r wapAlbumBookListRenderRuntime) convert(value legacy.Text) legacy.Text {
	r.r.need(r.p.Convert != nil)
	return personalRenderMust(r.p.Convert(value, r.s.WML))
}

func (r wapAlbumBookListRenderRuntime) sid() legacy.Text {
	if r.p.ReferenceTemplate {
		return legacy.TextFromString("")
	}
	return bookReplyRenderConcat(legacy.TextFromString("&amp;sid="), r.s.SID)
}

func (r wapAlbumBookListRenderRuntime) rewrite() bool {
	r.r.need(r.p.RewriteOpen != nil)
	return personalRenderEqual(personalRenderMust(r.p.RewriteOpen()), "1")
}

func (r wapAlbumBookListRenderRuntime) starts(value legacy.Text, prefix string) bool {
	if value == nil {
		personalRenderNull()
	}
	r.r.need(r.p.StartsWith != nil)
	return personalRenderMust(r.p.StartsWith(value, legacy.TextFromString(prefix)))
}

func (r wapAlbumBookListRenderRuntime) advertisement(top bool) {
	value := r.ad().SecondShowDown
	if top {
		value = r.ad().SecondShowTop
	}
	if !personalRenderEqual(value, "") {
		r.append(func() legacy.Text {
			value := r.ad().SecondShowDown
			if top {
				value = r.ad().SecondShowTop
			}
			if r.wml {
				return bookReplyRenderConcat(value, legacy.TextFromString("<br/>"))
			}
			return value
		})
	}
}

func (r wapAlbumBookListRenderRuntime) heading() {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	if !personalRenderEqual(r.class().SiteImg, "UploadFiles/no.gif") && !personalRenderEqual(r.class().SiteImg, "NetImages/no.gif") {
		r.append(func() legacy.Text {
			if r.wml {
				return cat(t("<img src=\""), s.HTTPStart, r.class().SiteImg, t("\" alt=\"LOGO\"/><br/>"))
			}
			return cat(t("<div class=\"logo\"><img src=\""), s.HTTPStart, r.class().SiteImg, t("\" alt=\"LOGO\"/></div>"))
		})
	}
	if !personalRenderEqual(r.class().Introduce, "") {
		r.append(func() legacy.Text {
			if r.wml {
				return cat(r.class().Introduce, t("<br/>"))
			}
			return r.class().Introduce
		})
	}
	r.advertisement(true)
	if !r.wml && r.p.ReferenceTemplate {
		r.raw("<!--web-->")
		r.raw("<div class=\"btBox\"><div class=\"bt2\">")
		r.append(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("album/book_list.aspx?siteid="), s.SiteID, t("&amp;classid=0\">\u6240\u6709\u76f8\u7247</a>"))
		})
		r.upload(false)
		r.raw("</div></div>")
		return
	}
	if r.wml {
		r.append(func() legacy.Text { return cat(t("<select name=\"sort\" value=\""), s.ClassID, t("\">")) })
		r.append(func() legacy.Text {
			return cat(t("<option value=\"0\" onpick=\""), s.HTTPStart, t("album/book_list.aspx?classid=0&amp;siteid="), s.SiteID, r.sid(), t("\">\u6240\u6709</option>"))
		})
	} else {
		r.raw("<div class=\"subtitle\">")
		r.append(func() legacy.Text {
			return cat(t("<form name=\"f\" action=\""), s.HTTPStart, t("album/book_list.aspx\" method=\"get\">"))
		})
		r.raw("<select name=\"classid\">")
		r.append(func() legacy.Text { return cat(t("<option value=\""), s.ClassID, t("\">"), s.ClassID, t("</option>")) })
		r.raw("<option value=\"0\">0_\u6240\u6709</option>")
	}
	for i := 0; s.ClassList != nil && i < len(s.ClassList); i++ {
		r.append(func() legacy.Text {
			if r.wml {
				return cat(t("<option value=\""), albumBookViewNumber(r.category(i).ClassID), t("\" onpick=\""), s.HTTPStart, t("album/book_list.aspx?classid="), albumBookViewNumber(r.category(i).ClassID), t("&amp;siteid="), s.SiteID, r.sid(), t("\">"), r.category(i).Name, t("</option>"))
			}
			return cat(t("<option value=\""), albumBookViewNumber(r.category(i).ClassID), t("\">"), albumBookViewNumber(r.category(i).ClassID), t("_"), r.category(i).Name, t("</option>"))
		})
	}
	r.raw("</select>")
	if !r.wml {
		r.append(func() legacy.Text {
			return cat(t("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, t("\"/>"))
		})
		r.append(func() legacy.Text { return cat(t("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, t("\"/>")) })
		r.raw("<input type=\"submit\" name=\"g\" value=\"\u786e\u5b9a\"/>")
	}
	r.upload(true)
	if !r.wml {
		r.raw("</form>")
		r.raw("</div>")
	}
}

func (r wapAlbumBookListRenderRuntime) upload(dash bool) {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	r.append(func() legacy.Text {
		prefix, suffix := "<a href=\"", "</a>"
		if dash {
			prefix = "-" + prefix
		}
		if r.wml {
			suffix += "<br/>"
		}
		return cat(t(prefix), s.HTTPStart, t("album/admin_WAPadd.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, r.sid(), t("\">\u6211\u8981\u4e0a\u4f20"+suffix))
	})
}

func (r wapAlbumBookListRenderRuntime) oldRows() {
	t, cat, num, s := legacy.TextFromString, bookReplyRenderConcat, albumBookViewNumber, r.s
	click := t("")
	for i := 0; s.List != nil && i < len(s.List); i++ {
		s.Index = int64(uint64(s.Index) + uint64(s.KK))
		if personalRenderEqual(s.Action, "hot") {
			click = cat(t("("), num(r.photo(i).Clicks), t(")"))
		}
		if !r.wml {
			if i%2 == 0 {
				r.raw("<div class=\"line1\">")
			} else {
				r.raw("<div class=\"line2\">")
			}
		}
		r.append(func() legacy.Text {
			index := num(s.Index)
			name := r.photo(i).ClassName
			if name == nil {
				personalRenderNull()
			}
			name = name.Replace("\u5df2\u5220\u9664\u6216\u9ed8\u8ba4ID=0", "\u9ed8\u8ba4")
			return cat(index, t(".["), name, t("]<a href=\""), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), num(r.photo(i).ClassID), t("&amp;id="), num(r.photo(i).ID), t("&amp;lpage="), num(s.CurrentPage), r.sid(), t("\">"), r.photo(i).Title, click, t("</a><br/>"))
		})
		r.append(func() legacy.Text {
			return cat(t("<img src=\""), s.HTTPStart, t("album/"), r.photo(i).Image, t("\" alt=\"load...\"/><br/>"))
		})
		r.append(func() legacy.Text {
			prefix := cat(r.photo(i).Author, t("\u4e0a\u4f20\u4e8e"))
			date := r.photo(i).Date
			r.r.need(r.p.DateText != nil)
			value := personalRenderMust(r.p.DateText(date))
			if r.wml {
				return cat(prefix, value, t("<br/>"))
			}
			return cat(prefix, value, t("</div>"))
		})
	}
}

func (r wapAlbumBookListRenderRuntime) grid() {
	t, cat, num, s := legacy.TextFromString, bookReplyRenderConcat, albumBookViewNumber, r.s
	lpage := t("")
	if s.CurrentPage > 1 {
		if r.rewrite() {
			lpage = cat(t("?lpage="), num(s.CurrentPage))
		} else {
			lpage = cat(t("&amp;lpage="), num(s.CurrentPage))
		}
	}
	r.raw("<!--listS-->")
	items := []*auth.WAPListLayoutItem{}
	for i := 0; s.List != nil && i < len(s.List); i++ {
		item := &auth.WAPListLayoutItem{Title: r.photo(i).Title}
		if item.Title == nil {
			personalRenderNull()
		}
		if len(item.Title) > 8 {
			item.Title = item.Title[:8]
		}
		item.Content = r.photo(i).Content
		absolute := r.starts(r.photo(i).Image, "/")
		if !absolute {
			value := r.photo(i).Image
			if value == nil {
				personalRenderNull()
			}
			r.r.need(r.p.Lower != nil)
			absolute = r.starts(personalRenderMust(r.p.Lower(value)), "http")
		}
		if absolute {
			item.ImageURL = r.photo(i).Image
		} else {
			item.ImageURL = cat(s.HTTPStart, t("album/"), r.photo(i).Image)
		}
		if r.rewrite() {
			item.LinkURL = cat(s.HTTPStart, t("album-"), num(r.photo(i).ID), t(".html"), lpage)
		} else {
			item.LinkURL = cat(s.HTTPStart, t("album/view.aspx?id="), num(r.photo(i).ID), lpage)
		}
		date := r.photo(i).Date
		r.r.need(r.p.GeneralDateText != nil)
		item.Time = personalRenderMust(r.p.GeneralDateText(date))
		items = append(items, item)
	}
	r.append(func() legacy.Text {
		r.r.need(r.p.GetListLayout != nil)
		return personalRenderMust(r.p.GetListLayout(items, t("6*130*0"), s.WML, t("album")))
	})
}

func (r wapAlbumBookListRenderRuntime) footer() {
	t, cat, num, s := legacy.TextFromString, bookReplyRenderConcat, albumBookViewNumber, r.s
	modern := !r.wml && r.p.ReferenceTemplate
	if !r.wml && !modern {
		r.raw("<div class=\"mylink\">")
	}
	if personalRenderEqual(s.Action, "search") {
		if modern {
			r.raw("<div class=\"btBox\"><div class=\"bt1\">")
		}
		r.append(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("album/book_search.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, r.sid(), t("\">\u8fd4\u56de\u641c\u7d22</a> "))
		})
		if modern {
			r.raw("</div></div>")
		}
	}
	if modern {
		r.raw("<div class=\"btBox\"><div class=\"bt2\">")
	}
	rewrite := modern && r.rewrite()
	r.append(func() legacy.Text {
		if rewrite {
			return cat(t("<a href=\""), s.HTTPStart, t("wapindex-"), s.SiteID, t("-"), num(r.class().ParentID), t(".html\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		}
		return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), num(r.class().ParentID), r.sid(), t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	})
	r.append(func() legacy.Text {
		if rewrite {
			return cat(t("<a href=\""), s.HTTPStart, t("wapindex-"), s.SiteID, t("-0.html\">\u8fd4\u56de\u9996\u9875</a>"))
		}
		return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0"), r.sid(), t("\">\u8fd4\u56de\u9996\u9875</a>"))
	})
	if !modern {
		r.append(func() legacy.Text { r.r.need(r.p.GetVS != nil); return personalRenderMust(r.p.GetVS(s.WML)) })
	}
	if modern {
		r.raw("</div></div>")
	} else if !r.wml {
		r.raw("</div>")
	}
	if !personalRenderEqual(r.class().DownTip, "") {
		r.append(func() legacy.Text {
			if r.wml {
				return cat(t("<br/>"), r.class().DownTip)
			}
			return r.class().DownTip
		})
	}
}

func RenderWAPAlbumBookList(s *auth.WAPAlbumBookListState, p WAPAlbumBookListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	base := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAlbumBookListPending)
	r := wapAlbumBookListRenderRuntime{s: s, p: p, r: base}
	t, eq := legacy.TextFromString, personalRenderEqual
	base.write(func() legacy.Text {
		title := r.class().Name
		base.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	r.wml = eq(s.Ver, "1")
	if r.wml {
		r.append(func() legacy.Text { return bookReplyRenderConcat(t("<p align=\""), r.class().Position, t("\">")) })
	}
	r.heading()
	modern := !r.wml && p.ReferenceTemplate
	if modern {
		r.grid()
	} else {
		r.oldRows()
	}
	if s.List == nil {
		if r.wml {
			r.raw("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
		} else {
			r.raw("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
		}
	}
	if modern {
		r.raw("<!--listE-->")
	}
	r.append(func() legacy.Text { return s.LinkURL })
	if !r.wml {
		base.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			body := r.body()
			marker := "<div class=\"subtitle\">"
			if p.ReferenceTemplate {
				marker = "<!--web-->"
			}
			base.need(p.IndexOf != nil)
			index := personalRenderMust(p.IndexOf(body, t(marker)))
			if index < 0 || index > len(body) {
				panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
			}
			body = append(legacy.Text{}, body[index:]...)
			base.clear()
			base.write(func() legacy.Text { return r.convert(personalRenderReplace(web, "[view]", body)) })
			return true, base.end()
		}
	}
	r.advertisement(false)
	r.footer()
	base.write(func() legacy.Text { return s.ERROR })
	if r.wml {
		r.raw("</p>")
	}
	base.write(func() legacy.Text { return r.convert(r.body()) })
	base.write(func() legacy.Text { base.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	return false, nil
}
