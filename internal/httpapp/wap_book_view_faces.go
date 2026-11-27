package httpapp

import "kelin-go/internal/auth"

// Both cached and freshly loaded replies resume the same Page_Load tail.
// Rendering belongs after that lifecycle returns, outside its business catch.
func (f LegacyFlow) bindBookViewFaces(body auth.WAPBookViewBodySteps, base auth.WAPHomepageSteps, cache auth.WAPBookViewReplyCacheSteps) auth.WAPBookViewReplyCacheSteps {
	faces := body.Navigation.Faces
	if faces.ClassText == nil {
		faces.ClassText = body.ClassText
	}
	if faces.NewRandom == nil {
		faces.NewRandom = f.newWAPRandom
	}
	if faces.Observe == nil {
		faces.Observe = cache.Observe
	}
	if faces.AfterOperation == nil {
		faces.AfterOperation = cache.AfterOperation
	}
	if faces.AfterStore == nil {
		faces.AfterStore = cache.AfterStore
	}
	tail := body.Navigation.Tail
	if tail.BookNumber == nil {
		tail.BookNumber = body.BookNumber
	}
	if tail.BookText == nil {
		tail.BookText = body.BookText
	}
	if tail.Visit == nil {
		tail.Visit = base.Page.Visit
	}
	if tail.Observe == nil {
		tail.Observe = faces.Observe
	}
	if tail.AfterOperation == nil {
		tail.AfterOperation = faces.AfterOperation
	}
	if tail.AfterStore == nil {
		tail.AfterStore = faces.AfterStore
	}
	if faces.Next == nil {
		faces.Next = func(frame *auth.WAPBookViewState, user, ad, bbs any) error {
			return auth.LoadWAPBookViewTail(frame, user, ad, bbs, tail)
		}
	}
	if cache.FaceGetter == nil {
		cache.FaceGetter = func(frame *auth.WAPBookViewState, user, ad, bbs any, _ *auth.WAPClassModel) error {
			return auth.LoadWAPBookViewFaces(frame, user, ad, bbs, faces)
		}
	}
	return cache
}
