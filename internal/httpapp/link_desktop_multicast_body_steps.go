package httpapp

import "kelin-go/internal/legacy"

// External execution operations reached by actual MulticastDelegate bodies
// 060003BF/060003C2. They are not CLR fields or native delegate implementations.
type linkDesktopMulticastBodySteps struct {
	InternalEqualTypes       func(receiver, value any) (bool, error)
	GetResourceString        func(legacy.Text) (legacy.Text, error)
	NewArgumentException     func(legacy.Text) (thrown error, callFailure error)
	CastMulticast            func(any) (any, error)
	IsMulticast              func(any) (any, error)
	CastDelegate             func(any) (any, error)
	InvocationList           func(receiver any) (any, error)
	InvocationCount          func(receiver any) (any, error)
	IsObjectArray            func(any) (any, error)
	IntPtrToI4               func(any) (int32, error)
	NewObjectArray           func(int32) (any, error)
	ArrayLength              func(any) (int32, error)
	ArrayLoad                func(array any, index int32) (any, error)
	ArrayStore               func(array any, index int32, value any) error
	TrySetSlot               func(receiver, array any, index int32, value any) (bool, error)
	NewMulticast2            func(receiver, array any, count int32) (any, error)
	NewMulticast3            func(receiver, array any, count int32, thisIsMulticast bool) (any, error)
	EqualsVirtual            func(receiver, value any) (bool, error)
	DeleteFromInvocationList func(receiver, array any, count, index, removeCount int32) (any, error)
	EqualInvocationLists     func(receiver, left, right any, index, count int32) (bool, error)
}

func linkDesktopMulticastUnary(value any, operation string, call func(any) (any, error)) (any, error) {
	if call == nil {
		return nil, linkDesktopStateObjectPending(operation)
	}
	return call(value)
}

func linkDesktopMulticastIsInstance(value any, operation string, call func(any) (any, error)) (any, error) {
	if linkDesktopControlStateNull(value) {
		return nil, nil
	}
	return linkDesktopMulticastUnary(value, operation, call)
}

func linkDesktopMulticastField(receiver any, operation string, call func(any) (any, error)) (any, error) {
	if linkDesktopControlStateNull(receiver) {
		return nil, linkDesktopStateFailure("NullReferenceException", operation)
	}
	return linkDesktopMulticastUnary(receiver, operation, call)
}

func linkDesktopMulticastTypeMismatch(s linkDesktopMulticastBodySteps) (any, error) {
	if s.GetResourceString == nil {
		return nil, linkDesktopStateObjectPending("actual Environment.GetResourceString06000A99")
	}
	text, err := s.GetResourceString(legacy.TextFromString("Arg_DlgtTypeMis"))
	if err != nil {
		return nil, err
	}
	if s.NewArgumentException == nil {
		return nil, linkDesktopStateObjectPending("actual ArgumentException.ctor06000649")
	}
	thrown, err := s.NewArgumentException(text)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(thrown) {
		return nil, linkDesktopStateFailure("NullReferenceException", "MulticastDelegate.CombineImpl throw null")
	}
	return nil, thrown
}
