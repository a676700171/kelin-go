package httpapp

// Original MulticastDelegate.RemoveImpl060003C2 only. Type, field, array,
// native-int and reached helper operations remain explicit execution bindings.
func linkDesktopMulticastRemoveImpl(receiver, value any, s linkDesktopMulticastBodySteps) (any, error) {
	other, err := linkDesktopMulticastIsInstance(value, "actual isinst System.MulticastDelegate", s.IsMulticast)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(other) {
		return receiver, nil
	}
	otherList, err := linkDesktopMulticastField(other, "MulticastDelegate._invocationList", s.InvocationList)
	if err != nil {
		return nil, err
	}
	otherArray, err := linkDesktopMulticastIsInstance(otherList, "actual isinst SZARRAY Object", s.IsObjectArray)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(otherArray) {
		sourceList, err := linkDesktopMulticastField(receiver, "MulticastDelegate._invocationList", s.InvocationList)
		if err != nil {
			return nil, err
		}
		sourceArray, err := linkDesktopMulticastIsInstance(sourceList, "actual isinst SZARRAY Object", s.IsObjectArray)
		if err != nil {
			return nil, err
		}
		if linkDesktopControlStateNull(sourceArray) {
			equal, err := linkDesktopMulticastRemoveEquals(receiver, value, s)
			if err != nil {
				return nil, err
			}
			if equal {
				return nil, nil
			}
			return receiver, nil
		}
		count, err := linkDesktopMulticastRemoveCount(receiver, s)
		if err != nil {
			return nil, err
		}
		// The original loop pre-decrements count before its first comparison.
		// Keep I4 arithmetic, including unchecked subtraction and signed tests.
		for index := count - 1; index >= 0; index-- {
			item, err := linkDesktopMulticastRemoveArrayLoad(sourceArray, index, s)
			if err != nil {
				return nil, err
			}
			// This receiver is arg1, not this or its isinst local.
			equal, err := linkDesktopMulticastRemoveEquals(value, item, s)
			if err != nil {
				return nil, err
			}
			if !equal {
				continue
			}
			if count == 2 {
				remaining, err := linkDesktopMulticastRemoveArrayLoad(sourceArray, 1-index, s)
				if err != nil {
					return nil, err
				}
				return linkDesktopMulticastRemoveCastDelegate(remaining, s)
			}
			if s.DeleteFromInvocationList == nil {
				return nil, linkDesktopStateObjectPending("actual MulticastDelegate.DeleteFromInvocationList060003C0")
			}
			resultArray, err := s.DeleteFromInvocationList(receiver, sourceArray, count, index, 1)
			if err != nil {
				return nil, err
			}
			if s.NewMulticast3 == nil {
				return nil, linkDesktopStateObjectPending("actual MulticastDelegate.NewMulticastDelegate060003BC")
			}
			return s.NewMulticast3(receiver, resultArray, count-1, true)
		}
		return receiver, nil
	}

	sourceList, err := linkDesktopMulticastField(receiver, "MulticastDelegate._invocationList", s.InvocationList)
	if err != nil {
		return nil, err
	}
	sourceArray, err := linkDesktopMulticastIsInstance(sourceList, "actual isinst SZARRAY Object", s.IsObjectArray)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(sourceArray) {
		return receiver, nil
	}
	sourceCount, err := linkDesktopMulticastRemoveCount(receiver, s)
	if err != nil {
		return nil, err
	}
	otherCount, err := linkDesktopMulticastRemoveCount(other, s)
	if err != nil {
		return nil, err
	}
	for index := sourceCount - otherCount; index >= 0; index-- {
		// The IL reloads the other object's field and recasts it EACH iteration;
		// do not replace this with the earlier branch-test array capture.
		currentOtherList, err := linkDesktopMulticastField(other, "MulticastDelegate._invocationList", s.InvocationList)
		if err != nil {
			return nil, err
		}
		currentOtherArray, err := linkDesktopMulticastIsInstance(currentOtherList, "actual isinst SZARRAY Object", s.IsObjectArray)
		if err != nil {
			return nil, err
		}
		if s.EqualInvocationLists == nil {
			return nil, linkDesktopStateObjectPending("actual MulticastDelegate.EqualInvocationLists060003C1")
		}
		equal, err := s.EqualInvocationLists(receiver, sourceArray, currentOtherArray, index, otherCount)
		if err != nil {
			return nil, err
		}
		if !equal {
			continue
		}
		if sourceCount-otherCount == 0 {
			return nil, nil
		}
		if sourceCount-otherCount == 1 {
			remainingIndex := int32(0)
			if index == 0 {
				remainingIndex = sourceCount - 1
			}
			remaining, err := linkDesktopMulticastRemoveArrayLoad(sourceArray, remainingIndex, s)
			if err != nil {
				return nil, err
			}
			return linkDesktopMulticastRemoveCastDelegate(remaining, s)
		}
		if s.DeleteFromInvocationList == nil {
			return nil, linkDesktopStateObjectPending("actual MulticastDelegate.DeleteFromInvocationList060003C0")
		}
		resultArray, err := s.DeleteFromInvocationList(receiver, sourceArray, sourceCount, index, otherCount)
		if err != nil {
			return nil, err
		}
		if s.NewMulticast3 == nil {
			return nil, linkDesktopStateObjectPending("actual MulticastDelegate.NewMulticastDelegate060003BC")
		}
		return s.NewMulticast3(receiver, resultArray, sourceCount-otherCount, true)
	}
	return receiver, nil
}

func linkDesktopMulticastRemoveCount(receiver any, s linkDesktopMulticastBodySteps) (int32, error) {
	count, err := linkDesktopMulticastField(receiver, "MulticastDelegate._invocationCount", s.InvocationCount)
	if err != nil {
		return 0, err
	}
	if s.IntPtrToI4 == nil {
		return 0, linkDesktopStateObjectPending("actual IntPtr.op_Explicit06000B79")
	}
	return s.IntPtrToI4(count)
}

func linkDesktopMulticastRemoveEquals(receiver, value any, s linkDesktopMulticastBodySteps) (bool, error) {
	if linkDesktopControlStateNull(receiver) {
		return false, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.RemoveImpl Object.Equals receiver")
	}
	if s.EqualsVirtual == nil {
		return false, linkDesktopStateObjectPending("actual Object.Equals06000003 effective virtual slot")
	}
	return s.EqualsVirtual(receiver, value)
}

func linkDesktopMulticastRemoveArrayLoad(array any, index int32, s linkDesktopMulticastBodySteps) (any, error) {
	if linkDesktopControlStateNull(array) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.RemoveImpl ldelem.ref")
	}
	if s.ArrayLoad == nil {
		return nil, linkDesktopStateObjectPending("actual MulticastDelegate.RemoveImpl ldelem.ref")
	}
	return s.ArrayLoad(array, index)
}

func linkDesktopMulticastRemoveCastDelegate(value any, s linkDesktopMulticastBodySteps) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	return linkDesktopMulticastUnary(value, "actual castclass System.Delegate", s.CastDelegate)
}
