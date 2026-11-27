package render

import (
	"reflect"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkClassConfigAllRenderSteps struct {
	Top      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response func() (auth.WAPMessageResponse, error)
	GetLang  func(legacy.Text) (legacy.Text, error)
	UserText func(any, string) (legacy.Text, error)
	VS       func(*auth.WAPWMLContext) (legacy.Text, error)
}

func RenderWAPLinkClassConfigAll(s *auth.WAPLinkClassConfigAllState, p WAPLinkClassConfigAllRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	lang := func(v string) legacy.Text {
		r.need(p.GetLang != nil)
		return personalRenderMust(p.GetLang(x(v)))
	}
	response := func() auth.WAPMessageResponse {
		r.need(p.Response != nil)
		return personalRenderMust(p.Response())
	}
	write := func(build func() legacy.Text) {
		receiver := response()
		value := build()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteString(value))
	}
	object := func(build func() *auth.WAPTextBuffer) {
		receiver := response()
		value := build()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	literal := func(v string) { write(func() legacy.Text { return x(v) }) }
	back := func(start, end string) {
		write(func() legacy.Text {
			http, site, class, page, sid := s.HTTPStart, s.SiteID, s.ClassID, s.Page, s.SID
			prefix := cat(x(start+"<a href=\""), s.LinkPaths.URL(http, s.LinkPaths.AdminListPagePath()), x("?siteid="), site,
				x("&amp;classid="), class, x("&amp;page="), page, x("&amp;sid="), sid, x("\">"))
			label := lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")
			return cat(prefix, label, x("</a>"+end))
		})
	}
	success := func() {
		if personalRenderEqual(s.INFO, "OK") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u4fdd\u5b58\u6210\u529f\uff01|\u4fdd\u5b58\u6210\u529f\uff01|Successfully saved")
			})
			literal("</b><br/>")
			back("", "<br/>")
		}
	}
	object(func() *auth.WAPTextBuffer {
		title := lang("\u672c\u680f\u76ee\u914d\u7f6e|\u672c\u680f\u76ee\u914d\u7f6e|Manage Ads")
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p>")
		write(func() legacy.Text { return s.ERROR })
		success()
	} else {
		write(func() legacy.Text {
			return cat(x("<div class=\"title\">"), lang("\u672c\u680f\u76ee\u914d\u7f6e|\u672c\u680f\u76ee\u914d\u7f6e|Manage Ads"), x("</div>"))
		})
		literal("<div class=\"tip\">")
		write(func() legacy.Text { return s.ERROR })
		success()
		literal("</div>")
		literal("<div class=\"content\">")
		write(func() legacy.Text {
			return cat(x("<form name=\"go\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ClassConfigPagePath()), x("\" method=\"post\">"))
		})
	}
	// Descriptor loops retain one Write per original label, option and close.
	labels := []string{"\u70b9\u51fb\u6807\u9898\u540e|\u70b9\u51fb\u6807\u9898\u540e|\u70b9\u51fb\u6807\u9898\u540e", "\u81ea\u52a8\u5ba1\u6838|\u81ea\u52a8\u5ba1\u6838|\u81ea\u52a8\u5ba1\u6838", "\u663e\u793a\u94fe\u5165\u94fe\u51fa\u91cf|\u663e\u793a\u94fe\u5165\u94fe\u51fa\u91cf|\u663e\u793a\u94fe\u5165\u94fe\u51fa\u91cf",
		"\u663e\u793a\u6295\u7968\u529f\u80fd", "\u9ed8\u8ba4\u663e\u793a\u6392\u5e8f\u65b9\u5f0f", "\u5916\u7ad9\u94fe\u5165\u540e\u8fdb\u5165"}
	options := [][]string{
		{"<option value=\"0\">0_\u76f4\u63a5\u8fdb\u5165\u5bf9\u65b9\u7f51\u7ad9</option>", "<option value=\"1\">1_\u663e\u793a\u7f51\u7ad9\u4ecb\u7ecd</option>"},
		{"<option value=\"0\">0_\u662f</option>", "<option value=\"1\">1_\u5426</option>"},
		{"<option value=\"0\">0_\u4e0d\u663e\u793a</option>", "<option value=\"1\">1_\u663e\u793a</option>"},
		{"<option value=\"0\">0_\u663e\u793a</option>", "<option value=\"1\">1_\u4e0d\u663e\u793a</option>"},
		{"<option value=\"\">\u9ed8\u8ba4_\u52a8\u6001\u6392\u884c</option>", "<option value=\"hot\">hot_\u4eba\u6c14\u6392\u884c</option>",
			"<option value=\"new\">new_\u6700\u65b0\u6392\u884c</option>", "<option value=\"back\">back_\u94fe\u5165\u6392\u884c</option>",
			"<option value=\"smalltype\">smalltype_\u6295\u7968\u6392\u884c</option>", "<option value=\"good\">good_\u63a8\u8350\u6392\u884c</option>",
			"<option value=\"checking\">checking_\u5ba1\u6838\u4e2d\u7f51\u7ad9</option>"},
		{"<option value=\"0\">0_\u8fdb\u5165\u9996\u9875</option>", "<option value=\"1\">1_\u8fdb\u5165\u53cb\u94fe\u680f\u76ee</option>"},
	}
	for i, label := range labels {
		if i < 3 {
			write(func() legacy.Text { return cat(x("["+strconv.Itoa(i)+"]"), lang(label), x("*:<br/>")) })
		} else {
			literal("[" + strconv.Itoa(i) + "]" + label + "*:<br/>")
		}
		name := "top" + strconv.Itoa(i)
		if wml {
			write(func() legacy.Text { return cat(x("<select name=\""+name), s.R, x("\" value=\""), s.Top[i], x("\">")) })
		} else {
			literal("<select name=\"" + name + "\">")
			write(func() legacy.Text { return cat(x("<option value=\""), s.Top[i], x("\">"), s.Top[i], x("</option>")) })
		}
		for _, option := range options[i] {
			literal(option)
		}
		literal("</select><br/>")
	}
	literal("[6]\u4e8c\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>")
	write(func() legacy.Text {
		suffix := x("")
		if wml {
			suffix = s.R
		}
		return cat(x("<input type=\"text\" name=\"top6"), suffix, x("\" value=\""), s.Top[6], x("\"/><br/>"))
	})
	write(func() legacy.Text {
		return cat(x("\u4f8b:<input type=\"text\" name=\"infos"), s.R,
			x("\" value=\"[url=/wapindex.aspx?siteid=[siteid]&amp;classid=[parentid]&amp;sid=[sid]]\u8fd4\u56de\u4e0a\u7ea7[/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"))
	})
	literal("[7]\u4e09\u7ea7\u9875\u9762\u8fd4\u56de\u4e0a\u7ea7/\u9996\u9875\u66ff\u6362:<br/>")
	write(func() legacy.Text {
		suffix := x("")
		if wml {
			suffix = s.R
		}
		return cat(x("<input type=\"text\" name=\"top7"), suffix, x("\" value=\""), s.Top[7], x("\"/><br/>"))
	})
	write(func() legacy.Text {
		return cat(x("\u4f8b:<input type=\"text\" name=\"inos"), s.R,
			x("\" value=\"[url=/link/book_list.aspx?siteid=[siteid]&amp;classid=[classid]&amp;sid=[sid]]\u8fd4\u56de[classname][/url]-[url=/wapindex.aspx?siteid=[siteid]&amp;sid=[sid]]\u8fd4\u56de\u9996\u9875[/url]\"/><br/>"))
	})
	level := func() legacy.Text {
		user := s.User
		if user == nil || reflect.ValueOf(user).Kind() == reflect.Pointer && reflect.ValueOf(user).IsNil() {
			personalRenderNull()
		}
		get := p.UserText
		if get == nil {
			get = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(get(user, "managerlvl"))
	}
	if personalRenderEqual(level(), "00") || personalRenderEqual(level(), "01") {
		if wml {
			literal("<br/>------------<br/>")
		} else {
			literal("<hr/>")
		}
		literal("\u662f\u5426\u66f4\u65b0\u6240\u6709\u53cb\u94fe\u680f\u76ee\uff1f")
		write(func() legacy.Text {
			suffix := x("")
			if wml {
				suffix = s.R
			}
			return cat(x("<br/><input type=\"text\"  name=\"chkall"), suffix, x("\" size=\"3\" value=\"no\"/>\u5982\u679c\u662f\u8f93\u5165yes"))
		})
		if wml {
			literal("<br/>------------<br />")
		} else {
			literal("<hr/>")
		}
	}
	if wml {
		write(func() legacy.Text {
			return cat(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ClassConfigPagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
		})
		literal("<postfield name=\"action\" value=\"gomod\"/>")
		write(func() legacy.Text { return cat(x("<postfield name=\"classid\" value=\""), s.ClassID, x("\"/>")) })
		write(func() legacy.Text { return cat(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\"/>")) })
		write(func() legacy.Text { return cat(x("<postfield name=\"page\" value=\""), s.Page, x("\"/>")) })
		for i := range 8 {
			name := "top" + strconv.Itoa(i)
			write(func() legacy.Text { return cat(x("<postfield name=\""+name+"\" value=\"$("+name), s.R, x(")\"/>")) })
		}
		write(func() legacy.Text { return cat(x("<postfield name=\"chkall\" value=\"$(chkall"), s.R, x(")\"/>")) })
		write(func() legacy.Text { return cat(x("<postfield name=\"sid\" value=\""), s.SID, x("\"/>")) })
		write(func() legacy.Text {
			return cat(x("</go>"), lang("\u4fdd \u5b58|\u4fdd \u5b58|Save"), x("</anchor><br/><br/>"))
		})
		literal("\u8bf4\u660e:\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u8bf7\u5728\u9875\u9762\u7efc\u5408\u6392\u7248\u4fee\u6539\u680f\u76ee\uff01<br/>")
		back("<br/>", "")
		write(func() legacy.Text { r.need(p.VS != nil); return personalRenderMust(p.VS(s.WML)) })
		literal("</p>")
	} else {
		literal("<input type=\"hidden\" name=\"action\" value=\"gomod\"/>")
		write(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\"/>"))
		})
		write(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\"/>"))
		})
		write(func() legacy.Text { return cat(x("<input type=\"hidden\" name=\"page\" value=\""), s.Page, x("\"/>")) })
		write(func() legacy.Text { return cat(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\"/>")) })
		write(func() legacy.Text {
			return cat(x("<input type=\"submit\" name=\"bt\" value=\""), lang("\u4fdd \u5b58|\u4fdd \u5b58|Save"), x("\"/><br/>"))
		})
		literal("\u8bf4\u660e:\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u8bf7\u5728\u9875\u9762\u7efc\u5408\u6392\u7248\u4fee\u6539\u680f\u76ee\uff01<br/>")
		literal("</form></div>")
		literal("<div class=\"mylink\">")
		back("<br/>", "")
		write(func() legacy.Text { r.need(p.VS != nil); return personalRenderMust(p.VS(s.WML)) })
		literal("</div>")
	}
	object(func() *auth.WAPTextBuffer {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
