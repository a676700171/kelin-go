package render

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkListRenderPending = errors.New("original Link List renderer dependency is pending")

type WAPLinkListRenderSteps struct {
	Response    func() (func(legacy.Text) error, error)
	Top         func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Down, GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
	Convert     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	WEB         func(legacy.Text) (legacy.Text, error)
	IndexOf     auth.WAPCultureIndexOf
	Int64Text   func(int64) (legacy.Text, error)
	Clear, End  func() error
	AfterAppend func(*auth.WAPLinkListState) error
}

type linkListRenderFailure struct{ err error }
type linkListRenderer struct {
	s *auth.WAPLinkListState
	p WAPLinkListRenderSteps
}

func linkListRenderMust[T any](value T, err error) T {
	if err != nil {
		panic(linkListRenderFailure{err})
	}
	return value
}

func (r linkListRenderer) need(ok bool) {
	if !ok {
		panic(linkListRenderFailure{ErrWAPLinkListRenderPending})
	}
}

func linkListRenderConcat(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func linkListRenderReplaceView(source, view legacy.Text) legacy.Text {
	marker := legacy.TextFromString("[view]")
	out := legacy.Text{}
	for i := 0; i < len(source); {
		if i+len(marker) <= len(source) && slices.Equal(source[i:i+len(marker)], marker) {
			out = append(out, view...)
			i += len(marker)
		} else {
			out = append(out, source[i])
			i++
		}
	}
	return out
}

func linkListRenderEqual(v legacy.Text, s string) bool {
	return v != nil && slices.Equal(v, legacy.TextFromString(s))
}

func (r linkListRenderer) class() *auth.WAPClassModel {
	if r.s.Class == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return r.s.Class
}

func (r linkListRenderer) ad() *auth.WAPAdShowModel {
	if r.s.Ad == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return r.s.Ad
}

func (r linkListRenderer) number(v int64) legacy.Text {
	r.need(r.p.Int64Text != nil)
	return linkListRenderMust(r.p.Int64Text(v))
}

func (r linkListRenderer) append(parts ...legacy.Text) {
	r.appendBuild(func() legacy.Text { return linkListRenderConcat(parts...) })
}

func (r linkListRenderer) appendBuild(build func() legacy.Text) {
	buffer := r.s.HTML
	value := build()
	if buffer == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	*buffer = append(*buffer, value...)
	if r.p.AfterAppend != nil {
		linkListRenderMust(true, r.p.AfterAppend(r.s))
	}
}

// Acquire Response before evaluating the Write argument, as the original IL.
func (r linkListRenderer) write(build func() legacy.Text) {
	r.need(r.p.Response != nil)
	writer := linkListRenderMust(r.p.Response())
	value := build()
	if writer == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	linkListRenderMust(true, writer(value))
}

func (r linkListRenderer) command(action func() error) {
	r.need(r.p.Response != nil)
	writer := linkListRenderMust(r.p.Response())
	if writer == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	r.need(action != nil)
	linkListRenderMust(true, action())
}

func (r linkListRenderer) convert(value legacy.Text) legacy.Text {
	r.need(r.p.Convert != nil)
	return linkListRenderMust(r.p.Convert(value, r.s.WML))
}

func (r linkListRenderer) body() legacy.Text {
	if r.s.HTML == nil {
		panic(linkListRenderFailure{legacy.ErrCLRNullString})
	}
	return linkListRenderConcat(*r.s.HTML)
}

func (r linkListRenderer) options(wml bool) {
	x, s := legacy.TextFromString, r.s
	for _, option := range []struct{ action, label string }{
		{"class", "\u52a8\u6001\u6392\u884c"}, {"hot", "\u4eba\u6c14\u6392\u884c"}, {"new", "\u6700\u65b0\u6392\u884c"},
		{"back", "\u94fe\u5165\u6392\u884c"}, {"smalltype", "\u6295\u7968\u6392\u884c"}, {"good", "\u63a8\u8350\u7f51\u7ad9"}, {"checking", "\u5ba1\u6838\u4e2d\u7f51\u7ad9"},
	} {
		if option.action == "class" && linkListRenderEqual(s.ClassID, "0") {
			continue
		}
		if wml {
			r.append(x("<option value=\""+option.action+"\" onpick=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()),
				x("?action="+option.action+"&amp;classid="), s.ClassID, x("&amp;siteid="), s.SiteID,
				x("&amp;sid="), s.SID, x("\">"+option.label+"</option>"))
		} else {
			if option.action == "class" {
				r.append(x("<option value=\"class\">" + option.label + "</option>"))
				continue
			}
			r.append(x("<option value=\"" + option.action + "\""))
			if option.action != "class" && linkListRenderEqual(s.Action, option.action) {
				r.append(x(" selected "))
			}
			r.append(x(">" + option.label + "</option>"))
		}
	}
}

func (r linkListRenderer) rows(wml bool) {
	x, s := legacy.TextFromString, r.s
	suffix := legacy.Text{}
	for i := 0; s.Models != nil && i < len(s.Models); i++ {
		if !wml {
			if i%2 == 0 {
				r.append(x("<div class=\"line1\">"))
			} else {
				r.append(x("<div class=\"line2\">"))
			}
		}
		s.Index += s.KK
		r.appendBuild(func() legacy.Text { return linkListRenderConcat(r.number(s.Index), x(".")) })
		row := func() *auth.WAPLinkModel {
			if s.Models == nil {
				panic(linkListRenderFailure{legacy.ErrCLRNullString})
			}
			if i >= len(s.Models) {
				panic(linkListRenderFailure{&WAPLinkListRowIndexError{}})
			}
			if s.Models[i] == nil {
				panic(linkListRenderFailure{legacy.ErrCLRNullString})
			}
			return s.Models[i]
		}
		if row().Top == 1 {
			if wml {
				r.append(x("<b>[\u9876]</b>"))
			} else {
				r.append(x("<img src=\""), s.HTTPStart, x("NetImages/ding.gif\" alt=\"\u9876\"/>"))
			}
		}
		if row().Good == 1 {
			if wml {
				r.append(x("<b>[\u7cbe]</b>"))
			} else {
				r.append(x("<img src=\""), s.HTTPStart, x("NetImages/jing.gif\" alt=\"\u7cbe\"/>"))
			}
		}
		if linkListRenderEqual(s.Action, "hot") || linkListRenderEqual(s.Action, "back") {
			suffix = linkListRenderConcat(x("(\u70b9"), r.number(row().Click), x("/\u8fd4"), r.number(row().Re), x(")"))
		} else if linkListRenderEqual(s.Action, "smalltype") {
			suffix = linkListRenderConcat(x("(\u5f97\u7968:"), r.number(row().SmallType), x(")"))
		}
		ending := "</a></div>"
		if wml {
			ending = "</a><br/>"
		}
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID,
				x("&amp;classid="), r.number(row().ClassID), x("&amp;id="), r.number(row().ID), x("&amp;lpage="), r.number(s.CurrentPage),
				x("&amp;sid="), s.SID, x("\">"), row().Title, suffix, x(ending))
		})
	}
	if s.Models == nil {
		if wml {
			r.append(x("\u6682\u65e0\u8bb0\u5f55\uff01<br/>"))
		} else {
			r.append(x("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>"))
		}
	}
}

func (r linkListRenderer) navigation() {
	x, s := legacy.TextFromString, r.s
	if linkListRenderEqual(s.Action, "search") {
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.SearchPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u641c\u7d22</a> "))
	}
	if !linkListRenderEqual(s.DownLink, "") {
		r.append(s.DownLink)
	} else {
		r.appendBuild(func() legacy.Text {
			return linkListRenderConcat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), r.number(r.class().ParentID),
				x("&amp;sid="), s.SID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
		})
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid=0&amp;sid="), s.SID, x("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	r.need(r.p.GetVS != nil)
	r.appendBuild(func() legacy.Text { return linkListRenderMust(r.p.GetVS(s.WML)) })
}

// ended reports the wrapper branch even if a test End callback returns.
// Errors are propagated, not converted to the Page's show* ERROR field.
func RenderWAPLinkList(s *auth.WAPLinkListState, p WAPLinkListRenderSteps) (ended bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(linkListRenderFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return false, legacy.ErrCLRNullString
	}
	r := linkListRenderer{s, p}
	x := legacy.TextFromString
	r.write(func() legacy.Text {
		title := r.class().Name
		r.need(p.Top != nil)
		return linkListRenderMust(p.Top(title, s.WML))
	})
	wml := linkListRenderEqual(s.Ver, "1")
	if wml {
		r.append(x("<p align=\""), r.class().Position, x("\">"))
	}
	if !linkListRenderEqual(r.class().SiteImg, "UploadFiles/no.gif") && !linkListRenderEqual(r.class().SiteImg, "NetImages/no.gif") {
		if wml {
			r.append(x("<img src=\""), s.HTTPStart, r.class().SiteImg, x("\" alt=\"LOGO\"/><br/>"))
		} else {
			r.append(x("<div class=\"logo\"><img src=\""), s.HTTPStart, r.class().SiteImg, x("\" alt=\"LOGO\"/></div>"))
		}
	}
	if !linkListRenderEqual(r.class().Introduce, "") {
		if wml {
			r.append(r.class().Introduce, x("<br/>"))
		} else {
			r.append(r.class().Introduce)
		}
	}
	if !linkListRenderEqual(r.ad().SecondShowTop, "") {
		if wml {
			r.append(r.ad().SecondShowTop, x("<br/>"))
		} else {
			r.append(r.ad().SecondShowTop)
		}
	}
	if wml {
		r.append(x("<select name=\"sort\" value=\""), s.Action, x("\">"))
	} else {
		r.append(x("<div class=\"subtitle\">"))
		r.append(x("<form name=\"f\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("\" method=\"get\">"))
		r.append(x("<select name=\"action\">"))
	}
	r.options(wml)
	r.append(x("</select>"))
	if !wml {
		r.append(x("<input type=\"hidden\" name=\"siteid\" value=\""), s.SiteID, x("\"/>"))
		r.append(x("<input type=\"hidden\" name=\"classid\" value=\""), s.ClassID, x("\"/>"))
		r.append(x("<input type=\"hidden\" name=\"sid\" value=\""), s.SID, x("\"/>"))
		r.append(x("<input type=\"submit\" name=\"g\" value=\"\u786e\u5b9a\"/>"))
	}
	start, end := "-<a href=\"", "</a>"
	if wml {
		start, end = "-<b><a href=\"", "</a></b><br/>"
	}
	r.appendBuild(func() legacy.Text {
		return linkListRenderConcat(x(start), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("?action=go&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID,
			x("&amp;page="), r.number(s.CurrentPage), x("&amp;sid="), s.SID, x("\">\u52a0\u5165\u7f51\u7ad9"+end))
	})
	if !wml {
		r.append(x("</form></div>"))
	}
	r.append(s.LinkTOP)
	r.rows(wml)
	r.append(s.LinkURL)
	if !wml {
		r.need(p.WEB != nil)
		web := linkListRenderMust(p.WEB(s.ClassID))
		if !linkListRenderEqual(web, "") {
			body := r.body()
			r.need(p.IndexOf != nil)
			index := linkListRenderMust(p.IndexOf(body, x("<div class=\"subtitle\">")))
			if index < 0 || index > len(body) {
				return false, &WAPLinkListSubstringError{}
			}
			view := linkListRenderConcat(body[index:])
			r.command(p.Clear)
			r.write(func() legacy.Text {
				if web == nil {
					panic(linkListRenderFailure{legacy.ErrCLRNullString})
				}
				return r.convert(linkListRenderReplaceView(web, view))
			})
			ended = true
			r.command(p.End)
			return true, nil
		}
	}
	if !linkListRenderEqual(r.ad().SecondShowDown, "") {
		if wml {
			r.append(r.ad().SecondShowDown, x("<br/>"))
		} else {
			r.append(r.ad().SecondShowDown)
		}
	}
	if !wml {
		r.append(x("<div class=\"mylink\">"))
	}
	r.navigation()
	if !wml {
		r.append(x("</div>"))
	}
	if !linkListRenderEqual(r.class().DownTip, "") {
		if wml {
			r.append(x("<br/>"), r.class().DownTip)
		} else {
			r.append(r.class().DownTip)
		}
	}
	if wml {
		r.append(x("</p>"))
	}
	r.write(func() legacy.Text { return r.convert(r.body()) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text { r.need(p.Down != nil); return linkListRenderMust(p.Down(s.WML)) })
	return false, nil
}

type WAPLinkListSubstringError struct{}

func (*WAPLinkListSubstringError) Error() string {
	return "original Link List Substring startIndex was outside the string"
}
func (*WAPLinkListSubstringError) CLRType() string { return "System.ArgumentOutOfRangeException" }

type WAPLinkListRowIndexError struct{}

func (*WAPLinkListRowIndexError) Error() string {
	return "original Link List row index was outside the list"
}
func (*WAPLinkListRowIndexError) CLRType() string { return "System.ArgumentOutOfRangeException" }
