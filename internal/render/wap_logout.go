package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLogoutRenderSteps = WAPBookLockRenderSteps

func RenderWAPLogout(s *auth.WAPLogoutState, p WAPLogoutRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p, auth.ErrWAPLogoutPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	r.top("\u5b89\u5168\u9000\u51fa|\u5b89\u5168\u9000\u51fa|Security Exit")
	body := legacy.Text{}
	put := func(v ...legacy.Text) { body = append(body, cat(v...)...) }
	if eq(s.Ver, "1") {
		put(t("<p align=\"left\"><br/>"))
		put(t("<anchor>\u786e\u5b9a\u5b89\u5168\u9000\u51fa\uff1f"))
		put(t("<go href=\""), s.HTTPStart, t("waplogout.aspx\" method=\"post\">"))
		put(t("<postfield name=\"isGO\" value=\"OK\"/>"))
		put(t("<postfield name=\"siteid\" value=\""), s.SiteID, t("\"/> "))
		put(t("<postfield name=\"sid\" value=\""), s.SID, t("\"/> "))
		put(t("</go>"))
		put(t("</anchor>"))
		put(t("<br/><b>\u63d0\u793a:\u5b89\u5168\u9000\u51fa\u540e\u9700\u8981\u91cd\u65b0\u767b\u5f55\uff01</b><br/> "))
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0&amp;sid="), s.SID, t("\">\u8fd4\u56de\u9996\u9875</a>"))
		put(t("</p>"))
		r.write(func() legacy.Text { return slices.Clone(body) })
	} else {
		put(t("<div class=\"title\">\u5b89\u5168\u9000\u51fa</div>"))
		put(t("<div class=\"content\"><a href=\""), s.HTTPStart, t("waplogout.aspx?siteid="), s.SiteID, t("&amp;isGO=OK&amp;sid="), s.SID, t("\">\u786e\u5b9a\u8981\u5b89\u5168\u9000\u51fa\uff1f</a>"))
		put(t("<br/><b>\u63d0\u793a:\u5b89\u5168\u9000\u51fa\u540e\u9700\u8981\u91cd\u65b0\u767b\u5f55\uff01</b><br/> "))
		put(t("</div>"))
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text { return personalRenderReplace(r.convert(web), "[view]", body) })
			ended = true
			return true, r.end()
		}
		r.write(func() legacy.Text { return slices.Clone(body) })
	}
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
