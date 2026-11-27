package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

// ALL objects, maps, arrays, field/local addresses, runtime handles, pointers,
// types and native/exception/equality operations in this fixture are SYNTHETIC.
// These new tests qualify saved callee control flow and binder wiring only,
// not CLR storage/address identity, native delegates or the real Page/HTTP.
type linkDesktopMulticastCalleeSyntheticObject struct {
	Name   string
	Fields map[uint32]any
}

type linkDesktopMulticastCalleeSyntheticArray struct {
	Name  string
	Items []any
}

type linkDesktopMulticastCalleeSyntheticPointer uint64
type linkDesktopMulticastCalleeSyntheticFieldAddress struct {
	Object *linkDesktopMulticastCalleeSyntheticObject
	Token  uint32
}
type linkDesktopMulticastCalleeSyntheticHandle struct{ ID int }
type linkDesktopMulticastCalleeSyntheticLocalAddress struct {
	Value linkDesktopMulticastCalleeSyntheticHandle
}

type linkDesktopMulticastCalleeSyntheticFixture struct {
	C               linkDesktopMulticastCalleeSteps
	Raw             linkDesktopMulticastCalleeSteps
	Trace           []string
	ReadHook        func(any, uint32) (any, error)
	PointerHook     func(any) (uint64, error)
	ConstructorHook func(int32) (any, error)
	AddressHook     func(any, uint32) (any, error)
	DirectHook      func(any) (any, error)
	VirtualHook     func(any) (any, error)
	LocalHook       func(any) (any, error)
	EqualsHook      func(any, any) (bool, error)
	LoadHook        func(any, int32) (any, error)
}

func linkDesktopMulticastCalleeSyntheticName(value any) string {
	if linkDesktopControlStateNull(value) {
		return "null"
	}
	switch v := value.(type) {
	case *linkDesktopMulticastCalleeSyntheticObject:
		return v.Name
	case *linkDesktopMulticastCalleeSyntheticArray:
		return v.Name
	case linkDesktopMulticastCalleeSyntheticPointer:
		return fmt.Sprintf("%x", uint64(v))
	default:
		return "foreign"
	}
}

func linkDesktopMulticastCalleeSyntheticObjectNamed(name string) *linkDesktopMulticastCalleeSyntheticObject {
	return &linkDesktopMulticastCalleeSyntheticObject{Name: name, Fields: map[uint32]any{
		0x0400010B: linkDesktopMulticastCalleeSyntheticPointer(5),
		0x0400010C: linkDesktopMulticastCalleeSyntheticPointer(0),
		0x04000117: linkDesktopMulticastCalleeSyntheticPointer(0),
	}}
}

func newLinkDesktopMulticastCalleeSyntheticFixture(t *testing.T) *linkDesktopMulticastCalleeSyntheticFixture {
	t.Helper()
	f := &linkDesktopMulticastCalleeSyntheticFixture{}
	object := func(value any) *linkDesktopMulticastCalleeSyntheticObject {
		n, ok := value.(*linkDesktopMulticastCalleeSyntheticObject)
		if !ok || n == nil {
			t.Fatalf("unknown synthetic field receiver: %T", value)
		}
		return n
	}
	fields := map[uint32]string{0x04000109: "target", 0x0400010A: "base", 0x0400010B: "ptr", 0x0400010C: "aux", 0x04000116: "list", 0x04000117: "count"}
	c := linkDesktopMulticastCalleeSteps{}
	c.Helper.ReadField = func(value any, token uint32) (any, error) {
		n := object(value)
		f.Trace = append(f.Trace, "read:"+n.Name+":"+fields[token])
		if f.ReadHook != nil {
			return f.ReadHook(value, token)
		}
		return n.Fields[token], nil
	}
	c.Helper.WriteField = func(value any, token uint32, field any) error {
		n := object(value)
		f.Trace = append(f.Trace, "write:"+n.Name+":"+fields[token])
		n.Fields[token] = field
		return nil
	}
	c.Helper.ReadIntPtrMValue64 = func(value any) (uint64, error) {
		f.Trace = append(f.Trace, "ptr:"+linkDesktopMulticastCalleeSyntheticName(value))
		if f.PointerHook != nil {
			return f.PointerHook(value)
		}
		p, ok := value.(linkDesktopMulticastCalleeSyntheticPointer)
		if !ok {
			t.Fatalf("unknown synthetic IntPtr value: %T", value)
		}
		return uint64(p), nil
	}
	c.Helper.ReferenceEqual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "ref")
		return left == right, nil
	}
	c.Helper.Body.InternalEqualTypes = func(any, any) (bool, error) {
		f.Trace = append(f.Trace, "types")
		return true, nil
	}
	c.Helper.Body.CastDelegate = func(value any) (any, error) {
		f.Trace = append(f.Trace, "cast:"+linkDesktopMulticastCalleeSyntheticName(value))
		return object(value), nil
	}
	c.Helper.Body.IsObjectArray = func(value any) (any, error) {
		f.Trace = append(f.Trace, "array:"+linkDesktopMulticastCalleeSyntheticName(value))
		if a, ok := value.(*linkDesktopMulticastCalleeSyntheticArray); ok {
			return a, nil
		}
		return nil, nil
	}
	c.Helper.Body.ArrayLoad = func(value any, index int32) (any, error) {
		a, ok := value.(*linkDesktopMulticastCalleeSyntheticArray)
		if !ok || a == nil {
			t.Fatalf("unknown synthetic array: %T", value)
		}
		f.Trace = append(f.Trace, fmt.Sprintf("load:%s:%d", a.Name, index))
		if f.LoadHook != nil {
			return f.LoadHook(value, index)
		}
		if index < 0 || int(index) >= len(a.Items) {
			return nil, errors.New("synthetic array range failure")
		}
		return a.Items[index], nil
	}
	c.Helper.Body.EqualsVirtual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "virtual:"+linkDesktopMulticastCalleeSyntheticName(left)+":"+linkDesktopMulticastCalleeSyntheticName(right))
		if f.EqualsHook != nil {
			return f.EqualsHook(left, right)
		}
		return left == right, nil
	}
	c.IntPtrCtorFromI4 = func(value int32) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("ctor:%d", value))
		if f.ConstructorHook != nil {
			return f.ConstructorHook(value)
		}
		return linkDesktopMulticastCalleeSyntheticPointer(uint64(int64(value))), nil
	}
	c.IntPtrFieldAddress = func(value any, token uint32) (any, error) {
		f.Trace = append(f.Trace, "address:"+linkDesktopMulticastCalleeSyntheticName(value))
		if f.AddressHook != nil {
			return f.AddressHook(value, token)
		}
		return &linkDesktopMulticastCalleeSyntheticFieldAddress{Object: object(value), Token: token}, nil
	}
	c.IntPtrIsNull = func(value any) (bool, error) {
		a, ok := value.(*linkDesktopMulticastCalleeSyntheticFieldAddress)
		if !ok || a == nil {
			t.Fatal("unknown synthetic managed field address")
		}
		f.Trace = append(f.Trace, "isnull:"+a.Object.Name)
		// Read the live synthetic field through its address, never an earlier copy.
		p, ok := a.Object.Fields[a.Token].(linkDesktopMulticastCalleeSyntheticPointer)
		if !ok {
			t.Fatal("unknown synthetic addressed IntPtr field")
		}
		return p == 0, nil
	}
	c.FindMethodHandleDirect = func(value any) (any, error) {
		f.Trace = append(f.Trace, "find:direct:"+linkDesktopMulticastCalleeSyntheticName(value))
		if f.DirectHook != nil {
			return f.DirectHook(value)
		}
		return linkDesktopMulticastCalleeSyntheticHandle{ID: 7}, nil
	}
	c.FindMethodHandleVirtual = func(value any) (any, error) {
		f.Trace = append(f.Trace, "find:virtual:"+linkDesktopMulticastCalleeSyntheticName(value))
		if f.VirtualHook != nil {
			return f.VirtualHook(value)
		}
		return linkDesktopMulticastCalleeSyntheticHandle{ID: 7}, nil
	}
	c.RuntimeMethodHandleLocalAddress = func(value any) (any, error) {
		f.Trace = append(f.Trace, "local")
		if f.LocalHook != nil {
			return f.LocalHook(value)
		}
		h, ok := value.(linkDesktopMulticastCalleeSyntheticHandle)
		if !ok {
			t.Fatal("unknown synthetic runtime handle")
		}
		return &linkDesktopMulticastCalleeSyntheticLocalAddress{Value: h}, nil
	}
	c.RuntimeMethodHandleEquals = func(address, value any) (bool, error) {
		f.Trace = append(f.Trace, "handleEquals")
		a, ok := address.(*linkDesktopMulticastCalleeSyntheticLocalAddress)
		if !ok || a == nil {
			t.Fatal("unknown synthetic local handle address")
		}
		h, ok := value.(linkDesktopMulticastCalleeSyntheticHandle)
		if !ok {
			t.Fatal("unknown synthetic right runtime handle")
		}
		return a.Value.ID == h.ID, nil
	}
	f.Raw = c
	h, err := bindLinkDesktopMulticastCalleeBodies(c)
	if err != nil {
		t.Fatalf("fresh captured callee binding: %v", err)
	}
	c.Helper = h
	f.C = c
	return f
}

func (f *linkDesktopMulticastCalleeSyntheticFixture) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.Trace, want) {
		t.Fatalf("synthetic order:\n got %q\nwant %q", f.Trace, want)
	}
}

func linkDesktopMulticastCalleeSyntheticNull(t *testing.T, err error) {
	t.Helper()
	var failure *linkDesktopPageFrameworkFailure
	if !errors.As(err, &failure) || failure.Type != "System.NullReferenceException" {
		t.Fatalf("expected NullReferenceException, got %v", err)
	}
}

func linkDesktopMulticastCalleeSyntheticFallbackPair() (*linkDesktopMulticastCalleeSyntheticObject, *linkDesktopMulticastCalleeSyntheticObject) {
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	right := linkDesktopMulticastCalleeSyntheticObjectNamed("right")
	right.Fields[0x0400010B] = linkDesktopMulticastCalleeSyntheticPointer(6)
	return left, right
}

func linkDesktopMulticastCalleeSyntheticFallbackPrefix() []string {
	return []string{"types", "cast:right", "read:left:target", "read:right:target", "ref", "read:left:ptr", "read:right:ptr", "ptr:5", "ptr:6", "address:left", "isnull:left", "address:right", "isnull:right", "read:left:target", "read:right:target", "ref", "read:left:base"}
}

func TestLinkDesktopMulticastCalleeFirstBaseFastPathAndAuxAddresses(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	right := linkDesktopMulticastCalleeSyntheticObjectNamed("right")
	ok, err := linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
	if err != nil || !ok {
		t.Fatalf("base fast path: %v", err)
	}
	f.expect(t, "types", "cast:right", "read:left:target", "read:right:target", "ref", "read:left:ptr", "read:right:ptr", "ptr:5", "ptr:5", "read:left:aux", "read:right:aux", "ptr:0", "ptr:0")
	f.Trace = nil
	ok, err = linkDesktopMulticastCalleeDelegateEquals(nil, nil, linkDesktopMulticastCalleeSteps{})
	if err != nil || ok {
		t.Fatalf("null argument touched receiver/providers: %v", err)
	}
	f.expect(t)
	left.Fields[0x04000109], right.Fields[0x04000109] = left, right
	right.Fields[0x0400010C] = linkDesktopMulticastCalleeSyntheticPointer(9)
	f.AddressHook = func(value any, token uint32) (any, error) {
		n := value.(*linkDesktopMulticastCalleeSyntheticObject)
		if n == left {
			n.Fields[token] = linkDesktopMulticastCalleeSyntheticPointer(9)
		}
		return &linkDesktopMulticastCalleeSyntheticFieldAddress{Object: n, Token: token}, nil
	}
	ok, err = linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
	if err != nil || !ok {
		t.Fatalf("live aux address/nonzero auxiliary equality: %v", err)
	}
	f.expect(t, "types", "cast:right", "read:left:target", "read:right:target", "ref", "address:left", "isnull:left", "address:right", "isnull:right", "read:left:aux", "read:right:aux", "ptr:9", "ptr:9")
}

func TestLinkDesktopMulticastCalleeFirstBaseHandlesAndMethodBaseReload(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left, right := linkDesktopMulticastCalleeSyntheticFallbackPair()
	ok, err := linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
	if err != nil || !ok {
		t.Fatalf("handle fallback: %v", err)
	}
	want := append(linkDesktopMulticastCalleeSyntheticFallbackPrefix(), "find:direct:left", "local", "find:virtual:right", "handleEquals")
	f.expect(t, want...)
	f = newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left.Fields[0x04000109], right.Fields[0x04000109] = left, right
	left.Fields[0x0400010C], right.Fields[0x0400010C] = linkDesktopMulticastCalleeSyntheticPointer(7), linkDesktopMulticastCalleeSyntheticPointer(8)
	branchLeft := linkDesktopMulticastCalleeSyntheticObjectNamed("branchLeft")
	branchRight := linkDesktopMulticastCalleeSyntheticObjectNamed("branchRight")
	current := linkDesktopMulticastCalleeSyntheticObjectNamed("current")
	reads := map[any]int{}
	f.ReadHook = func(value any, token uint32) (any, error) {
		n := value.(*linkDesktopMulticastCalleeSyntheticObject)
		if token == 0x0400010A {
			reads[value]++
			if reads[value] == 1 {
				if value == left {
					return branchLeft, nil
				}
				return branchRight, nil
			}
			return current, nil
		}
		return n.Fields[token], nil
	}
	ok, err = linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
	if err != nil || !ok || reads[left] != 2 || reads[right] != 2 {
		t.Fatalf("MethodBase operands were cached: %v", err)
	}
	f.expect(t, "types", "cast:right", "read:left:target", "read:right:target", "ref", "address:left", "isnull:left", "address:right", "isnull:right", "read:left:aux", "read:right:aux", "ptr:7", "ptr:8", "read:left:base", "read:right:base", "read:left:base", "read:right:base", "virtual:current:current")
}

func TestLinkDesktopMulticastCalleeFirstIsUnmanagedMinusOneOrder(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	left.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(0xffffffffffffffff)
	ok, err := f.C.Helper.IsUnmanagedDirect(left)
	if err != nil || !ok {
		t.Fatalf("count -1 branch: %v", err)
	}
	f.expect(t, "read:left:count", "ctor:-1", "ptr:ffffffffffffffff", "ptr:ffffffffffffffff")
	f.Trace = nil
	late := errors.New("synthetic IntPtr constructor failure")
	f.ConstructorHook = func(int32) (any, error) { return nil, late }
	ok, err = f.C.Helper.IsUnmanagedDirect(left)
	if ok || !errors.Is(err, late) {
		t.Fatalf("constructor failure replaced: %v", err)
	}
	f.expect(t, "read:left:count", "ctor:-1")
	f.Trace = nil
	ok, err = f.C.Helper.IsUnmanagedVirtual(nil)
	if ok {
		t.Fatal("null callvirt receiver accepted")
	}
	linkDesktopMulticastCalleeSyntheticNull(t, err)
	f.expect(t)
	c := f.C
	c.Helper.IntPtrFromI4 = nil
	ok, err = linkDesktopMulticastCalleeIsUnmanaged(left, c)
	if ok || !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing from-I4 provider: %v", err)
	}
	f.expect(t, "read:left:count")
}

func TestLinkDesktopMulticastCalleeFirstInvocationListCaptureAndCurrentRight(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	right := linkDesktopMulticastCalleeSyntheticObjectNamed("right")
	one := linkDesktopMulticastCalleeSyntheticObjectNamed("one")
	two := linkDesktopMulticastCalleeSyntheticObjectNamed("two")
	oldLeft := &linkDesktopMulticastCalleeSyntheticArray{Name: "oldLeft", Items: []any{one, two}}
	changedLeft := &linkDesktopMulticastCalleeSyntheticArray{Name: "changedLeft", Items: []any{two, one}}
	rightFirst := &linkDesktopMulticastCalleeSyntheticArray{Name: "rightFirst", Items: []any{one, one}}
	rightSecond := &linkDesktopMulticastCalleeSyntheticArray{Name: "rightSecond", Items: []any{two, two}}
	left.Fields[0x04000116] = oldLeft
	left.Fields[0x04000117], right.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(2), linkDesktopMulticastCalleeSyntheticPointer(2)
	leftReads, rightReads := 0, 0
	f.ReadHook = func(value any, token uint32) (any, error) {
		n := value.(*linkDesktopMulticastCalleeSyntheticObject)
		if token == 0x04000116 {
			if value == left {
				leftReads++
				n.Fields[token] = changedLeft
				return oldLeft, nil
			}
			rightReads++
			if rightReads == 1 {
				return rightFirst, nil
			}
			return rightSecond, nil
		}
		return n.Fields[token], nil
	}
	ok, err := f.C.Helper.InvocationListEquals(left, right)
	if err != nil || !ok || leftReads != 1 || rightReads != 2 {
		t.Fatalf("captured left/current right arrays: %v", err)
	}
	f.expect(t, "read:left:list", "array:oldLeft", "read:right:count", "read:left:count", "ptr:2", "ptr:2", "read:left:count", "ptr:2", "load:oldLeft:0", "cast:one", "read:right:list", "array:rightFirst", "load:rightFirst:0", "virtual:one:one", "load:oldLeft:1", "cast:two", "read:right:list", "array:rightSecond", "load:rightSecond:1", "virtual:two:two")
}

func TestLinkDesktopMulticastCalleeFirstInvocationListNullAndConversionOrder(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	right := linkDesktopMulticastCalleeSyntheticObjectNamed("right")
	ok, err := f.C.Helper.InvocationListEquals(left, right)
	if err != nil || !ok {
		t.Fatalf("count zero with null arrays: %v", err)
	}
	f.expect(t, "read:left:list", "read:right:count", "read:left:count", "ptr:0", "ptr:0", "read:left:count", "ptr:0")
	f.Trace = nil
	left.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(1)
	right.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(2)
	ok, err = f.C.Helper.InvocationListEquals(left, right)
	if err != nil || ok {
		t.Fatalf("unequal counts did not stop before conversion: %v", err)
	}
	f.expect(t, "read:left:list", "read:right:count", "read:left:count", "ptr:2", "ptr:1")
	f = newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left.Fields[0x04000117], right.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(2147483648), linkDesktopMulticastCalleeSyntheticPointer(2147483648)
	thrown := errors.New("synthetic checked I4 overflow")
	c := f.C
	c.Helper.NewOverflowException = func() (error, error) { f.Trace = append(f.Trace, "overflow"); return thrown, nil }
	ok, err = linkDesktopMulticastCalleeInvocationListEquals(left, right, c)
	if ok || !errors.Is(err, thrown) {
		t.Fatalf("checked count conversion did not precede array load: %v", err)
	}
	f.expect(t, "read:left:list", "read:right:count", "read:left:count", "ptr:80000000", "ptr:80000000", "read:left:count", "ptr:80000000", "overflow")
	f = newLinkDesktopMulticastCalleeSyntheticFixture(t)
	l := &linkDesktopMulticastCalleeSyntheticArray{Name: "leftArray", Items: []any{nil}}
	r := &linkDesktopMulticastCalleeSyntheticArray{Name: "rightArray", Items: []any{left}}
	left.Fields[0x04000116], right.Fields[0x04000116] = l, r
	left.Fields[0x04000117], right.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(1), linkDesktopMulticastCalleeSyntheticPointer(1)
	ok, err = f.C.Helper.InvocationListEquals(left, right)
	if ok {
		t.Fatal("null left delegate accepted")
	}
	linkDesktopMulticastCalleeSyntheticNull(t, err)
	want := []string{"read:left:list", "array:leftArray", "read:right:count", "read:left:count", "ptr:1", "ptr:1", "read:left:count", "ptr:1", "load:leftArray:0", "read:right:list", "array:rightArray", "load:rightArray:0"}
	f.expect(t, want...)
	f.Trace = nil
	late := errors.New("synthetic right load before left receiver null")
	f.LoadHook = func(value any, index int32) (any, error) {
		if value == r {
			return nil, late
		}
		return l.Items[index], nil
	}
	ok, err = f.C.Helper.InvocationListEquals(left, right)
	if ok || !errors.Is(err, late) {
		t.Fatalf("left null check preceded right load failure: %v", err)
	}
	f.expect(t, want...)
}

func TestLinkDesktopMulticastCalleeFirstIntPtrConstructorAndTwoLoads(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	f.ConstructorHook = func(value int32) (any, error) {
		if value != 9 {
			t.Fatal("newobj operand changed")
		}
		return linkDesktopMulticastCalleeSyntheticPointer(123), nil
	}
	value, err := f.C.Helper.IntPtrFromI4(9)
	if err != nil || value != linkDesktopMulticastCalleeSyntheticPointer(123) {
		t.Fatalf("constructor was replaced by a cast: %v", err)
	}
	f.expect(t, "ctor:9")
	f.Trace = nil
	p := linkDesktopMulticastCalleeSyntheticPointer(5)
	ok, err := f.C.Helper.IntPtrEqual(p, p)
	if err != nil || !ok {
		t.Fatalf("two-load equality: %v", err)
	}
	f.expect(t, "ptr:5", "ptr:5")
	f.Trace = nil
	ok, err = f.C.Helper.IntPtrNotEqual(p, linkDesktopMulticastCalleeSyntheticPointer(6))
	if err != nil || !ok {
		t.Fatalf("two-load inequality: %v", err)
	}
	f.expect(t, "ptr:5", "ptr:6")
	f.Trace = nil
	late := errors.New("synthetic first pointer load failure")
	f.PointerHook = func(any) (uint64, error) { return 0, late }
	ok, err = f.C.Helper.IntPtrEqual(p, p)
	if ok || !errors.Is(err, late) {
		t.Fatalf("first pointer failure replaced: %v", err)
	}
	f.expect(t, "ptr:5")
	f.Trace = nil
	reads := 0
	f.PointerHook = func(any) (uint64, error) {
		reads++
		if reads == 2 {
			return 0, late
		}
		return 5, nil
	}
	ok, err = f.C.Helper.IntPtrNotEqual(p, p)
	if ok || !errors.Is(err, late) {
		t.Fatalf("right pointer failure ignored: %v", err)
	}
	f.expect(t, "ptr:5", "ptr:5")
	f.Trace = nil
	f.PointerHook = func(any) (uint64, error) { return 0, nil }
	ok, err = linkDesktopMulticastCalleeIntPtrEqual(nil, nil, f.C)
	if err != nil || !ok {
		t.Fatalf("value provider was preceded by invented object null check: %v", err)
	}
	f.expect(t, "ptr:null", "ptr:null")
	c := f.C
	c.Helper.ReadIntPtrMValue64 = nil
	_, err = linkDesktopMulticastCalleeIntPtrEqual(p, p, c)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing value field provider: %v", err)
	}
	c = f.C
	c.IntPtrCtorFromI4 = nil
	_, err = linkDesktopMulticastCalleeIntPtrFromI4(1, c)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing actual constructor provider: %v", err)
	}
}

func TestLinkDesktopMulticastCalleeFirstBinderFreshAndSharedFields(t *testing.T) {
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left := linkDesktopMulticastCalleeSyntheticObjectNamed("left")
	array := &linkDesktopMulticastCalleeSyntheticArray{Name: "shared", Items: []any{left}}
	body, err := bindLinkDesktopMulticastHelperBodies(f.C.Helper)
	if err != nil {
		t.Fatalf("fresh callee then helper assembly: %v", err)
	}
	if err := f.C.Helper.WriteField(left, 0x04000116, array); err != nil {
		t.Fatal(err)
	}
	if err := f.C.Helper.WriteField(left, 0x04000117, linkDesktopMulticastCalleeSyntheticPointer(4)); err != nil {
		t.Fatal(err)
	}
	value, err := body.InvocationList(left)
	if err != nil || value != array {
		t.Fatalf("body did not use shared field read: %v", err)
	}
	count, err := body.InvocationCount(left)
	if err != nil {
		t.Fatal(err)
	}
	i4, err := body.IntPtrToI4(count)
	if err != nil || i4 != 4 {
		t.Fatalf("shared count/checked conversion: %v", err)
	}
	f.expect(t, "write:left:list", "write:left:count", "read:left:list", "read:left:count", "ptr:4")
	f.Trace = nil
	if err := f.C.Helper.WriteField(left, 0x0400010C, linkDesktopMulticastCalleeSyntheticPointer(11)); err != nil {
		t.Fatal(err)
	}
	null, err := linkDesktopMulticastCalleeAuxIsNull(left, f.C)
	if err != nil || null {
		t.Fatalf("managed address did not observe same field storage: %v", err)
	}
	f.expect(t, "write:left:aux", "address:left", "isnull:left")
	f.Trace = nil
	foreign := &struct{ Marker int }{1}
	ok, err := body.EqualsVirtual(foreign, foreign)
	if err != nil || !ok {
		t.Fatalf("unrelated Object.Equals was overridden: %v", err)
	}
	f.expect(t, "virtual:foreign:foreign")
	f.Trace = nil
	left.Fields[0x04000117] = linkDesktopMulticastCalleeSyntheticPointer(0xffffffffffffffff)
	ok, err = f.C.Helper.IsUnmanagedDirect(left)
	if err != nil || !ok {
		t.Fatalf("binder did not route real IsUnmanaged/operator bodies: %v", err)
	}
	f.expect(t, "read:left:count", "ctor:-1", "ptr:ffffffffffffffff", "ptr:ffffffffffffffff")
	f.Trace = nil
	for slot := 0; slot < 7; slot++ {
		c := f.Raw
		called := false
		switch slot {
		case 0:
			c.Helper.DelegateEqualsBase = func(any, any) (bool, error) { called = true; return false, nil }
		case 1:
			c.Helper.IsUnmanagedDirect = func(any) (bool, error) { called = true; return false, nil }
		case 2:
			c.Helper.IsUnmanagedVirtual = func(any) (bool, error) { called = true; return false, nil }
		case 3:
			c.Helper.InvocationListEquals = func(any, any) (bool, error) { called = true; return false, nil }
		case 4:
			c.Helper.IntPtrFromI4 = func(int32) (any, error) { called = true; return nil, nil }
		case 5:
			c.Helper.IntPtrEqual = func(any, any) (bool, error) { called = true; return false, nil }
		case 6:
			c.Helper.IntPtrNotEqual = func(any, any) (bool, error) { called = true; return false, nil }
		}
		h, err := bindLinkDesktopMulticastCalleeBodies(c)
		if !errors.Is(err, errLinkDesktopStateObjectPending) || called || h.DelegateEqualsBase != nil || h.IntPtrEqual != nil {
			t.Fatalf("occupied captured slot %d replaced or entered: %v", slot, err)
		}
		f.expect(t)
	}
}

func TestLinkDesktopMulticastCalleeFirstBaseLateFailuresAndVirtualRoute(t *testing.T) {
	late := errors.New("synthetic native handle late failure")
	for stage := 0; stage < 3; stage++ {
		f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
		left, right := linkDesktopMulticastCalleeSyntheticFallbackPair()
		want := append(linkDesktopMulticastCalleeSyntheticFallbackPrefix(), "find:direct:left")
		if stage == 0 {
			f.DirectHook = func(any) (any, error) { return nil, late }
		}
		if stage == 1 {
			f.LocalHook = func(any) (any, error) { return nil, late }
			want = append(want, "local")
		}
		if stage == 2 {
			f.VirtualHook = func(any) (any, error) { return nil, late }
			want = append(want, "local", "find:virtual:right")
		}
		ok, err := linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
		if ok || !errors.Is(err, late) {
			t.Fatalf("handle failure stage %d replaced: %v", stage, err)
		}
		f.expect(t, want...)
	}
	f := newLinkDesktopMulticastCalleeSyntheticFixture(t)
	left, right := linkDesktopMulticastCalleeSyntheticFallbackPair()
	branch := linkDesktopMulticastCalleeSyntheticObjectNamed("branch")
	reads := map[any]int{}
	f.ReadHook = func(value any, token uint32) (any, error) {
		n := value.(*linkDesktopMulticastCalleeSyntheticObject)
		if token == 0x0400010A {
			reads[value]++
			if value == left && reads[value] == 2 {
				return nil, nil
			}
			return branch, nil
		}
		return n.Fields[token], nil
	}
	ok, err := linkDesktopMulticastCalleeDelegateEquals(left, right, f.C)
	if ok || reads[left] != 2 || reads[right] != 2 {
		t.Fatal("late null MethodBase skipped a right reload")
	}
	linkDesktopMulticastCalleeSyntheticNull(t, err)
	want := append(linkDesktopMulticastCalleeSyntheticFallbackPrefix(), "read:right:base", "read:left:base", "read:right:base")
	f.expect(t, want...)
	f = newLinkDesktopMulticastCalleeSyntheticFixture(t)
	f.EqualsHook = func(any, any) (bool, error) {
		t.Fatal("base Delegate.Equals incorrectly recursed through Object.Equals")
		return false, nil
	}
	right.Fields[0x0400010B] = left.Fields[0x0400010B]
	ok, err = f.C.Helper.DelegateEqualsBase(left, right)
	if err != nil || !ok {
		t.Fatalf("bound base direct route: %v", err)
	}
	f.expect(t, "types", "cast:right", "read:left:target", "read:right:target", "ref", "read:left:ptr", "read:right:ptr", "ptr:5", "ptr:5", "read:left:aux", "read:right:aux", "ptr:0", "ptr:0")
	f.Trace = nil
	_, err = linkDesktopMulticastCalleeFindHandle(nil, true, f.C)
	linkDesktopMulticastCalleeSyntheticNull(t, err)
	f.expect(t)
	c := f.C
	c.IntPtrFieldAddress = nil
	right.Fields[0x0400010B] = linkDesktopMulticastCalleeSyntheticPointer(6)
	ok, err = linkDesktopMulticastCalleeDelegateEquals(left, right, c)
	if ok || !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing managed field-address provider: %v", err)
	}
	f.expect(t, "types", "cast:right", "read:left:target", "read:right:target", "ref", "read:left:ptr", "read:right:ptr", "ptr:5", "ptr:6")
}
