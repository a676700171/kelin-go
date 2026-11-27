package render

import (
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only primitive helpers are reused: latest Add does not invoke the old
// template sequence, WML branch, or GetVS call.
type WAPLinkAddLatestRenderSteps struct{ WAPLinkAddShellSteps }

func RenderWAPLinkAddLatest(s *auth.WAPLinkAddLatestState, p WAPLinkAddLatestRenderSteps) (err error) {
	defer func() {
		if value := recover(); value != nil {
			if failure, ok := value.(linkAddShellFailure); ok {
				err = failure.err
			} else {
				panic(value)
			}
		}
	}()
	if s == nil || s.WAPLinkAddState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := linkAddShellRuntime{s.WAPLinkAddState, p.WAPLinkAddShellSteps}
	r.need(s.LinkPaths.Add != "" && s.LinkPaths.List != "" && s.LinkPaths.Home != "")
	x, cat := legacy.TextFromString, linkAddShellConcat
	r.write(func() legacy.Text {
		title := r.lang("加入网站|加入网站|content add")
		wml := r.wml()
		r.need(p.Top != nil)
		return linkAddShellMust(p.Top(title, wml))
	})
	r.write(func() legacy.Text {
		return cat(x("<div class=\"subtitle\">"), r.lang("加入网站|加入网站|Add operation"), x("</div>"))
	})
	r.write(func() legacy.Text { return s.ERROR })
	switch s.INFO.String() {
	case "NULL":
		r.raw("<div class=\"tip\">标题和内容不能小于2个字符！  </div>")
	case "REPEAT":
		r.raw("<div class=\"tip\"><b>请不要发重复内容！</b><br/></div>")
	case "WAITING":
		r.write(func() legacy.Text {
			return cat(x("<div class=\"tip\"><b>请再过"), s.CheckIPTime, x("秒后操作！</b><br/></div>"))
		})
	case "LOCK":
		r.raw("<div class=\"tip\"><b>抱歉，您已经被加入黑名单，请注意发帖规则！</b><br/></div>")
	case "OK":
		r.raw("<div class=\"tip\">加入成功！  ")
		if s.AutoCheck.String() == "1" {
			r.raw(" 审核后显示！  ")
		}
		r.write(func() legacy.Text { return cat(x("请将以下地址加入你的网站：<br/>"), s.ToMyLink) })
		r.raw("</div>")
	}
	hidden := func(name string, value legacy.Text) {
		r.write(func() legacy.Text {
			return cat(x("<input type=\"hidden\" name=\""+name+"\" value=\""), value, x("\"/>"))
		})
	}
	if s.INFO.String() != "OK" {
		r.raw("<div class=\"content\">")
		if s.Layout.String() != "1" {
			r.raw("<div class=\"tip\">第一张图作为LOGO图,建议120*120,第二张图可上传二维码图，建议300*300。</div>")
			r.write(func() legacy.Text {
				return cat(x("<form name=\"g1\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("\"   method=\"get\">"))
			})
			r.raw("选择图片:<select name=\"num\">")
			number := func(n int32) {
				r.raw("<option value=\"" + strconv.FormatInt(int64(n), 10) + "\">" + strconv.FormatInt(int64(n), 10) + "</option>")
			}
			number(s.Num)
			for i := int32(1); i < 7; i++ {
				number(i)
			}
			r.raw("</select>")
			hidden("action", x("go"))
			hidden("classid", s.ClassID)
			hidden("siteid", s.SiteID)
			hidden("sid", s.SID)
			r.write(func() legacy.Text {
				return cat(x("<input type=\"submit\"  name=\"bt\" value=\""), r.lang("确定|确定|GO"), x("\"/></form><br/>"))
			})
			r.write(func() legacy.Text {
				return cat(x("缩放:"), r.lang("宽|宽|Width"), x(":<input type=\"text\" name=\"swidth\" form=\"link-add-upload\" size=\"3\" value=\""), s.Width, x("\"/>"))
			})
			r.write(func() legacy.Text {
				return cat(r.lang("高|高|Height"), x(":<input type=\"text\" name=\"sheight\" form=\"link-add-upload\" size=\"3\" value=\""), s.Height, x("\"/> "))
			})
			r.raw("<br/>")
		}
		r.write(func() legacy.Text {
			return cat(x("<form name=\"gt\" id=\"link-add-upload\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("\" enctype=\"multipart/form-data\" method=\"post\">"))
		})
		for i := int32(0); i < s.Num; i++ {
			label := "第" + strconv.FormatInt(int64(i+1), 10) + "张图："
			if i == 0 {
				label = "第1张选LOGO图标："
			} else if i == 1 {
				label = "第2张选二维码图："
			}
			r.raw(label)
			r.raw("<input type=\"file\" name=\"book_file\" value=\"\"/> ")
			r.raw("<br/>")
		}
		classID := func(row *auth.WAPClassModel) legacy.Text {
			if row == nil {
				panic(linkAddShellFailure{legacy.ErrCLRNullString})
			}
			r.need(p.ClassNumber != nil && p.Int64Text != nil)
			return linkAddShellMust(p.Int64Text(linkAddShellMust(p.ClassNumber(row, "classid"))))
		}
		if s.Classes != nil && len(s.Classes.Rows) == 1 {
			r.write(func() legacy.Text {
				return cat(x("<input type=\"hidden\" name=\"toclassid\" value=\""), classID(s.Classes.Rows[0]), x("\"/>"))
			})
		} else {
			r.raw("选择分类:<br/><select name=\"toclassid\">")
			r.write(func() legacy.Text {
				return cat(x("<option value=\""), s.ToClassID, x("\">"), s.ToClassID, x("</option>"))
			})
			for i := 0; s.Classes != nil && i < len(s.Classes.Rows); i++ {
				row := s.Classes.Rows[i]
				r.write(func() legacy.Text {
					first, second := classID(row), classID(row)
					r.need(p.ClassText != nil)
					return cat(x("<option value=\""), first, x("\">"), second, x("_"), linkAddShellMust(p.ClassText(row, "classname")), x("</option>"))
				})
			}
			r.raw("</select><br/>")
		}
		field := func(name string, value legacy.Text) {
			r.write(func() legacy.Text {
				return cat(x("<input type=\"text\" name=\""+name+"\" class=\"txt\" value=\""), value, x("\"/><br/>"))
			})
		}
		if s.Layout.String() == "1" {
			r.raw("微信名称*:<br/>")
		} else {
			r.write(func() legacy.Text { return cat(r.lang("网站名称|网站名称|Title"), x("*:<br/>")) })
		}
		field("book_title", s.Title)
		if s.Layout.String() == "1" {
			r.raw("微信号*:<br/>")
			field("book_weixin", s.WeChat)
			r.raw("微信地址(关注地址或微信文章地址)*:<br/>")
		} else {
			r.write(func() legacy.Text { return cat(r.lang("网站地址|网站地址|address"), x("*:<br/>")) })
		}
		field("book_pub", s.Pub)
		if s.Layout.String() == "1" {
			r.raw("微信简介*:<br/>")
		} else {
			r.write(func() legacy.Text { return cat(r.lang("简介|简介|Content"), x("*:<br/>")) })
		}
		r.write(func() legacy.Text {
			return cat(x("<textarea name=\"book_content\" rows=\"5\" style=\"width:100%\">"), s.Content, x("</textarea><br/>"))
		})
		hidden("action", x("gomod"))
		hidden("classid", s.ClassID)
		hidden("siteid", s.SiteID)
		hidden("page", s.Page)
		hidden("sid", s.SID)
		r.write(func() legacy.Text {
			return cat(x("<input type=\"submit\"  name=\"bt\" class=\"btn\" value=\""), r.lang("提 交|提 交|submit"), x("\"/></form>"))
		})
		r.raw("</div>")
	}
	r.raw("<div class=\"btBox\"><div class=\"bt2\">")
	r.write(func() legacy.Text {
		return cat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), s.Page, x("\">"), r.lang("返回上级|返回上级|Back to list"), x("</a> "))
	})
	r.write(func() legacy.Text {
		return cat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("\">"), r.lang("返回首页|返回首页|Back to list"), x("</a>"))
	})
	r.raw("</div></div>")
	r.write(func() legacy.Text { wml := r.wml(); r.need(p.Down != nil); return linkAddShellMust(p.Down(wml)) })
	return nil
}
