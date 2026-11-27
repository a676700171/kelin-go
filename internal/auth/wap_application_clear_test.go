package auth

import (
	"errors"
	"sync"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPApplicationClearAllEntriesAndRetainedOwner(t *testing.T) {
	txt := legacy.TextFromString
	a, other := &WAPApplicationState{}, &WAPApplicationState{}
	value := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 201}}}
	keys := []legacy.Text{txt("bbs100042"), txt("other-site"), txt(""), {0}, txt("name ")}
	for _, key := range keys {
		if err := a.Set(key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Set(txt("nil-entry"), nil); err != nil {
		t.Fatal(err)
	}
	if err := other.Set(txt("bbs100042"), value); err != nil {
		t.Fatal(err)
	}
	saved := a
	if err := a.Clear(); err != nil || saved != a || len(a.values) != 0 {
		t.Fatal("Clear did not empty the saved Application owner", err)
	}
	for _, key := range append(keys, txt("NIL-ENTRY")) {
		if v, found, err := saved.Get(key); err != nil || found || v != nil {
			t.Fatal("Clear retained a named entry", key, v, found, err)
		}
	}
	if v, found, err := other.Get(txt("BBS100042")); err != nil || !found || v != value || value.Rows[0].ID != 201 {
		t.Fatal("Clear changed another owner or a referenced object", v, found, err)
	}
	if err := saved.Set(txt("new"), value); err != nil {
		t.Fatal("cleared Application owner cannot be reused", err)
	}
	if v, found, err := a.Get(txt("NEW")); err != nil || !found || v != value {
		t.Fatal("saved owner identity changed after Clear", v, found, err)
	}
}

func TestWAPApplicationClearNilEmptyAndDictionaryIndependence(t *testing.T) {
	var absent *WAPApplicationState
	if err := absent.Clear(); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil Application receiver must fail", err)
	}
	a := &WAPApplicationState{}
	if err := a.Clear(); err != nil || a.values != nil {
		t.Fatal("empty Clear allocated entries", err)
	}
	key, value := legacy.TextFromString("bbs100042"), &WAPBBSReplyList{}
	cache := &WAPCacheRuntime{}
	bbs, temp := &WAPDictionary[any]{}, &WAPDictionary[legacy.Text]{}
	cache.BBS.Store(bbs)
	cache.Temp.Store(temp)
	if err := bbs.Add(key, value); err != nil {
		t.Fatal(err)
	}
	if err := temp.Add(key, key); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(key, value); err != nil {
		t.Fatal(err)
	}
	if err := a.Clear(); err != nil {
		t.Fatal(err)
	}
	if cache.BBS.Load() != bbs || cache.Temp.Load() != temp {
		t.Fatal("Application.Clear replaced WapTool dictionaries")
	}
	if v, found, err := bbs.TryGet(key); err != nil || !found || v != value {
		t.Fatal("Application.Clear removed BBS cache entry", v, found, err)
	}
	if v, found, err := temp.TryGet(key); err != nil || !found || v.String() != key.String() {
		t.Fatal("Application.Clear removed Temp cache entry", v, found, err)
	}
}

func TestWAPApplicationClearConcurrentDefinedOperations(t *testing.T) {
	a := &WAPApplicationState{}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				if n%2 == 0 {
					if err := a.Clear(); err != nil {
						t.Error(err)
					}
				} else if err := a.Set(legacy.TextFromString("same"), n); err != nil {
					t.Error(err)
				}
				if _, _, err := a.Get(legacy.TextFromString("SAME")); err != nil {
					t.Error(err)
				}
			}
		}(n)
	}
	wg.Wait()
	if err := a.Clear(); err != nil || len(a.values) != 0 {
		t.Fatal("final Clear did not empty the owner", err)
	}
}
