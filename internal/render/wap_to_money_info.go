package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToMoneyInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	SiteText  func(any, string) (legacy.Text, error)
	Regular   func(legacy.Text, int32) (int64, error)
	Int64Text func(int64) (legacy.Text, error)
	URLEncode func(legacy.Text) (legacy.Text, error)
}

func RenderWAPToMoneyInfo(s *auth.WAPToMoneyInfoState, p WAPToMoneyInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToMoneyInfoPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	html := legacy.Text{}
	add := func(values ...legacy.Text) { html = append(html, bookReplyRenderConcat(values...)...) }
	literal := func(value string) { add(x(value)) }
	site := func(name string) legacy.Text {
		read := p.SiteText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		return personalRenderMust(read(s.Site, name))
	}
	rules := func() {
		add(x("1.<a href=\""), s.HTTPStart, x("chinabank_wap/RMBtoMoney.aspx?siteid="), s.SiteID,
			x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">\u6211\u8981\u5728\u7ebf\u8d2d\u4e70</a><br/>"))
		literal("2.\u7ad9\u957f\u8bbe\u7f6e\u89c4\u5219:<br/>")
		for i, label := range []string{"\u53d1\u8d34\u5956\u52b1\u6570:", "\u56de\u8d34\u5956\u52b1\u6570:", "\u52a0\u7cbe\u5956\u52b1\u6570:", "\u7f6e\u9876\u5956\u52b1\u6570:", "\u63a8\u8350\u5956\u52b1:"} {
			value := site("moneyregular")
			r.need(p.Regular != nil)
			n := personalRenderMust(p.Regular(value, int32(i)))
			format := p.Int64Text
			if format == nil {
				format = legacy.FormatCLRMembershipInt64ZhCN
			}
			add(x(label), personalRenderMust(format(n)), x("\u4e2a<br/>"))
		}
		literal("3.\u7ad9\u957f\u76f4\u63a5\u589e\u52a0\u6216\u5151\u6362\u7b49<br/>")
		literal("4.\u8bba\u575b\u4e2d\u8d4f\u5e16\u3001\u8d2d\u4e70\u5e16\u3001\u7b7e\u5230\u5e16<br/>")
		literal("5.\u6e38\u620f\u8d5a\u5e01\u6216\u5176\u5b83<br/>")
		literal("6.\u680f\u76ee\u8bbe\u7f6e\u7684\u6d88\u8d39\u5e01\u7b49<br/>")
	}
	links := func() {
		literal("(1)\u5145\u503c\u91d1\u5e01\u89c4\u5219<br/>")
		for i, link := range []struct{ path, label string }{
			{"totimeinfo", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"}, {"tolvlinfo", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"}, {"toGroupInfo", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219"},
		} {
			add(x("("+string(rune('2'+i))+")<a href=\""), s.HTTPStart, x("bbs/"+link.path+".aspx?siteid="), s.SiteID,
				x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">"+link.label+"</a><br/>"))
		}
		add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))
	}
	r.top("\u5145\u503c\u91d1\u5e01\u89c4\u5219|\u5145\u503c\u91d1\u5e01\u89c4\u5219|money ")
	if personalRenderEqual(s.Ver, "1") {
		add(x("<p>"), s.ERROR)
		add(x("<b>"), site("sitemoneyname"), x("\u83b7\u53d6\u6216\u6d88\u8d39:</b><br/>"))
		rules()
		literal("----------<br/>")
		links()
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return html })
	} else {
		web := h.web(s.ClassID)
		// The original HTML title differs from the top and WML title.
		add(x("<div class=\"title\">"), r.lang(x("\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219|\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219|ExpR ")), x("</div>"))
		literal("<div class=\"subtitle\">")
		add(x("<b>"), site("sitemoneyname"), x("\u83b7\u53d6\u6216\u6d88\u8d39:</b>"))
		literal("</div><div class=\"content\">")
		rules()
		literal("</div><div class=\"mylink\">")
		links()
		if personalRenderEqual(web, "") {
			add(h.vs())
		}
		literal("</div>")
		if !personalRenderEqual(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", html) })
			return true, r.end()
		}
		r.write(func() legacy.Text { return html })
	}
	r.write(h.down)
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
