package httpapp

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestLinkDesktopSystemPostFieldsTailIncrementSharedState(t *testing.T) {
	native := linkDesktopDispatchTestNative(t)
	for mode, keys := range [][]string{
		{"__VIEWSTATE", "__viewstate"},
		{"__viewstate", "__VIEWSTATE"},
		{"__viewstate"},
	} {
		x := linkDesktopDispatchTestPageNew(t, native)
		p := x.Page
		p.IsSystemPostField = nil
		if err := bindLinkDesktopDispatchSystemFields(p); err != nil {
			t.Fatal(err)
		}
		request := linkDesktopDispatchTestCollection(&x.Trace)
		for _, key := range keys {
			if err := request.Collection.Add(legacy.TextFromString(key), legacy.TextFromString("tail-marker-20261114")); err != nil {
				t.Fatal(err)
			}
		}
		posted := legacy.TextFromString("<p>tail-ftb-shared-state-20261114</p>")
		_ = request.Collection.Add(legacy.TextFromString("__VIEWSTATE1"), legacy.TextFromString("tail-split-field"))
		_ = request.Collection.Add(legacy.TextFromString("FreeTextBox1"), posted)
		p.Request = request.Collection
		if len(request.Entries) != 3 || *request.Entries[0].Key != keys[0] || len(request.Entries[0].Values) != len(keys) {
			t.Fatal("Declared case-insensitive request fixture did not retain first casing", mode, request.Entries)
		}
		u := linkDesktopCollectionTestNode(t, p.Owner.Events.Persisters.ControlState.Services.Unload, "FreeTextBox1")
		if err := x.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		binding, err := bindLinkDesktopFreeTextBoxDispatch(p.Owner, u.Runtime)
		if err != nil || binding.Control != u.Runtime.Life.Loading.Node.Control {
			t.Fatal("FTB interface has a separate mutable Control", err)
		}
		if err := binding.setText(legacy.TextFromString("tail-before-post")); err != nil {
			t.Fatal(err)
		}
		binding.Control.track()
		if err := p.processPostData(request.Collection, true); err != nil {
			t.Fatal(err)
		}
		want := []string{"__VIEWSTATE1"}
		if mode != 0 {
			want = []string{"__viewstate", "__VIEWSTATE1"}
		}
		if x.Leftover == nil || len(x.Leftover.Entries) != len(want) {
			t.Fatal("First-casing static exclusions differ", mode, x.Leftover)
		}
		for i, entry := range x.Leftover.Entries {
			if entry.Key == nil || *entry.Key != want[i] || entry.Values != nil {
				t.Fatal("Unknown key/null leftover differs", mode, entry)
			}
		}
		if p.Changed == nil || len(p.Changed.Values.Items) != 1 || p.Changed.Values.Items[0] != u.Runtime {
			t.Fatal("Actual FTB changed-consumer identity differs", mode)
		}
		if err := p.processPostData(p.Leftover, false); err != nil {
			t.Fatal(err)
		}
		text, err := binding.rawText()
		reads := 0
		for _, event := range x.Trace {
			if event == "get:FreeTextBox1" {
				reads++
			}
		}
		if err != nil || !slices.Equal(text, posted) || reads != 1 {
			t.Fatal("Actual ID/full-request POST changed shared Text", mode, text, err, x.Trace)
		}
		shared, err := p.Event.requestValues()
		if err != nil || shared != request.Collection.Values {
			t.Fatal("Event validation request separated from FTB POST", err)
		}
		saved, err := binding.Control.save()
		list, ok := saved.(*linkDesktopStateList)
		if err != nil || !ok || list == nil || len(list.Items) != 2 {
			t.Fatal("Real dirty Control.SaveViewState not reached", mode, saved, err)
		}
		index, ok := list.Items[0].(*linkDesktopStateIndexedString)
		value, valueOK := list.Items[1].(legacy.Text)
		if !ok || index == nil || index.Text.String() != "Text" || !valueOK || !slices.Equal(value, posted) {
			t.Fatal("Dirty state has wrong field or posted UTF16 value", mode, list)
		}
		if err := p.raiseChangedEvents(); err != nil {
			t.Fatal("Original final FTB ret-only changed interface not bound", err)
		}
		after, err := binding.Control.save()
		if err != nil || !reflect.DeepEqual(saved, after) || p.RegisteredEvent != nil || p.AutoPostBack != nil {
			t.Fatal("Ret-only changed interface invented state/save/submit effects", mode, after, err)
		}
	}
}

func TestLinkDesktopSystemPostFieldsTailIncrementOwner(t *testing.T) {
	x := linkDesktopDispatchTestPageNew(t, linkDesktopDispatchTestNative(t))
	r := linkDesktopCollectionTestNode(t, x.Page.Owner.Events.Persisters.ControlState.Services.Unload, "tail-owner-ftb").Runtime
	binding, err := bindLinkDesktopFreeTextBoxDispatch(x.Page.Owner, r)
	if err != nil || binding == nil {
		t.Fatal(err)
	}
	handler := x.Page.Owner.Controls[r]
	if _, err := bindLinkDesktopFreeTextBoxDispatch(x.Page.Owner, r); !errors.Is(err, errLinkDesktopStateObjectPending) || x.Page.Owner.Controls[r] != handler {
		t.Fatal("Existing control interface overwritten", err)
	}
	foreign := linkDesktopRuntimeTestNode(t, linkDesktopRuntimeTestOwner(), "tail-foreign-ftb")
	for _, control := range []*linkDesktopControlRuntime{nil, foreign, {Owner: x.Page.Owner.Runtime, Life: r.Life}} {
		if _, err := bindLinkDesktopFreeTextBoxDispatch(x.Page.Owner, control); !errors.Is(err, errLinkDesktopStateObjectPending) {
			t.Fatal("Missing or foreign actual Control accepted", err)
		}
	}
}
