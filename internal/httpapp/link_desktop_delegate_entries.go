package httpapp

import "kelin-go/internal/legacy"

// System.Delegate entry IL0600038E/06000394 only. Virtual slots, native type
// identity, localized resources and exception construction are explicit calls.
type linkDesktopDelegateEntrySteps struct {
	CombineImpl          func(receiver, value any) (any, error)
	RemoveImpl           func(receiver, value any) (any, error)
	InternalEqualTypes   func(source, value any) (bool, error)
	GetResourceString    func(key legacy.Text) (legacy.Text, error)
	NewArgumentException func(message legacy.Text) (thrown error, callFailure error)
}

func linkDesktopDelegateCombine(left, right any, steps linkDesktopDelegateEntrySteps) (any, error) {
	if linkDesktopControlStateNull(left) {
		return right, nil
	}
	// No right-null or type test occurs before this callvirt06000396.
	if steps.CombineImpl == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.CombineImpl06000396 virtual dispatch")
	}
	return steps.CombineImpl(left, right)
}

func linkDesktopDelegateRemove(source, value any, steps linkDesktopDelegateEntrySteps) (any, error) {
	if linkDesktopControlStateNull(source) {
		return nil, nil
	}
	if linkDesktopControlStateNull(value) {
		return source, nil
	}
	if steps.InternalEqualTypes == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.InternalEqualTypes060003AC native call")
	}
	equalTypes, err := steps.InternalEqualTypes(source, value)
	if err != nil {
		return nil, err
	}
	if !equalTypes {
		if steps.GetResourceString == nil {
			return nil, linkDesktopStateObjectPending("actual Environment.GetResourceString06000A99: Arg_DlgtTypeMis")
		}
		// Exact saved UserString70002833; this is a key, not exception text.
		message, err := steps.GetResourceString(legacy.TextFromString("Arg_DlgtTypeMis"))
		if err != nil {
			return nil, err
		}
		if steps.NewArgumentException == nil {
			return nil, linkDesktopStateObjectPending("actual ArgumentException.ctor06000649(String)")
		}
		thrown, callFailure := steps.NewArgumentException(message)
		if callFailure != nil {
			return nil, callFailure
		}
		if linkDesktopControlStateNull(thrown) {
			return nil, linkDesktopStateFailure("NullReferenceException", "Delegate.Remove throw null")
		}
		return nil, thrown
	}
	if steps.RemoveImpl == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.RemoveImpl06000397 virtual dispatch")
	}
	return steps.RemoveImpl(source, value)
}
