package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookViewReplyCacheRuntimeBindingIsLazy(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	p := r.BindBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	if len(events) != 0 || r.BBSRe.Load() != nil || p.OpenCache == nil || p.CacheDictionary == nil || p.TryGetValue == nil || p.ReplyConstructor != nil || p.FaceGetter != nil || p.Observe != nil || p.AfterOperation != nil || p.AfterStore != nil {
		t.Fatal("reply-cache binding initialized early or fabricated a continuation")
	}
	value, err := p.OpenCache()
	if err != nil || !textEqual(value, "0") || len(events) == 0 {
		t.Fatal("reached OpenCache did not read the actual enabled field", err)
	}
	firstReads := len(events)
	if err := r.Fields().SetText("enabled", legacy.TextFromString("1")); err != nil {
		t.Fatal(err)
	}
	value, err = p.OpenCache()
	if err != nil || !textEqual(value, "1") || len(events) != firstReads {
		t.Fatal("OpenCache cached its value or reinitialized the runtime", err)
	}
	dictionary, err := p.CacheDictionary()
	if err != nil || dictionary != r.BBSRe.Load() || len(events) != firstReads {
		t.Fatal("cache field did not preserve the reached dictionary reference", err)
	}
	r.BBSRe.Store(nil)
	dictionary, err = p.CacheDictionary()
	if err != nil || dictionary == nil || !wapNullModelReference(dictionary) {
		t.Fatal("cache field typed-nil reference was changed", dictionary, err)
	}
}

func TestWAPBookViewReplyCacheRuntimeCapturedDictionaryAndValues(t *testing.T) {
	r := &WAPCacheRuntime{}
	p := r.BindBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	saved := &WAPDictionary[any]{}
	key := legacy.TextFromString("bbsRe1000101")
	list := &[]any{}
	if err := saved.Add(key, list); err != nil {
		t.Fatal(err)
	}
	newDictionary := &WAPDictionary[any]{}
	if err := newDictionary.Add(key, &[]any{nil}); err != nil {
		t.Fatal(err)
	}
	r.BBSRe.Store(newDictionary)
	lookup, err := p.TryGetValue(saved, key)
	if err != nil || !lookup.Found || lookup.List != list || r.instance.Load() != nil || r.BBSRe.Load() != newDictionary {
		t.Fatal("TryGet resolved another cache, copied the list, or initialized WapTool", lookup, err)
	}
	for _, tc := range []struct {
		name  string
		value any
	}{{"nil", nil}, {"typed-nil", (*[]any)(nil)}, {"empty", list}} {
		t.Run(tc.name, func(t *testing.T) {
			dictionary := &WAPDictionary[any]{}
			if err := dictionary.Add(key, tc.value); err != nil {
				t.Fatal(err)
			}
			got, err := p.TryGetValue(dictionary, key)
			if err != nil || !got.Found || got.List != tc.value {
				t.Fatal("native Dictionary out/found/reference changed", got, err)
			}
		})
	}
	lookup, err = p.TryGetValue(saved, legacy.TextFromString("BBSRe1000101"))
	if err != nil || lookup.Found || lookup.List != nil {
		t.Fatal("ordinal key miss changed its null out value", lookup, err)
	}
	for _, receiver := range []any{nil, (*WAPDictionary[any])(nil)} {
		if _, err := p.TryGetValue(receiver, key); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null saved Dictionary receiver changed its error", err)
		}
	}
	if _, err := p.TryGetValue(saved, nil); !errors.Is(err, ErrWAPContentCacheNullKey) {
		t.Fatal("TryGet changed the original null-key error", err)
	}
	if _, err := p.TryGetValue(&struct{}{}, key); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal("unknown dictionary reference became a successful cache miss", err)
	}
}

func TestWAPBookViewReplyCacheRuntimePreservesOverrides(t *testing.T) {
	var r *WAPCacheRuntime
	p := WAPBookViewReplyCacheSteps{
		OpenCache:       func() (legacy.Text, error) { return legacy.TextFromString("override"), nil },
		CacheDictionary: func() (any, error) { return nil, nil },
		TryGetValue: func(any, legacy.Text) (WAPBookViewReplyCacheLookup, error) {
			return WAPBookViewReplyCacheLookup{Found: false, List: &[]any{}}, nil
		},
		ReplyConstructor: func(*WAPBookViewState, any, any, any, legacy.Text) error { return nil },
		FaceGetter:       func(*WAPBookViewState, any, any, any, *WAPClassModel) error { return nil },
		Observe:          func(*WAPBookViewEvent) error { return nil },
		AfterOperation:   func(*WAPBookViewEvent) error { return nil },
		AfterStore:       func(*WAPBookViewState, string, any, int) error { return nil },
	}
	bound := r.BindBookViewReplyCache(p)
	before, after := reflect.ValueOf(p), reflect.ValueOf(bound)
	for i := 0; i < before.NumField(); i++ {
		if before.Field(i).Pointer() != after.Field(i).Pointer() {
			t.Fatal("reply-cache override/hook replaced", before.Type().Field(i).Name)
		}
	}
	value, err := bound.OpenCache()
	if err != nil || !textEqual(value, "override") {
		t.Fatal("non-nil policy override fell through to nil runtime", err)
	}
}

func TestWAPBookViewReplyCacheRuntimeInitializationErrorIsDeferred(t *testing.T) {
	reads := 0
	sentinel := errors.New("fixture config failure")
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	r.Config = func(legacy.Text) (legacy.Text, error) { reads++; return nil, sentinel }
	p := r.BindBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	if reads != 0 {
		t.Fatal("binding read failing configuration")
	}
	// A saved Dictionary operation never requests static initialization.
	if lookup, err := p.TryGetValue(&WAPDictionary[any]{}, legacy.TextFromString("key")); err != nil || lookup.Found || reads != 0 {
		t.Fatal("captured dictionary forced static initialization", lookup, err)
	}
	_, err := p.OpenCache()
	var initialization *WAPToolInitializationError
	if !errors.As(err, &initialization) || !errors.Is(err, sentinel) || reads != 1 {
		t.Fatal("reached static initialization error changed", err, reads)
	}
	if _, nextErr := p.CacheDictionary(); nextErr != err || reads != 1 {
		t.Fatal("cache leaf retried or replaced poisoned initialization", nextErr, reads)
	}
}

func TestWAPBookViewReplyCacheRuntimeLeavesTerminalsPending(t *testing.T) {
	events := []string{}
	r := wapCacheRuntimeFixture(&events)
	p := r.BindBookViewReplyCache(WAPBookViewReplyCacheSteps{})
	s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := LoadWAPBookViewReplyCache(s, nil, nil, nil, p); !errors.Is(err, ErrWAPBookViewPending) || s.ReplyList != nil {
		t.Fatal("empty reply list became a successful constructed/query result", err)
	}
	list := &[]any{}
	s.ReplyList = list
	if err := LoadWAPBookViewReplyCache(s, nil, nil, nil, p); !errors.Is(err, ErrWAPBookViewPending) || s.ReplyList != list {
		t.Fatal("disabled cache cleared a list or fabricated face processing", err)
	}
}
