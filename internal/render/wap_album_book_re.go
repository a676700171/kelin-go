package render

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WEB is ShowWEB_view; DateText is the original MM-dd HH:mm formatter.
type WAPAlbumBookReRenderSteps struct {
	WAPBookLockRenderSteps
	ReferenceTemplate bool
	URLEncode         func(legacy.Text) (legacy.Text, error)
	DateText          func(legacy.CLRDateTimeValue) (legacy.Text, error)
	GetVS             func(*auth.WAPWMLContext) (legacy.Text, error)
	IndexOf           auth.WAPCultureIndexOf
	SiteNumber        func(any, string) (int64, error)
}

type wapAlbumBookReRenderRuntime struct {
	s   *auth.WAPAlbumBookReState
	p   WAPAlbumBookReRenderSteps
	r   wapPersonalRenderRuntime
	wml bool
}

func albumBookReNumber(v int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(v, 10))
}

// Capture the StringBuilder receiver before evaluating a callback-bearing
// argument; replacing s.HTML during that callback affects only later Appends.
func (r wapAlbumBookReRenderRuntime) append(build func() legacy.Text) {
	receiver := r.s.HTML
	value := build()
	if receiver == nil {
		personalRenderNull()
	}
	*receiver = append(*receiver, value...)
}

func (r wapAlbumBookReRenderRuntime) raw(value string) {
	r.append(func() legacy.Text { return legacy.TextFromString(value) })
}

func (r wapAlbumBookReRenderRuntime) body() legacy.Text {
	if r.s.HTML == nil {
		personalRenderNull()
	}
	return append(legacy.Text{}, (*r.s.HTML)...)
}

func (r wapAlbumBookReRenderRuntime) sid() legacy.Text {
	if r.p.ReferenceTemplate {
		return legacy.TextFromString("")
	}
	return bookReplyRenderConcat(legacy.TextFromString("&amp;sid="), r.s.SID)
}

func (r wapAlbumBookReRenderRuntime) encode(value legacy.Text) legacy.Text {
	r.r.need(r.p.URLEncode != nil)
	return personalRenderMust(r.p.URLEncode(value))
}

func (r wapAlbumBookReRenderRuntime) convert(value legacy.Text) legacy.Text {
	r.r.need(r.p.Convert != nil)
	return personalRenderMust(r.p.Convert(value, r.s.WML))
}

func (r wapAlbumBookReRenderRuntime) reply(i int) *auth.WAPAlbumReply {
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

func (r wapAlbumBookReRenderRuntime) info() {
	t, cat, eq, s := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual, r.s
	if eq(s.INFO, "OK") {
		if r.wml {
			r.raw("<b>")
		} else {
			r.raw("<div class=\"tip\"><b>")
		}
		r.append(func() legacy.Text {
			return r.r.lang(t("\u53d1\u8868\u6210\u529f\uff01|\u53d1\u8868\u6210\u529f\uff01|Successfully add"))
		})
		r.r.need(r.p.SiteNumber != nil)
		if personalRenderMust(r.p.SiteNumber(s.Site, "isCheck")) == 1 {
			r.raw("\u5ba1\u6838\u540e\u663e\u793a\uff01")
		}
		if r.p.ReferenceTemplate && !r.wml {
			r.raw("</b> ")
		} else {
			r.raw("</b><br/>")
		}
		r.append(func() legacy.Text {
			open := "<a href=\""
			if r.p.ReferenceTemplate && !r.wml {
				open = "<a class=\"urlbtn\" href=\""
			}
			return cat(t(open), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID,
				t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, r.sid(), t("\">\u8fd4\u56de</a><br/>"))
		})
		if !r.wml {
			r.raw("</div>")
		}
	} else if eq(s.INFO, "NULL") {
		if r.wml {
			r.raw("<b>")
		} else {
			r.raw("<div class=\"tip\"><b>")
		}
		r.append(func() legacy.Text {
			return r.r.lang(t("\u5185\u5bb9\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u5167\u5bb9\u4e0d\u80fd\u7232\u7a7a\uff01|The content can not be empty!"))
		})
		r.raw("</b><br/>")
		if !r.wml {
			r.raw("</div>")
		}
	} else if eq(s.INFO, "ERR_FORMAT") {
		if r.wml {
			r.raw("<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>")
		} else {
			r.raw("<div class=\"tip\">\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b></div>")
		}
	} else if eq(s.INFO, "REPEAT") {
		if !r.wml {
			r.raw("<div class=\"tip\">")
		}
		r.raw("<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b>")
		if r.wml {
			r.raw("<br/>")
		} else {
			r.raw("</div>")
		}
	} else if eq(s.INFO, "WAITING") {
		if !r.wml {
			r.raw("<div class=\"tip\">")
		}
		r.append(func() legacy.Text {
			end := "</b>"
			if r.wml {
				end += "<br/>"
			}
			return cat(t("<b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, t("\u79d2\u540e\u64cd\u4f5c\uff01"+end))
		})
		if !r.wml {
			r.raw("</div>")
		}
	}
}

func (r wapAlbumBookReRenderRuntime) field(name string, value func() legacy.Text) {
	r.append(func() legacy.Text {
		open := "<input type=\"hidden\""
		if r.wml {
			open = "<postfield"
		}
		return bookReplyRenderConcat(legacy.TextFromString(open+" name=\""+name+"\" value=\""), value(), legacy.TextFromString("\"/>"))
	})
}

func (r wapAlbumBookReRenderRuntime) form() {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	modern := r.p.ReferenceTemplate && !r.wml
	if r.wml {
		r.raw("\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/>")
		r.append(func() legacy.Text {
			return cat(t("<input emptyok=\"true\" name=\"con"), s.R, t("tent\" maxlength=\"300\"/><br/>"))
		})
		r.append(func() legacy.Text {
			return cat(t("<anchor><go href=\""), s.HTTPStart, t("album/book_re.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	} else {
		if modern {
			r.raw("<div class=\"content\">")
		} else {
			r.raw("<div class=\"topre\">")
		}
		r.append(func() legacy.Text {
			value := cat(t("<form name=\"re\" action=\""), s.HTTPStart, t("album/book_re.aspx\" method=\"post\">"))
			if !modern {
				value = cat(value, t("\u6587\u660e\u793e\u4f1a\uff0c\u6587\u660e\u8bc4\u8bba<br/><input type=\"text\" name=\"content\" value=\"\"/><br/>"))
			}
			return value
		})
		if modern {
			r.raw("<textarea name=\"content\" rows=\"5\" class=\"KL_textarea\" style=\"width:100%\"></textarea><br/>")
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
	r.field("backurl", func() legacy.Text {
		key := "actoin"
		if r.wml {
			key = "action"
		}
		return r.encode(cat(t("album/book_re.aspx?"+key+"=class&siteid="), s.SiteID, t("&classid="), s.ClassID, t("&id="), s.ID))
	})
	if r.wml {
		r.raw("</go>\u53d1\u8868\u8bc4\u8bba</anchor> ")
	} else if modern {
		r.raw("<input type=\"submit\" name=\"go\" class=\"btn\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form> ")
	} else {
		r.raw("<input type=\"submit\" name=\"go\" value=\"\u53d1\u8868\u8bc4\u8bba\"/></form> ")
	}
	if !modern {
		r.append(func() legacy.Text {
			return cat(t("<a href=\""), s.HTTPStart, t("album/book_re.aspx?id="), s.ID, t("&amp;classid="), s.ClassID,
				t("&amp;siteid="), s.SiteID, t("&amp;lpage="), s.LPage, t("&amp;rnd="), s.R, t("&amp;sid="), s.SID, t("\">\u5237\u65b0</a> "))
		})
		if personalRenderEqual(s.UserID, "0") {
			r.append(func() legacy.Text {
				prefix := cat(t("<a href=\""), s.HTTPStart, t("waplogin.aspx?siteid="), s.SiteID, t("&amp;sid="), s.SID, t("&amp;backurl="))
				encoded := r.encode(cat(t("album/book_re.aspx?action=class&siteid="), s.SiteID, t("&classid="), s.ClassID, t("&id="), s.ID))
				return cat(prefix, encoded, t("\">\u767b\u5f55</a>"))
			})
		}
	}
	if r.wml {
		r.raw("<br/>")
	} else {
		r.raw("</div>")
	}
}

func (r wapAlbumBookReRenderRuntime) list() {
	t, cat, num, s := legacy.TextFromString, bookReplyRenderConcat, albumBookReNumber, r.s
	modern := r.p.ReferenceTemplate && !r.wml
	if modern {
		r.raw("<!--listS-->")
	}
	if r.p.ReferenceTemplate {
		s.KK = int64(uint64(s.KK) + (uint64(s.CurrentPage)-1)*uint64(s.PageSize) - 1)
	} else {
		s.KK = int64(int32(uint32(s.KK) + (uint32(s.CurrentPage)-1)*uint32(s.PageSize) - 1))
	}
	for i := 0; s.List != nil && i < len(s.List); i++ {
		if !r.wml {
			if i%2 == 0 {
				r.raw("<div class=\"line1\">")
			} else {
				r.raw("<div class=\"line2\">")
			}
		}
		r.append(func() legacy.Text {
			middle := "\u697c]<a href=\""
			if modern {
				middle = "\u697c] <a href=\""
			}
			kk := s.KK
			if !r.p.ReferenceTemplate {
				kk = int64(int32(kk))
			}
			prefix := cat(t("["), num(int64(uint64(s.Total)-uint64(kk))), t(middle), s.HTTPStart,
				t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;touserid="), num(r.reply(i).UserID),
				t("&amp;id="), num(r.reply(i).ID), t("&amp;backurl="), r.sid(), t("\">"), r.reply(i).Nickname)
			if modern {
				prefix = cat(prefix, t("</a> <span class=\"right\">"))
			} else {
				prefix = cat(prefix, t("</a>("))
			}
			r.r.need(r.p.DateText != nil)
			date := personalRenderMust(r.p.DateText(r.reply(i).Date))
			if modern {
				return cat(prefix, date, t("</span><br/>"), r.reply(i).Content, t("</div>"))
			}
			close := "</div>"
			if r.wml {
				close = "<br/>"
			}
			return cat(prefix, date, t(")\u8bf4\uff1a<br/>"), r.reply(i).Content, t(close))
		})
		if r.p.ReferenceTemplate {
			s.KK = int64(uint64(s.KK) + 1)
		} else {
			s.KK = int64(int32(uint32(s.KK) + 1))
		}
	}
	if s.List == nil {
		if r.wml {
			r.raw("\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01<br/>")
		} else {
			r.raw("<div class=\"tip\">\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01</div>")
		}
	}
	if modern {
		r.raw("<!--listE-->")
	}
	r.append(func() legacy.Text { return s.LinkURL })
}

func (r wapAlbumBookReRenderRuntime) footer() {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	if !r.wml {
		if r.p.ReferenceTemplate {
			r.raw("<div class=\"btBox\"><div class=\"bt2\">")
		} else {
			r.raw("<div class=\"mylink\">")
		}
	}
	r.append(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID,
			t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, r.sid(), t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	})
	r.append(func() legacy.Text {
		return cat(t("<a href=\""), s.HTTPStart, t("album/book_list.aspx?action=class&amp;siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;page="), s.LPage, r.sid(), t("\">\u8fd4\u56de\u5217\u8868</a> "))
	})
	if r.wml || !r.p.ReferenceTemplate {
		r.append(func() legacy.Text {
			r.r.need(r.p.GetVS != nil)
			return personalRenderMust(r.p.GetVS(s.WML))
		})
	}
	if r.wml {
		r.raw("</p>")
	} else if r.p.ReferenceTemplate {
		r.raw("</div></div>")
	} else {
		r.raw("</div>")
	}
}

func RenderWAPAlbumBookRe(s *auth.WAPAlbumBookReState, p WAPAlbumBookReRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	base := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAlbumBookRePending)
	r := wapAlbumBookReRenderRuntime{s: s, p: p, r: base}
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	base.top("\u67e5\u770b\u56de\u590d|\u67e5\u770b\u56de\u8907|View Reply")
	r.wml = eq(s.Ver, "1")
	if r.wml {
		r.append(func() legacy.Text {
			if s.Class == nil {
				personalRenderNull()
			}
			return cat(t("<p align=\""), s.Class.Position, t("\">"))
		})
	}
	r.append(func() legacy.Text { return s.ERROR })
	if !r.wml {
		if p.ReferenceTemplate {
			r.raw("<!--web-->")
			r.raw("<div class=\"subtitle\">\u6211\u8981\u8bc4\u8bba</div>")
		} else {
			r.append(func() legacy.Text {
				return cat(t("<div class=\"title\">"), base.lang(t("\u67e5\u770b\u56de\u590d|\u67e5\u770b\u56de\u8907|View Reply")), t("</div>"))
			})
		}
	}
	r.info()
	r.form()
	r.list()
	if !r.wml {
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
	r.footer()
	base.write(func() legacy.Text { return r.convert(r.body()) })
	base.write(func() legacy.Text {
		base.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
