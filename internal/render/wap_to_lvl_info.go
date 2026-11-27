package render

import (
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPToLvlInfoRenderSteps struct {
	WAPMobileAdminRenderSteps
	SiteText      func(any, string) (legacy.Text, error)
	Regular       func(legacy.Text, int32) (int64, error)
	Int64Text     func(int64) (legacy.Text, error)
	URLEncode     func(legacy.Text) (legacy.Text, error)
	SiteDefault   func(legacy.Text, int32) (legacy.Text, error)
	CheckStrCount func(legacy.Text, legacy.Text) (int32, error)
	ToInt32       func(legacy.Text) (int32, error)
	Format        func(legacy.Text, []any) (legacy.Text, error)
}

func RenderWAPToLvlInfo(s *auth.WAPToLvlInfoState, p WAPToLvlInfoRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPToLvlInfoPending)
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
	int64Text := func(value int64) legacy.Text {
		format := p.Int64Text
		if format == nil {
			format = legacy.FormatCLRMembershipInt64ZhCN
		}
		return personalRenderMust(format(value))
	}
	rewards := func() {
		add(x("1.\u5728\u7ebf\u4e00\u5206\u949f\u589e\u52a0"), int64Text(s.LvlMoney), x("\u4e2a\u3002<br/>"))
		literal("2.\u7ad9\u957f\u8bbe\u7f6e\u89c4\u5219:<br/>")
		for i, label := range []string{"\u53d1\u8d34\u5956\u52b1\u6570:", "\u56de\u8d34\u5956\u52b1\u6570:", "\u52a0\u7cbe\u5956\u52b1\u6570:", "\u7f6e\u9876\u5956\u52b1\u6570:", "\u63a8\u8350\u5956\u52b1:"} {
			value := site("lvlRegular")
			r.need(p.Regular != nil)
			amount := personalRenderMust(p.Regular(value, int32(i)))
			add(x(label), int64Text(amount), x("\u4e2a<br/>"))
		}
		literal("3.\u7ad9\u957f\u76f4\u63a5\u589e\u52a0\u6216\u5151\u6362\u7b49<br/>")
	}
	heading := func() {
		version := site("Version")
		var flag legacy.Text
		if p.SiteDefault == nil {
			flag = legacy.WAPSiteDefault(version, 27)
		} else {
			flag = personalRenderMust(p.SiteDefault(version, 27))
		}
		if personalRenderEqual(flag, "1") {
			add(x("<b>"), site("sitemoneyname"), x("-\u5934\u8854-\u7b49\u7ea7</b><br/>"))
		} else {
			literal("<b>\u7ecf\u9a8c-\u5934\u8854-\u7b49\u7ea7</b><br/>")
		}
	}
	item := func(values []legacy.Text, i int) legacy.Text {
		if i < 0 || i >= len(values) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.IndexOutOfRangeException"}})
		}
		return values[i]
	}
	rows := func() (caught error) {
		defer recoverPersonalRender(&caught)
		value := site("lvlNumer")
		if value == nil {
			personalRenderNull()
		}
		parts := splitViewUnits(value, '_')
		thresholds := splitViewUnits(item(parts, 0), '|')
		titles := splitViewUnits(item(parts, 1), '|')
		levels := splitViewUnits(item(parts, 2), '|')
		r.need(p.CheckStrCount != nil)
		count := func(i int) int32 { return personalRenderMust(p.CheckStrCount(item(parts, i), x("|"))) }
		// The original short circuit repeats the middle segment's lookup.
		first, second := count(0), count(1)
		matching := first == second
		if matching {
			middle, last := count(1), count(2)
			matching = middle == last
		}
		if !matching {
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
			lower := personalRenderMust(convert(item(thresholds, i))) + int32(1)
			if i == len(thresholds)-1 {
				add(personalRenderMust(format(x("{0}:{1}:{2}<br/>"), []any{lower, item(titles, i), item(levels, i)})))
			} else {
				add(personalRenderMust(format(x("{0}-{1}:{2}:{3}<br/>"), []any{lower, item(thresholds, i+1), item(titles, i), item(levels, i)})))
			}
		}
		return nil
	}
	rules := func() {
		if e := rows(); e != nil {
			if errors.Is(e, auth.ErrWAPToLvlInfoPending) || errors.Is(e, auth.ErrWAPStrCountPending) || errors.Is(e, auth.ErrWAPLoadBodyPending) || errors.Is(e, auth.ErrWAPProfileOnlinePending) || errors.Is(e, legacy.ErrCLRRuleFormatPending) {
				panic(wapPersonalRenderFailure{e})
			}
			literal("\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u7f6e\u6b64\u53c2\u6570\uff0c\u6216\u914d\u7f6e\u9519\u8bef\uff01")
		}
	}
	links := func() {
		for i, link := range []struct{ path, label string }{
			{"tomoneyinfo", "\u5145\u503c\u91d1\u5e01\u89c4\u5219"},
			{"totimeinfo", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"},
		} {
			add(x("("+string(rune('1'+i))+")<a href=\""), s.HTTPStart, x("bbs/"+link.path+".aspx?siteid="), s.SiteID, x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">"+link.label+"</a><br/>"))
		}
		literal("(3)\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219<br/>")
		add(x("(4)<a href=\""), s.HTTPStart, x("bbs/toGroupInfo.aspx?siteid="), s.SiteID, x("&amp;backurl="), h.url(s.BackURL), x("&amp;sid="), s.SID, x("\">\u7528\u6237\u8eab\u4efd\u7ea7\u522b\u89c4\u5219</a><br/>"))
		add(x("<a href=\""), s.HTTPStart, s.BackURL, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))
	}
	const title = "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219|\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219|ExpR "
	r.top(title)
	if personalRenderEqual(s.Ver, "1") {
		add(x("<p>"), s.ERROR)
		literal("<b>\u7ecf\u9a8c\u83b7\u53d6:</b><br/>")
		rewards()
		literal("----------<br/>")
		heading()
		rules()
		literal("<br/>")
		links()
		add(h.vs(), x("</p>"))
		r.write(func() legacy.Text { return html })
	} else {
		web := h.web(s.ClassID)
		add(x("<div class=\"title\">"), r.lang(x(title)), x("</div>"))
		literal("<div class=\"subtitle\"><b>\u7ecf\u9a8c\u83b7\u53d6:</b><br/></div><div class=\"content\">")
		rewards()
		literal("</div><div class=\"subtitle\">")
		heading()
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
