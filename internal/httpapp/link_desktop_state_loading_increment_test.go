package httpapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type linkDesktopLoadingText struct {
	Units legacy.Text `json:"utf16"`
}

func linkDesktopLoadingFixtureObject(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	var tree struct {
		Kind  string            `json:"kind"`
		Type  string            `json:"type"`
		Value json.RawMessage   `json:"value"`
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	switch tree.Kind {
	case "null":
		return nil
	case "string", "indexed_string":
		var text linkDesktopLoadingText
		if err := json.Unmarshal(tree.Value, &text); err != nil {
			t.Fatal(err)
		}
		if tree.Kind == "indexed_string" {
			return &linkDesktopStateIndexedString{Text: text.Units}
		}
		return text.Units
	case "boolean":
		var value bool
		if err := json.Unmarshal(tree.Value, &value); err != nil {
			t.Fatal(err)
		}
		return value
	case "number":
		var value string
		if err := json.Unmarshal(tree.Value, &value); err != nil {
			t.Fatal(err)
		}
		number, err := strconv.ParseInt(value, 10, 32)
		if err != nil || tree.Type != "System.Int32" {
			t.Fatalf("Unexpected fixture number %s: %v", tree.Type, err)
		}
		return int32(number)
	case "list":
		items := make([]any, len(tree.Items))
		for i, item := range tree.Items {
			items[i] = linkDesktopLoadingFixtureObject(t, item)
		}
		if tree.Type == "System.Collections.ArrayList, "+linkDesktopStateCoreAssembly {
			return &linkDesktopStateList{Items: items}
		}
		if tree.Type == "System.Object[], "+linkDesktopStateCoreAssembly {
			array := &linkDesktopStateArray{Element: linkDesktopObjectTestType("System.Object"), Length: int32(len(items)), Values: make(map[int32]any)}
			for i, item := range items {
				if err := array.set(int32(i), item); err != nil {
					t.Fatal(err)
				}
			}
			return array
		}
	}
	t.Fatalf("Unsupported saved fixture shape: %s / %s", tree.Kind, tree.Type)
	return nil
}

func linkDesktopLoadingFailureType(err error) string {
	if err == nil {
		return ""
	}
	var failure *linkDesktopPageFrameworkFailure
	if errors.As(err, &failure) {
		return failure.Type
	}
	return err.Error()
}

type linkDesktopLoadingBagSnapshot struct {
	Count    int  `json:"count"`
	Tracking bool `json:"tracking"`
	Entries  []struct {
		Key   linkDesktopLoadingText `json:"key"`
		Value json.RawMessage        `json:"value"`
		Dirty bool                   `json:"dirty"`
	} `json:"entries"`
	Saved json.RawMessage `json:"saved"`
}

func assertLinkDesktopLoadingBag(t *testing.T, bag *linkDesktopStateBag, want linkDesktopLoadingBagSnapshot, save bool) {
	t.Helper()
	if len(bag.Entries) != want.Count || bag.Tracking != want.Tracking || len(want.Entries) != want.Count {
		t.Fatal("StateBag count/tracking differs")
	}
	for i, entry := range bag.Entries {
		if !reflect.DeepEqual(entry.Key, want.Entries[i].Key.Units) || entry.Item.Dirty != want.Entries[i].Dirty {
			t.Fatal("StateBag key/order/dirty differs")
		}
		assertLinkDesktopObjectSnapshot(t, entry.Item.Value, want.Entries[i].Value)
	}
	if save {
		assertLinkDesktopObjectSnapshot(t, bag.save(), want.Saved)
	}
}

func TestLinkDesktopStateLoadingIncrementNativeStateBagFlows(t *testing.T) {
	names := []string{"untracked-empty", "untracked-set", "tracked-set", "untracked-null-remove", "tracked-null-retain", "track-existing-clean", "track-reassign-same", "tracked-duplicate-key", "load-null", "load-ordered-two", "load-duplicate-key", "load-null-value", "load-odd-tail", "load-wrong-key", "load-wrong-container", "set-empty-key", "set-null-key", "remove-after-track", "setdirty-false", "setdirty-true", "case-sensitive", "case-insensitive", "item-dirty-missing", "load-null-indexed-key"}
	for _, name := range names {
		var fixture struct {
			Name       string `json:"name"`
			IgnoreCase bool   `json:"case_insensitive"`
			Steps      []struct {
				Operation string                        `json:"operation"`
				Key       *linkDesktopLoadingText       `json:"key"`
				Input     json.RawMessage               `json:"input"`
				Before    linkDesktopLoadingBagSnapshot `json:"before"`
				After     linkDesktopLoadingBagSnapshot `json:"after"`
				Exception *struct {
					Type string `json:"type"`
				} `json:"exception"`
			} `json:"steps"`
			Final linkDesktopLoadingBagSnapshot `json:"final"`
		}
		readLinkDesktopStateGraphFixture(t, os.Getenv("KELIN_TEST_LINK_STATE_CONTROL_DIR"), name+".statebag.json", &fixture)
		if fixture.Name != name {
			t.Fatal("Fixture identity differs")
		}
		bag := &linkDesktopStateBag{IgnoreCase: fixture.IgnoreCase}
		for _, step := range fixture.Steps {
			assertLinkDesktopLoadingBag(t, bag, step.Before, false)
			var key legacy.Text
			if step.Key != nil {
				key = step.Key.Units
			}
			value := linkDesktopLoadingFixtureObject(t, step.Input)
			var err error
			switch step.Operation {
			case "track":
				bag.Tracking = true
			case "set", "add":
				_, err = bag.add(key, value)
			case "load":
				err = bag.load(value)
			case "remove":
				err = bag.remove(key)
			case "dirty":
				bag.setDirty(value.(bool))
			case "item-dirty":
				err = bag.setItemDirty(key, value.(bool))
			default:
				t.Fatal("Unexpected operation")
			}
			wantType := ""
			if step.Exception != nil {
				wantType = step.Exception.Type
			}
			if got := linkDesktopLoadingFailureType(err); got != wantType {
				t.Fatalf("%s/%s failure %s want %s", name, step.Operation, got, wantType)
			}
			assertLinkDesktopLoadingBag(t, bag, step.After, false)
		}
		assertLinkDesktopLoadingBag(t, bag, fixture.Final, true)
	}
}

func TestLinkDesktopStateLoadingIncrementDetachedItemAndDirty(t *testing.T) {
	bag := &linkDesktopStateBag{}
	key := legacy.TextFromString("Text")
	item, err := bag.add(key, legacy.TextFromString("before"))
	if err != nil {
		t.Fatal(err)
	}
	detached, err := bag.add(key, nil)
	if err != nil || detached != item || len(bag.Entries) != 0 || item.Value.(legacy.Text).String() != "before" {
		t.Fatal("Removed StateItem identity/value lost")
	}
	bag.Tracking = true
	retained, err := bag.add(key, nil)
	if err != nil || retained == item || retained.Value != nil || !retained.Dirty {
		t.Fatal("Tracked null slot missing")
	}
	if err := bag.remove(key); err != nil || bag.save() != nil {
		t.Fatal("Remove must not save a tombstone")
	}
	if err := bag.setItemDirty(legacy.Text{}, true); err != nil {
		t.Fatal("Empty direct dictionary key is legal")
	}
	if linkDesktopLoadingFailureType(bag.setItemDirty(nil, true)) != "System.ArgumentNullException" {
		t.Fatal("Direct dictionary null must not use Add validation")
	}
}

func TestLinkDesktopStateLoadingIncrementDictionaryBoundaries(t *testing.T) {
	bag := &linkDesktopStateBag{Tracking: true}
	for i := 0; i < 8; i++ {
		if _, err := bag.add(legacy.TextFromString(strconv.Itoa(i)), int32(i)); err != nil {
			t.Fatal(err)
		}
	}
	first := bag.Entries[0].Item
	if updated, err := bag.add(legacy.TextFromString("0"), int32(99)); err != nil || updated != first {
		t.Fatal("Existing item must not trigger HybridDictionary.set_Item cutover")
	}
	if _, err := bag.add(legacy.TextFromString("8"), int32(8)); !errors.Is(err, errLinkDesktopStateObjectPending) || len(bag.Entries) != 8 {
		t.Fatal("Unimplemented hash cutover silently admitted")
	}
	insensitive := &linkDesktopStateBag{IgnoreCase: true}
	if _, err := insensitive.add(legacy.TextFromString("\u00e9"), int32(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := insensitive.add(legacy.TextFromString("\u00c9"), int32(2)); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Non-ASCII ordinal casing silently approximated")
	}
	insensitive.OrdinalIgnoreCase = func(left, right legacy.Text) (bool, error) { return true, nil }
	if _, err := insensitive.add(legacy.TextFromString("\u00c9"), int32(2)); err != nil || len(insensitive.Entries) != 1 {
		t.Fatal("Ordinal table adapter not used")
	}
}

func linkDesktopLoadingList(key string, value any) *linkDesktopStateList {
	return &linkDesktopStateList{Items: []any{&linkDesktopStateIndexedString{Text: legacy.TextFromString(key)}, value}}
}

func TestLinkDesktopStateLoadingIncrementBaseControlVisibility(t *testing.T) {
	c := &linkDesktopControlState{}
	c.track()
	if c.Bag != nil || c.Flags != 2 {
		t.Fatal("Track must not allocate ViewState")
	}
	if err := c.load(linkDesktopLoadingList("Visible", false)); err != nil || c.Flags&48 != 48 || !c.Bag.Tracking {
		t.Fatal("Visible=false flags or lazy tracking missing")
	}
	saved, err := c.save()
	if err != nil || saved.(*linkDesktopStateList).Items[1] != false {
		t.Fatal("Visible dirty save failed")
	}
	if err := c.load(linkDesktopLoadingList("Visible", true)); err != nil || c.Flags&16 != 0 || c.Flags&32 == 0 {
		t.Fatal("Visible=true must clear invisible, retain dirty")
	}
	if err := c.load(linkDesktopLoadingList("Visible", int32(1))); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" || c.Bag.Entries[0].Item.Value != int32(1) || c.Flags&16 != 0 {
		t.Fatal("Wrong Boolean box must preserve loaded bag and old flags")
	}
}

func TestLinkDesktopStateLoadingIncrementBaseControlLazyReads(t *testing.T) {
	c := &linkDesktopControlState{}
	first, second := &linkDesktopStateBag{Tracking: true}, &linkDesktopStateBag{}
	_, _ = second.add(legacy.TextFromString("Visible"), false)
	reads := 0
	c.ViewStateGetter = func() (*linkDesktopStateBag, error) {
		reads++
		if reads == 1 {
			return first, nil
		}
		return second, nil
	}
	if err := c.load(nil); err != nil || reads != 0 {
		t.Fatal("Null load touched ViewState")
	}
	if err := c.load(linkDesktopLoadingList("Text", legacy.TextFromString("raw"))); err != nil || reads != 2 || c.Flags&48 != 48 || len(first.Entries) != 1 {
		t.Fatal("Fresh second getter not respected")
	}
	c.Bag = first
	if _, err := c.save(); err != nil || reads != 3 || first.Entries[0].Key.String() != "Text" || len(second.Entries) != 1 {
		t.Fatal("Save must use virtual getter for Visible but actual field for saved state")
	}
	marker := errors.New("second getter failed")
	reads = 0
	c.ViewStateGetter = func() (*linkDesktopStateBag, error) {
		reads++
		if reads == 1 {
			return first, nil
		}
		return nil, marker
	}
	if err := c.load(linkDesktopLoadingList("Text", legacy.TextFromString("committed"))); err != marker || first.Entries[0].Item.Value.(legacy.Text).String() != "committed" {
		t.Fatal("Load incorrectly rolled back first getter mutation")
	}
}

func linkDesktopLoadingEditor(t *testing.T, page any) *linkDesktopStatePair {
	t.Helper()
	view := page.(*linkDesktopStatePair).First.(*linkDesktopStatePair).Second.(*linkDesktopStatePair)
	form := view.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
	return form.Second.(*linkDesktopStateList).Items[1].(*linkDesktopStatePair)
}

func TestLinkDesktopStateLoadingIncrementFreeTextBoxStateRoundtrip(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		original, payload := linkDesktopObjectPageFixture(t, profile, "01-get", "__VIEWSTATE")
		edited, editedPayload := linkDesktopObjectPageFixture(t, profile, "03-post-edited", "__VIEWSTATE")
		editor := linkDesktopLoadingEditor(t, original)
		c := &linkDesktopControlState{}
		c.track()
		owner := &auth.LinkDesktopFreeTextBoxStyleOwner{}
		p := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{}, c)
		if err := auth.LinkDesktopFreeTextBoxLoadViewState(p, owner, editor.First); err != nil {
			t.Fatal(err)
		}
		configuration := bindLinkDesktopFreeTextBoxConfiguration(auth.LinkDesktopFreeTextBoxConfigurationSteps{}, c)
		mode, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(configuration, "DownlevelMode")
		if err != nil || mode.Int32 != 3 || len(c.Bag.Entries) != 2 {
			t.Fatal("Actual restored enum/state missing")
		}
		rebuilt, err := auth.LinkDesktopFreeTextBoxSaveViewState(p, owner)
		if err != nil {
			t.Fatal(err)
		}
		editor.First = rebuilt
		encoded, err := encodeLinkDesktopStateObject(original)
		if err != nil || !bytes.Equal(encoded, payload) {
			t.Fatalf("%s real load/save payload differs: %v", profile, err)
		}
		editedSlots := linkDesktopLoadingEditor(t, edited).First.(*linkDesktopStateArray)
		newText := editedSlots.at(0).(*linkDesktopStateList).Items[1]
		if err := configuration.StateSet(c.Bag, legacy.TextFromString("Text"), newText); err != nil {
			t.Fatal(err)
		}
		editor.First, err = auth.LinkDesktopFreeTextBoxSaveViewState(p, owner)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err = encodeLinkDesktopStateObject(original)
		if err != nil || !bytes.Equal(encoded, editedPayload) {
			t.Fatalf("%s restored/edited/save payload differs: %v", profile, err)
		}
	}
}

func TestLinkDesktopStateLoadingIncrementFreeTextBoxPartialAndCovariance(t *testing.T) {
	c := &linkDesktopControlState{}
	c.track()
	p := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{}, c)
	array, err := p.NewObjectArray(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetObjectArrayElement(array, 0, linkDesktopLoadingList("Text", legacy.TextFromString("committed"))); err != nil {
		t.Fatal(err)
	}
	err = auth.LinkDesktopFreeTextBoxLoadViewState(p, &auth.LinkDesktopFreeTextBoxStyleOwner{}, array)
	if linkDesktopLoadingFailureType(err) != "System.IndexOutOfRangeException" || c.Bag.Entries[0].Item.Value.(legacy.Text).String() != "committed" {
		t.Fatal("Short array incorrectly prevalidated/rolled back")
	}
	strings := &linkDesktopStateArray{Element: linkDesktopObjectTestType("System.String"), Length: 3, Values: make(map[int32]any)}
	if _, err := p.CastObjectArray(strings); err != nil {
		t.Fatal("String[] covariance rejected")
	}
	if err := auth.LinkDesktopFreeTextBoxLoadViewState(p, &auth.LinkDesktopFreeTextBoxStyleOwner{}, strings); err != nil {
		t.Fatal("Null covariant slots not skipped")
	}
	_ = strings.set(0, legacy.TextFromString("not ArrayList"))
	if err := auth.LinkDesktopFreeTextBoxLoadViewState(p, &auth.LinkDesktopFreeTextBoxStyleOwner{}, strings); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Covariant string element must still fail base cast")
	}
	ints := &linkDesktopStateArray{Element: linkDesktopObjectTestType("System.Int32"), Length: 3}
	if _, err := p.CastObjectArray(ints); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Value array covariance incorrectly accepted")
	}
}

func TestLinkDesktopStateLoadingIncrementConfigurationBoxes(t *testing.T) {
	c := &linkDesktopControlState{}
	c.track()
	p := bindLinkDesktopFreeTextBoxConfiguration(auth.LinkDesktopFreeTextBoxConfigurationSteps{}, c)
	if err := auth.SetLinkDesktopFreeTextBoxConfiguration(p, "DownlevelMode", auth.LinkDesktopFreeTextBoxConfigurationValue{Int32: -37}); err != nil {
		t.Fatal(err)
	}
	mode, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(p, "DownlevelMode")
	if err != nil || mode.Int32 != -37 {
		t.Fatal("Enum setter applied invented range check")
	}
	_ = p.StateSet(c.Bag, legacy.TextFromString("DownlevelMode"), int32(-37))
	if _, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(p, "DownlevelMode"); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Int32 box mistaken for enum box")
	}
	if err := auth.SetLinkDesktopFreeTextBoxConfiguration(p, "ReadOnly", auth.LinkDesktopFreeTextBoxConfigurationValue{Boolean: true}); err != nil {
		t.Fatal(err)
	}
	value, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(p, "ReadOnly")
	if err != nil || !value.Boolean {
		t.Fatal("Boolean unbox/load missing")
	}
	if _, err := p.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color"}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Color box silently approximated")
	}
}

func TestLinkDesktopStateLoadingIncrementRecursiveOrder(t *testing.T) {
	c := &linkDesktopControlState{}
	trace := []string{}
	children := &linkDesktopStateList{}
	p := linkDesktopControlRecursiveLoad{
		Page:        func() (any, error) { trace = append(trace, "page"); return c, nil },
		IsPostBack:  func(any) (bool, error) { trace = append(trace, "post"); return true, nil },
		AdapterLoad: func(any) error { trace = append(trace, "adapter"); return nil },
		Load:        func(any) error { trace = append(trace, "control"); return nil },
		LoadByID:    func() (bool, error) { trace = append(trace, "by-id"); return false, nil },
		LoadChildrenByIndex: func(value *linkDesktopStateList) error {
			if value != children {
				t.Fatal("Child object identity lost")
			}
			trace = append(trace, "children")
			return nil
		},
	}
	err := c.loadRecursive(&linkDesktopStateTriplet{First: int32(1), Second: int32(2), Third: children}, p)
	if err != nil || !reflect.DeepEqual(trace, []string{"page", "page", "post", "adapter", "control", "by-id", "children"}) || c.State != 4 {
		t.Fatal("Recursive order/state differs")
	}
	trace = nil
	c.Flags |= 4
	c.State = 0
	if err := c.loadRecursive(int32(1), p); err != nil || len(trace) != 0 || c.State != 0 {
		t.Fatal("Disabled viewstate gate must precede page/type calls")
	}
	c.Flags = 0
	p.Page = func() (any, error) { return nil, nil }
	if err := c.loadRecursive(int32(1), p); err != nil || c.State != 4 {
		t.Fatal("No Page branch incorrectly cast envelope")
	}
}

func TestLinkDesktopStateLoadingIncrementRecursiveCatchBoundary(t *testing.T) {
	c := &linkDesktopControlState{}
	c.track()
	p := linkDesktopControlRecursiveLoad{Page: func() (any, error) { return c, nil }, IsPostBack: func(any) (bool, error) { return true, nil }}
	if err := c.loadRecursive(&linkDesktopStatePair{Second: int32(1)}, p); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Pre-try child cast incorrectly wrapped")
	}
	err := c.loadRecursive(&linkDesktopStatePair{First: linkDesktopLoadingList("Visible", int32(1))}, p)
	if linkDesktopLoadingFailureType(err) != "System.Web.HttpException" || c.State != 0 || c.Bag.Entries[0].Item.Value != int32(1) {
		t.Fatal("Inside-try cast must wrap without undoing state")
	}
	for _, typ := range []string{"IndexOutOfRangeException", "ArgumentOutOfRangeException", "NullReferenceException"} {
		p.Load = func(any) error { return linkDesktopStateFailure(typ, "injected load failure") }
		err := c.loadRecursive(&linkDesktopStatePair{First: int32(1)}, p)
		want := "System." + typ
		if typ == "IndexOutOfRangeException" {
			want = "System.Web.HttpException"
		}
		if linkDesktopLoadingFailureType(err) != want {
			t.Fatal("Recursive catch boundary widened/narrowed")
		}
	}
}
