package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkAdminDelRenderSteps struct {
	Top      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response func() (auth.WAPMessageResponse, error)
	GetLang  func(legacy.Text) (legacy.Text, error)
	VS       func(*auth.WAPWMLContext) (legacy.Text, error)
}

func RenderWAPLinkAdminDel(s *auth.WAPLinkAdminDelState, p WAPLinkAdminDelRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	lang := func(v string) legacy.Text {
		r.need(p.GetLang != nil)
		return personalRenderMust(p.GetLang(x(v)))
	}
	response := func() auth.WAPMessageResponse {
		r.need(p.Response != nil)
		return personalRenderMust(p.Response())
	}
	write := func(build func() legacy.Text) {
		receiver := response()
		value := build()
		if receiver == nil {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteString(value))
	}
	object := func(build func() *auth.WAPTextBuffer) {
		receiver := response()
		value := build()
		if receiver == nil {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	literal := func(v string) { write(func() legacy.Text { return x(v) }) }
	object(func() *auth.WAPTextBuffer {
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(lang("\u53cb\u60c5\u94fe\u63a5\u5185\u5bb9|\u53cb\u60c5\u94fe\u63a5\u5167\u5bb9|Content of the link"), s.WML))
	})
	wml := personalRenderEqual(s.Ver, "1")
	if wml {
		literal("<p>")
	} else {
		write(func() legacy.Text {
			return cat(x("<div class=\"title\">"), lang("\u5220\u9664\u64cd\u4f5c|\u522a\u9664\u64cd\u4f5c|delete"), x("</div>"))
		})
	}
	if personalRenderEqual(s.INFO, "") {
		write(func() legacy.Text {
			start, end := "", "<br/>"
			if !wml {
				start, end = "<div class=\"content\">", "</div>"
			}
			return cat(x(start+"<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminDeletePagePath()), x("?action=godel&amp;id="), s.ID,
				x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), s.Page, x("&amp;sid="), s.SID,
				x("\">"), lang("\u786e\u5b9a\u8981\u5220\u9664\u6b64\u6761\u8bb0\u5f55\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u689d\u8a18\u9304\u55ce\uff1f\u662f\uff01|Are you sure? YES"), x("</a>"+end))
		})
	} else if personalRenderEqual(s.INFO, "OK") {
		write(func() legacy.Text {
			start, end := "<b>", "</b><br/>"
			if !wml {
				start, end = "<div class=\"tip\"><b>", "</b></div>"
			}
			return cat(x(start), lang("\u5220\u9664\u6210\u529f\uff01|\u522a\u9664\u6210\u529f\uff01|Deleted successfully!"), x(end))
		})
	} else {
		write(func() legacy.Text {
			if wml {
				return s.INFO
			}
			return cat(x("<div class=\"tip\">"), s.INFO, x("</div>"))
		})
	}
	write(func() legacy.Text {
		start := "<br/>"
		if !wml {
			start = "<div class=\"mylink\">"
		}
		return cat(x(start+"<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AdminListPagePath()), x("?siteid="), s.SiteID,
			x("&amp;classid="), s.ClassID, x("&amp;page="), s.Page, x("&amp;sid="), s.SID, x("\">"), lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list"), x("</a>"))
	})
	write(func() legacy.Text {
		r.need(p.VS != nil)
		return personalRenderMust(p.VS(s.WML))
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
