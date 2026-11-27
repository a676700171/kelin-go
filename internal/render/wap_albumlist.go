package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WEB binds ShowWEB_list; DateText formats the original MM-dd HH:mm value.
type WAPAlbumListRenderSteps struct {
	WAPBookLockRenderSteps
	URLEncode         func(legacy.Text) (legacy.Text, error)
	GetVS             func(*auth.WAPWMLContext) (legacy.Text, error)
	DateText          func(legacy.CLRDateTimeValue) (legacy.Text, error)
	ReferenceTemplate bool
}

func RenderWAPAlbumList(s *auth.WAPAlbumListState, p WAPAlbumListRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAlbumListPending)
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	num := func(v int64) legacy.Text { return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v)) }
	encode := func(v legacy.Text) legacy.Text {
		r.need(p.URLEncode != nil)
		return personalRenderMust(p.URLEncode(v))
	}
	sid := func() legacy.Text {
		if p.ReferenceTemplate {
			return t("")
		}
		return cat(t("&amp;sid="), s.SID)
	}
	photo := func(i int) *auth.WAPMyAlbumPhoto {
		if s.List == nil {
			personalRenderNull()
		}
		if i < 0 || i >= len(s.List) {
			panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
		}
		if s.List[i] == nil {
			personalRenderNull()
		}
		return s.List[i]
	}
	date := func(i int) legacy.Text {
		value := photo(i).Date
		r.need(p.DateText != nil)
		return personalRenderMust(p.DateText(value))
	}
	owner := func() bool { return bookReplyRenderEqual(s.ToUserID, s.UserID) }
	body := legacy.Text{}
	put := func(values ...legacy.Text) { body = append(body, cat(values...)...) }
	vs := func() {
		r.need(p.GetVS != nil)
		put(personalRenderMust(p.GetVS(s.WML)))
	}
	title := t("")
	if eq(s.SmallTypeID, "0") {
		title = r.lang(t("\u9ed8\u8ba4\u5206\u7c7b\u6240\u6709||"))
	} else if s.Book != nil {
		title = s.Book.Name
	}
	r.write(func() legacy.Text {
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
	})
	wml := eq(s.Ver, "1")
	upload := func() {
		if !owner() {
			return
		}
		if !wml && p.ReferenceTemplate {
			put(t("<div class=\"bt1\">"))
		}
		put(t("<a href=\""), s.HTTPStart, t("album/admin_WAPadd.aspx?siteid="), s.SiteID,
			t("&amp;classid=0&amp;smalltypeid="), s.SmallTypeID, sid(), t("\">\u4e0a\u4f20\u672c\u5206\u7c7b\u76f8\u7247</a>"))
		if !wml && p.ReferenceTemplate {
			put(t("</div>"))
		}
		put(t("<br/>"))
	}
	search := func() {
		if !wml {
			put(t("<form name=\"f\" action=\""), s.HTTPStart, t("album/albumlist.aspx\" method=\"post\">"))
		}
		put(t("\u5173\u952e\u5b57:<input type=\"text\" name=\"key\" value=\""), s.Key, t("\" size=\"5\"/>"))
		if wml {
			put(t("<anchor><go href=\""), s.HTTPStart, t("album/albumlist.aspx\" method=\"get\" accept-charset=\"utf-8\">"))
		}
		field := func(name string, value legacy.Text) {
			prefix := "<input type=\"hidden\""
			if wml {
				prefix = "<postfield"
			}
			put(t(prefix+" name=\""+name+"\" value=\""), value, t("\" />"))
		}
		field("action", t("class"))
		field("siteid", s.SiteID)
		field("classid", s.ClassID)
		field("touserid", s.ToUserID)
		if wml {
			field("key", t("$(key)"))
		}
		field("backurl", s.BackURL)
		field("smalltypeid", s.SmallTypeID)
		field("sid", s.SID)
		label := r.lang(t("\u641c\u7d22|\u641c\u7d22|Search"))
		if wml {
			put(t("</go>"), label, t("</anchor><br/>---------<br/>"))
		} else {
			put(t("<input type=\"submit\" name=\"f\" value=\""), label, t("\"/></form></div>"))
		}
	}
	manage := func(i int) {
		open, move, modify, remove, close := "[<a href=\"", "\u8f6c", "\u4fee", "\u5220", "]<br/>"
		if !wml && p.ReferenceTemplate {
			open, move, modify, remove, close = "<a class=\"urlbtn\" href=\"", "\u8f6c\u79fb", "\u4fee\u6539", "\u5220\u9664", " "
		}
		prefix := cat(t(open), s.HTTPStart, t("album/albumlist_change.aspx?action=del&amp;siteid="), s.SiteID,
			t("&amp;classid=0&amp;smalltypeid="), num(photo(i).SmallType), t("&amp;id="), num(photo(i).ID),
			t("&amp;toclassid="), num(photo(i).ClassID), t("&amp;page="), num(s.CurrentPage), t("&amp;backurl="))
		encoded := encode(s.BackURL)
		nextOpen := "<a href=\""
		if !wml && p.ReferenceTemplate {
			nextOpen = "<a class=\"urlbtn\" href=\""
		}
		links := cat(prefix, encoded, sid(), t("\">"+move+"</a>."+nextOpen), s.HTTPStart,
			t("album/albumlist_mod.aspx?action=del&amp;siteid="), s.SiteID,
			t("&amp;classid=0&amp;smalltypeid="), s.SmallTypeID, t("&amp;id="), num(photo(i).ID),
			t("&amp;backurl=&amp;page="), num(s.CurrentPage), sid(), t("\">"+modify+"</a>."+nextOpen), s.HTTPStart,
			t("album/albumlist_del.aspx?action=del&amp;siteid="), s.SiteID,
			t("&amp;classid=0&amp;smalltypeid="), s.SmallTypeID, t("&amp;id="), num(photo(i).ID), t("&amp;backurl="))
		encoded = encode(s.BackURL)
		put(links, encoded, t("&amp;page="), num(s.CurrentPage), sid(), t("\">"+remove+"</a>"+close))
	}
	if wml {
		put(t("<p align=\"left\">"))
	} else if p.ReferenceTemplate {
		put(t("<div class=\"subtitle\">"), title, t("</div><div class=\"content\">"))
	} else {
		put(t("<div class=\"title\">"), title, t("</div><div class=\"subtitle\">"))
	}
	upload()
	search()
	put(s.LinkTOP)
	for i := 0; s.List != nil && i < len(s.List); i++ {
		if !wml {
			if i%2 == 0 {
				put(t("<div class=\"line1\">"))
			} else {
				put(t("<div class=\"line2\">"))
			}
		}
		s.Index += s.KK
		put(num(s.Index), t("."))
		if photo(i).IsHidden == 1 {
			put(t("[\u9690]"))
		}
		put(t("<a href=\""), s.HTTPStart, t("album/book_view.aspx?siteid="), s.SiteID,
			t("&amp;classid="), num(photo(i).ClassID), t("&amp;id="), num(photo(i).ID), sid(),
			t("\">"), photo(i).Title, t("("), num(photo(i).Clicks), t("\u9605/"), num(photo(i).Replies), t("\u8bc4)</a><br/>"))
		if owner() {
			manage(i)
			if !wml && p.ReferenceTemplate {
				put(t("<span class=\"right\">\u4e0a\u4f20\u4e8e"), date(i), t("</span>"))
			}
		}
		if !wml && p.ReferenceTemplate {
			file := photo(i).File
			if file == nil {
				personalRenderNull()
			}
			// Split retains empty entries; Trim only decides whether to display one.
			// The untrimmed UTF-16 entry is used in both the copy URL and image URL.
			start := 0
			for end := 0; end <= len(file); end++ {
				if end != len(file) && file[end] != '|' {
					continue
				}
				part := file[start:end]
				if len(part.Trim()) != 0 {
					put(t("<input type='text' value='/album/"), part,
						t("' style='width:180px'>&nbsp;&nbsp;<a href=\"javascript:copyContent('/album/"), part,
						t("');\" >\u70b9\u51fb\u590d\u5236</a><br/><p align=\"left\"><img width=\"300px\" height=\"300px\" src=\""),
						s.HTTPStart, t("album/"), part, t("\" alt=\"load...\"/></p>"))
				}
				start = end + 1
			}
			put(t(" </div>"))
		} else {
			put(t("<img src=\""), s.HTTPStart, t("album/"), photo(i).Image, t("\" alt=\"load...\"/><br/>"))
			ending := "</div>"
			if wml {
				ending = "<br/>"
			}
			put(t("\u4e0a\u4f20\u4e8e"), date(i), t(ending))
		}
	}
	if s.List == nil {
		if wml {
			put(t("\u6ca1\u6709\u8bb0\u5f55<br/>"))
		} else {
			put(t("<div class=\"tip\">\u6ca1\u6709\u8bb0\u5f55</div>"))
		}
	}
	put(s.LinkURL)
	back := func() {
		prefix := cat(t("<a href=\""), s.HTTPStart, t("album/myalbum.aspx?siteid="), s.SiteID,
			t("&amp;classid=0&amp;touserid="), s.ToUserID, t("&amp;backurl="))
		encoded := encode(s.BackURL)
		put(prefix, encoded, sid(), t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	}
	home := func() {
		put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID,
			t("&amp;classid=0"), sid(), t("\">\u8fd4\u56de\u9996\u9875</a>"))
	}
	if wml {
		back()
		home()
		vs()
		put(t("</p>"))
	} else {
		if p.ReferenceTemplate {
			put(t("<input id=\"copy_content\" type=\"text\" value=\"\"  style=\"position: absolute;top: 0;left: 0;opacity: 0;z-index: -10;\"/>" +
				"<script type=\"text/javascript\">function copyContent(ElementObj){var clickContent = ElementObj;  " +
				"var inputElement =  document.getElementById(\"copy_content\");inputElement.value = clickContent;" +
				"inputElement.select();document.execCommand(\"Copy\");alert('\u5df2\u590d\u5236'); }</script>"))
		}
		r.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if p.ReferenceTemplate {
			put(t("<div class=\"btBox\"><div class=\"bt2\">"))
		} else {
			put(t("<div class=\"mylink\">"))
		}
		back()
		if p.ReferenceTemplate || eq(web, "") {
			home()
			if !p.ReferenceTemplate {
				vs()
			}
		}
		if p.ReferenceTemplate {
			put(t("</div></div>"))
		} else {
			put(t("</div>"))
		}
		if !eq(web, "") {
			r.clear()
			// AlbumList replaces [view] before ToWML, unlike MyAlbum.
			r.write(func() legacy.Text { return r.convert(personalRenderReplace(web, "[view]", body)) })
			return true, r.end()
		}
	}
	r.write(func() legacy.Text { return slices.Clone(body) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n\r\n\r\n")
	return false, nil
}
