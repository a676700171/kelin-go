package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewRenderSteps struct {
	Begin   WAPBookViewBeginRenderSteps
	Content WAPReferenceBookViewContentSteps
	Author  WAPReferenceBookViewAuthorSteps
	Actions WAPReferenceBookViewActionsSteps
	Replies WAPReferenceBookViewReplySteps
	Tail    WAPReferenceBookViewTailSteps
}

// This entry point composes the reference HTML template after preparation. It
// neither selects a template nor runs Page_Load; callers must bind both first.
func RenderWAPReferenceBookView(s *auth.WAPBookViewState, p WAPReferenceBookViewRenderSteps) (ended bool, err error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return false, &WAPBookViewReplyRenderError{Kind: "System.NullReferenceException"}
	}
	if slices.Equal(s.Ver, legacy.TextFromString("1")) {
		return false, auth.ErrWAPBookViewPending
	}
	if err := BeginWAPReferenceBookViewRender(s, p.Begin); err != nil {
		return false, err
	}
	web, err := AppendWAPReferenceBookViewContent(s, p.Content)
	if err != nil {
		return false, err
	}
	if err := AppendWAPReferenceBookViewAuthor(s, p.Author); err != nil {
		return false, err
	}
	if err := AppendWAPReferenceBookViewActions(s, p.Actions); err != nil {
		return false, err
	}
	if err := AppendWAPReferenceBookViewReplies(s, p.Replies); err != nil {
		return false, err
	}
	p.Tail.Common.Web = web
	return AppendWAPReferenceBookViewTail(s, p.Tail)
}
