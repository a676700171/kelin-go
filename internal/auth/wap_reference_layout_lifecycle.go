package auth

// WAPReferenceLayoutLifecycle is deliberately separate from rendering hooks.
// Prepare runs after the real class and member gates, before authorization;
// Tail receives the same live request/session/model bindings afterwards.
// Until a complete reference tail is bound, nonempty page modes are not ready
// for HTTP activation. Nil preserves the original account-page lifecycle.
type WAPReferenceLayoutLifecycle struct {
	Prepare func(*WAPLoadBodyState) error
	Tail    func(*WAPLoadBodyState, WAPLoadTailSteps) error
}
