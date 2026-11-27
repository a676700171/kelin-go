package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkAdminDel00RenderSteps struct {
	Top      func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down     func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response func() (auth.WAPMessageResponse, error)
	GetLang  func(legacy.Text) (legacy.Text, error)
}

func RenderWAPLinkAdminDel00(s *auth.WAPLinkAdminDel00State, p WAPLinkAdminDel00RenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{}, auth.ErrWAPLinkPending)
	x, cat := legacy.TextFromString, bookReplyRenderConcat
	lang := func(value string) legacy.Text {
		r.need(p.GetLang != nil)
		return personalRenderMust(p.GetLang(x(value)))
	}
	response := func() auth.WAPMessageResponse {
		r.need(p.Response != nil)
		return personalRenderMust(p.Response())
	}
	write := func(build func() legacy.Text) {
		receiver := response()
		value := build()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteString(value))
	}
	object := func(build func() *auth.WAPTextBuffer) {
		receiver := response()
		value := build()
		if wapLinkModifyRenderResponseNull(receiver) {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	literal := func(value string) { write(func() legacy.Text { return x(value) }) }
	object(func() *auth.WAPTextBuffer {
		title := lang("\u53cb\u94fe\u5185\u5bb9|\u53cb\u94fe\u5167\u5bb9|Content of the link")
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(title, s.WML))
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
			// Prefix fields are loaded before the localized label callback.
			http, id, site, class, destination, page, sid := s.HTTPStart, s.ID, s.SiteID, s.ClassID, s.ToSiteID, s.Page, s.SID
			prefix := cat(x(start+"<a href=\""), s.LinkPaths.URL(http, s.LinkPaths.AdminDelete00PagePath()), x("?action=godel&amp;id="), id,
				x("&amp;siteid="), site, x("&amp;classid="), class, x("&amp;tositeid="), destination,
				x("&amp;page="), page, x("&amp;sid="), sid, x("\">"))
			label := lang("\u786e\u5b9a\u8981\u5220\u9664\u6b64\u6761\u8bb0\u5f55\u5417\uff1f\u662f\uff01|\u78ba\u5b9a\u8981\u522a\u9664\u6b64\u689d\u8a18\u9304\u55ce\uff1f\u662f\uff01|Are you sure? YES")
			return cat(prefix, label, x("</a>"+end))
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
		start, end := "<br/>", "</a>"
		if !wml {
			start, end = "<div class=\"mylink\">", "</a></div>"
		}
		http, site, class, destination, page, sid := s.HTTPStart, s.SiteID, s.ClassID, s.ToSiteID, s.Page, s.SID
		prefix := cat(x(start+"<a href=\""), s.LinkPaths.URL(http, s.LinkPaths.AdminList00PagePath()), x("?siteid="), site,
			x("&amp;classid="), class, x("&amp;tositeid="), destination, x("&amp;page="), page,
			x("&amp;sid="), sid, x("\">"))
		label := lang("\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list")
		return cat(prefix, label, x(end))
	})
	if wml {
		literal("</p>")
	}
	object(func() *auth.WAPTextBuffer {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
