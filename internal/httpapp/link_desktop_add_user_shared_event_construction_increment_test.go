package httpapp

import (
	"errors"
	"testing"
)

// These use only this batch's new synthetic fixture, not an old test/oracle.
func TestLinkDesktopSharedDispatchNewConstructorRouteAndBaseFailure(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t, true)
	style := f.Host.Style
	if f.Fields.Controls[style.PageRuntime] == nil || f.Text == nil || f.Button == nil || f.Dropdown == nil {
		t.Fatal("new constructor route did not keep the same Page/typed fields")
	}
	if len(f.Text.Owner.Events) != 0 || len(f.Button.Owner.Events) != 0 || len(f.Dropdown.Owner.Events) != 0 || f.NewTables != 0 {
		t.Fatal("constructor route allocated or copied legacy event tables")
	}
	if err := bindLinkDesktopAddUserSharedEventConstruction(f.Host, nil); err == nil {
		t.Fatal("an already claimed constructor route was replaced")
	}
	// Inject failure INTO the previously retained base constructor call. Its
	// canonical registration must survive; no completed adapter may be installed.
	base := f.Provider.Steps.ObjectConstructor
	boom := errors.New("synthetic base constructor failure after registration")
	f.Provider.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
		if err := base(object); err != nil {
			return err
		}
		return boom
	}
	value, err := f.Provider.construct(linkDesktopAddUserOrderedTextBox.class(), nil)
	if err != boom || value.Runtime == nil {
		t.Fatal("base constructor error or partial allocated receiver changed")
	}
	object := f.Provider.Objects[value.Runtime]
	if f.Fields.Controls[value.Runtime] == nil || object.ConstructorDone || object.AdapterInstalled || style.Text[value.Runtime] != nil || f.NewTables != 0 {
		t.Fatal("failed base call lost registration or ran completion/event work")
	}
}

func TestLinkDesktopSharedDispatchNewListSavePredicateRebind(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Dropdown
	value := linkDesktopAddUserOrderedConstructed{Class: linkDesktopAddUserOrderedDropdown.class(), Runtime: b.Runtime}
	steps, err := f.Host.dropdownStateSteps(value, b, b.Web)
	if err != nil {
		t.Fatal(err)
	}
	table := f.table(t, b.Runtime)
	// The actual save predicate only tests null, it does not cast/invoke.
	table.Values[linkDesktopListSelectedEventKey] = "synthetic non-delegate"
	if save, err := steps.SaveSelectedIndices(b.Runtime); err != nil || !save || f.Items != 1 || f.Casts != 0 || f.Invokes != 0 {
		t.Fatal("save predicate retained the old event-reader closure or cast a value")
	}
	table.Values[linkDesktopListSelectedEventKey] = nil
	table.Values[linkDesktopListTextEventKey] = "synthetic text event marker"
	if save, err := steps.SaveSelectedIndices(b.Runtime); err != nil || !save || f.Items != 3 {
		t.Fatal("save predicate did not check Selected then Text on the canonical table")
	}
	if len(b.Owner.Events) != 0 || b.Runtime.Rare != nil || b.Runtime.Life.Loading.Occasional {
		t.Fatal("list save predicate touched split fields")
	}
	f.Host.Steps.EventItem = nil
	if _, err := steps.SaveSelectedIndices(b.Runtime); err == nil {
		t.Fatal("save predicate hid a missing actual item provider")
	}
}
