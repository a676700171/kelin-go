package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookViewTailRenderSteps struct {
	Web         legacy.Text
	IndexOf     func(legacy.Text, legacy.Text) (int, error)
	Convert     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	Write       func(legacy.Text) error
	Response    func() (func(legacy.Text) error, error)
	Clear, End  func() error
	Down, GetVS func(*auth.WAPWMLContext) (legacy.Text, error)
}

type WAPBookViewTailRenderError struct{ Kind string }

func (e *WAPBookViewTailRenderError) Error() string   { return e.Kind }
func (e *WAPBookViewTailRenderError) CLRType() string { return e.Kind }

// Preserve the shared builder and response prefix on failure. End is a terminal
// ASPX boundary even when its callback returns normally; no footer follows it.
func AppendWAPBookViewTail(s *auth.WAPBookViewState, wml bool, p WAPBookViewTailRenderSteps) (ended bool, err error) {
	null := func() error { return &WAPBookViewTailRenderError{"System.NullReferenceException"} }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return false, null()
	}
	text := legacy.TextFromString
	appendText := func(parts ...legacy.Text) error {
		if s.HTML == nil {
			return null()
		}
		for _, part := range parts {
			*s.HTML = append(*s.HTML, part...)
		}
		return nil
	}
	write := func(value legacy.Text) error {
		if p.Write == nil {
			return auth.ErrWAPBookViewPending
		}
		return p.Write(value)
	}
	response := func() (func(legacy.Text) error, error) {
		if p.Response != nil {
			return p.Response()
		}
		return write, nil
	}
	convert := func(value legacy.Text) (legacy.Text, error) {
		if p.Convert == nil {
			return nil, auth.ErrWAPBookViewPending
		}
		return p.Convert(value, s.WML)
	}
	if !wml && (p.Web == nil || len(p.Web) != 0) {
		if s.HTML == nil {
			return false, null()
		}
		body := slices.Clone(*s.HTML)
		if p.IndexOf == nil {
			return false, auth.ErrWAPBookViewPending
		}
		index, err := p.IndexOf(body, text("<div class=\"subtitle\">"))
		if err != nil {
			return false, err
		}
		if index < 0 || index > len(body) {
			return false, &WAPBookViewTailRenderError{"System.ArgumentOutOfRangeException"}
		}
		body = body[index:]
		if p.Clear == nil {
			return false, auth.ErrWAPBookViewPending
		}
		if err := p.Clear(); err != nil {
			return false, err
		}
		writer, err := response()
		if err != nil {
			return false, err
		}
		if p.Web == nil {
			return false, null()
		}
		// String.Replace is ordinal and works on UTF-16 units, not UTF-8 strings.
		old := text("[view]")
		var replaced legacy.Text = legacy.Text{}
		for i := 0; i < len(p.Web); {
			if i+len(old) <= len(p.Web) && slices.Equal(p.Web[i:i+len(old)], old) {
				replaced = append(replaced, body...)
				i += len(old)
			} else {
				replaced = append(replaced, p.Web[i])
				i++
			}
		}
		converted, err := convert(replaced)
		if err != nil {
			return false, err
		}
		if writer == nil {
			return false, null()
		}
		if err := writer(converted); err != nil {
			return false, err
		}
		if p.End == nil {
			return false, auth.ErrWAPBookViewPending
		}
		return true, p.End()
	}
	if s.Ad == nil {
		return false, null()
	}
	if s.Ad.ThreeShowDown == nil || len(s.Ad.ThreeShowDown) != 0 {
		parts := []legacy.Text{s.Ad.ThreeShowDown}
		if wml {
			parts = append(parts, text("<br/>"))
		}
		if err := appendText(parts...); err != nil {
			return false, err
		}
	}
	if !wml {
		if err := appendText(text("<div class=\"mylink\">")); err != nil {
			return false, err
		}
	}
	if s.DownLink == nil || len(s.DownLink) != 0 {
		if err := appendText(s.DownLink); err != nil {
			return false, err
		}
	} else {
		if err := appendText(text("<a href=\""), s.HTTPStart, text("bbs/book_list.aspx?siteid="), s.SiteID, text("&amp;classid="), s.ClassID,
			text("&amp;page="), s.LPage, s.STypeLink, text("&amp;sid="), s.SID, text("\">\u8fd4\u56de\u4e0a\u7ea7</a>-")); err != nil {
			return false, err
		}
		if err := appendText(text("<a href=\""), s.HTTPStart, text("wapindex.aspx?siteid="), s.SiteID, text("&amp;classid=0&amp;sid="), s.SID,
			text("\">\u8fd4\u56de\u9996\u9875</a>")); err != nil {
			return false, err
		}
	}
	if p.GetVS == nil {
		return false, auth.ErrWAPBookViewPending
	}
	// C# evaluates the Append receiver before evaluating the helper argument.
	vsReceiver := s.HTML
	vs, err := p.GetVS(s.WML)
	if err != nil {
		return false, err
	}
	if vsReceiver == nil {
		return false, null()
	}
	*vsReceiver = append(*vsReceiver, vs...)
	if wml {
		if err := appendText(s.ERROR, text("</p>")); err != nil {
			return false, err
		}
	} else {
		if err := appendText(text("</div>"), s.ERROR); err != nil {
			return false, err
		}
	}
	writer, err := response()
	if err != nil {
		return false, err
	}
	if s.HTML == nil {
		return false, null()
	}
	converted, err := convert(slices.Clone(*s.HTML))
	if err != nil {
		return false, err
	}
	if writer == nil {
		return false, null()
	}
	if err := writer(converted); err != nil {
		return false, err
	}
	writer, err = response()
	if err != nil {
		return false, err
	}
	if p.Down == nil {
		return false, auth.ErrWAPBookViewPending
	}
	down, err := p.Down(s.WML)
	if err != nil {
		return false, err
	}
	if writer == nil {
		return false, null()
	}
	if err := writer(down); err != nil {
		return false, err
	}
	return false, write(text("\r\n"))
}
