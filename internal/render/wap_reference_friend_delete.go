package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceFriendDeleteRenderSteps struct {
	WAPBookLockRenderSteps
	HTMLText             func(legacy.Text) (legacy.Text, error)
	URLEncode            func(legacy.Text) (legacy.Text, error)
	GetVS                func(*auth.WAPWMLContext) (legacy.Text, error)
	GetDeleteActionToken func(legacy.Text) (legacy.Text, error)
}

// The original confirmation is a POST form; opening this renderer does not delete.
func RenderWAPReferenceFriendDelete(s *auth.WAPReferenceFriendDeleteState, p WAPReferenceFriendDeleteRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceFriendListPending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := personalRenderEqual
	put := func(values ...legacy.Text) { s.StrHTML = append(s.StrHTML, cat(values...)...) }
	one := func(fn func(legacy.Text) (legacy.Text, error), value legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(value))
	}
	s.StrHTML = legacy.Text{}
	confirmAction := t("")
	if eq(s.Action, "del") || eq(s.Action, "delall") {
		confirmAction = cat(t("go"), s.Action)
	}
	r.top("\u5220\u9664|\u5220\u9664|delete")
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"))
	} else {
		put(t("<div class=\"subtitle\">"), r.lang(t("\u5220\u9664|\u5220\u9664|delete")), t("</div>"))
	}
	put(s.ERROR)
	if eq(s.INFO, "") && !eq(confirmAction, "") {
		if wml {
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/friendlist_del.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		} else {
			put(t("<div class=\"btBox\"><div class=\"bt1\">"))
			put(t("<form action=\""), s.HTTPStart, t("bbs/friendlist_del.aspx\" method=\"post\">"))
		}
		field := func(name string, value legacy.Text) {
			if wml {
				put(t("<postfield name=\""+name+"\" value=\""), value, t("\" />"))
			} else {
				put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\"/>"))
			}
		}
		field("action", confirmAction)
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		field("id", s.ID)
		field("page", s.Page)
		field("friendtype", s.FriendType)
		field("backurl", one(p.HTMLText, s.BackURL))
		field("sid", s.SID)
		field("actiontoken", one(p.GetDeleteActionToken, confirmAction))
		label := r.lang(t("\u786e\u5b9a\u8981\u5220\u9664\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u55ce\uff1f\u662f\uff01|Are you sure? YES"))
		if wml {
			put(t("</go>"), label, t("</anchor><br/>"))
		} else {
			put(t("<input type=\"submit\" class=\"btn\" value=\""), label, t("\"/>"))
			put(t("</form></div></div>"))
		}
	} else if eq(s.INFO, "OK") {
		label := r.lang(t("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"))
		if wml {
			put(t("<b>"), label, t("</b><br/>"))
		} else {
			put(t("<div class=\"tip\"><b>"), label, t("</b><br/></div>"))
		}
	}
	if !wml {
		put(t("<div class=\"btBox\"><div class=\"bt1\">"))
	}
	// Capture the prefix before URL encoding; page is read after that callback.
	prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/friendlist.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;friendtype="), s.FriendType, t("&amp;backurl="))
	back := one(p.URLEncode, s.BackURL)
	put(prefix, back, t("&amp;page="), s.Page, t("\">\u8fd4\u56de\u5217\u8868</a>"))
	if wml {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
		put(t("</p>"))
	} else {
		put(t("</div></div>"))
		class := s.ClassID
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(class))
		if !eq(web, "") {
			r.clear()
			r.write(func() legacy.Text {
				converted := r.convert(web)
				return personalRenderReplace(converted, "[view]", slices.Clone(s.StrHTML))
			})
			return true, r.end()
		}
	}
	r.write(func() legacy.Text { return slices.Clone(s.StrHTML) })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
