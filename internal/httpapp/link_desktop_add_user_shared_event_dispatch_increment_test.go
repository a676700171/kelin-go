package httpapp

import (
	"errors"
	"reflect"
	"testing"
)

// Every table, delegate and Page registry below is SYNTHETIC. The new tests
// qualify dispatch/installation boundaries only, never CLR Page/HTTP/SQL.
type linkDesktopSharedDispatchNewTable struct{ Values map[any]any }
type linkDesktopSharedDispatchNewEvent func(*linkDesktopControlRuntime, any) error
type linkDesktopSharedDispatchNewCommand func(*linkDesktopControlRuntime, *linkDesktopButtonCommandArgs) error

type linkDesktopSharedDispatchNewFixture struct {
	Provider                                      *linkDesktopAddUserOrderedProvider
	Fields                                        *linkDesktopAddUserSharedFieldHost
	Host                                          *linkDesktopAddUserSharedEventDispatchHost
	Text                                          *linkDesktopTextBoxStateBinding
	Button                                        *linkDesktopButtonStateBinding
	Dropdown                                      *linkDesktopDropDownStateBinding
	NewTables, Items, Casts, IsInstances, Invokes int
	CastFailure                                   error
}

func newLinkDesktopSharedDispatchNewFixture(t *testing.T, sharedConstructor ...bool) *linkDesktopSharedDispatchNewFixture {
	t.Helper()
	f := &linkDesktopSharedDispatchNewFixture{CastFailure: errors.New("synthetic delegate cast failure")}
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	owner := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	p, err := newLinkDesktopAddUserOrderedProvider(owner, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	f.Provider = p
	pageObject, err := p.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	dispatch := &linkDesktopPageDispatchOwner{Runtime: owner, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers)}
	validators := &linkDesktopPageValidatorOwner{Dispatch: dispatch, Pages: make(map[*linkDesktopPageDispatch]*linkDesktopPageValidatorState)}
	bubble, err := newLinkDesktopControlBubbleOwner(owner)
	if err != nil {
		t.Fatal(err)
	}
	text, err := newLinkDesktopTextBoxStateOwner(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	buttons, err := newLinkDesktopButtonStateOwner(dispatch, validators, bubble)
	if err != nil {
		t.Fatal(err)
	}
	dropdowns, err := newLinkDesktopDropDownStateOwner(dispatch, validators)
	if err != nil {
		t.Fatal(err)
	}
	style := &linkDesktopAddUserOrderedStyleHost{
		Page: &linkDesktopPageDispatch{Owner: dispatch}, PageRuntime: pageObject.Runtime,
		TextBoxes: text, Buttons: buttons, Dropdowns: dropdowns,
		Web:      make(map[*linkDesktopControlRuntime]*linkDesktopWebControlStateBinding),
		Types:    make(map[*linkDesktopControlRuntime]*linkDesktopPageConcreteType),
		Text:     make(map[*linkDesktopControlRuntime]*linkDesktopTextBoxStateBinding),
		Button:   make(map[*linkDesktopControlRuntime]*linkDesktopButtonStateBinding),
		Dropdown: make(map[*linkDesktopControlRuntime]*linkDesktopDropDownStateBinding),
	}
	style.SaveReceiver = &linkDesktopAddUserStyleTreeHost{Web: style.Web, Types: style.Types}
	style.Steps.RequireOriginalConstructor = p.requireOriginalConstructor
	fields, err := newLinkDesktopAddUserSharedFieldHost(p, linkDesktopAddUserSharedFieldSteps{
		NewEvents: func() (any, error) {
			f.NewTables++
			return &linkDesktopSharedDispatchNewTable{Values: make(map[any]any)}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.Fields = fields
	steps := linkDesktopAddUserSharedEventDispatchSteps{
		EventItem: func(table, key any) (any, error) {
			f.Items++
			value, ok := table.(*linkDesktopSharedDispatchNewTable)
			if !ok || value == nil {
				return nil, errors.New("synthetic wrong table")
			}
			return value.Values[key], nil
		},
		CastEventHandler: func(value any) (any, error) {
			f.Casts++
			if linkDesktopControlStateNull(value) {
				return nil, nil
			}
			if _, ok := value.(linkDesktopSharedDispatchNewEvent); !ok {
				return nil, f.CastFailure
			}
			return value, nil
		},
		IsEventHandler: func(value any) (any, error) {
			f.IsInstances++
			if _, ok := value.(linkDesktopSharedDispatchNewEvent); !ok {
				return nil, nil
			}
			return value, nil
		},
		InvokeEventHandler: func(value any, sender *linkDesktopControlRuntime, args any) error {
			f.Invokes++
			return value.(linkDesktopSharedDispatchNewEvent)(sender, args)
		},
		CastCommandEventHandler: func(value any) (any, error) {
			f.Casts++
			if linkDesktopControlStateNull(value) {
				return nil, nil
			}
			if _, ok := value.(linkDesktopSharedDispatchNewCommand); !ok {
				return nil, f.CastFailure
			}
			return value, nil
		},
		InvokeCommandEventHandler: func(value any, sender *linkDesktopControlRuntime, args *linkDesktopButtonCommandArgs) error {
			f.Invokes++
			return value.(linkDesktopSharedDispatchNewCommand)(sender, args)
		},
	}
	host, err := newLinkDesktopAddUserSharedEventDispatchHost(fields, style, steps)
	if err != nil {
		t.Fatal(err)
	}
	f.Host = host
	p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error { return fields.bindControl(object.Runtime) }
	p.Steps.InstallCompleted = func(object *linkDesktopAddUserOrderedObject) error {
		value := linkDesktopAddUserOrderedConstructed{Class: object.Kind.class(), Runtime: object.Runtime}
		switch object.Kind {
		case linkDesktopAddUserOrderedTextBox:
			b, err := text.bindTextBox(object.Runtime)
			if err != nil {
				return err
			}
			f.Text = b
			return host.installTextBoxWithStyle(value, b, object.Web)
		case linkDesktopAddUserOrderedButton:
			b, err := buttons.bindButton(object.Runtime)
			if err != nil {
				return err
			}
			f.Button = b
			if err := style.installButton(value, b, object.Web); err != nil {
				return err
			}
			return host.installButton(value, b, object.Web)
		case linkDesktopAddUserOrderedDropdown:
			b, err := dropdowns.bindOrderedDropDownList(object)
			if err != nil {
				return err
			}
			f.Dropdown = b
			if err := style.installDropDownList(value, b, object.Web); err != nil {
				return err
			}
			return host.installDropDownList(value, b, object.Web)
		default:
			return errors.New("synthetic unsupported constructor")
		}
	}
	if len(sharedConstructor) != 0 && sharedConstructor[0] {
		style.Steps.RequireOriginalConstructor = nil
		p.Steps.InstallCompleted = nil
		if err := fields.bindControl(pageObject.Runtime); err != nil {
			t.Fatal(err)
		}
		p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
			_, err := fields.control(object.Runtime)
			return err
		}
		if err := bindLinkDesktopAddUserSharedEventConstruction(host, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []linkDesktopAddUserOrderedObjectKind{linkDesktopAddUserOrderedTextBox, linkDesktopAddUserOrderedButton, linkDesktopAddUserOrderedDropdown} {
		value, err := p.construct(kind.class(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !p.Objects[value.Runtime].AdapterInstalled || fields.Controls[value.Runtime].Occasional != nil || value.Runtime.Rare != nil || value.Runtime.Life.Loading.Occasional || value.Runtime.Life.Loading.Node.Children != nil {
			t.Fatal("synthetic detached installation wrote split fields or allocated events")
		}
	}
	for _, b := range style.Text {
		f.Text = b
	}
	for _, b := range style.Button {
		f.Button = b
	}
	for _, b := range style.Dropdown {
		f.Dropdown = b
	}
	if f.NewTables != 0 {
		t.Fatal("installation allocated event tables")
	}
	return f
}

func (f *linkDesktopSharedDispatchNewFixture) table(t *testing.T, r *linkDesktopControlRuntime) *linkDesktopSharedDispatchNewTable {
	t.Helper()
	value, err := f.Fields.events(r)
	if err != nil {
		t.Fatal(err)
	}
	return value.(*linkDesktopSharedDispatchNewTable)
}

func TestLinkDesktopSharedDispatchNewTextUsesCanonicalTable(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Text
	args := &struct{ Marker int }{71}
	legacyCalls, canonicalCalls := 0, 0
	b.Owner.Events[b.Runtime] = &linkDesktopInputEventList{Handlers: map[*linkDesktopInputEventKey][]linkDesktopInputEventHandler{
		linkDesktopTextChangedEventKey: {func(*linkDesktopControlRuntime, any) error { legacyCalls++; return errors.New("legacy table was used") }},
	}}
	table := f.table(t, b.Runtime)
	table.Values[linkDesktopTextChangedEventKey] = linkDesktopSharedDispatchNewEvent(func(sender *linkDesktopControlRuntime, value any) error {
		if sender != b.Runtime || value != args {
			t.Fatal("canonical event changed sender/args")
		}
		canonicalCalls++
		return nil
	})
	if err := b.onTextChanged(args); err != nil {
		t.Fatal(err)
	}
	if canonicalCalls != 1 || legacyCalls != 0 || f.NewTables != 1 || f.Items != 1 || f.Casts != 1 || f.Invokes != 1 || f.IsInstances != 0 {
		t.Fatal("TextChanged did not use exactly the canonical event path")
	}
	if b.Runtime.Rare != nil || b.Runtime.Life.Loading.Occasional || f.Fields.Controls[b.Runtime].Occasional.RareFields != nil {
		t.Fatal("dispatch manufactured legacy/rare state")
	}
	if _, err := b.Runtime.Life.Loading.Node.SaveSelf(); err == nil {
		t.Fatal("detached save bypassed actual Bridge prerequisite")
	}
}

func TestLinkDesktopSharedDispatchNewCommandBubbleAndFailureOrder(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Button
	args := &linkDesktopButtonCommandArgs{}
	var trace []string
	b.Runtime.Life.Loading.Parent = f.Host.Style.PageRuntime.Life.Loading
	if err := b.Owner.Bubble.bind(f.Host.Style.PageRuntime, func(sender, value any) (bool, error) {
		if sender != b.Runtime || value != args {
			t.Fatal("bubble changed source/args")
		}
		trace = append(trace, "bubble")
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	table := f.table(t, b.Runtime)
	boom := errors.New("synthetic command failure")
	commandFailure := false
	table.Values[linkDesktopButtonCommandKey] = linkDesktopSharedDispatchNewCommand(func(sender *linkDesktopControlRuntime, value *linkDesktopButtonCommandArgs) error {
		if sender != b.Runtime || value != args {
			t.Fatal("command changed sender/args")
		}
		trace = append(trace, "command")
		if commandFailure {
			return boom
		}
		return nil
	})
	if err := b.onCommand(args); err != nil || !reflect.DeepEqual(trace, []string{"command", "bubble"}) {
		t.Fatalf("success order %v, err %v", trace, err)
	}
	trace, commandFailure = nil, true
	if err := b.onCommand(args); err != boom || !reflect.DeepEqual(trace, []string{"command"}) {
		t.Fatalf("failure order %v, err %v", trace, err)
	}
	trace = nil
	table.Values[linkDesktopButtonCommandKey] = nil
	if err := b.onCommand(args); err != nil || !reflect.DeepEqual(trace, []string{"bubble"}) {
		t.Fatalf("null command lost bubble %v, err %v", trace, err)
	}
	trace = nil
	table.Values[linkDesktopButtonCommandKey] = "wrong delegate type"
	if err := b.onCommand(args); err != f.CastFailure || len(trace) != 0 {
		t.Fatal("failed command cast reached bubble")
	}
	if len(b.Owner.Events) != 0 || b.Runtime.Rare != nil || b.Runtime.Life.Loading.Occasional {
		t.Fatal("Command touched legacy table/rare")
	}
}

func TestLinkDesktopSharedDispatchNewDropdownVirtualTextChain(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Dropdown
	args := &struct{ Marker int }{73}
	table := f.table(t, b.Runtime)
	var trace []string
	boom := errors.New("synthetic selected handler failure")
	selectedFailure := false
	table.Values[linkDesktopListSelectedEventKey] = linkDesktopSharedDispatchNewEvent(func(sender *linkDesktopControlRuntime, value any) error {
		if sender != b.Runtime || value != args {
			t.Fatal("Selected changed sender/args")
		}
		trace = append(trace, "selected")
		if selectedFailure {
			return boom
		}
		return nil
	})
	table.Values[linkDesktopListTextEventKey] = linkDesktopSharedDispatchNewEvent(func(sender *linkDesktopControlRuntime, value any) error {
		if sender != b.Runtime || value != args {
			t.Fatal("Text changed sender/args")
		}
		trace = append(trace, "text")
		return nil
	})
	raise := func() error { return b.postDataSteps().OnSelectedIndexChanged(b.Runtime, args) }
	if err := raise(); err != nil || !reflect.DeepEqual(trace, []string{"selected", "text"}) {
		t.Fatalf("selected/text chain %v, err %v", trace, err)
	}
	trace = nil
	b.TextChangedSlot = func(value any) error {
		if value != args {
			t.Fatal("virtual TextChanged changed args")
		}
		trace = append(trace, "virtual-text")
		return nil
	}
	if err := raise(); err != nil || !reflect.DeepEqual(trace, []string{"selected", "virtual-text"}) {
		t.Fatalf("virtual chain %v, err %v", trace, err)
	}
	trace, selectedFailure = nil, true
	if err := raise(); err != boom || !reflect.DeepEqual(trace, []string{"selected"}) {
		t.Fatal("failed Selected reached virtual TextChanged")
	}
	trace, selectedFailure = nil, false
	table.Values[linkDesktopListSelectedEventKey] = nil
	if err := raise(); err != nil || !reflect.DeepEqual(trace, []string{"virtual-text"}) {
		t.Fatal("null Selected incorrectly skipped virtual TextChanged")
	}
	if len(b.Owner.Events) != 0 || b.Runtime.Rare != nil || b.Runtime.Life.Loading.Occasional {
		t.Fatal("Dropdown used legacy event storage")
	}
}

func TestLinkDesktopSharedDispatchNewDataAllocationAndOptionalCast(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Dropdown
	args := &struct{ Marker int }{79}
	if err := b.Data.BaseOnDataBindingSlot(args); err != nil {
		t.Fatal(err)
	}
	if f.NewTables != 0 || f.Items != 0 || f.Fields.Controls[b.Runtime].Occasional != nil {
		t.Fatal("empty OnDataBinding allocated or queried Events")
	}
	if err := b.Data.OnDataBoundSlot(args); err != nil {
		t.Fatal(err)
	}
	fields := f.Fields.Controls[b.Runtime].Occasional
	if f.NewTables != 1 || f.Items != 1 || f.IsInstances != 1 || f.Casts != 0 || fields == nil || fields.Events == nil || fields.RareFields != nil {
		t.Fatal("OnDataBound lost allocating Events/isinst semantics")
	}
	table := fields.Events.(*linkDesktopSharedDispatchNewTable)
	table.Values[linkDesktopControlDataBindingEventKey] = "other delegate type"
	table.Values[linkDesktopControlDataBoundEventKey] = "other delegate type"
	if err := b.Data.BaseOnDataBindingSlot(args); err != nil {
		t.Fatal(err)
	}
	if err := b.Data.OnDataBoundSlot(args); err != nil {
		t.Fatal(err)
	}
	if f.Casts != 0 || f.Invokes != 0 || f.IsInstances != 3 || f.NewTables != 1 {
		t.Fatal("data isinst used castclass, invoked wrong type or reallocated")
	}
	called := 0
	table.Values[linkDesktopControlDataBindingEventKey] = linkDesktopSharedDispatchNewEvent(func(sender *linkDesktopControlRuntime, value any) error {
		if sender != b.Runtime || value != args {
			t.Fatal("DataBinding changed sender/args")
		}
		called++
		return nil
	})
	if err := b.Data.BaseOnDataBindingSlot(args); err != nil || called != 1 {
		t.Fatal("canonical DataBinding handler not called")
	}
	if len(b.Owner.Events) != 0 || b.Runtime.Rare != nil || b.Runtime.Life.Loading.Occasional {
		t.Fatal("data events touched legacy state")
	}
}

func TestLinkDesktopSharedDispatchNewProvidersPendingAndWrongCast(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Text
	table := f.table(t, b.Runtime)
	table.Values[linkDesktopTextChangedEventKey] = "wrong delegate type"
	if err := b.onTextChanged(nil); err != f.CastFailure || f.Invokes != 0 {
		t.Fatal("mandatory event cast ignored wrong delegate type")
	}
	f.Host.Steps.CastEventHandler = nil
	if err := b.onTextChanged(nil); err == nil || f.Invokes != 0 {
		t.Fatal("missing cast provider silently succeeded")
	}
	f.Host.Steps.EventItem = nil
	items := f.Items
	if err := b.onTextChanged(nil); err == nil || f.Items != items {
		t.Fatal("missing item provider used fallback table")
	}
	f.Fields.Controls[b.Runtime].Occasional.Events = nil
	f.Fields.Steps.NewEvents = nil
	if err := b.onTextChanged(nil); err == nil || f.NewTables != 1 || f.Fields.Controls[b.Runtime].Occasional.Events != nil {
		t.Fatal("missing constructor manufactured empty table")
	}
}

func TestLinkDesktopSharedDispatchNewDuplicateInstallAndRegistryDrift(t *testing.T) {
	f := newLinkDesktopSharedDispatchNewFixture(t)
	b := f.Text
	value := linkDesktopAddUserOrderedConstructed{Class: linkDesktopAddUserOrderedTextBox.class(), Runtime: b.Runtime}
	web := f.Host.Style.Web[b.Runtime]
	if err := f.Host.installTextBoxWithStyle(value, b, web); err == nil {
		t.Fatal("duplicate TextBox installation accepted")
	}
	if f.NewTables != 0 || f.Items != 0 {
		t.Fatal("duplicate install allocated/read Events")
	}
	object := f.Provider.Objects[b.Runtime]
	f.Provider.Objects[b.Runtime] = &linkDesktopAddUserOrderedObject{Kind: linkDesktopAddUserOrderedButton, Runtime: b.Runtime, Web: web, ConstructorDone: true}
	if err := b.onTextChanged(nil); err == nil || f.NewTables != 0 {
		t.Fatal("changed constructed kind reached Events")
	}
	f.Provider.Objects[b.Runtime] = object
	delete(b.Owner.Controls, b.Runtime)
	if err := b.onTextChanged(nil); err == nil || f.NewTables != 0 {
		t.Fatal("changed typed registry reached Events")
	}
}
