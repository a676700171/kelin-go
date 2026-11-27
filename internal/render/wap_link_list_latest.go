package render

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkListLatestRenderSteps struct {
	Config        *auth.WAPLinkListLatestDisplay
	GetListLayout func([]*auth.WAPLinkLatestLayoutItem, legacy.Text, *auth.WAPWMLContext, legacy.Text) (legacy.Text, error)
	GetWMLContent func(legacy.Text, legacy.Text) (legacy.Text, error)
	Pager         func(*auth.WAPLinkListState, legacy.Text) (legacy.Text, error)
	Rewrite       func() (legacy.Text, error)
}

func RenderWAPLinkListLatest(s *auth.WAPLinkListState, p WAPLinkListRenderSteps, latest WAPLinkListLatestRenderSteps) (ended bool, err error) {
	if latest.Config == nil {
		return RenderWAPLinkList(s, p)
	}
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(linkListRenderFailure)
			if !ok {
				panic(v)
			}
			err = f.err
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return false, legacy.ErrCLRNullString
	}
	r, x, d := linkListRenderer{s, p}, legacy.TextFromString, latest.Config
	if latest.Pager == nil {
		return false, fmt.Errorf("%w: latest slot8 pagination owner", ErrWAPLinkListRenderPending)
	}
	wml := linkListRenderEqual(s.Ver, "1")
	if !wml && latest.GetListLayout == nil {
		return false, fmt.Errorf("%w: latest Page_Layout owner", ErrWAPLinkListRenderPending)
	}
	// Page_Load has already generated the pager. This callback only reads it;
	// settings, counts and SQL are never repeated during rendering.
	pager, e := latest.Pager(s, d.PagerStyle)
	if e != nil {
		return false, e
	}
	r.write(func() legacy.Text { r.need(p.Top != nil); return linkListRenderMust(p.Top(r.class().Name, s.WML)) })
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
		r.append(r.class().Introduce)
		if wml {
			r.append(x("<br/>"))
		}
	}
	if !linkListRenderEqual(r.ad().SecondShowTop, "") {
		r.append(r.ad().SecondShowTop)
		if wml {
			r.append(x("<br/>"))
		}
	}
	if wml {
		if !linkListRenderEqual(d.ShowRank, "1") {
			r.append(x("<select name=\"sort\" value=\""), s.Action, x("\">"))
			r.latestWMLOptions()
			r.append(x("</select>-<b><a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("?action=go&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), r.number(s.CurrentPage), x("\">加入网站</a></b><br/>"))
		}
		r.append(s.LinkTOP)
		r.latestWMLRows()
		r.append(pager)
	} else {
		r.append(x("<!--web-->"))
		if !linkListRenderEqual(d.ShowRank, "1") {
			r.latestRankButtons()
		}
		r.append(x("<!--listS-->"))
		items := []*auth.WAPLinkLatestLayoutItem{}
		content := x("")
		for _, row := range s.Models {
			if row == nil {
				return false, legacy.ErrCLRNullString
			}
			s.Index += s.KK
			if row.Top == 1 {
				row.Title = linkListRenderConcat(x("<img src=\""), s.HTTPStart, x("NetImages/ding.gif\" alt=\"顶\"/>"), row.Title)
			}
			if row.Good == 1 {
				row.Title = linkListRenderConcat(x("<img src=\""), s.HTTPStart, x("NetImages/jing.gif\" alt=\"精\"/>"), row.Title)
			}
			if linkListRenderEqual(s.Action, "hot") || linkListRenderEqual(s.Action, "back") {
				content = linkListRenderConcat(x("<span class=\"right\"> 出"), r.number(row.Click), x("/入"), r.number(row.Re), x("</span>"))
			} else if linkListRenderEqual(s.Action, "smalltype") {
				content = linkListRenderConcat(x("<span class=\"right\"> 得票:"), r.number(row.SmallType), x("</span>"))
			} else if linkListRenderEqual(s.Action, "new") {
				date := linkListRenderMust(legacy.FormatCLRReplyDateZhCN(x("{0:MM-dd HH:mm}"), row.BookDate))
				content = linkListRenderConcat(x("<span class=\"right\"> "), date, x("</span>"))
			}
			// Parse occurs per source row after title/content mutation, as in ASPX.
			layout := linkListRenderMust(d.LayoutNumber())
			title := row.Title
			if layout < 5 {
				title = linkListRenderConcat(title, content)
			}
			date := linkListRenderMust(legacy.FormatCLRVisitGeneralDateZhCN(row.BookDate))
			num := linkListRenderConcat(r.number(s.Index), x("."))
			if row.Image == nil {
				return false, legacy.ErrCLRNullString
			}
			image := row.Image
			absolute := len(image) > 0 && image[0] == '/'
			if !absolute {
				lower := linkListRenderMust(legacy.CLRLowerZhCN(image))
				absolute = len(lower) >= 4 && linkListRenderEqual(lower[:4], "http")
			}
			if !absolute {
				image = linkListRenderConcat(s.HTTPStart, x("link/"), image)
			}
			link := linkListRenderConcat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), r.number(row.ClassID), x("&amp;id="), r.number(row.ID))
			if s.CurrentPage > 1 {
				link = linkListRenderConcat(link, x("&amp;lpage="), r.number(s.CurrentPage))
			}
			var classURL legacy.Text
			if latest.Rewrite != nil && linkListRenderEqual(linkListRenderMust(latest.Rewrite()), "1") {
				classURL = linkListRenderConcat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), r.number(row.ClassID), x("&amp;page=1"))
			}
			items = append(items, &auth.WAPLinkLatestLayoutItem{Title: title, Content: content, BookRe: r.number(row.Re), BookClick: r.number(row.Click), ClassName: row.ClassName, ClassNameURL: classURL, Time: date, Num: num, ImageURL: image, LinkURL: link})
		}
		spec := linkListRenderConcat(d.Layout, x("*"), d.Width, x("*"), d.Height)
		if linkListRenderEqual(d.Layout, "100") {
			r.need(latest.GetWMLContent != nil)
			spec = linkListRenderConcat(d.Layout, x("*"), linkListRenderMust(latest.GetWMLContent(d.WMLLayout, s.SiteID)))
		}
		r.need(latest.GetListLayout != nil)
		r.append(linkListRenderMust(latest.GetListLayout(items, spec, s.WML, x("link"))))
		if s.Models == nil {
			r.append(x("<div class=\"tip\">暂无记录！</div>"))
		}
		r.append(x("<!--listE-->"), pager)
		r.need(p.WEB != nil)
		web := linkListRenderMust(p.WEB(s.ClassID))
		if !linkListRenderEqual(web, "") {
			body := r.body()
			r.need(p.IndexOf != nil)
			start := linkListRenderMust(p.IndexOf(body, x("<!--web-->")))
			if start < 0 || start > len(body) {
				return false, &WAPLinkListSubstringError{}
			}
			r.command(p.Clear)
			r.write(func() legacy.Text {
				if web == nil {
					panic(linkListRenderFailure{legacy.ErrCLRNullString})
				}
				return r.convert(linkListRenderReplaceView(web, body[start:]))
			})
			ended = true
			r.command(p.End)
			return true, nil
		}
	}
	if !linkListRenderEqual(r.ad().SecondShowDown, "") {
		r.append(r.ad().SecondShowDown)
		if wml {
			r.append(x("<br/>"))
		}
	}
	if wml {
		r.latestNavigation(d.DownLink, true)
		if !linkListRenderEqual(r.class().DownTip, "") {
			r.append(x("<br/>"), r.class().DownTip)
		}
		r.append(x("</p>"))
	} else {
		r.latestNavigation(d.DownLink, false)
		if !linkListRenderEqual(r.class().DownTip, "") {
			r.append(r.class().DownTip)
		}
	}
	r.write(func() legacy.Text { return r.convert(r.body()) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text { r.need(p.Down != nil); return linkListRenderMust(p.Down(s.WML)) })
	return false, nil
}

func (r linkListRenderer) latestWMLOptions() {
	x, s := legacy.TextFromString, r.s
	for _, v := range []struct{ action, label string }{{"class", "动态排行"}, {"hot", "人气排行"}, {"new", "最新排行"}, {"back", "链入排行"}, {"smalltype", "投票排行"}, {"good", "推荐网站"}, {"checking", "审核中网站"}} {
		if v.action == "class" && linkListRenderEqual(s.ClassID, "0") {
			continue
		}
		r.append(x("<option value=\""+v.action+"\" onpick=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?action="+v.action+"&amp;classid="), s.ClassID, x("&amp;siteid="), s.SiteID, x("\">"+v.label+"</option>"))
	}
}

func (r linkListRenderer) latestWMLRows() {
	x, s := legacy.TextFromString, r.s
	suffix := x("")
	for _, row := range s.Models {
		if row == nil {
			panic(linkListRenderFailure{legacy.ErrCLRNullString})
		}
		s.Index += s.KK
		r.append(r.number(s.Index), x("."))
		if row.Top == 1 {
			r.append(x("<b>[顶]</b>"))
		}
		if row.Good == 1 {
			r.append(x("<b>[精]</b>"))
		}
		if linkListRenderEqual(s.Action, "hot") || linkListRenderEqual(s.Action, "back") {
			suffix = linkListRenderConcat(x("(点"), r.number(row.Click), x("/返"), r.number(row.Re), x(")"))
		} else if linkListRenderEqual(s.Action, "smalltype") {
			suffix = linkListRenderConcat(x("(得票:"), r.number(row.SmallType), x(")"))
		}
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID, x("&amp;classid="), r.number(row.ClassID), x("&amp;id="), r.number(row.ID), x("&amp;lpage="), r.number(s.CurrentPage), x("\">"), row.Title, suffix, x("</a><br/>"))
	}
	if s.Models == nil {
		r.append(x("暂无记录！<br/>"))
	}
}

func (r linkListRenderer) latestNavigation(down legacy.Text, wml bool) {
	x, s := legacy.TextFromString, r.s
	if linkListRenderEqual(s.Action, "search") {
		if !wml {
			r.append(x("<div class=\"btBox\"><div class=\"bt1\">"))
		}
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.SearchPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("\">返回搜索</a> "))
		if !wml {
			r.append(x("</div></div>"))
		}
	}
	if !linkListRenderEqual(down, "") {
		r.append(down)
	} else {
		if !wml {
			r.append(x("<div class=\"btBox\"><div class=\"bt1\"><a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("?action=go&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), r.number(s.CurrentPage), x("\">加入网站</a> </div></div><div class=\"btBox\"><div class=\"bt2\">"))
		}
		r.append(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), r.number(r.class().ParentID), x("\">返回上级</a> <a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;classid=0\">返回首页</a>"))
		if !wml {
			r.append(x("</div></div>"))
		}
	}
	if wml {
		r.need(r.p.GetVS != nil)
		r.append(linkListRenderMust(r.p.GetVS(s.WML)))
	}
}

func (r linkListRenderer) latestRankButtons() {
	x, s := legacy.TextFromString, r.s
	for i, v := range []struct{ action, label string }{{"class", "动态排行"}, {"hot", "人气排行"}, {"new", "最新排行"}, {"back", "链入排行"}, {"smalltype", "投票排行"}, {"good", "推荐网站"}, {"checking", "审核中"}, {"search", " 搜 索 "}} {
		if i%4 == 0 {
			r.append(x("<div class=\"btBox\"><div class=\"bt4\">"))
		}
		path, action := s.LinkPaths.ListPagePath(), x("&amp;action="+v.action)
		if v.action == "search" {
			path, action = s.LinkPaths.SearchPagePath(), x("")
		}
		r.append(x("<a "))
		if v.action != "search" && (linkListRenderEqual(s.Action, v.action) || v.action == "class" && linkListRenderEqual(s.Action, "")) {
			r.append(x("class=\"btSelect\" "))
		}
		r.append(x("href=\""), s.LinkPaths.URL(s.HTTPStart, path), x("?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, action, x("\">"+v.label+"</a> "))
		if i%4 == 3 {
			r.append(x("</div></div>"))
		}
	}
}
