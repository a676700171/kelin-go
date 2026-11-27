package httpapp

// Actual IsUnmanagedFunctionPtr060003B7 loads count before constructing -1;
// pointer construction/comparison remain the captured callee/provider boundary.
func linkDesktopMulticastCalleeIsUnmanaged(receiver any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	h := c.Helper
	count, err := linkDesktopMulticastHelperRead(receiver, 0x04000117, h)
	if err != nil {
		return false, err
	}
	if h.IntPtrFromI4 == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Explicit06000B75(Int32)")
	}
	minusOne, err := h.IntPtrFromI4(-1)
	if err != nil {
		return false, err
	}
	if h.IntPtrEqual == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Equality06000B7B")
	}
	return h.IntPtrEqual(count, minusOne)
}

// Actual InvocationListEquals060003BA captures only the receiver array. The
// right field/isinst reload happens after the left load/cast on EVERY iteration.
func linkDesktopMulticastCalleeInvocationListEquals(receiver, value any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	h := c.Helper
	leftValue, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
	if err != nil {
		return false, err
	}
	leftArray, err := linkDesktopMulticastIsInstance(leftValue, "actual InvocationListEquals isinst SZARRAY Object", h.Body.IsObjectArray)
	if err != nil {
		return false, err
	}
	otherCount, err := linkDesktopMulticastHelperRead(value, 0x04000117, h)
	if err != nil {
		return false, err
	}
	receiverCount, err := linkDesktopMulticastHelperRead(receiver, 0x04000117, h)
	if err != nil {
		return false, err
	}
	if h.IntPtrNotEqual == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Inequality06000B7C")
	}
	different, err := h.IntPtrNotEqual(otherCount, receiverCount)
	if err != nil || different {
		return false, err
	}
	// Even count<=0 reaches these earlier reads/isinst/comparison and this fresh
	// checked conversion. EqualInvocationLists060003C1 has a different shortcut.
	receiverCount, err = linkDesktopMulticastHelperRead(receiver, 0x04000117, h)
	if err != nil {
		return false, err
	}
	count, err := linkDesktopMulticastIntPtrToI4(receiverCount, h)
	if err != nil {
		return false, err
	}
	for i := int32(0); i < count; i++ {
		leftItem, err := linkDesktopMulticastListArrayLoad(leftArray, i, h)
		if err != nil {
			return false, err
		}
		leftDelegate := leftItem
		if !linkDesktopControlStateNull(leftItem) {
			leftDelegate, err = linkDesktopMulticastUnary(leftItem, "actual InvocationListEquals castclass Delegate0200003C", h.Body.CastDelegate)
			if err != nil {
				return false, err
			}
		}
		rightValue, err := linkDesktopMulticastHelperRead(value, 0x04000116, h)
		if err != nil {
			return false, err
		}
		rightArray, err := linkDesktopMulticastIsInstance(rightValue, "actual InvocationListEquals isinst SZARRAY Object", h.Body.IsObjectArray)
		if err != nil {
			return false, err
		}
		rightItem, err := linkDesktopMulticastListArrayLoad(rightArray, i, h)
		if err != nil {
			return false, err
		}
		// The right field/isinst/load effects precede callvirt's check of the
		// already captured left delegate, including a null left cast result.
		equal, err := linkDesktopMulticastHelperEquals(leftDelegate, rightItem, h)
		if err != nil || !equal {
			return false, err
		}
	}
	return true, nil
}
