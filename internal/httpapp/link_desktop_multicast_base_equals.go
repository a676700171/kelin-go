package httpapp

// Original Delegate.Equals0600038C. Every field reload and operand is evaluated
// at its saved IL position; managed addresses and native handle calls are leaves.
func linkDesktopMulticastCalleeDelegateEquals(receiver, value any, c linkDesktopMulticastCalleeSteps) (bool, error) {
	h := c.Helper
	if linkDesktopControlStateNull(value) {
		return false, nil
	}
	if h.Body.InternalEqualTypes == nil {
		return false, linkDesktopStateObjectPending("actual Delegate.InternalEqualTypes060003AC")
	}
	equalTypes, err := h.Body.InternalEqualTypes(receiver, value)
	if err != nil || !equalTypes {
		return false, err
	}
	other, err := linkDesktopMulticastUnary(value, "actual castclass Delegate0200003C", h.Body.CastDelegate)
	if err != nil {
		return false, err
	}
	referenceEqual := func(left, right any) (bool, error) {
		if h.ReferenceEqual == nil {
			return false, linkDesktopStateObjectPending("actual Delegate.Equals target object reference comparison")
		}
		return h.ReferenceEqual(left, right)
	}
	pointerEqual := func(left, right any) (bool, error) {
		if h.IntPtrEqual == nil {
			return false, linkDesktopStateObjectPending("actual IntPtr.op_Equality06000B7B")
		}
		return h.IntPtrEqual(left, right)
	}
	leftTarget, err := linkDesktopMulticastHelperRead(receiver, 0x04000109, h)
	if err != nil {
		return false, err
	}
	rightTarget, err := linkDesktopMulticastHelperRead(other, 0x04000109, h)
	if err != nil {
		return false, err
	}
	equal, err := referenceEqual(leftTarget, rightTarget)
	if err != nil {
		return false, err
	}
	if equal {
		leftPointer, err := linkDesktopMulticastHelperRead(receiver, 0x0400010B, h)
		if err != nil {
			return false, err
		}
		rightPointer, err := linkDesktopMulticastHelperRead(other, 0x0400010B, h)
		if err != nil {
			return false, err
		}
		equal, err := pointerEqual(leftPointer, rightPointer)
		if err != nil {
			return false, err
		}
		if equal {
			leftAux, err := linkDesktopMulticastHelperRead(receiver, 0x0400010C, h)
			if err != nil {
				return false, err
			}
			rightAux, err := linkDesktopMulticastHelperRead(other, 0x0400010C, h)
			if err != nil {
				return false, err
			}
			equal, err := pointerEqual(leftAux, rightAux)
			if err != nil {
				return false, err
			}
			if equal {
				return true, nil
			}
		}
	}

	// IsNull receives each actual field address, not the preceding loaded value.
	leftAuxNull, err := linkDesktopMulticastCalleeAuxIsNull(receiver, c)
	if err != nil {
		return false, err
	}
	if leftAuxNull {
		rightAuxNull, err := linkDesktopMulticastCalleeAuxIsNull(other, c)
		if err != nil || !rightAuxNull {
			return false, err
		}
		leftTarget, err := linkDesktopMulticastHelperRead(receiver, 0x04000109, h)
		if err != nil {
			return false, err
		}
		rightTarget, err := linkDesktopMulticastHelperRead(other, 0x04000109, h)
		if err != nil {
			return false, err
		}
		equal, err := referenceEqual(leftTarget, rightTarget)
		if err != nil || !equal {
			return false, err
		}
	} else {
		rightAuxNull, err := linkDesktopMulticastCalleeAuxIsNull(other, c)
		if err != nil || rightAuxNull {
			return false, err
		}
		leftAux, err := linkDesktopMulticastHelperRead(receiver, 0x0400010C, h)
		if err != nil {
			return false, err
		}
		rightAux, err := linkDesktopMulticastHelperRead(other, 0x0400010C, h)
		if err != nil {
			return false, err
		}
		equal, err := pointerEqual(leftAux, rightAux)
		if err != nil {
			return false, err
		}
		if equal {
			return true, nil
		}
	}

	leftBase, err := linkDesktopMulticastHelperRead(receiver, 0x0400010A, h)
	if err != nil {
		return false, err
	}
	if !linkDesktopControlStateNull(leftBase) {
		rightBase, err := linkDesktopMulticastHelperRead(other, 0x0400010A, h)
		if err != nil {
			return false, err
		}
		if !linkDesktopControlStateNull(rightBase) {
			// Branch-test values are not retained by the original Object.Equals
			// operands. The right reload precedes a possibly null left callvirt.
			leftBase, err := linkDesktopMulticastHelperRead(receiver, 0x0400010A, h)
			if err != nil {
				return false, err
			}
			rightBase, err := linkDesktopMulticastHelperRead(other, 0x0400010A, h)
			if err != nil {
				return false, err
			}
			return linkDesktopMulticastHelperEquals(leftBase, rightBase, h)
		}
	}

	leftHandle, err := linkDesktopMulticastCalleeFindHandle(receiver, false, c)
	if err != nil {
		return false, err
	}
	if c.RuntimeMethodHandleLocalAddress == nil {
		return false, linkDesktopStateObjectPending("actual RuntimeMethodHandle local managed address at ldloca.s")
	}
	address, err := c.RuntimeMethodHandleLocalAddress(leftHandle)
	if err != nil {
		return false, err
	}
	rightHandle, err := linkDesktopMulticastCalleeFindHandle(other, true, c)
	if err != nil {
		return false, err
	}
	if c.RuntimeMethodHandleEquals == nil {
		return false, linkDesktopStateObjectPending("actual RuntimeMethodHandle.Equals06000F49(RuntimeMethodHandle local&,value)")
	}
	return c.RuntimeMethodHandleEquals(address, rightHandle)
}
