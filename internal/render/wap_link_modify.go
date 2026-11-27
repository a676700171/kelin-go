package render

import (
	"html"
	"net/url"
	"reflect"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkModifyRenderSteps struct {
	Latest   *auth.WAPLinkModifyLatestDisplay
	Top      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response func() (auth.WAPMessageResponse, error)
	GetLang  func(legacy.Text) (legacy.Text, error)
	GetVS    func(*auth.WAPWMLContext) (legacy.Text, error)
	Host     func() (legacy.Text, error)
}

// Each write mirrors one ASPX Response.Write expression. In particular,
// failures retain earlier output; Top and Down use the object overload.
func RenderWAPLinkModify(s *auth.WAPLinkModifyState, p WAPLinkModifyRenderSteps) (ended bool, err error) {
	if p.Latest != nil {
		return renderWAPLinkModifyLatest(s, p)
	}
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{GetLang: p.GetLang}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	lang := func(v string) legacy.Text { return r.lang(x(v)) }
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
	literal := func(v string) { write(func() legacy.Text { return x(v) }) }
	book := func(key string) legacy.Text {
		model := s.Book
		if model == nil {
			personalRenderNull()
		}
		switch key {
		case "book_title":
			return model.Title
		case "book_author":
			return model.Author
		case "book_pub":
			return model.Pub
		default:
			return model.Content
		}
	}
	const backLabel = "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"
	const modifyLabel = "\u4fee \u6539|\u4fee \u6539|Modify"
	list := func(prefix, tail string) {
		write(func() legacy.Text {
			return cat(x(prefix), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?siteid="), s.SiteID,
				x("&amp;classid="), s.ClassID, x("&amp;page="), s.Page, x("&amp;sid="), s.SID,
				x("\">"), lang(backLabel), x(tail))
		})
	}
	info := func() {
		if personalRenderEqual(s.INFO, "OK") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|Successfully modified")
			})
			literal("</b><br/>")
			list("<a href=\"", "</a><br/>")
		} else if personalRenderEqual(s.INFO, "NULL") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u7f51\u7ad9\u540d\u79f0\u6216\u7b80\u4ecb\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u7f51\u7ad9\u540d\u79f0\u6216\u7b80\u4ecb\u4e0d\u80fd\u7232\u7a7a\uff01|The title or content can not be empty!")
			})
			literal("</b><br/>")
		}
	}
	label := func(resource, suffix string) {
		write(func() legacy.Text { return cat(lang(resource), x(suffix)) })
	}
	input := func(wml bool, key string) {
		write(func() legacy.Text {
			name := x(key)
			if wml {
				name = cat(name, s.R)
			}
			if wml && key == "book_content" {
				return cat(x("<input type=\"text\"  name=\""), name, x("\" value=\""), book(key), x("\" /><br/>"))
			}
			return cat(x("<input type=\"text\" name=\""), name, x("\" value=\""), book(key), x("\"/><br/>"))
		})
	}
	share := func() {
		write(func() legacy.Text {
			prefix := cat(x("<input type=\"text\" name=\"toshare"), s.R, x("\" value=\"http://"))
			r.need(p.Host != nil)
			host := personalRenderMust(p.Host())
			path := s.LinkPaths.ReturnPagePath()
			if len(path) > 0 && path[0] == '/' {
				path = path[1:]
			}
			return cat(prefix, host, x("/"), path, x("?id="), s.SiteID, x("_"), s.ID, x("\"/><br/>"))
		})
	}
	field := func(wml bool, name string, value func() legacy.Text) {
		write(func() legacy.Text {
			prefix := "<input type=\"hidden\" name=\""
			if wml {
				prefix = "<postfield name=\""
			}
			return cat(x(prefix+name+"\" value=\""), value(), x("\"/>"))
		})
	}
	fields := func(wml bool) {
		field(wml, "action", func() legacy.Text { return x("gomod") })
		field(wml, "id", func() legacy.Text { return s.ID })
		field(wml, "classid", func() legacy.Text { return s.ClassID })
		field(wml, "siteid", func() legacy.Text { return s.SiteID })
		field(wml, "page", func() legacy.Text { return s.Page })
		if wml {
			for _, key := range []string{"book_title", "book_author", "book_pub", "book_content"} {
				field(true, key, func() legacy.Text { return cat(x("$("+key), s.R, x(")")) })
			}
		}
		field(wml, "sid", func() legacy.Text { return s.SID })
	}
	vs := func() {
		write(func() legacy.Text {
			r.need(p.GetVS != nil)
			return personalRenderMust(p.GetVS(s.WML))
		})
	}
	object(func() *auth.WAPTextBuffer {
		title := lang("\u4fee\u6539\u7b80\u4ecb|\u4fee\u6539\u7b80\u4ecb|content modification")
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
			return cat(x("<form name=\"go\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminModifyPagePath()), x("\" method=\"post\">"))
		})
	}
	label("\u7f51\u7ad9\u540d\u79f0|\u7f51\u7ad9\u540d\u79f0|Title", "*:<br/>")
	input(wml, "book_title")
	label("\u4f5c\u8005|\u4f5c\u8005|Author", ":<br/>")
	input(wml, "book_author")
	pubLabel := "\u7f51\u7ad9\u5730\u5740|\u7f51\u7ad9\u5730\u5740|User ID"
	if wml {
		pubLabel = "\u7f51\u7ad9\u5730\u5740|\u7f51\u7ad9\u5730\u5740|User id"
	}
	label(pubLabel, ":<br/>")
	input(wml, "book_pub")
	label("\u7ed9\u5bf9\u65b9\u5730\u5740|\u7ed9\u5bf9\u65b9\u5730\u5740|\u7ed9\u5bf9\u65b9\u5730\u5740", ":<br/>")
	share()
	label("\u7b80\u4ecb|\u7b80\u4ecb|Content", "*:<br/>")
	if wml {
		input(true, "book_content")
		write(func() legacy.Text {
			return cat(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminModifyPagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	} else {
		write(func() legacy.Text {
			return cat(x("<textarea name=\"book_content\" rows=\"6\" style=\"width:100%\">"),
				personalRenderReplace(book("book_content"), "[br]", x("\r\n")), x("</textarea><br/>"))
		})
	}
	fields(wml)
	if wml {
		write(func() legacy.Text { return cat(x("</go>"), lang(modifyLabel), x("</anchor><br/><br/>")) })
	} else {
		write(func() legacy.Text {
			return cat(x("<input type=\"submit\" name=\"bt\" value=\""), lang(modifyLabel), x("\"/>"))
		})
		literal("</form></div>")
		literal("<div class=\"mylink\">")
	}
	list("<br/><a href=\"", "</a>")
	vs()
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

// The explicit latest branch follows the supplied 2026-02-20 HTML form. Old
// callers keep the earlier renderer; no missing columns become empty data.
func renderWAPLinkModifyLatest(s *auth.WAPLinkModifyState, p WAPLinkModifyRenderSteps) (bool, error) {
	if err := auth.ValidateWAPLinkModifyLatestDisplay(s, p.Latest); err != nil {
		return false, err
	}
	if p.Top == nil || p.Down == nil || p.GetLang == nil || p.Response == nil || p.Host == nil {
		return false, auth.ErrWAPLinkPending
	}
	x := legacy.TextFromString
	lang := func(value string) (string, error) {
		text, err := p.GetLang(x(value))
		if err != nil {
			return "", err
		}
		if text == nil {
			return "", auth.ErrWAPLinkPending
		}
		return html.EscapeString(text.String()), nil
	}
	title, err := p.GetLang(x("\u4fee\u6539\u7b80\u4ecb|\u4fee\u6539\u7b80\u4ecb|content modification"))
	if err != nil {
		return false, err
	}
	top, err := p.Top(title, s.WML)
	if err != nil {
		return false, err
	}
	response, err := p.Response()
	if err != nil {
		return false, err
	}
	if wapLinkModifyRenderResponseNull(response) {
		return false, auth.ErrWAPLinkPending
	}
	if err := response.WriteObject(top); err != nil {
		return false, err
	}
	host, err := p.Host()
	if err != nil {
		return false, err
	}
	var body strings.Builder
	e := html.EscapeString
	label := func(value string) error {
		text, err := lang(value)
		if err == nil {
			body.WriteString(text)
		}
		return err
	}
	input := func(kind, name, value string) {
		body.WriteString(`<input type="` + kind + `" name="` + e(name) + `" value="` + e(value) + `"/>`)
	}
	list := s.LinkPaths.AdminList + "?siteid=" + url.QueryEscape(s.SiteID.String()) + "&classid=" + url.QueryEscape(s.ClassID.String()) + "&page=" + url.QueryEscape(s.Page.String())
	back, err := lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")
	if err != nil {
		return false, err
	}
	body.WriteString(`<div class="subtitle">`)
	if err := label("\u4fee\u6539\u64cd\u4f5c|\u4fee\u6539\u64cd\u4f5c|Modify operation"); err != nil {
		return false, err
	}
	body.WriteString(`</div><div class="tip">` + e(s.ERROR.String()))
	if s.INFO.String() == "OK" {
		body.WriteString("<b>")
		if err := label("\u4fee\u6539\u6210\u529f\uff01|\u4fee\u6539\u6210\u529f\uff01|Successfully modified"); err != nil {
			return false, err
		}
		body.WriteString(`</b> <a href="` + e(list) + `">` + back + `</a><br/>`)
	} else if s.INFO.String() == "NULL" {
		body.WriteString("<b>")
		if err := label("\u7f51\u7ad9\u540d\u79f0\u6216\u7b80\u4ecb\u4e0d\u80fd\u4e3a\u7a7a\uff01|\u7f51\u7ad9\u540d\u79f0\u6216\u7b80\u4ecb\u4e0d\u80fd\u7232\u7a7a\uff01|The title or content can not be empty!"); err != nil {
			return false, err
		}
		body.WriteString("</b><br/>")
	}
	body.WriteString(`</div><div class="content"><form name="go" action="` + e(s.LinkPaths.AdminModify) + `" method="post">`)
	imageLink := func(kind string) string {
		return e(p.Latest.ImageEditorPath + "?types=" + kind + "&siteid=" + url.QueryEscape(s.SiteID.String()) + "&classid=" + url.QueryEscape(s.ClassID.String()) + "&id=" + url.QueryEscape(s.ID.String()) + "&sid=" + url.QueryEscape(s.SID.String()))
	}
	body.WriteString("\u5217\u8868\u663e\u793aLOGO\u56fe:")
	body.WriteString(`<a href="` + imageLink("1") + `">` + "\u3010\u7f16\u8f91\u56fe\u7247\u3011" + `</a><br/>`)
	body.WriteString(`<img src="/link/` + e(s.Book.Image.String()) + `" style="width:120px;height:120px" alt="` + "\u5217\u8868\u663e\u793a\u56fe" + `"/><br/>`)
	input("hidden", "book_img", s.Book.Image.String())
	body.WriteString("\u9876\u90e8\u5212\u56fe,\u591a\u4e2a\u7528|\u533a\u5206,")
	body.WriteString(`<a href="` + imageLink("2") + `">` + "\u3010\u7f16\u8f91\u56fe\u7247\u3011" + `</a><br/>`)
	for _, image := range strings.Split(s.Book.File.String(), "|") {
		if strings.TrimSpace(image) != "" {
			body.WriteString(`<img src="/link/` + e(image) + `" style="width:150px;height:150px" alt="` + "\u5212\u52a8\u56fe" + `"/>`)
		}
	}
	input("hidden", "book_file", s.Book.File.String())
	body.WriteString("<br/>")
	for _, field := range []struct{ name, value, title, suffix string }{
		{"book_title", s.Book.Title.String(), "\u7f51\u7ad9\u540d\u79f0|\u7f51\u7ad9\u540d\u79f0|Title", "*:<br/>"},
		{"book_author", s.Book.Author.String(), "\u4f5c\u8005|\u4f5c\u8005|Author", ":<br/>"},
		{"book_pub", s.Book.Pub.String(), "\u7f51\u7ad9\u5730\u5740|\u7f51\u7ad9\u5730\u5740|User ID", ":<br/>"},
		{"toshare" + s.R.String(), "http://" + host.String() + "/" + strings.TrimPrefix(s.LinkPaths.Return, "/") + "?id=" + s.SiteID.String() + "_" + s.ID.String(), "\u7ed9\u5bf9\u65b9\u5730\u5740|\u7ed9\u5bf9\u65b9\u5730\u5740|\u7ed9\u5bf9\u65b9\u5730\u5740", ":<br/>"},
	} {
		if err := label(field.title); err != nil {
			return false, err
		}
		body.WriteString(field.suffix)
		input("text", field.name, field.value)
		body.WriteString("<br/>")
	}
	body.WriteString("\u4ece\u5bf9\u65b9\u8fc7\u6765\u6307\u5b9a\u8df3\u8f6c\u5730\u5740:<br/>")
	input("text", "redirectURL", s.Book.RedirectURL.String())
	body.WriteString("<br/>(\u7559\u7a7a\u8f6c\u81f3\u9996\u9875\uff0c\u5426\u5219\u5fc5\u987b\u4e3a\u672c\u7ad9\u5730\u5740\uff0c\u53bb\u6389http://\u57df\u540d\uff0c\u4ee5/\u5f00\u5934\uff0c\u4f8b/shop/book_list.html?siteid=1000&amp;classid=8)<br/>")
	if err := label("\u7b80\u4ecb|\u7b80\u4ecb|Content"); err != nil {
		return false, err
	}
	body.WriteString("(\u6ce8\u610f\u5982\u662f\u5fae\u4fe1\u6a21\u5f0f\u5185\u5bb9\u540e\u9762\u5e26\u201c\u2192\u5fae\u4fe1\u53f7\u201d):<br/>")
	body.WriteString(`<textarea name="book_content" rows="6" style="width:100%">` + e(strings.ReplaceAll(s.Book.Content.String(), "[br]", "\r\n")) + `</textarea><br/>`)
	for _, field := range []struct{ name, value string }{
		{"action", "gomod"}, {"id", s.ID.String()}, {"classid", s.ClassID.String()}, {"siteid", s.SiteID.String()}, {"page", s.Page.String()}, {"sid", s.SID.String()}, {"csrf", p.Latest.CSRF.String()},
	} {
		input("hidden", field.name, field.value)
	}
	modify, err := lang("\u4fee \u6539|\u4fee \u6539|Modify")
	if err != nil {
		return false, err
	}
	body.WriteString(`<input type="submit" name="bt" value="` + modify + `"/></form></div><div class="btBox"><div class="bt1"><a href="` + e(list) + `">` + back + `</a></div></div>`)
	if err := response.WriteString(x(body.String())); err != nil {
		return false, err
	}
	down, err := p.Down(s.WML)
	if err != nil {
		return false, err
	}
	response, err = p.Response()
	if err != nil {
		return false, err
	}
	if wapLinkModifyRenderResponseNull(response) {
		return false, auth.ErrWAPLinkPending
	}
	return false, response.WriteObject(down)
}

func wapLinkModifyRenderResponseNull(response auth.WAPMessageResponse) bool {
	if response == nil {
		return true
	}
	value := reflect.ValueOf(response)
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		return value.IsNil()
	default:
		return false
	}
}
