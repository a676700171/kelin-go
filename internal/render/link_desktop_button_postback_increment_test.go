package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopButtonClickDelegateFixture struct{ marker int }
type linkDesktopButtonCommandDelegateFixture struct{ marker int }

type linkDesktopButtonPostBackFixture struct {
	control, page, args, commandArgs, events *int
	clickKey, commandKey                     *int
	clickHandler, commandHandler             any
	id, argument, group, name, commandValue  legacy.Text
	constructedName, constructedValue        legacy.Text
	causes                                   bool
	clicks, commands, bubbles, validations   int
	trace                                    []string
	failAt                                   string
	failure, castFailure                     error
}

func (f *linkDesktopButtonPostBackFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewButtonPostBackFixture(t *testing.T) (*linkDesktopButtonPostBackFixture, LinkDesktopButtonPostBackSteps) {
	t.Helper()
	f := &linkDesktopButtonPostBackFixture{
		control: new(int), page: new(int), args: new(int), commandArgs: new(int), events: new(int),
		clickKey: new(int), commandKey: new(int),
		clickHandler: &linkDesktopButtonClickDelegateFixture{}, commandHandler: &linkDesktopButtonCommandDelegateFixture{},
		id: legacy.TextFromString("form$save"), argument: legacy.TextFromString("wire-argument"),
		group: legacy.TextFromString("group"), name: legacy.TextFromString("command"), commandValue: legacy.TextFromString("property-argument"),
		failure: errors.New("host failure"), castFailure: errors.New("original delegate cast"),
	}
	owner := func(control any) {
		t.Helper()
		if control != f.control {
			t.Fatal("wrong control owner")
		}
	}
	p := LinkDesktopButtonPostBackSteps{
		Control:  f.control,
		UniqueID: func(control any) (legacy.Text, error) { owner(control); return f.id, f.hit("id") },
		ValidateEvent: func(control any, id, argument legacy.Text) error {
			owner(control)
			if !reflect.DeepEqual(id, f.id) || !reflect.DeepEqual(argument, f.argument) {
				t.Fatal("wrong event validation arguments")
			}
			return f.hit("event")
		},
		CausesValidation: func(control any) (bool, error) { owner(control); return f.causes, f.hit("causes") },
		Page:             func(control any) (any, error) { owner(control); return f.page, f.hit("page") },
		ValidationGroup:  func(control any) (legacy.Text, error) { owner(control); return f.group, f.hit("group") },
		ValidatePage: func(page any, group legacy.Text) error {
			if page != f.page || !reflect.DeepEqual(group, f.group) {
				t.Fatal("wrong Page validation receiver/group")
			}
			f.validations++
			return f.hit("validate")
		},
		EventArgsEmpty: func() (any, error) { return f.args, f.hit("args") },
		OnClick: func(control, args any) error {
			owner(control)
			if args != f.args {
				t.Fatal("wrong Click event args")
			}
			f.clicks++
			return f.hit("click")
		},
		CommandName:     func(control any) (legacy.Text, error) { owner(control); return f.name, f.hit("name") },
		CommandArgument: func(control any) (legacy.Text, error) { owner(control); return f.commandValue, f.hit("commandvalue") },
		NewCommandEventArgs: func(name, argument legacy.Text) (any, error) {
			f.constructedName, f.constructedValue = name, argument
			return f.commandArgs, f.hit("new")
		},
		OnCommand: func(control, args any) error {
			owner(control)
			if args != f.commandArgs {
				t.Fatal("wrong Command event args")
			}
			f.commands++
			return f.hit("command")
		},
		Events:       func(control any) (any, error) { owner(control); return f.events, f.hit("events") },
		EventClick:   func() (any, error) { return f.clickKey, f.hit("key.click") },
		EventCommand: func() (any, error) { return f.commandKey, f.hit("key.command") },
		EventItem: func(list, key any) (any, error) {
			if list != f.events {
				t.Fatal("wrong event-list receiver")
			}
			switch key {
			case f.clickKey:
				return f.clickHandler, f.hit("item.click")
			case f.commandKey:
				return f.commandHandler, f.hit("item.command")
			default:
				t.Fatal("wrong private static event key")
				return nil, nil
			}
		},
		CastClickHandler: func(value any) (any, error) {
			if err := f.hit("cast.click"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopButtonClickDelegateFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		CastCommandHandler: func(value any) (any, error) {
			if err := f.hit("cast.command"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if _, ok := value.(*linkDesktopButtonCommandDelegateFixture); !ok {
				return nil, f.castFailure
			}
			return value, nil
		},
		InvokeClick: func(handler, sender, args any) error {
			owner(sender)
			if handler != f.clickHandler || args != f.args {
				t.Fatal("wrong Click delegate/arguments")
			}
			f.clicks++
			return f.hit("invoke.click")
		},
		InvokeCommand: func(handler, sender, args any) error {
			owner(sender)
			if handler != f.commandHandler || args != f.commandArgs {
				t.Fatal("wrong Command delegate/arguments")
			}
			f.commands++
			return f.hit("invoke.command")
		},
		RaiseBubbleEvent: func(control, source, args any) error {
			owner(control)
			owner(source)
			if args != f.commandArgs {
				t.Fatal("wrong bubble event args")
			}
			f.bubbles++
			return f.hit("bubble")
		},
	}
	return f, p
}

func linkDesktopAssertButtonPostBackTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v, want %v", got, want)
	}
}

func TestLinkDesktopButtonPostBackUnvalidatedSubmitOrder(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	p.Page, p.ValidationGroup, p.ValidatePage = nil, nil, nil
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != nil || f.clicks != 1 || f.commands != 1 {
		t.Fatalf("clicks=%d commands=%d error=%v", f.clicks, f.commands, err)
	}
	if !reflect.DeepEqual(f.constructedValue, f.commandValue) || reflect.DeepEqual(f.constructedValue, f.argument) {
		t.Fatal("wire argument replaced CommandArgument property")
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"id", "event", "causes", "args", "click", "name", "commandvalue", "new", "command"})
}

func TestLinkDesktopButtonPostBackPageValidationPrecedesClick(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.causes = true
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != nil || f.validations != 1 || f.clicks != 1 || f.commands != 1 {
		t.Fatalf("validations=%d clicks=%d commands=%d error=%v", f.validations, f.clicks, f.commands, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"id", "event", "causes", "page", "group", "validate", "args", "click", "name", "commandvalue", "new", "command"})
}

func TestLinkDesktopButtonPostBackCapturesPageBeforeValidationGroup(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.causes = true
	page := f.page
	p.ValidationGroup = func(any) (legacy.Text, error) { f.page = new(int); return nil, nil }
	p.ValidatePage = func(receiver any, group legacy.Text) error {
		if receiver != page || group != nil {
			t.Fatal("Page/group evaluation order changed")
		}
		return nil
	}
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopButtonPostBackNullPageReachesValidationHost(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.causes = true
	p.Page = func(any) (any, error) { return nil, f.hit("page") }
	p.ValidatePage = func(receiver any, group legacy.Text) error {
		if receiver != nil || !reflect.DeepEqual(group, f.group) {
			t.Fatal("null Page/group replaced")
		}
		return f.failure
	}
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != f.failure || f.clicks != 0 || f.commands != 0 {
		t.Fatalf("clicks=%d commands=%d error=%v", f.clicks, f.commands, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"id", "event", "causes", "page", "group"})
}

func TestLinkDesktopButtonPostBackClickMutationPrecedesCommandReads(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	click := p.OnClick
	p.OnClick = func(control, args any) error {
		if err := click(control, args); err != nil {
			return err
		}
		f.name, f.commandValue = legacy.Text{0xD800, 0}, legacy.Text{'N', 0xDFFF}
		return nil
	}
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.constructedName, f.name) || !reflect.DeepEqual(f.constructedValue, f.commandValue) {
		t.Fatal("command properties read before Click or normalized")
	}
}

func TestLinkDesktopButtonPostBackEmptyCommandStillConstructsAndRaises(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.name, f.commandValue = legacy.Text{}, legacy.Text{}
	if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != nil || f.commands != 1 || f.constructedName == nil || f.constructedValue == nil {
		t.Fatalf("commands=%d name=%v value=%v error=%v", f.commands, f.constructedName, f.constructedValue, err)
	}
}

func TestLinkDesktopButtonPostBackSubmitFailuresKeepPriorEffects(t *testing.T) {
	stages := []string{"id", "event", "causes", "page", "group", "validate", "args", "click", "name", "commandvalue", "new", "command"}
	for index, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewButtonPostBackFixture(t)
			f.causes, f.failAt = true, stage
			if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err != f.failure {
				t.Fatalf("error=%v", err)
			}
			linkDesktopAssertButtonPostBackTrace(t, f.trace, stages[:index+1])
			if f.clicks != map[bool]int{false: 0, true: 1}[index >= 7] || f.commands != map[bool]int{false: 0, true: 1}[stage == "command"] {
				t.Fatalf("clicks=%d commands=%d", f.clicks, f.commands)
			}
		})
	}
}

func TestLinkDesktopButtonPostBackMissingReachedSubmitProvidersRemainPending(t *testing.T) {
	for _, stage := range []string{"id", "event", "causes", "page", "group", "validate", "args", "click", "name", "commandvalue", "new", "command"} {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewButtonPostBackFixture(t)
			f.causes = true
			switch stage {
			case "id":
				p.UniqueID = nil
			case "event":
				p.ValidateEvent = nil
			case "causes":
				p.CausesValidation = nil
			case "page":
				p.Page = nil
			case "group":
				p.ValidationGroup = nil
			case "validate":
				p.ValidatePage = nil
			case "args":
				p.EventArgsEmpty = nil
			case "click":
				p.OnClick = nil
			case "name":
				p.CommandName = nil
			case "commandvalue":
				p.CommandArgument = nil
			case "new":
				p.NewCommandEventArgs = nil
			case "command":
				p.OnCommand = nil
			}
			if err := RaiseLinkDesktopButtonPostBackEvent(p, f.argument); err == nil {
				t.Fatal("missing provider did not remain pending")
			}
		})
	}
}

func TestLinkDesktopButtonPostBackClickCapturesEventsBeforeStaticKey(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	list := f.events
	p.EventClick = func() (any, error) { f.events = new(int); return f.clickKey, nil }
	p.EventItem = func(receiver, key any) (any, error) {
		if receiver != list || key != f.clickKey {
			t.Fatal("event-list receiver was refreshed after static key")
		}
		return f.clickHandler, nil
	}
	if err := OnLinkDesktopButtonClick(p, f.args); err != nil || f.clicks != 1 {
		t.Fatalf("clicks=%d error=%v", f.clicks, err)
	}
}

func TestLinkDesktopButtonPostBackClickNullDelegateStillCasts(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.clickHandler = nil
	p.InvokeClick = nil
	if err := OnLinkDesktopButtonClick(p, f.args); err != nil || f.clicks != 0 || f.bubbles != 0 {
		t.Fatalf("clicks=%d bubbles=%d error=%v", f.clicks, f.bubbles, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"events", "key.click", "item.click", "cast.click"})
}

func TestLinkDesktopButtonPostBackClickWrongDelegateThrowsCast(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.clickHandler = f.commandHandler
	if err := OnLinkDesktopButtonClick(p, f.args); err != f.castFailure || f.clicks != 0 {
		t.Fatalf("clicks=%d error=%v", f.clicks, err)
	}
}

func TestLinkDesktopButtonPostBackClickFailuresStopWithoutBubbling(t *testing.T) {
	stages := []string{"events", "key.click", "item.click", "cast.click", "invoke.click"}
	for index, stage := range stages {
		f, p := linkDesktopNewButtonPostBackFixture(t)
		f.failAt = stage
		if err := OnLinkDesktopButtonClick(p, f.args); err != f.failure || f.bubbles != 0 {
			t.Fatalf("stage=%s bubbles=%d error=%v", stage, f.bubbles, err)
		}
		linkDesktopAssertButtonPostBackTrace(t, f.trace, stages[:index+1])
	}
}

func TestLinkDesktopButtonPostBackCommandNullDelegateStillBubbles(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.commandHandler = nil
	p.InvokeCommand = nil
	if err := OnLinkDesktopButtonCommand(p, f.commandArgs); err != nil || f.commands != 0 || f.bubbles != 1 {
		t.Fatalf("commands=%d bubbles=%d error=%v", f.commands, f.bubbles, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"events", "key.command", "item.command", "cast.command", "bubble"})
}

func TestLinkDesktopButtonPostBackCommandDelegatePrecedesBubble(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	if err := OnLinkDesktopButtonCommand(p, f.commandArgs); err != nil || f.commands != 1 || f.bubbles != 1 {
		t.Fatalf("commands=%d bubbles=%d error=%v", f.commands, f.bubbles, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"events", "key.command", "item.command", "cast.command", "invoke.command", "bubble"})
}

func TestLinkDesktopButtonPostBackCommandThrowingDelegatePreventsBubble(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	f.failAt = "invoke.command"
	if err := OnLinkDesktopButtonCommand(p, f.commandArgs); err != f.failure || f.commands != 1 || f.bubbles != 0 {
		t.Fatalf("commands=%d bubbles=%d error=%v", f.commands, f.bubbles, err)
	}
}

func TestLinkDesktopButtonPostBackCommandFailuresStopAtOriginalBranch(t *testing.T) {
	stages := []string{"events", "key.command", "item.command", "cast.command", "invoke.command", "bubble"}
	for index, stage := range stages {
		f, p := linkDesktopNewButtonPostBackFixture(t)
		f.failAt = stage
		if err := OnLinkDesktopButtonCommand(p, f.commandArgs); err != f.failure {
			t.Fatalf("stage=%s error=%v", stage, err)
		}
		linkDesktopAssertButtonPostBackTrace(t, f.trace, stages[:index+1])
		if f.bubbles != map[bool]int{false: 0, true: 1}[stage == "bubble"] {
			t.Fatalf("stage=%s bubbles=%d", stage, f.bubbles)
		}
	}
}

func TestLinkDesktopButtonPostBackClickAndCommandReadFreshEventsAndKeys(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	if err := OnLinkDesktopButtonClick(p, f.args); err != nil {
		t.Fatal(err)
	}
	f.events = new(int)
	if err := OnLinkDesktopButtonCommand(p, f.commandArgs); err != nil {
		t.Fatal(err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"events", "key.click", "item.click", "cast.click", "invoke.click", "events", "key.command", "item.command", "cast.command", "invoke.command", "bubble"})
}

func TestLinkDesktopButtonPostBackMissingEventProvidersRemainPending(t *testing.T) {
	for _, command := range []bool{false, true} {
		for _, stage := range []string{"events", "key", "item", "cast", "invoke", "bubble"} {
			if !command && stage == "bubble" {
				continue
			}
			f, p := linkDesktopNewButtonPostBackFixture(t)
			switch stage {
			case "events":
				p.Events = nil
			case "key":
				if command {
					p.EventCommand = nil
				} else {
					p.EventClick = nil
				}
			case "item":
				p.EventItem = nil
			case "cast":
				if command {
					p.CastCommandHandler = nil
				} else {
					p.CastClickHandler = nil
				}
			case "invoke":
				if command {
					p.InvokeCommand = nil
				} else {
					p.InvokeClick = nil
				}
			case "bubble":
				p.RaiseBubbleEvent = nil
			}
			var err error
			if command {
				err = OnLinkDesktopButtonCommand(p, f.commandArgs)
			} else {
				err = OnLinkDesktopButtonClick(p, f.args)
			}
			if err == nil {
				t.Fatalf("command=%v stage=%s lost pending error", command, stage)
			}
		}
	}
}

func TestLinkDesktopButtonPostBackCommandPropertiesCastNullAndPreserveUTF16(t *testing.T) {
	for _, property := range []string{"CommandName", "CommandArgument"} {
		for _, value := range []legacy.Text{nil, {}, {0, 0xD800, 0xDFFF}} {
			owner, state := new(int), new(int)
			trace := []string{}
			p := LinkDesktopButtonCommandPropertySteps{
				Control: owner,
				ViewState: func(control any) (any, error) {
					if control != owner {
						t.Fatal("wrong getter owner")
					}
					trace = append(trace, "state")
					return state, nil
				},
				StateItem: func(receiver any, key legacy.Text) (any, error) {
					if receiver != state || key.String() != property {
						t.Fatal("wrong StateBag/key")
					}
					trace = append(trace, "item")
					return value, nil
				},
				CastString: func(object any) (legacy.Text, error) { trace = append(trace, "cast"); return object.(legacy.Text), nil },
			}
			got, err := ReadLinkDesktopButtonCommandProperty(p, property)
			want := value
			if want == nil {
				want = legacy.Text{}
			}
			if err != nil || got == nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("property=%s value=%v result=%v error=%v", property, value, got, err)
			}
			linkDesktopAssertButtonPostBackTrace(t, trace, []string{"state", "item", "cast"})
		}
	}
}

func TestLinkDesktopButtonPostBackCommandPropertyWrongTypeDoesNotDefault(t *testing.T) {
	failure := errors.New("String cast")
	p := LinkDesktopButtonCommandPropertySteps{
		ViewState: func(any) (any, error) { return new(int), nil },
		StateItem: func(any, legacy.Text) (any, error) { return int32(7), nil },
		CastString: func(value any) (legacy.Text, error) {
			if value != int32(7) {
				t.Fatal("wrong cast input")
			}
			return nil, failure
		},
	}
	if got, err := ReadLinkDesktopButtonCommandProperty(p, "CommandName"); got != nil || err != failure {
		t.Fatalf("result=%v error=%v", got, err)
	}
}

func TestLinkDesktopButtonPostBackCommandPropertyFreshViewStateEachInvocation(t *testing.T) {
	first, second := new(int), new(int)
	reads := 0
	p := LinkDesktopButtonCommandPropertySteps{
		ViewState: func(any) (any, error) {
			reads++
			if reads == 1 {
				return first, nil
			}
			return second, nil
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if reads == 1 && state != first || reads == 2 && state != second {
				t.Fatal("cached ViewState")
			}
			return legacy.TextFromString(key.String()), nil
		},
		CastString: func(value any) (legacy.Text, error) { return value.(legacy.Text), nil },
	}
	if _, err := ReadLinkDesktopButtonCommandProperty(p, "CommandName"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLinkDesktopButtonCommandProperty(p, "CommandArgument"); err != nil || reads != 2 {
		t.Fatalf("reads=%d error=%v", reads, err)
	}
}

func TestLinkDesktopButtonPostBackCommandPropertyErrorsAndMissingProviders(t *testing.T) {
	for _, stage := range []string{"state", "item", "cast", "missing.state", "missing.item", "missing.cast", "unknown"} {
		failure := errors.New(stage)
		p := LinkDesktopButtonCommandPropertySteps{
			ViewState: func(any) (any, error) {
				if stage == "state" {
					return nil, failure
				}
				return new(int), nil
			},
			StateItem: func(any, legacy.Text) (any, error) {
				if stage == "item" {
					return nil, failure
				}
				return nil, nil
			},
			CastString: func(any) (legacy.Text, error) {
				if stage == "cast" {
					return nil, failure
				}
				return nil, nil
			},
		}
		property := "CommandArgument"
		switch stage {
		case "missing.state":
			p.ViewState = nil
		case "missing.item":
			p.StateItem = nil
		case "missing.cast":
			p.CastString = nil
		case "unknown":
			property = "Text"
		}
		got, err := ReadLinkDesktopButtonCommandProperty(p, property)
		if got != nil || err == nil {
			t.Fatalf("stage=%s result=%v error=%v", stage, got, err)
		}
		if stage == "state" || stage == "item" || stage == "cast" {
			if err != failure {
				t.Fatal("host error identity lost")
			}
		}
	}
}

func TestLinkDesktopButtonPostBackInterfacePreservesOverrideAndRawArgument(t *testing.T) {
	owner := new(int)
	argument := legacy.Text{0, 0xD800}
	failure := errors.New("derived handler")
	calls := 0
	resolved := func(control any, value legacy.Text) error {
		if control != owner || !reflect.DeepEqual(value, argument) {
			t.Fatal("interface arguments replaced")
		}
		calls++
		return failure
	}
	if err := RaiseLinkDesktopButtonPostBackEventInterface(resolved, owner, argument); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	if err := RaiseLinkDesktopButtonPostBackEventInterface(nil, nil, nil); err == nil {
		t.Fatal("missing virtual handler received automatic base")
	}
}

func TestLinkDesktopButtonPostBackExplicitBaseReadersComposeWholeControlFlow(t *testing.T) {
	f, p := linkDesktopNewButtonPostBackFixture(t)
	p.Control = "template owner"
	p.OnClick = LinkDesktopButtonPostBackBaseClickReader(p)
	p.OnCommand = LinkDesktopButtonPostBackBaseCommandReader(p)
	handler := LinkDesktopButtonPostBackBaseHandler(p)
	if err := RaiseLinkDesktopButtonPostBackEventInterface(handler, f.control, f.argument); err != nil || f.clicks != 1 || f.commands != 1 || f.bubbles != 1 || p.Control != "template owner" {
		t.Fatalf("clicks=%d commands=%d bubbles=%d error=%v", f.clicks, f.commands, f.bubbles, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, f.trace, []string{"id", "event", "causes", "args", "events", "key.click", "item.click", "cast.click", "invoke.click", "name", "commandvalue", "new", "events", "key.command", "item.command", "cast.command", "invoke.command", "bubble"})
}

func TestLinkDesktopButtonPostBackRendererBindingsPreserveOverridesAndFinalBoundary(t *testing.T) {
	owner, page := new(int), new(int)
	text := legacy.TextFromString("group")
	h := LinkDesktopStandardButtonRenderSteps{
		UniqueID: func(control any) (legacy.Text, error) {
			if control != owner {
				t.Fatal("wrong bound owner")
			}
			return text, nil
		},
		Page: func(control any) (any, error) {
			if control != owner {
				t.Fatal("wrong bound owner")
			}
			return page, nil
		},
		Boolean: func(control any, property string) (bool, error) {
			if control != owner || property != "CausesValidation" {
				t.Fatal("wrong Boolean slot")
			}
			return true, nil
		},
		Text: func(control any, property string) (legacy.Text, error) {
			if control != owner || property != "ValidationGroup" {
				t.Fatal("final command getter routed to generic renderer Text")
			}
			return text, nil
		},
	}
	p := LinkDesktopButtonPostBackRenderBindings(LinkDesktopButtonPostBackSteps{}, h)
	if p.CommandName != nil || p.CommandArgument != nil {
		t.Fatal("final command defaults invented")
	}
	if got, _ := p.UniqueID(owner); !reflect.DeepEqual(got, text) {
		t.Fatal("UniqueID binding lost")
	}
	if got, _ := p.Page(owner); got != page {
		t.Fatal("Page binding lost")
	}
	if got, _ := p.CausesValidation(owner); !got {
		t.Fatal("Boolean binding lost")
	}
	text = legacy.TextFromString("fresh group")
	if got, _ := p.ValidationGroup(owner); !reflect.DeepEqual(got, text) {
		t.Fatal("text was cached")
	}
	p.CausesValidation = func(any) (bool, error) { return false, nil }
	p = LinkDesktopButtonPostBackRenderBindings(p, h)
	if got, _ := p.CausesValidation(owner); got {
		t.Fatal("existing virtual provider replaced")
	}
}

func TestLinkDesktopButtonPostBackFinalCommandBindingsUseExactStateGetters(t *testing.T) {
	owner, state := new(int), new(int)
	keys := []string{}
	raw := LinkDesktopButtonCommandPropertySteps{
		Control: "template owner",
		ViewState: func(control any) (any, error) {
			if control != owner {
				t.Fatal("wrong final getter owner")
			}
			return state, nil
		},
		StateItem: func(receiver any, key legacy.Text) (any, error) {
			if receiver != state {
				t.Fatal("wrong state receiver")
			}
			keys = append(keys, key.String())
			return nil, nil
		},
		CastString: func(value any) (legacy.Text, error) {
			if value != nil {
				t.Fatal("wrong null value")
			}
			return nil, nil
		},
	}
	p := LinkDesktopButtonCommandPropertyBindings(LinkDesktopButtonPostBackSteps{}, raw)
	if name, err := p.CommandName(owner); err != nil || name == nil || len(name) != 0 {
		t.Fatalf("name=%v error=%v", name, err)
	}
	if value, err := p.CommandArgument(owner); err != nil || value == nil || len(value) != 0 {
		t.Fatalf("value=%v error=%v", value, err)
	}
	linkDesktopAssertButtonPostBackTrace(t, keys, []string{"CommandName", "CommandArgument"})
	p.CommandName = func(any) (legacy.Text, error) { return legacy.TextFromString("provided exact body"), nil }
	p = LinkDesktopButtonCommandPropertyBindings(p, raw)
	if name, _ := p.CommandName(owner); name.String() != "provided exact body" || raw.Control != "template owner" {
		t.Fatal("explicit final-body provider or template changed")
	}
}
