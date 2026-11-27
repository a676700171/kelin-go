package httpapp

// Actual callee6 reaches new constructor/address/native-handle operations.
// Helper must use the same read/write field storage throughout this assembly.
// A managed field address is NOT a copied IntPtr value or projected owner map.
// This contract cannot qualify external address storage by callback identity;
// the production field host must establish that association before Page use.
type linkDesktopMulticastCalleeSteps struct {
	Helper                          linkDesktopMulticastHelperSteps
	IntPtrCtorFromI4                func(int32) (any, error)
	IntPtrFieldAddress              func(receiver any, token uint32) (any, error)
	IntPtrIsNull                    func(address any) (bool, error)
	FindMethodHandleDirect          func(receiver any) (any, error)
	FindMethodHandleVirtual         func(receiver any) (any, error)
	RuntimeMethodHandleLocalAddress func(value any) (any, error)
	RuntimeMethodHandleEquals       func(address, value any) (bool, error)
}

func linkDesktopMulticastCalleeFieldAddress(receiver any, token uint32, c linkDesktopMulticastCalleeSteps) (any, error) {
	if linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Delegate.Equals ldflda IntPtr")
	}
	if c.IntPtrFieldAddress == nil {
		return nil, linkDesktopStateObjectPending("same actual Delegate IntPtr field managed address")
	}
	return c.IntPtrFieldAddress(receiver, token)
}

func linkDesktopMulticastCalleeAuxIsNull(receiver any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	address, err := linkDesktopMulticastCalleeFieldAddress(receiver, 0x0400010C, c)
	if err != nil {
		return false, err
	}
	if c.IntPtrIsNull == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.IsNull06000B69 by managed field address")
	}
	return c.IntPtrIsNull(address)
}

func linkDesktopMulticastCalleeFindHandle(receiver any, virtual bool, c linkDesktopMulticastCalleeSteps) (any, error) {
	if virtual && linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Delegate.FindMethodHandle callvirt receiver")
	}
	call := c.FindMethodHandleDirect
	if virtual {
		call = c.FindMethodHandleVirtual
	}
	if call == nil {
		return nil, linkDesktopStateObjectPending("actual Delegate.FindMethodHandle060003B0 distinct direct/callvirt native boundary")
	}
	return call(receiver)
}

// Fresh captured callee slots; leaves every unrelated type/native/Object.Equals
// provider unchanged. New helper/Body field wiring is performed separately.
func bindLinkDesktopMulticastCalleeBodies(c linkDesktopMulticastCalleeSteps) (linkDesktopMulticastHelperSteps, error) {
	h := c.Helper
	if h.DelegateEqualsBase != nil || h.IsUnmanagedDirect != nil || h.IsUnmanagedVirtual != nil ||
		h.InvocationListEquals != nil || h.IntPtrFromI4 != nil || h.IntPtrEqual != nil || h.IntPtrNotEqual != nil {
		return linkDesktopMulticastHelperSteps{}, linkDesktopStateObjectPending("fresh actual MulticastDelegate callee slots")
	}
	h.IntPtrFromI4 = func(value int32) (any, error) { return linkDesktopMulticastCalleeIntPtrFromI4(value, c) }
	h.IntPtrEqual = func(left, right any) (bool, error) { return linkDesktopMulticastCalleeIntPtrEqual(left, right, c) }
	h.IntPtrNotEqual = func(left, right any) (bool, error) { return linkDesktopMulticastCalleeIntPtrNotEqual(left, right, c) }
	h.DelegateEqualsBase = func(receiver, value any) (bool, error) {
		return linkDesktopMulticastCalleeDelegateEquals(receiver, value, c)
	}
	h.IsUnmanagedDirect = func(receiver any) (bool, error) { return linkDesktopMulticastCalleeIsUnmanaged(receiver, c) }
	h.IsUnmanagedVirtual = func(receiver any) (bool, error) {
		if linkDesktopControlStateNull(receiver) {
			return false, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.IsUnmanagedFunctionPtr callvirt receiver")
		}
		return linkDesktopMulticastCalleeIsUnmanaged(receiver, c)
	}
	h.InvocationListEquals = func(receiver, value any) (bool, error) {
		return linkDesktopMulticastCalleeInvocationListEquals(receiver, value, c)
	}
	c.Helper = h
	return h, nil
}
