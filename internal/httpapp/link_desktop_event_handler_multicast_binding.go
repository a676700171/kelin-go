package httpapp

// Saved EventHandler hierarchy resolves both slots to final MulticastDelegate
// methods. The mandatory type provider must verify the actual receiver, never
// infer that an untyped value is EventHandler from a name or closure shape.
func linkDesktopEventHandlerDelegateEntrySteps(body linkDesktopMulticastBodySteps, requireEventHandler func(any) error) linkDesktopDelegateEntrySteps {
	dispatch := func(receiver any, remove bool, value any) (any, error) {
		if linkDesktopControlStateNull(receiver) {
			return nil, linkDesktopStateFailure("NullReferenceException", "EventHandler effective delegate slot receiver")
		}
		if requireEventHandler == nil {
			return nil, linkDesktopStateObjectPending("actual EventHandler receiver/effective final slot binding")
		}
		if err := requireEventHandler(receiver); err != nil {
			return nil, err
		}
		if remove {
			return linkDesktopMulticastRemoveImpl(receiver, value, body)
		}
		return linkDesktopMulticastCombineImpl(receiver, value, body)
	}
	return linkDesktopDelegateEntrySteps{
		InternalEqualTypes:   body.InternalEqualTypes,
		GetResourceString:    body.GetResourceString,
		NewArgumentException: body.NewArgumentException,
		CombineImpl:          func(receiver, value any) (any, error) { return dispatch(receiver, false, value) },
		RemoveImpl:           func(receiver, value any) (any, error) { return dispatch(receiver, true, value) },
	}
}
