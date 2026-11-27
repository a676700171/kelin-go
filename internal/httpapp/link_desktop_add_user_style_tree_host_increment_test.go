package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkDesktopAddUserTreeNewFixture struct {
	X *linkDesktopAddUserHostTest
	H *linkDesktopAddUserStyleTreeHost
}

func linkDesktopAddUserTreeNewControls(x *linkDesktopAddUserHostTest) []*linkDesktopControlRuntime {
	return []*linkDesktopControlRuntime{x.Bridge.Title, x.Bridge.URL, x.Save.Runtime, x.Back.Runtime, x.Host.Dropdown.Runtime}
}

func linkDesktopAddUserTreeNewFixtureFrom(t *testing.T, x *linkDesktopAddUserHostTest) *linkDesktopAddUserTreeNewFixture {
	t.Helper()
	// The readonly bootstrap installs a synthetic base-Control Track closure.
	// Vacate ONLY that fixture callback so this original-type factory can own
	// the real derived Track slot. Production occupied-slot guards stay intact.
	for _, control := range linkDesktopAddUserTreeNewControls(x) {
		if control.Life.Track == nil || control.Life.Loading.LoadSelf != nil || control.Life.Loading.Node.SaveSelf != nil {
			t.Fatal("source bootstrap lifecycle shape changed")
		}
		control.Life.Track = nil
	}
	h, err := newLinkDesktopAddUserStyleTreeHost(x.Bridge, x.Save, x.Back)
	if err != nil {
		t.Fatal(err)
	}
	return &linkDesktopAddUserTreeNewFixture{X: x, H: h}
}

func linkDesktopAddUserTreeNewFixtureMake(t *testing.T) *linkDesktopAddUserTreeNewFixture {
	t.Helper()
	return linkDesktopAddUserTreeNewFixtureFrom(t, linkDesktopAddUserHostTestNew(t))
}

func linkDesktopAddUserTreeNewTrack(t *testing.T, f *linkDesktopAddUserTreeNewFixture) {
	t.Helper()
	for _, control := range linkDesktopAddUserTreeNewControls(f.X) {
		if err := control.Life.Track(); err != nil {
			t.Fatal(err)
		}
	}
}

func linkDesktopAddUserTreeNewBag(t *testing.T, control *linkDesktopControlRuntime) *linkDesktopStateBag {
	t.Helper()
	bag, err := control.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	return bag
}

func linkDesktopAddUserTreeNewSet(t *testing.T, control *linkDesktopControlRuntime, key string, value any) {
	t.Helper()
	if _, err := linkDesktopAddUserTreeNewBag(t, control).add(legacy.TextFromString(key), value); err != nil {
		t.Fatal(err)
	}
}

func linkDesktopAddUserTreeNewDirty(t *testing.T, bag *linkDesktopStateBag, key string) bool {
	t.Helper()
	i, err := bag.find(legacy.TextFromString(key))
	if err != nil || i < 0 {
		t.Fatal("state item absent", key, err)
	}
	return bag.Entries[i].Item.Dirty
}

func linkDesktopAddUserTreeNewSavedHas(t *testing.T, saved any, key string) bool {
	t.Helper()
	if saved == nil {
		return false
	}
	pair, ok := saved.(*linkDesktopStatePair)
	if !ok || pair == nil {
		t.Fatal("TextBox/Button did not retain WebControl Pair", saved)
	}
	if pair.First == nil {
		return false
	}
	list, ok := pair.First.(*linkDesktopStateList)
	if !ok || list == nil || len(list.Items)%2 != 0 {
		t.Fatal("WebControl shared state is not the original ArrayList", pair.First)
	}
	for i := 0; i < len(list.Items); i += 2 {
		name, ok := list.Items[i].(*linkDesktopStateIndexedString)
		if !ok || name == nil {
			t.Fatal("state key is not IndexedString")
		}
		if name.Text.String() == key {
			return true
		}
	}
	return false
}

func linkDesktopAddUserTreeNewWidth(t *testing.T, f *linkDesktopAddUserTreeNewFixture, control *linkDesktopControlRuntime, pixels int32) {
	t.Helper()
	unit, err := linkDesktopStylePixelUnit(pixels)
	if err != nil {
		t.Fatal(err)
	}
	if err := linkDesktopWebControlStyleHostSetWidth(f.H.Web[control], unit); err != nil {
		t.Fatal(err)
	}
}

func linkDesktopAddUserTreeNewItems(t *testing.T, b *linkDesktopDropDownStateBinding) *linkDesktopListItemCollectionObject {
	t.Helper()
	value, err := b.Owner.items(b.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	items, err := linkDesktopListCollectionReceiver(value)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func linkDesktopAddUserTreeNewAdd(t *testing.T, collection *linkDesktopListItemCollectionObject, text, value string) *linkDesktopListItemObject {
	t.Helper()
	raw, err := linkDesktopNewListItem(legacy.TextFromString(text), legacy.TextFromString(value))
	if err != nil {
		t.Fatal(err)
	}
	p := linkDesktopListCollectionLifeSteps()
	p.Collection = collection
	if err := render.AddLinkDesktopListItemCollectionItem(p, raw); err != nil {
		t.Fatal(err)
	}
	return raw.(*linkDesktopListItemObject)
}

func TestLinkDesktopAddUserTreeNewConstructorOwners(t *testing.T) {
	raw := linkDesktopAddUserHostTestNew(t)
	if _, err := newLinkDesktopAddUserStyleTreeHost(raw.Bridge, raw.Save, raw.Back); err == nil || raw.Host.Dropdown.Web.ControlStyleSlot != nil {
		t.Fatal("occupied fixture Track was overwritten or partially bound", err)
	}
	f := linkDesktopAddUserTreeNewFixtureFrom(t, raw)
	if len(f.H.Web) != 5 || len(f.H.Types) != 5 || f.H.Web[raw.Host.Dropdown.Runtime] != raw.Host.Dropdown.Web {
		t.Fatal("new host replaced existing dropdown Web or split ownership")
	}
	for _, declaration := range []struct {
		control *linkDesktopControlRuntime
		pixels  int32
	}{{raw.Bridge.Title, 185}, {raw.Bridge.URL, 294}, {raw.Save.Runtime, 70}} {
		web := f.H.Web[declaration.control]
		style := web.ControlStyle.(*linkDesktopStyleStateHost)
		bag := linkDesktopAddUserTreeNewBag(t, declaration.control)
		got, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(web), "Width")
		if err != nil || got != (render.LinkDesktopStyleUnitValue{Type: 1, Value: float64(declaration.pixels)}) || style.Bag != bag || style.Marked || linkDesktopAddUserTreeNewDirty(t, bag, "Width") {
			t.Fatal("original pretracking Width/state owner differs", got, err)
		}
	}
	for _, control := range linkDesktopAddUserTreeNewControls(raw) {
		if control.Life.Track == nil || control.Life.Loading.LoadSelf == nil || control.Life.Loading.Node.SaveSelf == nil || f.H.Web[control].Runtime != control {
			t.Fatal("derived lifecycle/tree slot was not attached to same control")
		}
	}
	if f.H.Types[raw.Bridge.Title] != linkDesktopPageTextBoxType || f.H.Types[raw.Bridge.URL] != linkDesktopPageTextBoxType || f.H.Types[raw.Save.Runtime] != linkDesktopPageButtonType || f.H.Types[raw.Back.Runtime] != linkDesktopPageButtonType {
		t.Fatal("concrete runtime types were inferred from IDs or split")
	}
	got, err := raw.Host.Dropdown.StateRuntimeTypeSlot()
	framework, ferr := raw.Host.Dropdown.StateFrameworkTypeSlot("DropDownList")
	same, serr := raw.Host.Dropdown.StateTypeReferenceEqualSlot(got, framework)
	if err != nil || ferr != nil || serr != nil || !same || got != linkDesktopPageDropDownListType || raw.Host.Dropdown.SaveIndicesClientJavaScriptSlot != nil {
		t.Fatal("canonical list type identity or pending JS boundary changed", err, ferr, serr)
	}
	if _, err := newLinkDesktopAddUserStyleTreeHost(raw.Bridge, raw.Save, raw.Back); err == nil {
		t.Fatal("duplicate original-type host admitted")
	}
	other := linkDesktopAddUserHostTestNew(t)
	if _, err := newLinkDesktopAddUserStyleTreeHost(raw.Bridge, raw.Save, other.Back); err == nil {
		t.Fatal("cross-Page button owner admitted")
	}
}

func TestLinkDesktopAddUserTreeNewListTracking(t *testing.T) {
	f := linkDesktopAddUserTreeNewFixtureMake(t)
	b := f.H.Dropdown
	items := linkDesktopAddUserTreeNewItems(t, b)
	first := linkDesktopAddUserTreeNewAdd(t, items, "first", "12")
	second := linkDesktopAddUserTreeNewAdd(t, items, "second", "24")
	calls := 0
	original := b.ItemsSlot
	b.ItemsSlot = func() (any, error) {
		calls++
		if b.Runtime.Life.Loading.Node.Control.Flags&2 == 0 {
			t.Fatal("Items ran before inherited WebControl tracking")
		}
		return original()
	}
	if err := b.Runtime.Life.Track(); err != nil || calls != 1 || !items.Marked || !first.Marked || !second.Marked || items.SaveAll {
		t.Fatal("original list tracking order/items fields differ", calls, err)
	}
	lazy := linkDesktopAddUserTreeNewFixtureMake(t).H.Dropdown
	if lazy.ItemsField != nil {
		t.Fatal("constructor eagerly allocated list items")
	}
	lazy.ItemsSlot = func() (any, error) {
		value, err := lazy.itemsBase()
		if err != nil {
			return nil, err
		}
		collection := value.(*linkDesktopListItemCollectionObject)
		if !collection.Marked {
			t.Fatal("lazy Items getter did not already track the new collection")
		}
		// Observation fixture: clearing this marker exposes the mandatory second
		// collection Track after the already-tracking virtual getter returns.
		collection.Marked = false
		return collection, nil
	}
	if err := lazy.Runtime.Life.Track(); err != nil || !lazy.ItemsField.(*linkDesktopListItemCollectionObject).Marked {
		t.Fatal("ListControl flattened away the mandatory final collection Track", err)
	}
}

func TestLinkDesktopAddUserTreeNewListFailureFrontiers(t *testing.T) {
	f := linkDesktopAddUserTreeNewFixtureMake(t)
	b := f.H.Dropdown
	if _, err := b.Web.controlStyle(); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("new list Items getter failure")
	b.ItemsSlot = func() (any, error) { return nil, stop }
	if err := b.Runtime.Life.Track(); !errors.Is(err, stop) || b.Runtime.Life.Loading.Node.Control.Flags&2 == 0 || !b.Web.ControlStyle.(*linkDesktopStyleStateHost).Marked {
		t.Fatal("Items failure rolled back inherited Control/Style tracking", err)
	}
	baseFailure := linkDesktopAddUserTreeNewFixtureMake(t).H.Dropdown
	if _, err := baseFailure.Web.controlStyle(); err != nil {
		t.Fatal(err)
	}
	baseFailure.Web.StyleTrackSlot = func(any) error { return stop }
	baseFailure.ItemsSlot = func() (any, error) { t.Fatal("Items ran after base tracking failed"); return nil, nil }
	if err := baseFailure.Runtime.Life.Track(); !errors.Is(err, stop) || baseFailure.Runtime.Life.Loading.Node.Control.Flags&2 == 0 {
		t.Fatal("WebControl failure frontier was flattened or rolled back", err)
	}
	for _, bad := range []any{nil, int32(9)} {
		drop := linkDesktopAddUserTreeNewFixtureMake(t).H.Dropdown
		first := &linkDesktopListItemObject{Enabled: true}
		last := &linkDesktopListItemObject{Enabled: true}
		collection := &linkDesktopListItemCollectionObject{List: &linkDesktopListArrayObject{Buffer: []any{first, bad, last}, Size: 3}}
		drop.ItemsSlot = func() (any, error) { return collection, nil }
		err := drop.Runtime.Life.Track()
		kind := "InvalidCastException"
		if bad == nil {
			kind = "NullReferenceException"
		}
		linkDesktopCollectionTestFailure(t, err, kind)
		if !collection.Marked || !first.Marked || last.Marked || drop.Runtime.Life.Loading.Node.Control.Flags&2 == 0 {
			t.Fatal("item failure lost marked collection/earlier item frontier", kind)
		}
	}
	nullCollection := linkDesktopAddUserTreeNewFixtureMake(t).H.Dropdown
	nullCollection.ItemsSlot = func() (any, error) { return nil, nil }
	linkDesktopCollectionTestFailure(t, nullCollection.Runtime.Life.Track(), "NullReferenceException")
	if nullCollection.Runtime.Life.Loading.Node.Control.Flags&2 == 0 {
		t.Fatal("null collection failure rolled back base tracking")
	}
}

func TestLinkDesktopAddUserTreeNewTextSavePredicate(t *testing.T) {
	for _, mode := range []string{"plain", "password", "event", "disabled", "hidden", "readonly", "derived"} {
		f := linkDesktopAddUserTreeNewFixtureMake(t)
		control := f.X.Bridge.Title
		if err := control.Life.Track(); err != nil {
			t.Fatal(err)
		}
		binding := f.X.Bridge.TextBoxes.Controls[control]
		if err := binding.setText(legacy.TextFromString("new tree text")); err != nil {
			t.Fatal(err)
		}
		linkDesktopAddUserTreeNewWidth(t, f, control, 201)
		switch mode {
		case "password":
			linkDesktopAddUserTreeNewSet(t, control, "Mode", &linkDesktopStateEnum{Type: linkDesktopPageTextBoxModeType, Value: 2})
		case "event":
			binding.Owner.eventList(control).Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { return nil }}
		case "disabled":
			control.Life.Loading.Node.Control.Flags |= 524288
		case "hidden":
			control.Life.Loading.Node.Control.Flags |= 16
		case "readonly":
			linkDesktopAddUserTreeNewSet(t, control, "ReadOnly", true)
		case "derived":
			// Explicit runtime-type predicate vector, not an original-page subclass.
			f.H.Types[control] = &linkDesktopPageConcreteType{marker: 99}
		}
		want := mode != "plain" && mode != "password"
		got, err := render.ReadLinkDesktopTextBoxSaveTextViewState(f.H.textBoxSavePredicateSteps(control))
		if err != nil || got != want {
			t.Fatal("same-owner original private TextBox predicate differs", mode, got, err)
		}
		if mode == "password" && binding.Owner.Events[control] != nil {
			t.Fatal("password predicate allocated Events before returning")
		}
		saved, err := control.Life.Loading.Node.SaveSelf()
		bag := linkDesktopAddUserTreeNewBag(t, control)
		if err != nil || linkDesktopAddUserTreeNewDirty(t, bag, "Text") != want || linkDesktopAddUserTreeNewSavedHas(t, saved, "Text") != want || !linkDesktopAddUserTreeNewSavedHas(t, saved, "Width") || !linkDesktopAddUserTreeNewSavedHas(t, saved, "_!SB") {
			t.Fatal("derived Save changed wrong dirty items or lost base Style save", mode, saved, err)
		}
		text, err := binding.text()
		if err != nil || text.String() != "new tree text" {
			t.Fatal("dirty suppression removed the actual Text value", mode, err)
		}
	}
}

func TestLinkDesktopAddUserTreeNewTextSaveFailureFrontiers(t *testing.T) {
	for _, mode := range []string{"bad-mode", "viewstate", "visible", "runtime-type", "base-save"} {
		f := linkDesktopAddUserTreeNewFixtureMake(t)
		control := f.X.Bridge.Title
		if err := control.Life.Track(); err != nil {
			t.Fatal(err)
		}
		binding := f.X.Bridge.TextBoxes.Controls[control]
		if err := binding.setText(legacy.TextFromString("dirty-before-failure")); err != nil {
			t.Fatal(err)
		}
		linkDesktopAddUserTreeNewWidth(t, f, control, 202)
		bag := control.Life.Loading.Node.Control.Bag
		stop := errors.New("new derived TextBox save failure")
		switch mode {
		case "bad-mode":
			linkDesktopAddUserTreeNewSet(t, control, "Mode", int32(2))
		case "viewstate":
			control.Life.Loading.Node.Control.ViewStateGetter = func() (*linkDesktopStateBag, error) { return nil, stop }
		case "visible":
			control.VisibleGetter = func() (bool, error) { return false, stop }
		case "runtime-type":
			delete(f.H.Types, control)
		case "base-save":
			f.H.Web[control].StyleSaveSlot = func(any) (any, error) { return nil, stop }
		}
		_, err := control.Life.Loading.Node.SaveSelf()
		if err == nil {
			t.Fatal("missing exact Type/failed getter/save was silently accepted", mode)
		}
		if mode == "bad-mode" {
			linkDesktopCollectionTestFailure(t, err, "InvalidCastException")
		} else if mode != "runtime-type" && !errors.Is(err, stop) {
			t.Fatal("original failure was not propagated", mode, err)
		}
		wantDirty := mode != "base-save"
		if linkDesktopAddUserTreeNewDirty(t, bag, "Text") != wantDirty {
			t.Fatal("failed Save rolled back or prematurely cleared Text dirty", mode)
		}
		marker, findErr := bag.find(legacy.TextFromString("_!SB"))
		if findErr != nil || marker >= 0 {
			t.Fatal("Style base save ran past failure frontier", mode, findErr)
		}
		if (mode == "bad-mode" || mode == "viewstate") && binding.Owner.Events[control] != nil {
			t.Fatal("Events allocated before Mode/ViewState failure", mode)
		}
		if (mode == "visible" || mode == "runtime-type" || mode == "base-save") && binding.Owner.Events[control] == nil {
			t.Fatal("failed later predicate lost original Events allocation", mode)
		}
	}
}

func TestLinkDesktopAddUserTreeNewStateRoundtrip(t *testing.T) {
	f := linkDesktopAddUserTreeNewFixtureMake(t)
	linkDesktopAddUserTreeNewTrack(t, f)
	for i, control := range []*linkDesktopControlRuntime{f.X.Bridge.Title, f.X.Bridge.URL} {
		binding := f.X.Bridge.TextBoxes.Controls[control]
		binding.Owner.eventList(control).Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { return nil }}
		if err := binding.setText(legacy.TextFromString([]string{"roundtrip title", "roundtrip url"}[i])); err != nil {
			t.Fatal(err)
		}
		linkDesktopAddUserTreeNewWidth(t, f, control, []int32{207, 309}[i])
	}
	linkDesktopAddUserTreeNewWidth(t, f, f.X.Save.Runtime, 83)
	b := f.H.Dropdown
	items := linkDesktopAddUserTreeNewItems(t, b)
	if err := linkDesktopListCollectionClear(items); err != nil {
		t.Fatal(err)
	}
	linkDesktopAddUserTreeNewAdd(t, items, "first category", "12")
	linkDesktopAddUserTreeNewAdd(t, items, "second category", "24")
	if err := b.SelectedIndexSetSlot(1); err != nil {
		t.Fatal(err)
	}
	b.Owner.eventList(b.Runtime).Handlers[linkDesktopListSelectedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { return nil }}
	controls := linkDesktopAddUserTreeNewControls(f.X)
	saved := make([]any, len(controls))
	for i, control := range controls {
		value, err := control.Life.Loading.Node.SaveSelf()
		if err != nil {
			t.Fatal(err)
		}
		saved[i] = value
	}
	triplet, ok := saved[4].(*linkDesktopStateTriplet)
	if !ok || triplet.Second == nil || triplet.Third == nil {
		t.Fatal("ListControl save was flattened or lost collection/indices", saved[4])
	}
	n := linkDesktopAddUserTreeNewFixtureMake(t)
	linkDesktopAddUserTreeNewTrack(t, n)
	newControls := linkDesktopAddUserTreeNewControls(n.X)
	for i, control := range newControls {
		if err := control.Life.Loading.LoadSelf(saved[i]); err != nil {
			t.Fatal(err)
		}
	}
	for i, control := range []*linkDesktopControlRuntime{n.X.Bridge.Title, n.X.Bridge.URL} {
		binding := n.X.Bridge.TextBoxes.Controls[control]
		text, err := binding.text()
		unit, uerr := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(n.H.Web[control]), "Width")
		if err != nil || uerr != nil || text.String() != []string{"roundtrip title", "roundtrip url"}[i] || unit != (render.LinkDesktopStyleUnitValue{Type: 1, Value: float64([]int32{207, 309}[i])}) || control.Life.Loading.Node.Control.Bag == controls[i].Life.Loading.Node.Control.Bag {
			t.Fatal("real tree callbacks did not restore independent text/Style owners", i, text, unit, err, uerr)
		}
	}
	value, err := n.H.Dropdown.selectedValue()
	newItems := linkDesktopAddUserTreeNewItems(t, n.H.Dropdown)
	if err != nil || value.String() != "24" || !n.H.Dropdown.StateLoaded || newItems == items || newItems.List.Size != 2 {
		t.Fatal("actual derived list load/readback differs", value, err)
	}
	unit, err := render.ReadLinkDesktopWebControlStyleUnit(linkDesktopWebControlStyleHostReadonlySteps(n.H.Web[n.X.Save.Runtime]), "Width")
	if err != nil || unit != (render.LinkDesktopStyleUnitValue{Type: 1, Value: 83}) {
		t.Fatal("Button inherited tree state did not restore shared Style", unit, err)
	}
	// Normal original list state reaches the exact concrete-type comparison.
	plain := linkDesktopAddUserTreeNewFixtureMake(t)
	linkDesktopAddUserTreeNewTrack(t, plain)
	if save, err := render.ReadLinkDesktopListControlSaveSelectedIndices(plain.H.Dropdown.listControlStateSteps()); err != nil || save {
		t.Fatal("original DropDownList type incorrectly saves indices", save, err)
	}
	linkDesktopAddUserTreeNewSet(t, plain.H.Dropdown.Runtime, "AutoPostBack", true)
	if _, err := plain.H.Dropdown.Runtime.Life.Loading.Node.SaveSelf(); err == nil || plain.H.Dropdown.SaveIndicesClientJavaScriptSlot != nil {
		t.Fatal("missing real Page JS provider became constant false", err)
	}
}

func TestLinkDesktopAddUserTreeNewDispatchStateBinding(t *testing.T) {
	f := linkDesktopAddUserTreeNewFixtureMake(t)
	p := f.X.Host.Page
	request := linkDesktopDispatchTestCollection(nil)
	for i, control := range []*linkDesktopControlRuntime{f.X.Bridge.Title, f.X.Bridge.URL} {
		if err := control.Life.Track(); err != nil {
			t.Fatal(err)
		}
		if err := request.Collection.Add(control.Life.Loading.RawID, legacy.TextFromString([]string{"posted title", "posted url"}[i])); err != nil {
			t.Fatal(err)
		}
	}
	p.Request = request.Collection
	p.IsSystemPostField = nil
	if err := bindLinkDesktopDispatchSystemFields(p); err != nil {
		t.Fatal(err)
	}
	script, err := p.Event.clientScript()
	if err != nil {
		t.Fatal(err)
	}
	script.FieldLoaded, script.ValidatedEventTable = true, make(map[int32]struct{})
	for _, control := range []*linkDesktopControlRuntime{f.X.Bridge.Title, f.X.Bridge.URL} {
		key, err := linkDesktopEventHashKey(control.Life.Loading.RawID, legacy.Text{})
		if err != nil {
			t.Fatal(err)
		}
		script.ValidatedEventTable[key] = struct{}{}
	}
	if err := p.processPostData(request.Collection, true); err != nil {
		t.Fatal(err)
	}
	if err := p.processPostData(p.Leftover, false); err != nil {
		t.Fatal(err)
	}
	if err := p.raiseChangedEvents(); err != nil {
		t.Fatal(err)
	}
	linkDesktopAddUserTreeNewWidth(t, f, f.X.Bridge.Title, 213)
	for i, control := range []*linkDesktopControlRuntime{f.X.Bridge.Title, f.X.Bridge.URL} {
		binding := f.X.Bridge.TextBoxes.Controls[control]
		text, err := binding.text()
		want, werr := request.Collection.Values.Get(control.Life.Loading.RawID)
		bag := control.Life.Loading.Node.Control.Bag
		if err != nil || werr != nil || !slices.Equal(text, want) || p.Changed.Values.Items[i] != control || !linkDesktopAddUserTreeNewDirty(t, bag, "Text") || binding.Owner.Events[control] == nil {
			t.Fatal("dispatch changed shared tree/input owner", i, err, werr)
		}
		saved, err := control.Life.Loading.Node.SaveSelf()
		if err != nil || linkDesktopAddUserTreeNewSavedHas(t, saved, "Text") || linkDesktopAddUserTreeNewDirty(t, bag, "Text") {
			t.Fatal("derived tree save failed to suppress ordinary posted Text", i, err)
		}
		if i == 0 && (!linkDesktopAddUserTreeNewSavedHas(t, saved, "Width") || !linkDesktopAddUserTreeNewSavedHas(t, saved, "_!SB")) {
			t.Fatal("postdata/save suppression lost dirty shared Style")
		}
		if textAfter, err := binding.text(); err != nil || !slices.Equal(textAfter, want) {
			t.Fatal("suppression changed the posted Text value", i, err)
		}
	}
	if p.AutoPostBack != nil || p.RegisteredEvent != nil || len(p.Changed.Values.Items) != 2 {
		t.Fatal("text-only request invented a business submit")
	}
}
