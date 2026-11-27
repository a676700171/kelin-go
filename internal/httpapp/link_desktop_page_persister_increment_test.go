package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopPersisterTestOwner(t *testing.T) *linkDesktopPagePersisterOwner {
	t.Helper()
	o, err := newLinkDesktopPagePersisterOwner(linkDesktopControlStateLoadTestOwner(t))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func linkDesktopPersisterTestPage(t *testing.T, o *linkDesktopPagePersisterOwner) *linkDesktopPagePersisterPage {
	t.Helper()
	p := linkDesktopControlStateLoadTestPage(t, o.ControlState)
	// Remove the old helper's declared null provider before the real binding.
	p.Page.PersisterControlState = nil
	page, err := o.bindPage(p)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func linkDesktopPersisterTestHidden(t *testing.T, p *linkDesktopPagePersisterPage) *linkDesktopPageStatePersister {
	t.Helper()
	h, err := p.statePersister()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func linkDesktopPersisterTestRequest(p *linkDesktopPagePersisterPage) {
	p.RequestValues = func() (any, error) { return &struct{}{}, nil }
	p.RequestViewState = func() (legacy.Text, error) { return legacy.TextFromString("declared-string-provider"), nil }
}

type linkDesktopPersisterTestViewStateError struct{}

func (*linkDesktopPersisterTestViewStateError) Error() string                    { return "declared ViewStateException" }
func (*linkDesktopPersisterTestViewStateError) isLinkDesktopViewStateException() {}

func TestLinkDesktopPagePersisterIncrementOwnerBoundaries(t *testing.T) {
	if _, err := newLinkDesktopPagePersisterOwner(nil); err == nil {
		t.Fatal("missing ControlState owner")
	}
	linkDesktopCollectionTestFailure(t, func() error { _, err := newLinkDesktopHiddenFieldPersister(nil); return err }(), "ArgumentNullException")
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	if _, err := o.bindPage(p.ControlState); err == nil {
		t.Fatal("duplicate Page owner")
	}
	other := linkDesktopPersisterTestOwner(t)
	foreign := linkDesktopControlStateLoadTestPage(t, other.ControlState)
	if _, err := o.bindPage(foreign); err == nil {
		t.Fatal("mixed Page owner")
	}
	conflict := linkDesktopControlStateLoadTestPage(t, o.ControlState)
	if _, err := o.bindPage(conflict); err == nil || o.Pages[conflict] != nil || conflict.Page.PersisterControlState == nil {
		t.Fatal("existing service ownership was overwritten")
	}
	backing := &linkDesktopControlTreeAdapter{}
	if err := o.bindAdapter(backing, &linkDesktopPagePersisterAdapter{Page: p}); err != nil {
		t.Fatal(err)
	}
	if err := o.bindAdapter(backing, nil); err == nil {
		t.Fatal("adapter duplicate")
	}
}

func TestLinkDesktopPagePersisterIncrementPageAdapterDiscardReturn(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	backing, returned := &linkDesktopControlTreeAdapter{}, &linkDesktopControlTreeAdapter{}
	a := &linkDesktopPagePersisterAdapter{Page: p}
	if err := o.bindAdapter(backing, a); err != nil {
		t.Fatal(err)
	}
	c := p.ControlState.Page.Control
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) {
		c.Runtime.Life.Loading.Node.Adapter = backing
		return returned, nil
	}
	value, err := p.pageAdapter()
	if err != nil || value != a || c.Runtime.Life.Loading.Node.Adapter != backing || c.Runtime.Life.Loading.Node.Control.Flags&32768 != 0 {
		t.Fatal("Page must read backing, discard virtual return, not commit Control flag", err)
	}
}

func TestLinkDesktopPagePersisterIncrementPageAdapterCacheRetry(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	c := p.ControlState.Page.Control
	calls := 0
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { calls++; return &linkDesktopControlTreeAdapter{}, nil }
	for i := 0; i < 2; i++ {
		if value, err := p.pageAdapter(); err != nil || value != nil {
			t.Fatal("null backing despite nonnull virtual return", err)
		}
	}
	backing := &linkDesktopControlTreeAdapter{}
	a := &linkDesktopPagePersisterAdapter{Page: p}
	if err := o.bindAdapter(backing, a); err != nil {
		t.Fatal(err)
	}
	c.Runtime.Life.Loading.Node.Adapter = backing
	if value, err := p.pageAdapter(); err != nil || value != a || calls != 3 {
		t.Fatal("null PageAdapter cache must retry", err, calls)
	}
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) {
		t.Fatal("cached adapter redispatched")
		return nil, nil
	}
	c.Runtime.Life.Loading.Node.Adapter = nil
	if value, err := p.pageAdapter(); err != nil || value != a {
		t.Fatal("cached adapter must survive backing mutation", err)
	}
}

func TestLinkDesktopPagePersisterIncrementPageAdapterCastFailure(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	c := p.ControlState.Page.Control
	backing := &linkDesktopControlTreeAdapter{}
	c.Runtime.Life.Loading.Node.Adapter = backing
	if _, err := p.pageAdapter(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("unknown backing type must remain pending", err)
	}
	if err := o.bindAdapter(backing, nil); err != nil {
		t.Fatal(err)
	}
	_, err := p.pageAdapter()
	linkDesktopCollectionTestFailure(t, err, "InvalidCastException")
	failure := errors.New("ResolveAdapter failed")
	c.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) { return nil, failure }
	if _, err := p.pageAdapter(); !errors.Is(err, failure) || p.Adapter != nil || c.Runtime.Life.Loading.Node.Adapter != backing {
		t.Fatal("dispatch/cast failure must not clear backing or fill cache", err)
	}
}

func TestLinkDesktopPagePersisterIncrementPersisterDefaultCache(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	h := linkDesktopPersisterTestHidden(t, p)
	if h.Page != p || h.Load == nil || h.Save == nil {
		t.Fatal("real HiddenField persister not created")
	}
	p.ControlState.Page.Control.ResolveAdapter = func() (*linkDesktopControlTreeAdapter, error) {
		t.Fatal("cached persister resolved adapter")
		return nil, nil
	}
	if next := linkDesktopPersisterTestHidden(t, p); next != h {
		t.Fatal("Page persister cache not shared")
	}
}

func TestLinkDesktopPagePersisterIncrementPersisterNullAssignment(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	backing := &linkDesktopControlTreeAdapter{}
	sideEffect := &linkDesktopPageStatePersister{Page: p}
	a := &linkDesktopPagePersisterAdapter{Page: p, GetStatePersister: func() (*linkDesktopPageStatePersister, error) {
		p.Persister = sideEffect
		return nil, nil
	}}
	if err := o.bindAdapter(backing, a); err != nil {
		t.Fatal(err)
	}
	p.ControlState.Page.Control.Runtime.Life.Loading.Node.Adapter = backing
	h := linkDesktopPersisterTestHidden(t, p)
	if h == sideEffect || h.Page != p || h.Load == nil {
		t.Fatal("null adapter return must overwrite side effect before fallback")
	}
}

func TestLinkDesktopPagePersisterIncrementPersisterAdapterPage(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p, adapterPage := linkDesktopPersisterTestPage(t, o), linkDesktopPersisterTestPage(t, o)
	backing := &linkDesktopControlTreeAdapter{}
	a := &linkDesktopPagePersisterAdapter{Page: adapterPage, BasePageAdapter: true}
	if err := o.bindAdapter(backing, a); err != nil {
		t.Fatal(err)
	}
	p.ControlState.Page.Control.Runtime.Life.Loading.Node.Adapter = backing
	h := linkDesktopPersisterTestHidden(t, p)
	if h.Page != adapterPage || p.Persister != h {
		t.Fatal("base PageAdapter creates persister from its own Page, not caller Page")
	}
}

func TestLinkDesktopPagePersisterIncrementPersisterFailureCommit(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	failure := errors.New("GetStatePersister failed")
	sideEffect := &linkDesktopPageStatePersister{Page: p}
	p.Adapter = &linkDesktopPagePersisterAdapter{Page: p, GetStatePersister: func() (*linkDesktopPageStatePersister, error) {
		p.Persister = sideEffect
		return nil, failure
	}}
	if _, err := p.statePersister(); !errors.Is(err, failure) || p.Persister != sideEffect {
		t.Fatal("throw must precede return assignment and preserve earlier mutation", err)
	}
	if value, err := p.statePersister(); err != nil || value != sideEffect {
		t.Fatal("committed persister not returned on subsequent read", err)
	}
	p.Persister = nil
	p.Adapter.GetStatePersister = nil
	if _, err := p.statePersister(); !errors.Is(err, errLinkDesktopStateObjectPending) || p.Persister != nil {
		t.Fatal("unknown derived adapter became base default", err)
	}
}

func TestLinkDesktopPagePersisterIncrementFormatterCacheRetry(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	f := &linkDesktopPersisterFormatter{}
	calls := 0
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) {
		calls++
		h.Formatter = f
		if calls == 1 {
			return nil, nil
		}
		return f, nil
	}
	if value, err := h.stateFormatter(); err != nil || value != nil || h.Formatter != nil {
		t.Fatal("factory null return must overwrite side-effect cache", err)
	}
	if value, err := h.stateFormatter(); err != nil || value != f || calls != 2 {
		t.Fatal("null factory result must be retried", err)
	}
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) {
		t.Fatal("non-null formatter redispatched")
		return nil, nil
	}
	if value, err := h.stateFormatter(); err != nil || value != f {
		t.Fatal(err)
	}
}

func TestLinkDesktopPagePersisterIncrementLoadNoRequestEmpty(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	h.ViewState, h.ControlState = int32(7), int32(8)
	p.RequestValues = func() (any, error) { return (*struct{})(nil), nil }
	p.RequestViewState = func() (legacy.Text, error) { t.Fatal("viewstate getter without request"); return nil, nil }
	if err := h.Load(); err != nil {
		t.Fatal(err)
	}
	p.RequestValues = func() (any, error) { return &struct{}{}, nil }
	p.RequestViewState = func() (legacy.Text, error) { return legacy.Text{}, nil }
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) { t.Fatal("formatter for empty state"); return nil, nil }
	if err := h.Load(); err != nil || h.ViewState != int32(7) || h.ControlState != int32(8) {
		t.Fatal("empty/no request must preserve states", err)
	}
}

func TestLinkDesktopPagePersisterIncrementLoadPairOrder(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	linkDesktopPersisterTestRequest(p)
	view := &linkDesktopStateTriplet{First: int32(9)}
	control := &linkDesktopStateDictionary{}
	pair := &linkDesktopStatePair{First: view, Second: control}
	h.Formatter = &linkDesktopPersisterFormatter{Deserialize: func(text legacy.Text) (any, error) {
		if text.String() != "declared-string-provider" {
			t.Fatal("unexpected request state", text)
		}
		return pair, nil
	}}
	if err := h.Load(); err != nil || h.ViewState != view || h.ControlState != control {
		t.Fatal("wire Pair.First is ViewState, not ControlState", err)
	}
	pair.First, pair.Second = nil, nil
	if err := h.Load(); err != nil || h.ViewState != nil || h.ControlState != nil {
		t.Fatal("Pair null fields must overwrite prior state", err)
	}
}

func TestLinkDesktopPagePersisterIncrementLoadGetterCatch(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	failure := errors.New("request getter failed")
	wrapped := errors.New("declared ThrowViewStateError")
	caught := 0
	p.ThrowViewStateError = func(err error, state legacy.Text) error {
		caught++
		if !errors.Is(err, failure) || state != nil {
			t.Fatal("getter failure has initial null persistedState", err, state)
		}
		return wrapped
	}
	p.RequestValues = func() (any, error) { return nil, failure }
	if err := h.Load(); !errors.Is(err, failure) || caught != 0 {
		t.Fatal("RequestValueCollection getter is outside catch", err)
	}
	p.RequestValues = func() (any, error) { return &struct{}{}, nil }
	p.RequestViewState = func() (legacy.Text, error) { return legacy.TextFromString("uncommitted"), failure }
	if err := h.Load(); !errors.Is(err, wrapped) || caught != 1 {
		t.Fatal("RequestViewStateString getter is inside catch", err)
	}
}

func TestLinkDesktopPagePersisterIncrementLoadInvalidPair(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	linkDesktopPersisterTestRequest(p)
	h.ViewState, h.ControlState = int32(1), int32(2)
	var value any = &linkDesktopStateTriplet{}
	h.Formatter = &linkDesktopPersisterFormatter{Deserialize: func(legacy.Text) (any, error) { return value, nil }}
	caught := 0
	p.ThrowViewStateError = func(err error, text legacy.Text) error {
		caught++
		kind := "InvalidCastException"
		if caught == 2 {
			kind = "NullReferenceException"
		}
		linkDesktopCollectionTestFailure(t, err, kind)
		if text.String() != "declared-string-provider" {
			t.Fatal("state passed to throw helper")
		}
		return err
	}
	if err := h.Load(); err == nil {
		t.Fatal("wrong Pair type accepted")
	}
	value = (*linkDesktopStatePair)(nil)
	if err := h.Load(); err == nil || caught != 2 || h.ViewState != int32(1) || h.ControlState != int32(2) {
		t.Fatal("failed cast/null Pair must not overwrite prior state", err)
	}
}

func TestLinkDesktopPagePersisterIncrementLoadImmediateRethrow(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	linkDesktopPersisterTestRequest(p)
	viewError := &linkDesktopPersisterTestViewStateError{}
	immediate := fmt.Errorf("outer: %w", viewError)
	var failure error = immediate
	h.Formatter = &linkDesktopPersisterFormatter{Deserialize: func(legacy.Text) (any, error) { return nil, failure }}
	caught := 0
	p.ThrowViewStateError = func(err error, text legacy.Text) error { caught++; return err }
	if err := h.Load(); err != immediate || caught != 0 {
		t.Fatal("rethrow must return original exception, not its inner", err)
	}
	failure = fmt.Errorf("deeper: %w", immediate)
	if err := h.Load(); err != failure || caught != 1 {
		t.Fatal("deeper ViewStateException must not trigger immediate-inner rethrow", err)
	}
	failure = viewError
	if err := h.Load(); err != viewError || caught != 2 {
		t.Fatal("outer ViewStateException alone is not the inner type", err)
	}
}

func TestLinkDesktopPagePersisterIncrementSaveEmptyFreshStates(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	p.ClientState = legacy.TextFromString("old")
	h.ViewState, h.ControlState = (*linkDesktopStatePair)(nil), (*linkDesktopStateDictionary)(nil)
	if err := h.Save(); err != nil || p.ClientState.String() != "old" {
		t.Fatal("both CLR null states must skip formatter and assignment", err)
	}
	h.ControlState = int32(0)
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) {
		h.ViewState, h.ControlState = int32(10), false
		return &linkDesktopPersisterFormatter{Serialize: func(value any) (legacy.Text, error) {
			pair, ok := value.(*linkDesktopStatePair)
			if !ok || pair.First != int32(10) || pair.Second != false {
				t.Fatal("Save must read fresh ViewState/ControlState after formatter creation", value)
			}
			return legacy.TextFromString("declared-serialized-state"), nil
		}}, nil
	}
	if err := h.Save(); err != nil || p.ClientState.String() != "declared-serialized-state" {
		t.Fatal("boxed zero/false are not null; Save must assign serializer output", err)
	}
}

func TestLinkDesktopPagePersisterIncrementSaveFailureClientState(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	h.ViewState = true
	p.ClientState = legacy.TextFromString("old")
	failure := errors.New("serialize failed")
	h.Formatter = &linkDesktopPersisterFormatter{Serialize: func(any) (legacy.Text, error) { return nil, failure }}
	p.ThrowViewStateError = func(error, legacy.Text) error { t.Fatal("Save has no Load catch"); return nil }
	if err := h.Save(); !errors.Is(err, failure) || p.ClientState.String() != "old" {
		t.Fatal("failed serialize must leave ClientState unchanged", err)
	}
	h.Formatter = nil
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) { return nil, failure }
	if err := h.Save(); !errors.Is(err, failure) || p.ClientState.String() != "old" {
		t.Fatal("factory failure must precede serialization/ClientState", err)
	}
}

func TestLinkDesktopPagePersisterIncrementSaveCapturedPage(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p, next := linkDesktopPersisterTestPage(t, o), linkDesktopPersisterTestPage(t, o)
	h := linkDesktopPersisterTestHidden(t, p)
	h.ViewState = true
	next.ClientState = legacy.TextFromString("next-old")
	p.CreateFormatter = func() (*linkDesktopPersisterFormatter, error) {
		h.Page = next
		return &linkDesktopPersisterFormatter{Serialize: func(any) (legacy.Text, error) { return legacy.TextFromString("captured"), nil }}, nil
	}
	if err := h.Save(); err != nil || p.ClientState.String() != "captured" || next.ClientState.String() != "next-old" {
		t.Fatal("Page receiver must be captured before formatter evaluation", err)
	}
}

func TestLinkDesktopPagePersisterIncrementPendingNotSwallowed(t *testing.T) {
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	h := linkDesktopPersisterTestHidden(t, p)
	linkDesktopPersisterTestRequest(p)
	p.ThrowViewStateError = func(error, legacy.Text) error {
		t.Fatal("implementation pending converted to framework success/error")
		return nil
	}
	if err := h.Load(); !errors.Is(err, errLinkDesktopStateObjectPending) || h.ViewState != nil || h.ControlState != nil {
		t.Fatal("missing real formatter must remain pending", err)
	}
	h.ViewState = true
	if err := h.Save(); !errors.Is(err, errLinkDesktopStateObjectPending) || p.ClientState != nil {
		t.Fatal("wire codec was silently installed as authenticated formatter", err)
	}
}

func TestLinkDesktopPagePersisterIncrementSharedRegistrationClear(t *testing.T) {
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	child := linkDesktopControlStateLoadTestControl(t, o.ControlState, "child")
	p.ControlState.Page.Control.Runtime.Life.Loading.Node.Control.Flags |= 128
	collection := linkDesktopCollectionTestCollection(t, p.ControlState.Page.Control.Runtime)
	if err := collection.add(child.Control.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	dictionary := &linkDesktopStateDictionary{Entries: []linkDesktopStateDictionaryEntry{{Key: legacy.TextFromString("child"), Value: &linkDesktopStatePair{First: int32(17)}}}}
	h := linkDesktopPersisterTestHidden(t, p)
	linkDesktopPersisterTestRequest(p)
	h.Formatter = &linkDesktopPersisterFormatter{Deserialize: func(legacy.Text) (any, error) {
		return &linkDesktopStatePair{First: &linkDesktopStateTriplet{}, Second: dictionary}, nil
	}}
	if err := h.Load(); err != nil {
		t.Fatal(err)
	}
	loads := 0
	child.LoadSelf = func(value any) error {
		loads++
		if value != int32(17) {
			t.Fatal("registration loaded wrong persisted cell", value)
		}
		return nil
	}
	if err := p.ControlState.Page.register(child.Control.Runtime); err != nil || loads != 1 || child.Control.Runtime.Life.Loading.Node.Control.Flags&1048576 == 0 {
		t.Fatal("HiddenField -> real Page registry -> same ControlState loader", err)
	}
	if err := p.ControlState.registerClear(child.Control.Runtime); err != nil || dictionary.Entries[0].Value != nil || len(dictionary.Entries) != 1 {
		t.Fatal("real FindControl/clear must mutate the persister's same dictionary", err)
	}
	value, err := p.ControlState.Page.PersisterControlState()
	if err != nil || value != dictionary || !slices.Equal(dictionary.Entries[0].Key.(legacy.Text), legacy.TextFromString("child")) {
		t.Fatal("state service not bound to persister identity", err)
	}
}
