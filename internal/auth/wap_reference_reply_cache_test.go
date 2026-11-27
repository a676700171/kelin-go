package auth

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceReplyCacheProfilesAndExistingInvalidation(t *testing.T) {
	var events []string
	r := wapCacheRuntimeFixture(&events)
	r.IndexOf = testRuntimeWAPCulture(t).IndexOf
	read := r.BindReferenceBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	write := r.BindReferenceBookViewReplyList(WAPBookViewReplyListSteps{})
	if len(events) != 0 {
		t.Fatal("binding initialized cache")
	}
	owner, err := read.CacheDictionary()
	if err != nil {
		t.Fatal(err)
	}
	dict := owner.(*WAPDictionary[any])
	x := legacy.TextFromString
	key := x("bbsRe1000568")
	old := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 1}}}
	current := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 2, Reference: &WAPReferenceReplyData{HeadImg: x("head.gif")}}}}
	if err := dict.Add(key, old); err != nil {
		t.Fatal(err)
	}
	if got, err := read.TryGetValue(owner, key); err != nil || got.Found || got.List != nil {
		t.Fatal("reference consumed old 14-column cache", got, err)
	}
	if err := write.CacheAdd(owner, key, current); err != nil {
		t.Fatal(err)
	}
	if got, err := read.TryGetValue(owner, key); err != nil || !got.Found || got.List != current {
		t.Fatal("new profile lost cached object identity", got, err)
	}
	if got, found, err := dict.TryGet(key); err != nil || !found || got != old {
		t.Fatal("old entry overwritten", err)
	}
	other := x("bbsRe1000599")
	if err := write.CacheAdd(owner, other, current); err != nil {
		t.Fatal(err)
	}
	if err := r.ClearText(SIDCacheBBSRe, key); err != nil {
		t.Fatal(err)
	}
	for _, k := range []legacy.Text{key, wapReferenceReplyCacheKey(key)} {
		if _, found, err := dict.TryGet(k); err != nil || found {
			t.Fatal("original invalidation left stale profile", err)
		}
	}
	if got, err := read.TryGetValue(owner, other); err != nil || !got.Found {
		t.Fatal("unrelated post invalidated", err)
	}
	if err := r.ClearText(SIDCacheBBSRe, x("0")); err != nil || dict.Count() != 0 {
		t.Fatal("full cache clear missed profile", err)
	}
}

func TestWAPReferenceReplyCacheRejectsIncompleteMetadataAndKeepsOwner(t *testing.T) {
	var r *WAPCacheRuntime
	x := legacy.TextFromString
	key := x("bbsRe1000568")
	dict, replacement := &WAPDictionary[any]{}, &WAPDictionary[any]{}
	write := r.BindReferenceBookViewReplyList(WAPBookViewReplyListSteps{})
	read := r.BindReferenceBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	for _, value := range []any{&WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}, &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{nil}}, "wrong type"} {
		if err := write.CacheAdd(dict, key, value); !errors.Is(err, ErrWAPBookViewPending) {
			t.Fatal("incomplete metadata accepted", err)
		}
	}
	if dict.Count() != 0 {
		t.Fatal("failed validation mutated cache")
	}
	invalid := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}
	if err := dict.Add(wapReferenceReplyCacheKey(key), invalid); err != nil {
		t.Fatal(err)
	}
	if _, err := read.TryGetValue(dict, key); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal("malformed cached profile accepted", err)
	}
	if _, err := dict.Remove(wapReferenceReplyCacheKey(key)); err != nil {
		t.Fatal(err)
	}
	list := &WAPBBSReplyList{}
	if err := write.CacheAdd(dict, key, list); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := replacement.TryGet(wapReferenceReplyCacheKey(key)); found {
		t.Fatal("saved cache receiver replaced")
	}
	if err := write.CacheAdd(dict, key, list); !errors.Is(err, ErrWAPContentCacheDuplicate) {
		t.Fatal("duplicate add replaced entry", err)
	}
	if _, err := read.TryGetValue(dict, nil); !errors.Is(err, ErrWAPContentCacheNullKey) {
		t.Fatal("null key rewritten", err)
	}
}
