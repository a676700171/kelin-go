package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookListRuntimeCacheOwnersAndOutFields(t *testing.T) {
	var events []string
	r := wapCacheRuntimeFixture(&events)
	total, err := r.BookListTotalCache()
	if err != nil {
		t.Fatal(err)
	}
	bbs, err := r.BookListCache()
	if err != nil {
		t.Fatal(err)
	}
	oldTemp, oldBBS := r.Temp.Load(), r.BBS.Load()
	r.Temp.Store(&WAPDictionary[legacy.Text]{})
	r.BBS.Store(&WAPDictionary[any]{})
	key := legacy.Text{0xD800, '1'}
	value := legacy.TextFromString("17")
	list := &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}
	if total.Owner != oldTemp || bbs.Owner != oldBBS {
		t.Fatal("cache facade lost captured owner")
	}
	if err := total.Add(key, value); err != nil {
		t.Fatal(err)
	}
	if err := bbs.Add(key, list); err != nil {
		t.Fatal(err)
	}
	var got legacy.Text
	var out *WAPBBSList
	if err := total.Get(key, &got); err != nil || !reflect.DeepEqual(got, value) {
		t.Fatal("total facade reread replacement dictionary", got, err)
	}
	if err := bbs.Get(key, &out); err != nil || out != list {
		t.Fatal("BBS facade copied list or reread owner", out, err)
	}
	if r.Temp.Load().Count() != 0 || r.BBS.Load().Count() != 0 {
		t.Fatal("captured Add modified replacement dictionary")
	}
	if err := total.Add(key, value); !errors.Is(err, ErrWAPContentCacheDuplicate) {
		t.Fatal("total Add overwrote existing key", err)
	}
	if err := bbs.Add(key, list); !errors.Is(err, ErrWAPContentCacheDuplicate) {
		t.Fatal("BBS Add overwrote existing key", err)
	}
	missing := legacy.TextFromString("missing")
	if err := total.Get(missing, &got); err != nil || got != nil {
		t.Fatal("total miss did not clear original out field", got, err)
	}
	if err := bbs.Get(missing, &out); err != nil || out != nil {
		t.Fatal("BBS miss did not clear original out field", out, err)
	}
	if err := bbs.Add(missing, nil); err != nil {
		t.Fatal(err)
	}
	out = list
	if err := bbs.Get(missing, &out); err != nil || out != nil {
		t.Fatal("typed nil cached list differs from CLR null", out, err)
	}
	unknown := legacy.TextFromString("unknown")
	if err := oldBBS.Add(unknown, &struct{}{}); err != nil {
		t.Fatal(err)
	}
	out = list
	if err := bbs.Get(unknown, &out); !errors.Is(err, ErrWAPBookListPending) || out != list {
		t.Fatal("unknown cache model was silently treated as a miss", out, err)
	}
	r.Temp.Store(nil)
	r.BBS.Store(nil)
	if c, err := r.BookListTotalCache(); err != nil || c != nil {
		t.Fatal("null static total cache fabricated", c, err)
	}
	if c, err := r.BookListCache(); err != nil || c != nil {
		t.Fatal("null static BBS cache fabricated", c, err)
	}
}

func TestWAPBookListRuntimeCacheInitializationFailure(t *testing.T) {
	r := &WAPCacheRuntime{}
	if _, err := r.BookListTotalCache(); err == nil {
		t.Fatal("total facade bypassed static initialization")
	}
	if _, err := r.BookListCache(); err == nil {
		t.Fatal("BBS facade bypassed sticky static failure")
	}
}
