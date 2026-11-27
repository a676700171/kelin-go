package httpapp

// Original B75 constructs IntPtr through B6A; the constructor remains an
// explicit provider rather than an inferred signed cast or bit assignment.
func linkDesktopMulticastCalleeIntPtrFromI4(value int32, c linkDesktopMulticastCalleeSteps) (any, error) {
	if c.IntPtrCtorFromI4 == nil {
		return nil, linkDesktopStateObjectPending("actual IntPtr.ctor06000B6A(Int32) newobj")
	}
	return c.IntPtrCtorFromI4(value)
}

// Original B7B loads the left m_value before the right m_value, then ceq.
// IntPtr is a value type; its field provider handles actual value storage.
func linkDesktopMulticastCalleeIntPtrEqual(left, right any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	if c.Helper.ReadIntPtrMValue64 == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.m_value0400041F value field load")
	}
	leftBits, err := c.Helper.ReadIntPtrMValue64(left)
	if err != nil {
		return false, err
	}
	rightBits, err := c.Helper.ReadIntPtrMValue64(right)
	if err != nil {
		return false, err
	}
	return leftBits == rightBits, nil
}

// Original B7C performs its own two loads and ceq/ceq-zero, not a recursive
// call to an equality provider whose dispatch or read order could differ.
func linkDesktopMulticastCalleeIntPtrNotEqual(left, right any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	if c.Helper.ReadIntPtrMValue64 == nil {
		return false, linkDesktopStateObjectPending("actual IntPtr.m_value0400041F value field load")
	}
	leftBits, err := c.Helper.ReadIntPtrMValue64(left)
	if err != nil {
		return false, err
	}
	rightBits, err := c.Helper.ReadIntPtrMValue64(right)
	if err != nil {
		return false, err
	}
	return !(leftBits == rightBits), nil
}
