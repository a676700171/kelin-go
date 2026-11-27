package httpapp

// Original TrySetSlot060003BB. Each array reload and field read remains at
// its saved IL point; CAS/native pointer/reference operations are providers.
func linkDesktopMulticastTrySetSlot(receiver, array any, index int32, value any, h linkDesktopMulticastHelperSteps) (bool, error) {
	first, err := linkDesktopMulticastAllocationArrayLoad(array, index, h)
	if err != nil {
		return false, err
	}
	if linkDesktopControlStateNull(first) {
		location, err := linkDesktopMulticastAllocationElementAddress(array, index, h)
		if err != nil {
			return false, err
		}
		if h.CompareExchangeObject == nil {
			return false, linkDesktopStateObjectPending("actual Interlocked.CompareExchange0600126A(Object&,Object,Object)")
		}
		previous, err := h.CompareExchangeObject(location, value, nil)
		if err != nil {
			return false, err
		}
		if linkDesktopControlStateNull(previous) {
			return true, nil
		}
	}
	second, err := linkDesktopMulticastAllocationArrayLoad(array, index, h)
	if err != nil {
		return false, err
	}
	if linkDesktopControlStateNull(second) {
		return false, nil
	}
	desired, err := linkDesktopMulticastAllocationCast(value, h)
	if err != nil {
		return false, err
	}
	third, err := linkDesktopMulticastAllocationArrayLoad(array, index, h)
	if err != nil {
		return false, err
	}
	slot, err := linkDesktopMulticastAllocationCast(third, h)
	if err != nil {
		return false, err
	}
	slotMethod, err := linkDesktopMulticastHelperRead(slot, 0x0400010B, h)
	if err != nil {
		return false, err
	}
	desiredMethod, err := linkDesktopMulticastHelperRead(desired, 0x0400010B, h)
	if err != nil {
		return false, err
	}
	if h.IntPtrEqual == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.op_Equality06000B7B")
	}
	equal, err := h.IntPtrEqual(slotMethod, desiredMethod)
	if err != nil || !equal {
		return false, err
	}
	slotTarget, err := linkDesktopMulticastHelperRead(slot, 0x04000109, h)
	if err != nil {
		return false, err
	}
	desiredTarget, err := linkDesktopMulticastHelperRead(desired, 0x04000109, h)
	if err != nil {
		return false, err
	}
	if h.ReferenceEqual == nil {
		return false, linkDesktopStateObjectPending("actual TrySetSlot target object reference comparison")
	}
	equal, err = h.ReferenceEqual(slotTarget, desiredTarget)
	if err != nil || !equal {
		return false, err
	}
	slotAux, err := linkDesktopMulticastHelperRead(slot, 0x0400010C, h)
	if err != nil {
		return false, err
	}
	desiredAux, err := linkDesktopMulticastHelperRead(desired, 0x0400010C, h)
	if err != nil {
		return false, err
	}
	// The same provider was already required at the first IntPtr comparison.
	equal, err = h.IntPtrEqual(slotAux, desiredAux)
	if err != nil || !equal {
		return false, err
	}
	return true, nil
}

// Original NewMulticastDelegate060003BC. A native value is computed before
// its store receiver is checked; earlier allocation/stores are never undone.
func linkDesktopMulticastNew3(receiver, array any, count int32, flag bool, h linkDesktopMulticastHelperSteps) (any, error) {
	if h.InternalAllocLike == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.InternalAllocLike060003AB")
	}
	created, err := h.InternalAllocLike(receiver)
	if err != nil {
		return nil, err
	}
	if flag {
		method, err := linkDesktopMulticastHelperRead(receiver, 0x0400010B, h)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastHelperWrite(created, 0x0400010B, method, h); err != nil {
			return nil, err
		}
		aux, err := linkDesktopMulticastHelperRead(receiver, 0x0400010C, h)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastHelperWrite(created, 0x0400010C, aux, h); err != nil {
			return nil, err
		}
	} else {
		if h.GetMulticastInvoke == nil {
			return nil, linkDesktopStateObjectPending("actual Delegate.GetMulticastInvoke060003AE")
		}
		method, err := h.GetMulticastInvoke(receiver)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastHelperWrite(created, 0x0400010B, method, h); err != nil {
			return nil, err
		}
		if h.GetInvokeMethod == nil {
			return nil, linkDesktopStateObjectPending("actual Delegate.GetInvokeMethod060003AF")
		}
		aux, err := h.GetInvokeMethod(receiver)
		if err != nil {
			return nil, err
		}
		if err := linkDesktopMulticastHelperWrite(created, 0x0400010C, aux, h); err != nil {
			return nil, err
		}
	}
	if err := linkDesktopMulticastHelperWrite(created, 0x04000109, created, h); err != nil {
		return nil, err
	}
	if err := linkDesktopMulticastHelperWrite(created, 0x04000116, array, h); err != nil {
		return nil, err
	}
	if h.IntPtrFromI4 == nil {
		return nil, linkDesktopStateObjectPending("actual IntPtr.op_Explicit06000B75(Int32)")
	}
	nativeCount, err := h.IntPtrFromI4(count)
	if err != nil {
		return nil, err
	}
	if err := linkDesktopMulticastHelperWrite(created, 0x04000117, nativeCount, h); err != nil {
		return nil, err
	}
	return created, nil
}

func linkDesktopMulticastNew2(receiver, array any, count int32, h linkDesktopMulticastHelperSteps) (any, error) {
	return linkDesktopMulticastNew3(receiver, array, count, false, h)
}

func linkDesktopMulticastAllocationArrayLoad(array any, index int32, h linkDesktopMulticastHelperSteps) (any, error) {
	if linkDesktopControlStateNull(array) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.TrySetSlot ldelem.ref")
	}
	if h.Body.ArrayLoad == nil {
		return nil, linkDesktopStateObjectPending("actual TrySetSlot Object[] ldelem.ref")
	}
	return h.Body.ArrayLoad(array, index)
}

func linkDesktopMulticastAllocationElementAddress(array any, index int32, h linkDesktopMulticastHelperSteps) (any, error) {
	if linkDesktopControlStateNull(array) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.TrySetSlot ldelema Object")
	}
	if h.ArrayElementAddress == nil {
		return nil, linkDesktopStateObjectPending("actual TrySetSlot Object[] managed element address")
	}
	return h.ArrayElementAddress(array, index)
}

func linkDesktopMulticastAllocationCast(value any, h linkDesktopMulticastHelperSteps) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	return linkDesktopMulticastUnary(value, "actual castclass MulticastDelegate0200003E", h.Body.CastMulticast)
}
