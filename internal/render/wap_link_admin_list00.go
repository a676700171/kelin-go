package render

import (
	"html"
	"net/url"
	"path"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkAdminList00RenderSteps struct {
	Top         func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down        func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response    func() (auth.WAPMessageResponse, error)
	GetLang     func(legacy.Text) (legacy.Text, error)
	GetVS       func(*auth.WAPWMLContext) (legacy.Text, error)
	Int64Text   func(int64) (legacy.Text, error)
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	ListCount   func([]*auth.WAPLinkModel) (int, error)
	ListItem    func([]*auth.WAPLinkModel, int) (*auth.WAPLinkModel, error)
	BookText    func(*auth.WAPLinkModel, string) (legacy.Text, error)
	BookNumber  func(*auth.WAPLinkModel, string) (int64, error)
	ReviewCSRF  func() (legacy.Text, error)
	AfterAppend func(*auth.WAPLinkAdminList00State, *auth.WAPTextBuffer, legacy.Text) error
}

// Both branches write the same builder object, then a separate ERROR string.
// Explicit operand snapshots preserve CLR reads across injected callbacks.
func RenderWAPLinkAdminList00(s *auth.WAPLinkAdminList00State, p WAPLinkAdminList00RenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{GetLang: p.GetLang}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	var reviewPath, reviewCSRF string
	if p.ReviewCSRF != nil {
		reviewPath = wapLinkAdminList00ReviewPath(s.LinkPaths.AdminList00)
		r.need(reviewPath != "")
		reviewCSRF = personalRenderMust(p.ReviewCSRF()).String()
		r.need(strings.TrimSpace(reviewCSRF) != "")
	}
	escape := func(v legacy.Text, wml bool) legacy.Text {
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
	sidQuery := func(v legacy.Text, wml bool) legacy.Text {
		if reviewPath != "" && !wml {
			return nil
		}
		return cat(x("&amp;sid="), query(v))
	}
	listPath := func() legacy.Text {
		if reviewPath != "" {
			return x(reviewPath)
		}
		return s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminList00PagePath())
	}
	number := func(v int64) legacy.Text {
		f := p.Int64Text
		if f == nil {
			f = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(f(v))
	}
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
	response := func() auth.WAPMessageResponse { r.need(p.Response != nil); return personalRenderMust(p.Response()) }
	object := func(expr func() *auth.WAPTextBuffer) {
		receiver := response()
		value := expr()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	write := func(expr func() legacy.Text) {
		receiver := response()
		value := expr()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteString(value))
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
	literal := func(v string) { add(func() legacy.Text { return x(v) }) }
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
		var model *auth.WAPLinkModel
		if p.ListItem != nil {
			model = personalRenderMust(p.ListItem(list, i))
		} else {
			if i < 0 || i >= len(list) {
				panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
			}
			model = list[i]
		}
		if model == nil {
			personalRenderNull()
		}
		return model
	}
	bookNumber := func(i int, field string) int64 {
		model := item(i)
		if p.BookNumber != nil {
			return personalRenderMust(p.BookNumber(model, field))
		}
		switch field {
		case "id":
			return model.ID
		case "userid":
			return model.UserID
		case "book_classid":
			return model.ClassID
		case "ishidden":
			return model.Hidden
		case "book_click":
			return model.Click
		default:
			r.need(false)
			return 0
		}
	}
	bookText := func(i int, field string) legacy.Text {
		model := item(i)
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
	review := func(wml bool, action, state, label string, id *int64) legacy.Text {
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
		field("tositeid", s.ToSiteID.String())
		field("page", strconv.FormatInt(s.CurrentPage, 10))
		if wml {
			field("sid", s.SID.String())
			body.WriteString(`</go>` + wapLinkAdminList00WMLEscape(label) + `</anchor>`)
		} else {
			// These used to be inline links. Keep their footprint and native focus behavior.
			body.WriteString(`<button type="submit" style="display:inline;font:inherit;color:LinkText;background:none;border:0;padding:0!important;margin:0;min-height:0;height:auto;line-height:inherit;vertical-align:baseline;cursor:pointer">` + html.EscapeString(label) + `</button></form>`)
		}
		return x(body.String())
	}
	auditAll := func(wml bool) {
		add(func() legacy.Text {
			prefix, suffix := "<div class=\"tip\">", "</div>"
			if wml {
				prefix, suffix = "", "<br/>"
			}
			if reviewPath != "" {
				return cat(x(prefix), review(wml, "gocheckall", "0", "\u5ba1\u6838\u6240\u6709", nil), x("."),
					review(wml, "gocheckall", "1", "\u53d6\u6d88\u6240\u6709\u5ba1\u6838", nil), x(suffix))
			}
			return box(x(prefix+"<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminList00PagePath()), x("?action=gocheckall&amp;state=0&amp;siteid="), s.SiteID,
				x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.ToSiteID, x("&amp;page="), s.CurrentPage, x("&amp;sid="), s.SID,
				x("\">\u5ba1\u6838\u6240\u6709</a>.<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminList00PagePath()), x("?action=gocheckall&amp;state=1&amp;siteid="), s.SiteID,
				x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.ToSiteID, x("&amp;page="), s.CurrentPage, x("&amp;sid="), s.SID, x("\">\u53d6\u6d88\u6240\u6709\u5ba1\u6838</a>"+suffix))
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
			if personalRenderEqual(number(bookNumber(i, "ishidden")), "1") {
				yes, state, label = "\u00d7", "0", "\u5ba1\u6838"
			}
			path := s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminList00PagePath())
			id := bookNumber(i, "id")
			var checks legacy.Text
			if reviewPath != "" {
				checks = cat(x("["), review(wml, "gocheck", state, label, &id), x("]"))
			} else {
				checks = box(x("[<a href=\""), path, x("?action=gocheck&amp;id="), id, x("&amp;state="+state+"&amp;siteid="), s.SiteID,
					x("&amp;classid="), s.ClassID, x("&amp;tositeid="), s.ToSiteID, x("&amp;page="), s.CurrentPage, x("&amp;sid="), s.SID, x("\">"+label+"</a>]"))
			}
			add(func() legacy.Text {
				index := s.Index
				parts := []any{index, x("." + yes + "[")}
				userid := bookNumber(i, "userid")
				parts = append(parts, userid, x("]"), checks, x("[<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminDelete00PagePath()), wml), x("?action=go&amp;id="))
				deleteID := bookNumber(i, "id")
				parts = append(parts, deleteID, x("&amp;siteid="), query(s.SiteID), x("&amp;classid="), query(s.ClassID), x("&amp;tositeid="), query(s.ToSiteID), x("&amp;page="), s.CurrentPage, sidQuery(s.SID, wml),
					x("\">\u5220</a>][<a href=\""), listPath(), x("?action=class&amp;siteid="), query(s.SiteID), x("&amp;tositeid="), query(s.ToSiteID), x("&amp;classid="))
				classID := bookNumber(i, "book_classid")
				parts = append(parts, classID, sidQuery(s.SID, wml), x("\">"))
				classText := bookText(i, "classname")
				parts = append(parts, escape(classText, wml), x("</a>]<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), wml), x("?siteid="), query(s.SiteID), x("&amp;classid="))
				viewClassID := bookNumber(i, "book_classid")
				parts = append(parts, viewClassID, x("&amp;id="))
				viewID := bookNumber(i, "id")
				parts = append(parts, viewID, sidQuery(s.SID2, wml), x("\">"))
				title := bookText(i, "book_title")
				parts = append(parts, escape(title, wml), x("("))
				click := number(bookNumber(i, "book_click"))
				ending := ")</a></div>"
				if wml {
					ending = ")</a><br/>"
				}
				parts = append(parts, click, x(ending))
				return box(parts...)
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
	back := func(wml bool) {
		add(func() legacy.Text {
			path := cat(s.HTTPStart, x("admin/basesitemodifywml00.aspx"))
			prefix := x("?sid=")
			sid, sitePrefix := query(s.SID), x("&amp;siteid=")
			if reviewPath != "" && !wml {
				prefix, sid, sitePrefix = nil, nil, x("?siteid=")
			}
			return cat(x("<a href=\""), escape(path, wml), prefix, sid, sitePrefix, query(s.SiteID), x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		add(func() legacy.Text {
			return cat(x("<a href=\""), escape(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), wml), x("?siteid="), query(s.SiteID), x("&amp;classid=0"), sidQuery(s.SID, wml), x("\">\u8fd4\u56de\u9996\u9875</a>"))
		})
		add(func() legacy.Text { r.need(p.GetVS != nil); return personalRenderMust(p.GetVS(s.WML)) })
	}
	object(func() *auth.WAPTextBuffer {
		title := r.lang(x("\u53cb\u94fe\u5185\u5bb9\u5ba1\u6838|\u53cb\u94fe\u5167\u5bb9\u5ba1\u6838|Check Content of the link"))
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p align=\"left\">")
		add(func() legacy.Text { return cat(x("<b>"), escape(className(), true), x("</b><br/>")) })
		add(func() legacy.Text {
			return cat(x("\u7f51\u7ad9ID\uff1a<input type=\"text\" name=\"tositeid"), escape(s.R, true), x("\" value=\""), escape(s.ToSiteID, true), x("\" size=\"5\"/><br/>"))
		})
		add(func() legacy.Text {
			return cat(x("\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid"), escape(s.R, true), x("\" value=\""), escape(s.ClassID, true), x("\" size=\"5\"/><br/>"))
		})
		add(func() legacy.Text {
			return cat(x("\u72b6\u6001\uff1a<select name=\"ischeck"), escape(s.R, true), x("\" value=\""), escape(s.IsCheck, true), x("\">"))
		})
	} else {
		add(func() legacy.Text { return cat(x("<div class=\"title\">"), escape(className(), false), x("</div>")) })
		literal("<div class=\"subtitle\">")
		add(func() legacy.Text {
			// Keep the archived markup unless the form targets an explicit route.
			attr := "aciont"
			if s.LinkPaths.AdminList00 != "" {
				attr = "action"
			}
			return cat(x("<form name=\"f\" "+attr+"=\""), listPath(), x("\" method=\"post\">"))
		})
		add(func() legacy.Text {
			return cat(x("\u7f51\u7ad9ID\uff1a<input type=\"text\" name=\"tositeid\" value=\""), escape(s.ToSiteID, false), x("\" size=\"5\"/> "))
		})
		add(func() legacy.Text {
			return cat(x("\u72b6\u6001\uff1a<select name=\"ischeck\" value=\""), escape(s.IsCheck, false), x("\">"))
		})
	}
	literal("<option value=\"\">\u6240\u6709</option>")
	literal("<option value=\"1\">\u672a\u5ba1\u6838</option>")
	literal("<option value=\"0\">\u5df2\u5ba1\u6838</option>")
	literal("</select><br/>")
	if !wml {
		add(func() legacy.Text {
			return cat(x("\u680f\u76eeID\uff1a<input type=\"text\" name=\"classid\" value=\""), escape(s.ClassID, false), x("\" size=\"5\"/>"))
		})
	}
	add(func() legacy.Text {
		name := x("key")
		if wml {
			name = cat(name, s.R)
		}
		return cat(x("\u5173\u952e\u5b57\uff1a<input type=\"text\" name=\""), escape(name, wml), x("\" value=\""), escape(s.Key, wml), x("\" size=\"5\"/>"))
	})
	if wml {
		add(func() legacy.Text {
			return cat(x("<anchor><go href=\""), listPath(), x("\" method=\"get\" accept-charset=\"utf-8\">"))
		})
		literal("<postfield name=\"action\" value=\"class\" />")
		add(func() legacy.Text {
			return cat(x("<postfield name=\"siteid\" value=\""), escape(s.SiteID, true), x("\" />"))
		})
		add(func() legacy.Text {
			return cat(x("<postfield name=\"key\" value=\"$(key"), escape(s.R, true), x(")\" />"))
		})
		add(func() legacy.Text {
			return cat(x("<postfield name=\"classid\" value=\"$(classid"), escape(s.R, true), x(")\" />"))
		})
		add(func() legacy.Text {
			return cat(x("<postfield name=\"ischeck\" value=\"$(ischeck"), escape(s.R, true), x(")\" />"))
		})
		add(func() legacy.Text {
			return cat(x("<postfield name=\"tositeid\" value=\"$(tositeid"), escape(s.R, true), x(")\" />"))
		})
		add(func() legacy.Text { return cat(x("<postfield name=\"sid\" value=\""), escape(s.SID, true), x("\" />")) })
		add(func() legacy.Text {
			return cat(x("</go>"), escape(r.lang(x("\u641c\u7d22|\u641c\u7d22|Search")), true), x("</anchor> "))
		})
		literal("<br/>")
	} else {
		literal("<input type=\"hidden\" name=\"action\" value=\"class\" />")
		add(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\"siteid\" value=\""), escape(s.SiteID, false), x("\" />"))
		})
		if reviewPath == "" {
			add(func() legacy.Text { return cat(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\" />")) })
		}
		add(func() legacy.Text {
			return cat(x("<br/><input type=\"submit\" name=\"g\" value=\""), escape(r.lang(x("\u641c\u7d22|\u641c\u7d22|Search")), false), x("\"/>"))
		})
		literal("</form></div>")
	}
	auditAll(wml)
	rows(wml)
	if !wml {
		literal("<div class=\"mylink\">")
	}
	back(wml)
	if wml {
		literal("</p>")
	} else {
		literal("</div>")
	}
	object(func() *auth.WAPTextBuffer { return s.HTML })
	write(func() legacy.Text { return escape(s.ERROR, wml) })
	object(func() *auth.WAPTextBuffer { r.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	return false, nil
}

func wapLinkAdminList00ReviewPath(config string) string {
	if !strings.HasPrefix(config, "/") {
		config = "/" + config
	}
	if !strings.HasSuffix(config, ".html") || path.Clean(config) != config {
		return ""
	}
	for _, c := range config {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/._-", c)) {
			return ""
		}
	}
	return config
}

func wapLinkAdminList00WMLEscape(value string) string {
	// WML uses $$ for a literal dollar, independently of XML escaping.
	return html.EscapeString(strings.ReplaceAll(value, "$", "$$"))
}
