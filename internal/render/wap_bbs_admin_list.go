package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBBSAdminListRenderSteps struct {
	WAPMobileAdminRenderSteps
	URLEncode  func(legacy.Text) (legacy.Text, error)
	Int64Text  func(int64) (legacy.Text, error)
	DateText   func(legacy.CLRDateTimeValue) (legacy.Text, error)
	ClassText  func(*auth.WAPClassModel, string) (legacy.Text, error)
	ListCount  func(*auth.WAPBBSList) (int, error)
	ListItem   func(*auth.WAPBBSList, int) (*auth.WAPBBSModel, error)
	BookText   func(*auth.WAPBBSModel, string) (legacy.Text, error)
	BookNumber func(*auth.WAPBBSModel, string) (int64, error)
	BookDate   func(*auth.WAPBBSModel, string) (legacy.CLRDateTimeValue, error)
}

func RenderWAPBBSAdminList(s *auth.WAPBBSAdminListState, p WAPBBSAdminListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBBSAdminListPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	// C# loads the StringBuilder receiver before evaluating the Append argument.
	add := func(expr func() legacy.Text) {
		builder := s.HTML
		value := expr()
		if builder == nil {
			personalRenderNull()
		}
		*builder = append(*builder, value...)
	}
	literal := func(value string) { add(func() legacy.Text { return x(value) }) }
	number := func(value int64) legacy.Text {
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	className := func() legacy.Text {
		if p.ClassText != nil {
			return personalRenderMust(p.ClassText(s.Class, "classname"))
		}
		if s.Class == nil {
			personalRenderNull()
		}
		return s.Class.Name
	}
	count := func() int {
		if p.ListCount != nil {
			return personalRenderMust(p.ListCount(s.List))
		}
		if s.List == nil {
			personalRenderNull()
		}
		return len(s.List.Rows)
	}
	item := func(i int) *auth.WAPBBSModel {
		if p.ListItem != nil {
			return personalRenderMust(p.ListItem(s.List, i))
		}
		if s.List == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.List.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return s.List.Rows[i]
	}
	bookNumber := func(i int, field string) int64 {
		m := item(i)
		if p.BookNumber != nil {
			return personalRenderMust(p.BookNumber(m, field))
		}
		if m == nil {
			personalRenderNull()
		}
		switch field {
		case "id":
			return m.ID
		case "ischeck":
			return m.IsCheck
		case "book_top":
			return m.BookTop
		case "book_good":
			return m.BookGood
		case "book_classid":
			return m.BookClassID
		case "book_click":
			return m.BookClick
		default:
			r.need(false)
			return 0
		}
	}
	bookText := func(i int, field string) legacy.Text {
		m := item(i)
		if p.BookText != nil {
			return personalRenderMust(p.BookText(m, field))
		}
		if m == nil {
			personalRenderNull()
		}
		switch field {
		case "classname":
			return m.ClassName
		case "book_title":
			return m.BookTitle
		case "book_author":
			return m.BookAuthor
		default:
			r.need(false)
			return nil
		}
	}
	bookDate := func(i int) legacy.Text {
		m := item(i)
		var date legacy.CLRDateTimeValue
		if p.BookDate != nil {
			date = personalRenderMust(p.BookDate(m, "book_date"))
		} else {
			if m == nil {
				personalRenderNull()
			}
			date = m.BookDate
		}
		format := p.DateText
		if format == nil {
			format = legacy.FormatCLRVisitGeneralDateZhCN
		}
		return personalRenderMust(format(date))
	}
	menu := func() {
		add(func() legacy.Text {
			return cat(x("\u5185\u5bb9\u7ba1\u7406.<a href=\""), s.HTTPStart, x("bbs/admin_guestlistWAP.aspx?action=go&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">\u56de\u8d34\u7ba1\u7406</a><br/>"))
		})
	}
	otherMenus := func() {
		for _, link := range []struct{ path, label string }{{"bbs/admin_WAPadvertise.aspx?action=go&amp;siteid=", "\u63d2\u5165\u5e7f\u544a"}, {"admin/applicationadmin.aspx?siteid=", "\u7f51\u7ad9\u7f13\u5b58\u7ba1\u7406"}} {
			add(func() legacy.Text {
				return cat(x("<a href=\""), s.HTTPStart, x(link.path), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">"+link.label+"</a><br/>"))
			})
		}
	}
	auditAll := func() {
		add(func() legacy.Text {
			first := cat(x("<br/><a href=\""), s.HTTPStart, x("bbs/admin_userlistWAP.aspx?action=gocheckall&amp;state=0&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.SiteID, x("&amp;page="), number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">\u5ba1\u6838\u6240\u6709</a>.<a href=\""))
			return cat(first, s.HTTPStart, x("bbs/admin_userlistWAP.aspx?action=gocheckall&amp;state=1&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.SiteID, x("&amp;page="), number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">\u53d6\u6d88\u6240\u6709\u5ba1\u6838</a><br/>"))
		})
	}
	rows := func(wml bool) {
		add(func() legacy.Text { return s.LinkTOP })
		for i := 0; s.List != nil && i < count(); i++ {
			s.Index += s.KK
			if !wml {
				if i%2 == 0 {
					literal("<div class=\"line1\">")
				} else {
					literal("<div class=\"line2\">")
				}
			}
			yes, state, label := "\u221a", "1", "\u53d6\u5ba1"
			if personalRenderEqual(number(bookNumber(i, "ischeck")), "1") {
				yes, state, label = "\u00d7", "0", "\u5ba1\u6838"
			}
			start := s.HTTPStart
			id := number(bookNumber(i, "id"))
			check := cat(x("[<a href=\""), start, x("bbs/admin_userlistWAP.aspx?action=gocheck&amp;id="), id, x("&amp;state="+state+"&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.SiteID, x("&amp;page="), number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">"+label+"</a>]"))
			if personalRenderEqual(number(bookNumber(i, "book_top")), "1") {
				yes += "<b>\u9876</b>"
			}
			if personalRenderEqual(number(bookNumber(i, "book_good")), "1") {
				yes += "<b>\u8350</b>"
			}
			add(func() legacy.Text {
				prefix := cat(number(s.Index), x("."+yes), check, x("[<a href=\""), s.HTTPStart, x("bbs/admin_userlistWAP.aspx?action=class&amp;siteid="), s.SiteID, x("&amp;classid="))
				classID := number(bookNumber(i, "book_classid"))
				prefix = cat(prefix, classID, x("&amp;sid="), s.SID, x("\">"))
				name := bookText(i, "classname")
				prefix = cat(prefix, name, x("</a>]<a href=\""), s.HTTPStart, x("bbs/book_view.aspx?siteid="), s.SiteID, x("&amp;classid="))
				classID = number(bookNumber(i, "book_classid"))
				prefix = cat(prefix, classID, x("&amp;id="))
				id = number(bookNumber(i, "id"))
				prefix = cat(prefix, id, x("&amp;sid="), s.SID, x("\">"))
				title := bookText(i, "book_title")
				clicks := number(bookNumber(i, "book_click"))
				author := bookText(i, "book_author")
				date := bookDate(i)
				ending := "</div>"
				if wml {
					ending = "<br/>"
				}
				return cat(prefix, title, x("("), clicks, x(")</a><br/>["), author, x("]"), date, x(ending))
			})
		}
		if s.List == nil {
			if wml {
				literal("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
			} else {
				literal("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
			}
		}
		add(func() legacy.Text { return s.LinkURL })
	}
	back := func() {
		add(func() legacy.Text {
			prefix := cat(x("<a href=\""), s.HTTPStart, x("admin/admin_wapClasslist.aspx?sid="), s.SID, x("&amp;siteid="), s.SiteID, x("&amp;gopathname="))
			return cat(prefix, h.url(x("\u8bba\u575b\u7c7b")), x("&amp;gopath=bbs/index.aspx\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		add(func() legacy.Text {
			return cat(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
		add(h.vs)
	}
	r.top("\u8bba\u575b\u5185\u5bb9|\u8bba\u575b\u5167\u5bb9|Content of the bbs")
	if personalRenderEqual(s.Ver, "1") {
		literal("<p align=\"left\">")
		menu()
		add(func() legacy.Text { return cat(x("<b>"), className(), x("</b><br/>")) })
		otherMenus()
		literal("<b>\u8bf7\u5728WAP\u524d\u53f0\u6216WEB\u540e\u53f0\u7ba1\u7406\uff01</b><br/>")
		add(func() legacy.Text {
			return cat(x("\u6807\u9898\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"key"), s.R, x("\" value=\""), s.Key, x("\" size=\"5\"/>"))
		})
		add(func() legacy.Text {
			return cat(x("\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid"), s.R, x("\" value=\""), s.ClassID, x("\" size=\"5\"/><br/>"))
		})
		add(func() legacy.Text {
			return cat(x("<anchor><go href=\""), s.HTTPStart, x("bbs/admin_userlistWAP.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
		})
		literal("<postfield name=\"action\" value=\"class\" />")
		add(func() legacy.Text { return cat(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\" />")) })
		add(func() legacy.Text { return cat(x("<postfield name=\"key\" value=\"$(key"), s.R, x(")\" />")) })
		add(func() legacy.Text { return cat(x("<postfield name=\"classid\" value=\"$(classid"), s.R, x(")\" />")) })
		add(func() legacy.Text { return cat(x("<postfield name=\"sid\" value=\""), s.SID, x("\" />")) })
		add(func() legacy.Text {
			return cat(x("</go>"), r.lang(x("\u641c\u7d22|\u641c\u7d22|Search")), x("</anchor>(ID\u4e3a0\u65f6\u6240\u6709) "))
		})
		auditAll()
		rows(true)
		back()
		literal("</p>")
		r.write(func() legacy.Text {
			if s.HTML == nil {
				personalRenderNull()
			}
			return r.convert(*s.HTML)
		})
	} else {
		add(func() legacy.Text { return cat(x("<div class=\"title\">"), className(), x("</div>")) })
		literal("<div class=\"tip\">\u8bf7\u5728WAP\u524d\u53f0\u6216WEB\u540e\u53f0\u7ba1\u7406\uff01</b></div>")
		literal("<div class=\"content\">")
		menu()
		otherMenus()
		add(func() legacy.Text {
			return cat(x("<form id=\"form1\" action=\""), s.HTTPStart, x("bbs/admin_userlistWAP.aspx\" method=\"get\">"))
		})
		add(func() legacy.Text {
			return cat(x("\u6807\u9898\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\"key\" value=\""), s.Key, x("\" size=\"5\"/>"))
		})
		add(func() legacy.Text {
			return cat(x("\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid\" value=\""), s.ClassID, x("\" size=\"5\"/><br/>"))
		})
		literal("<input type=\"submit\" value=\"\u641c\u7d22\" />")
		literal("<input type=\"hidden\" name=\"action\" value=\"class\" />")
		add(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\" />"))
		})
		add(func() legacy.Text { return cat(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />")) })
		literal("(ID\u4e3a0\u65f6\u6240\u6709)</form>")
		auditAll()
		literal("</div>")
		rows(false)
		literal("<div class=\"mylink\">")
		back()
		literal("</div>")
		r.write(func() legacy.Text {
			if s.HTML == nil {
				return nil
			}
			return *s.HTML
		})
	}
	r.write(func() legacy.Text { return s.ERROR })
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
