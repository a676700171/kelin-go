package render

import (
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookListRankRenderSteps struct {
	WAPMobileAdminRenderSteps
	ReferenceTemplate bool
	Query             func() (legacy.Text, error)
	URLEncode         func(legacy.Text) (legacy.Text, error)
	ColorNickname     func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
}

// The current delivery profile is the original S member-ranking template.
func RenderWAPBookListRank(s *auth.WAPBookListRankState, p WAPBookListRankRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.Class == nil {
		personalRenderNull()
	}
	if !p.ReferenceTemplate {
		return false, auth.ErrWAPBookListRankPending
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPBookListRankPending)
	h := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps, encode: p.URLEncode}
	x := legacy.TextFromString
	site, ok := s.Site.(*auth.WAPUserModel)
	if !ok || site == nil {
		personalRenderNull()
	}
	titles := []string{"\u5e16\u5b50\u6392\u884c", "\u56de\u5e16\u6392\u884c", "\u91d1\u5e01\u6392\u884c", "\u7ecf\u9a8c\u6392\u884c", "\u4eba\u6c14\u6392\u884c", "\u63a8\u8350\u6392\u884c"}
	for i, title := range titles {
		if personalRenderEqual(s.SType, fmt.Sprint(i)) {
			s.Class.Name = x(title)
		}
	}
	r.write(func() legacy.Text { return h.top(s.Class.Name) })
	wml := personalRenderEqual(s.Ver, "1")
	web := x("")
	if !wml {
		web = h.web(s.ClassID)
	}
	body := legacy.Text{}
	add := func(v ...legacy.Text) { body = append(body, bookReplyRenderConcat(v...)...) }
	literal := func(v string) { add(x(v)) }
	if wml {
		add(x("<p align=\""), s.Class.Position, x("\">"))
	} else {
		literal("<div class=\"subtitle\">")
	}
	if !personalRenderEqual(auth.BasePageArrayPart(s.Class.SmallImg, '|', 39), "") {
		add(x("<a href=\""), s.HTTPStart, x("bbs/marksix/rank.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("\">\u9ad8\u624b\u6392\u884c\u699c</a>|"))
	}
	literal("\u4f1a\u5458\u6392\u884c\u699c")
	if wml {
		literal("<br/>\u6309")
	} else {
		literal("</div><div class=\"content\"><div class=\"linkbtn\">")
	}
	labels := []legacy.Text{x("\u5e16\u5b50"), x("\u56de\u5e16"), site.SiteMoneyName, x("\u7ecf\u9a8c"), x("\u4eba\u6c14"), x("\u63a8\u8350")}
	for i, label := range labels {
		if wml && i != 0 {
			literal(".")
		}
		if personalRenderEqual(s.SType, fmt.Sprint(i)) {
			add(label)
		} else {
			add(x("<a href=\""), s.HTTPStart, x("bbs/book_list_rank.aspx?classid="), s.ClassID, x("&amp;siteid="), s.SiteID, x(fmt.Sprintf("&amp;stype=%d\">", i)), label, x("</a>"))
		}
	}
	if wml {
		add(x("<br/>------------<br/>"), s.LinkTOP)
	} else {
		literal("</div></div><!--listS-->")
	}
	for i, row := range s.List {
		if row == nil || row.WAPUserModel == nil {
			personalRenderNull()
		}
		if !wml {
			literal(fmt.Sprintf("<div class=\"line%d\">", i%2+1))
		}
		s.Index += s.KK
		literal(fmt.Sprintf("TOP%d.", s.Index))
		r.need(p.Query != nil && p.ColorNickname != nil)
		query := personalRenderMust(p.Query())
		encodedBack := h.url(query)
		nick := personalRenderMust(p.ColorNickname(row.IDName, row.Nickname, s.Lang, s.Ver))
		id := x(fmt.Sprint(row.UserID))
		add(x("<a href=\""), s.HTTPStart, x("bbs/userinfo.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;touserid="), id,
			x("&amp;backurl="), encodedBack, x("\">"), nick, x("</a>(ID"), id, x(")"))
		switch s.SType.String() {
		case "0", "1":
			path, value := "bbs/book_list.aspx?action=search", row.BBSCount
			label, key := "\u5e16\u5b50", "key"
			if personalRenderEqual(s.SType, "1") {
				path, value, label, key = "bbs/book_re_my.aspx?action=class", row.BBSReCount, "\u56de\u5e16", "touserid"
			}
			add(x("\uff0c"+label+"(<a href=\""), s.HTTPStart, x(path+"&amp;siteid="), s.SiteID, x("&amp;classid=0&amp;"+key+"="), id)
			if personalRenderEqual(s.SType, "0") {
				literal("&amp;type=pub")
			}
			if !wml {
				add(x("&amp;sid="), s.SID)
			}
			literal(fmt.Sprintf("\">%d</a>)", value))
		case "2":
			add(x("\uff0c"), site.SiteMoneyName, x(fmt.Sprintf("(%d)", row.Money)))
		case "3":
			literal(fmt.Sprintf("\uff0c\u7ecf\u9a8c(%d)", row.Expr))
		case "4":
			literal(fmt.Sprintf("\uff0c\u7a7a\u95f4\u4eba\u6c14(%d)", row.ZoneCount))
		case "5":
			literal(fmt.Sprintf("\uff0c\u5df2\u63a8\u8350%d\u4e2a\u4f1a\u5458", row.TJCount))
		}
		if wml {
			literal("<br/>")
		} else {
			literal("</div>")
		}
	}
	if s.List == nil {
		if wml {
			literal("\u6682\u65e0\u8bb0\u5f55\uff01<br/>")
		} else {
			literal("<div class=\"tip\">\u6682\u65e0\u8bb0\u5f55\uff01</div>")
		}
	}
	if wml {
		literal("------------<br/>")
	} else {
		literal("<!--listE-->")
	}
	add(s.LinkURL)
	if !wml && !personalRenderEqual(web, "") {
		r.clear()
		r.write(func() legacy.Text { return r.convert(personalRenderReplace(web, "[view]", body)) })
		return true, r.end()
	}
	if !personalRenderEqual(s.DownLink, "") {
		add(s.DownLink)
	} else {
		if !wml {
			literal("<div class=\"btBox\"><div class=\"bt2\">")
		}
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("\">\u8fd4\u56de\u4e0a\u7ea7</a>"))
		if wml {
			literal("-")
		} else {
			literal(" ")
		}
		add(x("<a href=\""), s.HTTPStart, x("wapindex.aspx?siteid="), s.SiteID, x("&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"))
		if !wml {
			literal("</div></div>")
		}
	}
	if wml {
		add(h.vs(), x("</p>"))
	}
	r.write(func() legacy.Text { return r.convert(body) })
	r.write(func() legacy.Text { return s.ERROR })
	r.write(h.down)
	return false, nil
}
