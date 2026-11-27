package auth

// Optional display preparation surrounds, rather than replaces, the old
// dispatcher and its type, board, action and footer behavior.
type WAPBookListPresentationLifecycle struct {
	Begin, BeforeAction, AfterPage func(*WAPBookListState) error
}

func runWAPBookListPresentation(s *WAPBookListState, p *WAPBookListPresentationLifecycle, phase string) error {
	if p == nil {
		return nil
	}
	var run func(*WAPBookListState) error
	switch phase {
	case "begin":
		run = p.Begin
	case "before-action":
		run = p.BeforeAction
	case "after-page":
		run = p.AfterPage
	}
	if run == nil {
		return wapBookListPending("reference list presentation " + phase)
	}
	return run(s)
}
