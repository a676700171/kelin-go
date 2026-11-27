package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookViewRenderSteps struct {
	Begin   WAPBookViewBeginRenderSteps
	Upper   WAPBookViewUpperRenderSteps
	Replies WAPBookViewReplyRenderSteps
	Tail    WAPBookViewTailRenderSteps
}

// Call only after Page_Load has returned. ASPX exceptions are not business
// exceptions and must not be handled by the Page_Load catch or its continuation.
func RenderWAPBookView(s *auth.WAPBookViewState, p WAPBookViewRenderSteps) (ended bool, err error) {
	if err := BeginWAPBookViewRender(s, p.Begin); err != nil {
		return false, err
	}
	wml := slices.Equal(s.Ver, legacy.TextFromString("1"))
	web, err := AppendWAPBookViewUpper(s, wml, p.Upper)
	if err != nil {
		return false, err
	}
	if err := AppendWAPBookViewReplies(s, wml, p.Replies); err != nil {
		return false, err
	}
	p.Tail.Web = web
	return AppendWAPBookViewTail(s, wml, p.Tail)
}
