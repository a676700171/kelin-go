package httpapp

// Original MulticastDelegate.Equals060003B9 only. Native pointers, type/field
// operations and newly reached callees remain explicit execution providers.
func linkDesktopMulticastEquals(receiver, value any, h linkDesktopMulticastHelperSteps) (bool, error) {
	if linkDesktopControlStateNull(value) {
		return false, nil
	}
	if h.Body.InternalEqualTypes == nil {
		return false, linkDesktopStateObjectPending("actual Delegate.InternalEqualTypes060003AC")
	}
	equalTypes, err := h.Body.InternalEqualTypes(receiver, value)
	if err != nil || !equalTypes {
		return false, err
	}
	other, err := linkDesktopMulticastIsInstance(value, "actual isinst MulticastDelegate0200003E", h.Body.IsMulticast)
	if err != nil {
		return false, err
	}
	if linkDesktopControlStateNull(other) {
		return false, nil
	}
	nonzero, err := linkDesktopMulticastEqualsCountNonzero(receiver, h)
	if err != nil {
		return false, err
	}
	if nonzero {
		list, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
		if err != nil {
			return false, err
		}
		if linkDesktopControlStateNull(list) {
			unmanaged, err := linkDesktopMulticastEqualsCallBool(receiver, "actual MulticastDelegate.IsUnmanagedFunctionPtr060003B7 direct call", h.IsUnmanagedDirect, false)
			if err != nil {
				return false, err
			}
			if !unmanaged {
				return linkDesktopMulticastEqualsBaseDirect(receiver, value, h)
			}
			otherUnmanaged, err := linkDesktopMulticastEqualsCallBool(other, "actual MulticastDelegate.IsUnmanagedFunctionPtr060003B7 virtual call", h.IsUnmanagedVirtual, true)
			if err != nil || !otherUnmanaged {
				return false, err
			}
			leftPointer, err := linkDesktopMulticastHelperRead(receiver, 0x0400010B, h)
			if err != nil {
				return false, err
			}
			rightPointer, err := linkDesktopMulticastHelperRead(other, 0x0400010B, h)
			if err != nil {
				return false, err
			}
			different, err := linkDesktopMulticastEqualsIntPtrDifferent(leftPointer, rightPointer, h)
			if err != nil || different {
				return false, err
			}
			leftSite, err := linkDesktopMulticastEqualsCallPointer(receiver, "actual Delegate.GetUnmanagedCallSite060003B1 direct call", h.GetUnmanagedCallSiteDirect, false)
			if err != nil {
				return false, err
			}
			rightSite, err := linkDesktopMulticastEqualsCallPointer(other, "actual Delegate.GetUnmanagedCallSite060003B1 virtual call", h.GetUnmanagedCallSiteVirtual, true)
			if err != nil {
				return false, err
			}
			different, err = linkDesktopMulticastEqualsIntPtrDifferent(leftSite, rightSite, h)
			if err != nil {
				return false, err
			}
			return !different, nil
		}
		// The branch test did not retain the field for the following isinst or
		// invocation. Both later loads occur independently in the original IL.
		list, err = linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
		if err != nil {
			return false, err
		}
		asDelegate, err := linkDesktopMulticastIsInstance(list, "actual isinst Delegate0200003C", h.IsDelegate)
		if err != nil {
			return false, err
		}
		if !linkDesktopControlStateNull(asDelegate) {
			currentList, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
			if err != nil {
				return false, err
			}
			return linkDesktopMulticastHelperEquals(currentList, value, h)
		}
		if h.InvocationListEquals == nil {
			return false, linkDesktopStateObjectPending("actual MulticastDelegate.InvocationListEquals060003BA")
		}
		return h.InvocationListEquals(receiver, other)
	}

	list, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
	if err != nil {
		return false, err
	}
	if !linkDesktopControlStateNull(list) {
		leftList, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
		if err != nil {
			return false, err
		}
		rightList, err := linkDesktopMulticastHelperRead(other, 0x04000116, h)
		if err != nil {
			return false, err
		}
		// Evaluate the right field load before callvirt checks a possibly changed
		// null left receiver; do not precheck or reuse the earlier branch value.
		equalLists, err := linkDesktopMulticastHelperEquals(leftList, rightList, h)
		if err != nil || !equalLists {
			return false, err
		}
		return linkDesktopMulticastEqualsBaseDirect(receiver, other, h)
	}
	otherList, err := linkDesktopMulticastHelperRead(other, 0x04000116, h)
	if err != nil {
		return false, err
	}
	if linkDesktopControlStateNull(otherList) {
		otherNonzero, err := linkDesktopMulticastEqualsCountNonzero(other, h)
		if err != nil {
			return false, err
		}
		if !otherNonzero {
			return linkDesktopMulticastEqualsBaseDirect(receiver, other, h)
		}
	}
	otherList, err = linkDesktopMulticastHelperRead(other, 0x04000116, h)
	if err != nil {
		return false, err
	}
	asDelegate, err := linkDesktopMulticastIsInstance(otherList, "actual isinst Delegate0200003C", h.IsDelegate)
	if err != nil {
		return false, err
	}
	if linkDesktopControlStateNull(asDelegate) {
		return false, nil
	}
	// 00DD..00F0 reloads and performs isinst a second time. The second result,
	// not the first branch-test result, is Object.Equals' actual receiver.
	otherList, err = linkDesktopMulticastHelperRead(other, 0x04000116, h)
	if err != nil {
		return false, err
	}
	currentDelegate, err := linkDesktopMulticastIsInstance(otherList, "actual isinst Delegate0200003C", h.IsDelegate)
	if err != nil {
		return false, err
	}
	return linkDesktopMulticastHelperEquals(currentDelegate, receiver, h)
}

func linkDesktopMulticastEqualsCountNonzero(receiver any, h linkDesktopMulticastHelperSteps) (bool, error) {
	count, err := linkDesktopMulticastHelperRead(receiver, 0x04000117, h)
	if err != nil {
		return false, err
	}
	if h.IntPtrFromI4 == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Explicit06000B75(Int32)")
	}
	zero, err := h.IntPtrFromI4(0)
	if err != nil {
		return false, err
	}
	return linkDesktopMulticastEqualsIntPtrDifferent(count, zero, h)
}

func linkDesktopMulticastEqualsIntPtrDifferent(left, right any, h linkDesktopMulticastHelperSteps) (bool, error) {
	if h.IntPtrNotEqual == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Inequality06000B7C")
	}
	return h.IntPtrNotEqual(left, right)
}

func linkDesktopMulticastEqualsBaseDirect(receiver, value any, h linkDesktopMulticastHelperSteps) (bool, error) {
	if h.DelegateEqualsBase == nil {
		return false, linkDesktopStateObjectPending("actual direct Delegate.Equals0600038C")
	}
	return h.DelegateEqualsBase(receiver, value)
}

func linkDesktopMulticastEqualsCallBool(receiver any, operation string, call func(any) (bool, error), virtual bool) (bool, error) {
	if virtual && linkDesktopControlStateNull(receiver) {
		return false, linkDesktopStateFailure("NullReferenceException", operation)
	}
	if call == nil {
		return false, linkDesktopStateObjectPending(operation)
	}
	return call(receiver)
}

func linkDesktopMulticastEqualsCallPointer(receiver any, operation string, call func(any) (any, error), virtual bool) (any, error) {
	if virtual && linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", operation)
	}
	if call == nil {
		return nil, linkDesktopStateObjectPending(operation)
	}
	return call(receiver)
}
