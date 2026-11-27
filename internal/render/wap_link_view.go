package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkViewRenderSteps struct {
	WAPBookLockRenderSteps
	TopObject      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	DownObject     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	ObjectResponse func() (auth.WAPMessageResponse, error)
	VS             func(*auth.WAPWMLContext) (legacy.Text, error)
	Manager        func() (bool, error)
	ArrayPart      func(legacy.Text, int64) (legacy.Text, error)
	Int64Text      func(int64) (legacy.Text, error)
	IndexOf        auth.WAPCultureIndexOf
	LatestHTML     bool
	LatestConfig   func(classID legacy.Text) (WAPLinkViewLatestConfig, error)
}

type WAPLinkViewLatestConfig struct{ Buju2 legacy.Text }

type linkViewRenderer struct {
	s *auth.WAPLinkViewState
	p WAPLinkViewRenderSteps
}
type WAPLinkViewSliceError struct{}

func (*WAPLinkViewSliceError) Error() string   { return "System.ArgumentOutOfRangeException" }
func (*WAPLinkViewSliceError) CLRType() string { return "System.ArgumentOutOfRangeException" }
func (r linkViewRenderer) need(ok bool) {
	if !ok {
		panic(linkListRenderFailure{auth.ErrWAPLinkPending})
	}
}
func (r linkViewRenderer) book() *auth.WAPLinkModel {
	if r.s.Book == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return r.s.Book
}
func (r linkViewRenderer) ad() *auth.WAPAdShowModel {
	if r.s.Ad == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return r.s.Ad
}
func (r linkViewRenderer) appendBuild(build func() legacy.Text) {
	buffer := r.s.HTML
	value := build()
	if buffer == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	*buffer = append(*buffer, value...)
}
func (r linkViewRenderer) append(parts ...legacy.Text) {
	r.appendBuild(func() legacy.Text { return linkListRenderConcat(parts...) })
}
func (r linkViewRenderer) number(n int64) legacy.Text {
	r.need(r.p.Int64Text != nil)
	return linkListRenderMust(r.p.Int64Text(n))
}
func (r linkViewRenderer) body() legacy.Text {
	if r.s.HTML == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return linkListRenderConcat(*r.s.HTML)
}
func (r linkViewRenderer) write(build func() legacy.Text) {
	r.need(r.p.Response != nil)
	writer := linkListRenderMust(r.p.Response())
	value := build()
	if writer == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	linkListRenderMust(true, writer(value))
}
func (r linkViewRenderer) writeObject(build func() *auth.WAPTextBuffer) {
	r.need(r.p.ObjectResponse != nil)
	receiver := linkListRenderMust(r.p.ObjectResponse())
	value := build()
	if receiver == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	linkListRenderMust(true, receiver.WriteObject(value))
}
func (r linkViewRenderer) command(fn func() error) {
	r.need(r.p.Response != nil)
	if linkListRenderMust(r.p.Response()) == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	r.need(fn != nil)
	linkListRenderMust(true, fn())
}
func (r linkViewRenderer) convert(v legacy.Text) legacy.Text {
	r.need(r.p.Convert != nil)
	return linkListRenderMust(r.p.Convert(v, r.s.WML))
}
func (r linkViewRenderer) manager() bool {
	r.need(r.p.Manager != nil)
	return linkListRenderMust(r.p.Manager())
}
func (r linkViewRenderer) nav() {
	x, s := legacy.TextFromString, r.s
	if !linkListRenderEqual(s.DownLink, "") {
		r.append(s.DownLink)
		return
	}
	r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
		x("&amp;page="), s.LPage, x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
}
func (r linkViewRenderer) vote(wml bool) {
	x, s := legacy.TextFromString, r.s
	r.appendBuild(func() legacy.Text {
		return linkListRenderConcat(x("<b>\u5f97\u7968\u6570</b>:"), r.number(r.book().SmallType))
	})
	if wml {
		r.append(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
		for _, field := range []struct {
			name  string
			value legacy.Text
		}{{"id", s.ID}, {"classid", s.ClassID}, {"siteid", s.SiteID}, {"lpage", s.LPage}, {"vote", x("yes")}, {"action", x("smalltype")}, {"sid", s.SID}} {
			r.append(x("<postfield name=\""+field.name+"\" value=\""), field.value, x("\"/>"))
		}
		r.need(r.p.GetLang != nil)
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("</go>\u3010"), linkListRenderMust(r.p.GetLang(x("\u6295\u7968|\u6295\u7968|\u6295\u7968"))), x("\u3011</anchor><br/>"))
		})
	} else {
		r.append(x("<form name=\"gt\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("\" method=\"post\">"))
		for _, field := range []struct {
			name  string
			value legacy.Text
		}{{"classid", s.ClassID}, {"siteid", s.SiteID}, {"lpage", s.LPage}, {"id", s.ID}, {"vote", x("yes")}, {"action", x("smalltype")}, {"sid", s.SID}} {
			r.append(x("<input type=\"hidden\" name=\""+field.name+"\" value=\""), field.value, x("\"/>"))
		}
		r.need(r.p.GetLang != nil)
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("\u3010<input type=\"submit\" value=\""), linkListRenderMust(r.p.GetLang(x("\u6295\u7968|\u6295\u7968|\u6295\u7968"))), x("\"/>\u3011"))
		})
		r.append(x("</form><br/>"))
	}
	votePath := s.LinkPaths.VotePagePath()
	// The template includes http_start in the copyable text, unlike a local href.
	if len(votePath) > 0 && votePath[0] == '/' && len(s.HTTPStart) > 0 && s.HTTPStart[len(s.HTTPStart)-1] == '/' {
		votePath = votePath[1:]
	}
	share := linkListRenderConcat(x("\u5927\u5bb6\u5feb\u6765\u6295\u6211\u4e00\u7968\uff1a"), r.book().Title, x(" "), s.LinkPaths.URL(s.HTTPStart, votePath), x("?id="), s.SiteID, x("-"), s.ClassID, x("-"), s.ID)
	r.append(x("<input type=\"text\" name=\"v"), s.R, x("\" value=\""), share, x("\"/><br/>"))
}

func RenderWAPLinkView(s *auth.WAPLinkViewState, p WAPLinkViewRenderSteps) (ended bool, err error) {
	defer func() {
		if value := recover(); value != nil {
			if failure, ok := value.(linkListRenderFailure); ok {
				err = failure.err
			} else {
				panic(value)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil {
		return false, legacy.ErrCLRNullString
	}
	r, x := linkViewRenderer{s: s, p: p}, legacy.TextFromString
	wml := linkListRenderEqual(s.Ver, "1")
	var latestConfig *WAPLinkViewLatestConfig
	if p.LatestHTML && !wml {
		if s.Class == nil || p.LatestConfig == nil {
			return false, auth.ErrWAPLinkPending
		}
		config, configErr := p.LatestConfig(s.ClassID)
		if configErr != nil {
			return false, configErr
		}
		latestConfig = &config
	}
	r.writeObject(func() *auth.WAPTextBuffer {
		r.need(p.TopObject != nil)
		return linkListRenderMust(p.TopObject(r.book().Title, s.WML))
	})
	if latestConfig != nil {
		return r.renderLatestHTML(*latestConfig)
	}
	if wml {
		if s.Class == nil {
			return false, legacy.ErrCLRNullString
		}
		r.append(x("<p align=\""), s.Class.Position, x("\">"))
		if !linkListRenderEqual(r.ad().ThreeShowTop, "") {
			r.append(r.ad().ThreeShowTop, x("<br/>"))
		}
		r.append(x("<b>\u7f51\u7ad9\u540d\u79f0</b>:"), r.book().Title, x("<br/>"))
	} else {
		if !linkListRenderEqual(r.ad().ThreeShowTop, "") {
			r.append(r.ad().ThreeShowTop)
		}
		r.append(x("<div class=\"title\">"), r.book().Title, x("</div>"), x("<div class=\"content\">"))
	}
	r.append(x("<b>\u7f51\u7ad9\u5730\u5740</b>:"), r.book().Pub, x("<br/>"))
	r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.GoPagePath()), x("?siteid="), s.SiteID, x("&amp;url="), r.book().Pub, x("\">\u9a6c\u4e0a\u8bbf\u95ee</a><br/>"))
	if !wml {
		r.append(x("</div>"))
	}
	if r.manager() || linkListRenderEqual(s.ShowLink, "1") {
		if !wml {
			r.append(x("<div class=\"content\">"))
		}
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("<b>\u70b9\u51fb\u6b21\u6570</b>:"), r.number(r.book().Click), x("<br/>"))
		})
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("<b>\u94fe\u5165\u6b21\u6570</b>:"), r.number(r.book().Re), x("<br/>"))
		})
		if !wml {
			r.append(x("</div>"))
		}
	}
	showVote := r.manager()
	if !showVote {
		if s.Class == nil {
			return false, legacy.ErrCLRNullString
		}
		r.need(p.ArrayPart != nil)
		showVote = !linkListRenderEqual(linkListRenderMust(p.ArrayPart(s.Class.SmallImg, 3)), "1")
	}
	if showVote {
		if !wml {
			r.append(x("<div class=\"content\">"))
		}
		r.vote(wml)
		if !wml {
			r.append(x("</div>"))
		}
	}
	if wml {
		r.append(x("<b>\u7f51\u7ad9\u7b80\u4ecb</b>:<br/>"), r.book().Content, x("<br/>"))
	} else {
		r.append(x("<div class=\"subtitle\"><b>\u7f51\u7ad9\u7b80\u4ecb</b></div><div class=\"content\">"), r.book().Content, x("</div>"))
		r.need(p.WEB != nil)
		web := linkListRenderMust(p.WEB(s.ClassID))
		if !linkListRenderEqual(web, "") {
			body := r.body()
			r.need(p.IndexOf != nil)
			start := linkListRenderMust(p.IndexOf(body, x("<div class=\"title\">")))
			if start < 0 || start > len(body) {
				return false, &WAPLinkViewSliceError{}
			}
			view := body[start:]
			r.command(p.Clear)
			r.write(func() legacy.Text {
				if web == nil {
					panic(linkListRenderFailure{legacy.ErrCLRNullString})
				}
				return r.convert(linkListRenderReplaceView(web, view))
			})
			r.command(p.End)
			return true, nil
		}
	}
	if !linkListRenderEqual(r.ad().ThreeShowDown, "") {
		r.append(r.ad().ThreeShowDown)
		if wml {
			r.append(x("<br/>"))
		}
	}
	if !wml {
		r.append(x("<div class=\"mylink\">"))
	}
	r.nav()
	r.need(p.VS != nil)
	r.appendBuild(func() legacy.Text { return linkListRenderMust(p.VS(s.WML)) })
	if !wml {
		r.append(x("</div>"))
	}
	r.append(s.ERROR)
	if wml {
		r.append(x("</p>"))
	}
	r.write(func() legacy.Text { return r.convert(r.body()) })
	r.writeObject(func() *auth.WAPTextBuffer {
		r.need(p.DownObject != nil)
		return linkListRenderMust(p.DownObject(s.WML))
	})
	return false, nil
}

// renderLatestHTML mirrors the reviewed Book_View.aspx HTML branch. The old
// renderer above is selected unless the caller opts into LatestHTML.
func (r linkViewRenderer) renderLatestHTML(config WAPLinkViewLatestConfig) (bool, error) {
	s, p := r.s, r.p
	x := legacy.TextFromString
	book := r.book()
	if !linkListRenderEqual(r.ad().ThreeShowTop, "") {
		r.append(r.ad().ThreeShowTop)
	}
	r.append(x("<!--web--><div class=\"subtitle\">"), book.Title, x("</div><div class=\"content\">"))
	if err := wapLinkViewLatestGallery(r, book, config.Buju2); err != nil {
		return false, err
	}
	if r.manager() || linkListRenderEqual(s.ShowLink, "1") {
		r.append(x("<br/><b>点击次数</b>:"), r.number(book.Click), x("<br/><b>链入次数</b>:"), r.number(book.Re), x("<br/>"))
	}
	if r.manager() || func() bool {
		r.need(p.ArrayPart != nil)
		return !linkListRenderEqual(linkListRenderMust(p.ArrayPart(s.Class.SmallImg, 3)), "1")
	}() {
		r.append(x("<br/>"))
		r.vote(false)
		r.append(x("<br/>"))
	}
	r.append(x("<div class=\"bt1\"><a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.GoPagePath()), x("?siteid="), s.SiteID, x("&amp;url="), book.Pub, x("\">马上访问</a><br/></div></div>"))
	r.need(p.WEB != nil)
	web := linkListRenderMust(p.WEB(s.ClassID))
	if !linkListRenderEqual(web, "") {
		body := r.body()
		r.need(p.IndexOf != nil)
		start := linkListRenderMust(p.IndexOf(body, x("<!--web-->")))
		if start < 0 || start > len(body) {
			return false, &WAPLinkViewSliceError{}
		}
		r.command(p.Clear)
		r.write(func() legacy.Text {
			if web == nil {
				panic(linkListRenderFailure{legacy.ErrCLRNullString})
			}
			return r.convert(linkListRenderReplaceView(web, body[start:]))
		})
		r.command(p.End)
		return true, nil
	}
	if !linkListRenderEqual(r.ad().ThreeShowDown, "") {
		r.append(r.ad().ThreeShowDown)
	}
	if !linkListRenderEqual(s.DownLink, "") {
		r.append(s.DownLink)
	} else {
		r.append(x("<div class=\"btBox\"><div class=\"bt2\">"))
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), s.LPage, x("\">返回上级</a> "))
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid=0\">返回首页</a></div></div>"))
	}
	r.append(s.ERROR)
	r.write(func() legacy.Text { return r.convert(r.body()) })
	r.writeObject(func() *auth.WAPTextBuffer {
		r.need(p.DownObject != nil)
		return linkListRenderMust(p.DownObject(s.WML))
	})
	return false, nil
}

// Split at UTF16 pipes and use CLR Text.Trim, retaining null-vs-empty fields.
func wapLinkViewLatestGallery(r linkViewRenderer, book *auth.WAPLinkModel, buju2 legacy.Text) error {
	if book == nil {
		return legacy.ErrCLRNullString
	}
	if book.File == nil {
		return legacy.ErrCLRNullString
	}
	x := legacy.TextFromString
	appendFile := func(file legacy.Text, list bool) {
		file = file.Trim()
		if len(file) == 0 {
			return
		}
		url := linkListRenderConcat(x("/link/"), file)
		if list {
			r.append(x(`<li><a class="pic" href="`), url, x(`"><img src="`), url, x(`" /></a></li>`))
			return
		}
		r.append(x(`<a class="pic" href="`), url, x(`"><img src="`), url, x(`" /></a><br/>`))
	}
	start := 0
	if buju2 == nil || !linkListRenderEqual(buju2, "1") {
		r.append(x(`<div id="slideBox" class="slideBox"><div class="bd"><ul>`))
		for i, unit := range book.File {
			if unit == '|' {
				appendFile(book.File[start:i], true)
				start = i + 1
			}
		}
		appendFile(book.File[start:], true)
		r.append(x("</ul></div><div class=\"hd\"><ul></ul></div></div><script type=\"text/javascript\">\nTouchSlide({ \nslideCell:\"#slideBox\",\ntitCell:\".hd ul\", //开启自动分页 autoPage:true ，此时设置 titCell 为导航元素包裹层\nmainCell:\".bd ul\", \neffect:\"leftLoop\", \nautoPage:true,//自动分页\nautoPlay:true //自动播放\n});\n</script>\n<b>网站地址</b>:"), book.Pub, x("<br/><b>网站简介</b>:"), book.Content)
		return nil
	}
	for i, unit := range book.File {
		if unit == '|' {
			appendFile(book.File[start:i], false)
			start = i + 1
		}
	}
	appendFile(book.File[start:], false)
	content := book.Content
	if content == nil {
		content = legacy.Text{}
	}
	content = linkListRenderConcat(content, x("→"))
	split, end := -1, -1
	for i, unit := range content {
		if unit == '→' {
			if split < 0 {
				split = i
			} else {
				end = i
				break
			}
		}
	}
	if split < 0 {
		return legacy.ErrCLRNullString
	}
	if end < 0 {
		end = len(content)
	}
	r.append(x("<b>微信号</b>:<b>"), content[split+1:end], x("</b><br/><b>微信地址</b>:<a href=\""), book.Pub, x("\">点击</a><br/><b>网站简介</b>:"), content[:split])
	return nil
}
