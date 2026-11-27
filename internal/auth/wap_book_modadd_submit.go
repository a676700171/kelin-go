package auth

import "kelin-go/internal/legacy"

func (r wapBookModAddRun) numeric(v legacy.Text) bool {
	fn := r.p.IsNumeric
	if fn == nil {
		fn = legacy.CLRIsNumericZhCN
	}
	return wapBookActionMust(fn(v))
}
func (r wapBookModAddRun) index(v, q legacy.Text) int {
	r.text(v)
	r.need(r.p.IndexOf != nil, "culture String.IndexOf")
	return wapBookActionMust(r.p.IndexOf(v, q))
}
func (r wapBookModAddRun) lower(v legacy.Text) legacy.Text {
	r.text(v)
	fn := r.p.Lower
	if fn == nil {
		fn = legacy.CLRLowerZhCN
	}
	return wapBookActionMust(fn(v))
}
func (r wapBookModAddRun) userText(name string) legacy.Text {
	m := r.s.User
	r.reference(m)
	fn := r.p.UserText
	if fn == nil {
		fn = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(fn(m, name))
}
func (r wapBookModAddRun) userNumber(name string) int64 {
	m := r.s.User
	r.reference(m)
	fn := r.p.UserNumber
	if fn == nil {
		fn = WAPUserModelAccessors().UserNumber
	}
	return wapBookActionMust(fn(m, name))
}
func wapBookModAddNormalizeTitle(v legacy.Text) legacy.Text {
	return v.Replace("/", "\uff0f").Replace("[", "\uff3b").Replace("]", "\uff3d")
}

func (r wapBookModAddRun) submit(bll any) {
	s, p, t, cat := r.s, r.p, legacy.TextFromString, concatWAPGateText
	s.BookContent = r.request("book_content")
	m := s.Book
	r.set(m, "book_title", r.request("book_title"))
	if len(r.text(r.bookText("book_title"))) > 200 {
		m = s.Book
		r.set(m, "book_title", wapBookActionMust(wapBookViewContentSubstring(r.bookText("book_title"), 0, 200)))
	}
	i := r.index(r.bookText("book_title"), t("[/img]"))
	if i <= 0 {
		m = s.Book
		r.set(m, "book_title", wapBookModAddNormalizeTitle(r.text(r.bookText("book_title"))))
	} else {
		prefix := wapBookActionMust(wapBookViewContentSubstring(r.bookText("book_title"), 0, int32(i+6)))
		if r.index(prefix, t("[img]face")) != 0 {
			m = s.Book
			r.set(m, "book_title", wapBookModAddNormalizeTitle(r.text(r.bookText("book_title"))))
		} else {
			title := r.bookText("book_title")
			length := len(r.text(r.bookText("book_title")))
			suffix := wapBookActionMust(wapBookViewContentSubstring(title, int32(i+6), int32(length-i-6)))
			m = s.Book
			r.set(m, "book_title", cat(prefix, wapBookModAddNormalizeTitle(suffix)))
		}
	}
	s.TitleMax = r.array(r.class("smallimg"), 24)
	s.ContentMax = r.array(r.class("smallimg"), 25)
	if !r.numeric(s.TitleMax) || textEqual(s.TitleMax, "0") {
		s.TitleMax = t("2")
	}
	if !r.numeric(s.ContentMax) || textEqual(s.ContentMax, "0") {
		s.ContentMax = t("2")
	}
	levels := r.array(r.class("smallimg"), 21)
	if len(r.text(levels).Trim()) != 0 {
		levels = cat(t("_"), levels, t("_"))
		special := false
		for _, tag := range []string{"[/reply]", "[/buy]", "[/coin]", "[/grade]"} {
			if r.index(s.BookContent, t(tag)) > 0 {
				special = true
				break
			}
		}
		if special {
			admin := r.class("adminusername")
			r.need(p.IsCheckManager != nil, "IsCheckManagerLvl")
			allowed := wapBookActionMust(p.IsCheckManager(t("|00|01|03|04|"), admin))
			if !allowed && r.index(levels, cat(t("_"), wapBookActionNumber(r.userNumber("SessionTimeout")), t("_"))) < 0 {
				r.tip(t("\u60a8\u5f53\u524d\u7684\u8eab\u4efd\u4e0d\u5141\u8bb8\u53d1\u7279\u6b8a\u8d34\u3002"), cat(t("bbs/book_view_modadd.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID))
			}
		}
	}
	// Original checks new content first and only then the normalized title.
	if int64(len(r.text(s.BookContent).Trim())) < wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ContentMax)) || int64(len(r.text(r.bookText("book_title")).Trim())) < wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.TitleMax)) {
		s.INFO = t("NULL")
		return
	}
	m = s.Book
	r.set(m, "book_content", cat(r.bookText("book_content"), t("[br]"), s.BookContent))
	user := s.UserID
	level := r.userText("managerlvl")
	admin := r.class("adminusername")
	r.need(p.IsUserManager != nil, "IsUserManager")
	manager := wapBookActionMust(p.IsUserManager(user, level, admin))
	if !manager {
		// Both separate full-content ToLower calls are part of the old rule.
		m = s.Book
		r.set(m, "book_content", r.lower(r.bookText("book_content")).Replace("[sid]", "[sid2]"))
		m = s.Book
		r.set(m, "book_content", r.lower(r.bookText("book_content")).Replace("[sid1]", "[sid2]"))
	}
	nickname := r.userText("nickname")
	userid := wapBookActionNumber(r.userNumber("userid"))
	r.need(p.Now != nil, "DateTime.Now")
	now := wapBookActionMust(p.Now())
	r.need(p.FormatShort != nil, "DateTime MM-dd HH:mm")
	date := wapBookActionMust(p.FormatShort(now))
	reason := cat(t("{"), nickname, t("(ID"), userid, t(")\u6587\u5b57\u7eed\u8d34"), date, t("}<br/>"))
	m = s.Book
	r.set(m, "whylock", cat(reason, r.bookText("whylock")))
	m = s.Book
	r.reference(bll)
	r.need(p.Update != nil, "saved wap_bbs_BLL.Update")
	wapBookActionMust(true, p.Update(bll, m))
	s.INFO = t("OK")
}
