package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// ALL objects, arrays, field/type/native/helper callbacks and pointer equality
// below are SYNTHETIC. Only the two saved body control flows are under test;
// these fixtures do not qualify CLR array/delegate identity or real Page/HTTP.
type linkDesktopMulticastBodySyntheticDelegate struct {
	Label string
	List  any
	Count int32
}

type linkDesktopMulticastBodySyntheticArray struct{ Items []any }

type linkDesktopMulticastBodySyntheticFixture struct {
	Steps                   linkDesktopMulticastBodySteps
	New2, New3, Allocations int
	LastReceiver            any
	LastArray               *linkDesktopMulticastBodySyntheticArray
	LastCount               int32
	Result                  *linkDesktopMulticastBodySyntheticDelegate
}

func newLinkDesktopMulticastBodySyntheticFixture(t *testing.T) *linkDesktopMulticastBodySyntheticFixture {
	t.Helper()
	f := &linkDesktopMulticastBodySyntheticFixture{}
	array := func(value any) *linkDesktopMulticastBodySyntheticArray {
		a, ok := value.(*linkDesktopMulticastBodySyntheticArray)
		if !ok || a == nil {
			t.Fatal("unknown synthetic array")
		}
		return a
	}
	delegate := func(value any) *linkDesktopMulticastBodySyntheticDelegate {
		d, ok := value.(*linkDesktopMulticastBodySyntheticDelegate)
		if !ok || d == nil {
			t.Fatal("unknown synthetic delegate")
		}
		return d
	}
	create := func(receiver, value any, count int32) (any, error) {
		f.LastReceiver, f.LastArray, f.LastCount = receiver, array(value), count
		f.Result = &linkDesktopMulticastBodySyntheticDelegate{Label: "synthetic result", List: value, Count: count}
		return f.Result, nil
	}
	f.Steps = linkDesktopMulticastBodySteps{
		InternalEqualTypes: func(any, any) (bool, error) { return true, nil },
		CastMulticast:      func(value any) (any, error) { return delegate(value), nil },
		IsMulticast: func(value any) (any, error) {
			if d, ok := value.(*linkDesktopMulticastBodySyntheticDelegate); ok {
				return d, nil
			}
			return nil, nil
		},
		CastDelegate:    func(value any) (any, error) { return delegate(value), nil },
		InvocationList:  func(value any) (any, error) { return delegate(value).List, nil },
		InvocationCount: func(value any) (any, error) { return delegate(value).Count, nil },
		IsObjectArray: func(value any) (any, error) {
			if a, ok := value.(*linkDesktopMulticastBodySyntheticArray); ok {
				return a, nil
			}
			return nil, nil
		},
		IntPtrToI4: func(value any) (int32, error) {
			count, ok := value.(int32)
			if !ok {
				t.Fatal("unknown synthetic native-int value")
			}
			return count, nil
		},
		NewObjectArray: func(length int32) (any, error) {
			if length < 0 {
				t.Fatal("fixture was asked to allocate negative length")
			}
			f.Allocations++
			return &linkDesktopMulticastBodySyntheticArray{Items: make([]any, int(length))}, nil
		},
		ArrayLength: func(value any) (int32, error) { return int32(len(array(value).Items)), nil },
		ArrayLoad: func(value any, index int32) (any, error) {
			a := array(value)
			if index < 0 || int(index) >= len(a.Items) {
				t.Fatal("synthetic load index out of range")
			}
			return a.Items[index], nil
		},
		ArrayStore: func(value any, index int32, item any) error {
			a := array(value)
			if index < 0 || int(index) >= len(a.Items) {
				t.Fatal("synthetic store index out of range")
			}
			a.Items[index] = item
			return nil
		},
		TrySetSlot: func(_ any, value any, index int32, item any) (bool, error) {
			a := array(value)
			if index < 0 || int(index) >= len(a.Items) {
				t.Fatal("synthetic slot index out of range")
			}
			a.Items[index] = item
			return true, nil
		},
		NewMulticast2: func(receiver, value any, count int32) (any, error) { f.New2++; return create(receiver, value, count) },
		NewMulticast3: func(receiver, value any, count int32, flag bool) (any, error) {
			if !flag {
				t.Fatal("three-argument construction changed its true operand")
			}
			f.New3++
			return create(receiver, value, count)
		},
		EqualsVirtual: func(receiver, value any) (bool, error) { return receiver == value, nil },
		DeleteFromInvocationList: func(_ any, value any, count, index, remove int32) (any, error) {
			a := array(value)
			if index < 0 || remove < 0 || index+remove > count || int(count) > len(a.Items) {
				t.Fatal("bad synthetic deletion operands")
			}
			items := append([]any{}, a.Items[:index]...)
			items = append(items, a.Items[index+remove:count]...)
			return &linkDesktopMulticastBodySyntheticArray{Items: items}, nil
		},
		EqualInvocationLists: func(_ any, left, right any, index, count int32) (bool, error) {
			a, b := array(left), array(right)
			if index < 0 || count < 0 || int(index+count) > len(a.Items) || int(count) > len(b.Items) {
				t.Fatal("bad synthetic list comparison operands")
			}
			return slices.Equal(a.Items[index:index+count], b.Items[:count]), nil
		},
	}
	return f
}

func TestLinkDesktopMulticastBodyFirstCombineNullAndTypeGate(t *testing.T) {
	source, follow := &linkDesktopMulticastBodySyntheticDelegate{Label: "source"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "follow"}
	var typedNull *linkDesktopMulticastBodySyntheticDelegate
	for _, null := range []any{nil, typedNull} {
		if got, err := linkDesktopMulticastCombineImpl(source, null, linkDesktopMulticastBodySteps{}); err != nil || got != source {
			t.Fatal("follow-null CombineImpl reached an external operation")
		}
	}
	if _, err := linkDesktopMulticastCombineImpl(source, follow, linkDesktopMulticastBodySteps{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("missing native type operation was guessed")
	}
	nativeFailure, resourceFailure := errors.New("synthetic native failure"), errors.New("synthetic resource failure")
	ctorFailure, thrown := errors.New("synthetic constructor failure"), errors.New("synthetic thrown object")
	message := legacy.Text{0x0041, 0xD800, 0x0000}
	for _, test := range []struct{ native, resource, ctor error }{{}, {native: nativeFailure}, {resource: resourceFailure}, {ctor: ctorFailure}} {
		trace := []string{}
		s := linkDesktopMulticastBodySteps{
			InternalEqualTypes: func(a, b any) (bool, error) {
				trace = append(trace, "types")
				if a != source || b != follow {
					t.Fatal("type gate operands changed")
				}
				return false, test.native
			},
			GetResourceString: func(key legacy.Text) (legacy.Text, error) {
				trace = append(trace, "resource")
				if !slices.Equal(key, legacy.TextFromString("Arg_DlgtTypeMis")) {
					t.Fatal("resource key became guessed error text")
				}
				return message, test.resource
			},
			NewArgumentException: func(text legacy.Text) (error, error) {
				trace = append(trace, "ctor")
				if !slices.Equal(text, message) || &text[0] != &message[0] {
					t.Fatal("resource result reference changed")
				}
				return thrown, test.ctor
			},
			CastMulticast: func(any) (any, error) { t.Fatal("mismatch reached castclass"); return nil, nil },
		}
		got, err := linkDesktopMulticastCombineImpl(source, follow, s)
		want, order := thrown, []string{"types", "resource", "ctor"}
		if test.native != nil {
			want, order = nativeFailure, []string{"types"}
		} else if test.resource != nil {
			want, order = resourceFailure, []string{"types", "resource"}
		} else if test.ctor != nil {
			want = ctorFailure
		}
		if got != nil || err != want || !slices.Equal(trace, order) {
			t.Fatal("type mismatch changed call order or failure identity")
		}
	}
	castFailure := errors.New("synthetic cast failure")
	s := linkDesktopMulticastBodySteps{InternalEqualTypes: func(any, any) (bool, error) { return true, nil }, CastMulticast: func(any) (any, error) { return nil, castFailure }}
	if got, err := linkDesktopMulticastCombineImpl(source, follow, s); got != nil || err != castFailure {
		t.Fatal("cast failure changed after passing type gate")
	}
}

func TestLinkDesktopMulticastBodyFirstCombineFreshAndCapturedFollowArray(t *testing.T) {
	a, b := &linkDesktopMulticastBodySyntheticDelegate{Label: "a"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "b"}
	for _, multiple := range []bool{false, true} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		source := &linkDesktopMulticastBodySyntheticDelegate{Label: "source", List: &struct{ Marker int }{1}}
		follow := &linkDesktopMulticastBodySyntheticDelegate{Label: "follow"}
		want := []any{source, follow}
		if multiple {
			captured := &linkDesktopMulticastBodySyntheticArray{Items: []any{a, b}}
			follow.List, follow.Count = captured, 2
			want = []any{source, a, b}
			load := f.Steps.ArrayLoad
			f.Steps.ArrayLoad = func(value any, index int32) (any, error) {
				if value != captured {
					t.Fatal("follow field was reloaded during its captured-array copy")
				}
				follow.List = &linkDesktopMulticastBodySyntheticArray{Items: []any{b, a}}
				return load(value, index)
			}
		}
		got, err := linkDesktopMulticastCombineImpl(source, follow, f.Steps)
		if err != nil || got != f.Result || f.New2 != 1 || f.New3 != 0 || f.Allocations != 1 || f.LastReceiver != source || f.LastCount != int32(len(want)) || !slices.Equal(f.LastArray.Items, want) {
			t.Fatal("fresh Combine changed array contents, identities or two-argument construction")
		}
	}
}

func TestLinkDesktopMulticastBodyFirstCombineReusePartialWritesAndGrowth(t *testing.T) {
	a, b, c, d, e := &linkDesktopMulticastBodySyntheticDelegate{Label: "a"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "b"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "c"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "d"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "e"}
	f := newLinkDesktopMulticastBodySyntheticFixture(t)
	captured := &linkDesktopMulticastBodySyntheticArray{Items: []any{a, b, nil, nil}}
	replacement := &linkDesktopMulticastBodySyntheticArray{Items: []any{e, e, e, e}}
	source := &linkDesktopMulticastBodySyntheticDelegate{List: captured, Count: 2}
	follow := &linkDesktopMulticastBodySyntheticDelegate{List: &linkDesktopMulticastBodySyntheticArray{Items: []any{c, d}}, Count: 2}
	indices := []int32{}
	f.Steps.TrySetSlot = func(receiver, value any, index int32, item any) (bool, error) {
		if receiver != source || value != captured {
			t.Fatal("reuse lost captured receiver/array")
		}
		indices = append(indices, index)
		source.List, source.Count = replacement, 99
		if index == 2 {
			captured.Items[index] = item
			return true, nil
		}
		if index != 3 || item != d {
			t.Fatal("reuse did not advance to the second follow item")
		}
		captured.Items[index] = e
		return false, nil
	}
	got, err := linkDesktopMulticastCombineImpl(source, follow, f.Steps)
	if err != nil || got != f.Result || !slices.Equal(indices, []int32{2, 3}) || f.LastArray == captured || f.LastArray == replacement || !slices.Equal(f.LastArray.Items, []any{a, b, c, d}) || !slices.Equal(captured.Items, []any{a, b, c, e}) || f.LastCount != 4 || f.New3 != 1 || f.New2 != 0 || f.Allocations != 1 {
		t.Fatal("failed reuse rolled back partial writes or reloaded fields during fallback")
	}
	for _, growth := range []bool{false, true} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		items := []any{a, b, nil, nil}
		if growth {
			items = []any{a, b}
		}
		array := &linkDesktopMulticastBodySyntheticArray{Items: items}
		source := &linkDesktopMulticastBodySyntheticDelegate{List: array, Count: 2}
		follow := c
		wantCount, wantLength := int32(3), 4
		want := []any{a, b, c, nil}
		if growth {
			follow = &linkDesktopMulticastBodySyntheticDelegate{List: &linkDesktopMulticastBodySyntheticArray{Items: []any{c, d, e}}, Count: 3}
			wantCount, wantLength, want = 5, 8, []any{a, b, c, d, e, nil, nil, nil}
			f.Steps.TrySetSlot = func(any, any, int32, any) (bool, error) {
				t.Fatal("insufficient capacity entered slot reuse")
				return false, nil
			}
		}
		got, err := linkDesktopMulticastCombineImpl(source, follow, f.Steps)
		if err != nil || got != f.Result || f.LastCount != wantCount || len(f.LastArray.Items) != wantLength || !slices.Equal(f.LastArray.Items, want) || f.New3 != 1 || (!growth && (f.LastArray != array || f.Allocations != 0)) || (growth && (f.LastArray == array || f.Allocations != 1)) {
			t.Fatal("successful reuse or doubling growth changed captured contents/capacity")
		}
	}
}

func TestLinkDesktopMulticastBodyFirstRemoveSingleAndLastItemMatch(t *testing.T) {
	source := &linkDesktopMulticastBodySyntheticDelegate{Label: "source"}
	f := newLinkDesktopMulticastBodySyntheticFixture(t)
	f.Steps.InvocationList = func(any) (any, error) { t.Fatal("failed isinst entered field read"); return nil, nil }
	for _, value := range []any{nil, &struct{ Marker int }{1}} {
		if got, err := linkDesktopMulticastRemoveImpl(source, value, f.Steps); err != nil || got != source {
			t.Fatal("non-Multicast value did not return this")
		}
	}
	needle, proxy, other := &linkDesktopMulticastBodySyntheticDelegate{Label: "needle"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "proxy"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "other"}
	for _, equal := range []bool{false, true} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		f.Steps.IsMulticast = func(value any) (any, error) {
			if value != needle {
				t.Fatal("wrong isinst input")
			}
			return proxy, nil
		}
		f.Steps.EqualsVirtual = func(receiver, value any) (bool, error) {
			if receiver != source || value != needle {
				t.Fatal("single removal replaced arg1 with its isinst local")
			}
			return equal, nil
		}
		got, err := linkDesktopMulticastRemoveImpl(source, needle, f.Steps)
		want := any(source)
		if equal {
			want = nil
		}
		if err != nil || got != want || f.Allocations != 0 {
			t.Fatal("singlecast comparison changed the null/this branch")
		}
	}
	for _, two := range []bool{false, true} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		items := []any{needle, other, other, needle}
		if two {
			items = []any{needle, other}
		}
		array := &linkDesktopMulticastBodySyntheticArray{Items: items}
		source := &linkDesktopMulticastBodySyntheticDelegate{List: array, Count: int32(len(items))}
		f.Steps.IsMulticast = func(any) (any, error) { return proxy, nil }
		compared := []any{}
		f.Steps.EqualsVirtual = func(receiver, value any) (bool, error) {
			if receiver != needle {
				t.Fatal("array removal virtual receiver is not original arg1")
			}
			compared = append(compared, value)
			return value == needle, nil
		}
		delete := f.Steps.DeleteFromInvocationList
		f.Steps.DeleteFromInvocationList = func(receiver, value any, count, index, remove int32) (any, error) {
			if receiver != source || value != array || count != 4 || index != 3 || remove != 1 {
				t.Fatal("single-item removal did not select the last matching position")
			}
			return delete(receiver, value, count, index, remove)
		}
		got, err := linkDesktopMulticastRemoveImpl(source, needle, f.Steps)
		if two {
			if err != nil || got != other || f.New3 != 0 || !slices.Equal(compared, []any{other, needle}) {
				t.Fatal("count-two removal did not return the other existing entry")
			}
		} else if err != nil || got != f.Result || f.LastCount != 3 || !slices.Equal(compared, []any{needle}) || !slices.Equal(f.LastArray.Items, []any{needle, other, other}) {
			t.Fatal("last-item removal changed search direction or reconstruction")
		}
	}
}

func TestLinkDesktopMulticastBodyFirstRemoveLastSubstringAndReductions(t *testing.T) {
	a, b, x := &linkDesktopMulticastBodySyntheticDelegate{Label: "a"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "b"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "x"}
	for _, test := range []struct {
		source, value []any
		indices       []int32
		result        any
		count         int32
	}{
		{source: []any{a, b, a, b, a, b}, value: []any{a, b}, indices: []int32{4}, count: 4},
		{source: []any{a, b}, value: []any{a, b}, indices: []int32{0}},
		{source: []any{x, a, b}, value: []any{a, b}, indices: []int32{1}, result: x},
		{source: []any{a, b, x}, value: []any{a, b}, indices: []int32{1, 0}, result: x},
		{source: []any{a, b, x}, value: []any{b, a}, indices: []int32{1, 0}, count: -1},
	} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		array := &linkDesktopMulticastBodySyntheticArray{Items: test.source}
		source := &linkDesktopMulticastBodySyntheticDelegate{List: array, Count: int32(len(test.source))}
		value := &linkDesktopMulticastBodySyntheticDelegate{List: &linkDesktopMulticastBodySyntheticArray{Items: test.value}, Count: int32(len(test.value))}
		indices := []int32{}
		compare := f.Steps.EqualInvocationLists
		f.Steps.EqualInvocationLists = func(receiver, left, right any, index, count int32) (bool, error) {
			if receiver != source || left != array || right != value.List || count != value.Count {
				t.Fatal("substring comparison changed receiver/array/count")
			}
			indices = append(indices, index)
			return compare(receiver, left, right, index, count)
		}
		delete := f.Steps.DeleteFromInvocationList
		f.Steps.DeleteFromInvocationList = func(receiver, list any, count, index, remove int32) (any, error) {
			if test.count != 4 || index != 4 || remove != 2 {
				t.Fatal("substring reduction unexpectedly deleted or chose a first match")
			}
			return delete(receiver, list, count, index, remove)
		}
		got, err := linkDesktopMulticastRemoveImpl(source, value, f.Steps)
		want := test.result
		if test.count == 4 {
			want = f.Result
		} else if test.count == -1 {
			want = source
		}
		if err != nil || got != want || !slices.Equal(indices, test.indices) || (test.count == 4 && (f.New3 != 1 || f.LastCount != 4 || !slices.Equal(f.LastArray.Items, []any{a, b, a, b}))) || (test.count != 4 && f.New3 != 0) {
			t.Fatal("substring search changed last-match/null/one-entry/rebuild behavior")
		}
	}
}

func TestLinkDesktopMulticastBodyFirstReloadPendingAndLateFailures(t *testing.T) {
	a, b, c, mutation := &linkDesktopMulticastBodySyntheticDelegate{Label: "a"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "b"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "c"}, &linkDesktopMulticastBodySyntheticDelegate{Label: "mutation"}
	f := newLinkDesktopMulticastBodySyntheticFixture(t)
	sourceArray := &linkDesktopMulticastBodySyntheticArray{Items: []any{a, b, c, a}}
	initial, second, third := &linkDesktopMulticastBodySyntheticArray{Items: []any{a, b}}, &linkDesktopMulticastBodySyntheticArray{Items: []any{b, c}}, &linkDesktopMulticastBodySyntheticArray{Items: []any{c, a}}
	source := &linkDesktopMulticastBodySyntheticDelegate{List: sourceArray, Count: 4}
	value := &linkDesktopMulticastBodySyntheticDelegate{List: initial, Count: 2}
	reads := 0
	field := f.Steps.InvocationList
	f.Steps.InvocationList = func(receiver any) (any, error) {
		if receiver != value {
			return field(receiver)
		}
		reads++
		if reads == 1 {
			return initial, nil
		}
		if reads == 2 {
			return second, nil
		}
		if reads == 3 {
			return third, nil
		}
		t.Fatal("unexpected additional value field read")
		return nil, nil
	}
	indices := []int32{}
	f.Steps.EqualInvocationLists = func(receiver, left, right any, index, count int32) (bool, error) {
		if receiver != source || left != sourceArray || count != 2 {
			t.Fatal("comparison reloaded captured source/count")
		}
		indices = append(indices, index)
		source.List, source.Count, value.Count = initial, 99, 99
		if index == 2 && right == second {
			return false, nil
		}
		if index == 1 && right == third {
			return true, nil
		}
		t.Fatal("loop reused the initial/previous value array")
		return false, nil
	}
	lateFailure := errors.New("synthetic deletion failure")
	f.Steps.DeleteFromInvocationList = func(receiver, array any, count, index, remove int32) (any, error) {
		if receiver != source || array != sourceArray || count != 4 || index != 1 || remove != 2 {
			t.Fatal("late deletion lost captured operands")
		}
		sourceArray.Items[0] = mutation
		return initial, lateFailure
	}
	if got, err := linkDesktopMulticastRemoveImpl(source, value, f.Steps); got != nil || err != lateFailure || reads != 3 || !slices.Equal(indices, []int32{2, 1}) || sourceArray.Items[0] != mutation || f.New3 != 0 {
		t.Fatal("reload/failure path changed operand timing or rolled back prior mutations")
	}
	for _, operation := range []string{"combine-slot", "remove-lists", "remove-new"} {
		f := newLinkDesktopMulticastBodySyntheticFixture(t)
		array := &linkDesktopMulticastBodySyntheticArray{Items: []any{a, b, c, nil}}
		source := &linkDesktopMulticastBodySyntheticDelegate{List: array, Count: 3}
		value := &linkDesktopMulticastBodySyntheticDelegate{List: &linkDesktopMulticastBodySyntheticArray{Items: []any{b}}, Count: 1}
		var got any
		var err error
		switch operation {
		case "combine-slot":
			f.Steps.TrySetSlot = nil
			got, err = linkDesktopMulticastCombineImpl(source, a, f.Steps)
		case "remove-lists":
			f.Steps.EqualInvocationLists = nil
			got, err = linkDesktopMulticastRemoveImpl(source, value, f.Steps)
		case "remove-new":
			delete := f.Steps.DeleteFromInvocationList
			f.Steps.DeleteFromInvocationList = func(receiver, list any, count, index, remove int32) (any, error) {
				result, err := delete(receiver, list, count, index, remove)
				array.Items[0] = mutation
				return result, err
			}
			f.Steps.NewMulticast3 = nil
			got, err = linkDesktopMulticastRemoveImpl(source, value, f.Steps)
			if array.Items[0] != mutation {
				t.Fatal("missing reconstruction skipped or rolled back deletion effects")
			}
		}
		if got != nil || !errors.Is(err, errLinkDesktopStateObjectPending) || f.New3 != 0 {
			t.Fatal("missing reached operation was treated as successful body behavior")
		}
	}
}
