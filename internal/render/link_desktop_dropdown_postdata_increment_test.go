package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopDropPostDataDelegateFixture struct{ marker int }

type linkDesktopDropPostDataFixture struct {
	control, collection, items, item, args *int
	values                                 *[]legacy.Text
	key, validated, searched, group        legacy.Text
	pages                                  []*int
	selectedKey, textKey, events           *int
	selectedHandler, textHandler           any
	previous, found, written, count        int32
	arrayReads, pageReads                  int
	selectedCalls, textCalls               int
	bound, nullValues, committed, cleared  bool
	itemSelected, auto, registered, causes bool
	autoControl                            any
	trace                                  []string
	failAt                                 string
	failure, arrayFailure, castFailure     error
}

func (f *linkDesktopDropPostDataFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if stage == f.failAt {
		return f.failure
	}
	return nil
}

func linkDesktopNewDropPostDataFixture(t *testing.T) (*linkDesktopDropPostDataFixture, LinkDesktopDropDownPostDataSteps) {
	t.Helper()
	values := []legacy.Text{legacy.TextFromString("posted"), legacy.TextFromString("ignored")}
	f := &linkDesktopDropPostDataFixture{
		control: new(int), collection: new(int), items: new(int), item: new(int), args: new(int), values: &values,
		key: legacy.TextFromString("form$list"), group: legacy.TextFromString("group"), pages: []*int{new(int), new(int), new(int)},
		selectedKey: new(int), textKey: new(int), events: new(int),
		selectedHandler: &linkDesktopDropPostDataDelegateFixture{marker: 1}, textHandler: &linkDesktopDropPostDataDelegateFixture{marker: 2},
		previous: 0, found: 1, count: 3,
		failure: errors.New("host failure"), arrayFailure: errors.New("array bounds"), castFailure: errors.New("EventHandler cast"),
	}
	owner := func(control any) {
		t.Helper()
		if control != f.control {
			t.Fatal("wrong control owner")
		}
	}
	p := LinkDesktopDropDownPostDataSteps{
		Control: f.control,
		GetValues: func(collection any, key legacy.Text) (any, error) {
			if collection != f.collection || !reflect.DeepEqual(key, f.key) {
				t.Fatal("wrong original collection/key")
			}
			err := f.hit("values")
			if f.nullValues {
				return nil, err
			}
			return f.values, err
		},
		EnsureDataBound: func(control any) error { owner(control); f.bound = true; return f.hit("ensure") },
		StringArrayItem: func(array any, index int32) (legacy.Text, error) {
			if index != 0 {
				t.Fatal("array access not index0")
			}
			f.arrayReads++
			stage := "array1"
			if f.arrayReads == 2 {
				stage = "array2"
			}
			if err := f.hit(stage); err != nil {
				return nil, err
			}
			values := array.(*[]legacy.Text)
			if len(*values) == 0 {
				return nil, f.arrayFailure
			}
			return (*values)[0], nil
		},
		ValidateEvent: func(control any, key, value legacy.Text) error {
			owner(control)
			if !reflect.DeepEqual(key, f.key) {
				t.Fatal("validation key replaced")
			}
			f.validated = value
			return f.hit("event")
		},
		Items: func(control any) (any, error) { owner(control); return f.items, f.hit("items") },
		FindByValueInternal: func(items any, value legacy.Text, includeDisabled bool) (int32, error) {
			if items != f.items || includeDisabled {
				t.Fatal("wrong finder receiver/includeDisabled argument")
			}
			f.searched = value
			return f.found, f.hit("find")
		},
		SelectedIndex: func(control any) (int32, error) { owner(control); return f.previous, f.hit("previous") },
		SetPostDataSelection: func(control any, index int32) error {
			owner(control)
			f.written, f.committed = index, true
			return f.hit("set")
		},
		Count: func(items any) (int32, error) {
			if items != f.items {
				t.Fatal("wrong Count receiver")
			}
			return f.count, f.hit("count")
		},
		ClearSelection: func(control any) error { owner(control); f.cleared = true; return f.hit("clear") },
		Item: func(items any, index int32) (any, error) {
			if items != f.items || index < 0 || index >= f.count {
				t.Fatal("wrong item receiver/index")
			}
			return f.item, f.hit("item")
		},
		SetItemSelected: func(item any, selected bool) error {
			if item != f.item || !selected {
				t.Fatal("wrong Selected setter")
			}
			f.itemSelected = true
			return f.hit("select")
		},
		AutoPostBack: func(control any) (bool, error) { owner(control); return f.auto, f.hit("auto") },
		Page: func(control any) (any, error) {
			owner(control)
			index := f.pageReads
			f.pageReads++
			if index >= 3 {
				t.Fatal("extra Page call")
			}
			return f.pages[index], f.hit("page")
		},
		IsEventControlRegistered: func(page any) (bool, error) {
			if page != f.pages[0] {
				t.Fatal("registration used wrong Page")
			}
			return f.registered, f.hit("registered")
		},
		SetAutoPostBackControl: func(page, control any) error {
			owner(control)
			if page != f.pages[1] {
				t.Fatal("AutoPostBack setter used wrong Page")
			}
			f.autoControl = control
			return f.hit("setauto")
		},
		CausesValidation: func(control any) (bool, error) { owner(control); return f.causes, f.hit("causes") },
		ValidationGroup:  func(control any) (legacy.Text, error) { owner(control); return f.group, f.hit("group") },
		ValidatePage: func(page any, group legacy.Text) error {
			if page != f.pages[2] || !reflect.DeepEqual(group, f.group) {
				t.Fatal("wrong Page validation receiver/group")
			}
			return f.hit("validate")
		},
		EventArgsEmpty: func() (any, error) { return f.args, f.hit("args") },
		OnSelectedIndexChanged: func(control, args any) error {
			owner(control)
			if args != f.args {
				t.Fatal("selection args replaced")
			}
			f.selectedCalls++
			return f.hit("selected")
		},
		OnTextChanged: func(control, args any) error {
			owner(control)
			if args != f.args {
				t.Fatal("text args replaced")
			}
			f.textCalls++
			return f.hit("text")
		},
		Events:             func(control any) (any, error) { owner(control); return f.events, f.hit("events") },
		EventSelectedIndex: func() (any, error) { return f.selectedKey, f.hit("key.selected") },
		EventText:          func() (any, error) { return f.textKey, f.hit("key.text") },
		EventItem: func(events, key any) (any, error) {
			if events != f.events {
				t.Fatal("wrong Events receiver")
			}
			if key == f.selectedKey {
				return f.selectedHandler, f.hit("eventitem.selected")
			}
			if key == f.textKey {
				return f.textHandler, f.hit("eventitem.text")
			}
			t.Fatal("wrong private static event key")
			return nil, nil
		},
		CastEventHandler: func(value any) (any, error) {
			if err := f.hit("cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopDropPostDataDelegateFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		InvokeEventHandler: func(handler, sender, args any) error {
			owner(sender)
			if args != f.args {
				t.Fatal("delegate args replaced")
			}
			if handler == f.selectedHandler {
				f.selectedCalls++
				return f.hit("invoke.selected")
			}
			if handler == f.textHandler {
				f.textCalls++
				return f.hit("invoke.text")
			}
			t.Fatal("wrong delegate identity")
			return nil
		},
	}
	return f, p
}

func linkDesktopAssertDropPostDataTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v, want %v", got, want)
	}
}

func TestLinkDesktopDropPostDataNullValuesStillEnsureBinding(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.nullValues = true
	p.StringArrayItem, p.ValidateEvent, p.Items, p.FindByValueInternal, p.SelectedIndex, p.SetPostDataSelection = nil, nil, nil, nil, nil, nil
	changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection)
	if changed || err != nil || !f.bound {
		t.Fatalf("changed=%v bound=%v error=%v", changed, f.bound, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"values", "ensure"})
}

func TestLinkDesktopDropPostDataValuesFailurePreventsBinding(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.failAt = "values"
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err != f.failure || f.bound {
		t.Fatalf("changed=%v bound=%v error=%v", changed, f.bound, err)
	}
}

func TestLinkDesktopDropPostDataEmptyArrayFailsAfterBindingBeforeValidation(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	*f.values = []legacy.Text{}
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err != f.arrayFailure || !f.bound || f.committed {
		t.Fatalf("changed=%v bound=%v error=%v", changed, f.bound, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"values", "ensure", "array1"})
}

func TestLinkDesktopDropPostDataLoadOriginalOrder(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); !changed || err != nil || !f.committed || f.written != f.found {
		t.Fatalf("changed=%v written=%d error=%v", changed, f.written, err)
	}
	if !reflect.DeepEqual(f.validated, (*f.values)[0]) || !reflect.DeepEqual(f.searched, (*f.values)[0]) || f.arrayReads != 2 {
		t.Fatal("first element/array access sequence changed")
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"values", "ensure", "array1", "event", "items", "array2", "find", "previous", "set"})
}

func TestLinkDesktopDropPostDataSecondArrayValueReadAfterValidationAndItems(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	first := (*f.values)[0]
	readItems := p.Items
	p.Items = func(control any) (any, error) { (*f.values)[0] = legacy.Text{0xD800, 0}; return readItems(control) }
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); !changed || err != nil {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	if !reflect.DeepEqual(f.validated, first) || !reflect.DeepEqual(f.searched, (*f.values)[0]) {
		t.Fatal("array[0] was cached before Items or normalized")
	}
}

func TestLinkDesktopDropPostDataValuesLocalSurvivesBindingCollectionReplacement(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	original := (*f.values)[0]
	p.EnsureDataBound = func(any) error {
		replacement := []legacy.Text{legacy.TextFromString("replacement")}
		f.values = &replacement
		return nil
	}
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); !changed || err != nil {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	if !reflect.DeepEqual(f.validated, original) || !reflect.DeepEqual(f.searched, original) {
		t.Fatal("GetValues repeated after binding")
	}
}

func TestLinkDesktopDropPostDataEqualIndexSkipsSelectionSetter(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.previous = f.found
	p.SetPostDataSelection = nil
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err != nil || f.committed {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
}

func TestLinkDesktopDropPostDataNegativeFinderIndexNotClamped(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.found = -1
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); !changed || err != nil || f.written != -1 {
		t.Fatalf("changed=%v written=%d error=%v", changed, f.written, err)
	}
}

func TestLinkDesktopDropPostDataSelectedGetterEffectsRemainBeforeComparison(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	effect := false
	p.SelectedIndex = func(any) (int32, error) { effect = true; return f.found, nil }
	if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err != nil || !effect || f.committed {
		t.Fatalf("changed=%v effect=%v error=%v", changed, effect, err)
	}
}

func TestLinkDesktopDropPostDataLoadFailuresStopAndRetainBinding(t *testing.T) {
	stages := []string{"values", "ensure", "array1", "event", "items", "array2", "find", "previous", "set"}
	for index, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewDropPostDataFixture(t)
			f.failAt = stage
			if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err != f.failure || f.bound != (index >= 1) || f.committed != (stage == "set") {
				t.Fatalf("changed=%v bound=%v committed=%v error=%v", changed, f.bound, f.committed, err)
			}
			linkDesktopAssertDropPostDataTrace(t, f.trace, stages[:index+1])
		})
	}
}

func TestLinkDesktopDropPostDataMissingReachedLoadProvidersRemainPending(t *testing.T) {
	for _, stage := range []string{"values", "ensure", "array", "event", "items", "find", "previous", "set"} {
		f, p := linkDesktopNewDropPostDataFixture(t)
		switch stage {
		case "values":
			p.GetValues = nil
		case "ensure":
			p.EnsureDataBound = nil
		case "array":
			p.StringArrayItem = nil
		case "event":
			p.ValidateEvent = nil
		case "items":
			p.Items = nil
		case "find":
			p.FindByValueInternal = nil
		case "previous":
			p.SelectedIndex = nil
		case "set":
			p.SetPostDataSelection = nil
		}
		if changed, err := LoadLinkDesktopDropDownPostData(p, f.key, f.collection); changed || err == nil {
			t.Fatalf("stage=%s changed=%v error=%v", stage, changed, err)
		}
	}
}

func TestLinkDesktopDropPostDataSelectionEmptyAndUpperBoundGates(t *testing.T) {
	for _, pair := range [][2]int32{{0, -1}, {0, 0}, {3, 3}, {3, 4}} {
		f, p := linkDesktopNewDropPostDataFixture(t)
		f.count = pair[0]
		p.ClearSelection, p.Item, p.SetItemSelected = nil, nil, nil
		if err := SetLinkDesktopListPostDataSelection(p, pair[1]); err != nil || f.cleared {
			t.Fatalf("pair=%v cleared=%v error=%v", pair, f.cleared, err)
		}
		want := []string{"items", "count"}
		if pair[0] != 0 {
			want = append(want, "items", "count")
		}
		linkDesktopAssertDropPostDataTrace(t, f.trace, want)
	}
}

func TestLinkDesktopDropPostDataSelectionNegativeIndexClearsBeforeReturning(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	p.Item, p.SetItemSelected = nil, nil
	if err := SetLinkDesktopListPostDataSelection(p, -1); err != nil || !f.cleared || f.itemSelected {
		t.Fatalf("cleared=%v selected=%v error=%v", f.cleared, f.itemSelected, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"items", "count", "items", "count", "clear"})
}

func TestLinkDesktopDropPostDataSelectionUsesFreshSecondCount(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	reads := 0
	p.Count = func(any) (int32, error) {
		reads++
		if reads == 1 {
			return 3, nil
		}
		return 1, nil
	}
	if err := SetLinkDesktopListPostDataSelection(p, 1); err != nil || reads != 2 || f.cleared {
		t.Fatalf("reads=%d cleared=%v error=%v", reads, f.cleared, err)
	}
}

func TestLinkDesktopDropPostDataSelectionFreshItemsAfterClear(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	clear := p.ClearSelection
	p.ClearSelection = func(control any) error { f.items = new(int); return clear(control) }
	if err := SetLinkDesktopListPostDataSelection(p, 1); err != nil || !f.cleared || !f.itemSelected {
		t.Fatalf("cleared=%v selected=%v error=%v", f.cleared, f.itemSelected, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"items", "count", "items", "count", "clear", "items", "item", "select"})
}

func TestLinkDesktopDropPostDataSelectionFailuresKeepClearAndSetterEffects(t *testing.T) {
	for _, stage := range []string{"items", "count", "clear", "item", "select"} {
		f, p := linkDesktopNewDropPostDataFixture(t)
		f.failAt = stage
		if err := SetLinkDesktopListPostDataSelection(p, 1); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		if f.cleared != (stage == "clear" || stage == "item" || stage == "select") || f.itemSelected != (stage == "select") {
			t.Fatalf("stage=%s cleared=%v selected=%v", stage, f.cleared, f.itemSelected)
		}
	}
}

func TestLinkDesktopDropPostDataSelectionNullItemReachesSetterHost(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	p.Item = func(any, int32) (any, error) { return nil, nil }
	p.SetItemSelected = func(item any, selected bool) error {
		if item != nil || !selected {
			t.Fatal("null item/set value replaced")
		}
		return f.failure
	}
	if err := SetLinkDesktopListPostDataSelection(p, 1); err != f.failure || !f.cleared {
		t.Fatalf("cleared=%v error=%v", f.cleared, err)
	}
}

func TestLinkDesktopDropPostDataChangedWithoutAutoSkipsPageButRaisesSelection(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	p.Page, p.IsEventControlRegistered, p.SetAutoPostBackControl = nil, nil, nil
	p.CausesValidation, p.ValidationGroup, p.ValidatePage = nil, nil, nil
	if err := RaiseLinkDesktopDropDownPostDataChangedEvent(p); err != nil || f.selectedCalls != 1 || f.pageReads != 0 {
		t.Fatalf("selected=%d pages=%d error=%v", f.selectedCalls, f.pageReads, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"auto", "args", "selected"})
}

func TestLinkDesktopDropPostDataRegisteredEventSkipsAutoSetterAndValidation(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.auto, f.registered = true, true
	p.SetAutoPostBackControl, p.CausesValidation, p.ValidationGroup, p.ValidatePage = nil, nil, nil, nil
	if err := RaiseLinkDesktopDropDownPostDataChangedEvent(p); err != nil || f.selectedCalls != 1 || f.autoControl != nil || f.pageReads != 1 {
		t.Fatalf("selected=%d pages=%d error=%v", f.selectedCalls, f.pageReads, err)
	}
}

func TestLinkDesktopDropPostDataFullChangedFreshPageOrder(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.auto, f.causes = true, true
	if err := RaiseLinkDesktopDropDownPostDataChangedEvent(p); err != nil || f.autoControl != f.control || f.pageReads != 3 || f.selectedCalls != 1 {
		t.Fatalf("selected=%d pages=%d error=%v", f.selectedCalls, f.pageReads, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"auto", "page", "registered", "page", "setauto", "causes", "page", "group", "validate", "args", "selected"})
}

func TestLinkDesktopDropPostDataChangedValidationFailureKeepsAutoAssignment(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.auto, f.causes, f.failAt = true, true, "validate"
	if err := RaiseLinkDesktopDropDownPostDataChangedEvent(p); err != f.failure || f.autoControl != f.control || f.selectedCalls != 0 {
		t.Fatalf("auto=%v selected=%d error=%v", f.autoControl, f.selectedCalls, err)
	}
}

func TestLinkDesktopDropPostDataSelectedNullDelegateStillCallsTextChanged(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.selectedHandler = nil
	p.InvokeEventHandler = nil
	if err := OnLinkDesktopListSelectedIndexChanged(p, f.args); err != nil || f.selectedCalls != 0 || f.textCalls != 1 {
		t.Fatalf("selected=%d text=%d error=%v", f.selectedCalls, f.textCalls, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"events", "key.selected", "eventitem.selected", "cast", "text"})
}

func TestLinkDesktopDropPostDataSelectedDelegateExceptionPreventsTextChanged(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.failAt = "invoke.selected"
	if err := OnLinkDesktopListSelectedIndexChanged(p, f.args); err != f.failure || f.selectedCalls != 1 || f.textCalls != 0 {
		t.Fatalf("selected=%d text=%d error=%v", f.selectedCalls, f.textCalls, err)
	}
}

func TestLinkDesktopDropPostDataSelectedThenTextUsesFreshEventsAndSameArgs(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	p.OnTextChanged = LinkDesktopListTextBaseEventReader(p)
	invoke := p.InvokeEventHandler
	p.InvokeEventHandler = func(handler, sender, args any) error {
		if handler == f.selectedHandler {
			f.events = new(int)
		}
		return invoke(handler, sender, args)
	}
	if err := OnLinkDesktopListSelectedIndexChanged(p, f.args); err != nil || f.selectedCalls != 1 || f.textCalls != 1 {
		t.Fatalf("selected=%d text=%d error=%v", f.selectedCalls, f.textCalls, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"events", "key.selected", "eventitem.selected", "cast", "invoke.selected", "events", "key.text", "eventitem.text", "cast", "invoke.text"})
}

func TestLinkDesktopDropPostDataTextNullDelegateStillCastsAndDoesNotInvoke(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.textHandler = nil
	p.InvokeEventHandler = nil
	if err := OnLinkDesktopListTextChanged(p, f.args); err != nil || f.textCalls != 0 {
		t.Fatalf("text=%d error=%v", f.textCalls, err)
	}
	linkDesktopAssertDropPostDataTrace(t, f.trace, []string{"events", "key.text", "eventitem.text", "cast"})
}

func TestLinkDesktopDropPostDataWrongDelegateTypeThrowsWithoutTextDefault(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	f.selectedHandler = int32(7)
	if err := OnLinkDesktopListSelectedIndexChanged(p, f.args); err != f.castFailure || f.selectedCalls != 0 || f.textCalls != 0 {
		t.Fatalf("selected=%d text=%d error=%v", f.selectedCalls, f.textCalls, err)
	}
}

func TestLinkDesktopDropPostDataEventFailuresStopAtTheirBranch(t *testing.T) {
	stages := []string{"events", "key.selected", "eventitem.selected", "cast", "invoke.selected", "text"}
	for index, stage := range stages {
		f, p := linkDesktopNewDropPostDataFixture(t)
		f.failAt = stage
		if err := OnLinkDesktopListSelectedIndexChanged(p, f.args); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		linkDesktopAssertDropPostDataTrace(t, f.trace, stages[:index+1])
	}
}

func TestLinkDesktopDropPostDataInterfaceOverridesPreserveArguments(t *testing.T) {
	owner, values := new(int), new(int)
	key := legacy.Text{0, 0xD800}
	failure := errors.New("derived")
	loads, changes := 0, 0
	load := func(control any, k legacy.Text, collection any) (bool, error) {
		if control != owner || collection != values || !reflect.DeepEqual(k, key) {
			t.Fatal("interface arguments replaced")
		}
		loads++
		return true, failure
	}
	changed := func(control any) error {
		if control != owner {
			t.Fatal("wrong changed-event owner")
		}
		changes++
		return failure
	}
	if result, err := LoadLinkDesktopDropDownPostDataInterface(load, owner, key, values); !result || err != failure || loads != 1 {
		t.Fatalf("result=%v calls=%d error=%v", result, loads, err)
	}
	if err := RaiseLinkDesktopDropDownPostDataChangedEventInterface(changed, owner); err != failure || changes != 1 {
		t.Fatalf("calls=%d error=%v", changes, err)
	}
	if _, err := LoadLinkDesktopDropDownPostDataInterface(nil, nil, nil, nil); err == nil {
		t.Fatal("unresolved load slot invented base")
	}
	if err := RaiseLinkDesktopDropDownPostDataChangedEventInterface(nil, nil); err == nil {
		t.Fatal("unresolved changed slot invented base")
	}
}

func TestLinkDesktopDropPostDataExplicitBaseReadersComposeSelectionAndBothEvents(t *testing.T) {
	f, p := linkDesktopNewDropPostDataFixture(t)
	p.Control = "template"
	p.SetPostDataSelection = nil
	p = LinkDesktopDropDownPostDataSelectionBinding(p)
	p.OnTextChanged = LinkDesktopListTextBaseEventReader(p)
	p.OnSelectedIndexChanged = LinkDesktopListSelectedIndexBaseEventReader(p)
	load, changed := LinkDesktopDropDownPostDataBaseLoadReader(p), LinkDesktopDropDownPostDataBaseChangedReader(p)
	result, err := LoadLinkDesktopDropDownPostDataInterface(load, f.control, f.key, f.collection)
	if err != nil || !result || !f.cleared || !f.itemSelected {
		t.Fatalf("result=%v cleared=%v selected=%v error=%v", result, f.cleared, f.itemSelected, err)
	}
	if err := RaiseLinkDesktopDropDownPostDataChangedEventInterface(changed, f.control); err != nil || f.selectedCalls != 1 || f.textCalls != 1 || p.Control != "template" {
		t.Fatalf("selected=%d text=%d error=%v", f.selectedCalls, f.textCalls, err)
	}
}

func TestLinkDesktopDropPostDataRendererBindingsStayFreshAndDoNotInventSelection(t *testing.T) {
	owner, items := new(int), new(int)
	truth := false
	group := legacy.TextFromString("first")
	h := LinkDesktopStandardListRenderSteps{
		Items: func(control any) (any, error) {
			if control != owner {
				t.Fatal("wrong bound owner")
			}
			return items, nil
		},
		Boolean: func(control any, property string) (bool, error) {
			if control != owner || property != "AutoPostBack" && property != "CausesValidation" {
				t.Fatal("wrong bool property")
			}
			return truth, nil
		},
		Text: func(control any, property string) (legacy.Text, error) {
			if control != owner || property != "ValidationGroup" {
				t.Fatal("wrong text property")
			}
			return group, nil
		},
	}
	p := LinkDesktopDropDownPostDataRenderBindings(LinkDesktopDropDownPostDataSteps{}, h)
	if p.SelectedIndex != nil || p.SetPostDataSelection != nil || p.FindByValueInternal != nil {
		t.Fatal("selection/finder defaults fabricated")
	}
	if got, _ := p.Items(owner); got != items {
		t.Fatal("Items reader lost")
	}
	truth, group = true, legacy.TextFromString("second")
	if got, _ := p.AutoPostBack(owner); !got {
		t.Fatal("bool was snapshotted")
	}
	if got, _ := p.ValidationGroup(owner); !reflect.DeepEqual(got, group) {
		t.Fatal("group was snapshotted")
	}
	p.AutoPostBack = func(any) (bool, error) { return false, nil }
	p = LinkDesktopDropDownPostDataRenderBindings(p, h)
	if got, _ := p.AutoPostBack(owner); got {
		t.Fatal("explicit override replaced")
	}
}
