package httpapp

// Framework64 values are copied by ldfld/stfld. Managed addresses below point
// to their storage; neither an address nor a pointer identity is a value.
type linkDesktopMulticastIntPtrValue struct {
	mValue uint64
}

type linkDesktopMulticastIntPtrAddress struct {
	value *linkDesktopMulticastIntPtrValue
}

type linkDesktopMulticastRuntimeMethodHandleValue struct {
	mPtr linkDesktopMulticastIntPtrValue
}

type linkDesktopMulticastRuntimeMethodHandleAddress struct {
	value *linkDesktopMulticastRuntimeMethodHandleValue
}

func linkDesktopMulticastValueIntPtrBits(value any) (uint64, error) {
	v, ok := value.(linkDesktopMulticastIntPtrValue)
	if !ok {
		return 0, linkDesktopStateObjectPending("typed Framework64 IntPtr value m_value0400041F")
	}
	return v.mValue, nil
}

// B6A: conv.i8 sign-extends the I4 before conv.u stores the native-width bits.
func linkDesktopMulticastValueIntPtrCtor(address linkDesktopMulticastIntPtrAddress, value int32) error {
	bits := uint64(int64(value))
	if address.value == nil {
		return linkDesktopStateFailure("NullReferenceException", "IntPtr.ctor stfld m_value0400041F")
	}
	address.value.mValue = bits
	return nil
}

func linkDesktopMulticastValueIntPtrFromI4(value int32) (any, error) {
	var local linkDesktopMulticastIntPtrValue
	if err := linkDesktopMulticastValueIntPtrCtor(linkDesktopMulticastIntPtrAddress{value: &local}, value); err != nil {
		return nil, err
	}
	return local, nil
}

// B69 must read through the current address, not through an earlier value copy.
func linkDesktopMulticastValueIntPtrIsNull(address any) (bool, error) {
	a, ok := address.(linkDesktopMulticastIntPtrAddress)
	if !ok {
		return false, linkDesktopStateObjectPending("typed IntPtr managed receiver address")
	}
	if a.value == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "IntPtr.IsNull ldfld m_value0400041F")
	}
	return a.value.mValue == uint64(0), nil
}

func linkDesktopMulticastValueHandleLocalAddress(value any) (any, error) {
	v, ok := value.(linkDesktopMulticastRuntimeMethodHandleValue)
	if !ok {
		return nil, linkDesktopStateObjectPending("typed RuntimeMethodHandle value at local store")
	}
	// ldloca points to a distinct local containing a COPY of the returned value.
	return linkDesktopMulticastRuntimeMethodHandleAddress{value: &v}, nil
}

// F49 loads right argument m_ptr before left receiver m_ptr and calls B7B in
// that same (right,left) order. It is not handle identity/closure equality.
func linkDesktopMulticastValueHandleEquals(address, value any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	right, ok := value.(linkDesktopMulticastRuntimeMethodHandleValue)
	if !ok {
		return false, linkDesktopStateObjectPending("typed RuntimeMethodHandle right argument m_ptr0400053A")
	}
	rightPtr := right.mPtr
	left, ok := address.(linkDesktopMulticastRuntimeMethodHandleAddress)
	if !ok {
		return false, linkDesktopStateObjectPending("typed RuntimeMethodHandle left managed receiver address")
	}
	if left.value == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "RuntimeMethodHandle.Equals ldfld m_ptr0400053A")
	}
	leftPtr := left.value.mPtr
	return linkDesktopMulticastCalleeIntPtrEqual(rightPtr, leftPtr, c)
}
