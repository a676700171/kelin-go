package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkAdvertiseRenderSteps struct {
	Top      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response func() (auth.WAPMessageResponse, error)
	GetLang  func(legacy.Text) (legacy.Text, error)
	GetVS    func(*auth.WAPWMLContext) (legacy.Text, error)
	AdText   func(*auth.WAPAdShowModel, string) (legacy.Text, error)
}

// Every helper invocation emits one original ASPX Write. No builder or
// encoding is introduced, and failed expressions retain previous writes.
func RenderWAPLinkAdvertise(s *auth.WAPLinkAdvertiseState, p WAPLinkAdvertiseRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{GetLang: p.GetLang}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	lang := func(value string) legacy.Text { return r.lang(x(value)) }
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
	literal := func(value string) { write(func() legacy.Text { return x(value) }) }
	adText := func(name string) legacy.Text {
		model := s.Ad
		if model == nil {
			personalRenderNull()
		}
		if p.AdText != nil {
			return personalRenderMust(p.AdText(model, name))
		}
		switch name {
		case "secondShowTop":
			return model.SecondShowTop
		case "secondShowDown":
			return model.SecondShowDown
		case "threeShowTop":
			return model.ThreeShowTop
		default:
			return model.ThreeShowDown
		}
	}
	const back = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
	list := func(prefix, suffix string) {
		write(func() legacy.Text {
			// Original URL operands are read before GetLang's callback.
			start, site, class, page, sid := s.HTTPStart, s.SiteID, s.ClassID, s.Page, s.SID
			label := lang(back)
			return cat(x(prefix), s.LinkPaths.URL(start, s.LinkPaths.AdminListPagePath()), x("?siteid="), site,
				x("&amp;classid="), class, x("&amp;page="), page, x("&amp;sid="), sid, x("\">"), label, x(suffix))
		})
	}
	info := func() {
		if personalRenderEqual(s.INFO, "OK") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u4fdd\u5b58\u6210\u529f\uff01|\u4fdd\u5b58\u6210\u529f\uff01|Successfully saved")
			})
			literal("</b><br/>")
			list("<a href=\"", "</a><br/>")
		}
	}
	fields := []struct{ name, resource, punctuation string }{
		{"secondShowTop", "\u4e8c\u7ea7\u5217\u8868\u9876\u90e8|\u4e8c\u7d1a\u5217\u8868\u9802\u90e8|Two top of the list", "*:<br/>"},
		{"secondShowDown", "\u4e8c\u7ea7\u5217\u8868\u5e95\u90e8|\u4e8c\u7d1a\u5217\u8868\u5e95\u90e8|Two down of the list", ":<br/>"},
		{"threeShowTop", "\u4e09\u7ea7\u5185\u5bb9\u9876\u90e8|\u4e09\u7d1a\u5167\u5bb9\u9802\u90e8|Three top of the list", ":<br/>"},
		{"threeShowDown", "\u4e09\u7ea7\u5185\u5bb9\u5e95\u90e8|\u4e09\u7d1a\u5167\u5bb9\u5e95\u90e8|Three down of the list", "*:<br/>"},
	}
	const save = "\u4fdd \u5b58|\u4fdd \u5b58|Save"
	object(func() *auth.WAPTextBuffer {
		title := lang("\u7ba1\u7406\u5e7f\u544a|\u7ba1\u7406\u5ee3\u544a|Manage Ads")
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p>")
	} else {
		write(func() legacy.Text {
			return cat(x("<div class=\"title\">"), lang("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation"), x("</div>"))
		})
		literal("<div class=\"tip\">")
	}
	write(func() legacy.Text { return s.ERROR })
	info()
	if !wml {
		literal("</div>")
		literal("<div class=\"content\">")
		write(func() legacy.Text {
			return cat(x("<form name=\"go\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminAdvertisePagePath()), x("\" method=\"post\">"))
		})
	}
	for _, field := range fields {
		write(func() legacy.Text { return cat(lang(field.resource), x(field.punctuation)) })
		write(func() legacy.Text {
			if !wml {
				return cat(x("<textarea name=\""+field.name+"\" rows=\"5\" style=\"width:100%\">"), adText(field.name), x("</textarea><br/>"))
			}
			prefix, suffix := "<input type=\"text\" name=\"", "\"/><br/>"
			if field.name == "threeShowDown" {
				prefix, suffix = "<input type=\"text\"  name=\"", "\" /><br/>"
			}
			random := s.R
			value := adText(field.name)
			return cat(x(prefix+field.name), random, x("\" value=\""), value, x(suffix))
		})
	}
	if wml {
		write(func() legacy.Text {
			return cat(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminAdvertisePagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	}
	field := func(name string, value func() legacy.Text) {
		write(func() legacy.Text {
			prefix := "<input type=\"hidden\" name=\""
			if wml {
				prefix = "<postfield name=\""
			}
			return cat(x(prefix+name+"\" value=\""), value(), x("\"/>"))
		})
	}
	field("action", func() legacy.Text { return x("gomod") })
	field("classid", func() legacy.Text { return s.ClassID })
	field("siteid", func() legacy.Text { return s.SiteID })
	field("page", func() legacy.Text { return s.Page })
	if wml {
		for _, input := range fields {
			field(input.name, func() legacy.Text { return cat(x("$("+input.name), s.R, x(")")) })
		}
	}
	field("sid", func() legacy.Text { return s.SID })
	if wml {
		write(func() legacy.Text { return cat(x("</go>"), lang(save), x("</anchor><br/><br/>")) })
	} else {
		write(func() legacy.Text {
			return cat(x("<input type=\"submit\" name=\"bt\" value=\""), lang(save), x("\"/>"))
		})
		literal("</form></div>")
		literal("<div class=\"mylink\">")
	}
	list("<br/><a href=\"", "</a>")
	write(func() legacy.Text {
		r.need(p.GetVS != nil)
		return personalRenderMust(p.GetVS(s.WML))
	})
	if wml {
		literal("</p>")
	} else {
		literal("</div>")
	}
	object(func() *auth.WAPTextBuffer {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
