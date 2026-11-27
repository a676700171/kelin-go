package httpapp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// All allocation/registry fixtures and virtual/static callbacks are SYNTHETIC.
// These tests qualify no native target, automatic hookup, full Page or HTTP/SQL.
func sharedInitIncrementCollection(t *testing.T, r *linkDesktopControlRuntime) *linkDesktopControlCollectionState {
	t.Helper()
	c, err := newLinkDesktopControlCollectionDefault(r)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sharedInitIncrementChild(t *testing.T, p *linkDesktopAddUserOrderedProvider, h *linkDesktopAddUserSharedFieldHost) *linkDesktopControlRuntime {
	t.Helper()
	object, err := p.allocate(linkDesktopAddUserOrderedTextBox)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.bindControl(object.Runtime); err != nil {
		t.Fatal(err)
	}
	return object.Runtime
}

func sharedInitIncrementHolder(c *linkDesktopControlCollectionState) *linkDesktopAddUserOccasionalFields {
	return &linkDesktopAddUserOccasionalFields{linkDesktopAddUserConcreteCollectionFields: linkDesktopAddUserConcreteCollectionFields{Controls: c}}
}

func TestLinkDesktopAddUserSharedInitIncrementSelfWithoutAllocation(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	args := &struct{ Marker int }{Marker: 1}
	var trace []string
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		t.Fatal("InitRecursive allocated occasional fields")
		return nil, nil
	}
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(actual *linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) {
			trace = append(trace, "resolve")
			if actual != r || actual.Life.Loading.Node.Control.State != 0 {
				t.Fatal("resolve receiver/state changed")
			}
			// The original ResolveAdapter return is discarded, not installed.
			return &linkDesktopControlTreeAdapter{}, nil
		},
		GetPageVirtual: func(actual *linkDesktopControlRuntime) (any, error) {
			trace = append(trace, "page")
			if actual != r || actual.Life.Loading.Node.Control.State != 2 {
				t.Fatal("state2 did not precede theme Page getter")
			}
			return (*linkDesktopControlRuntime)(nil), nil
		},
		EventArgsEmpty: func() (any, error) { trace = append(trace, "empty"); return args, nil },
		OnInitVirtual: func(actual *linkDesktopControlRuntime, value any) error {
			trace = append(trace, "init")
			if actual != r || value != args || actual.Life.Loading.Node.Control.State != 2 {
				t.Fatal("OnInit receiver/Empty/state changed")
			}
			return nil
		},
		TrackViewStateVirtual: func(actual *linkDesktopControlRuntime) error {
			trace = append(trace, "track")
			if actual != r || actual.Life.Loading.Node.Control.State != 3 {
				t.Fatal("state3 did not precede Track")
			}
			return nil
		},
	}
	if err := h.initRecursive(r, nil, s); err != nil || !slices.Equal(trace, []string{"resolve", "page", "empty", "init", "track"}) {
		t.Fatalf("self init trace=%v err=%v", trace, err)
	}
	if h.Controls[r].Occasional != nil || r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil || r.Life.Loading.Node.Adapter != nil {
		t.Fatal("Init allocated/projected split fields or retained discarded adapter result")
	}
}

func TestLinkDesktopAddUserSharedInitIncrementCapturedAdapterAndEmpty(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	before, after := &linkDesktopControlTreeAdapter{}, &linkDesktopControlTreeAdapter{}
	args := &struct{ Marker int }{Marker: 2}
	var trace []string
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(actual *linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) {
			actual.Life.Loading.Node.Adapter = before
			return nil, nil
		},
		GetPageVirtual: func(*linkDesktopControlRuntime) (any, error) { return nil, nil },
		EventArgsEmpty: func() (any, error) {
			trace = append(trace, "empty")
			r.Life.Loading.Node.Adapter = after
			return args, nil
		},
		AdapterOnInitVirtual: func(actual *linkDesktopControlTreeAdapter, value any) error {
			trace = append(trace, "adapter")
			if actual != before || value != args || r.Life.Loading.Node.Adapter != after || r.Life.Loading.Node.Control.State != 2 {
				t.Fatal("adapter receiver was reloaded after Empty")
			}
			return nil
		},
		OnInitVirtual: func(*linkDesktopControlRuntime, any) error {
			t.Fatal("base OnInit substituted for adapter")
			return nil
		},
		TrackViewStateVirtual: func(*linkDesktopControlRuntime) error { trace = append(trace, "track"); return nil },
	}
	if err := h.initRecursive(r, nil, s); err != nil || !slices.Equal(trace, []string{"empty", "adapter", "track"}) {
		t.Fatalf("captured adapter trace=%v err=%v", trace, err)
	}

	_, plainHost, plain := linkDesktopSharedFieldsFirstFixture(t)
	trace = nil
	s.ResolveAdapterVirtual = func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil }
	s.EventArgsEmpty = func() (any, error) { plain.Life.Loading.Node.Adapter = after; return args, nil }
	s.OnInitVirtual = func(actual *linkDesktopControlRuntime, value any) error {
		trace = append(trace, "self")
		if actual != plain || value != args {
			t.Fatal("captured no-adapter receiver changed")
		}
		return nil
	}
	s.AdapterOnInitVirtual = func(*linkDesktopControlTreeAdapter, any) error {
		t.Fatal("late adapter changed selected branch")
		return nil
	}
	if err := plainHost.initRecursive(plain, nil, s); err != nil || !slices.Equal(trace, []string{"self", "track"}) {
		t.Fatalf("no-adapter branch trace=%v err=%v", trace, err)
	}
}

func TestLinkDesktopAddUserSharedInitIncrementLiveChildrenAndPage(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 4
	r.Life.Loading.Node.Control.Flags |= 128
	first := sharedInitIncrementCollection(t, r)
	countReceiver := sharedInitIncrementCollection(t, r)
	item0Receiver := sharedInitIncrementCollection(t, r)
	item1Receiver := sharedInitIncrementCollection(t, r)
	restoreReceiver := sharedInitIncrementCollection(t, r)
	left, right := sharedInitIncrementChild(t, p, h), sharedInitIncrementChild(t, p, h)
	left.Life.Loading.Node.Control.Flags &^= 64
	right.Life.Loading.RawID = legacy.Text{}
	page0, page1 := &struct{ Marker int }{Marker: 3}, &struct{ Marker int }{Marker: 4}
	prior := legacy.TextFromString("old-lock")
	if _, err := linkDesktopAddUserConcreteSetCollectionReadOnly(first, prior); err != nil {
		t.Fatal(err)
	}
	var trace []string
	pageCalls, countCalls := 0, 0
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) {
			trace = append(trace, "resolve")
			h.Controls[r].Occasional = sharedInitIncrementHolder(first)
			return nil, nil
		},
		SetCollectionReadOnly: func(c *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
			if c == first {
				trace = append(trace, "lock")
				if value.String() != "Parent_collections_readonly" {
					t.Fatal("wrong readonly message")
				}
				h.Controls[r].Occasional = sharedInitIncrementHolder(countReceiver)
			} else {
				trace = append(trace, "restore")
				if c != restoreReceiver || !slices.Equal(value, prior) {
					t.Fatal("restore did not reread collection/use retained string")
				}
			}
			return linkDesktopAddUserConcreteSetCollectionReadOnly(c, value)
		},
		CollectionCountVirtual: func(c *linkDesktopControlCollectionState) (int32, error) {
			trace = append(trace, "count")
			countCalls++
			if c != countReceiver || countCalls != 1 {
				t.Fatal("Count receiver cached or Count repeated")
			}
			h.Controls[r].Occasional.Controls = item0Receiver
			return 2, nil
		},
		CollectionItemVirtual: func(c *linkDesktopControlCollectionState, i int32) (*linkDesktopControlRuntime, error) {
			if i == 0 && c == item0Receiver {
				trace = append(trace, "item0")
				return left, nil
			}
			if i == 1 && c == item1Receiver {
				trace = append(trace, "item1")
				return right, nil
			}
			t.Fatal("Item did not reread collection")
			return nil, nil
		},
		UpdateNamingContainerVirtual: func(child, naming *linkDesktopControlRuntime) error {
			trace = append(trace, "naming")
			if naming != r || (child != left && child != right) {
				t.Fatal("local naming-container argument changed")
			}
			child.Life.Loading.Naming = naming.Life.Loading
			return nil
		},
		GenerateAutomaticIDVirtual: func(child *linkDesktopControlRuntime) error {
			trace = append(trace, "id")
			if child != left {
				t.Fatal("empty nonnull ID incorrectly regenerated")
			}
			child.Life.Loading.RawID = legacy.TextFromString("automatic")
			return nil
		},
		GetPageVirtual: func(actual *linkDesktopControlRuntime) (any, error) {
			trace = append(trace, "page")
			if actual != r {
				t.Fatal("parent Page getter receiver changed")
			}
			pageCalls++
			if pageCalls == 1 {
				return page0, nil
			}
			return page1, nil
		},
		ChildInitVirtual: func(child, naming *linkDesktopControlRuntime) error {
			if naming != r || child.Life.Loading.Naming != r.Life.Loading {
				t.Fatal("UpdateNamingContainer not reached first")
			}
			if child == left {
				trace = append(trace, "child0")
				if child.Life.PageField != page0 || child.Life.Loading.RawID.String() != "automatic" {
					t.Fatal("ID and Page assignment order changed")
				}
				h.Controls[r].Occasional = sharedInitIncrementHolder(item1Receiver)
			} else if child == right {
				trace = append(trace, "child1")
				if child.Life.PageField != page1 {
					t.Fatal("parent Page result cached across children")
				}
				h.Controls[r].Occasional.Controls = restoreReceiver
			} else {
				t.Fatal("wrong local child")
			}
			return nil
		},
		TrackViewStateVirtual: func(*linkDesktopControlRuntime) error { trace = append(trace, "track"); return nil },
	}
	want := []string{"resolve", "lock", "count", "item0", "naming", "id", "page", "child0", "item1", "naming", "page", "child1", "restore", "track"}
	if err := h.initRecursive(r, right, s); err != nil || !slices.Equal(trace, want) || pageCalls != 2 || countCalls != 1 {
		t.Fatalf("children trace=%v pages=%d count=%d err=%v", trace, pageCalls, countCalls, err)
	}
	if r.Owner.Lifecycle.ReadOnly[first.Collection].String() != "Parent_collections_readonly" || !slices.Equal(r.Owner.Lifecycle.ReadOnly[restoreReceiver.Collection], prior) || r.Life.Loading.Node.Control.State != 4 {
		t.Fatal("restore/state effects changed")
	}
	if r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		t.Fatal("canonical children projected to legacy split fields")
	}
}

func TestLinkDesktopAddUserSharedInitIncrementIDAndCollectionGates(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 3
	child := sharedInitIncrementChild(t, p, h)
	c := sharedInitIncrementCollection(t, r)
	h.Controls[r].Occasional = sharedInitIncrementHolder(c)
	namingCalls, idCalls, pageCalls := 0, 0, 0
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual:  func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil },
		SetCollectionReadOnly:  linkDesktopAddUserConcreteSetCollectionReadOnly,
		CollectionCountVirtual: func(*linkDesktopControlCollectionState) (int32, error) { return 1, nil },
		CollectionItemVirtual:  func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error) { return child, nil },
		UpdateNamingContainerVirtual: func(actual, naming *linkDesktopControlRuntime) error {
			namingCalls++
			if actual != child || naming != nil {
				t.Fatal("naming flag erroneously implied by collection")
			}
			return nil
		},
		GenerateAutomaticIDVirtual: func(*linkDesktopControlRuntime) error { idCalls++; return nil },
		GetPageVirtual:             func(*linkDesktopControlRuntime) (any, error) { pageCalls++; return nil, nil },
		ChildInitVirtual: func(actual, naming *linkDesktopControlRuntime) error {
			if actual != child || naming != nil || actual.Life.PageField != nil {
				t.Fatal("nil parent Page/naming not retained")
			}
			return nil
		},
		TrackViewStateVirtual: func(*linkDesktopControlRuntime) error { return nil },
	}
	if err := h.initRecursive(r, nil, s); err != nil || namingCalls != 1 || idCalls != 0 || pageCalls != 1 {
		t.Fatalf("nil naming gate err=%v naming=%d id=%d page=%d", err, namingCalls, idCalls, pageCalls)
	}
	r.Life.Loading.Node.Control.Flags |= 128
	child.Life.Loading.Node.Control.Flags |= 64
	s.UpdateNamingContainerVirtual = func(actual, naming *linkDesktopControlRuntime) error {
		if actual != child || naming != r {
			t.Fatal("naming-container flag did not substitute this")
		}
		return nil
	}
	s.ChildInitVirtual = func(*linkDesktopControlRuntime, *linkDesktopControlRuntime) error { return nil }
	if err := h.initRecursive(r, nil, s); err != nil || idCalls != 0 {
		t.Fatalf("flag64 did not suppress automatic ID: %v", err)
	}
	h.Controls[r].Occasional.Controls = nil
	s.CollectionCountVirtual = func(*linkDesktopControlCollectionState) (int32, error) {
		t.Fatal("nil collection traversed")
		return 0, nil
	}
	if err := h.initRecursive(r, child, s); err != nil || pageCalls != 2 {
		t.Fatalf("nil existing collection gate err=%v pages=%d", err, pageCalls)
	}
}

func TestLinkDesktopAddUserSharedInitIncrementThemeReadsAndLateAdapter(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	firstPage, themePage := &struct{ Marker int }{Marker: 5}, &struct{ Marker int }{Marker: 6}
	adapter := &linkDesktopControlTreeAdapter{}
	var trace []string
	pageCalls := 0
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil },
		GetPageVirtual: func(actual *linkDesktopControlRuntime) (any, error) {
			trace = append(trace, "page")
			if actual != r || actual.Life.Loading.Node.Control.State != 2 {
				t.Fatal("theme receiver/state changed")
			}
			pageCalls++
			if pageCalls == 1 {
				return firstPage, nil
			}
			if pageCalls == 2 {
				return themePage, nil
			}
			return (*linkDesktopControlRuntime)(nil), nil
		},
		DesignMode: func(*linkDesktopControlRuntime) (bool, error) { trace = append(trace, "design"); return false, nil },
		ContainsThemeVirtual: func(page any) (bool, error) {
			trace = append(trace, "theme")
			if page != themePage {
				t.Fatal("ContainsTheme used cached first Page")
			}
			return true, nil
		},
		EnableThemingVirtual: func(*linkDesktopControlRuntime) (bool, error) { trace = append(trace, "enabled"); return true, nil },
		ApplySkin: func(actual *linkDesktopControlRuntime, page any) error {
			trace = append(trace, "skin")
			if actual != r || !linkDesktopControlStateNull(page) {
				t.Fatal("ApplySkin did not receive fresh third Page including null")
			}
			r.Life.Loading.Node.Adapter = adapter
			return nil
		},
		EventArgsEmpty: func() (any, error) { trace = append(trace, "empty"); return nil, nil },
		AdapterOnInitVirtual: func(actual *linkDesktopControlTreeAdapter, args any) error {
			trace = append(trace, "adapter")
			if actual != adapter || args != nil {
				t.Fatal("adapter was captured before skin or Empty rewritten")
			}
			return nil
		},
		OnInitVirtual: func(*linkDesktopControlRuntime, any) error {
			t.Fatal("base instead of skin-installed adapter")
			return nil
		},
		TrackViewStateVirtual: func(*linkDesktopControlRuntime) error { trace = append(trace, "track"); return nil },
	}
	want := []string{"page", "design", "page", "theme", "enabled", "page", "skin", "empty", "adapter", "track"}
	if err := h.initRecursive(r, nil, s); err != nil || pageCalls != 3 || !slices.Equal(trace, want) {
		t.Fatalf("theme trace=%v pages=%d err=%v", trace, pageCalls, err)
	}
}

func TestLinkDesktopAddUserSharedInitIncrementFailureRetainsMutations(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	c := sharedInitIncrementCollection(t, r)
	child := sharedInitIncrementChild(t, p, h)
	h.Controls[r].Occasional = sharedInitIncrementHolder(c)
	page := &struct{ Marker int }{Marker: 7}
	boom := errors.New("SYNTHETIC child Init failure")
	locks := 0
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil },
		SetCollectionReadOnly: func(actual *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
			locks++
			return linkDesktopAddUserConcreteSetCollectionReadOnly(actual, value)
		},
		CollectionCountVirtual: func(*linkDesktopControlCollectionState) (int32, error) { return 1, nil },
		CollectionItemVirtual:  func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error) { return child, nil },
		UpdateNamingContainerVirtual: func(actual, naming *linkDesktopControlRuntime) error {
			actual.Life.Loading.Node.Control.Flags = 99
			return nil
		},
		GetPageVirtual: func(*linkDesktopControlRuntime) (any, error) { return page, nil },
		ChildInitVirtual: func(actual, naming *linkDesktopControlRuntime) error {
			actual.Life.Loading.Node.Control.State = 2
			return boom
		},
		TrackViewStateVirtual: func(*linkDesktopControlRuntime) error { t.Fatal("Track after failed child"); return nil },
	}
	if err := h.initRecursive(r, nil, s); err != boom || locks != 1 || r.Life.Loading.Node.Control.State != 0 || child.Life.PageField != page || child.Life.Loading.Node.Control.State != 2 || child.Life.Loading.Node.Control.Flags != 99 || r.Owner.Lifecycle.ReadOnly[c.Collection].String() != "Parent_collections_readonly" {
		t.Fatalf("failed traversal rolled back effects: locks=%d err=%v", locks, err)
	}

	_, selfHost, self := linkDesktopSharedFieldsFirstFixture(t)
	selfBoom := errors.New("SYNTHETIC OnInit failure")
	s.ResolveAdapterVirtual = func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil }
	s.GetPageVirtual = func(*linkDesktopControlRuntime) (any, error) { return nil, nil }
	s.EventArgsEmpty = func() (any, error) { return nil, nil }
	s.OnInitVirtual = func(actual *linkDesktopControlRuntime, args any) error {
		actual.Life.Loading.RawID = legacy.TextFromString("partial-init")
		return selfBoom
	}
	if err := selfHost.initRecursive(self, nil, s); err != selfBoom || self.Life.Loading.Node.Control.State != 2 || self.Life.Loading.RawID.String() != "partial-init" {
		t.Fatalf("failed OnInit committed state3/rolled back effects: %v", err)
	}
}

func TestLinkDesktopAddUserSharedInitIncrementPendingAndThemeFailure(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	if err := h.initRecursive(r, nil, linkDesktopAddUserSharedInitSteps{}); err == nil || !strings.Contains(err.Error(), "ResolveAdapter") || r.Life.Loading.Node.Control.State != 0 {
		t.Fatalf("missing resolve was silently supplied: %v", err)
	}
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) { return nil, nil },
		GetPageVirtual:        func(*linkDesktopControlRuntime) (any, error) { return nil, nil },
	}
	if err := h.initRecursive(r, nil, s); err == nil || !strings.Contains(err.Error(), "EventArgs.Empty") || r.Life.Loading.Node.Control.State != 2 {
		t.Fatalf("missing Empty lost prior state2 or became no-op: %v", err)
	}
	_, themeHost, themed := linkDesktopSharedFieldsFirstFixture(t)
	pageCalls := 0
	s.GetPageVirtual = func(*linkDesktopControlRuntime) (any, error) {
		pageCalls++
		if pageCalls == 1 {
			return &struct{ Marker int }{Marker: 8}, nil
		}
		return nil, nil
	}
	s.DesignMode = func(*linkDesktopControlRuntime) (bool, error) { return false, nil }
	s.ContainsThemeVirtual = func(any) (bool, error) { t.Fatal("null theme Page callvirt ran"); return false, nil }
	if err := themeHost.initRecursive(themed, nil, s); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || pageCalls != 2 || themed.Life.Loading.Node.Control.State != 2 {
		t.Fatalf("reread null theme Page ignored: calls=%d err=%v", pageCalls, err)
	}
}

func TestLinkDesktopAddUserSharedInitIncrementRepeatedTrackAndTrackFailure(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	r.Life.Loading.Node.Control.State = 5
	resolveCalls, trackCalls := 0, 0
	s := linkDesktopAddUserSharedInitSteps{
		ResolveAdapterVirtual: func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error) {
			resolveCalls++
			return nil, nil
		},
		GetPageVirtual: func(*linkDesktopControlRuntime) (any, error) { t.Fatal("reinitialized state>=3"); return nil, nil },
		OnInitVirtual:  func(*linkDesktopControlRuntime, any) error { t.Fatal("repeated OnInit"); return nil },
		TrackViewStateVirtual: func(actual *linkDesktopControlRuntime) error {
			trackCalls++
			if actual != r || actual.Life.Loading.Node.Control.State != 5 {
				t.Fatal("repeated Track receiver/state changed")
			}
			return nil
		},
	}
	if err := h.initRecursive(r, nil, s); err != nil {
		t.Fatal(err)
	}
	if err := h.initRecursive(r, nil, s); err != nil || resolveCalls != 2 || trackCalls != 2 || r.Life.Loading.Node.Control.State != 5 {
		t.Fatalf("Track not called on repeated init: resolve=%d track=%d err=%v", resolveCalls, trackCalls, err)
	}
	_, freshHost, fresh := linkDesktopSharedFieldsFirstFixture(t)
	boom := errors.New("SYNTHETIC Track failure")
	s.GetPageVirtual = func(*linkDesktopControlRuntime) (any, error) { return nil, nil }
	s.EventArgsEmpty = func() (any, error) { return nil, nil }
	s.OnInitVirtual = func(*linkDesktopControlRuntime, any) error { return nil }
	s.TrackViewStateVirtual = func(*linkDesktopControlRuntime) error { return boom }
	if err := freshHost.initRecursive(fresh, nil, s); err != boom || fresh.Life.Loading.Node.Control.State != 3 {
		t.Fatalf("Track failure rolled back committed state3: %v", err)
	}
}
