package auth

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPApplicationStateASCIICaseFoldNilEntryAndIdentity(t *testing.T) {
	txt := legacy.TextFromString
	a := &WAPApplicationState{}
	value := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 201}}}
	if v, found, err := a.Get(txt("WAP_BBSRE201")); err != nil || found || v != nil || a.values != nil {
		t.Fatal("zero-value lookup allocated or invented entry", v, found, err)
	}
	if err := a.Set(txt("WaP_BBSRe201"), value); err != nil {
		t.Fatal(err)
	}
	if v, found, err := a.Get(txt("wap_bbsre201")); err != nil || !found || v != value {
		t.Fatal("ASCII application keys are case insensitive and values retain identity", v, found, err)
	}
	value.Rows[0].ID = 999
	if v, _, _ := a.Get(txt("WAP_BBSRE201")); v.(*WAPBBSReplyList).Rows[0].ID != 999 {
		t.Fatal("Application snapshotted its reference value")
	}
	if err := a.Set(txt("WAP_BBSRE201"), nil); err != nil {
		t.Fatal(err)
	}
	if v, found, err := a.Get(txt("wap_bbsre201")); err != nil || !found || v != nil || len(a.values) != 1 {
		t.Fatal("Set(name,nil) must retain, not remove, named entry", v, found, err, a.values)
	}
	for _, key := range []legacy.Text{txt(""), {0}, txt("name "), txt("name")} {
		if err := a.Set(key, key); err != nil {
			t.Fatal("valid ASCII key was normalized beyond case", key, err)
		}
	}
	if len(a.values) != 5 {
		t.Fatal("empty/NUL/trailing-space keys were merged", a.values)
	}
}

func TestWAPApplicationStateNilAndUnsupportedKeysHaveNoMutation(t *testing.T) {
	var absent *WAPApplicationState
	if err := absent.Set(legacy.TextFromString("valid"), 1); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, _, err := absent.Get(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil receiver must precede key conversion", err)
	}
	a := &WAPApplicationState{}
	if err := a.Set(legacy.TextFromString("keep"), 1); err != nil {
		t.Fatal(err)
	}
	for _, key := range []legacy.Text{nil, {0x80}, {0xd800}, legacy.TextFromString("\u4e2d"), legacy.TextFromString("\uff21")} {
		if err := a.Set(key, 2); !errors.Is(err, ErrWAPApplicationPending) {
			t.Fatal("unsupported key domain became success", key, err)
		}
		if v, found, err := a.Get(key); v != nil || found || !errors.Is(err, ErrWAPApplicationPending) {
			t.Fatal("unsupported Get key was fabricated", key, v, found, err)
		}
	}
	if !reflect.DeepEqual(a.values, map[string]any{"keep": 1}) {
		t.Fatal("failed key operation mutated existing entries", a.values)
	}
}

func TestWAPApplicationStateIndependentFromReplyDictionaryCache(t *testing.T) {
	txt := legacy.TextFromString
	a, other := &WAPApplicationState{}, &WAPApplicationState{}
	var events []string
	cache := wapCacheRuntimeFixture(&events)
	cache.IndexOf = func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	if err := cache.Ensure(); err != nil {
		t.Fatal(err)
	}
	key, sibling := txt("wap_bbsre201"), txt("prefix-wap_bbsre201-suffix")
	value := &WAPBBSReplyList{}
	if err := cache.BBSRe.Load().Add(key, value); err != nil {
		t.Fatal(err)
	}
	if err := cache.BBSRe.Load().Add(sibling, value); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(key, value); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(sibling, value); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(key, nil); err != nil {
		t.Fatal(err)
	}
	if v, found, err := cache.BBSRe.Load().TryGet(key); err != nil || !found || v != value {
		t.Fatal("Application.Set changed WapTool dictionary", v, found, err)
	}
	if v, found, err := a.Get(sibling); err != nil || !found || v != value {
		t.Fatal("Application.Set used substring eviction", v, found, err)
	}
	if err := cache.ClearText(SIDCacheBBSRe, key); err != nil {
		t.Fatal(err)
	}
	if _, found, err := cache.BBSRe.Load().TryGet(sibling); err != nil || found {
		t.Fatal("original dictionary clear did not evict substring", found, err)
	}
	if v, found, err := a.Get(key); err != nil || !found || v != nil {
		t.Fatal("dictionary clear removed Application nil entry", v, found, err)
	}
	if v, found, err := a.Get(sibling); err != nil || !found || v != value {
		t.Fatal("dictionary clear changed Application sibling", v, found, err)
	}
	if _, found, err := other.Get(sibling); err != nil || found {
		t.Fatal("separate application owner shared global state", found, err)
	}
}

func TestWAPApplicationStateConcurrentCaseInsensitiveOwners(t *testing.T) {
	a := &WAPApplicationState{}
	var wg sync.WaitGroup
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				key := legacy.TextFromString("CASE")
				if n%2 == 0 {
					key = legacy.TextFromString("case")
				}
				if err := a.Set(key, n); err != nil {
					t.Error(err)
				}
				if _, found, err := a.Get(key); err != nil || !found {
					t.Error(found, err)
				}
			}
		}(n)
	}
	wg.Wait()
	if len(a.values) != 1 {
		t.Fatal("concurrent case variants created duplicate names", a.values)
	}
}
