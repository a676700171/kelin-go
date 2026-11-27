package httpapp

// A new concrete Go field holder, not a projection of an existing Delegate
// owner map. Original native allocation/type/constructor/Invoke are separate
// pending boundaries; this holder alone does not qualify those operations.
type linkDesktopMulticastDelegateFields struct {
	target          any
	methodBase      any
	methodPtr       linkDesktopMulticastIntPtrValue
	methodPtrAux    linkDesktopMulticastIntPtrValue
	invocationList  any
	invocationCount linkDesktopMulticastIntPtrValue
}

func linkDesktopMulticastValueDelegateFields(receiver any) (*linkDesktopMulticastDelegateFields, error) {
	if linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Delegate concrete field receiver")
	}
	fields, ok := receiver.(*linkDesktopMulticastDelegateFields)
	if !ok {
		return nil, linkDesktopStateObjectPending("same concrete Delegate/MulticastDelegate field holder")
	}
	return fields, nil
}

func linkDesktopMulticastValueReadField(receiver any, token uint32) (any, error) {
	f, err := linkDesktopMulticastValueDelegateFields(receiver)
	if err != nil {
		return nil, err
	}
	switch token {
	case 0x04000109:
		return f.target, nil
	case 0x0400010A:
		return f.methodBase, nil
	case 0x0400010B:
		return f.methodPtr, nil
	case 0x0400010C:
		return f.methodPtrAux, nil
	case 0x04000116:
		return f.invocationList, nil
	case 0x04000117:
		return f.invocationCount, nil
	default:
		return nil, linkDesktopStateObjectPending("captured concrete Delegate field token")
	}
}

func linkDesktopMulticastValueWriteField(receiver any, token uint32, value any) error {
	f, err := linkDesktopMulticastValueDelegateFields(receiver)
	if err != nil {
		return err
	}
	switch token {
	case 0x04000109:
		f.target = value
	case 0x0400010A:
		f.methodBase = value
	case 0x04000116:
		f.invocationList = value
	case 0x0400010B, 0x0400010C, 0x04000117:
		v, ok := value.(linkDesktopMulticastIntPtrValue)
		if !ok {
			return linkDesktopStateObjectPending("typed IntPtr value at Delegate stfld")
		}
		switch token {
		case 0x0400010B:
			f.methodPtr = v
		case 0x0400010C:
			f.methodPtrAux = v
		case 0x04000117:
			f.invocationCount = v
		}
	default:
		return linkDesktopStateObjectPending("captured concrete Delegate field token")
	}
	return nil
}

func linkDesktopMulticastValueFieldAddress(receiver any, token uint32) (any, error) {
	f, err := linkDesktopMulticastValueDelegateFields(receiver)
	if err != nil {
		return nil, err
	}
	switch token {
	case 0x0400010B:
		return linkDesktopMulticastIntPtrAddress{value: &f.methodPtr}, nil
	case 0x0400010C:
		return linkDesktopMulticastIntPtrAddress{value: &f.methodPtrAux}, nil
	case 0x04000117:
		return linkDesktopMulticastIntPtrAddress{value: &f.invocationCount}, nil
	default:
		return nil, linkDesktopStateObjectPending("captured IntPtr Delegate managed field address token")
	}
}

// Fresh binding makes field values and addresses inseparable by construction.
// It does not override an existing field host or import its split storage.
func bindLinkDesktopMulticastValueFieldHost(c linkDesktopMulticastCalleeSteps) (linkDesktopMulticastCalleeSteps, error) {
	if c.Helper.ReadField != nil || c.Helper.WriteField != nil || c.Helper.ReadIntPtrMValue64 != nil ||
		c.IntPtrCtorFromI4 != nil || c.IntPtrFieldAddress != nil || c.IntPtrIsNull != nil ||
		c.RuntimeMethodHandleLocalAddress != nil || c.RuntimeMethodHandleEquals != nil {
		return linkDesktopMulticastCalleeSteps{}, linkDesktopStateObjectPending("fresh concrete Delegate value/field/address slots")
	}
	c.Helper.ReadField = linkDesktopMulticastValueReadField
	c.Helper.WriteField = linkDesktopMulticastValueWriteField
	c.Helper.ReadIntPtrMValue64 = linkDesktopMulticastValueIntPtrBits
	c.IntPtrCtorFromI4 = linkDesktopMulticastValueIntPtrFromI4
	c.IntPtrFieldAddress = linkDesktopMulticastValueFieldAddress
	c.IntPtrIsNull = linkDesktopMulticastValueIntPtrIsNull
	c.RuntimeMethodHandleLocalAddress = linkDesktopMulticastValueHandleLocalAddress
	c.RuntimeMethodHandleEquals = func(address, value any) (bool, error) {
		return linkDesktopMulticastValueHandleEquals(address, value, c)
	}
	return c, nil
}
