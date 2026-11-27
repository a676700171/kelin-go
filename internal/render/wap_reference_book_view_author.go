package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewAuthorSteps struct {
	Common        WAPBookViewUpperRenderSteps
	HeadImage     func(legacy.Text, legacy.Text) (legacy.Text, error)
	ColorNickname func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	SiteDefault   func(legacy.Text, int) (legacy.Text, error)
	Medal         func(legacy.Text, legacy.Text, legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Left          func(legacy.Text, int) (legacy.Text, error)
	IndexOf       func(legacy.Text, legacy.Text) (int, error)
}

// The second-package HTML fragment consumes the prepared page; it neither
// reloads its models nor imports the changed account-page renderers.
func AppendWAPReferenceBookViewAuthor(s *auth.WAPBookViewState, p WAPReferenceBookViewAuthorSteps) (err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s, p: p.Common}
	t, c, n := legacy.TextFromString, viewText, viewNumber
	r.raw(`<div class="bbslouzhu">`)
	r.append(func() legacy.Text {
		start, head := s.HTTPStart, r.user().HeadImg
		if p.HeadImage == nil {
			bookViewRenderPending()
		}
		image := bookViewRenderMust(p.HeadImage(start, head))
		return c(t(`<div class="Head"> <img src="`), image, t(`"> </div>`))
	})
	r.raw(`<div class="r-item">`)
	r.append(func() legacy.Text {
		prefix := c(t(`<div class="name"><a href="`), s.HTTPStart, t(`bbs/userinfo.aspx?siteid=`), s.SiteID,
			t(`&amp;touserid=`), r.book().BookPub, t(`">`))
		id, nick, lang, ver := r.user().IDName, r.user().Nickname, s.Lang, s.Ver
		if p.ColorNickname == nil {
			bookViewRenderPending()
		}
		name := bookViewRenderMust(p.ColorNickname(id, nick, lang, ver))
		return c(prefix, name, t(`</a><span class="Sex">`))
	})
	if r.user().Sex == 1 && slices.Equal(r.user().IsOnline, t("1")) {
		r.raw(`<img src="/Template/default/useinfo/mr.png" alt="." />`)
	} else if r.user().Sex == 1 && slices.Equal(r.user().IsOnline, t("0")) {
		r.raw(`<img src="/Template/default/useinfo/mr-off.png" alt="." />`)
	} else if r.user().Sex == 0 && slices.Equal(r.user().IsOnline, t("1")) {
		r.raw(`<img src="/Template/default/useinfo/miss.png" alt="." />`)
	} else {
		r.raw(`<img src="/Template/default/useinfo/miss-off.png" alt="." />`)
	}
	r.raw(`</span></div>`)
	r.append(func() legacy.Text {
		online := r.olTime()
		return c(t(`<p>`), online, t(" "), r.user().Remark, t(`</p>`))
	})
	r.raw(`</div>`)
	r.raw(`</div>`)
	r.raw(`<div class="bbsdata" id="bbsviewinfo">`)
	r.append(func() legacy.Text {
		prefix := c(t("ID"), n(r.user().UserID), t(` <a href="`), s.HTTPStart, t(`bbs/tolvlinfo.aspx?siteid=`),
			s.SiteID, t(`&amp;backurl=`))
		back := r.encode(r.query())
		handle := r.handle()
		level := r.level()
		return c(prefix, back, t(`">`), handle, t(`&nbsp;`), level, t(`</a> `))
	})
	group := r.myID()
	if group == nil {
		bookViewRenderNull()
	}
	if p.IndexOf == nil {
		bookViewRenderPending()
	}
	if bookViewRenderMust(p.IndexOf(group, t("/"))) < 0 {
		r.append(func() legacy.Text {
			prefix := c(t(`<a href="`), s.HTTPStart, t(`bbs/toGroupInfo.aspx?siteid=`), s.SiteID, t(`&amp;backurl=`))
			back := r.encode(r.query())
			name := r.myID()
			return c(prefix, back, t(`">`), name, t(`</a>&nbsp;`))
		})
	}
	r.append(func() legacy.Text {
		userID, moneyName := n(r.user().UserID), r.user().MoneyName
		version := r.site().Version
		if p.SiteDefault == nil {
			bookViewRenderPending()
		}
		max := bookViewRenderMust(p.SiteDefault(version, 47))
		w := s.WML
		if p.Medal == nil {
			bookViewRenderPending()
		}
		return bookViewRenderMust(p.Medal(userID, moneyName, max, w))
	})
	r.append(func() legacy.Text {
		prefix := c(t(`&nbsp;<span class="right"><a href="`), s.HTTPStart, t(`search/book_search.aspx?siteid=`),
			s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;backurl=`))
		back := r.encode(r.query())
		city := r.user().City
		if p.Left == nil {
			bookViewRenderPending()
		}
		place := bookViewRenderMust(p.Left(city, 6))
		return c(prefix, back, t(`">`), place, t(`</a></span>`))
	})
	r.raw(`<div class="info">`)
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`rizhi/myrizhi.aspx?siteid=`), s.SiteID,
			t(`&amp;classid=0&amp;touserid=`), r.book().BookPub, t("\">\u535a\u5ba2</a> <a  href=\""),
			s.HTTPStart, t(`album/myalbum.aspx?siteid=`), s.SiteID, t(`&amp;classid=0&amp;touserid=`), r.book().BookPub,
			t("\">\u76f8\u518c</a> <a  href=\""), s.HTTPStart, t(`bbs/book_list.aspx?action=search&amp;siteid=`), s.SiteID,
			t(`&amp;classid=0&amp;type=pub&amp;key=`), r.book().BookPub, t("\">\u5e16\u5b50</a> <a  href=\""),
			s.HTTPStart, t(`bbs/book_re_my.aspx?action=class&amp;siteid=`), s.SiteID,
			t(`&amp;classid=0&amp;touserid=`), r.book().BookPub, t("\">\u8ddf\u5e16</a>"))
	})
	r.raw(`</div>`)
	r.raw(`</div>`)
	return nil
}
