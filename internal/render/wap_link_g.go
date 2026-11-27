package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLinkGRenderSteps struct {
	Top         func(legacy.Text, *auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Down        func(*auth.WAPWMLContext) (*auth.WAPTextBuffer, error)
	Response    func() (auth.WAPMessageResponse, error)
	AfterAppend func(*auth.WAPLinkGoState) error
}

// The ASPX writes its StringBuilder object directly. It never sends this body
// through ToWML, WEB, VS, language selection, Response.Clear or Response.End.
func RenderWAPLinkG(s *auth.WAPLinkGoState, p WAPLinkGRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.WML == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, WAPBookLockRenderSteps{}, auth.ErrWAPLinkPending)
	x := legacy.TextFromString
	s.WML.Timer = x("1")
	s.WML.URL = s.URL
	response := func() auth.WAPMessageResponse {
		r.need(p.Response != nil)
		return personalRenderMust(p.Response())
	}
	writeObject := func(expr func() *auth.WAPTextBuffer) {
		receiver := response()
		value := expr()
		if receiver == nil {
			personalRenderNull()
		}
		personalRenderMust(true, receiver.WriteObject(value))
	}
	appendBody := func(expr func() legacy.Text) {
		buffer := s.HTML
		value := expr()
		if buffer == nil {
			personalRenderNull()
		}
		buffer.Text = append(buffer.Text, value...)
		if p.AfterAppend != nil {
			personalRenderMust(true, p.AfterAppend(s))
		}
	}
	literal := func(v string) { appendBody(func() legacy.Text { return x(v) }) }
	writeObject(func() *auth.WAPTextBuffer {
		r.need(p.Top != nil)
		return personalRenderMust(p.Top(x("\u6b22\u8fce\u5149\u4e34"), s.WML))
	})
	if personalRenderEqual(s.Ver, "1") {
		appendBody(func() legacy.Text {
			if s.Class == nil {
				personalRenderNull()
			}
			return bookReplyRenderConcat(x("<p align=\""), s.Class.Position, x("\">"))
		})
		appendBody(func() legacy.Text {
			return bookReplyRenderConcat(x("\u6b63\u5728\u8fdb\u5165\uff0c\u8bf7\u7a0d\u7b49... <a href=\""), s.URL, x("\">\u7b49\u4e0d\u53ca\u4e86</a>"))
		})
		literal("</p>")
	} else {
		literal("<div class=\"title\">\u6b22\u8fce\u5149\u4e34</div>")
		literal("<div class=\"content\">")
		appendBody(func() legacy.Text {
			return bookReplyRenderConcat(x("\u6b63\u5728\u8fdb\u5165\uff0c\u8bf7\u7a0d\u7b49... <a href=\""), s.URL, x("\">\u7b49\u4e0d\u53ca\u4e86</a>"))
		})
		literal("</div>")
	}
	writeObject(func() *auth.WAPTextBuffer { return s.HTML })
	writeObject(func() *auth.WAPTextBuffer {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	return false, nil
}
