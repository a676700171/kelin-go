package httpapp

// Select the captured Delegate entry bodies for the canonical shared table.
// Effective virtual slots/native calls are still supplied separately; this
// cannot turn an unmodeled delegate into a working Page subscription.
func bindLinkDesktopAddUserEventTableDelegateEntries(h *linkDesktopAddUserSharedEventDispatchHost, tableSteps linkDesktopEventHandlerListSteps, delegateSteps linkDesktopDelegateEntrySteps) error {
	if tableSteps.Combine != nil || tableSteps.Remove != nil {
		return linkDesktopStateObjectPending("fresh EventHandlerList Delegate entry slots")
	}
	tableSteps.Combine = func(left, right any) (any, error) {
		return linkDesktopDelegateCombine(left, right, delegateSteps)
	}
	tableSteps.Remove = func(source, value any) (any, error) {
		return linkDesktopDelegateRemove(source, value, delegateSteps)
	}
	return bindLinkDesktopAddUserEventTable(h, tableSteps)
}
