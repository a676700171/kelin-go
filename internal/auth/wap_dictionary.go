package auth

import (
	"errors"
	"sync"

	"kelin-go/internal/legacy"
)

var ErrWAPDictionaryChanged = errors.New("original Dictionary enumeration invalidated")

type wapDictionaryEntry[V any] struct {
	key    legacy.Text
	value  V
	active bool
}

// CLR Dictionary uses ordinal UTF-16 keys and reuses removed entry slots.
// Values remain references; a cached List is not a page-local snapshot.
type WAPDictionary[V any] struct {
	mu      sync.Mutex
	index   map[string]int
	entries []wapDictionaryEntry[V]
	free    []int
	version uint64
}

func (d *WAPDictionary[V]) TryGet(key legacy.Text) (V, bool, error) {
	var zero V
	if d == nil {
		return zero, false, legacy.ErrCLRNullString
	}
	if key == nil {
		return zero, false, ErrWAPContentCacheNullKey
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	i, found := d.index[wapContentCacheKey(key)]
	if !found {
		return zero, false, nil
	}
	return d.entries[i].value, true, nil
}

func (d *WAPDictionary[V]) Add(key legacy.Text, value V) error {
	if d == nil {
		return legacy.ErrCLRNullString
	}
	if key == nil {
		return ErrWAPContentCacheNullKey
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	k := wapContentCacheKey(key)
	if _, found := d.index[k]; found {
		return ErrWAPContentCacheDuplicate
	}
	if d.index == nil {
		d.index = make(map[string]int)
	}
	i := len(d.entries)
	if len(d.free) != 0 {
		i = d.free[len(d.free)-1]
		d.free = d.free[:len(d.free)-1]
		d.entries[i] = wapDictionaryEntry[V]{key: key, value: value, active: true}
	} else {
		d.entries = append(d.entries, wapDictionaryEntry[V]{key: key, value: value, active: true})
	}
	d.index[k] = i
	d.version++
	return nil
}

func (d *WAPDictionary[V]) Remove(key legacy.Text) (bool, error) {
	if d == nil {
		return false, legacy.ErrCLRNullString
	}
	if key == nil {
		return false, ErrWAPContentCacheNullKey
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	k := wapContentCacheKey(key)
	i, found := d.index[k]
	if !found {
		return false, nil
	}
	delete(d.index, k)
	d.entries[i] = wapDictionaryEntry[V]{}
	d.free = append(d.free, i)
	d.version++
	return true, nil
}

func (d *WAPDictionary[V]) Clear() error {
	if d == nil {
		return legacy.ErrCLRNullString
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.entries) != 0 {
		d.index, d.entries, d.free = nil, nil, nil
		d.version++
	}
	return nil
}

func (d *WAPDictionary[V]) Count() int {
	if d == nil {
		return 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.index)
}

type wapDictionaryEnumerator[V any] struct {
	owner   *WAPDictionary[V]
	version uint64
	next    int
}

func (d *WAPDictionary[V]) enumerate() (*wapDictionaryEnumerator[V], error) {
	if d == nil {
		return nil, legacy.ErrCLRNullString
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return &wapDictionaryEnumerator[V]{owner: d, version: d.version}, nil
}

func (e *wapDictionaryEnumerator[V]) moveNext() (legacy.Text, bool, error) {
	d := e.owner
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.version != e.version {
		return nil, false, ErrWAPDictionaryChanged
	}
	for e.next < len(d.entries) {
		i := e.next
		e.next++
		if d.entries[i].active {
			return d.entries[i].key, true, nil
		}
	}
	return nil, false, nil
}

// The enumerator retains the first Dictionary, but each Remove reloads the
// static owner. ClearData* catches CLR failures, not absent migration adapters.
func clearWAPDictionary[V any](owner func() *WAPDictionary[V], key legacy.Text, index WAPCultureIndexOf) error {
	catch := func(err error) error {
		if errors.Is(err, ErrWAPIndexPending) || errors.Is(err, ErrWAPLoadInputPending) {
			return err
		}
		return nil
	}
	if textEqual(key, "0") {
		return catch(owner().Clear())
	}
	e, err := owner().enumerate()
	if err != nil {
		return catch(err)
	}
	keys := []legacy.Text{}
	for {
		candidate, found, err := e.moveNext()
		if err != nil {
			return catch(err)
		}
		if !found {
			break
		}
		if index == nil {
			return wapIndexPending("ClearData culture IndexOf")
		}
		at, err := index(candidate, key)
		if err != nil {
			return catch(err)
		}
		if at >= 0 {
			keys = append(keys, candidate)
		}
	}
	for _, candidate := range keys {
		if _, err := owner().Remove(candidate); err != nil {
			return catch(err)
		}
	}
	return nil
}
