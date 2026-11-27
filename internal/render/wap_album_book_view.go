package render

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WEB binds ShowWEB_view; DateText formats the original MM-dd HH:mm value.
type WAPAlbumBookViewRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode         func(legacy.Text) (legacy.Text, error)
	GetVS             func(*auth.WAPWMLContext) (legacy.Text, error)
	DateText          func(legacy.CLRDateTimeValue) (legacy.Text, error)
	RewriteOpen       func() (legacy.Text, error)
	IndexOf           auth.WAPCultureIndexOf
	ReferenceTemplate bool
}

type wapAlbumBookViewRenderRuntime struct {
	s   *auth.WAPAlbumBookViewState
	p   WAPAlbumBookViewRenderSteps
	r   wapPersonalRenderRuntime
	wml bool
}

func (r wapAlbumBookViewRenderRuntime) book() *auth.WAPAlbumBook {
	if r.s.Book == nil {
		personalRenderNull()
	}
	return r.s.Book
}

func (r wapAlbumBookViewRenderRuntime) ad() *auth.WAPAdShowModel {
	if r.s.Ad == nil {
		personalRenderNull()
	}
	return r.s.Ad
}

func (r wapAlbumBookViewRenderRuntime) file(i int) *auth.WAPAlbumBook {
	if r.s.Files == nil {
		personalRenderNull()
	}
	if i < 0 || i >= len(r.s.Files) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.Files[i] == nil {
		personalRenderNull()
	}
	return r.s.Files[i]
}

func (r wapAlbumBookViewRenderRuntime) reply(i int) *auth.WAPAlbumReply {
	if r.s.Replies == nil {
		personalRenderNull()
	}
	if i < 0 || i >= len(r.s.Replies) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.Replies[i] == nil {
		personalRenderNull()
	}
	return r.s.Replies[i]
}

// StringBuilder.Append captures its receiver before evaluating the argument.
func (r wapAlbumBookViewRenderRuntime) append(build func() legacy.Text) {
	receiver := r.s.HTML
	value := build()
	if receiver == nil {
		personalRenderNull()
	}
	*receiver = append(*receiver, value...)
}

func (r wapAlbumBookViewRenderRuntime) raw(value string) {
	r.append(func() legacy.Text { return legacy.TextFromString(value) })
}

func (r wapAlbumBookViewRenderRuntime) body() legacy.Text {
	if r.s.HTML == nil {
		personalRenderNull()
	}
	return append(legacy.Text{}, (*r.s.HTML)...)
}

func (r wapAlbumBookViewRenderRuntime) preNext() {
	receiver, value := r.s.HTML, r.s.PreNextTitle
	if receiver == nil {
		personalRenderNull()
	}
	// Append(object) ignores null, and self-aliasing appends a ToString snapshot.
	if value != nil {
		text := append(legacy.Text{}, (*value)...)
		*receiver = append(*receiver, text...)
	}
}

func albumBookViewNumber(value int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(value, 10))
}

func (r wapAlbumBookViewRenderRuntime) owner() bool {
	return bookReplyRenderEqual(r.s.UserID, albumBookViewNumber(r.book().MakerID))
}

func (r wapAlbumBookViewRenderRuntime) sid() legacy.Text {
	if r.p.ReferenceTemplate {
		return legacy.TextFromString("")
	}
	return bookReplyRenderConcat(legacy.TextFromString("&amp;sid="), r.s.SID)
}

func (r wapAlbumBookViewRenderRuntime) encode(value legacy.Text) legacy.Text {
	r.r.need(r.p.URLEncode != nil)
	return personalRenderMust(r.p.URLEncode(value))
}

func (r wapAlbumBookViewRenderRuntime) date(value legacy.CLRDateTimeValue) legacy.Text {
	r.r.need(r.p.DateText != nil)
	return personalRenderMust(r.p.DateText(value))
}

func (r wapAlbumBookViewRenderRuntime) convert(value legacy.Text) legacy.Text {
	r.r.need(r.p.Convert != nil)
	return personalRenderMust(r.p.Convert(value, r.s.WML))
}

func (r wapAlbumBookViewRenderRuntime) backURL(album bool) legacy.Text {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	id := "&id="
	if album {
		id = "&amp;id="
	}
	return cat(t("album/book_view.aspx?siteid="), s.SiteID, t("&classid="), s.ClassID, t(id), s.ID)
}

func (r wapAlbumBookViewRenderRuntime) advertisement(top bool) {
	value := r.ad().ThreeShowDown
	if top {
		value = r.ad().ThreeShowTop
	}
	if !personalRenderEqual(value, "") {
		r.append(func() legacy.Text {
			value := r.ad().ThreeShowDown
			if top {
				value = r.ad().ThreeShowTop
			}
			if r.wml {
				return bookReplyRenderConcat(value, legacy.TextFromString("<br/>"))
			}
			return value
		})
	}
}

func (r wapAlbumBookViewRenderRuntime) author() {
	t, cat, s, num := legacy.TextFromString, bookReplyRenderConcat, r.s, albumBookViewNumber
	modern := r.p.ReferenceTemplate && !r.wml
	r.append(func() legacy.Text {
		open, uploaded, close := "<a href=\"", "</a>\u4e0a\u4f20\u4e8e", "<br/>"
		if modern {
			open, uploaded, close = "<a class=\"urlbtn\" href=\"", "</a> \u4e0a\u4f20\u4e8e", " "
		}
		prefix := cat(t(open), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
			t("&amp;touserid="), num(r.book().MakerID), t("&amp;backurl="))
		encoded := r.encode(r.backURL(false))
		prefix = cat(prefix, encoded, r.sid(), t("\">"), r.book().Author, t(uploaded))
		date := r.date(r.book().Date)
		return cat(prefix, date, t(close))
	})
	r.append(func() legacy.Text {
		open := t("[<a href=\"")
		if modern {
			open = cat(t("&nbsp;&nbsp; ("), num(r.book().Clicks), t(")<span class=\"right\"><a class=\"urlbtn\" href=\""))
		}
		prefix := cat(open, s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID,
			t("&amp;classid=0&amp;touserid="), num(r.book().MakerID), t("&amp;backurl="))
		encoded := r.encode(r.backURL(true))
		close := "\">TA\u7684\u76f8\u518c</a>] "
		if modern {
			close = "\">TA\u7684\u76f8\u518c</a></span><br/>"
		}
		return cat(prefix, encoded, r.sid(), t(close))
	})
	if !modern {
		r.append(func() legacy.Text { return cat(t("\u4eba\u6c14:"), num(r.book().Clicks), t("<br/>")) })
	}
}

func (r wapAlbumBookViewRenderRuntime) headButton(bracket bool) {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	r.append(func() legacy.Text {
		open, close := "<a href=\"", "</a><br/>"
		if bracket {
			open, close = "[<a href=\"", "</a>]<br/>"
		}
		return cat(t(open), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID,
			t("&amp;action=addhead"), r.sid(), t("\">\u8bbe\u4e3a\u6211\u7684\u5934\u50cf"+close))
	})
}

func (r wapAlbumBookViewRenderRuntime) images() {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	modern := r.p.ReferenceTemplate && !r.wml
	for i := 0; s.Files != nil && i < len(s.Files); i++ {
		if !modern && i == 0 && r.owner() {
			r.headButton(true)
		}
		r.append(func() legacy.Text {
			return cat(t("<img src=\""), s.HTTPStart, t("album/"), r.file(i).File, t("\" alt=\"load...\"/><br/>"))
		})
		if modern {
			r.raw("<div class=\"btBox\"><div class=\"bt1\">")
		}
		r.append(func() legacy.Text {
			prefix := cat(t("<a href=\""), s.HTTPStart, t("album/picDIY.aspx?siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;path="))
			encoded := r.encode(cat(t("album\\"), r.file(i).File))
			return cat(prefix, encoded, r.sid(), t("\">\u81ea\u5b9a\u4e49\u4e0b\u8f7d("), r.file(i).Ext, t(")</a><br/><br/>"))
		})
		if modern {
			r.raw("</div></div>")
			if i == 0 && r.owner() {
				r.raw("<div class=\"btBox\"><div class=\"bt1\">")
				r.headButton(false)
				r.raw("</div></div>")
			}
		}
	}
}

func (r wapAlbumBookViewRenderRuntime) field(name string, value func() legacy.Text) {
	r.append(func() legacy.Text {
		prefix := "<input type=\"hidden\""
		if r.wml {
			prefix = "<postfield"
		}
		return bookReplyRenderConcat(legacy.TextFromString(prefix+" name=\""+name+"\" value=\""), value(), legacy.TextFromString("\"/>"))
	})
}

func (r wapAlbumBookViewRenderRuntime) commentForm() {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	if r.wml {
		r.append(func() legacy.Text {
			return cat(t("\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/><input type=\"text\" name=\"con"), s.R, t("tent\" value=\"\" maxlength=\"200\"/><br/>"))
		})
		r.append(func() legacy.Text {
			return cat(t("<anchor><go href=\""), s.HTTPStart, t("album/book_re.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	} else {
		r.append(func() legacy.Text {
			value := cat(t("<form name=\"re\" action=\""), s.HTTPStart, t("album/book_re.aspx\" method=\"post\">"))
			if !r.p.ReferenceTemplate {
				value = cat(value, t("\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/><input type=\"text\" name=\"content\" value=\"\"/><br/>"))
			}
			return value
		})
		if r.p.ReferenceTemplate {
			r.raw("<textarea name=\"content\"  rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
		}
	}
	r.field("action", func() legacy.Text { return t("add") })
	r.field("id", func() legacy.Text { return s.ID })
	r.field("siteid", func() legacy.Text { return s.SiteID })
	r.field("lpage", func() legacy.Text { return s.LPage })
	if r.wml {
		r.field("content", func() legacy.Text { return cat(t("$(con"), s.R, t("tent)")) })
	}
	r.field("classid", func() legacy.Text { return s.ClassID })
	r.field("sid", func() legacy.Text { return s.SID })
	r.field("backurl", func() legacy.Text { return r.encode(r.backURL(false)) })
	if r.wml {
		r.raw("</go>\u53d1\u8868\u8bc4\u8bba</anchor><br/>")
	} else if r.p.ReferenceTemplate {
		r.raw("<input type=\"submit\" name=\"go\" class=\"btn\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form><br/>")
	} else {
		r.raw("<input type=\"submit\" name=\"go\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form><br/>")
	}
}

func (r wapAlbumBookViewRenderRuntime) comments() {
	t, cat, s, num := legacy.TextFromString, bookReplyRenderConcat, r.s, albumBookViewNumber
	modern := r.p.ReferenceTemplate && !r.wml
	for i := 0; s.Replies != nil && i < len(s.Replies); i++ {
		if modern {
			if i%2 == 0 {
				r.raw("<div class=\"line1\">")
			} else {
				r.raw("<div class=\"line2\">")
			}
		}
		r.append(func() legacy.Text {
			close := "\u697c]"
			if modern {
				close += " "
			}
			return cat(t("["), num(r.book().Replies-int64(s.K)), t(close))
		})
		if modern {
			r.append(func() legacy.Text {
				return cat(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
					t("&amp;touserid="), num(r.reply(i).UserID), t("&amp;id="), num(r.reply(i).ID),
					t("&amp;backurl=\">"), r.reply(i).Nickname, t("</a>:"))
			})
			r.append(func() legacy.Text {
				prefix := cat(r.reply(i).Content, t("<span class=\"right\">"))
				date := r.date(r.reply(i).Date)
				return cat(prefix, date, t("</span>"))
			})
			r.raw("</div>")
		} else {
			content := r.reply(i).Content
			if content == nil {
				personalRenderNull()
			}
			truncate := len(content) > 10
			r.append(func() legacy.Text {
				content := r.reply(i).Content
				if truncate {
					if content == nil {
						personalRenderNull()
					}
					if len(content) < 9 {
						panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
					}
					content = cat(content[:9], t("..."))
				}
				prefix := cat(content, t("("))
				date := r.date(r.reply(i).Date)
				return cat(prefix, date, t(")<br/>"))
			})
		}
		s.K++
	}
	if s.Replies == nil {
		if modern {
			r.raw("<div class=\"tip\">\u6682\u65e0\u8bc4\u8bba\uff01</div>")
		} else {
			r.raw("\u6682\u65e0\u8bc4\u8bba\uff01<br/>")
		}
	} else {
		r.append(func() legacy.Text {
			open, close := "<a href=\"", ")</a><br/>"
			if modern {
				open, close = "<div class=\"bt1\"><a href=\"", ")</a></div>"
			}
			return cat(t(open), s.HTTPStart, t("album/book_re.aspx?pageback=&amp;getTotal="), num(r.book().Replies),
				t("&amp;id="), s.ID, t("&amp;classid="), s.ClassID, t("&amp;siteid="), s.SiteID,
				r.sid(), t("\">\u66f4\u591a\u8bc4\u8bba("), num(r.book().Replies), t(close))
		})
	}
}

func (r wapAlbumBookViewRenderRuntime) ownerLinks() {
	t, cat, s, num := legacy.TextFromString, bookReplyRenderConcat, r.s, albumBookViewNumber
	if !r.owner() {
		return
	}
	modern := r.p.ReferenceTemplate && !r.wml
	if modern {
		r.raw("<div class=\"btBox\"><div class=\"bt2\">")
	}
	user := func() legacy.Text {
		if r.wml {
			return num(r.book().MakerID)
		}
		return s.UserID
	}
	r.append(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID,
			t("&amp;classid=0&amp;touserid="), user(), r.sid(), t("\">\u6211\u7684\u76f8\u518c</a> "))
	})
	r.append(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/albumlist.aspx?siteid="), s.SiteID,
			t("&amp;classid=0&amp;touserid="), user(), t("&amp;smalltypeid="), num(r.book().SmallType),
			r.sid(), t("\">\u5217\u8868\u7ba1\u7406</a><br/>"))
	})
	if modern {
		r.raw("</div></div>")
	}
}

func (r wapAlbumBookViewRenderRuntime) backLinks(rewrite bool) {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	r.append(func() legacy.Text {
		if rewrite {
			return cat(t("<a href=\""), s.HTTPStart, t("albumlist-"), s.ClassID, t("-"), s.LPage, t(".html\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		}
		return cat(t("<a href=\""), s.HTTPStart, t("album/book_list.aspx?siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, r.sid(), t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	})
	r.append(func() legacy.Text {
		if rewrite {
			return cat(t("<a href=\""), s.HTTPStart, t("wapindex-"), s.SiteID, t("-0.html\">\u8fd4\u56de\u9996\u9875</a>"))
		}
		return cat(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID,
			t("&amp;classid=0"), r.sid(), t("\">\u8fd4\u56de\u9996\u9875</a>"))
	})
}

func (r wapAlbumBookViewRenderRuntime) vs() {
	r.append(func() legacy.Text {
		r.r.need(r.p.GetVS != nil)
		return personalRenderMust(r.p.GetVS(r.s.WML))
	})
}

func RenderWAPAlbumBookView(s *auth.WAPAlbumBookViewState, p WAPAlbumBookViewRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	base := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAlbumBookViewPending)
	r := wapAlbumBookViewRenderRuntime{s: s, p: p, r: base}
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	base.write(func() legacy.Text {
		title := r.book().Title
		base.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	r.wml = eq(s.Ver, "1")
	if r.wml {
		r.append(func() legacy.Text {
			if s.Class == nil {
				personalRenderNull()
			}
			return cat(t("<p align=\""), s.Class.Position, t("\">"))
		})
	} else if p.ReferenceTemplate {
		r.raw("<!--web-->")
	}
	r.advertisement(true)
	if eq(s.INFO, "OK") {
		if r.wml {
			r.raw("<b>\u5c06\u7b2c\u4e00\u5f20\u56fe\u7247\u8bbe\u7f6e\u6210\u6211\u7684\u5934\u50cf\u6210\u529f\uff01</b><br/>")
		} else {
			r.raw("<div class=\"tip\">\u5c06\u7b2c\u4e00\u5f20\u56fe\u7247\u8bbe\u7f6e\u6210\u6211\u7684\u5934\u50cf\u6210\u529f\uff01</div>")
		}
	}
	r.append(func() legacy.Text {
		if r.wml {
			return cat(t("<b>"), r.book().Title, t("</b><br/>"))
		}
		if p.ReferenceTemplate {
			return cat(t("<div class=\"subtitle\">"), r.book().Title, t("</div>"))
		}
		return cat(t("<div class=\"title\">"), r.book().Title, t("</div>"))
	})
	if !r.wml {
		if p.ReferenceTemplate {
			r.raw("<div class=\"content\">")
		} else {
			r.raw("<div class=\"subtitle\">")
		}
	}
	r.author()
	if r.wml {
		if s.Content == nil {
			personalRenderNull()
		}
		if len(s.Content.Trim()) != 0 {
			r.append(func() legacy.Text { return cat(t("\u7b80\u4ecb:"), s.Content, t("<br/>")) })
			r.append(func() legacy.Text { return s.LinkURL })
		}
	} else if p.ReferenceTemplate {
		r.append(func() legacy.Text { return cat(s.Content, t("<br/>")) })
		r.append(func() legacy.Text { return s.LinkURL })
		r.raw("<div id=\"KL_margin\"style=\"margin:8px;\"></div>")
	} else {
		if !eq(s.Content, "") {
			r.append(func() legacy.Text { return cat(t("\u7b80\u4ecb:"), s.Content, t("<br/>")) })
		}
		r.raw("</div>")
		r.append(func() legacy.Text { return s.LinkURL })
		r.raw("<div class=\"content\">")
	}
	r.images()
	if !r.wml {
		r.raw("</div>")
	}
	r.preNext()
	if !r.wml {
		if p.ReferenceTemplate {
			r.raw("<div class=\"subtitle\">\u6211\u8981\u8bc4\u8bba</div>")
			r.raw("<div class=\"content\">")
		} else {
			r.raw("<div class=\"topre\">")
		}
	}
	r.commentForm()
	r.comments()
	if !r.wml {
		r.raw("</div>")
		base.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			body := r.body()
			marker := "<div class=\"title\">"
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
	if !r.wml && !p.ReferenceTemplate {
		r.raw("<div class=\"mylink\">")
	}
	r.ownerLinks()
	if !r.wml && p.ReferenceTemplate {
		r.raw("<div class=\"btBox\"><div class=\"bt2\">")
		// This static property is read only at the original non-custom footer.
		base.need(p.RewriteOpen != nil)
		rewrite := personalRenderMust(p.RewriteOpen())
		r.backLinks(eq(rewrite, "1"))
		r.raw("</div></div>")
	} else {
		r.backLinks(false)
		r.vs()
		if !r.wml {
			r.raw("</div>")
		}
	}
	r.append(func() legacy.Text { return s.ERROR })
	if r.wml {
		r.raw("</p>")
	}
	base.write(func() legacy.Text { return r.convert(r.body()) })
	base.write(func() legacy.Text {
		base.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	base.literal("\r\n")
	return false, nil
}
