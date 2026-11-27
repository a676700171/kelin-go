package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkChangeRenderSteps struct {
	Top          func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down         func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response     func() (auth.WAPMessageResponse, error)
	GetLang      func(legacy.Text) (legacy.Text, error)
	GetVS        func(*auth.WAPWMLContext) (legacy.Text, error)
	Int64Text    func(int64) (legacy.Text, error)
	ClassText    func(*auth.WAPClassModel, string) (legacy.Text, error)
	ClassNumber  func(*auth.WAPClassModel, string) (int64, error)
	ClassesCount func(*auth.WAPClassList) (int, error)
	ClassesItem  func(*auth.WAPClassList, int) (*auth.WAPClassModel, error)
}

// Each call below is one ASPX Write expression. A later failed expression
// preserves earlier output; no builder, redirect, Clear or End is introduced.
func RenderWAPLinkChange(s *auth.WAPLinkChangeState, p WAPLinkChangeRenderSteps) (ended bool, err error) {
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
	classText := func(model *auth.WAPClassModel) legacy.Text {
		if model == nil {
			personalRenderNull()
		}
		if p.ClassText != nil {
			return personalRenderMust(p.ClassText(model, "classname"))
		}
		return model.Name
	}
	classNumber := func(model *auth.WAPClassModel) int64 {
		if model == nil {
			personalRenderNull()
		}
		if p.ClassNumber != nil {
			return personalRenderMust(p.ClassNumber(model, "classid"))
		}
		return model.ClassID
	}
	count := func() int {
		list := s.Classes
		if list == nil {
			personalRenderNull()
		}
		if p.ClassesCount != nil {
			return personalRenderMust(p.ClassesCount(list))
		}
		return len(list.Rows)
	}
	item := func(i int) *auth.WAPClassModel {
		list := s.Classes
		if list == nil {
			personalRenderNull()
		}
		if p.ClassesItem != nil {
			return personalRenderMust(p.ClassesItem(list, i))
		}
		if i < 0 || i >= len(list.Rows) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		return list.Rows[i]
	}
	options := func() {
		for i := 0; s.Classes != nil && i < count(); i++ {
			write(func() legacy.Text {
				// C# fills Object[] before formatting either boxed classid.
				first := classNumber(item(i))
				second := classNumber(item(i))
				name := classText(item(i))
				format := p.Int64Text
				if format == nil {
					format = legacy.FormatCLRMembershipInt64ZhCN
				}
				left := personalRenderMust(format(first))
				right := personalRenderMust(format(second))
				return cat(x("<option value=\""), left, x("\">"), right, x("_"), name, x("</option>"))
			})
		}
	}
	list := func(prefix, resource, suffix string, moved bool) {
		write(func() legacy.Text {
			class, page := s.ClassID, s.Page
			if moved {
				class, page = s.ToClassID, x("1")
			}
			return cat(x(prefix), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?siteid="), s.SiteID,
				x("&amp;classid="), class, x("&amp;page="), page, x("&amp;sid="), s.SID, x("\">"), lang(resource), x(suffix))
		})
	}
	info := func() {
		if personalRenderEqual(s.INFO, "OK") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u8f6c\u79fb\u6210\u529f\uff01|\u8f49\u79fb\u6210\u529f\uff01|Transfer modified")
			})
			literal("</b><br/>")
			list("<a href=\"", "\u8fd4\u56de\u539f\u5217\u8868|\u8fd4\u56de\u539f\u5217\u8868|Return to Original list", "</a><br/>", false)
			list("<a href=\"", "\u8fd4\u56de\u8f6c\u79fb\u5217\u8868|\u8fd4\u56de\u5217\u8868|Return to new list", "</a><br/>", true)
		} else if personalRenderEqual(s.INFO, "NULL") {
			literal("<b>")
			write(func() legacy.Text {
				return lang("\u8bf7\u9009\u62e9\u680f\u76ee\uff01|\u8acb\u9078\u64c7\u6b04\u76ee\uff01|Please select the part!")
			})
			literal("</b><br/>")
		}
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
	const confirm = "\u786e \u5b9a|\u78ba \u5b9a|sure? really"
	object(func() *auth.WAPTextBuffer {
		title := lang("\u8f6c\u79fb\u680f\u76ee|\u8f49\u79fb\u6b04\u76ee|Transfer part")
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
	}
	write(func() legacy.Text {
		return cat(lang("\u539f\u680f\u76eeID|\u539f\u6b04\u76eeID|Original classID"), x(": "), s.ClassID, x("<br/>"))
	})
	write(func() legacy.Text {
		return cat(lang("\u539f\u680f\u76ee\u540d|\u539f\u6b04\u76ee\u540d|Class Name"), x(": "), classText(s.Class), x("<br/>"))
	})
	write(func() legacy.Text {
		return cat(lang("\u8f6c\u79fb\u540e\u680f\u76ee|\u8f49\u79fb\u5f8c\u6b04\u76ee|Change ClassID"), x("*:<br/>"))
	})
	if wml {
		write(func() legacy.Text {
			return cat(x("<select name=\"toclassid"), s.R, x("\" value=\""), s.ToClassID, x("\">"))
		})
	} else {
		write(func() legacy.Text {
			path := x("admin_WAPchange.aspx")
			if s.LinkPaths.AdminChange != "" {
				path = s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminChangePagePath())
			}
			return cat(x("<form name=\"go\" action=\""), path, x("\" method=\"post\">"))
		})
		literal("<select name=\"toclassid\">")
		write(func() legacy.Text {
			return cat(x("<option value=\""), s.ToClassID, x("\">"), s.ToClassID, x("</option>"))
		})
	}
	options()
	literal("</select><br/>")
	if wml {
		write(func() legacy.Text {
			return cat(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminChangePagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
		})
	}
	field(wml, "action", func() legacy.Text { return x("gomod") })
	field(wml, "id", func() legacy.Text { return s.ID })
	field(wml, "classid", func() legacy.Text { return s.ClassID })
	field(wml, "siteid", func() legacy.Text { return s.SiteID })
	field(wml, "page", func() legacy.Text { return s.Page })
	if wml {
		field(true, "toclassid", func() legacy.Text { return cat(x("$(toclassid"), s.R, x(")")) })
	}
	field(wml, "sid", func() legacy.Text { return s.SID })
	if wml {
		write(func() legacy.Text { return cat(x("</go>"), lang(confirm), x("</anchor><br/><br/>")) })
	} else {
		write(func() legacy.Text {
			return cat(x("<input type=\"submit\" name=\"bt\" value=\""), lang(confirm), x("\"/>"))
		})
		literal("</form></div>")
		literal("<div class=\"mylink\">")
	}
	list("<br/><a href=\"", "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "</a>", false)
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
