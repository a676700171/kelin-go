package render

import (
	"html"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The built-in option uses the existing desktop CSS=0 setter semantics.
// Do not infer "default" from a custom stylesheet's display name.
func RenderWAPStyleList01(s *auth.WAPStyleList01State, p WAPMobileAdminRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPStyleList01Pending)
	h := wapProfileRenderHelpers{r: r, p: p}
	title := "CSS\u6837\u5f0f\u7ba1\u7406|CSS\u6a23\u5f0f\u7ba1\u7406|admin CSS"
	r.write(func() legacy.Text { return h.top(r.lang(legacy.TextFromString(title))) })
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		r.literal("<p align=\"left\">")
	} else {
		r.literal("<div class=\"title\">")
		r.write(func() legacy.Text { return r.lang(legacy.TextFromString(title)) })
		r.literal("</div>")
	}
	if personalRenderEqual(s.Info, "SETOK") {
		r.literal("<b>\u8bbe\u4e3a\u9ed8\u8ba4\u6210\u529f\uff01</b><br/>")
	}
	escape := func(v legacy.Text) string { return html.EscapeString(v.String()) }
	selected, count := int64(0), 0
	for _, style := range s.Styles {
		if style == nil {
			personalRenderNull()
		}
		if style.StyleType == 1 {
			selected, count = style.ID, count+1
		}
	}
	if count > 1 {
		selected = -1
		r.literal("<div class=\"tip\">\u5f53\u524d\u6709\u591a\u4e2a\u9ed8\u8ba4\u6837\u5f0f\uff0c\u8bf7\u91cd\u65b0\u9009\u62e9\u5e76\u4fdd\u5b58\u3002</div>")
	}
	action := escape(s.HTTPStart) + "wapstyle/style_list01.aspx?siteid=" + escape(s.SiteID) + "&amp;classid=" + escape(s.ClassID) + "&amp;sid=" + escape(s.SID)
	if !wml {
		r.literal("<form method=\"post\" action=\"" + action + "\"><input type=\"hidden\" name=\"action\" value=\"setdefault\"/>")
	}
	option := func(id int64, name string, row int) {
		value := strconv.FormatInt(id, 10)
		if wml {
			r.literal("<a href=\"" + action + "&amp;action=setdefault&amp;id=" + value + "\">" + name + "</a>")
			if selected == id {
				r.literal(" [\u5f53\u524d]")
			}
			r.literal("<br/>")
			return
		}
		checked := ""
		if selected == id {
			checked = " checked=\"checked\""
		}
		r.literal("<div class=\"line" + strconv.Itoa(row%2+1) + "\"><label><input type=\"radio\" name=\"id\" value=\"" + value + "\"" + checked + "/> " + name + "</label></div>")
	}
	option(0, "\u9ed8\u8ba4", 0)
	for i, style := range s.Styles {
		if style.ID <= 0 {
			continue
		}
		option(style.ID, escape(style.StyleName), i+1)
	}
	if !wml {
		r.literal("<div class=\"content\"><input type=\"submit\" value=\"\u4fdd\u5b58\"/></div></form>")
	}
	r.literal("<a href=\"" + escape(s.HTTPStart) + "admin/basesitemodifywml.aspx?siteid=" + escape(s.SiteID) + "&amp;sid=" + escape(s.SID) + "\">\u8fd4\u56de\u4e0a\u7ea7\u7ba1\u7406</a>")
	r.write(func() legacy.Text { return h.vs() })
	if wml {
		r.literal("</p>")
	}
	r.write(func() legacy.Text { return s.Error })
	r.write(func() legacy.Text { return h.down() })
	return false, nil
}
