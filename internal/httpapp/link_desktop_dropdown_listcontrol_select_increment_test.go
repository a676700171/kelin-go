package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func linkDesktopDDSelectNew(t *testing.T) *linkDesktopDropDownStateBinding {
	t.Helper()
	// Only the sealed helper's setup is reused, never its old Test or flow.
	b := linkDesktopDDSourceNew(t)
	if err := b.bindOriginalListControlSelect(); err != nil {
		t.Fatal(err)
	}
	return b
}

func linkDesktopDDSelectEvaluate(t *testing.T, mode int) linkDesktopDDSourceFlow {
	t.Helper()
	b := linkDesktopDDSelectNew(t)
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
	// Same expressly declared event/localized hosts as the saved new native
	// fixture, not general production Events or SR implementation.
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
				t.Fatal("unqualified select failure", mode, current)
			}
			f.Error = append(f.Error, e.Type)
		}
	}
	items, err := b.itemsBase()
	if err != nil {
		t.Fatal(err)
	}
	c := items.(*linkDesktopListItemCollectionObject)
	for i := int32(0); i < c.List.Size; i++ {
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
	f.Version, f.CachedIndex, f.CachedValue = c.List.Version, b.CachedSelectedIndex, []uint16(b.CachedSelectedValue)
	f.Requires, f.Ignore = b.Data.RequiresBinding, b.Data.IgnoreSourceViewChanged
	bag, _ := b.Runtime.Life.Loading.Node.Control.viewState()
	value, err := bag.get(legacy.TextFromString("_!DataBound"))
	if err != nil {
		t.Fatal(err)
	}
	f.Bound = value != nil && value == true
	return f
}

func TestLinkDesktopDropDownListControlSelectTailNative(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("KELIN_TEST_DDL_SOURCE_NATIVE_DIR"), "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var n struct {
		Complete bool
		Flows    []linkDesktopDDSourceFlow
		Requests int  `json:"page_requests"`
		Keys     bool `json:"deployment_keys_read"`
		Previous bool `json:"previous_main_executed"`
	}
	if err := json.Unmarshal(raw, &n); err != nil || !n.Complete || len(n.Flows) != 12 || n.Requests != 0 || n.Keys || n.Previous {
		t.Fatal("saved new native incomplete", err)
	}
	for mode := 0; mode < 12; mode++ {
		got := linkDesktopDDSelectEvaluate(t, mode)
		if !reflect.DeepEqual(got, n.Flows[mode]) {
			t.Fatalf("mode%d select differs\ngot=%#v\nnative=%#v", mode, got, n.Flows[mode])
		}
	}
}

func TestLinkDesktopDropDownListControlSelectTailPartial(t *testing.T) {
	b := linkDesktopDDSelectNew(t)
	b.Data.RequiresBinding, b.Data.IgnoreSourceViewChanged = true, true
	arguments := newLinkDesktopTypeEmptyArguments()
	b.Data.Arguments = arguments
	failure := errors.New("new virtual binding fixture")
	b.Data.OnDataBindingSlot = func(args any) error {
		if args != linkDesktopInputEventArgsEmpty {
			t.Fatal("EventArgs identity")
		}
		return failure
	}
	if err := b.performOriginalListControlSelect(); err != failure || !b.Data.RequiresBinding || !b.Data.IgnoreSourceViewChanged || b.Data.Arguments != arguments {
		t.Fatal("failed binding prefix rolled back/overcommitted", err)
	}
	bag, _ := b.Runtime.Life.Loading.Node.Control.viewState()
	value, _ := bag.get(legacy.TextFromString("_!DataBound"))
	if value != nil {
		t.Fatal("MarkAsDataBound entered after failed binding")
	}
	b.Data.OnDataBindingSlot = func(any) error { return nil }
	b.Data.OnDataBoundSlot = func(any) error { return failure }
	if err := b.performOriginalListControlSelect(); err != failure || b.Data.RequiresBinding || !b.Data.IgnoreSourceViewChanged || b.Data.Arguments != arguments {
		t.Fatal("OnDataBound partial commits", err)
	}
	value, _ = bag.get(legacy.TextFromString("_!DataBound"))
	if value != true {
		t.Fatal("same StateBag mark missing")
	}
}
