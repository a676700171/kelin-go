package httpapp

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestLinkDesktopSystemPostFieldsIncrementNative(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for _, row := range n.Systems {
		var key legacy.Text
		if row.Key != nil {
			key = legacy.TextFromString(*row.Key)
		}
		member, err := linkDesktopSystemPostField(key)
		linkDesktopDispatchTestError(t, err, row.Error)
		if member != row.Member {
			t.Fatal("Actual CLR2 system membership differs", row.Key, member, row.Member)
		}
	}
}

func TestLinkDesktopSystemPostFieldsIncrementBinding(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	x := linkDesktopDispatchTestPageNew(t, n)
	// Only release the constructor's declared fixture service before installing
	// the real static predicate; never overwrite an already bound Page service.
	x.Page.IsSystemPostField = nil
	if err := bindLinkDesktopDispatchSystemFields(x.Page); err != nil {
		t.Fatal(err)
	}
	if err := bindLinkDesktopDispatchSystemFields(x.Page); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Existing static service overwritten")
	}
	if err := bindLinkDesktopDispatchSystemFields(&linkDesktopPageDispatch{Owner: x.Page.Owner, Event: x.Page.Event}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Foreign Page instance accepted")
	}
	for _, key := range []legacy.Text{
		legacy.TextFromString("__VIEWSTATE1"), legacy.TextFromString("__viewstate"),
		append(legacy.TextFromString("__VIEWSTATE"), 0), {0xd800, '_'},
		legacy.TextFromString("__VIEWSTAT\u00c9"),
	} {
		member, err := x.Page.IsSystemPostField(key)
		if err != nil || member {
			t.Fatal("UTF16 ordinal comparison changed into prefix/case/lossy matching", key, err)
		}
	}
}

func TestLinkDesktopSystemPostFieldsIncrementSharedFTBPost(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	x := linkDesktopDispatchTestPageNew(t, n)
	p := x.Page
	p.IsSystemPostField = nil
	if err := bindLinkDesktopDispatchSystemFields(p); err != nil {
		t.Fatal(err)
	}
	request := linkDesktopDispatchTestCollection(&x.Trace)
	for _, entry := range [][2]string{
		{"__VIEWSTATE", "new-unused-system-state"},
		{"__viewstate", "new-lowercase-field"},
		{"__VIEWSTATE1", "new-split-field"},
		{"FreeTextBox1", "<p>shared-ftb-post-20261114</p>"},
	} {
		if err := request.Collection.Add(legacy.TextFromString(entry[0]), legacy.TextFromString(entry[1])); err != nil {
			t.Fatal(err)
		}
	}
	p.Request = request.Collection
	handlers := &linkDesktopDispatchHandlers{}
	r := x.control(t, "FreeTextBox1", handlers)
	binding := newLinkDesktopFreeTextBoxStateBinding(r.Life.Loading.Node.Control)
	binding.ID = r.Life.Loading.id
	if err := binding.setText(legacy.TextFromString("previous-ftb-state")); err != nil {
		t.Fatal(err)
	}
	binding.Control.track()
	// The actual FTB binding,not a parallel Text field,loads into this Control's
	// StateBag. Changed-event and rendering handlers remain a separate boundary.
	handlers.Data = &linkDesktopDispatchDataHandler{Load: binding.loadPostData}
	if err := p.processPostData(request.Collection, true); err != nil {
		t.Fatal(err)
	}
	text, err := binding.rawText()
	if err != nil || text.String() != "<p>shared-ftb-post-20261114</p>" {
		t.Fatal("Real POST did not reach the shared FTB StateBag", text, err)
	}
	if p.Changed == nil || len(p.Changed.Values.Items) != 1 || p.Changed.Values.Items[0] != r {
		t.Fatal("Actual FTB consumer identity not committed")
	}
	if x.Leftover == nil || len(x.Leftover.Entries) != 2 || x.Leftover.Entries[0].Key == nil || *x.Leftover.Entries[0].Key != "__viewstate" || x.Leftover.Entries[1].Key == nil || *x.Leftover.Entries[1].Key != "__VIEWSTATE1" || x.Leftover.Entries[0].Values != nil || x.Leftover.Entries[1].Values != nil {
		t.Fatal("Original static exclusions/NULL leftover values changed")
	}
	if slices.Contains(x.Trace, "find:__VIEWSTATE") || !slices.Contains(x.Trace, "find:FreeTextBox1") {
		t.Fatal("System field or real control routed incorrectly", x.Trace)
	}
	shared, err := p.Event.requestValues()
	if err != nil || shared != request.Collection.Values {
		t.Fatal("FTB/event/dispatch request identity separated", err)
	}
	saved, err := binding.Control.save()
	if err != nil || saved == nil || reflect.ValueOf(saved).IsZero() {
		t.Fatal("POST dirty state did not enter actual Control.SaveViewState", saved, err)
	}
}
