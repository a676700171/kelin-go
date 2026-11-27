package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewTailSteps struct {
	Common  WAPBookViewTailRenderSteps
	Rewrite func() (legacy.Text, error)
}

// The reference WEB branch slices at <!--web-->, not the old subtitle. It is
// terminal even when Response.End is represented by a normally returning hook.
func AppendWAPReferenceBookViewTail(s *auth.WAPBookViewState, p WAPReferenceBookViewTailSteps) (ended bool, err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s}
	t, c := legacy.TextFromString, viewText
	common := p.Common
	write := func(value legacy.Text) error {
		if common.Write == nil {
			return auth.ErrWAPBookViewPending
		}
		return common.Write(value)
	}
	response := func() func(legacy.Text) error {
		if common.Response != nil {
			return bookViewRenderMust(common.Response())
		}
		return write
	}
	convert := func(value legacy.Text) legacy.Text {
		if common.Convert == nil {
			bookViewRenderPending()
		}
		return bookViewRenderMust(common.Convert(value, s.WML))
	}
	send := func(writer func(legacy.Text) error, value legacy.Text) {
		if writer == nil {
			bookViewRenderNull()
		}
		bookViewRenderMust(true, writer(value))
	}
	if common.Web == nil || len(common.Web) != 0 {
		if s.HTML == nil {
			bookViewRenderNull()
		}
		body := slices.Clone(*s.HTML)
		if common.IndexOf == nil {
			bookViewRenderPending()
		}
		index := bookViewRenderMust(common.IndexOf(body, t("<!--web-->")))
		if index < 0 || index > len(body) {
			return false, &WAPBookViewTailRenderError{Kind: "System.ArgumentOutOfRangeException"}
		}
		body = body[index:]
		if common.Clear == nil {
			bookViewRenderPending()
		}
		bookViewRenderMust(true, common.Clear())
		writer := response()
		if common.Web == nil {
			bookViewRenderNull()
		}
		old, replaced := t("[view]"), legacy.Text{}
		for i := 0; i < len(common.Web); {
			if i+len(old) <= len(common.Web) && slices.Equal(common.Web[i:i+len(old)], old) {
				replaced = append(replaced, body...)
				i += len(old)
			} else {
				replaced = append(replaced, common.Web[i])
				i++
			}
		}
		send(writer, convert(replaced))
		if common.End == nil {
			bookViewRenderPending()
		}
		return true, common.End()
	}
	if r.ad().ThreeShowDown == nil || len(r.ad().ThreeShowDown) != 0 {
		r.append(func() legacy.Text { return r.ad().ThreeShowDown })
	}
	if s.DownLink == nil || len(s.DownLink) != 0 {
		r.append(func() legacy.Text { return s.DownLink })
	} else {
		r.raw(`<div class="btBox"><div class="bt2">`)
		if p.Rewrite == nil {
			bookViewRenderPending()
		}
		rewrite := bookViewRenderMust(p.Rewrite())
		if slices.Equal(rewrite, t("1")) {
			r.append(func() legacy.Text {
				return c(t(`<a href="`), s.HTTPStart, t(`bbslist-`), s.ClassID, t(`-`), s.LPage,
					t(`.html?action=class`), s.STypeLink, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
			})
			r.append(func() legacy.Text {
				return c(t(`<a href="`), s.HTTPStart, t(`wapindex-`), s.SiteID, t("-0.html\">\u8fd4\u56de\u9996\u9875</a>"))
			})
		} else {
			r.append(func() legacy.Text {
				return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?siteid=`), s.SiteID,
					t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), s.LPage, s.STypeLink, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
			})
			r.append(func() legacy.Text {
				return c(t(`<a href="`), s.HTTPStart, t(`wapindex.aspx?siteid=`), s.SiteID, t("&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"))
			})
		}
		r.raw(`</div></div>`)
	}
	r.append(func() legacy.Text {
		if common.GetVS == nil {
			bookViewRenderPending()
		}
		return bookViewRenderMust(common.GetVS(s.WML))
	})
	r.raw("\n<script type=\"text/javascript\"> \n")
	r.raw("document.getElementById(\"myfilejb\").onclick = function(){myfileShow(\"Money\")}; \n")
	r.raw("document.getElementById(\"bbsviewdata\").onclick = function(){myfileShow(\"bbsviewinfo\")}; \n")
	r.raw("function myfileShow(id){ \n")
	r.raw("var oRmb = document.getElementById(id); \n")
	r.raw("if(oRmb.className.indexOf(\"show\") > -1){ \n")
	r.raw("oRmb.className = oRmb.className.replace(\" show\", \"\"); \n")
	r.raw("}else{ \n")
	r.raw(" oRmb.className += \" show\"; \n")
	r.raw("} \n")
	r.raw("} \n")
	r.raw("</script> \n")
	r.append(func() legacy.Text { return s.ERROR })
	writer := response()
	if s.HTML == nil {
		bookViewRenderNull()
	}
	send(writer, convert(slices.Clone(*s.HTML)))
	writer = response()
	if common.Down == nil {
		bookViewRenderPending()
	}
	down := bookViewRenderMust(common.Down(s.WML))
	send(writer, down)
	return false, nil
}
