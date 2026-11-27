package httpapp

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// This fresh allocation/registry fixture and all injected constructor callbacks
// are SYNTHETIC. These tests cover shared-field bodies and adapter timing only,
// not a real core Page constructor, CLR lifecycle, emitted form, HTTP or SQL.
func linkDesktopSharedFieldsFirstFixture(t *testing.T) (*linkDesktopAddUserOrderedProvider, *linkDesktopAddUserSharedFieldHost, *linkDesktopControlRuntime) {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	runtime := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	p, err := newLinkDesktopAddUserOrderedProvider(runtime, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	object, err := p.allocate(linkDesktopAddUserOrderedTextBox)
	if err != nil {
		t.Fatal(err)
	}
	h, err := newLinkDesktopAddUserSharedFieldHost(p, linkDesktopAddUserSharedFieldSteps{})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.bindControl(object.Runtime); err != nil {
		t.Fatal(err)
	}
	return p, h, object.Runtime
}

func TestLinkDesktopSharedFieldsFirstEnsureDefaultsAndLateFailure(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	if err := h.ensure(r); err != nil {
		t.Fatal(err)
	}
	fields := h.Controls[r].Occasional
	if fields == nil || !reflect.DeepEqual(*fields, linkDesktopAddUserOccasionalFields{}) {
		t.Fatal("OccasionalFields constructor introduced a nonzero/default member")
	}
	if r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil || r.Life.Loading.Node.Control.Bag != nil {
		t.Fatal("Ensure wrote legacy split state or allocated a StateBag/collection")
	}
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		t.Fatal("ready Ensure reran its constructor")
		return nil, nil
	}
	if err := h.ensure(r); err != nil || h.Controls[r].Occasional != fields {
		t.Fatal("ready Ensure changed its same holder")
	}

	object, err := p.allocate(linkDesktopAddUserOrderedButton)
	if err != nil {
		t.Fatal(err)
	}
	other := object.Runtime
	if err := h.bindControl(other); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("synthetic OccasionalFields constructor failure")
	uncommitted := &linkDesktopAddUserOccasionalFields{SkinID: legacy.TextFromString("uncommitted")}
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) { return uncommitted, boom }
	if err := h.ensure(other); err != boom || h.Controls[other].Occasional != nil {
		t.Fatal("failed newobj committed its returned field object")
	}
	mutated := &linkDesktopAddUserOccasionalFields{NamedControlsID: 23}
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		h.Controls[other].Occasional = mutated
		return uncommitted, boom
	}
	if err := h.ensure(other); err != boom || h.Controls[other].Occasional != mutated {
		t.Fatal("constructor failure rolled back its own earlier mutation")
	}
	h.Controls[other].Occasional = nil
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		h.Controls[other].Occasional = mutated
		return uncommitted, nil
	}
	if err := h.ensure(other); err != nil || h.Controls[other].Occasional != uncommitted {
		t.Fatal("successful newobj did not perform the final field store")
	}
	h.Controls[other].Occasional = nil
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) { return nil, nil }
	if err := h.ensure(other); err == nil || h.Controls[other].Occasional != nil {
		t.Fatal("a null synthetic newobj result must remain explicitly pending")
	}
}

func TestLinkDesktopSharedFieldsFirstEventsCaptureAndRareCurrentReceiver(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	if _, err := h.events(r); err == nil || h.Controls[r].Occasional == nil || h.Controls[r].Occasional.Events != nil || h.Controls[r].Occasional.RareFields != nil {
		t.Fatal("missing EventHandlerList provider was replaced with synthetic defaults")
	}
	old := &linkDesktopAddUserOccasionalFields{}
	createdEvent := &struct{ Marker byte }{1}
	returnedEvent := &struct{ Marker byte }{2}
	current := &linkDesktopAddUserOccasionalFields{Events: returnedEvent}
	h.Controls[r].Occasional = old
	eventCalls := 0
	h.Steps.NewEvents = func() (any, error) {
		eventCalls++
		h.Controls[r].Occasional = current
		return createdEvent, nil
	}
	gotEvent, err := h.events(r)
	if err != nil || gotEvent != returnedEvent || old.Events != createdEvent || current.Events != returnedEvent || eventCalls != 1 {
		t.Fatal("Events did not store to captured old receiver and return current field")
	}
	if old.RareFields != nil || current.RareFields != nil || r.Rare != nil {
		t.Fatal("Events allocated rare fields")
	}
	if got, err := h.events(r); err != nil || got != returnedEvent || eventCalls != 1 {
		t.Fatal("ready Events reran constructor or returned a stale field")
	}
	boom := errors.New("synthetic EventHandlerList constructor failure")
	h.Controls[r].Occasional = old
	old.Events = nil
	h.Steps.NewEvents = func() (any, error) {
		h.Controls[r].Occasional = current
		return createdEvent, boom
	}
	if _, err := h.events(r); err != boom || old.Events != nil || h.Controls[r].Occasional != current {
		t.Fatal("Events constructor failure committed output or rolled back mutation")
	}
	h.Controls[r].Occasional = old
	h.Steps.NewEvents = func() (any, error) {
		h.Controls[r].Occasional = nil
		return createdEvent, nil
	}
	if _, err := h.events(r); err == nil || old.Events != createdEvent || h.Controls[r].Occasional != nil {
		t.Fatal("Events final null receiver failure lost the earlier captured store")
	}

	old = &linkDesktopAddUserOccasionalFields{}
	current = &linkDesktopAddUserOccasionalFields{}
	h.Controls[r].Occasional = old
	createdRare := &linkDesktopAddUserRareFields{Required: linkDesktopControlRequiredState{Required: true}}
	rareCalls := 0
	h.Steps.NewRare = func() (*linkDesktopAddUserRareFields, error) {
		rareCalls++
		h.Controls[r].Occasional = current
		return createdRare, nil
	}
	gotRare, err := h.rareEnsured(r)
	if err != nil || gotRare != createdRare || old.RareFields != nil || current.RareFields != createdRare || rareCalls != 1 {
		t.Fatal("RareFieldsEnsured did not load its store receiver after newobj")
	}
	if got, err := h.rareEnsured(r); err != nil || got != createdRare || rareCalls != 1 {
		t.Fatal("ready RareFieldsEnsured reconstructed its local return")
	}
	h.Controls[r].Occasional = old
	current.RareFields = nil
	h.Steps.NewRare = func() (*linkDesktopAddUserRareFields, error) {
		h.Controls[r].Occasional = current
		return createdRare, boom
	}
	if _, err := h.rareEnsured(r); err != boom || old.RareFields != nil || current.RareFields != nil || h.Controls[r].Occasional != current {
		t.Fatal("rare constructor failure committed returned object or rolled back mutation")
	}
	h.Controls[r].Occasional = old
	h.Steps.NewRare = func() (*linkDesktopAddUserRareFields, error) {
		h.Controls[r].Occasional = nil
		return createdRare, nil
	}
	if _, err := h.rareEnsured(r); err == nil || old.RareFields != nil || h.Controls[r].Occasional != nil {
		t.Fatal("rare store did not fail on the post-constructor current null receiver")
	}
}

func TestLinkDesktopSharedFieldsFirstReadonlyAccessDoesNotAllocate(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	h.Steps.NewOccasional = func() (*linkDesktopAddUserOccasionalFields, error) {
		t.Fatal("readonly field getter invoked Ensure/newobj")
		return nil, nil
	}
	h.Steps.NewRare = func() (*linkDesktopAddUserRareFields, error) {
		t.Fatal("readonly field getter allocated rare")
		return nil, nil
	}
	h.Steps.NewEvents = func() (any, error) {
		t.Fatal("readonly field getter allocated events")
		return nil, nil
	}
	if got, err := h.rare(r); err != nil || got != nil {
		t.Fatal("null occasional rare getter changed null result")
	}
	if got, err := h.hasEvents(r); err != nil || got || h.Controls[r].Occasional != nil {
		t.Fatal("null occasional HasEvents allocated or returned true")
	}
	fields := &linkDesktopAddUserOccasionalFields{}
	h.Controls[r].Occasional = fields
	if got, err := h.rare(r); err != nil || got != nil {
		t.Fatal("empty holder rare getter created a field")
	}
	if got, err := h.hasEvents(r); err != nil || got {
		t.Fatal("empty holder HasEvents returned true")
	}
	var typedNull *struct{ Marker byte }
	fields.Events = typedNull
	if got, err := h.hasEvents(r); err != nil || got {
		t.Fatal("typed null event reference was treated as present")
	}
	rare := &linkDesktopAddUserRareFields{OwnerControl: r}
	events := &struct{ Marker byte }{3}
	fields.RareFields, fields.Events = rare, events
	if got, err := h.rare(r); err != nil || got != rare {
		t.Fatal("rare getter returned a copied or split runtime field")
	}
	if got, err := h.hasEvents(r); err != nil || !got || fields.Events != events {
		t.Fatal("HasEvents did not test the same live event reference")
	}
	if h.Controls[r].Occasional != fields || fields.Controls != nil || r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		t.Fatal("readonly access mutated holder identity or split lifecycle fields")
	}
	if _, err := h.rare(nil); err == nil {
		t.Fatal("null rare receiver was silently accepted")
	}
	if _, err := h.hasEvents(nil); err == nil {
		t.Fatal("null HasEvents receiver was silently accepted")
	}
}

func TestLinkDesktopSharedFieldsFirstCollectionRenderViewsAndLateFailure(t *testing.T) {
	_, h, r := linkDesktopSharedFieldsFirstFixture(t)
	old := &linkDesktopAddUserOccasionalFields{}
	h.Controls[r].Occasional = old
	created, err := newLinkDesktopControlCollectionDefault(r)
	if err != nil {
		t.Fatal(err)
	}
	returned, err := newLinkDesktopControlCollectionDefault(r)
	if err != nil {
		t.Fatal(err)
	}
	current := &linkDesktopAddUserOccasionalFields{}
	current.Controls = returned
	createCalls := 0
	steps := h.collectionSteps(func(actual *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
		createCalls++
		if actual != r {
			t.Fatal("collection constructor received a foreign Control")
		}
		h.Controls[r].Occasional = current
		return created, nil
	})
	view, err := steps.ReadOccasionalFields(r)
	if err != nil || view != &old.linkDesktopAddUserConcreteCollectionFields {
		t.Fatal("collection view is not embedded in the canonical occasional holder")
	}
	got, err := linkDesktopAddUserConcreteGetControls(r, steps)
	if err != nil || got != returned || old.Controls != created || current.Controls != returned || createCalls != 1 {
		t.Fatal("collection shared store/late-current return differs")
	}
	if r.Life.Loading.Node.Children != nil || r.Life.Loading.Occasional || current.RareFields != nil {
		t.Fatal("shared getter attached a collection early or synchronized split fields")
	}
	boom := errors.New("synthetic late collection/create failure")
	h.Controls[r].Occasional = old
	old.Controls = nil
	steps = h.collectionSteps(func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) { return created, boom })
	if _, err := linkDesktopAddUserConcreteGetControls(r, steps); err != boom || old.Controls != nil {
		t.Fatal("failed collection construction committed its output")
	}

	h.Controls[r].Occasional = current
	rare, err := h.rareEnsured(r)
	if err != nil || rare == nil {
		t.Fatal("captured rare constructor failed", err)
	}
	if !reflect.DeepEqual(*rare, linkDesktopAddUserRareFields{}) {
		t.Fatal("rare constructor introduced extra field defaults")
	}
	rare.Required.Required = true
	rare.OwnerControl = r
	site := &struct{ Marker byte }{4}
	rare.Site = site
	method := &linkDesktopAddUserOrderedDelegate{}
	renderSteps := h.renderSteps(func(actual *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
		if actual != r || rare.RenderMethod != method {
			t.Fatal("render delegate store did not precede current collection access")
		}
		return nil, boom
	})
	renderView, err := renderSteps.RareFieldsEnsured(r)
	if err != nil || renderView != &rare.linkDesktopAddUserConcreteRenderRareFields || current.RareFields != rare {
		t.Fatal("render view is not embedded in the same rare holder")
	}
	if err := linkDesktopAddUserConcreteSetRenderMethod(r, method, renderSteps); err != boom || rare.RenderMethod != method {
		t.Fatal("late collection getter failure rolled back render method")
	}
	if !rare.Required.Required || rare.OwnerControl != r || rare.Site != site || returned.ReadOnlyOwner.ReadOnly != nil {
		t.Fatal("render write changed unrelated rare fields or advanced read-only store")
	}
	renderSteps = h.renderSteps(func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) { return returned, nil })
	if err := linkDesktopAddUserConcreteSetRenderMethod(r, method, renderSteps); err != nil {
		t.Fatal(err)
	}
	if returned.ReadOnlyOwner.ReadOnly[returned.Collection].String() != "Collection_readonly_Codeblocks" || current.RareFields.RenderMethod != method {
		t.Fatal("render setter did not target same rare/collection or changed raw key")
	}
	laterMethod := &linkDesktopAddUserOrderedDelegate{Method: "synthetic-later-method"}
	readOnlyCalls := 0
	renderSteps.SetReadOnly = func(actual *linkDesktopControlCollectionState, key legacy.Text) (legacy.Text, error) {
		readOnlyCalls++
		if actual != returned || key.String() != "Collection_readonly_Codeblocks" || rare.RenderMethod != laterMethod {
			t.Fatal("late read-only callback precedes delegate commit or uses foreign receiver")
		}
		return nil, boom
	}
	if err := linkDesktopAddUserConcreteSetRenderMethod(r, laterMethod, renderSteps); err != boom || readOnlyCalls != 1 || rare.RenderMethod != laterMethod {
		t.Fatal("late read-only failure rolled back delegate or repeated the callback")
	}
}

func TestLinkDesktopSharedFieldsFirstOwnerAndSplitStateGuards(t *testing.T) {
	p, h, r := linkDesktopSharedFieldsFirstFixture(t)
	_, _, foreign := linkDesktopSharedFieldsFirstFixture(t)
	if err := h.bindControl(foreign); err == nil || h.Controls[foreign] != nil {
		t.Fatal("cross-owner Control was registered")
	}
	if _, err := h.control(foreign); err == nil {
		t.Fatal("cross-owner getter was accepted")
	}
	registered := h.Controls[r]
	if _, err := newLinkDesktopAddUserSharedFieldHost(p, linkDesktopAddUserSharedFieldSteps{}); err == nil || h.Controls[r] != registered {
		t.Fatal("a second field host claimed the same live provider")
	}
	if err := h.bindControl(r); err == nil || h.Controls[r] != registered {
		t.Fatal("duplicate registration replaced its field receiver")
	}
	for index := 0; index < 3; index++ {
		object, err := p.allocate(linkDesktopAddUserOrderedTextBox)
		if err != nil {
			t.Fatal(err)
		}
		split := object.Runtime
		switch index {
		case 0:
			split.Rare = &linkDesktopControlRuntimeRare{}
		case 1:
			split.Life.Loading.Occasional = true
		case 2:
			split.Life.Loading.Node.Children = &linkDesktopControlTreeCollection{}
		}
		if err := h.bindControl(split); err == nil || h.Controls[split] != nil {
			t.Fatalf("legacy split-state variant %d was imported into a new holder", index)
		}
	}
	if err := h.bindControl(nil); err == nil {
		t.Fatal("null Control registration was accepted")
	}
	if _, err := newLinkDesktopAddUserSharedFieldHost(nil, linkDesktopAddUserSharedFieldSteps{}); err == nil {
		t.Fatal("null provider was accepted")
	}
	if _, err := newLinkDesktopAddUserSharedFieldHost(&linkDesktopAddUserOrderedProvider{}, linkDesktopAddUserSharedFieldSteps{}); err == nil {
		t.Fatal("provider without runtime owner was accepted")
	}
	registered.Runtime = foreign
	if _, err := h.control(r); err == nil {
		t.Fatal("same-key field record with foreign Runtime was accepted")
	}
	registered.Runtime = r
	loading := r.Life.Loading
	delete(p.Owner.Lifecycle.TreeOwner.Nodes, loading.Node)
	if _, err := h.control(r); err == nil {
		t.Fatal("removed tree registration was accepted")
	}
	p.Owner.Lifecycle.TreeOwner.Nodes[loading.Node] = loading
	delete(p.Owner.Nodes, r.Life.Loading)
	if _, err := h.control(r); err == nil {
		t.Fatal("removed runtime registration was accepted")
	}
}
