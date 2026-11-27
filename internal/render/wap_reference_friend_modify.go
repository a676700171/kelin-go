package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceFriendModifyRenderSteps struct {
	WAPBookLockRenderSteps
	HTMLText             func(legacy.Text) (legacy.Text, error)
	URLEncode            func(legacy.Text) (legacy.Text, error)
	GetVS                func(*auth.WAPWMLContext) (legacy.Text, error)
	GetModifyActionToken func() (legacy.Text, error)
}

// Preserve the ASPX's branch-specific field order and dynamic WML input name.
func RenderWAPReferenceFriendModify(s *auth.WAPReferenceFriendModifyState, p WAPReferenceFriendModifyRenderSteps) (ended bool, err error) {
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
	remark := func() legacy.Text {
		if s.Book == nil {
			personalRenderNull()
		}
		return s.Book.FriendUsername
	}
	s.StrHTML = legacy.Text{}
	r.top("\u4fee\u6539\u5907\u6ce8|\u4fee\u6539\u5907\u6ce8|modify remark")
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p>"))
	} else {
		put(t("<div class=\"subtitle\">"), r.lang(t("\u4fee\u6539\u5907\u6ce8|\u4fee\u6539\u5907\u6ce8|modify remark")), t("</div>"))
	}
	put(s.ERROR)
	if !wml {
		put(t("<div class=\"content\">"))
	}
	if eq(s.INFO, "") {
		field := func(name string, value legacy.Text) {
			if wml {
				put(t("<postfield name=\""+name+"\" value=\""), value, t("\"/>"))
			} else {
				put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\"/>"))
			}
		}
		if wml {
			prefix := cat(t("\u5907\u6ce8:<input type=\"text\" name=\"remark"), s.R, t("\" value=\""))
			value := remark()
			put(prefix, one(p.HTMLText, value), t("\"/><br/>"))
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/friendlist_Mod.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
			field("action", t("gomod"))
			field("siteid", s.SiteID)
			field("classid", s.ClassID)
			field("id", s.ID)
			field("friendtype", s.FriendType)
			field("remark", cat(t("$(remark"), s.R, t(")")))
			field("page", s.Page)
			field("backurl", one(p.HTMLText, s.BackURL))
			field("sid", s.SID)
			r.need(p.GetModifyActionToken != nil)
			field("actiontoken", personalRenderMust(p.GetModifyActionToken()))
			put(t("</go>\u4fdd\u5b58</anchor><br/>"))
		} else {
			put(t("<form name=\"gt\" action=\""), s.HTTPStart, t("bbs/friendlist_Mod.aspx\" method=\"post\">"))
			put(t("\u5907\u6ce8\uff1a<br/><input type=\"text\" class=\"txt\" name=\"remark\" value=\""), one(p.HTMLText, remark()), t("\"/><br/>"))
			field("action", t("gomod"))
			field("classid", s.ClassID)
			field("siteid", s.SiteID)
			field("id", s.ID)
			field("page", s.Page)
			field("backurl", one(p.HTMLText, s.BackURL))
			field("friendtype", s.FriendType)
			field("sid", s.SID)
			r.need(p.GetModifyActionToken != nil)
			field("actiontoken", personalRenderMust(p.GetModifyActionToken()))
			put(t("<input type=\"submit\" class=\"btn\" name=\"bt\" value=\" \u4fdd \u5b58 \"/>"))
			put(t("</form>"))
		}
	} else if eq(s.INFO, "OK") {
		put(t("<b>"), r.lang(t("\u4fee\u6539\u5907\u6ce8\u6210\u529f\uff01|\u4fee\u6539\u5099\u8a3b\u6210\u529f\uff01|Saved successfully!")), t("</b><br/>"))
	}
	if !wml {
		put(t("</div>"))
		put(t("<div class=\"btBox\"><div class=\"bt1\">"))
	}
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
