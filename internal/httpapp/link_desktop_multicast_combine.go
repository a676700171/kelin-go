package httpapp

// Original MulticastDelegate.CombineImpl060003BF only. Values and arrays retain
// their captured identities; external operations remain explicit providers.
func linkDesktopMulticastCombineImpl(receiver, follow any, s linkDesktopMulticastBodySteps) (any, error) {
	if linkDesktopControlStateNull(follow) {
		return receiver, nil
	}
	if s.InternalEqualTypes == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.InternalEqualTypes060003AC")
	}
	equal, err := s.InternalEqualTypes(receiver, follow)
	if err != nil {
		return nil, err
	}
	if !equal {
		return linkDesktopMulticastTypeMismatch(s)
	}
	dFollow, err := linkDesktopMulticastUnary(follow, "actual castclass MulticastDelegate0200003E", s.CastMulticast)
	if err != nil {
		return nil, err
	}
	followCount := int32(1)
	followValue, err := linkDesktopMulticastField(dFollow, "MulticastDelegate._invocationList04000116", s.InvocationList)
	if err != nil {
		return nil, err
	}
	followList, err := linkDesktopMulticastIsInstance(followValue, "actual isinst SZARRAY Object1B00004B", s.IsObjectArray)
	if err != nil {
		return nil, err
	}
	if !linkDesktopControlStateNull(followList) {
		count, err := linkDesktopMulticastField(dFollow, "MulticastDelegate._invocationCount04000117", s.InvocationCount)
		if err != nil {
			return nil, err
		}
		followCount, err = linkDesktopMulticastCombineIntPtrToI4(count, s)
		if err != nil {
			return nil, err
		}
	}
	invocationValue, err := linkDesktopMulticastField(receiver, "MulticastDelegate._invocationList04000116", s.InvocationList)
	if err != nil {
		return nil, err
	}
	invocationList, err := linkDesktopMulticastIsInstance(invocationValue, "actual isinst SZARRAY Object1B00004B", s.IsObjectArray)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(invocationList) {
		resultCount := int32(1) + followCount
		resultList, err := linkDesktopMulticastCombineNewArray(resultCount, s)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastCombineArrayStore(resultList, 0, receiver, s); err != nil {
			return nil, err
		}
		if linkDesktopControlStateNull(followList) {
			if err := linkDesktopMulticastCombineArrayStore(resultList, 1, dFollow, s); err != nil {
				return nil, err
			}
		} else {
			for i := int32(0); i < followCount; i++ {
				item, err := linkDesktopMulticastCombineArrayLoad(followList, i, s)
				if err != nil {
					return nil, err
				}
				if err := linkDesktopMulticastCombineArrayStore(resultList, int32(1)+i, item, s); err != nil {
					return nil, err
				}
			}
		}
		if s.NewMulticast2 == nil {
			return nil, linkDesktopStateObjectPending("actual MulticastDelegate.NewMulticastDelegate060003BD(Object[],Int32)")
		}
		return s.NewMulticast2(receiver, resultList, resultCount)
	}
	count, err := linkDesktopMulticastField(receiver, "MulticastDelegate._invocationCount04000117", s.InvocationCount)
	if err != nil {
		return nil, err
	}
	invocationCount, err := linkDesktopMulticastCombineIntPtrToI4(count, s)
	if err != nil {
		return nil, err
	}
	resultCount := invocationCount + followCount
	var resultList any
	length, err := linkDesktopMulticastCombineArrayLength(invocationList, s)
	if err != nil {
		return nil, err
	}
	if resultCount <= length {
		resultList = invocationList
		if linkDesktopControlStateNull(followList) {
			ok, err := linkDesktopMulticastCombineTrySetSlot(receiver, resultList, invocationCount, dFollow, s)
			if err != nil {
				return nil, err
			}
			if !ok {
				resultList = nil
			}
		} else {
			for i := int32(0); i < followCount; i++ {
				item, err := linkDesktopMulticastCombineArrayLoad(followList, i, s)
				if err != nil {
					return nil, err
				}
				ok, err := linkDesktopMulticastCombineTrySetSlot(receiver, resultList, invocationCount+i, item, s)
				if err != nil {
					return nil, err
				}
				if !ok {
					resultList = nil
					break
				}
			}
		}
	}
	if linkDesktopControlStateNull(resultList) {
		// A failed reuse attempt leaves its earlier slot writes in the captured
		// invocation array. Re-read its length, then allocate and copy in order.
		length, err = linkDesktopMulticastCombineArrayLength(invocationList, s)
		if err != nil {
			return nil, err
		}
		for length < resultCount {
			length *= int32(2)
		}
		resultList, err = linkDesktopMulticastCombineNewArray(length, s)
		if err != nil {
			return nil, err
		}
		for i := int32(0); i < invocationCount; i++ {
			item, err := linkDesktopMulticastCombineArrayLoad(invocationList, i, s)
			if err != nil {
				return nil, err
			}
			if err := linkDesktopMulticastCombineArrayStore(resultList, i, item, s); err != nil {
				return nil, err
			}
		}
		if linkDesktopControlStateNull(followList) {
			if err := linkDesktopMulticastCombineArrayStore(resultList, invocationCount, dFollow, s); err != nil {
				return nil, err
			}
		} else {
			for i := int32(0); i < followCount; i++ {
				item, err := linkDesktopMulticastCombineArrayLoad(followList, i, s)
				if err != nil {
					return nil, err
				}
				if err := linkDesktopMulticastCombineArrayStore(resultList, invocationCount+i, item, s); err != nil {
					return nil, err
				}
			}
		}
	}
	if s.NewMulticast3 == nil {
		return nil, linkDesktopStateObjectPending("actual MulticastDelegate.NewMulticastDelegate060003BC(Object[],Int32,Boolean)")
	}
	return s.NewMulticast3(receiver, resultList, resultCount, true)
}

func linkDesktopMulticastCombineIntPtrToI4(value any, s linkDesktopMulticastBodySteps) (int32, error) {
	if s.IntPtrToI4 == nil {
		return 0, linkDesktopStateObjectPending("actual IntPtr.op_Explicit06000B79")
	}
	return s.IntPtrToI4(value)
}

func linkDesktopMulticastCombineNewArray(length int32, s linkDesktopMulticastBodySteps) (any, error) {
	if s.NewObjectArray == nil {
		return nil, linkDesktopStateObjectPending("actual newarr Object02000002")
	}
	return s.NewObjectArray(length)
}

func linkDesktopMulticastCombineArrayLength(array any, s linkDesktopMulticastBodySteps) (int32, error) {
	if linkDesktopControlStateNull(array) {
		return 0, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.CombineImpl ldlen")
	}
	if s.ArrayLength == nil {
		return 0, linkDesktopStateObjectPending("actual Object[] ldlen/conv.i4")
	}
	return s.ArrayLength(array)
}

func linkDesktopMulticastCombineArrayLoad(array any, index int32, s linkDesktopMulticastBodySteps) (any, error) {
	if linkDesktopControlStateNull(array) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.CombineImpl ldelem.ref")
	}
	if s.ArrayLoad == nil {
		return nil, linkDesktopStateObjectPending("actual Object[] ldelem.ref")
	}
	return s.ArrayLoad(array, index)
}

func linkDesktopMulticastCombineArrayStore(array any, index int32, value any, s linkDesktopMulticastBodySteps) error {
	if linkDesktopControlStateNull(array) {
		return linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.CombineImpl stelem.ref")
	}
	if s.ArrayStore == nil {
		return linkDesktopStateObjectPending("actual Object[] stelem.ref")
	}
	return s.ArrayStore(array, index, value)
}

func linkDesktopMulticastCombineTrySetSlot(receiver, array any, index int32, value any, s linkDesktopMulticastBodySteps) (bool, error) {
	if s.TrySetSlot == nil {
		return false, linkDesktopStateObjectPending("actual MulticastDelegate.TrySetSlot060003BB")
	}
	return s.TrySetSlot(receiver, array, index, value)
}
