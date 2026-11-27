package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

// Every object, field map, array, address, pointer, type/native/exception and
// equality callback below is SYNTHETIC. These new tests exercise only saved IL
// control flow and binding; they do not qualify CLR delegates or real Page/HTTP.
type linkDesktopMulticastHelperSyntheticObject struct {
	Name   string
	Fields map[uint32]any
}

type linkDesktopMulticastHelperSyntheticArray struct {
	Name  string
	Items []any
}

type linkDesktopMulticastHelperSyntheticPointer uint64

type linkDesktopMulticastHelperSyntheticAddress struct {
	Array *linkDesktopMulticastHelperSyntheticArray
	Index int32
}

type linkDesktopMulticastHelperSyntheticFixture struct {
	H         linkDesktopMulticastHelperSteps
	Trace     []string
	Created   *linkDesktopMulticastHelperSyntheticObject
	Allocated *linkDesktopMulticastHelperSyntheticArray
}

func linkDesktopMulticastHelperSyntheticName(value any) string {
	if linkDesktopControlStateNull(value) {
		return "null"
	}
	switch v := value.(type) {
	case *linkDesktopMulticastHelperSyntheticObject:
		return v.Name
	case *linkDesktopMulticastHelperSyntheticArray:
		return v.Name
	default:
		return "nondelegate"
	}
}

func linkDesktopMulticastHelperSyntheticObjectWithName(name string) *linkDesktopMulticastHelperSyntheticObject {
	return &linkDesktopMulticastHelperSyntheticObject{Name: name, Fields: map[uint32]any{
		0x0400010B: linkDesktopMulticastHelperSyntheticPointer(11),
		0x0400010C: linkDesktopMulticastHelperSyntheticPointer(12),
		0x04000117: linkDesktopMulticastHelperSyntheticPointer(0),
	}}
}

func newLinkDesktopMulticastHelperSyntheticFixture(t *testing.T) *linkDesktopMulticastHelperSyntheticFixture {
	t.Helper()
	f := &linkDesktopMulticastHelperSyntheticFixture{}
	object := func(value any) *linkDesktopMulticastHelperSyntheticObject {
		n, ok := value.(*linkDesktopMulticastHelperSyntheticObject)
		if !ok || n == nil {
			t.Fatalf("invalid synthetic field receiver: %T", value)
		}
		return n
	}
	array := func(value any) *linkDesktopMulticastHelperSyntheticArray {
		a, ok := value.(*linkDesktopMulticastHelperSyntheticArray)
		if !ok || a == nil {
			t.Fatalf("invalid synthetic array: %T", value)
		}
		return a
	}
	pointer := func(value any) linkDesktopMulticastHelperSyntheticPointer {
		p, ok := value.(linkDesktopMulticastHelperSyntheticPointer)
		if !ok {
			t.Fatalf("invalid synthetic pointer: %T", value)
		}
		return p
	}
	fields := map[uint32]string{0x0400010B: "ptr", 0x0400010C: "aux", 0x04000109: "target", 0x04000116: "list", 0x04000117: "count"}
	f.H.ReadField = func(value any, token uint32) (any, error) {
		n := object(value)
		f.Trace = append(f.Trace, "read:"+n.Name+":"+fields[token])
		return n.Fields[token], nil
	}
	f.H.WriteField = func(value any, token uint32, field any) error {
		n := object(value)
		f.Trace = append(f.Trace, "write:"+n.Name+":"+fields[token])
		n.Fields[token] = field
		return nil
	}
	f.H.Body.InternalEqualTypes = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "types:"+linkDesktopMulticastHelperSyntheticName(left)+":"+linkDesktopMulticastHelperSyntheticName(right))
		return true, nil
	}
	f.H.Body.IsMulticast = func(value any) (any, error) {
		f.Trace = append(f.Trace, "isMC:"+linkDesktopMulticastHelperSyntheticName(value))
		if n, ok := value.(*linkDesktopMulticastHelperSyntheticObject); ok {
			return n, nil
		}
		return nil, nil
	}
	f.H.Body.CastMulticast = func(value any) (any, error) {
		f.Trace = append(f.Trace, "cast:"+linkDesktopMulticastHelperSyntheticName(value))
		return object(value), nil
	}
	f.H.Body.CastDelegate = f.H.Body.CastMulticast
	f.H.IsDelegate = func(value any) (any, error) {
		f.Trace = append(f.Trace, "isDelegate:"+linkDesktopMulticastHelperSyntheticName(value))
		if n, ok := value.(*linkDesktopMulticastHelperSyntheticObject); ok {
			return n, nil
		}
		return nil, nil
	}
	f.H.Body.IsObjectArray = func(value any) (any, error) {
		f.Trace = append(f.Trace, "isArray:"+linkDesktopMulticastHelperSyntheticName(value))
		if a, ok := value.(*linkDesktopMulticastHelperSyntheticArray); ok {
			return a, nil
		}
		return nil, nil
	}
	f.H.Body.ArrayLength = func(value any) (int32, error) {
		a := array(value)
		f.Trace = append(f.Trace, "len:"+a.Name)
		return int32(len(a.Items)), nil
	}
	f.H.Body.ArrayLoad = func(value any, index int32) (any, error) {
		a := array(value)
		f.Trace = append(f.Trace, fmt.Sprintf("load:%s:%d", a.Name, index))
		if index < 0 || int(index) >= len(a.Items) {
			return nil, errors.New("synthetic array load range")
		}
		return a.Items[index], nil
	}
	f.H.Body.ArrayStore = func(value any, index int32, item any) error {
		a := array(value)
		f.Trace = append(f.Trace, fmt.Sprintf("store:%s:%d", a.Name, index))
		if index < 0 || int(index) >= len(a.Items) {
			return errors.New("synthetic array store range")
		}
		a.Items[index] = item
		return nil
	}
	f.H.Body.NewObjectArray = func(length int32) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("newArray:%d", length))
		if length < 0 {
			return nil, errors.New("synthetic negative array length")
		}
		f.Allocated = &linkDesktopMulticastHelperSyntheticArray{Name: "allocated", Items: make([]any, int(length))}
		return f.Allocated, nil
	}
	f.H.ArrayElementAddress = func(value any, index int32) (any, error) {
		a := array(value)
		f.Trace = append(f.Trace, fmt.Sprintf("address:%s:%d", a.Name, index))
		return &linkDesktopMulticastHelperSyntheticAddress{Array: a, Index: index}, nil
	}
	f.H.CompareExchangeObject = func(value, desired, comparand any) (any, error) {
		f.Trace = append(f.Trace, "cas")
		address, ok := value.(*linkDesktopMulticastHelperSyntheticAddress)
		if !ok || address == nil {
			t.Fatal("invalid synthetic address")
		}
		previous := address.Array.Items[address.Index]
		if previous == comparand {
			address.Array.Items[address.Index] = desired
		}
		return previous, nil
	}
	f.H.IntPtrEqual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "ptrEqual")
		return pointer(left) == pointer(right), nil
	}
	f.H.IntPtrNotEqual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "ptrDifferent")
		return pointer(left) != pointer(right), nil
	}
	f.H.ReferenceEqual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "refEqual")
		return left == right, nil
	}
	f.H.IntPtrFromI4 = func(value int32) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("fromI4:%d", value))
		return linkDesktopMulticastHelperSyntheticPointer(uint64(int64(value))), nil
	}
	f.H.ReadIntPtrMValue64 = func(value any) (uint64, error) {
		f.Trace = append(f.Trace, "mValue")
		return uint64(pointer(value)), nil
	}
	f.H.InternalAllocLike = func(value any) (any, error) {
		f.Trace = append(f.Trace, "alloc:"+linkDesktopMulticastHelperSyntheticName(value))
		f.Created = linkDesktopMulticastHelperSyntheticObjectWithName("created")
		return f.Created, nil
	}
	f.H.GetMulticastInvoke = func(value any) (any, error) {
		f.Trace = append(f.Trace, "invoke:"+linkDesktopMulticastHelperSyntheticName(value))
		return linkDesktopMulticastHelperSyntheticPointer(201), nil
	}
	f.H.GetInvokeMethod = func(value any) (any, error) {
		f.Trace = append(f.Trace, "method:"+linkDesktopMulticastHelperSyntheticName(value))
		return linkDesktopMulticastHelperSyntheticPointer(202), nil
	}
	f.H.Body.EqualsVirtual = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "virtual:"+linkDesktopMulticastHelperSyntheticName(left)+":"+linkDesktopMulticastHelperSyntheticName(right))
		return left == right, nil
	}
	f.H.DelegateEqualsBase = func(left, right any) (bool, error) {
		f.Trace = append(f.Trace, "base:"+linkDesktopMulticastHelperSyntheticName(left)+":"+linkDesktopMulticastHelperSyntheticName(right))
		return true, nil
	}
	f.H.IsUnmanagedDirect = func(value any) (bool, error) { f.Trace = append(f.Trace, "unmanagedDirect"); return false, nil }
	f.H.IsUnmanagedVirtual = func(value any) (bool, error) { f.Trace = append(f.Trace, "unmanagedVirtual"); return false, nil }
	return f
}

func (f *linkDesktopMulticastHelperSyntheticFixture) expectTrace(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(f.Trace, want) {
		t.Fatalf("synthetic operation order:\n got %q\nwant %q", f.Trace, want)
	}
}

func linkDesktopMulticastHelperSyntheticExpectNull(t *testing.T, err error) {
	t.Helper()
	var failure *linkDesktopPageFrameworkFailure
	if !errors.As(err, &failure) || failure.Type != "System.NullReferenceException" {
		t.Fatalf("expected late NullReferenceException, got %v", err)
	}
}

func TestLinkDesktopMulticastHelperFirstTrySlotCASAndReload(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	desired := linkDesktopMulticastHelperSyntheticObjectWithName("desired")
	slot := linkDesktopMulticastHelperSyntheticObjectWithName("slot")
	target := &struct{}{}
	desired.Fields[0x04000109], slot.Fields[0x04000109] = target, target
	a := &linkDesktopMulticastHelperSyntheticArray{Name: "slots", Items: []any{nil}}
	ok, err := linkDesktopMulticastTrySetSlot(nil, a, 0, desired, f.H)
	if err != nil || !ok || a.Items[0] != desired {
		t.Fatalf("CAS success: %v %v", ok, err)
	}
	f.expectTrace(t, "load:slots:0", "address:slots:0", "cas")
	f.Trace = nil
	a.Items[0] = nil
	f.H.CompareExchangeObject = func(location, value, comparand any) (any, error) {
		f.Trace = append(f.Trace, "casRace")
		if value != desired || comparand != nil {
			t.Fatal("CAS operands changed")
		}
		address := location.(*linkDesktopMulticastHelperSyntheticAddress)
		address.Array.Items[address.Index] = slot
		return slot, nil
	}
	ok, err = linkDesktopMulticastTrySetSlot(nil, a, 0, desired, f.H)
	if err != nil || !ok {
		t.Fatalf("CAS race then identity checks: %v %v", ok, err)
	}
	f.expectTrace(t, "load:slots:0", "address:slots:0", "casRace", "load:slots:0", "cast:desired", "load:slots:0", "cast:slot", "read:slot:ptr", "read:desired:ptr", "ptrEqual", "read:slot:target", "read:desired:target", "refEqual", "read:slot:aux", "read:desired:aux", "ptrEqual")
	f.Trace = nil
	slot.Fields[0x0400010B] = linkDesktopMulticastHelperSyntheticPointer(99)
	ok, err = linkDesktopMulticastTrySetSlot(nil, a, 0, desired, f.H)
	if err != nil || ok {
		t.Fatalf("pointer mismatch did not short circuit: %v %v", ok, err)
	}
	f.expectTrace(t, "load:slots:0", "load:slots:0", "cast:desired", "load:slots:0", "cast:slot", "read:slot:ptr", "read:desired:ptr", "ptrEqual")
	f.Trace = nil
	slot.Fields[0x0400010B] = desired.Fields[0x0400010B]
	slot.Fields[0x04000109] = desired
	ok, err = linkDesktopMulticastTrySetSlot(nil, a, 0, desired, f.H)
	if err != nil || ok {
		t.Fatalf("target mismatch did not short circuit: %v %v", ok, err)
	}
	f.expectTrace(t, "load:slots:0", "load:slots:0", "cast:desired", "load:slots:0", "cast:slot", "read:slot:ptr", "read:desired:ptr", "ptrEqual", "read:slot:target", "read:desired:target", "refEqual")
	f.Trace = nil
	load := f.H.Body.ArrayLoad
	loads := 0
	f.H.Body.ArrayLoad = func(array any, index int32) (any, error) {
		loads++
		value, err := load(array, index)
		if loads == 3 {
			return nil, err
		}
		return value, err
	}
	ok, err = linkDesktopMulticastTrySetSlot(nil, a, 0, desired, f.H)
	if ok {
		t.Fatal("third array reload null was ignored")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "load:slots:0", "load:slots:0", "cast:desired", "load:slots:0")
}

func TestLinkDesktopMulticastHelperFirstAllocateStoreOrderAndLateFailure(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	source := linkDesktopMulticastHelperSyntheticObjectWithName("source")
	a := &linkDesktopMulticastHelperSyntheticArray{Name: "input", Items: make([]any, 4)}
	value, err := linkDesktopMulticastNew3(source, a, 2, true, f.H)
	if err != nil || value != f.Created || f.Created.Fields[0x04000109] != f.Created || f.Created.Fields[0x04000116] != a || f.Created.Fields[0x04000117] != linkDesktopMulticastHelperSyntheticPointer(2) {
		t.Fatalf("allocation fields: %v", err)
	}
	f.expectTrace(t, "alloc:source", "read:source:ptr", "write:created:ptr", "read:source:aux", "write:created:aux", "write:created:target", "write:created:list", "fromI4:2", "write:created:count")
	f.Trace = nil
	late := errors.New("synthetic IntPtr.fromI4 late failure")
	from := f.H.IntPtrFromI4
	f.H.IntPtrFromI4 = func(count int32) (any, error) { f.Trace = append(f.Trace, "lateFromI4"); return nil, late }
	value, err = linkDesktopMulticastNew3(source, a, 2, true, f.H)
	if value != nil || !errors.Is(err, late) || f.Created.Fields[0x04000116] != a || f.Created.Fields[0x04000109] != f.Created || f.Created.Fields[0x04000117] != linkDesktopMulticastHelperSyntheticPointer(0) {
		t.Fatal("late failure rolled back stores or committed count")
	}
	f.expectTrace(t, "alloc:source", "read:source:ptr", "write:created:ptr", "read:source:aux", "write:created:aux", "write:created:target", "write:created:list", "lateFromI4")
	f.Trace = nil
	f.H.IntPtrFromI4 = from
	value, err = linkDesktopMulticastNew2(source, a, 2, f.H)
	if err != nil || value != f.Created || f.Created.Fields[0x0400010B] != linkDesktopMulticastHelperSyntheticPointer(201) || f.Created.Fields[0x0400010C] != linkDesktopMulticastHelperSyntheticPointer(202) {
		t.Fatalf("New2 did not select real New3 false: %v", err)
	}
	f.expectTrace(t, "alloc:source", "invoke:source", "write:created:ptr", "method:source", "write:created:aux", "write:created:target", "write:created:list", "fromI4:2", "write:created:count")
	f.Trace = nil
	f.H.InternalAllocLike = func(any) (any, error) { f.Trace = append(f.Trace, "allocNull"); return nil, nil }
	value, err = linkDesktopMulticastNew2(source, a, 2, f.H)
	if value != nil {
		t.Fatal("null allocated receiver returned")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "allocNull", "invoke:source")
}

func TestLinkDesktopMulticastHelperFirstDeleteCurrentCapacityAndPartialCopy(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	source := linkDesktopMulticastHelperSyntheticObjectWithName("source")
	current := &linkDesktopMulticastHelperSyntheticArray{Name: "current", Items: make([]any, 16)}
	argument := &linkDesktopMulticastHelperSyntheticArray{Name: "argument", Items: []any{"a", "b", "c", "d"}}
	source.Fields[0x04000116] = current
	value, err := linkDesktopMulticastDeleteList(source, argument, 4, 1, 1, f.H)
	if err != nil || value != f.Allocated || len(f.Allocated.Items) != 4 || !slices.Equal(f.Allocated.Items, []any{"a", "c", "d", nil}) {
		t.Fatalf("current capacity/argument copy: %v", err)
	}
	f.expectTrace(t, "read:source:list", "isArray:current", "len:current", "newArray:4", "load:argument:0", "store:allocated:0", "load:argument:2", "store:allocated:1", "load:argument:3", "store:allocated:2")
	f.Trace = nil
	late := errors.New("synthetic second store failure")
	store := f.H.Body.ArrayStore
	f.H.Body.ArrayStore = func(array any, index int32, item any) error {
		if index == 1 {
			f.Trace = append(f.Trace, "store:allocated:1")
			return late
		}
		return store(array, index, item)
	}
	value, err = linkDesktopMulticastDeleteList(source, argument, 4, 1, 1, f.H)
	if value != nil || !errors.Is(err, late) || f.Allocated.Items[0] != "a" || f.Allocated.Items[1] != nil || source.Fields[0x04000116] != current {
		t.Fatal("partial array copy side effects changed")
	}
	f.expectTrace(t, "read:source:list", "isArray:current", "len:current", "newArray:4", "load:argument:0", "store:allocated:0", "load:argument:2", "store:allocated:1")
	f.Trace = nil
	source.Fields[0x04000116] = source
	value, err = linkDesktopMulticastDeleteList(source, argument, 4, 1, 1, f.H)
	if value != nil {
		t.Fatal("invalid current list ignored in favor of argument")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "read:source:list", "isArray:source")
}

func TestLinkDesktopMulticastHelperFirstEqualListsLoadOrder(t *testing.T) {
	for _, count := range []int32{0, -1} {
		ok, err := linkDesktopMulticastEqualLists(nil, nil, nil, -2147483648, count, linkDesktopMulticastHelperSteps{})
		if err != nil || !ok {
			t.Fatalf("count %d touched receiver/arrays: %v", count, err)
		}
	}
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	left := &linkDesktopMulticastHelperSyntheticArray{Name: "left", Items: []any{nil}}
	right := &linkDesktopMulticastHelperSyntheticArray{Name: "right", Items: []any{nil}}
	ok, err := linkDesktopMulticastEqualLists(nil, left, right, 0, 1, f.H)
	if ok {
		t.Fatal("null left item was accepted as Equals receiver")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "load:left:0", "load:right:0")
	f.Trace = nil
	late := errors.New("synthetic right load failed before receiver null check")
	load := f.H.Body.ArrayLoad
	f.H.Body.ArrayLoad = func(array any, index int32) (any, error) {
		value, err := load(array, index)
		if array == right {
			return nil, late
		}
		return value, err
	}
	ok, err = linkDesktopMulticastEqualLists(nil, left, right, 0, 1, f.H)
	if ok || !errors.Is(err, late) {
		t.Fatalf("left null wrongly preceded right load failure: %v", err)
	}
	f.expectTrace(t, "load:left:0", "load:right:0")
	f.Trace = nil
	f.H.Body.ArrayLoad = load
	item := linkDesktopMulticastHelperSyntheticObjectWithName("item")
	other := linkDesktopMulticastHelperSyntheticObjectWithName("other")
	left.Items, right.Items = []any{other, item, other}, []any{item, item}
	ok, err = linkDesktopMulticastEqualLists(nil, left, right, 1, 2, f.H)
	if err != nil || ok {
		t.Fatalf("ordered Equals did not stop on mismatch: %v", err)
	}
	f.expectTrace(t, "load:left:1", "load:right:0", "virtual:item:item", "load:left:2", "load:right:1", "virtual:other:item")
}

func TestLinkDesktopMulticastHelperFirstEqualsDirectVirtualAndReload(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	source := linkDesktopMulticastHelperSyntheticObjectWithName("source")
	other := linkDesktopMulticastHelperSyntheticObjectWithName("other")
	source.Fields[0x04000117] = linkDesktopMulticastHelperSyntheticPointer(1)
	f.H.IsUnmanagedDirect = func(any) (bool, error) { f.Trace = append(f.Trace, "unmanagedDirect"); return true, nil }
	f.H.IsUnmanagedVirtual = func(value any) (bool, error) {
		if value != other {
			t.Fatal("wrong virtual unmanaged receiver")
		}
		f.Trace = append(f.Trace, "unmanagedVirtual")
		return true, nil
	}
	f.H.GetUnmanagedCallSiteDirect = func(value any) (any, error) {
		if value != source {
			t.Fatal("wrong direct callsite receiver")
		}
		f.Trace = append(f.Trace, "siteDirect")
		return linkDesktopMulticastHelperSyntheticPointer(44), nil
	}
	f.H.GetUnmanagedCallSiteVirtual = func(value any) (any, error) {
		if value != other {
			t.Fatal("wrong virtual callsite receiver")
		}
		f.Trace = append(f.Trace, "siteVirtual")
		return linkDesktopMulticastHelperSyntheticPointer(44), nil
	}
	ok, err := linkDesktopMulticastEquals(source, other, f.H)
	if err != nil || !ok {
		t.Fatalf("unmanaged branch: %v", err)
	}
	f.expectTrace(t, "types:source:other", "isMC:other", "read:source:count", "fromI4:0", "ptrDifferent", "read:source:list", "unmanagedDirect", "unmanagedVirtual", "read:source:ptr", "read:other:ptr", "ptrDifferent", "siteDirect", "siteVirtual", "ptrDifferent")
	f.Trace = nil
	input := linkDesktopMulticastHelperSyntheticObjectWithName("input")
	f.H.Body.IsMulticast = func(value any) (any, error) { f.Trace = append(f.Trace, "isMC:input"); return other, nil }
	f.H.IsUnmanagedDirect = func(any) (bool, error) { f.Trace = append(f.Trace, "unmanagedDirect"); return false, nil }
	f.H.Body.EqualsVirtual = func(any, any) (bool, error) {
		t.Fatal("direct Delegate.Equals was changed to virtual recursion")
		return false, nil
	}
	ok, err = linkDesktopMulticastEquals(source, input, f.H)
	if err != nil || !ok {
		t.Fatalf("base direct branch: %v", err)
	}
	f.expectTrace(t, "types:source:input", "isMC:input", "read:source:count", "fromI4:0", "ptrDifferent", "read:source:list", "unmanagedDirect", "base:source:input")
	f = newLinkDesktopMulticastHelperSyntheticFixture(t)
	source.Fields[0x04000117] = linkDesktopMulticastHelperSyntheticPointer(0)
	branch := linkDesktopMulticastHelperSyntheticObjectWithName("branch")
	current := linkDesktopMulticastHelperSyntheticObjectWithName("current")
	other.Fields[0x04000116] = current
	read := f.H.ReadField
	reads := 0
	f.H.ReadField = func(value any, token uint32) (any, error) {
		result, err := read(value, token)
		if value == source && token == 0x04000116 {
			reads++
			if reads == 1 {
				return branch, err
			}
			return current, err
		}
		return result, err
	}
	ok, err = linkDesktopMulticastEquals(source, other, f.H)
	if err != nil || !ok || reads != 2 {
		t.Fatalf("list branch reused prior field value: %v", err)
	}
	f.expectTrace(t, "types:source:other", "isMC:other", "read:source:count", "fromI4:0", "ptrDifferent", "read:source:list", "read:source:list", "read:other:list", "virtual:current:current", "base:source:other")
}

func TestLinkDesktopMulticastHelperFirstEqualsSecondIsinstAndLateNull(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	source := linkDesktopMulticastHelperSyntheticObjectWithName("source")
	other := linkDesktopMulticastHelperSyntheticObjectWithName("other")
	other.Fields[0x04000117] = linkDesktopMulticastHelperSyntheticPointer(1)
	first := linkDesktopMulticastHelperSyntheticObjectWithName("first")
	second := linkDesktopMulticastHelperSyntheticObjectWithName("second")
	read := f.H.ReadField
	listReads := 0
	f.H.ReadField = func(value any, token uint32) (any, error) {
		result, err := read(value, token)
		if value == other && token == 0x04000116 {
			listReads++
			if listReads == 2 {
				return first, err
			}
			if listReads == 3 {
				return second, err
			}
		}
		return result, err
	}
	casts := 0
	f.H.IsDelegate = func(value any) (any, error) {
		casts++
		f.Trace = append(f.Trace, "isDelegate:"+linkDesktopMulticastHelperSyntheticName(value))
		if casts == 1 {
			return value, nil
		}
		return nil, nil
	}
	ok, err := linkDesktopMulticastEquals(source, other, f.H)
	if ok || casts != 2 || listReads != 3 {
		t.Fatal("second isinst receiver was cached or skipped")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "types:source:other", "isMC:other", "read:source:count", "fromI4:0", "ptrDifferent", "read:source:list", "read:other:list", "read:other:count", "fromI4:0", "ptrDifferent", "read:other:list", "isDelegate:first", "read:other:list", "isDelegate:second")
	f = newLinkDesktopMulticastHelperSyntheticFixture(t)
	read = f.H.ReadField
	listReads = 0
	f.H.ReadField = func(value any, token uint32) (any, error) {
		result, err := read(value, token)
		if value == source && token == 0x04000116 {
			listReads++
			if listReads == 1 {
				return first, err
			}
			return nil, err
		}
		return result, err
	}
	ok, err = linkDesktopMulticastEquals(source, other, f.H)
	if ok {
		t.Fatal("changed null field accepted as virtual receiver")
	}
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "types:source:other", "isMC:other", "read:source:count", "fromI4:0", "ptrDifferent", "read:source:list", "read:source:list", "read:other:list")
}

func TestLinkDesktopMulticastHelperFirstCheckedIntPtr64(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	valid := []struct {
		Bits uint64
		Want int32
	}{
		{0, 0}, {1, 1}, {2147483647, 2147483647}, {0xffffffff80000000, -2147483648}, {0xffffffffffffffff, -1},
	}
	for _, sample := range valid {
		f.Trace = nil
		value, err := linkDesktopMulticastIntPtrToI4(linkDesktopMulticastHelperSyntheticPointer(sample.Bits), f.H)
		if err != nil || value != sample.Want {
			t.Fatalf("signed checked I4 bits %016X: got %d %v", sample.Bits, value, err)
		}
		f.expectTrace(t, "mValue")
	}
	thrown := errors.New("synthetic original overflow text")
	f.H.NewOverflowException = func() (error, error) { f.Trace = append(f.Trace, "overflow"); return thrown, nil }
	for _, bits := range []uint64{2147483648, 0xffffffff7fffffff, 0x8000000000000000} {
		f.Trace = nil
		_, err := linkDesktopMulticastIntPtrToI4(linkDesktopMulticastHelperSyntheticPointer(bits), f.H)
		if !errors.Is(err, thrown) {
			t.Fatalf("overflow bits %016X: %v", bits, err)
		}
		f.expectTrace(t, "mValue", "overflow")
	}
	f.Trace = nil
	f.H.NewOverflowException = nil
	_, err := linkDesktopMulticastIntPtrToI4(linkDesktopMulticastHelperSyntheticPointer(2147483648), f.H)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing overflow provider: %v", err)
	}
	f.expectTrace(t, "mValue")
	f.Trace = nil
	callFailure := errors.New("synthetic overflow construction failure")
	f.H.NewOverflowException = func() (error, error) { f.Trace = append(f.Trace, "overflowFailed"); return thrown, callFailure }
	_, err = linkDesktopMulticastIntPtrToI4(linkDesktopMulticastHelperSyntheticPointer(2147483648), f.H)
	if !errors.Is(err, callFailure) {
		t.Fatalf("overflow construction failure was replaced: %v", err)
	}
	f.expectTrace(t, "mValue", "overflowFailed")
	f.Trace = nil
	f.H.NewOverflowException = func() (error, error) { f.Trace = append(f.Trace, "overflowNull"); return nil, nil }
	_, err = linkDesktopMulticastIntPtrToI4(linkDesktopMulticastHelperSyntheticPointer(2147483648), f.H)
	linkDesktopMulticastHelperSyntheticExpectNull(t, err)
	f.expectTrace(t, "mValue", "overflowNull")
	f.Trace = nil
	readFailure := errors.New("synthetic pointer field load failure")
	f.H.ReadIntPtrMValue64 = func(any) (uint64, error) { f.Trace = append(f.Trace, "mValueFailed"); return 2147483648, readFailure }
	_, err = linkDesktopMulticastIntPtrToI4(nil, f.H)
	if !errors.Is(err, readFailure) {
		t.Fatalf("pointer field failure replaced: %v", err)
	}
	f.expectTrace(t, "mValueFailed")
	f.H.ReadIntPtrMValue64 = nil
	_, err = linkDesktopMulticastIntPtrToI4(nil, f.H)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing pointer field provider: %v", err)
	}
}

func TestLinkDesktopMulticastHelperFirstBinderSameStorageAndFreshGate(t *testing.T) {
	f := newLinkDesktopMulticastHelperSyntheticFixture(t)
	source := linkDesktopMulticastHelperSyntheticObjectWithName("source")
	a := &linkDesktopMulticastHelperSyntheticArray{Name: "original", Items: make([]any, 8)}
	b, err := bindLinkDesktopMulticastHelperBodies(f.H)
	if err != nil {
		t.Fatalf("fresh helper binding: %v", err)
	}
	created, err := b.NewMulticast2(source, a, 4)
	if err != nil || created != f.Created {
		t.Fatalf("bound New2: %v", err)
	}
	value, err := b.InvocationList(created)
	if err != nil || value != a {
		t.Fatalf("body field did not see helper store: %v", err)
	}
	count, err := b.InvocationCount(created)
	if err != nil {
		t.Fatalf("body count field: %v", err)
	}
	i4, err := b.IntPtrToI4(count)
	if err != nil || i4 != 4 {
		t.Fatalf("bound checked conversion: %d %v", i4, err)
	}
	f.expectTrace(t, "alloc:source", "invoke:source", "write:created:ptr", "method:source", "write:created:aux", "write:created:target", "write:created:list", "fromI4:4", "write:created:count", "read:created:list", "read:created:count", "mValue")
	f.Trace = nil
	changed := &linkDesktopMulticastHelperSyntheticArray{Name: "changed", Items: make([]any, 16)}
	f.Created.Fields[0x04000116] = changed
	argument := &linkDesktopMulticastHelperSyntheticArray{Name: "argument", Items: []any{"a", "b", "c", "d"}}
	value, err = b.DeleteFromInvocationList(created, argument, 4, 1, 1)
	if err != nil || value != f.Allocated || len(f.Allocated.Items) != 4 {
		t.Fatalf("helper did not reread shared body field storage: %v", err)
	}
	f.expectTrace(t, "read:created:list", "isArray:changed", "len:changed", "newArray:4", "load:argument:0", "store:allocated:0", "load:argument:2", "store:allocated:1", "load:argument:3", "store:allocated:2")
	f.Trace = nil
	nondelegate := &struct{ Marker int }{1}
	ok, err := b.EqualsVirtual(nondelegate, nondelegate)
	if err != nil || !ok {
		t.Fatalf("Object.Equals provider was replaced: %v", err)
	}
	f.expectTrace(t, "virtual:nondelegate:nondelegate")
	f.Trace = nil
	slots := &linkDesktopMulticastHelperSyntheticArray{Name: "slots", Items: []any{nil}}
	ok, err = b.TrySetSlot(source, slots, 0, source)
	if err != nil || !ok || slots.Items[0] != source {
		t.Fatalf("bound TrySetSlot: %v", err)
	}
	f.expectTrace(t, "load:slots:0", "address:slots:0", "cas")
	if b.NewMulticast3 == nil || b.EqualInvocationLists == nil {
		t.Fatal("real helper slots missing")
	}
	for slot := 0; slot < 8; slot++ {
		occupied := f.H
		called := false
		switch slot {
		case 0:
			occupied.Body.InvocationList = func(any) (any, error) { called = true; return nil, nil }
		case 1:
			occupied.Body.InvocationCount = func(any) (any, error) { called = true; return nil, nil }
		case 2:
			occupied.Body.IntPtrToI4 = func(any) (int32, error) { called = true; return 0, nil }
		case 3:
			occupied.Body.TrySetSlot = func(any, any, int32, any) (bool, error) { called = true; return false, nil }
		case 4:
			occupied.Body.NewMulticast2 = func(any, any, int32) (any, error) { called = true; return nil, nil }
		case 5:
			occupied.Body.NewMulticast3 = func(any, any, int32, bool) (any, error) { called = true; return nil, nil }
		case 6:
			occupied.Body.DeleteFromInvocationList = func(any, any, int32, int32, int32) (any, error) { called = true; return nil, nil }
		case 7:
			occupied.Body.EqualInvocationLists = func(any, any, any, int32, int32) (bool, error) { called = true; return false, nil }
		}
		result, err := bindLinkDesktopMulticastHelperBodies(occupied)
		if !errors.Is(err, errLinkDesktopStateObjectPending) || called || result.InvocationList != nil || result.NewMulticast2 != nil {
			t.Fatalf("occupied slot %d was replaced or entered: %v", slot, err)
		}
	}
	missing := f.H
	missing.ReadField = nil
	_, err = bindLinkDesktopMulticastHelperBodies(missing)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing same field read host accepted: %v", err)
	}
	missing = f.H
	missing.WriteField = nil
	_, err = bindLinkDesktopMulticastHelperBodies(missing)
	if !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("missing same field store host accepted: %v", err)
	}
}
