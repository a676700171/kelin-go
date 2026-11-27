package httpapp

import (
	"math"
)

// Separate native Object[]/_size/_version fields preserve partial mutations.
// These exact ArrayList bodies never stand in for a derived virtual collection.
type linkDesktopListArrayObject struct {
	Buffer   []any
	Size     int32
	Version  int32
	Allocate func(int32) ([]any, error)
}

func newLinkDesktopListArrayDefault() *linkDesktopListArrayObject {
	return &linkDesktopListArrayObject{Buffer: []any{}}
}

func linkDesktopListArrayReceiver(value any) (*linkDesktopListArrayObject, error) {
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "ArrayList receiver")
	}
	list, ok := value.(*linkDesktopListArrayObject)
	if !ok {
		return nil, linkDesktopStateObjectPending("exact ArrayList object fields")
	}
	return list, nil
}

func linkDesktopListObjectArrayLength(array []any) (int32, error) {
	if array == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "Object[] ldlen")
	}
	if len(array) > math.MaxInt32 {
		return 0, linkDesktopStateObjectPending("Object[] length outside native Int32")
	}
	return int32(len(array)), nil
}

func linkDesktopListObjectArrayItem(array []any, index int32) (any, error) {
	length, err := linkDesktopListObjectArrayLength(array)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= length {
		return nil, linkDesktopStateFailure("IndexOutOfRangeException", "Object[] index")
	}
	return array[index], nil
}

func (l *linkDesktopListArrayObject) newArray(length int32) ([]any, error) {
	if length < 0 {
		return nil, linkDesktopStateFailure("OverflowException", "newarr Object")
	}
	if l.Allocate != nil {
		array, err := l.Allocate(length)
		if err != nil {
			return nil, err
		}
		if array == nil || int64(len(array)) != int64(length) {
			return nil, linkDesktopStateObjectPending("Object[] allocator identity/length contract")
		}
		return array, nil
	}
	return make([]any, int(length)), nil
}

// CLR2 Capacity=0 changes a nonempty buffer to Object[4], not the empty array.
// An equal capacity returns before reading _size; neither branch changes version.
func (l *linkDesktopListArrayObject) setCapacity(value int32) error {
	length, err := linkDesktopListObjectArrayLength(l.Buffer)
	if err != nil || value == length {
		return err
	}
	if value < l.Size {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList Capacity value")
	}
	allocation := value
	if value <= 0 {
		allocation = 4
	}
	array, err := l.newArray(allocation)
	if err != nil {
		return err
	}
	if value > 0 && l.Size > 0 {
		if l.Size > length || l.Size > int32(len(array)) {
			return linkDesktopStateFailure("ArgumentException", "Array.Copy ArrayList capacity range")
		}
		copy(array[:l.Size], l.Buffer[:l.Size])
	}
	l.Buffer = array
	return nil
}

func (l *linkDesktopListArrayObject) ensureCapacity(minimum int32) error {
	length, err := linkDesktopListObjectArrayLength(l.Buffer)
	if err != nil || length >= minimum {
		return err
	}
	capacity := length * 2
	if length == 0 {
		capacity = 4
	}
	if capacity < minimum {
		capacity = minimum
	}
	return l.setCapacity(capacity)
}

func linkDesktopListArrayCount(value any) (int32, error) {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return 0, err
	}
	return list.Size, nil
}

func linkDesktopListArrayItem(value any, index int32) (any, error) {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= list.Size {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList index")
	}
	return linkDesktopListObjectArrayItem(list.Buffer, index)
}

func linkDesktopListArrayAdd(value, item any) (int32, error) {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return 0, err
	}
	length, err := linkDesktopListObjectArrayLength(list.Buffer)
	if err != nil {
		return 0, err
	}
	if list.Size == length {
		if err := list.ensureCapacity(list.Size + 1); err != nil {
			return 0, err
		}
	}
	if _, err := linkDesktopListObjectArrayItem(list.Buffer, list.Size); err != nil {
		return 0, err
	}
	list.Buffer[list.Size] = item
	list.Version++
	index := list.Size
	list.Size++
	return index, nil
}

func linkDesktopListArrayInsert(value any, index int32, item any) error {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return err
	}
	if index < 0 || index > list.Size {
		return linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList.Insert index")
	}
	length, err := linkDesktopListObjectArrayLength(list.Buffer)
	if err != nil {
		return err
	}
	if list.Size == length {
		if err := list.ensureCapacity(list.Size + 1); err != nil {
			return err
		}
		length, err = linkDesktopListObjectArrayLength(list.Buffer)
		if err != nil {
			return err
		}
	}
	if index < list.Size {
		if list.Size < 0 || list.Size+1 > length {
			return linkDesktopStateFailure("ArgumentException", "Array.Copy ArrayList.Insert range")
		}
		copy(list.Buffer[index+1:list.Size+1], list.Buffer[index:list.Size])
	}
	if _, err := linkDesktopListObjectArrayItem(list.Buffer, index); err != nil {
		return err
	}
	list.Buffer[index] = item
	list.Size++
	list.Version++
	return nil
}

func linkDesktopListArrayClear(value any) error {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return err
	}
	if list.Size > 0 {
		if list.Buffer == nil {
			return linkDesktopStateFailure("ArgumentNullException", "Array.Clear array")
		}
		if int64(list.Size) > int64(len(list.Buffer)) {
			return linkDesktopStateFailure("IndexOutOfRangeException", "Array.Clear range")
		}
		clear(list.Buffer[:list.Size])
		list.Size = 0
	}
	list.Version++
	return nil
}

type linkDesktopListEnumDummy struct{ marker byte }

var linkDesktopListArrayEnumDummy = &linkDesktopListEnumDummy{}

func linkDesktopListArrayEnumerator(value any) (any, error) {
	list, err := linkDesktopListArrayReceiver(value)
	if err != nil {
		return nil, err
	}
	version, index := list.Version, int32(-1)
	var current any = linkDesktopListArrayEnumDummy
	return &linkDesktopDispatchEnumerator{
		MoveNext: func() (bool, error) {
			if version != list.Version {
				return false, linkDesktopStateFailure("InvalidOperationException", "ArrayList enumerator version")
			}
			if index < list.Size-1 {
				index++
				value, err := linkDesktopListObjectArrayItem(list.Buffer, index)
				if err != nil {
					return false, err
				}
				current = value
				return true, nil
			}
			current, index = linkDesktopListArrayEnumDummy, list.Size
			return false, nil
		},
		Current: func() (any, error) {
			if dummy, ok := current.(*linkDesktopListEnumDummy); ok && dummy == linkDesktopListArrayEnumDummy {
				if index == -1 {
					return nil, linkDesktopStateFailure("InvalidOperationException", "ArrayList enumeration not started")
				}
				return nil, linkDesktopStateFailure("InvalidOperationException", "ArrayList enumeration ended")
			}
			// No version/Count test here: Current retains the captured element.
			return current, nil
		},
	}, nil
}

// The input is the actual, already allocated nonnull SZ Object[] snapshot.
// No IDisposable slot is supplied: the original non-generic enum has none.
func linkDesktopListSZEnumerator(values []any) *linkDesktopDispatchEnumerator {
	if values == nil || len(values) > math.MaxInt32 {
		return nil
	}
	index, end := int32(-1), int32(len(values))
	return &linkDesktopDispatchEnumerator{
		MoveNext: func() (bool, error) {
			if index >= end {
				return false, nil
			}
			index++
			return index < end, nil
		},
		Current: func() (any, error) {
			if index < 0 {
				return nil, linkDesktopStateFailure("InvalidOperationException", "SZ enumeration not started")
			}
			if index >= end {
				return nil, linkDesktopStateFailure("InvalidOperationException", "SZ enumeration ended")
			}
			return linkDesktopListObjectArrayItem(values, index)
		},
	}
}
