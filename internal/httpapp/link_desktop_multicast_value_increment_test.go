package httpapp

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// These tests use the new concrete Go value/field/address storage. External
// type, reference, native and tracing callbacks are explicitly SYNTHETIC;
// they do not qualify original CLR allocation, delegate Invoke or Page/HTTP.

func TestAddUserMulticastValueIncrementSignedCtor(t *testing.T) {
	cases := []struct {
		input int32
		bits  uint64
	}{
		{0, 0}, {-1, 0xFFFFFFFFFFFFFFFF},
		{-2147483648, 0xFFFFFFFF80000000}, {2147483647, 0x7FFFFFFF},
	}
	local := linkDesktopMulticastIntPtrValue{mValue: 99}
	for _, tc := range cases {
		v, err := linkDesktopMulticastValueIntPtrFromI4(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		bits, err := linkDesktopMulticastValueIntPtrBits(v)
		if err != nil || bits != tc.bits {
			t.Fatalf("newobj(%d): bits=%x err=%v, want %x", tc.input, bits, err, tc.bits)
		}
		if err := linkDesktopMulticastValueIntPtrCtor(linkDesktopMulticastIntPtrAddress{value: &local}, tc.input); err != nil || local.mValue != tc.bits {
			t.Fatalf("ctor(%d): local=%x err=%v", tc.input, local.mValue, err)
		}
	}
	if err := linkDesktopMulticastValueIntPtrCtor(linkDesktopMulticastIntPtrAddress{}, -1); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
		t.Fatalf("nil ctor storage: %v", err)
	}
}

func TestAddUserMulticastValueIncrementSameFieldAddress(t *testing.T) {
	f := &linkDesktopMulticastDelegateFields{}
	for _, token := range []uint32{0x0400010B, 0x0400010C, 0x04000117} {
		if err := linkDesktopMulticastValueWriteField(f, token, linkDesktopMulticastIntPtrValue{mValue: 9}); err != nil {
			t.Fatal(err)
		}
		old, err := linkDesktopMulticastValueReadField(f, token)
		if err != nil {
			t.Fatal(err)
		}
		address, err := linkDesktopMulticastValueFieldAddress(f, token)
		if err != nil {
			t.Fatal(err)
		}
		again, err := linkDesktopMulticastValueFieldAddress(f, token)
		if err != nil || address.(linkDesktopMulticastIntPtrAddress).value != again.(linkDesktopMulticastIntPtrAddress).value {
			t.Fatalf("two addresses do not refer to the same token %x: %v", token, err)
		}
		if err := linkDesktopMulticastValueWriteField(f, token, linkDesktopMulticastIntPtrValue{mValue: 17}); err != nil {
			t.Fatal(err)
		}
		bits, err := linkDesktopMulticastValueIntPtrBits(old)
		if err != nil || bits != 9 || address.(linkDesktopMulticastIntPtrAddress).value.mValue != 17 {
			t.Fatalf("ldfld value copy/ldflda storage differ for %x: bits=%x err=%v", token, bits, err)
		}
		if null, err := linkDesktopMulticastValueIntPtrIsNull(address); err != nil || null {
			t.Fatalf("address did not observe stfld for %x: null=%v err=%v", token, null, err)
		}
		if err := linkDesktopMulticastValueIntPtrCtor(address.(linkDesktopMulticastIntPtrAddress), 0); err != nil {
			t.Fatal(err)
		}
		current, err := linkDesktopMulticastValueReadField(f, token)
		if err != nil || current.(linkDesktopMulticastIntPtrValue).mValue != 0 {
			t.Fatalf("address ctor did not update ReadField for %x: %v", token, err)
		}
		if null, err := linkDesktopMulticastValueIntPtrIsNull(address); err != nil || !null {
			t.Fatalf("IsNull did not reload current field %x: null=%v err=%v", token, null, err)
		}
	}
}

func TestAddUserMulticastValueIncrementHandleCopyAndOrder(t *testing.T) {
	original := linkDesktopMulticastRuntimeMethodHandleValue{mPtr: linkDesktopMulticastIntPtrValue{mValue: 101}}
	one, err := linkDesktopMulticastValueHandleLocalAddress(original)
	if err != nil {
		t.Fatal(err)
	}
	two, err := linkDesktopMulticastValueHandleLocalAddress(original)
	if err != nil {
		t.Fatal(err)
	}
	a := one.(linkDesktopMulticastRuntimeMethodHandleAddress)
	b := two.(linkDesktopMulticastRuntimeMethodHandleAddress)
	original.mPtr.mValue = 999
	if a.value == b.value || a.value == &original || a.value.mPtr.mValue != 101 || b.value.mPtr.mValue != 101 {
		t.Fatal("ldloca must reference independent local value copies")
	}
	a.value.mPtr.mValue = 102
	if b.value.mPtr.mValue != 101 || original.mPtr.mValue != 999 {
		t.Fatal("local address mutation escaped to another local/source value")
	}
	var loads []uint64
	c := linkDesktopMulticastCalleeSteps{}
	// SYNTHETIC read tracing observes B7B operands; it is not native storage.
	c.Helper.ReadIntPtrMValue64 = func(v any) (uint64, error) {
		bits, err := linkDesktopMulticastValueIntPtrBits(v)
		loads = append(loads, bits)
		return bits, err
	}
	right := linkDesktopMulticastRuntimeMethodHandleValue{mPtr: linkDesktopMulticastIntPtrValue{mValue: 101}}
	equal, err := linkDesktopMulticastValueHandleEquals(a, right, c)
	if err != nil || equal || !slices.Equal(loads, []uint64{101, 102}) {
		t.Fatalf("F49 B7B(right,left): equal=%v loads=%v err=%v", equal, loads, err)
	}
	loads = nil
	right.mPtr.mValue = 102
	equal, err = linkDesktopMulticastValueHandleEquals(a, right, c)
	if err != nil || !equal || !slices.Equal(loads, []uint64{102, 102}) {
		t.Fatalf("equal handles still require two value loads: equal=%v loads=%v err=%v", equal, loads, err)
	}
	loads = nil
	_, err = linkDesktopMulticastValueHandleEquals(linkDesktopMulticastRuntimeMethodHandleAddress{}, "invalid right", c)
	if err == nil || !strings.Contains(err.Error(), "right argument") || strings.Contains(err.Error(), "NullReferenceException") || len(loads) != 0 {
		t.Fatalf("invalid right must fail before nil left receiver load: err=%v loads=%v", err, loads)
	}
	_, err = linkDesktopMulticastValueHandleEquals(linkDesktopMulticastRuntimeMethodHandleAddress{}, right, c)
	if err == nil || !strings.Contains(err.Error(), "NullReferenceException") || len(loads) != 0 {
		t.Fatalf("valid right/nil left must fail before B7B: err=%v loads=%v", err, loads)
	}
}

func TestAddUserMulticastValueIncrementFreshBinder(t *testing.T) {
	occupied := []func(*linkDesktopMulticastCalleeSteps){
		func(c *linkDesktopMulticastCalleeSteps) {
			c.Helper.ReadField = func(any, uint32) (any, error) { return nil, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.Helper.WriteField = func(any, uint32, any) error { return nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.Helper.ReadIntPtrMValue64 = func(any) (uint64, error) { return 0, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.IntPtrCtorFromI4 = func(int32) (any, error) { return nil, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.IntPtrFieldAddress = func(any, uint32) (any, error) { return nil, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.IntPtrIsNull = func(any) (bool, error) { return false, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.RuntimeMethodHandleLocalAddress = func(any) (any, error) { return nil, nil }
		},
		func(c *linkDesktopMulticastCalleeSteps) {
			c.RuntimeMethodHandleEquals = func(any, any) (bool, error) { return false, nil }
		},
	}
	for i, occupy := range occupied {
		c := linkDesktopMulticastCalleeSteps{}
		occupy(&c)
		if _, err := bindLinkDesktopMulticastValueFieldHost(c); err == nil || !strings.Contains(err.Error(), "fresh concrete") {
			t.Fatalf("occupied slot %d was not rejected: %v", i, err)
		}
	}
	sentinel := errors.New("SYNTHETIC unrelated operation")
	c := linkDesktopMulticastCalleeSteps{}
	c.FindMethodHandleDirect = func(any) (any, error) { return nil, sentinel }
	c.FindMethodHandleVirtual = func(any) (any, error) { return nil, sentinel }
	c.Helper.Body.InternalEqualTypes = func(any, any) (bool, error) { return false, sentinel }
	c.Helper.Body.EqualsVirtual = func(any, any) (bool, error) { return false, sentinel }
	c.Helper.InternalAllocLike = func(any) (any, error) { return nil, sentinel }
	c.Helper.NewOverflowException = func() (error, error) { return sentinel, nil }
	bound, err := bindLinkDesktopMulticastValueFieldHost(c)
	if err != nil {
		t.Fatal(err)
	}
	_, directErr := bound.FindMethodHandleDirect(nil)
	_, virtualErr := bound.FindMethodHandleVirtual(nil)
	_, typeErr := bound.Helper.Body.InternalEqualTypes(nil, nil)
	_, equalsErr := bound.Helper.Body.EqualsVirtual(nil, nil)
	_, allocErr := bound.Helper.InternalAllocLike(nil)
	thrown, overflowErr := bound.Helper.NewOverflowException()
	if directErr != sentinel || virtualErr != sentinel || typeErr != sentinel || equalsErr != sentinel || allocErr != sentinel || thrown != sentinel || overflowErr != nil {
		t.Fatal("fresh value binding replaced an unrelated native/type/Equals/exception provider")
	}
	if _, err := bindLinkDesktopMulticastValueFieldHost(bound); err == nil {
		t.Fatal("second field host binding unexpectedly accepted")
	}
}

func TestAddUserMulticastValueIncrementHelperBodyStorage(t *testing.T) {
	c, err := bindLinkDesktopMulticastValueFieldHost(linkDesktopMulticastCalleeSteps{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := bindLinkDesktopMulticastCalleeBodies(c)
	if err != nil {
		t.Fatal(err)
	}
	c.Helper = h
	body, err := bindLinkDesktopMulticastHelperBodies(h)
	if err != nil {
		t.Fatal(err)
	}
	f := &linkDesktopMulticastDelegateFields{}
	count, err := h.IntPtrFromI4(-1)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkDesktopMulticastHelperWrite(f, 0x04000117, count, h); err != nil {
		t.Fatal(err)
	}
	stored, err := body.InvocationCount(f)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := body.IntPtrToI4(stored); err != nil || n != -1 {
		t.Fatalf("B75/B6A/store/Body/B79 signed count: n=%d err=%v", n, err)
	}
	address, err := c.IntPtrFieldAddress(f, 0x04000117)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkDesktopMulticastValueIntPtrCtor(address.(linkDesktopMulticastIntPtrAddress), 2147483647); err != nil {
		t.Fatal(err)
	}
	stored, err = body.InvocationCount(f)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := body.IntPtrToI4(stored); err != nil || n != 2147483647 {
		t.Fatalf("Body did not use current address-mutated field: n=%d err=%v", n, err)
	}
	list := &struct{ ID int }{ID: 7}
	if err := linkDesktopMulticastHelperWrite(f, 0x04000116, list, h); err != nil {
		t.Fatal(err)
	}
	if actual, err := body.InvocationList(f); err != nil || actual != list {
		t.Fatalf("Body list uses another field holder: value=%v err=%v", actual, err)
	}
	if null, err := linkDesktopMulticastCalleeAuxIsNull(f, c); err != nil || !null {
		t.Fatalf("callee IsNull did not use actual aux field: null=%v err=%v", null, err)
	}
	if err := h.WriteField(f, 0x0400010C, linkDesktopMulticastIntPtrValue{mValue: 3}); err != nil {
		t.Fatal(err)
	}
	if null, err := linkDesktopMulticastCalleeAuxIsNull(f, c); err != nil || null {
		t.Fatalf("callee IsNull missed helper write: null=%v err=%v", null, err)
	}
}

func TestAddUserMulticastValueIncrementTypedRejection(t *testing.T) {
	f := &linkDesktopMulticastDelegateFields{
		methodPtr:       linkDesktopMulticastIntPtrValue{mValue: 1},
		methodPtrAux:    linkDesktopMulticastIntPtrValue{mValue: 2},
		invocationCount: linkDesktopMulticastIntPtrValue{mValue: 3},
	}
	for _, token := range []uint32{0x0400010B, 0x0400010C, 0x04000117} {
		for _, wrong := range []any{nil, uint64(4), int32(4), &linkDesktopMulticastIntPtrValue{mValue: 4}, linkDesktopMulticastIntPtrAddress{}} {
			if err := linkDesktopMulticastValueWriteField(f, token, wrong); err == nil {
				t.Fatalf("typed stfld accepted token=%x value=%T", token, wrong)
			}
		}
	}
	if f.methodPtr.mValue != 1 || f.methodPtrAux.mValue != 2 || f.invocationCount.mValue != 3 {
		t.Fatal("rejected field value changed concrete storage")
	}
	if _, err := linkDesktopMulticastValueReadField(f, 0x04009999); err == nil {
		t.Fatal("unknown read token accepted")
	}
	if err := linkDesktopMulticastValueWriteField(f, 0x04009999, linkDesktopMulticastIntPtrValue{}); err == nil {
		t.Fatal("unknown write token accepted")
	}
	for _, token := range []uint32{0x04000109, 0x0400010A, 0x04000116, 0x04009999} {
		if _, err := linkDesktopMulticastValueFieldAddress(f, token); err == nil {
			t.Fatalf("non-IntPtr/unknown managed-address token accepted: %x", token)
		}
	}
	var nilFields *linkDesktopMulticastDelegateFields
	if _, err := linkDesktopMulticastValueReadField(nilFields, 0x0400010B); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
		t.Fatalf("typed nil receiver: %v", err)
	}
	if _, err := linkDesktopMulticastValueReadField(map[uint32]any{0x0400010B: linkDesktopMulticastIntPtrValue{}}, 0x0400010B); err == nil {
		t.Fatal("old/projected owner map was accepted as concrete receiver")
	}
	for _, wrong := range []any{nil, uint64(0), &linkDesktopMulticastIntPtrValue{}, linkDesktopMulticastIntPtrAddress{}} {
		if _, err := linkDesktopMulticastValueIntPtrBits(wrong); err == nil {
			t.Fatalf("value ldfld accepted foreign/address value: %T", wrong)
		}
	}
	if _, err := linkDesktopMulticastValueIntPtrIsNull(linkDesktopMulticastIntPtrValue{}); err == nil {
		t.Fatal("IsNull accepted a copied value instead of managed receiver address")
	}
	if _, err := linkDesktopMulticastValueIntPtrIsNull(linkDesktopMulticastIntPtrAddress{}); err == nil || !strings.Contains(err.Error(), "NullReferenceException") {
		t.Fatalf("nil IsNull address: %v", err)
	}
	if _, err := linkDesktopMulticastValueHandleLocalAddress(&linkDesktopMulticastRuntimeMethodHandleValue{}); err == nil {
		t.Fatal("handle local store accepted pointer identity instead of value copy")
	}
}

func TestAddUserMulticastValueIncrementReferenceFields(t *testing.T) {
	f := &linkDesktopMulticastDelegateFields{}
	other := &linkDesktopMulticastDelegateFields{}
	for _, token := range []uint32{0x04000109, 0x0400010A, 0x04000116} {
		ref := &struct{ Number int }{Number: int(token)}
		if err := linkDesktopMulticastValueWriteField(f, token, ref); err != nil {
			t.Fatal(err)
		}
		actual, err := linkDesktopMulticastValueReadField(f, token)
		if err != nil || actual != ref {
			t.Fatalf("reference field copied/replaced object %x: err=%v", token, err)
		}
		ref.Number++
		if actual.(*struct{ Number int }).Number != ref.Number {
			t.Fatalf("reference field %x does not retain object identity", token)
		}
		if untouched, err := linkDesktopMulticastValueReadField(other, token); err != nil || untouched != nil {
			t.Fatalf("reference store escaped to another holder %x: value=%v err=%v", token, untouched, err)
		}
		if err := linkDesktopMulticastValueWriteField(f, token, nil); err != nil {
			t.Fatal(err)
		}
		if actual, err := linkDesktopMulticastValueReadField(f, token); err != nil || actual != nil {
			t.Fatalf("null reference store %x: value=%v err=%v", token, actual, err)
		}
	}
	for _, token := range []uint32{0x0400010B, 0x0400010C, 0x04000117} {
		v, err := linkDesktopMulticastValueReadField(f, token)
		if err != nil || v.(linkDesktopMulticastIntPtrValue).mValue != 0 {
			t.Fatalf("reference writes modified zeroed IntPtr field %x: %v", token, err)
		}
	}
}

func TestAddUserMulticastValueIncrementDelegateEqualsIntegration(t *testing.T) {
	target := &struct{ ID int }{ID: 1}
	left := &linkDesktopMulticastDelegateFields{target: target, methodPtr: linkDesktopMulticastIntPtrValue{mValue: 1}}
	right := &linkDesktopMulticastDelegateFields{target: target, methodPtr: linkDesktopMulticastIntPtrValue{mValue: 2}}
	var nativeCalls []string
	rightHandle := uint64(77)
	raw := linkDesktopMulticastCalleeSteps{}
	// SYNTHETIC external type/cast/reference/native operations only. All value
	// loads, field addresses and captured callee bodies use new concrete storage.
	raw.Helper.Body.InternalEqualTypes = func(any, any) (bool, error) { return true, nil }
	raw.Helper.Body.CastDelegate = func(v any) (any, error) { return v, nil }
	raw.Helper.ReferenceEqual = func(a, b any) (bool, error) { return a == b, nil }
	raw.FindMethodHandleDirect = func(v any) (any, error) {
		if v != left {
			t.Fatal("direct FindMethodHandle used wrong receiver")
		}
		nativeCalls = append(nativeCalls, "direct-left")
		return linkDesktopMulticastRuntimeMethodHandleValue{mPtr: linkDesktopMulticastIntPtrValue{mValue: 77}}, nil
	}
	raw.FindMethodHandleVirtual = func(v any) (any, error) {
		if v != right {
			t.Fatal("virtual FindMethodHandle used wrong receiver")
		}
		nativeCalls = append(nativeCalls, "virtual-right")
		return linkDesktopMulticastRuntimeMethodHandleValue{mPtr: linkDesktopMulticastIntPtrValue{mValue: rightHandle}}, nil
	}
	c, err := bindLinkDesktopMulticastValueFieldHost(raw)
	if err != nil {
		t.Fatal(err)
	}
	h, err := bindLinkDesktopMulticastCalleeBodies(c)
	if err != nil {
		t.Fatal(err)
	}
	if equal, err := h.DelegateEqualsBase(left, right); err != nil || !equal || !slices.Equal(nativeCalls, []string{"direct-left", "virtual-right"}) {
		t.Fatalf("typed handle path equal=%v native=%v err=%v", equal, nativeCalls, err)
	}
	nativeCalls = nil
	rightHandle = 78
	if equal, err := h.DelegateEqualsBase(left, right); err != nil || equal || !slices.Equal(nativeCalls, []string{"direct-left", "virtual-right"}) {
		t.Fatalf("typed unequal handle path equal=%v native=%v err=%v", equal, nativeCalls, err)
	}
	nativeCalls = nil
	if err := h.WriteField(right, 0x0400010B, linkDesktopMulticastIntPtrValue{mValue: 1}); err != nil {
		t.Fatal(err)
	}
	if equal, err := h.DelegateEqualsBase(left, right); err != nil || !equal || len(nativeCalls) != 0 {
		t.Fatalf("current fields did not enable fast path: equal=%v native=%v err=%v", equal, nativeCalls, err)
	}
	raw.FindMethodHandleDirect = nil
	raw.FindMethodHandleVirtual = nil
	c, err = bindLinkDesktopMulticastValueFieldHost(raw)
	if err != nil {
		t.Fatal(err)
	}
	h, err = bindLinkDesktopMulticastCalleeBodies(c)
	if err != nil {
		t.Fatal(err)
	}
	right.methodPtr.mValue = 2
	if _, err := h.DelegateEqualsBase(left, right); err == nil || !strings.Contains(err.Error(), "FindMethodHandle") {
		t.Fatalf("native boundary was silently invented: %v", err)
	}
}
