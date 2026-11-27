package httpapp

// Original helper bodies060003C0/060003C1 only. Array/type/field/equality
// operations remain explicit providers; no slice identity or clone is implied.
func linkDesktopMulticastDeleteList(receiver, array any, count, index, removeCount int32, h linkDesktopMulticastHelperSteps) (any, error) {
	value, err := linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
	if err != nil {
		return nil, err
	}
	currentArray, err := linkDesktopMulticastIsInstance(value, "actual DeleteFromInvocationList isinst SZARRAY Object", h.Body.IsObjectArray)
	if err != nil {
		return nil, err
	}
	// Capacity comes from the receiver's CURRENT field, but the copy below
	// reads the captured argument array. Those may be different objects.
	capacity, err := linkDesktopMulticastListArrayLength(currentArray, h)
	if err != nil {
		return nil, err
	}
	for capacity/int32(2) >= count-removeCount {
		capacity /= int32(2)
	}
	result, err := linkDesktopMulticastListNewArray(capacity, h)
	if err != nil {
		return nil, err
	}
	for i := int32(0); i < index; i++ {
		item, err := linkDesktopMulticastListArrayLoad(array, i, h)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastListArrayStore(result, i, item, h); err != nil {
			return nil, err
		}
	}
	for i := index + removeCount; i < count; i++ {
		item, err := linkDesktopMulticastListArrayLoad(array, i, h)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastListArrayStore(result, i-removeCount, item, h); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func linkDesktopMulticastEqualLists(receiver, left, right any, index, count int32, h linkDesktopMulticastHelperSteps) (bool, error) {
	// The original body never reads its receiver and does not touch either
	// array when count<=0. It returns true without a synthetic validation step.
	for i := int32(0); i < count; i++ {
		leftItem, err := linkDesktopMulticastListArrayLoad(left, index+i, h)
		if err != nil {
			return false, err
		}
		rightItem, err := linkDesktopMulticastListArrayLoad(right, i, h)
		if err != nil {
			return false, err
		}
		// Both array loads precede the callvirt receiver-null check. Preserve
		// the right read/effects even if the earlier left element was null.
		equal, err := linkDesktopMulticastHelperEquals(leftItem, rightItem, h)
		if err != nil {
			return false, err
		}
		if !equal {
			return false, nil
		}
	}
	return true, nil
}

func linkDesktopMulticastListNewArray(length int32, h linkDesktopMulticastHelperSteps) (any, error) {
	if h.Body.NewObjectArray == nil {
		return nil, linkDesktopStateObjectPending("actual DeleteFromInvocationList newarr Object")
	}
	return h.Body.NewObjectArray(length)
}

func linkDesktopMulticastListArrayLength(array any, h linkDesktopMulticastHelperSteps) (int32, error) {
	if linkDesktopControlStateNull(array) {
		return 0, linkDesktopStateFailure("NullReferenceException", "DeleteFromInvocationList ldlen")
	}
	if h.Body.ArrayLength == nil {
		return 0, linkDesktopStateObjectPending("actual DeleteFromInvocationList ldlen/conv.i4")
	}
	return h.Body.ArrayLength(array)
}

func linkDesktopMulticastListArrayLoad(array any, index int32, h linkDesktopMulticastHelperSteps) (any, error) {
	if linkDesktopControlStateNull(array) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate list helper ldelem.ref")
	}
	if h.Body.ArrayLoad == nil {
		return nil, linkDesktopStateObjectPending("actual MulticastDelegate list helper ldelem.ref")
	}
	return h.Body.ArrayLoad(array, index)
}

func linkDesktopMulticastListArrayStore(array any, index int32, value any, h linkDesktopMulticastHelperSteps) error {
	if linkDesktopControlStateNull(array) {
		return linkDesktopStateFailure("NullReferenceException", "DeleteFromInvocationList stelem.ref")
	}
	if h.Body.ArrayStore == nil {
		return linkDesktopStateObjectPending("actual DeleteFromInvocationList stelem.ref")
	}
	return h.Body.ArrayStore(array, index, value)
}
