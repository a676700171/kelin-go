package render

import (
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToTimeInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	SiteText      func(any, string) (legacy.Text, error)
	URLEncode     func(legacy.Text) (legacy.Text, error)
	CheckStrCount func(legacy.Text, legacy.Text) (int32, error)
	ToInt32       func(legacy.Text) (int32, error)
	Format        func(legacy.Text, []any) (legacy.Text, error)
}

func RenderWAPToTimeInfo(s *auth.WAPToTimeInfoState, p WAPToTimeInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToTimeInfoPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	html := legacy.Text{}
	add := func(values ...legacy.Text) { html = append(html, bookReplyRenderConcat(values...)...) }
	literal := func(value string) { add(x(value)) }
	item := func(values []legacy.Text, i int) legacy.Text {
		if i < 0 || i >= len(values) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.IndexOutOfRangeException"}})
		}
		return values[i]
	}
	rows := func() (caught error) {
		defer recoverPersonalRender(&caught)
		read := p.SiteText
		if read == nil {
			read = auth.WAPUserModelAccessors().UserText
		}
		value := personalRenderMust(read(s.Site, "lvlTimeImg"))
		if value == nil {
			personalRenderNull()
		}
		parts := splitViewUnits(value, '_')
		thresholds := splitViewUnits(item(parts, 0), '|')
		images := splitViewUnits(item(parts, 1), '|')
		r.need(p.CheckStrCount != nil)
		first := personalRenderMust(p.CheckStrCount(item(parts, 0), x("|")))
		second := personalRenderMust(p.CheckStrCount(item(parts, 1), x("|")))
		if first != second {
			literal("\u914d\u7f6e\u51fa\u9519\uff0c\u53c2\u6570\u4e2a\u6570\u4e0d\u4e00\u81f4\uff01<br/>")
			return nil
		}
		convert := p.ToInt32
		if convert == nil {
			convert = auth.ConvertWAPProfileOnlineInt32ZhCN
		}
		format := p.Format
		if format == nil {
			format = legacy.FormatCLRRuleCompositeZhCN
		}
		for i := 0; i < len(thresholds); i++ {
			if i == len(thresholds)-1 {
				pattern := bookReplyRenderConcat(x("{0}:<img src=\""), s.HTTPStart, x("bbs/medal/{1}\" alt=\"{2}\"/><br/>"))
				n := personalRenderMust(convert(item(thresholds, i))) + int32(1)
				add(personalRenderMust(format(pattern, []any{n, item(images, i), item(images, i)})))
			} else {
				pattern := bookReplyRenderConcat(x("{0}-{1}:<img src=\""), s.HTTPStart, x("bbs/medal/{2}\" alt=\"{3}\"/><br/>"))
				n := personalRenderMust(convert(item(thresholds, i))) + int32(1)
				add(personalRenderMust(format(pattern, []any{n, item(thresholds, i+1), item(images, i), item(images, i)})))
			}
		}
		return nil
	}
	rules := func() {
		if e := rows(); e != nil {
			// A missing Go dependency is not an original exception or bad setting.
			if errors.Is(e, auth.ErrWAPToTimeInfoPending) || errors.Is(e, auth.ErrWAPStrCountPending) || errors.Is(e, auth.ErrWAPLoadBodyPending) || errors.Is(e, auth.ErrWAPProfileOnlinePending) || errors.Is(e, legacy.ErrCLRRuleFormatPending) {
				panic(wapPersonalRenderFailure{e})
			}
			literal("\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef\uff01")
		}
	}
	links := func() {
		add(x("(1)<a href=\""), s.HTTPStart, x("bbs/tomoneyinfo.aspx?siteid="), s.SiteID, x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">\u5145\u503c\u91d1\u5e01\u89c4\u5219</a><br/>"))
		literal("(2)\u5728\u7ebf\u65f6\u95f4\u89c4\u5219<br/>")
		for i, link := range []struct{ path, label string }{
			{"tolvlinfo", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"},
			{"toGroupInfo", "\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219"},
		} {
			add(x("("+string(rune('3'+i))+")<a href=\""), s.HTTPStart, x("bbs/"+link.path+".aspx?siteid="), s.SiteID, x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">"+link.label+"</a><br/>"))
		}
		add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))
	}
	const title = "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219|\u5728\u7ebf\u65f6\u95f4\u89c4\u5219|Time online "
	r.top(title)
	if personalRenderEqual(s.Ver, "1") {
		add(x("<p>"), s.ERROR)
		literal("<b>\u5728\u7ebf\u65f6\u95f4(\u5929)\u89c4\u5219\uff1a</b><br/>")
		rules()
		literal("<br/>")
		links()
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return html })
	} else {
		web := h.web(s.ClassID)
		add(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		literal("<div class=\"subtitle\"><b>\u5728\u7ebf\u65f6\u95f4(\u5929)\u89c4\u5219\uff1a</b></div><div class=\"content\">")
		rules()
		literal("</div><div class=\"mylink\">")
		links()
		// This page retains GetVS even when custom WEB HTML is present.
		add(h.vs(), x("</div>"))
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
