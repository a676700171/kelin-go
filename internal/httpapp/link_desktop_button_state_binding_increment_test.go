package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopButtonNativeFlow struct {
	Mode          int                         `json:"mode"`
	Trace         []string                    `json:"trace"`
	Error         []string                    `json:"error"`
	Validated     bool                        `json:"validated"`
	Script        bool                        `json:"script"`
	EventsBefore  bool                        `json:"events_before"`
	EventsAfter   bool                        `json:"events_after"`
	SeenName      *linkDesktopEventNativeText `json:"seen_name"`
	SeenArgument  *linkDesktopEventNativeText `json:"seen_argument"`
	NameType      *string                     `json:"name_type"`
	Name          *linkDesktopEventNativeText `json:"name"`
	ArgumentType  *string                     `json:"argument_type"`
	Argument      *linkDesktopEventNativeText `json:"argument"`
	NameDirty     bool                        `json:"name_dirty"`
	ArgumentDirty bool                        `json:"argument_dirty"`
}

type linkDesktopButtonNative struct {
	Complete bool                          `json:"complete"`
	Runtime  string                        `json:"runtime"`
	Phase    string                        `json:"phase"`
	Requests int                           `json:"page_requests"`
	KeysRead bool                          `json:"deployment_keys_read"`
	Previous bool                          `json:"previous_main_executed"`
	Flows    []linkDesktopButtonNativeFlow `json:"flows"`
	Bubbles  []struct {
		Mode  int      `json:"mode"`
		Trace []string `json:"trace"`
		Error []string `json:"error"`
	} `json:"bubbles"`
	Commands []struct {
		Mode         int                         `json:"mode"`
		Name         *linkDesktopEventNativeText `json:"name"`
		ArgumentType *string                     `json:"argument_type"`
		ArgumentText *linkDesktopEventNativeText `json:"argument_text"`
		Retained     bool                        `json:"retained"`
	} `json:"commands"`
	Posts []struct {
		Mode               int                         `json:"mode"`
		Error              []string                    `json:"error"`
		Trace              []string                    `json:"trace"`
		Title              *linkDesktopEventNativeText `json:"title"`
		URL                *linkDesktopEventNativeText `json:"url"`
		Validated          bool                        `json:"validated"`
		Registered         bool                        `json:"registered"`
		RegisteredSelected bool                        `json:"registered_selected"`
	} `json:"posts"`
}

func linkDesktopButtonNativeRead(t *testing.T) *linkDesktopButtonNative {
	t.Helper()
	directory := os.Getenv("KELIN_TEST_LINK_BUTTON_STATE_NATIVE_DIR")
	if directory == "" {
		t.Fatal("Requires independent new CLR2 Button matrix")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var n linkDesktopButtonNative
	if err := json.Unmarshal(raw, &n); err != nil || !n.Complete || !strings.HasPrefix(n.Runtime, "2.") || n.Phase != "complete" || n.Requests != 0 || n.KeysRead || n.Previous || len(n.Flows) != 26 || len(n.Bubbles) != 6 || len(n.Commands) != 4 || len(n.Posts) != 3 {
		t.Fatal("New Button matrix incomplete", err)
	}
	return &n
}

type linkDesktopButtonTestFixture struct {
	V       *linkDesktopPageValidatorTestFixture
	Owner   *linkDesktopButtonStateOwner
	Binding *linkDesktopButtonStateBinding
	Parent  *linkDesktopControlUnload
	Grand   *linkDesktopControlUnload
	GrandC  *linkDesktopControlCollectionState
	ParentC *linkDesktopControlCollectionState
}

func linkDesktopButtonTestNew(t *testing.T, attached bool) *linkDesktopButtonTestFixture {
	t.Helper()
	v := linkDesktopPageValidatorTestNew(t)
	bubble, err := newLinkDesktopControlBubbleOwner(v.X.Page.Owner.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	o, err := newLinkDesktopButtonStateOwner(v.X.Page.Owner, v.Owner, bubble)
	if err != nil {
		t.Fatal(err)
	}
	o.SupportCache = &linkDesktopEventSupportCache{Values: make(map[*linkDesktopEventSupportType]any)}
	owner := v.X.Page.Owner.Events.Persisters.ControlState.Services.Unload
	grand, parent, input := linkDesktopCollectionTestNode(t, owner, "button-grand"), linkDesktopCollectionTestNode(t, owner, "button-parent"), linkDesktopCollectionTestNode(t, owner, "button_state_20261114")
	grandC, parentC := linkDesktopCollectionTestCollection(t, grand.Runtime), linkDesktopCollectionTestCollection(t, parent.Runtime)
	if attached {
		if err := v.X.Collection.add(grand.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		if err := grandC.add(parent.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		if err := parentC.add(input.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
	}
	binding, err := o.bindButton(input.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := bubble.bindBase(v.X.Page.root()); err != nil {
		t.Fatal(err)
	}
	return &linkDesktopButtonTestFixture{V: v, Owner: o, Binding: binding, Parent: parent, Grand: grand, GrandC: grandC, ParentC: parentC}
}

func linkDesktopButtonTestSet(t *testing.T, binding *linkDesktopButtonStateBinding, key string, value any) {
	t.Helper()
	bag, err := binding.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bag.add(legacy.TextFromString(key), value); err != nil {
		t.Fatal(err)
	}
}

func linkDesktopButtonTestRaw(t *testing.T, binding *linkDesktopButtonStateBinding, key string) (*string, *linkDesktopEventNativeText, bool) {
	t.Helper()
	bag, err := binding.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	index, err := bag.find(legacy.TextFromString(key))
	if err != nil {
		t.Fatal(err)
	}
	if index < 0 {
		return nil, nil, false
	}
	item := bag.Entries[index].Item
	var typ string
	var text *linkDesktopEventNativeText
	switch value := item.Value.(type) {
	case nil:
		return nil, nil, item.Dirty
	case legacy.Text:
		typ = "System.String"
		text = linkDesktopTextBoxStateText(value)
	case int32:
		typ = "System.Int32"
	default:
		t.Fatal("Unqualified Button state type", value)
	}
	return &typ, text, item.Dirty
}

func linkDesktopButtonTestError(t *testing.T, err error) []string {
	t.Helper()
	var result []string
	for current := err; current != nil; current = errors.Unwrap(current) {
		failure, ok := current.(*linkDesktopPageFrameworkFailure)
		if !ok {
			t.Fatal("Unqualified Button error", current)
		}
		result = append(result, failure.Type)
	}
	return result
}

func linkDesktopButtonTestFlow(t *testing.T, mode int) linkDesktopButtonNativeFlow {
	t.Helper()
	f := linkDesktopButtonTestNew(t, mode != 0 && mode != 10 && mode != 11)
	b, o, v, p := f.Binding, f.Owner, f.V, f.V.X.Page
	linkDesktopButtonTestSet(t, b, "CommandName", legacy.TextFromString("button-command-20261114"))
	linkDesktopButtonTestSet(t, b, "CommandArgument", legacy.TextFromString("button-object-20261114"))
	linkDesktopButtonTestSet(t, b, "ValidationGroup", legacy.TextFromString("pv-button-group-20261114"))
	if mode == 0 || mode == 3 || mode == 20 {
		linkDesktopButtonTestSet(t, b, "CausesValidation", false)
	}
	if mode == 2 || mode == 3 || mode == 4 {
		validator := v.base(t, "selected", legacy.TextFromString("pv-button-group-20261114"))
		validator.IsValid = func() (bool, error) { return false, nil }
		validator.Validate = func() error {
			v.Trace = append(v.Trace, "validate:selected")
			if mode == 4 {
				return linkDesktopStateFailure("InvalidOperationException", "button-validator-fail-20261114")
			}
			return nil
		}
		if err := v.State.validators().add(validator); err != nil {
			t.Fatal(err)
		}
	}
	if mode == 8 {
		linkDesktopButtonTestSet(t, b, "CommandName", int32(42))
	}
	if mode == 11 {
		linkDesktopButtonTestSet(t, b, "ValidationGroup", int32(42))
	}
	if mode == 20 {
		linkDesktopButtonTestSet(t, b, "CommandName", nil)
		linkDesktopButtonTestSet(t, b, "CommandArgument", nil)
	}
	if mode == 21 {
		name := append(legacy.Text{0xD800}, legacy.TextFromString("button-20261114")...)
		name = append(name, 0xDC00)
		linkDesktopButtonTestSet(t, b, "CommandName", name)
		linkDesktopButtonTestSet(t, b, "CommandArgument", legacy.TextFromString("button\x00argument-20261114"))
	}
	argument := legacy.TextFromString("button-post-20261114")
	if mode == 21 {
		argument = nil
	}
	p.Event.Enabled = mode == 12 || mode == 13 || mode == 14
	if mode == 12 || mode == 13 || mode == 14 {
		script, err := p.Event.clientScript()
		if err != nil {
			t.Fatal(err)
		}
		script.FieldLoaded, script.ValidatedEventTable = true, make(map[int32]struct{})
		if mode != 12 {
			id, err := b.Runtime.uniqueIDValue()
			if err != nil {
				t.Fatal(err)
			}
			arg := argument
			if mode == 14 {
				arg = legacy.Text{}
			}
			key, err := linkDesktopEventHashKey(id, arg)
			if err != nil {
				t.Fatal(err)
			}
			script.ValidatedEventTable[key] = struct{}{}
		}
	}
	var seen *linkDesktopButtonCommandArgs
	capture := func(args *linkDesktopButtonCommandArgs) {
		if seen != nil && seen != args {
			t.Fatal("Actual CommandEventArgs instance separated")
		}
		seen = args
	}
	if err := o.Bubble.bind(f.Parent.Runtime, func(source, args any) (bool, error) {
		if source != b.Runtime {
			t.Fatal("Bubble source separated")
		}
		command, ok := args.(*linkDesktopButtonCommandArgs)
		if !ok {
			t.Fatal("Actual command args lost")
		}
		capture(command)
		v.Trace = append(v.Trace, "bubble:parent")
		if mode == 23 {
			if err := f.GrandC.remove(f.Parent.Runtime.Life.Loading.Node); err != nil {
				return false, err
			}
		}
		if mode == 24 {
			return false, linkDesktopStateFailure("InvalidOperationException", "button-bubble-fail-20261114")
		}
		return mode == 22, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := o.Bubble.bind(f.Grand.Runtime, func(source, args any) (bool, error) {
		if source != b.Runtime {
			t.Fatal("Grand source separated")
		}
		command, ok := args.(*linkDesktopButtonCommandArgs)
		if !ok {
			t.Fatal("Grand args lost")
		}
		capture(command)
		v.Trace = append(v.Trace, "bubble:grand")
		return false, nil
	}); err != nil {
		t.Fatal(err)
	}
	if mode == 18 || mode == 19 {
		unmarked := &linkDesktopEventSupportType{GetCustomAttributes: func(bool) ([]any, error) { return nil, nil }}
		b.RuntimeType = func() (*linkDesktopEventSupportType, error) { return unmarked, nil }
	}
	if mode == 18 {
		b.Raise = func(arg legacy.Text) error { v.Trace = append(v.Trace, "virtual-raise:"+arg.String()); return nil }
	}
	if mode == 19 {
		b.Click = func(any) error {
			v.Trace = append(v.Trace, "virtual-click")
			linkDesktopButtonTestSet(t, b, "CommandName", legacy.TextFromString("button-virtual-name-20261114"))
			return nil
		}
		b.Command = func(args *linkDesktopButtonCommandArgs) error {
			v.Trace = append(v.Trace, "virtual-command")
			capture(args)
			return nil
		}
	}
	third := linkDesktopInputEventHandler(func(*linkDesktopControlRuntime, any) error { v.Trace = append(v.Trace, "click:third"); return nil })
	if mode != 16 && mode != 25 {
		o.eventList(b.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopInputEventHandler{
			func(sender *linkDesktopControlRuntime, args any) error {
				if sender != b.Runtime || args != linkDesktopInputEventArgsEmpty {
					t.Fatal("Actual Click sender/Empty identity separated")
				}
				v.Trace = append(v.Trace, "click:first")
				if mode == 5 {
					return linkDesktopStateFailure("InvalidOperationException", "button-click-fail-20261114")
				}
				if mode == 7 {
					linkDesktopButtonTestSet(t, b, "CommandName", legacy.TextFromString("button-click-name-20261114"))
					linkDesktopButtonTestSet(t, b, "CommandArgument", legacy.TextFromString("button-click-object-20261114"))
				}
				if mode == 9 {
					linkDesktopButtonTestSet(t, b, "CommandArgument", int32(42))
				}
				if mode == 15 {
					list := o.eventList(b.Runtime)
					list.Handlers[linkDesktopButtonClickKey] = append(list.Handlers[linkDesktopButtonClickKey].([]linkDesktopInputEventHandler), third)
				}
				return nil
			},
			func(*linkDesktopControlRuntime, any) error { v.Trace = append(v.Trace, "click:second"); return nil },
		}
	}
	if mode != 17 && mode != 25 {
		o.eventList(b.Runtime).Handlers[linkDesktopButtonCommandKey] = []linkDesktopButtonCommandHandler{func(sender *linkDesktopControlRuntime, args *linkDesktopButtonCommandArgs) error {
			if sender != b.Runtime {
				t.Fatal("Command sender changed")
			}
			capture(args)
			v.Trace = append(v.Trace, "command:local")
			if mode == 6 {
				return linkDesktopStateFailure("InvalidOperationException", "button-command-fail-20261114")
			}
			return nil
		}}
	}
	if mode == 16 {
		o.eventList(b.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopButtonCommandHandler{func(*linkDesktopControlRuntime, *linkDesktopButtonCommandArgs) error { return nil }}
	}
	if mode == 17 {
		o.eventList(b.Runtime).Handlers[linkDesktopButtonCommandKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { return nil }}
	}
	b.Runtime.Life.Loading.Node.Control.track()
	row := linkDesktopButtonNativeFlow{Mode: mode, EventsBefore: o.Events[b.Runtime] != nil}
	err := p.Owner.Controls[b.Runtime].Event.Raise(argument)
	row.Error = linkDesktopButtonTestError(t, err)
	row.Trace, row.Validated, row.Script, row.EventsAfter = v.Trace, v.State.Validated, p.Event.ClientScript != nil, o.Events[b.Runtime] != nil
	if seen != nil {
		row.SeenName = linkDesktopTextBoxStateText(seen.Name)
		if text, ok := seen.Argument.(legacy.Text); ok {
			row.SeenArgument = linkDesktopTextBoxStateText(text)
		}
	}
	row.NameType, row.Name, row.NameDirty = linkDesktopButtonTestRaw(t, b, "CommandName")
	row.ArgumentType, row.Argument, row.ArgumentDirty = linkDesktopButtonTestRaw(t, b, "CommandArgument")
	return row
}

func linkDesktopButtonTestModes(t *testing.T, modes ...int) {
	t.Helper()
	n := linkDesktopButtonNativeRead(t)
	for _, mode := range modes {
		want := n.Flows[mode]
		if want.Mode != mode {
			t.Fatal("Native Button selection differs", mode)
		}
		got := linkDesktopButtonTestFlow(t, mode)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Button mode %d\ngot  %#v\nwant %#v", mode, got, want)
		}
	}
}

func TestLinkDesktopButtonStateBindingIncrementBasics(t *testing.T) {
	linkDesktopButtonTestModes(t, 0, 1, 2, 3, 10, 11, 20, 21, 25)
}
func TestLinkDesktopButtonStateBindingIncrementFailures(t *testing.T) {
	linkDesktopButtonTestModes(t, 4, 5, 6, 8, 9, 12, 14, 16, 17, 24)
}
func TestLinkDesktopButtonStateBindingIncrementVirtual(t *testing.T) {
	linkDesktopButtonTestModes(t, 18, 19)
}
func TestLinkDesktopButtonStateBindingIncrementMutation(t *testing.T) {
	linkDesktopButtonTestModes(t, 7, 15, 22, 23)
}
func TestLinkDesktopButtonStateBindingIncrementEvent(t *testing.T) { linkDesktopButtonTestModes(t, 13) }

func TestLinkDesktopButtonStateBindingIncrementBubble(t *testing.T) {
	n := linkDesktopButtonNativeRead(t)
	for _, row := range n.Bubbles {
		owner := linkDesktopCollectionTestOwner()
		child, parent, grand, plain := linkDesktopCollectionTestNode(t, owner, "bubble-child"), linkDesktopCollectionTestNode(t, owner, "bubble-parent"), linkDesktopCollectionTestNode(t, owner, "bubble-grand"), linkDesktopCollectionTestNode(t, owner, "bubble-plain")
		grandC := linkDesktopCollectionTestCollection(t, grand.Runtime)
		if row.Mode != 0 {
			middle := parent
			if row.Mode == 5 {
				middle = plain
			}
			if err := grandC.add(middle.Runtime.Life.Loading.Node); err != nil {
				t.Fatal(err)
			}
			middleC := linkDesktopCollectionTestCollection(t, middle.Runtime)
			if err := middleC.add(child.Runtime.Life.Loading.Node); err != nil {
				t.Fatal(err)
			}
		}
		bubble, err := newLinkDesktopControlBubbleOwner(owner.Runtime)
		if err != nil {
			t.Fatal(err)
		}
		trace := []string{}
		source, args := &struct{ marker byte }{1}, &struct{ marker byte }{2}
		if err := bubble.bind(parent.Runtime, func(s, a any) (bool, error) {
			if s != source || a != args {
				t.Fatal("Bubble argument identity separated")
			}
			trace = append(trace, "parent")
			if row.Mode == 3 {
				if err := grandC.remove(parent.Runtime.Life.Loading.Node); err != nil {
					return false, err
				}
			}
			if row.Mode == 4 {
				return false, linkDesktopStateFailure("InvalidOperationException", "control-bubble-fail-20261114")
			}
			return row.Mode == 1, nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := bubble.bind(grand.Runtime, func(s, a any) (bool, error) {
			if s != source || a != args {
				t.Fatal("Grand argument identity separated")
			}
			trace = append(trace, "grand")
			return false, nil
		}); err != nil {
			t.Fatal(err)
		}
		if err := bubble.bindBase(plain.Runtime); err != nil {
			t.Fatal(err)
		}
		err = bubble.raise(child.Runtime, source, args)
		linkDesktopDispatchTestError(t, err, row.Error)
		if !slices.Equal(trace, row.Trace) {
			t.Fatal("Actual parent chain/handled/live mutation differs", row.Mode, trace, row.Trace)
		}
	}
}

func TestLinkDesktopButtonStateBindingIncrementCommandArgs(t *testing.T) {
	n := linkDesktopButtonNativeRead(t)
	for _, row := range n.Commands {
		var name legacy.Text
		if row.Name != nil {
			name = legacy.Text(row.Name.UTF16)
		}
		var argument any
		if row.ArgumentType != nil {
			switch *row.ArgumentType {
			case "System.Object":
				argument = &struct{ marker byte }{1}
			case "System.Int32":
				argument = int32(42)
			case "System.String":
				argument = legacy.Text(row.ArgumentText.UTF16)
			default:
				t.Fatal("Unexpected command type")
			}
		}
		args := newLinkDesktopButtonCommandArgs(name, argument)
		if !reflect.DeepEqual(linkDesktopTextBoxStateText(args.Name), row.Name) || !row.Retained {
			t.Fatal("Constructor normalized null/UTF16 name")
		}
		if text, ok := argument.(legacy.Text); ok {
			retained, ok := args.Argument.(legacy.Text)
			if !ok || !slices.Equal(retained, text) || (len(text) > 0 && &retained[0] != &text[0]) {
				t.Fatal("String object field copied or changed")
			}
		} else if args.Argument != argument {
			t.Fatal("Constructor did not retain actual Object")
		}
	}
}

func TestLinkDesktopButtonStateBindingIncrementSharedPost(t *testing.T) {
	n := linkDesktopButtonNativeRead(t)
	for _, row := range n.Posts {
		v := linkDesktopPageValidatorTestNew(t)
		p := v.X.Page
		p.RaiseOverride = nil
		bubble, err := newLinkDesktopControlBubbleOwner(p.Owner.Runtime)
		if err != nil {
			t.Fatal(err)
		}
		if err := bubble.bindBase(p.root()); err != nil {
			t.Fatal(err)
		}
		buttons, err := newLinkDesktopButtonStateOwner(p.Owner, v.Owner, bubble)
		if err != nil {
			t.Fatal(err)
		}
		inputs, err := newLinkDesktopTextBoxStateOwner(p.Owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Owner.bindTextBoxes(inputs); err != nil {
			t.Fatal(err)
		}
		var title, url *linkDesktopTextBoxStateBinding
		var save, back *linkDesktopButtonStateBinding
		for _, id := range []string{"tb_title", "tb_pub", "bt_ok", "Button1"} {
			u := linkDesktopCollectionTestNode(t, p.Owner.Events.Persisters.ControlState.Services.Unload, id)
			if err := v.X.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
				t.Fatal(err)
			}
			if id == "tb_title" || id == "tb_pub" {
				b, err := inputs.bindTextBox(u.Runtime)
				if err != nil {
					t.Fatal(err)
				}
				if id == "tb_title" {
					title = b
				} else {
					url = b
				}
			} else {
				b, err := buttons.bindButton(u.Runtime)
				if err != nil {
					t.Fatal(err)
				}
				if id == "bt_ok" {
					save = b
				} else {
					back = b
				}
			}
		}
		inputs.eventList(title.Runtime).Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { v.Trace = append(v.Trace, "changed:title"); return nil }}
		inputs.eventList(url.Runtime).Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { v.Trace = append(v.Trace, "changed:url"); return nil }}
		buttons.eventList(save.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopInputEventHandler{func(sender *linkDesktopControlRuntime, args any) error {
			if sender != save.Runtime || args != linkDesktopInputEventArgsEmpty {
				t.Fatal("Actual save identity separated")
			}
			titleText, err := title.text()
			if err != nil {
				return err
			}
			urlText, err := url.text()
			if err != nil {
				return err
			}
			v.Trace = append(v.Trace, "save:"+titleText.String()+":"+urlText.String())
			return nil
		}}
		buttons.eventList(back.Runtime).Handlers[linkDesktopButtonClickKey] = []linkDesktopInputEventHandler{func(*linkDesktopControlRuntime, any) error { v.Trace = append(v.Trace, "return"); return nil }}
		request := linkDesktopDispatchTestCollection(nil)
		for _, pair := range [][2]string{{"tb_title", "button-page-title-20261114"}, {"tb_pub", "button-page-url-20261114"}} {
			if err := request.Collection.Add(legacy.TextFromString(pair[0]), legacy.TextFromString(pair[1])); err != nil {
				t.Fatal(err)
			}
		}
		if row.Mode == 2 {
			_ = request.Collection.Add(legacy.TextFromString("__EVENTTARGET"), legacy.TextFromString("bt_ok"))
			_ = request.Collection.Add(legacy.TextFromString("__EVENTARGUMENT"), legacy.TextFromString("button-target-20261114"))
		} else {
			id := "bt_ok"
			if row.Mode == 1 {
				id = "Button1"
			}
			_ = request.Collection.Add(legacy.TextFromString(id), legacy.TextFromString("button-submit-20261114"))
		}
		p.Request, p.Event.Enabled, p.IsSystemPostField = request.Collection, false, nil
		if err := bindLinkDesktopDispatchSystemFields(p); err != nil {
			t.Fatal(err)
		}
		err = p.processPostData(request.Collection, true)
		if err == nil {
			err = p.processPostData(p.Leftover, false)
		}
		if err == nil {
			err = p.raiseChangedEvents()
		}
		if err == nil {
			err = p.raisePostBackEvent(request.Collection.Values)
		}
		linkDesktopDispatchTestError(t, err, row.Error)
		titleText, e := title.text()
		if e != nil {
			t.Fatal(e)
		}
		urlText, e := url.text()
		if e != nil {
			t.Fatal(e)
		}
		selected := save
		if row.Mode == 1 {
			selected = back
		}
		if !slices.Equal(v.Trace, row.Trace) || !reflect.DeepEqual(linkDesktopTextBoxStateText(titleText), row.Title) || !reflect.DeepEqual(linkDesktopTextBoxStateText(urlText), row.URL) || v.State.Validated != row.Validated || p.isPostBackEventControlRegistered() != row.Registered || (p.RegisteredEvent == p.Owner.Controls[selected.Runtime].Event) != row.RegisteredSelected {
			t.Fatal("Same-Page TextBox POST -> concrete selected Button -> original ordering differs", row.Mode, v.Trace, row.Trace)
		}
		if p.Owner.Controls[save.Runtime].Data != nil || p.Owner.Controls[back.Runtime].Data != nil {
			t.Fatal("Button invented IPostBackDataHandler")
		}
	}
}

func TestLinkDesktopButtonStateBindingIncrementOwner(t *testing.T) {
	f := linkDesktopButtonTestNew(t, true)
	if _, err := f.Owner.bindButton(f.Binding.Runtime); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Existing interface overwritten")
	}
	if err := f.Owner.Bubble.bindBase(f.V.X.Page.root()); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Existing bubble virtual slot overwritten")
	}
	if _, err := newLinkDesktopButtonStateOwner(f.V.X.Page.Owner, nil, f.Owner.Bubble); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing validator guessed")
	}
	if _, err := newLinkDesktopControlBubbleOwner(nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing runtime guessed")
	}
	unknown := linkDesktopCollectionTestNode(t, f.V.X.Page.Owner.Events.Persisters.ControlState.Services.Unload, "button-unknown-parent")
	f.Binding.Runtime.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) { return unknown.Runtime.Life.Loading, nil }
	if err := f.Owner.Bubble.raise(f.Binding.Runtime, nil, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unknown parent guessed as base false")
	}
	if err := f.Owner.Bubble.raise(nil, nil, nil); err == nil {
		t.Fatal("Null receiver skipped")
	}
	failure := linkDesktopStateFailure("InvalidOperationException", "button-parent-getter-fail")
	f.Binding.Runtime.Life.Loading.GetParent = func() (*linkDesktopControlTreeLoading, error) { return nil, failure }
	if err := f.Owner.Bubble.raise(f.Binding.Runtime, nil, nil); err != failure {
		t.Fatal("Actual virtual Parent failure swallowed")
	}
	f.Binding.Runtime.Life.Loading.GetParent = nil
	f.Binding.RuntimeType = nil
	if err := f.V.X.Page.Owner.Controls[f.Binding.Runtime].Event.Raise(nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unknown GetType/support guessed")
	}
}
