package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookViewReplyListRuntimeBindingIsLazy(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	p := r.BindBookViewReplyList(WAPBookViewReplyListSteps{})
	if len(events) != 0 || r.instance.Load() != nil || r.BBSRe.Load() != nil || p.OpenCache == nil || p.CacheDictionary == nil || p.CacheAdd == nil {
		t.Fatal("reply-list binding initialized WapTool or missed a cache leaf")
	}
	if p.NewReply != nil || p.GetListVo != nil || p.ClassNumber != nil || p.SiteNumber != nil || p.BookNumber != nil || p.FaceGetter != nil || p.MergeContinue != nil || p.Observe != nil || p.AfterOperation != nil || p.AfterStore != nil {
		t.Fatal("cache binding fabricated a query, getter, render or merge continuation")
	}
	policy, err := p.OpenCache()
	if err != nil || !textEqual(policy, "0") || len(events) == 0 {
		t.Fatal("reached policy did not read the original runtime field", policy, err)
	}
	reads := len(events)
	if err := r.Fields().SetText("enabled", legacy.TextFromString("1")); err != nil {
		t.Fatal(err)
	}
	policy, err = p.OpenCache()
	if err != nil || !textEqual(policy, "1") || len(events) != reads {
		t.Fatal("policy value was cached or runtime initialization repeated", policy, err)
	}
	saved, err := p.CacheDictionary()
	if err != nil || saved != r.BBSRe.Load() || len(events) != reads {
		t.Fatal("reached dictionary field did not preserve its owner", saved, err)
	}
	replacement := &WAPDictionary[any]{}
	r.BBSRe.Store(replacement)
	next, err := p.CacheDictionary()
	if err != nil || next != replacement || next == saved || len(events) != reads {
		t.Fatal("reached dictionary field reused a stale owner", next, err)
	}
	key := legacy.TextFromString("bbsRe1000101")
	list := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}
	if err := p.CacheAdd(saved, key, list); err != nil || len(events) != reads || r.BBSRe.Load() != replacement {
		t.Fatal("Add after reached owner capture re-read or replaced the field", err)
	}
	value, found, err := saved.(*WAPDictionary[any]).TryGet(key)
	if err != nil || !found || value != list {
		t.Fatal("captured getter result lost its Add mutation", value, found, err)
	}
	if _, found, err := replacement.TryGet(key); err != nil || found {
		t.Fatal("captured Add mutated the replacement owner", found, err)
	}
	r.BBSRe.Store(nil)
	next, err = p.CacheDictionary()
	if err != nil || next == nil || !wapNullModelReference(next) {
		t.Fatal("typed-null dictionary field was converted to a new owner", next, err)
	}
}

func TestWAPBookViewReplyListRuntimeAddUsesCapturedOwnerWithoutEnsure(t *testing.T) {
	reads := 0
	r := &WAPCacheRuntime{Config: func(legacy.Text) (legacy.Text, error) {
		reads++
		return nil, errors.New("unreached configuration")
	}}
	p := r.BindBookViewReplyList(WAPBookViewReplyListSteps{})
	saved, replacement := &WAPDictionary[any]{}, &WAPDictionary[any]{}
	key := legacy.TextFromString("bbsRe1000101")
	replacementValue := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}
	if err := replacement.Add(key, replacementValue); err != nil {
		t.Fatal(err)
	}
	r.BBSRe.Store(replacement)
	list := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}, {}}}
	if err := p.CacheAdd(saved, key, list); err != nil {
		t.Fatal("saved owner Add requested missing runtime adapters", err)
	}
	value, found, err := saved.TryGet(key)
	if err != nil || !found || value != list {
		t.Fatal("saved owner Add copied or lost its list holder", value, found, err)
	}
	other, found, err := replacement.TryGet(key)
	if err != nil || !found || other != replacementValue || r.BBSRe.Load() != replacement || reads != 0 || r.instance.Load() != nil || r.err != nil {
		t.Fatal("Add resolved/replaced the current field or forced Ensure", other, found, err, reads)
	}
	if err := p.CacheAdd(saved, key, replacementValue); !errors.Is(err, ErrWAPContentCacheDuplicate) {
		t.Fatal("Dictionary.Add became overwrite/TryAdd", err)
	}
	value, found, err = saved.TryGet(key)
	if err != nil || !found || value != list || reads != 0 {
		t.Fatal("duplicate Add changed the original holder", value, found, err)
	}
}

func TestWAPBookViewReplyListRuntimeAddNullValuesAndOrdinalKeys(t *testing.T) {
	r := &WAPCacheRuntime{}
	p := r.BindBookViewReplyList(WAPBookViewReplyListSteps{})
	key := legacy.TextFromString("bbsRe1000101")
	for _, tc := range []struct {
		name  string
		value any
	}{{"null", nil}, {"typed-null", (*WAPBBSReplyList)(nil)}, {"empty", &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{}}}} {
		t.Run(tc.name, func(t *testing.T) {
			dictionary := &WAPDictionary[any]{}
			if err := p.CacheAdd(dictionary, key, tc.value); err != nil {
				t.Fatal("Dictionary.Add rejected an original null/empty value", err)
			}
			value, found, err := dictionary.TryGet(key)
			if err != nil || !found || value != tc.value {
				t.Fatal("Add value/reference/null distinction changed", value, found, err)
			}
			if err := p.CacheAdd(dictionary, key, &WAPBBSReplyList{}); !errors.Is(err, ErrWAPContentCacheDuplicate) {
				t.Fatal("existing null/empty key was treated as absent", err)
			}
			value, found, err = dictionary.TryGet(key)
			if err != nil || !found || value != tc.value {
				t.Fatal("duplicate Add replaced a null/empty value", value, found, err)
			}
			upper := legacy.TextFromString("BBSRe1000101")
			if err := p.CacheAdd(dictionary, upper, nil); err != nil {
				t.Fatal("Dictionary key comparison stopped being ordinal", err)
			}
			if _, found, err := dictionary.TryGet(upper); err != nil || !found {
				t.Fatal("ordinal case-distinct key was not saved", found, err)
			}
		})
	}
	for _, owner := range []any{nil, (*WAPDictionary[any])(nil)} {
		if err := p.CacheAdd(owner, key, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null captured Dictionary changed its original failure", err)
		}
	}
	if err := p.CacheAdd(&WAPDictionary[any]{}, nil, nil); !errors.Is(err, ErrWAPContentCacheNullKey) {
		t.Fatal("null Dictionary key was accepted", err)
	}
	if err := p.CacheAdd(&struct{}{}, key, nil); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal("unsupported owner became a successful cache mutation", err)
	}
	if r.instance.Load() != nil || r.err != nil || r.BBSRe.Load() != nil {
		t.Fatal("captured owner leaf initialized an unrelated runtime")
	}
}

func TestWAPBookViewReplyListRuntimePreservesEveryOverride(t *testing.T) {
	var r *WAPCacheRuntime
	sentinel := errors.New("override Add")
	owner := &struct{}{}
	p := WAPBookViewReplyListSteps{
		NewReply: func(legacy.Text) (any, error) { return nil, nil },
		GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			return nil, nil
		},
		ClassNumber:     func(*WAPClassModel, string) (int64, error) { return 0, nil },
		SiteNumber:      func(any, string) (int64, error) { return 0, nil },
		BookNumber:      func(*WAPBBSModel, string) (int64, error) { return 0, nil },
		OpenCache:       func() (legacy.Text, error) { return legacy.TextFromString("override"), nil },
		CacheDictionary: func() (any, error) { return owner, nil },
		CacheAdd:        func(any, legacy.Text, any) error { return sentinel },
		FaceGetter:      func(*WAPBookViewState, any, any, any, *WAPClassModel) error { return nil },
		MergeContinue:   func(int32, *WAPBBSReplyList, *WAPBBSReplyList) error { return nil },
		Observe:         func(*WAPBookViewEvent) error { return nil },
		AfterOperation:  func(*WAPBookViewEvent) error { return nil },
		AfterStore:      func(*WAPBookViewState, string, any, int) error { return nil },
	}
	bound := r.BindBookViewReplyList(p)
	before, after := reflect.ValueOf(p), reflect.ValueOf(bound)
	for i := 0; i < before.NumField(); i++ {
		if before.Field(i).Pointer() != after.Field(i).Pointer() {
			t.Fatal("non-nil reply-list override/hook was replaced", before.Type().Field(i).Name)
		}
	}
	policy, err := bound.OpenCache()
	if err != nil || !textEqual(policy, "override") {
		t.Fatal("policy override fell through to nil runtime", policy, err)
	}
	if got, err := bound.CacheDictionary(); err != nil || got != owner {
		t.Fatal("dictionary override fell through to nil runtime", got, err)
	}
	if err := bound.CacheAdd(owner, legacy.TextFromString("key"), nil); err != sentinel {
		t.Fatal("Add override was not preserved", err)
	}
}

func TestWAPBookViewReplyListRuntimeMissingConfigurationEscapesCatch(t *testing.T) {
	for _, kind := range []string{"missing-adapters", "load-input-pending", "bootstrap-pending", "nil-runtime"} {
		t.Run(kind, func(t *testing.T) {
			reads := 0
			var r *WAPCacheRuntime
			var expected error
			if kind != "nil-runtime" {
				r = &WAPCacheRuntime{}
			}
			if kind == "load-input-pending" || kind == "bootstrap-pending" {
				events := []string{}
				r = wapCacheRuntimeFixture(&events)
				expected = ErrWAPLoadInputPending
				if kind == "bootstrap-pending" {
					expected = ErrWAPBootstrapPending
				}
				r.Config = func(legacy.Text) (legacy.Text, error) { reads++; return nil, expected }
			}
			newCalls, queries, faces, catches := 0, 0, 0, 0
			list := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{}}
			p := r.BindBookViewReplyList(WAPBookViewReplyListSteps{
				NewReply: func(legacy.Text) (any, error) { newCalls++; return &struct{}{}, nil },
				GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
					queries++
					if queries == 1 {
						return nil, nil
					}
					return list, nil
				},
				OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("1"), nil },
				Observe: func(e *WAPBookViewEvent) error {
					if e.Stage == "cache-add-catch" {
						catches++
					}
					return nil
				},
				FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
			})
			if reads != 0 {
				t.Fatal("binding reached missing configuration")
			}
			s := replyListBasicState()
			err := LoadWAPBookViewReplyList(s, nil, nil, nil, p)
			if !errors.Is(err, ErrWAPBookViewPending) || faces != 0 || catches != 0 || newCalls != 1 || queries != 2 || s.ReplyList != list || !wapNullModelReference(s.ReplyListTop) {
				t.Fatal("missing runtime dependency was swallowed as business success", err, faces, catches, newCalls, queries)
			}
			if expected != nil && (!errors.Is(err, expected) || reads != 1) {
				t.Fatal("original pending cause or deferred read changed", err, reads)
			}
			if expected == nil && !errors.Is(err, ErrWAPLoadInputPending) {
				t.Fatal("missing adapters lost their original pending cause", err)
			}
			if _, nextErr := p.CacheDictionary(); !errors.Is(nextErr, ErrWAPBookViewPending) || (expected != nil && (!errors.Is(nextErr, expected) || reads != 1)) {
				t.Fatal("poisoned initialization was retried or changed to business success", nextErr, reads)
			}
		})
	}
}

func TestWAPBookViewReplyListRuntimeBusinessInitializationFailureStillCaught(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	sentinel := errors.New("actual configuration failure")
	reads, faces, catches := 0, 0, 0
	r.Config = func(legacy.Text) (legacy.Text, error) { reads++; return nil, sentinel }
	p := r.BindBookViewReplyList(WAPBookViewReplyListSteps{
		NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			return nil, nil
		},
		OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("1"), nil },
		Observe: func(e *WAPBookViewEvent) error {
			if e.Stage == "cache-add-catch" {
				catches++
				var initialization *WAPToolInitializationError
				if !errors.As(e.Args[0].(error), &initialization) || !errors.Is(initialization, sentinel) {
					t.Fatal("actual original static initialization exception was replaced", e.Args[0])
				}
			}
			return nil
		},
		FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
	})
	if err := LoadWAPBookViewReplyList(replyListBasicState(), nil, nil, nil, p); err != nil || catches != 1 || faces != 1 || reads != 1 {
		t.Fatal("business System.Exception ceased to use the original cache catch", err, catches, faces, reads)
	}
}
