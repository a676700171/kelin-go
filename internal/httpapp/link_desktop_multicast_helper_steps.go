package httpapp

// Operations reached by original helper bodies, not CLR fields. The native
// receiver/field/array providers must refer to the SAME storage as Body; never
// project or copy another owner map. Missing operations remain pending.
type linkDesktopMulticastHelperSteps struct {
	Body                        linkDesktopMulticastBodySteps
	ReadField                   func(receiver any, token uint32) (any, error)
	WriteField                  func(receiver any, token uint32, value any) error
	ReferenceEqual              func(left, right any) (bool, error)
	IntPtrEqual                 func(left, right any) (bool, error)
	IntPtrNotEqual              func(left, right any) (bool, error)
	IntPtrFromI4                func(int32) (any, error)
	ReadIntPtrMValue64          func(value any) (uint64, error)
	NewOverflowException        func() (thrown error, callFailure error)
	InternalAllocLike           func(receiver any) (any, error)
	GetMulticastInvoke          func(receiver any) (any, error)
	GetInvokeMethod             func(receiver any) (any, error)
	ArrayElementAddress         func(array any, index int32) (any, error)
	CompareExchangeObject       func(location, value, comparand any) (any, error)
	DelegateEqualsBase          func(receiver, value any) (bool, error)
	IsUnmanagedDirect           func(receiver any) (bool, error)
	IsUnmanagedVirtual          func(receiver any) (bool, error)
	GetUnmanagedCallSiteDirect  func(receiver any) (any, error)
	GetUnmanagedCallSiteVirtual func(receiver any) (any, error)
	InvocationListEquals        func(receiver, value any) (bool, error)
	IsDelegate                  func(any) (any, error)
}

func linkDesktopMulticastHelperRead(receiver any, token uint32, h linkDesktopMulticastHelperSteps) (any, error) {
	if linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate helper ldfld")
	}
	if h.ReadField == nil {
		return nil, linkDesktopStateObjectPending("actual shared Delegate/MulticastDelegate helper field read")
	}
	return h.ReadField(receiver, token)
}

func linkDesktopMulticastHelperWrite(receiver any, token uint32, value any, h linkDesktopMulticastHelperSteps) error {
	if linkDesktopControlStateNull(receiver) {
		return linkDesktopStateFailure("NullReferenceException", "MulticastDelegate helper stfld")
	}
	if h.WriteField == nil {
		return linkDesktopStateObjectPending("actual shared Delegate/MulticastDelegate helper field store")
	}
	return h.WriteField(receiver, token, value)
}

func linkDesktopMulticastHelperEquals(receiver, value any, h linkDesktopMulticastHelperSteps) (bool, error) {
	if linkDesktopControlStateNull(receiver) {
		return false, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate helper Object.Equals receiver")
	}
	if h.Body.EqualsVirtual == nil {
		return false, linkDesktopStateObjectPending("actual helper Object.Equals effective virtual dispatch")
	}
	return h.Body.EqualsVirtual(receiver, value)
}
