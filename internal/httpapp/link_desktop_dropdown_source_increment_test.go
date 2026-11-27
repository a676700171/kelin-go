package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func linkDesktopDDSourceNew(t *testing.T) *linkDesktopDropDownStateBinding {
	t.Helper()
	node := &linkDesktopControlTree{Control: &linkDesktopControlState{}}
	load := &linkDesktopControlTreeLoading{Node: node, RawID: legacy.TextFromString("ddl-source-20261114")}
	life := &linkDesktopControlLifecycle{Loading: load, GetPage: func() (any, error) { return nil, nil }}
	ro := &linkDesktopControlRuntimeOwner{Nodes: make(map[*linkDesktopControlTreeLoading]*linkDesktopControlRuntime)}
	r := &linkDesktopControlRuntime{Owner: ro, Life: life}
	ro.Nodes[load] = r
	d := &linkDesktopPageDispatchOwner{Runtime: ro, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers)}
	o := &linkDesktopDropDownStateOwner{Dispatch: d, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding), Events: make(map[*linkDesktopControlRuntime]*linkDesktopButtonEventList)}
	b, err := o.bindOriginalDropDownList(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.bindTypeSource(newLinkDesktopTypeDataSourceOwner()); err != nil {
		t.Fatal(err)
	}
	// Explicit standalone/no-Page fixture. No prior native reader or Test runs.
	return b
}

func linkDesktopDDSourceSet(t *testing.T, b *linkDesktopDropDownStateBinding, key string, value any) {
	t.Helper()
	bag, err := b.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString(key), value); err != nil {
		t.Fatal(err)
	}
}

func linkDesktopDDSourceRow(id any, name legacy.Text) *auth.WAPCounterRow {
	return &auth.WAPCounterRow{Cells: map[string]any{"classid": id, "classname": &auth.WAPCountString{Value: name}, "link": &auth.WAPCountString{Value: legacy.TextFromString("a")}}}
}

type linkDesktopDDSourceItem struct {
	Text, Value       []uint16
	Selected, Enabled bool
}

type linkDesktopDDSourceFlow struct {
	Mode                    int
	Trace, Error            []string
	Items                   []linkDesktopDDSourceItem
	Index, Version          int32
	CachedIndex             int32    `json:"cached_index"`
	CachedValue             []uint16 `json:"cached_value"`
	Requires, Ignore, Bound bool
}

func linkDesktopDDSourceEvaluate(t *testing.T, mode int) linkDesktopDDSourceFlow {
	t.Helper()
	b := linkDesktopDDSourceNew(t)
	first := linkDesktopDDSourceRow(&auth.WAPCountInt64{Value: 11}, legacy.TextFromString("first"))
	second := linkDesktopDDSourceRow(&auth.WAPCountInt64{Value: 22}, legacy.TextFromString("second"))
	if mode == 2 {
		first.Cells["classname"] = &auth.WAPCountDBNull{}
	}
	if mode == 7 {
		first.Cells["classid"] = &auth.WAPCountDBNull{}
	}
	if mode == 10 {
		first.Cells["classname"] = &auth.WAPCountString{Value: legacy.Text{0xd800, 'd', 'd', 'l', 0xdc00}}
	}
	rows := []*auth.WAPCounterRow{first, second}
	if mode == 1 {
		rows = nil
	}
	field := "classname"
	if mode == 11 {
		field = "missing"
	}
	if err := b.setDataField("DataTextField", legacy.TextFromString(field)); err != nil {
		t.Fatal(err)
	}
	if err := b.setDataField("DataValueField", legacy.TextFromString("classid")); err != nil {
		t.Fatal(err)
	}
	if mode == 4 || mode == 9 {
		index := int32(0)
		if mode == 4 {
			index = 1
		}
		if err := b.setSelectedIndex(index); err != nil {
			t.Fatal(err)
		}
	}
	if mode == 5 || mode == 9 {
		if err := b.setSelectedValue(legacy.TextFromString("22")); err != nil {
			t.Fatal(err)
		}
	}
	if mode == 8 {
		if err := b.setSelectedValue(legacy.TextFromString("absent")); err != nil {
			t.Fatal(err)
		}
	}
	if mode == 6 {
		linkDesktopDDSourceSet(t, b, "AppendDataBoundItems", true)
		items, err := b.itemsBase()
		if err != nil {
			t.Fatal(err)
		}
		item, err := linkDesktopNewListItem(legacy.TextFromString("seed"), legacy.TextFromString("99"))
		if err != nil {
			t.Fatal(err)
		}
		p := linkDesktopListCollectionLifeSteps()
		p.Collection = items
		if err := render.AddLinkDesktopListItemCollectionItem(p, item); err != nil {
			t.Fatal(err)
		}
	}
	if mode == 3 {
		linkDesktopDDSourceSet(t, b, "DataMember", legacy.TextFromString("ignored-member"))
	}
	if err := b.setDataSource(auth.NewLinkDesktopTypeDataset(rows).Tables.Values[0]); err != nil {
		t.Fatal(err)
	}
	f := linkDesktopDDSourceFlow{Mode: mode, Trace: []string{}, Error: []string{}, Items: []linkDesktopDDSourceItem{}}
	// These event/exception providers are declared fixtures, not general Events
	// or localized production exception implementations.
	b.Data.BaseOnDataBindingSlot = func(any) error { f.Trace = append(f.Trace, "binding"); return nil }
	b.Data.OnDataBoundSlot = func(any) error { f.Trace = append(f.Trace, "bound"); return nil }
	b.Data.BindingSelectionFailure = func(reason string) (error, error) {
		kind := "ArgumentOutOfRangeException"
		if reason == "SelectedIndex_SelectedValue" {
			kind = "ArgumentException"
		}
		return linkDesktopStateFailure(kind, reason), nil
	}
	b.Data.TypeSource.MissingProperty = func(legacy.Text, legacy.Text) (error, error) {
		return linkDesktopStateFailure("Web.HttpException", "declared missing-property fixture"), nil
	}
	if err := b.dataBind(); err != nil {
		for current := err; current != nil; current = errors.Unwrap(current) {
			e, ok := current.(*linkDesktopPageFrameworkFailure)
			if !ok {
				t.Fatal("unqualified source failure", mode, current)
			}
			f.Error = append(f.Error, e.Type)
		}
	}
	items, err := b.itemsBase()
	if err != nil {
		t.Fatal(err)
	}
	collection := items.(*linkDesktopListItemCollectionObject)
	for i := int32(0); i < collection.List.Size; i++ {
		item, err := linkDesktopListCollectionItem(items, i)
		if err != nil {
			t.Fatal(err)
		}
		p := linkDesktopListItemReadSteps()
		p.Item = item
		text, err := render.ReadLinkDesktopListItemText(p)
		if err != nil {
			t.Fatal(err)
		}
		value, err := render.ReadLinkDesktopListItemValue(p)
		if err != nil {
			t.Fatal(err)
		}
		raw := item.(*linkDesktopListItemObject)
		f.Items = append(f.Items, linkDesktopDDSourceItem{Text: []uint16(text), Value: []uint16(value), Selected: raw.Selected, Enabled: raw.Enabled})
	}
	f.Index, err = b.SelectedIndexSlot()
	if err != nil {
		t.Fatal(err)
	}
	f.Version = collection.List.Version
	f.CachedIndex, f.CachedValue = b.CachedSelectedIndex, []uint16(b.CachedSelectedValue)
	f.Requires, f.Ignore = b.Data.RequiresBinding, b.Data.IgnoreSourceViewChanged
	bag, _ := b.Runtime.Life.Loading.Node.Control.viewState()
	value, err := bag.get(legacy.TextFromString("_!DataBound"))
	if err != nil {
		t.Fatal(err)
	}
	f.Bound = value != nil && value == true
	return f
}

func TestLinkDesktopDropDownSourceIncrementNativeBindings(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("KELIN_TEST_DDL_SOURCE_NATIVE_DIR"), "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Complete bool
		Runtime  string
		Flows    []linkDesktopDDSourceFlow
		Requests int  `json:"page_requests"`
		Keys     bool `json:"deployment_keys_read"`
		Previous bool `json:"previous_main_executed"`
	}
	if err := json.Unmarshal(raw, &native); err != nil || !native.Complete || len(native.Flows) != 12 || native.Requests != 0 || native.Keys || native.Previous {
		t.Fatal("new native source matrix incomplete", err)
	}
	for mode := 0; mode < 12; mode++ {
		got := linkDesktopDDSourceEvaluate(t, mode)
		if !reflect.DeepEqual(got, native.Flows[mode]) {
			t.Fatalf("mode %d source differs\ngot=%#v\nnative=%#v", mode, got, native.Flows[mode])
		}
	}
}

func TestLinkDesktopDropDownSourceIncrementArrayFields(t *testing.T) {
	l := newLinkDesktopListArrayDefault()
	for i := 0; i < 5; i++ {
		if index, err := linkDesktopListArrayAdd(l, i); err != nil || index != int32(i) {
			t.Fatal(index, err)
		}
	}
	if len(l.Buffer) != 8 || l.Size != 5 || l.Version != 5 {
		t.Fatal(l)
	}
	if err := linkDesktopListArrayInsert(l, 1, "insert"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.Buffer[:6], []any{0, "insert", 1, 2, 3, 4}) || l.Version != 6 {
		t.Fatal(l)
	}
	if err := linkDesktopListArrayClear(l); err != nil || l.Size != 0 || l.Version != 7 || len(l.Buffer) != 8 {
		t.Fatal(l, err)
	}
	if err := l.setCapacity(0); err != nil || len(l.Buffer) != 4 || l.Version != 7 {
		t.Fatal(l, err)
	}
	sentinel := errors.New("allocation fixture")
	l.Allocate = func(int32) ([]any, error) { return nil, sentinel }
	if err := l.setCapacity(9); err != sentinel || len(l.Buffer) != 4 || l.Version != 7 {
		t.Fatal("partial capacity", l, err)
	}
}

func TestLinkDesktopDropDownSourceIncrementArrayEnumerator(t *testing.T) {
	l := newLinkDesktopListArrayDefault()
	_, _ = linkDesktopListArrayAdd(l, "captured")
	raw, err := linkDesktopListArrayEnumerator(l)
	if err != nil {
		t.Fatal(err)
	}
	e := raw.(*linkDesktopDispatchEnumerator)
	if _, err := e.Current(); err == nil {
		t.Fatal("Current before MoveNext")
	}
	if next, err := e.MoveNext(); !next || err != nil {
		t.Fatal(next, err)
	}
	_ = linkDesktopListArrayClear(l)
	if value, err := e.Current(); value != "captured" || err != nil {
		t.Fatal(value, err)
	}
	if _, err := e.MoveNext(); err == nil {
		t.Fatal("version invalidation missing")
	}
	snapshot := linkDesktopListSZEnumerator([]any{"one"})
	if next, err := snapshot.MoveNext(); !next || err != nil {
		t.Fatal(next, err)
	}
	if next, err := snapshot.MoveNext(); next || err != nil {
		t.Fatal(next, err)
	}
	if _, err := snapshot.Current(); err == nil {
		t.Fatal("SZ Current after end")
	}
}

func TestLinkDesktopDropDownSourceIncrementTypedViews(t *testing.T) {
	o := newLinkDesktopTypeDataSourceOwner()
	r := linkDesktopDDSourceRow(&auth.WAPCountInt64{Value: 11}, legacy.Text{0xd800, 'x'})
	table := auth.NewLinkDesktopTypeDataset([]*auth.WAPCounterRow{r}).Tables.Values[0]
	v, err := o.resolve(table, legacy.TextFromString("ignored"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := o.resolve(table, nil)
	if err != nil || second != v {
		t.Fatal("DefaultView identity", err)
	}
	e, err := o.enumerator(v)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = e.MoveNext()
	row, _ := e.Current()
	r.Cells["classname"] = &auth.WAPCountString{Value: legacy.Text{0xdc00, 'y'}}
	text, err := o.propertyText(row, legacy.TextFromString("CLASSNAME"), nil)
	if err != nil || !slices.Equal(text, legacy.Text{0xdc00, 'y'}) {
		t.Fatal(text, err)
	}
	other := newLinkDesktopTypeDataSourceOwner()
	if err := other.validate(v); err == nil {
		t.Fatal("foreign view accepted")
	}
	if _, err := o.propertyText(row, legacy.TextFromString("missing"), nil); err == nil {
		t.Fatal("missing property fabricated")
	}
}

func TestLinkDesktopDropDownSourceIncrementListState(t *testing.T) {
	b := linkDesktopDDSourceNew(t)
	b.Web.ControlStyleCreatedSlot = func(w *linkDesktopWebControlStateBinding) (bool, error) { return w.ControlStyle != nil, nil }
	items, _ := b.itemsBase()
	for _, name := range []string{"first", "second"} {
		item, _ := linkDesktopNewListItem(legacy.TextFromString(name), legacy.TextFromString(name))
		if err := linkDesktopListCollectionInsert(items, 0, item); err != nil {
			t.Fatal(err)
		}
	}
	collection := items.(*linkDesktopListItemCollectionObject)
	collection.SaveAll = true
	if err := b.setSelectedIndex(1); err != nil {
		t.Fatal(err)
	}
	b.Owner.eventList(b.Runtime).Handlers[linkDesktopListSelectedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { return nil }}
	saved, err := b.saveListState()
	if err != nil {
		t.Fatal(err)
	}
	other := linkDesktopDDSourceNew(t)
	other.Web.ControlStyleCreatedSlot = b.Web.ControlStyleCreatedSlot
	if err := other.loadListState(saved); err != nil {
		t.Fatal(err)
	}
	loaded, _ := other.itemsBase()
	current := loaded.(*linkDesktopListItemCollectionObject)
	if current.List.Size != 2 || !other.StateLoaded {
		t.Fatal(current, other.StateLoaded)
	}
	if index, err := other.SelectedIndexSlot(); index != 1 || err != nil {
		t.Fatal(index, err)
	}
	if _, err := linkDesktopListStateArrayListAdd(&linkDesktopStateList{}, int32(4)); err != nil {
		t.Fatal("decoded empty ArrayList", err)
	}
}

func TestLinkDesktopDropDownSourceIncrementWebPartial(t *testing.T) {
	b := linkDesktopDDSourceNew(t)
	b.Runtime.Life.Loading.Node.Control.track()
	linkDesktopDDSourceSet(t, b, "Enabled", false)
	linkDesktopDDSourceSet(t, b, "AccessKey", nil)
	if err := b.Web.load(nil); err != nil {
		t.Fatal(err)
	}
	if b.Web.WebControlFlags&6 != 6 || b.Runtime.Life.Loading.Node.Control.Flags&524288 == 0 {
		t.Fatal("null load tail", b.Web.WebControlFlags)
	}
	if enabled, err := b.Web.isEnabled(); enabled || err != nil {
		t.Fatal(enabled, err)
	}
	b.Web.ControlStyleCreatedSlot = func(*linkDesktopWebControlStateBinding) (bool, error) { return false, errors.New("style fixture") }
	if err := b.Web.track(); err == nil || b.Runtime.Life.Loading.Node.Control.Flags&2 == 0 {
		t.Fatal("tracking was rolled back", err)
	}
}

func TestLinkDesktopDropDownSourceIncrementPending(t *testing.T) {
	b := linkDesktopDDSourceNew(t)
	if err := b.dataBind(); err == nil {
		t.Fatal("unbound event host fabricated")
	}
	if err := b.Web.track(); err == nil {
		t.Fatal("unbound Style getter fabricated")
	}
	v := &linkDesktopReadOnlyTypeView{}
	if err := v.selectData(nil, nil); err == nil {
		t.Fatal("null callback accepted")
	}
	if _, err := v.execute(&linkDesktopTypeSelectArguments{Requested: 1}); err == nil {
		t.Fatal("unsupported capability fabricated")
	}
}

func TestLinkDesktopDropDownSourceIncrementOwnerFinally(t *testing.T) {
	b := linkDesktopDDSourceNew(t)
	b.Data.RequiresBinding, b.Data.RequiresBindToNull = true, true
	b.DataBindSlot = func() error { return errors.New("bind fixture") }
	if err := b.ensureDataBound(); err == nil || b.Data.ThrowOnDataPropertyChange || !b.Data.RequiresBindToNull {
		t.Fatal("EnsureDataBound finally/partial commit", err)
	}
	other := linkDesktopDDSourceNew(t)
	b.Web = other.Web
	if _, err := b.saveListState(); err == nil {
		t.Fatal("foreign WebControl accepted")
	}
	failure := errors.New("enumerator fixture")
	final := errors.New("Dispose fixture")
	e := &linkDesktopDispatchEnumerator{MoveNext: func() (bool, error) { return false, failure }, Current: func() (any, error) { return nil, nil }, Dispose: func() error { return final }}
	if err := b.enumerateTypeRows(e, legacy.Text{}, legacy.Text{}, legacy.Text{}, false, false); err != final {
		t.Fatal("finally replacement", err)
	}
}
