package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceFriendListRenderSteps struct {
	WAPBookLockRenderSteps
	HTMLText                func(legacy.Text) (legacy.Text, error)
	GetAddFriendActionToken func() (legacy.Text, error)
	GetNickNameFromID       func(legacy.Text, legacy.Text) (legacy.Text, error)
	DateTimeText            func(legacy.CLRDateTimeValue) (legacy.Text, error)
	URLEncode               func(legacy.Text) (legacy.Text, error)
	GetVS                   func(*auth.WAPWMLContext) (legacy.Text, error)
}

// Append boundaries and callback order follow the second-package ASPX body.
// Only WEB is converted; ordinary StringBuilder output is written unchanged.
func RenderWAPReferenceFriendList(s *auth.WAPReferenceFriendListState, p WAPReferenceFriendListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPReferenceFriendListPending)
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := personalRenderEqual
	num := func(value int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(value)) }
	one := func(fn func(legacy.Text) (legacy.Text, error), value legacy.Text) legacy.Text {
		r.need(fn != nil)
		return personalRenderMust(fn(value))
	}
	html := func(value legacy.Text) legacy.Text { return one(p.HTMLText, value) }
	encode := func(value legacy.Text) legacy.Text { return one(p.URLEncode, value) }
	put := func(values ...legacy.Text) { s.StrHTML = append(s.StrHTML, cat(values...)...) }
	item := func(index int) *auth.WAPReferenceFriendListItem {
		if s.List == nil {
			personalRenderNull()
		}
		if index < 0 || index >= len(s.List) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		row := s.List[index]
		if row == nil {
			personalRenderNull()
		}
		return row
	}
	r.literal("\r\n")
	msgbox := ""
	switch {
	case eq(s.FriendType, "0"):
		msgbox = "\u6211\u7684\u597d\u53cb|\u6211\u7684\u597d\u53cb|my friend"
	case eq(s.FriendType, "1"):
		msgbox = "\u6211\u7684\u9ed1\u540d\u5355|\u6211\u7684\u9ed1\u540d\u5355|black"
	case eq(s.FriendType, "2"):
		msgbox = "\u6211\u7684\u8ffd\u6c42|\u6211\u7684\u8ffd\u6c42|my love"
	case eq(s.FriendType, "4"):
		msgbox = "\u8ffd\u6c42\u6211\u7684\u4eba|\u8ffd\u6c42\u6211\u7684\u4eba|who love me"
	case eq(s.FriendType, "5"):
		msgbox = "\u6211\u63a8\u8350\u7684\u4eba|\u6211\u63a8\u8350\u7684\u4eba|\u6211\u63a8\u8350\u7684\u4eba"
	}
	s.StrHTML = legacy.Text{}
	r.top(msgbox)
	wml := eq(s.Ver, "1")
	if wml {
		put(t("<p align=\"left\">"))
	} else {
		put(t("<div class=\"subtitle\">"), r.lang(t(msgbox)), t("</div>"))
	}
	tip := func(value legacy.Text) {
		if wml {
			put(t("<b>"), value, t("</b><br/>"))
		} else {
			put(t("<div class=\"tip\"><b>"), value, t("</b></div>"))
		}
	}
	switch {
	case eq(s.INFO, "OK"):
		tip(r.lang(t("\u64cd\u4f5c\u6210\u529f\uff01||")))
	case eq(s.INFO, "MY"):
		tip(r.lang(t("\u4e0d\u80fd\u52a0\u81ea\u5df1\uff01||")))
	case eq(s.INFO, "NOTUSER"):
		tip(r.lang(t("\u5bf9\u65b9\u4e0d\u5b58\uff01||")))
	case eq(s.INFO, "HASEXIST"):
		tip(r.lang(t("\u5df2\u7ecf\u5b58\u5728\u4e86\uff01||")))
	case eq(s.INFO, "MAX"):
		tip(cat(t("\u62b1\u6b49\uff0c\u4e00\u5929\u53ea\u80fd\u52a0"), s.AddFriendCount, t("\u4e2a\u597d\u53cb\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01")))
	case eq(s.INFO, "LOCK"):
		tip(r.lang(t("\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01||")))
	case eq(s.INFO, "INVALID"):
		tip(t("Invalid action request."))
	case eq(s.INFO, "CONFIRM"):
		if wml {
			put(t("<b>\u786e\u8ba4\u6dfb\u52a0\u6b64\u4f1a\u5458\uff1f</b><br/>"))
			put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/friendlist.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		} else {
			put(t("<div class=\"tip\"><b>\u786e\u8ba4\u6dfb\u52a0\u6b64\u4f1a\u5458\uff1f</b><form action=\""), s.HTTPStart, t("bbs/friendlist.aspx\" method=\"post\">"))
		}
		field := func(name string, value legacy.Text) {
			if wml {
				put(t("<postfield name=\""+name+"\" value=\""), value, t("\" />"))
			} else {
				put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\"/>"))
			}
		}
		field("action", t("addfriend"))
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		field("touserid", s.ToUserID)
		field("friendtype", s.FriendType)
		field("backurl", html(s.BackURL))
		field("sid", s.SID)
		r.need(p.GetAddFriendActionToken != nil)
		field("actiontoken", personalRenderMust(p.GetAddFriendActionToken()))
		if wml {
			put(t("</go>\u786e\u5b9a\u6dfb\u52a0</anchor><br/>"))
		} else {
			put(t("<input type=\"submit\" class=\"btn\" value=\"\u786e\u5b9a\u6dfb\u52a0\"/></form></div>"))
		}
	}
	if wml {
		put(t("<a href=\""), s.HTTPStart, s.BackURL, t("\">[\u8fd4\u56de\u6e90\u6765\u9875]</a><br/>"))
		put(t("\u8f93\u5165\u4f1a\u5458ID:<input type=\"text\" name=\"key\" value=\""), html(s.Key), t("\" size=\"8\"/>"))
		put(t("<anchor><go href=\""), s.HTTPStart, t("bbs/friendlist.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
	} else {
		put(t("<div class=\"content\">"))
		put(t("<form name=\"f\" action=\""), s.HTTPStart, t("bbs/friendlist.aspx\" method=\"post\">"))
		put(t("\u8f93\u5165\u4f1a\u5458ID:<input type=\"text\" name=\"key\" value=\""), html(s.Key), t("\" size=\"8\"/>"))
	}
	searchField := func(name string, value legacy.Text) {
		if wml {
			put(t("<postfield name=\""+name+"\" value=\""), value, t("\" />"))
		} else {
			put(t("<input type=\"hidden\" name=\""+name+"\" value=\""), value, t("\" />"))
		}
	}
	searchField("action", t("class"))
	searchField("siteid", s.SiteID)
	searchField("classid", s.ClassID)
	if wml {
		searchField("key", t("$(key)"))
	}
	searchField("backurl", html(s.BackURL))
	searchField("friendtype", s.FriendType)
	searchField("sid", s.SID)
	if wml {
		put(t("</go>"), r.lang(t("\u641c\u7d22|\u641c\u7d22|Search")), t("</anchor><br/>"))
	} else {
		put(t("<input type=\"submit\" name=\"g\" value=\""), r.lang(t("\u641c\u7d22|\u641c\u7d22|Search")), t("\"/>"))
	}
	if eq(s.FriendType, "1") {
		if wml {
			put(t("<b>\u4ee5\u4e0b\u7528\u6237\u5c06\u4e0d\u80fd\u7ed9\u4f60\u53d1\u7ad9\u5185\u4fe1\u606f\uff01</b><br/>"))
		} else {
			put(t("<br/><b>\u4ee5\u4e0b\u7528\u6237\u5c06\u4e0d\u80fd\u7ed9\u4f60\u53d1\u7ad9\u5185\u4fe1\u606f\uff01</b><br/>"))
		}
	}
	if wml {
		put(t("---------<br/>"))
	} else {
		put(t("</form></div>"))
	}
	put(s.LinkTOP)
	profile := func(i int, incoming bool) {
		id := item(i).FriendUserID
		if incoming {
			id = item(i).UserID
		}
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;touserid="), num(id), t("&amp;backurl="))
		back := cat(t("bbs/friendlist.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;friendtype="), s.FriendType, t("&amp;key="), s.Key)
		prefix = cat(prefix, encode(back), t("\">"))
		var nickname legacy.Text
		if incoming {
			site, user := s.SiteID, num(item(i).UserID)
			r.need(p.GetNickNameFromID != nil)
			nickname = personalRenderMust(p.GetNickNameFromID(site, user))
		} else {
			nickname = item(i).FriendNickname
		}
		put(prefix, html(nickname), t("</a>"))
	}
	message := func(i int, incoming bool) {
		id := item(i).FriendUserID
		if incoming {
			id = item(i).UserID
		}
		prefix := cat(t("[<a href=\""), s.HTTPStart, t("bbs/messagelist_add.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;types=0&amp;touserid="), num(id), t("&amp;backurl="))
		back := cat(t("bbs/friendlist.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&friendtype="), s.FriendType)
		put(prefix, encode(back), t("\">\u53d1\u4fe1</a>]"))
	}
	operation := func(action, label string, id *int64) {
		prefix := cat(t("[<a href=\""), s.HTTPStart, t("bbs/friendlist_"+action+".aspx?action="))
		if action == "del" {
			prefix = cat(prefix, t("del"))
		}
		prefix = cat(prefix, t("&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID)
		if id != nil {
			prefix = cat(prefix, t("&amp;id="), num(*id))
		}
		prefix = cat(prefix, t("&amp;friendtype="), s.FriendType, t("&amp;backurl="))
		back := encode(s.BackURL)
		put(prefix, back, t("&amp;page="), num(s.CurrentPage), t("\">"+label+"</a>]"))
	}
	for i := 0; s.List != nil && i < len(s.List); i++ {
		s.Index += s.KK
		if !wml {
			if i%2 == 0 {
				put(t("<div class=\"line1\">"))
			} else {
				put(t("<div class=\"line2\">"))
			}
		}
		put(num(s.Index), t("."))
		incoming := eq(s.FriendType, "4")
		profile(i, incoming)
		message(i, incoming)
		if !incoming {
			id := item(i).ID
			operation("del", "\u5220\u9664", &id)
			id = item(i).ID
			operation("mod", "\u5907\u6ce8", &id)
			if !eq(item(i).FriendUsername, "") {
				put(t("<br/>\u5907\u6ce8:"), html(item(i).FriendUsername))
			}
		}
		date := item(i).AddTime
		r.need(p.DateTimeText != nil)
		value := personalRenderMust(p.DateTimeText(date))
		if wml {
			put(t("<br/>("), value, t(")<br/>"))
		} else {
			put(t("<br/>("), value, t(")</div>"))
		}
	}
	if s.List == nil {
		if wml {
			put(t("\u6ca1\u6709"), r.lang(t(msgbox)), t("<br/>"))
		} else {
			put(t("<div class=\"tip\">\u6ca1\u6709"), r.lang(t(msgbox)), t("</div>"))
		}
	}
	put(s.LinkURL)
	if !wml {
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
		put(t("<div class=\"btBox\"><div class=\"bt1\">"))
		put(t("<a href=\""), s.HTTPStart, s.BackURL, t("\">\u8fd4\u56de\u6e90\u6765\u9875</a> "))
	} else {
		put(t("<a href=\""), s.HTTPStart, s.BackURL, t("\">\u8fd4\u56de\u6e90\u6765\u9875</a><br/>"))
	}
	if wml || !eq(s.FriendType, "4") {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("bbs/friendlist_del.aspx?action=delall&amp;siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;friendtype="), s.FriendType, t("&amp;backurl="))
		back := encode(s.BackURL)
		prefix = cat(prefix, back, t("&amp;page="), num(s.CurrentPage), t("\">\u6e05\u7a7a"))
		ending := "</a> "
		if wml {
			ending = "</a><br/>"
		}
		put(prefix, r.lang(t(msgbox)), t(ending))
	}
	put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"))
	if wml {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
		put(t("</p>"))
	} else {
		put(t("</div></div>"))
	}
	r.write(func() legacy.Text { return slices.Clone(s.StrHTML) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
