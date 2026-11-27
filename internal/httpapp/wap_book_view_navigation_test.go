package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookViewNavigationBindingSameOwnersAndCacheOut(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name, policy string
		found        bool
		initial, out any
		cached       bool
	}{
		{name: "disabled-null", policy: "0"},
		{name: "disabled-keeps-list", policy: "0", initial: &[]int{}, cached: true},
		{name: "enabled-miss-clears-list", policy: "1", initial: &[]int{}},
		{name: "enabled-found-null", policy: "1", found: true},
		{name: "enabled-empty-list", policy: "1", found: true, out: &[]int{}, cached: true},
		{name: "enabled-ignores-false", policy: "1", out: &[]int{7}, cached: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.SiteID, s.ID, s.InstanceName = text("1000"), text("101"), text("original instance")
			s.Class, s.ReplyList = auth.NewWAPClassModel(), tc.initial
			old, result := text("old builder"), text("same builder")
			s.PreNextTitle = &old
			bbs, user, ad, dictionary := new(int), new(int), new(int), new(int)
			terminal := errors.New("reply boundary")
			queries, lookups, constructors, faces := 0, 0, 0, 0
			stores := []string{}
			body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
				GetPreNextTitle: func(owner any, ver, lang, url, site, class, id, order legacy.Text) (*legacy.Text, error) {
					queries++
					if owner != bbs || site.String() != "1000" || class.String() != "42 and topic=7" || id.String() != "101" || order.String() != "desc" {
						t.Fatal("saved navigation owner or original arguments changed")
					}
					return &result, nil
				},
				ReplyCache: auth.WAPBookViewReplyCacheSteps{
					OpenCache: func() (legacy.Text, error) {
						if s.PreNextTitle != &result || queries != 1 || !reflect.DeepEqual(stores, []string{"preNextTitle"}) {
							t.Fatal("cache policy preceded original title store")
						}
						return text(tc.policy), nil
					},
					CacheDictionary: func() (any, error) {
						if tc.policy != "1" {
							t.Fatal("disabled cache loaded dictionary")
						}
						return dictionary, nil
					},
					TryGetValue: func(owner any, key legacy.Text) (auth.WAPBookViewReplyCacheLookup, error) {
						lookups++
						if owner != dictionary || key.String() != "bbsRe1000101" {
							t.Fatal("cache key or captured dictionary changed")
						}
						return auth.WAPBookViewReplyCacheLookup{Found: tc.found, List: tc.out}, nil
					},
					ReplyConstructor: func(frame *auth.WAPBookViewState, u, a, b any, instance legacy.Text) error {
						constructors++
						if frame != s || u != user || a != ad || b != bbs || instance.String() != "original instance" || frame.ReplyList != nil {
							t.Fatal("reply constructor lost original frame/locals")
						}
						return terminal
					},
					FaceGetter: func(frame *auth.WAPBookViewState, u, a, b any, class *auth.WAPClassModel) error {
						faces++
						want := tc.initial
						if tc.policy == "1" {
							want = tc.out
						}
						if frame != s || u != user || a != ad || b != bbs || class != s.Class || frame.ReplyList != want {
							t.Fatal("cached reply lost original frame/out reference")
						}
						return terminal
					},
				},
			}}
			body = f.WAPBLL.BindBookViewBody(context.Background(), body)
			p := f.bindBookViewCharge(context.Background(), s, bbs, nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{
				AfterStore: func(frame *auth.WAPBookViewState, name string, value any, offset int) error {
					if frame != s || name == "preNextTitle" && (value != &result || offset != 0x546a) || name == "relistVo" && offset != 0x3e8f {
						t.Fatal("charge store hook lost state/value/offset")
					}
					stores = append(stores, name)
					return nil
				},
			})
			err := p.PreNext(s, user, ad, bbs, text("2"), text("zh"), text("/fixture"), s.SiteID, text("42 and topic=7"), s.ID, text("desc"))
			if err != terminal || queries != 1 || tc.cached && (faces != 1 || constructors != 0) || !tc.cached && (constructors != 1 || faces != 0) {
				t.Fatal("navigation fabricated success or selected wrong reply branch", err, queries, constructors, faces)
			}
			wantStores := []string{"preNextTitle"}
			if tc.policy == "1" {
				wantStores = append(wantStores, "relistVo")
				if lookups != 1 {
					t.Fatal("cache lookup duplicated", lookups)
				}
			} else if lookups != 0 {
				t.Fatal("disabled cache performed a lookup")
			}
			if !reflect.DeepEqual(stores, wantStores) {
				t.Fatal(stores, wantStores)
			}
		})
	}
}

func TestBookViewNavigationCacheOnlyAndPendingContinuation(t *testing.T) {
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	title := legacy.TextFromString("existing navigation")
	s.PreNextTitle = &title
	body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
		GetPreNextTitle: func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error) {
			t.Fatal("cache-only path queried navigation")
			return nil, nil
		},
		ReplyCache: auth.WAPBookViewReplyCacheSteps{
			OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		},
	}}
	p := f.bindBookViewCharge(context.Background(), s, new(int), nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{})
	if err := p.CachePolicy(s, nil, nil); !errors.Is(err, auth.ErrWAPBookViewPending) || s.PreNextTitle != &title {
		t.Fatal("unimplemented reply constructor fabricated completion or reset navigation", err)
	}
	s.ReplyList = &[]int{}
	s.Class, s.Book = auth.NewWAPClassModel(), auth.NewWAPBBSModel()
	if err := p.CachePolicy(s, nil, nil); !errors.Is(err, auth.ErrWAPBookViewPending) || s.PreNextTitle != &title {
		t.Fatal("unimplemented reached Visit fabricated completion", err)
	}
}

func TestBookViewNavigationFailureStopsBeforeCache(t *testing.T) {
	f := runtimeWAPRender(t)
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	old := legacy.TextFromString("unchanged")
	s.PreNextTitle = &old
	body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
		GetPreNextTitle: func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error) {
			return nil, auth.ErrWAPBBSPreNextPending
		},
		ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) {
			t.Fatal("failed navigation read reply cache")
			return nil, nil
		}},
	}}
	p := f.bindBookViewCharge(context.Background(), s, new(int), nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{})
	if err := p.PreNext(s, nil, nil, p.BBS, nil, nil, nil, nil, nil, nil, nil); !errors.Is(err, auth.ErrWAPBBSPreNextPending) || s.PreNextTitle != &old {
		t.Fatal("navigation failure mutated builder or became success", err)
	}
}

func TestBookViewNavigationUsesActualCapturedReplyDictionary(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	if err := f.WAPCache.Fields().SetText("enabled", text("1")); err != nil {
		t.Fatal(err)
	}
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	s.SiteID, s.ID, s.Class = text("1000"), text("101"), auth.NewWAPClassModel()
	list, replacement := &[]int{7}, &[]int{9}
	key := text("bbsRe1000101")
	old := f.WAPCache.BBSRe.Load()
	if err := old.Add(key, list); err != nil {
		t.Fatal(err)
	}
	next := &auth.WAPDictionary[any]{}
	if err := next.Add(key, replacement); err != nil {
		t.Fatal(err)
	}
	bbs, user, ad := new(int), new(int), new(int)
	terminal := errors.New("cached rendering boundary")
	stages := []string{}
	body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{ReplyCache: auth.WAPBookViewReplyCacheSteps{
		FaceGetter: func(frame *auth.WAPBookViewState, u, a, b any, class *auth.WAPClassModel) error {
			if frame != s || u != user || a != ad || b != bbs || class != s.Class || frame.ReplyList != list {
				t.Fatal("actual cache lookup reloaded dictionary or lost locals")
			}
			return terminal
		},
	}}}
	p := f.bindBookViewCharge(context.Background(), s, bbs, nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{
		AfterOperation: func(event *auth.WAPBookViewEvent) error {
			stages = append(stages, event.Stage)
			if event.Stage == "cache-dictionary" {
				if event.Value != old {
					t.Fatal("actual cache dictionary was not captured")
				}
				f.WAPCache.BBSRe.Store(next)
			}
			return nil
		},
	})
	if err := p.CachePolicy(s, user, ad); err != terminal || !reflect.DeepEqual(stages, []string{"open-cache", "cache-dictionary", "cache-try-get"}) {
		t.Fatal("actual cache leaves or charge hooks changed", err, stages)
	}
}

func TestBookViewNavigationBindingPreservesChargeOverrides(t *testing.T) {
	f := runtimeWAPRender(t)
	terminal := errors.New("custom navigation boundary")
	calls := 0
	body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
		GetPreNextTitle: func(any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) (*legacy.Text, error) {
			t.Fatal("explicit charge continuation was replaced")
			return nil, nil
		},
		ReplyCache: auth.WAPBookViewReplyCacheSteps{OpenCache: func() (legacy.Text, error) {
			t.Fatal("explicit cache continuation was replaced")
			return nil, nil
		}},
	}}
	p := f.bindBookViewCharge(context.Background(), nil, nil, nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{
		PreNext: func(*auth.WAPBookViewState, any, any, any, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text, legacy.Text) error {
			calls++
			return terminal
		},
		CachePolicy: func(*auth.WAPBookViewState, any, any) error {
			calls++
			return terminal
		},
	})
	if p.PreNext(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil) != terminal || p.CachePolicy(nil, nil, nil) != terminal || calls != 2 {
		t.Fatal("non-nil navigation overrides changed", calls)
	}
}
