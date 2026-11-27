package auth

import "kelin-go/internal/legacy"

// Reached only after guest initialization; this is an in-memory display
// default from reference PageWap, not a member setting or database update.
func ApplyWAPReferenceGuestContentSize(s *WAPLoadBodyState, p WAPBodyUserSteps) error {
	if s == nil || wapNullModelReference(s.User) {
		return legacy.ErrCLRNullString
	}
	if p.SetNumber == nil {
		return wapLoadBodyPending("reference guest MaxPerPage_Content setter")
	}
	return p.SetNumber(s.User, "MaxPerPage_Content", 60001)
}

// Both reference denial sites use the same markup, after the retained
// permission predicates have already decided that content must stay hidden.
func WAPReferenceReplyDeniedMessage() (legacy.Text, error) {
	return legacy.TextFromString("<span class=\"infoTip\">\u6b64\u5904\u5185\u5bb9\u88ab\u9690\u85cf\uff0c\u8bc4\u8bba\u540e\u624d\u80fd\u67e5\u770b\u3002</span>"), nil
}
