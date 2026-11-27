package render

import (
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkAdminListRenderSteps struct {
	Top           func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down          func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response      func() (auth.WAPMessageResponse, error)
	GetLang       func(legacy.Text) (legacy.Text, error)
	GetVS         func(*auth.WAPWMLContext) (legacy.Text, error)
	Convert       func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	URLEncode     func(legacy.Text) (legacy.Text, error)
	Int64Text     func(int64) (legacy.Text, error)
	ClassText     func(*auth.WAPClassModel, string) (legacy.Text, error)
	ListCount     func([]*auth.WAPLinkModel) (int, error)
	ListItem      func([]*auth.WAPLinkModel, int) (*auth.WAPLinkModel, error)
	BookText      func(*auth.WAPLinkModel, string) (legacy.Text, error)
	BookNumber    func(*auth.WAPLinkModel, string) (int64, error)
	BuilderString func(*auth.WAPTextBuffer) (legacy.Text, error)
	ReviewCSRF    func() (legacy.Text, error)
	AfterAppend   func(*auth.WAPLinkAdminListState, *auth.WAPTextBuffer, legacy.Text) error
}

// Append and Write keep their original receiver/RHS boundaries and partial
// output. Top, modern body and Down use Response.Write(object).
func RenderWAPLinkAdminList(s *auth.WAPLinkAdminListState, p WAPLinkAdminListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{GetLang: p.GetLang}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	var reviewPath, reviewCSRF string
	if p.ReviewCSRF != nil {
		reviewPath = wapLinkAdminList00ReviewPath(s.LinkPaths.AdminList)
		r.need(reviewPath != "" && strings.HasPrefix(s.LinkPaths.AdminList, "/") && reviewPath == strings.ToLower(reviewPath))
		reviewCSRF = personalRenderMust(p.ReviewCSRF()).String()
		r.need(strings.TrimSpace(reviewCSRF) != "")
	}
	wml := personalRenderEqual(s.Ver, "1")
	escape := func(v legacy.Text) legacy.Text {
		if reviewPath == "" {
			return v
		}
		if wml {
			return x(wapLinkAdminList00WMLEscape(v.String()))
		}
		return x(html.EscapeString(v.String()))
	}
	query := func(v legacy.Text) legacy.Text {
		if reviewPath == "" {
			return v
		}
		return x(url.QueryEscape(v.String()))
	}
	sidQuery := func(v legacy.Text) legacy.Text {
		if reviewPath != "" && !wml {
			return nil
		}
		return cat(x("&amp;sid="), query(v))
	}
	listPath := func() legacy.Text {
		if reviewPath != "" {
			return x(reviewPath)
		}
		return s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath())
	}
	number := func(value int64) legacy.Text {
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	// Boxed numeric ToString happens only after all Concat operands are read.
	box := func(parts ...any) legacy.Text {
		value := legacy.Text{}
		for _, part := range parts {
			switch v := part.(type) {
			case legacy.Text:
				value = append(value, v...)
			case int64:
				value = append(value, number(v)...)
			default:
				r.need(false)
			}
		}
		return value
	}
	response := func() auth.WAPMessageResponse {
		r.need(p.Response != nil)
		return personalRenderMust(p.Response())
	}
	write := func(expr func() legacy.Text) {
		receiver := response()
		value := expr()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteString(value))
	}
	object := func(expr func() *auth.WAPTextBuffer) {
		receiver := response()
		value := expr()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	add := func(expr func() legacy.Text) {
		receiver := s.HTML
		value := expr()
		if receiver == nil {
			personalRenderNull()
		}
		receiver.Text = append(receiver.Text, value...)
		if p.AfterAppend != nil {
			personalRenderMust(true, p.AfterAppend(s, receiver, value))
		}
	}
	literal := func(value string) { add(func() legacy.Text { return x(value) }) }
	className := func() legacy.Text {
		model := s.Class
		if model == nil {
			personalRenderNull()
		}
		if p.ClassText != nil {
			return personalRenderMust(p.ClassText(model, "classname"))
		}
		return model.Name
	}
	count := func() int {
		list := s.List
		if list == nil {
			personalRenderNull()
		}
		if p.ListCount != nil {
			return personalRenderMust(p.ListCount(list))
		}
		return len(list)
	}
	item := func(i int) *auth.WAPLinkModel {
		list := s.List
		if list == nil {
			personalRenderNull()
		}
		if p.ListItem != nil {
			return personalRenderMust(p.ListItem(list, i))
		}
		if i < 0 || i >= len(list) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return list[i]
	}
	bookNumber := func(i int, field string) int64 {
		model := item(i)
		if model == nil {
			personalRenderNull()
		}
		if p.BookNumber != nil {
			return personalRenderMust(p.BookNumber(model, field))
		}
		switch field {
		case "id":
			return model.ID
		case "book_classid":
			return model.ClassID
		case "ishidden":
			return model.Hidden
		case "book_top":
			return model.Top
		case "book_good":
			return model.Good
		case "book_click":
			return model.Click
		case "book_re":
			return model.Re
		default:
			r.need(false)
			return 0
		}
	}
	bookText := func(i int, field string) legacy.Text {
		model := item(i)
		if model == nil {
			personalRenderNull()
		}
		if p.BookText != nil {
			return personalRenderMust(p.BookText(model, field))
		}
		switch field {
		case "classname":
			return model.ClassName
		case "book_title":
			return model.Title
		default:
			r.need(false)
			return nil
		}
	}
	review := func(action, state, label string, id *int64) legacy.Text {
		var body strings.Builder
		field := func(name, value string) {
			if wml {
				body.WriteString(`<postfield name="` + name + `" value="` + wapLinkAdminList00WMLEscape(value) + `" />`)
			} else {
				body.WriteString(`<input type="hidden" name="` + name + `" value="` + html.EscapeString(value) + `" />`)
			}
		}
		if wml {
			body.WriteString(`<anchor><go href="` + wapLinkAdminList00WMLEscape(reviewPath) + `" method="post" accept-charset="utf-8">`)
		} else {
			body.WriteString(`<form method="post" action="` + html.EscapeString(reviewPath) + `" style="display:inline">`)
		}
		field("csrf", reviewCSRF)
		field("action", action)
		if id != nil {
			field("id", strconv.FormatInt(*id, 10))
		}
		field("ishidden", state)
		field("siteid", s.SiteID.String())
		field("classid", s.ClassID.String())
		field("tositeid", s.SiteID.String())
		field("page", strconv.FormatInt(s.CurrentPage, 10))
		if wml {
			field("sid", s.SID.String())
			body.WriteString(`</go>` + wapLinkAdminList00WMLEscape(label) + `</anchor>`)
		} else {
			body.WriteString(`<button type="submit" style="display:inline;font:inherit;color:LinkText;background:none;border:0;padding:0!important;margin:0;min-height:0;height:auto;line-height:inherit;vertical-align:baseline;cursor:pointer">` + html.EscapeString(label) + `</button></form>`)
		}
		return x(body.String())
	}
	menu := func(path legacy.Text, prefix, label, suffix string) {
		add(func() legacy.Text {
			return box(x(prefix+"<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, path)), x("?action=go&amp;siteid="), query(s.SiteID),
				x("&amp;classid="), query(s.ClassID), x("&amp;page="), s.CurrentPage, sidQuery(s.SID), x("\">"+label+"</a>"+suffix))
		})
	}
	auditAll := func() {
		add(func() legacy.Text {
			if reviewPath != "" {
				return cat(review("gocheckall", "0", "\u5ba1\u6838\u6240\u6709", nil), x("."),
					review("gocheckall", "1", "\u53d6\u6d88\u6240\u6709\u5ba1\u6838", nil), x("<br/>"))
			}
			return box(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?action=gocheckall&amp;state=0&amp;siteid="), s.SiteID,
				x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.SiteID, x("&amp;page="), s.CurrentPage,
				x("&amp;sid="), s.SID, x("\">\u5ba1\u6838\u6240\u6709</a>.<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()),
				x("?action=gocheckall&amp;state=1&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
				x("&amp;tositeid="), s.SiteID, x("&amp;page="), s.CurrentPage, x("&amp;sid="), s.SID, x("\">\u53d6\u6d88\u6240\u6709\u5ba1\u6838</a><br/>"))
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
			yes, checks := "\u221a", legacy.Text{}
			toggle := func(action, state, label string) legacy.Text {
				if reviewPath != "" {
					id := bookNumber(i, "id")
					return cat(x("["), review(action, state, label, &id), x("]"))
				}
				return box(x("[<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?action="+action+"&amp;id="), bookNumber(i, "id"),
					x("&amp;state="+state+"&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.SiteID,
					x("&amp;page="), s.CurrentPage, x("&amp;sid="), s.SID, x("\">"+label+"</a>]"))
			}
			if personalRenderEqual(number(bookNumber(i, "ishidden")), "1") {
				yes = "\u00d7"
				checks = toggle("gocheck", "0", "\u5ba1\u6838")
			} else {
				checks = toggle("gocheck", "1", "\u53d6\u5ba1")
			}
			if personalRenderEqual(number(bookNumber(i, "book_top")), "1") {
				yes += "<b>\u9876</b>"
				checks = cat(checks, toggle("gotop", "0", "\u53d6\u9876"))
			} else {
				checks = cat(checks, toggle("gotop", "1", "\u7f6e\u9876"))
			}
			if personalRenderEqual(number(bookNumber(i, "book_good")), "1") {
				yes += "<b>\u8350</b>"
				checks = cat(checks, toggle("gogood", "0", "\u53d6\u8350"))
			} else {
				checks = cat(checks, toggle("gogood", "1", "\u63a8\u8350"))
			}
			add(func() legacy.Text {
				// Capture the CLR's first operand before later property callbacks.
				index := s.Index
				ending := ")</a></div>"
				if wml {
					ending = ")</a><br/>"
				}
				return box(index, x("."+yes), checks,
					x("[<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminDeletePagePath())), x("?action=go&amp;id="), bookNumber(i, "id"),
					x("&amp;siteid="), query(s.SiteID), x("&amp;classid="), query(s.ClassID), x("&amp;page="), s.CurrentPage, sidQuery(s.SID),
					x("\">\u5220</a>][<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminModifyPagePath())), x("?action=go&amp;id="), bookNumber(i, "id"),
					x("&amp;siteid="), query(s.SiteID), x("&amp;classid="), bookNumber(i, "book_classid"), x("&amp;page="), s.CurrentPage, sidQuery(s.SID),
					x("\">\u4fee</a>][<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminChangePagePath())), x("?action=go&amp;id="), bookNumber(i, "id"),
					x("&amp;siteid="), query(s.SiteID), x("&amp;classid="), bookNumber(i, "book_classid"), x("&amp;page="), s.CurrentPage, sidQuery(s.SID),
					x("\">\u8f6c</a>]<br/>[<a href=\""), listPath(), x("?action=class&amp;siteid="), query(s.SiteID),
					x("&amp;classid="), bookNumber(i, "book_classid"), sidQuery(s.SID), x("\">"), escape(bookText(i, "classname")),
					x("</a>]<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath())), x("?siteid="), query(s.SiteID), x("&amp;classid="), bookNumber(i, "book_classid"),
					x("&amp;id="), bookNumber(i, "id"), sidQuery(s.SID), x("\">"), escape(bookText(i, "book_title")),
					x("(\u70b9"), number(bookNumber(i, "book_click")), x("/\u8fd4"), bookNumber(i, "book_re"), x(ending))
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
			start, sid, site := s.HTTPStart, s.SID, s.SiteID
			encode := p.URLEncode
			if encode == nil {
				encode = func(value legacy.Text) (legacy.Text, error) { return x(legacy.URLEncode(value)), nil }
			}
			name := personalRenderMust(encode(x("\u53cb\u60c5\u94fe\u63a5\u7c7b")))
			if reviewPath != "" {
				first := cat(x("?siteid="), query(site))
				if wml {
					first = cat(x("?sid="), query(sid), x("&amp;siteid="), query(site))
				}
				return cat(x("<a href=\""), escape(cat(start, x("admin/admin_wapClasslist.aspx"))), first,
					x("&amp;gopathname="), escape(name), x("&amp;gopath=link/index.aspx\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
			}
			return cat(x("<a href=\""), start, x("admin/admin_wapClasslist.aspx?sid="), sid, x("&amp;siteid="), site,
				x("&amp;gopathname="), name, x("&amp;gopath=link/index.aspx\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		add(func() legacy.Text {
			return cat(x("<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath())), x("?siteid="), query(s.SiteID), x("&amp;classid=0"), sidQuery(s.SID), x("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
		add(func() legacy.Text {
			r.need(p.GetVS != nil)
			return personalRenderMust(p.GetVS(s.WML))
		})
	}
	object(func() *auth.WAPTextBuffer {
		title := r.lang(x("\u53cb\u60c5\u94fe\u63a5\u5185\u5bb9|\u53cb\u60c5\u94fe\u63a5\u5167\u5bb9|Content of the link"))
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	wml = personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p align=\"left\">")
		add(func() legacy.Text { return cat(x("<b>"), escape(className()), x("</b><br/>")) })
	} else {
		add(func() legacy.Text { return cat(x("<div class=\"title\">"), escape(className()), x("</div>")) })
		literal("<div class=\"subtitle\">")
	}
	menu(s.LinkPaths.AddPagePath(), "", "\u524d\u53f0\u52a0\u5165\u7f51\u7ad9", "<br/>")
	prefix := ""
	if !wml {
		prefix = " "
	}
	menu(s.LinkPaths.ClassConfigPagePath(), prefix, "\u680f\u76ee\u914d\u7f6e", " ")
	menu(s.LinkPaths.AdminAdvertisePagePath(), "", "\u63d2\u5165\u5e7f\u544a", "<br/>")
	if wml {
		add(func() legacy.Text {
			return cat(x("\u72b6\u6001\uff1a<select name=\"toishidden"), escape(s.R), x("\" value=\""), escape(s.ToIsHidden), x("\">"))
		})
	} else {
		add(func() legacy.Text {
			return cat(x("<form id=\"form1\" action=\""), listPath(), x("\" method=\"get\">"))
		})
		literal("\u72b6\u6001\uff1a<select name=\"toishidden\">")
		add(func() legacy.Text {
			return cat(x("<option value=\""), escape(s.ToIsHidden), x("\">"), escape(s.ToIsHidden), x("</option>"))
		})
	}
	literal("<option value=\"\">\u6240\u6709</option>")
	literal("<option value=\"1\">\u672a\u5ba1\u6838</option>")
	literal("<option value=\"0\">\u5df2\u5ba1\u6838</option>")
	literal("</select><br/>")
	add(func() legacy.Text {
		name := x("key")
		if wml {
			name = cat(name, s.R)
		}
		return cat(x("\u6807\u9898\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\""), escape(name), x("\" value=\""), escape(s.Key), x("\" size=\"5\"/>"))
	})
	add(func() legacy.Text {
		name := x("classid")
		if wml {
			name = cat(name, s.R)
		}
		return cat(x("\u680f\u76eeID\uff1a<input type=\"text\" name=\""), escape(name), x("\" value=\""), escape(s.ClassID), x("\" size=\"5\"/><br/>"))
	})
	if wml {
		add(func() legacy.Text {
			return cat(x("<anchor><go href=\""), listPath(), x("\" method=\"get\" accept-charset=\"utf-8\">"))
		})
		literal("<postfield name=\"action\" value=\"class\" />")
		add(func() legacy.Text { return cat(x("<postfield name=\"siteid\" value=\""), escape(s.SiteID), x("\" />")) })
		add(func() legacy.Text { return cat(x("<postfield name=\"key\" value=\"$(key"), escape(s.R), x(")\" />")) })
		add(func() legacy.Text {
			return cat(x("<postfield name=\"toishidden\" value=\"$(toishidden"), escape(s.R), x(")\" />"))
		})
		add(func() legacy.Text {
			return cat(x("<postfield name=\"classid\" value=\"$(classid"), escape(s.R), x(")\" />"))
		})
		add(func() legacy.Text { return cat(x("<postfield name=\"sid\" value=\""), escape(s.SID), x("\" />")) })
		add(func() legacy.Text {
			return cat(x("</go>"), escape(r.lang(x("\u641c\u7d22|\u641c\u7d22|Search"))), x("</anchor>(ID\u4e3a0\u65f6\u6240\u6709) "))
		})
	} else {
		literal("<input type=\"submit\" value=\"\u641c\u7d22\" />")
		literal("<input type=\"hidden\" name=\"action\" value=\"class\" />")
		add(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\"siteid\" value=\""), escape(s.SiteID), x("\" />"))
		})
		if reviewPath == "" {
			add(func() legacy.Text { return cat(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />")) })
		}
		literal("(ID\u4e3a0\u65f6\u6240\u6709)</form>")
	}
	literal("<br/>")
	auditAll()
	if wml {
		literal("<br/>")
	} else {
		literal("</div>")
	}
	rows(wml)
	if !wml {
		literal("<div class=\"mylink\">")
	}
	back()
	if wml {
		literal("</p>")
		write(func() legacy.Text {
			builder := s.HTML
			if builder == nil {
				personalRenderNull()
			}
			var text legacy.Text
			if p.BuilderString != nil {
				text = personalRenderMust(p.BuilderString(builder))
			} else {
				text = slices.Clone(builder.Text)
			}
			r.need(p.Convert != nil)
			return personalRenderMust(p.Convert(text, s.WML))
		})
	} else {
		literal("</div>")
		object(func() *auth.WAPTextBuffer { return s.HTML })
	}
	write(func() legacy.Text { return escape(s.ERROR) })
	object(func() *auth.WAPTextBuffer {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
