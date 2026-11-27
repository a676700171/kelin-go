package httpapp

// Framework64 IntPtr.op_Explicit06000B79 loads m_value, conv.u8, then
// SIGNED conv.ovf.i4. The original exception text remains a provider boundary.
func linkDesktopMulticastIntPtrToI4(value any, h linkDesktopMulticastHelperSteps) (int32, error) {
	if h.ReadIntPtrMValue64 == nil {
		return 0, linkDesktopStateObjectPending("actual Framework64 IntPtr.m_value0400041F load")
	}
	bits, err := h.ReadIntPtrMValue64(value)
	if err != nil {
		return 0, err
	}
	signed := int64(bits)
	if signed >= -2147483648 && signed <= 2147483647 {
		return int32(signed), nil
	}
	if h.NewOverflowException == nil {
		return 0, linkDesktopStateObjectPending("actual conv.ovf.i4 OverflowException")
	}
	thrown, err := h.NewOverflowException()
	if err != nil {
		return 0, err
	}
	if linkDesktopControlStateNull(thrown) {
		return 0, linkDesktopStateFailure("NullReferenceException", "conv.ovf.i4 exception provider returned null")
	}
	return 0, thrown
}

// Fresh field slots are constructed from the SAME ReadField operation used by
// all helpers. Existing body field/helper providers are never replaced. The
// caller still supplies actual type/native/array/Object.Equals operations;
// EqualsVirtual is NOT unconditionally redirected to MulticastDelegate.Equals.
func bindLinkDesktopMulticastHelperBodies(h linkDesktopMulticastHelperSteps) (linkDesktopMulticastBodySteps, error) {
	b := h.Body
	if b.InvocationList != nil || b.InvocationCount != nil || b.IntPtrToI4 != nil ||
		b.TrySetSlot != nil || b.NewMulticast2 != nil || b.NewMulticast3 != nil ||
		b.DeleteFromInvocationList != nil || b.EqualInvocationLists != nil {
		return linkDesktopMulticastBodySteps{}, linkDesktopStateObjectPending("fresh shared MulticastDelegate field/helper slots")
	}
	if h.ReadField == nil || h.WriteField == nil {
		return linkDesktopMulticastBodySteps{}, linkDesktopStateObjectPending("same actual Delegate/MulticastDelegate read/write field host")
	}
	b.InvocationList = func(receiver any) (any, error) {
		return linkDesktopMulticastHelperRead(receiver, 0x04000116, h)
	}
	b.InvocationCount = func(receiver any) (any, error) {
		return linkDesktopMulticastHelperRead(receiver, 0x04000117, h)
	}
	b.IntPtrToI4 = func(value any) (int32, error) { return linkDesktopMulticastIntPtrToI4(value, h) }
	b.TrySetSlot = func(receiver, array any, index int32, value any) (bool, error) {
		return linkDesktopMulticastTrySetSlot(receiver, array, index, value, h)
	}
	b.NewMulticast2 = func(receiver, array any, count int32) (any, error) {
		return linkDesktopMulticastNew2(receiver, array, count, h)
	}
	b.NewMulticast3 = func(receiver, array any, count int32, flag bool) (any, error) {
		return linkDesktopMulticastNew3(receiver, array, count, flag, h)
	}
	b.DeleteFromInvocationList = func(receiver, array any, count, index, removeCount int32) (any, error) {
		return linkDesktopMulticastDeleteList(receiver, array, count, index, removeCount, h)
	}
	b.EqualInvocationLists = func(receiver, left, right any, index, count int32) (bool, error) {
		return linkDesktopMulticastEqualLists(receiver, left, right, index, count, h)
	}
	h.Body = b
	return b, nil
}
