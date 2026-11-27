package auth

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListCacheIsolationAndCapturedOwner(t *testing.T) {
	var events []string
	r := wapCacheRuntimeFixture(&events)
	old, err := r.BookListCache()
	if err != nil {
		t.Fatal(err)
	}
	ref, err := r.ReferenceBookListCache()
	if err != nil {
		t.Fatal(err)
	}
	key := legacy.TextFromString("bbsTop1000875")
	oldList := &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}
	if err := old.Add(key, oldList); err != nil {
		t.Fatal(err)
	}
	var got *WAPBBSList
	if err := ref.Get(key, &got); err != nil || got != nil {
		t.Fatal("reference consumed old incomplete rows", got, err)
	}
	list := &WAPBBSList{}
	if err := ref.Add(key, list); err != nil {
		t.Fatal(err)
	}
	owner := r.BBS.Load()
	r.BBS.Store(&WAPDictionary[any]{})
	if ref.Owner != owner || old.Owner != owner {
		t.Fatal("owner detached")
	}
	if err := ref.Get(key, &got); err != nil || got != list {
		t.Fatal("lost reference identity", got, err)
	}
	if err := old.Get(key, &got); err != nil || got != oldList {
		t.Fatal("reference overwrote WML", got, err)
	}
	if r.BBS.Load().Count() != 0 {
		t.Fatal("captured cache wrote replacement dictionary")
	}
	if err := ref.Add(key, list); !errors.Is(err, ErrWAPContentCacheDuplicate) {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookListCacheRejectsUnloadedRows(t *testing.T) {
	var events []string
	r := wapCacheRuntimeFixture(&events)
	ref, err := r.ReferenceBookListCache()
	if err != nil {
		t.Fatal(err)
	}
	bad := &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}
	key := legacy.TextFromString("bbsList10008751")
	if err := ref.Add(key, bad); err == nil {
		t.Fatal("unloaded row invented metadata")
	}
	if err := r.BBS.Load().Add(referenceBookListCacheKey(key), bad); err != nil {
		t.Fatal(err)
	}
	var got *WAPBBSList
	if err := ref.Get(key, &got); err == nil {
		t.Fatal("poisoned cache fell back")
	}
	if err := ref.Get(key, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if referenceBookListCacheKey(nil) != nil {
		t.Fatal("nil key changed")
	}
}

func TestWAPReferenceBookListCacheKeepsRowSidecarAndInvalidation(t *testing.T) {
	var events []string
	r := wapCacheRuntimeFixture(&events)
	r.IndexOf = layoutPageSourceSteps().IndexOf
	ref, err := r.ReferenceBookListCache()
	if err != nil {
		t.Fatal(err)
	}
	row := NewWAPBBSModel()
	data := &WAPReferenceBookListData{MarkSixWin: 7}
	list := &WAPBBSList{Rows: []*WAPBBSModel{row}, referenceData: map[*WAPBBSModel]*WAPReferenceBookListData{row: data}}
	key := legacy.TextFromString("bbs10008751")
	if err := ref.Add(key, list); err != nil {
		t.Fatal(err)
	}
	var out *WAPBBSList
	if err := ref.Get(key, &out); err != nil || out != list {
		t.Fatal(out, err)
	}
	got, err := ReadWAPReferenceBookListData(out, row)
	if err != nil || got != data || got.MarkSixWin != 7 {
		t.Fatal("sidecar lost cache identity", got, err)
	}
	if err := r.ClearText(SIDCacheBBS, legacy.TextFromString("bbs1000875")); err != nil {
		t.Fatal(err)
	}
	if err := ref.Get(key, &out); err != nil || out != nil {
		t.Fatal("old invalidation missed reference cache", out, err)
	}
}
