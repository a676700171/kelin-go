package render

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopTextBoxPostDataFixture struct {
	control, collection, args  *int
	pages                      []*int
	key, previous, posted      legacy.Text
	group, assigned            legacy.Text
	readOnly, auto, registered bool
	causes, textAssigned       bool
	autoControl                any
	pageCalls, changed         int
	trace                      []string
	failAt                     string
	failure, nullFailure       error
}

func (f *linkDesktopTextBoxPostDataFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewTextBoxPostDataFixture(t *testing.T) (*linkDesktopTextBoxPostDataFixture, LinkDesktopTextBoxPostDataSteps) {
	t.Helper()
	f := &linkDesktopTextBoxPostDataFixture{
		control: new(int), collection: new(int), args: new(int),
		pages: []*int{new(int), new(int), new(int)},
		key:   legacy.TextFromString("form$box"), previous: legacy.TextFromString("old"),
		posted: legacy.TextFromString("new"), group: legacy.TextFromString("group"),
		failure: errors.New("host failure"), nullFailure: errors.New("instance receiver null"),
	}
	owner := func(control any) {
		t.Helper()
		if control != f.control {
			t.Fatal("wrong control owner")
		}
	}
	p := LinkDesktopTextBoxPostDataSteps{
		Control: f.control,
		ValidateEvent: func(control any, key legacy.Text) error {
			owner(control)
			if !reflect.DeepEqual(key, f.key) {
				t.Fatal("ValidateEvent did not receive postDataKey")
			}
			return f.hit("event")
		},
		Text: func(control any) (legacy.Text, error) { owner(control); return f.previous, f.hit("text") },
		CollectionItem: func(collection any, key legacy.Text) (legacy.Text, error) {
			if collection != f.collection || !reflect.DeepEqual(key, f.key) {
				t.Fatal("wrong original collection/key")
			}
			return f.posted, f.hit("item")
		},
		ReadOnly: func(control any) (bool, error) { owner(control); return f.readOnly, f.hit("readonly") },
		StringEquals: func(receiver, other legacy.Text, comparison int32) (bool, error) {
			if comparison != 4 {
				t.Fatal("comparison is not Ordinal")
			}
			if err := f.hit("equals"); err != nil {
				return false, err
			}
			if receiver == nil {
				return false, f.nullFailure
			}
			return other != nil && slices.Equal(receiver, other), nil
		},
		SetText: func(control any, value legacy.Text) error {
			owner(control)
			f.assigned, f.textAssigned = value, true
			return f.hit("set")
		},
		AutoPostBack: func(control any) (bool, error) { owner(control); return f.auto, f.hit("auto") },
		Page: func(control any) (any, error) {
			owner(control)
			index := f.pageCalls
			f.pageCalls++
			if index >= len(f.pages) {
				t.Fatal("extra Page call")
			}
			page := f.pages[index]
			if page == nil {
				return nil, f.hit("page")
			}
			return page, f.hit("page")
		},
		IsEventControlRegistered: func(page any) (bool, error) {
			if page != f.pages[0] {
				t.Fatal("registration did not use first Page")
			}
			return f.registered, f.hit("registered")
		},
		SetAutoPostBackControl: func(page, control any) error {
			owner(control)
			if page != f.pages[1] {
				t.Fatal("setter did not use fresh second Page")
			}
			f.autoControl = control
			return f.hit("setauto")
		},
		CausesValidation: func(control any) (bool, error) { owner(control); return f.causes, f.hit("causes") },
		ValidationGroup:  func(control any) (legacy.Text, error) { owner(control); return f.group, f.hit("group") },
		ValidatePage: func(page any, group legacy.Text) error {
			if page != f.pages[2] || !reflect.DeepEqual(group, f.group) {
				t.Fatal("Validate did not receive third Page/original group")
			}
			return f.hit("validate")
		},
		EventArgsEmpty: func() (any, error) { return f.args, f.hit("args") },
		OnTextChanged: func(control, args any) error {
			owner(control)
			if args != f.args {
				t.Fatal("OnTextChanged did not receive EventArgs.Empty")
			}
			f.changed++
			return f.hit("changed")
		},
	}
	return f, p
}

func linkDesktopAssertTextBoxPostDataTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v, want %v", got, want)
	}
}

func TestLinkDesktopTextBoxPostDataChangedLoadOrder(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if err != nil || !changed || !f.textAssigned || !reflect.DeepEqual(f.assigned, f.posted) {
		t.Fatalf("changed=%v assigned=%v error=%v", changed, f.assigned, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"event", "text", "item", "readonly", "equals", "set"})
}

func TestLinkDesktopTextBoxPostDataReadOnlyStillValidatesAndReads(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.readOnly = true
	p.StringEquals, p.SetText = nil, nil
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if err != nil || changed || f.textAssigned {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"event", "text", "item", "readonly"})
}

func TestLinkDesktopTextBoxPostDataUnchangedDoesNotResolveSetter(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.posted = slices.Clone(f.previous)
	p.SetText = nil
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if err != nil || changed || f.textAssigned {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"event", "text", "item", "readonly", "equals"})
}

func TestLinkDesktopTextBoxPostDataNullPostedDiffersFromEmptyReceiver(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.previous, f.posted = legacy.Text{}, nil
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if err != nil || !changed || !f.textAssigned || f.assigned != nil {
		t.Fatalf("changed=%v assigned=%v error=%v", changed, f.assigned, err)
	}
}

func TestLinkDesktopTextBoxPostDataNullReceiverReachesInstanceEquals(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.previous, f.posted = nil, nil
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if changed || err != f.nullFailure || f.textAssigned {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
}

func TestLinkDesktopTextBoxPostDataOrdinalRawUTF16(t *testing.T) {
	for _, pair := range [][2]legacy.Text{
		{{'A'}, {'a'}}, {{0xD800}, {0xD801}}, {{0}, {}}, {{0x00E9}, {'e', 0x0301}},
	} {
		f, p := linkDesktopNewTextBoxPostDataFixture(t)
		f.previous, f.posted = pair[0], pair[1]
		changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
		if err != nil || !changed || !reflect.DeepEqual(f.assigned, pair[1]) {
			t.Fatalf("pair=%v changed=%v assigned=%v error=%v", pair, changed, f.assigned, err)
		}
	}
}

func TestLinkDesktopTextBoxPostDataCapturesTextAndPostedBeforeReadOnly(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	previous, posted := f.previous, f.posted
	p.ReadOnly = func(any) (bool, error) {
		f.previous, f.posted = legacy.TextFromString("late"), legacy.TextFromString("late")
		return false, nil
	}
	p.StringEquals = func(receiver, other legacy.Text, comparison int32) (bool, error) {
		if !reflect.DeepEqual(receiver, previous) || !reflect.DeepEqual(other, posted) || comparison != 4 {
			t.Fatal("local strings were re-read")
		}
		return false, nil
	}
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if err != nil || !changed || !reflect.DeepEqual(f.assigned, posted) {
		t.Fatalf("changed=%v assigned=%v error=%v", changed, f.assigned, err)
	}
}

func TestLinkDesktopTextBoxPostDataLoadFailuresStopAtExactStage(t *testing.T) {
	stages := []string{"event", "text", "item", "readonly", "equals", "set"}
	for index, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewTextBoxPostDataFixture(t)
			f.failAt = stage
			changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
			if changed || err != f.failure || f.textAssigned != (stage == "set") {
				t.Fatalf("changed=%v assigned=%v error=%v", changed, f.textAssigned, err)
			}
			linkDesktopAssertTextBoxPostDataTrace(t, f.trace, stages[:index+1])
		})
	}
}

func TestLinkDesktopTextBoxPostDataReadOnlyCollectionErrorNotSkipped(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.readOnly, f.failAt = true, "item"
	changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
	if changed || err != f.failure {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"event", "text", "item"})
}

func TestLinkDesktopTextBoxPostDataNoAutoStillRaisesTextChanged(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	p.Page, p.IsEventControlRegistered, p.SetAutoPostBackControl = nil, nil, nil
	p.CausesValidation, p.ValidationGroup, p.ValidatePage = nil, nil, nil
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != nil || f.changed != 1 {
		t.Fatalf("changed=%d error=%v", f.changed, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"auto", "args", "changed"})
}

func TestLinkDesktopTextBoxPostDataRegisteredEventSkipsAutoAssignmentAndValidate(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.auto, f.registered, f.causes = true, true, true
	p.SetAutoPostBackControl, p.CausesValidation, p.ValidationGroup, p.ValidatePage = nil, nil, nil, nil
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != nil || f.changed != 1 || f.autoControl != nil || f.pageCalls != 1 {
		t.Fatalf("changed=%d pages=%d auto=%v error=%v", f.changed, f.pageCalls, f.autoControl, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"auto", "page", "registered", "args", "changed"})
}

func TestLinkDesktopTextBoxPostDataAutoWithoutValidationOrder(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.auto = true
	p.ValidationGroup, p.ValidatePage = nil, nil
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != nil || f.changed != 1 || f.autoControl != f.control || f.pageCalls != 2 {
		t.Fatalf("changed=%d pages=%d auto=%v error=%v", f.changed, f.pageCalls, f.autoControl, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"auto", "page", "registered", "page", "setauto", "causes", "args", "changed"})
}

func TestLinkDesktopTextBoxPostDataFullAutoValidationFreshPageOrder(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.auto, f.causes = true, true
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != nil || f.changed != 1 || f.autoControl != f.control || f.pageCalls != 3 {
		t.Fatalf("changed=%d pages=%d error=%v", f.changed, f.pageCalls, err)
	}
	linkDesktopAssertTextBoxPostDataTrace(t, f.trace, []string{"auto", "page", "registered", "page", "setauto", "causes", "page", "group", "validate", "args", "changed"})
}

func TestLinkDesktopTextBoxPostDataThirdPageCapturedBeforeValidationGroup(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.auto, f.causes = true, true
	third := f.pages[2]
	p.ValidationGroup = func(any) (legacy.Text, error) {
		if f.pageCalls != 3 {
			t.Fatal("group evaluated before Page")
		}
		f.pages[2] = new(int)
		return nil, nil
	}
	p.ValidatePage = func(page any, group legacy.Text) error {
		if page != third || group != nil {
			t.Fatal("Validate receiver/group were replaced")
		}
		return nil
	}
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != nil || f.changed != 1 {
		t.Fatalf("changed=%d error=%v", f.changed, err)
	}
}

func TestLinkDesktopTextBoxPostDataFreshNullPageReachesRegisteredHost(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	f.auto, f.pages[0] = true, nil
	p.IsEventControlRegistered = func(page any) (bool, error) {
		if page != nil {
			t.Fatal("null Page was fabricated")
		}
		return false, f.nullFailure
	}
	if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != f.nullFailure || f.autoControl != nil || f.changed != 0 || f.pageCalls != 1 {
		t.Fatalf("changed=%d pages=%d error=%v", f.changed, f.pageCalls, err)
	}
}

func TestLinkDesktopTextBoxPostDataChangedFailuresRetainPriorEffects(t *testing.T) {
	stages := []string{"auto", "registered", "setauto", "causes", "group", "validate", "args", "changed"}
	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewTextBoxPostDataFixture(t)
			f.auto, f.causes, f.failAt = true, true, stage
			err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p)
			if err != f.failure || f.trace[len(f.trace)-1] != stage {
				t.Fatalf("trace=%v error=%v", f.trace, err)
			}
			assigned := stage != "auto" && stage != "registered"
			if (f.autoControl != nil) != assigned || f.changed != map[bool]int{false: 0, true: 1}[stage == "changed"] {
				t.Fatalf("auto=%v changed=%d", f.autoControl, f.changed)
			}
		})
	}
}

func TestLinkDesktopTextBoxPostDataEachPageFailureStopsAtCall(t *testing.T) {
	for failCall := 1; failCall <= 3; failCall++ {
		f, p := linkDesktopNewTextBoxPostDataFixture(t)
		f.auto, f.causes = true, true
		readPage := p.Page
		p.Page = func(control any) (any, error) {
			page, err := readPage(control)
			if f.pageCalls == failCall {
				return nil, f.failure
			}
			return page, err
		}
		if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err != f.failure || f.pageCalls != failCall || f.changed != 0 {
			t.Fatalf("call=%d pages=%d changed=%d error=%v", failCall, f.pageCalls, f.changed, err)
		}
		if (f.autoControl != nil) != (failCall == 3) {
			t.Fatal("AutoPostBack assignment rolled back or occurred early")
		}
	}
}

func TestLinkDesktopTextBoxPostDataMissingLoadProvidersArePending(t *testing.T) {
	for _, stage := range []string{"event", "text", "item", "readonly", "equals", "set"} {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewTextBoxPostDataFixture(t)
			switch stage {
			case "event":
				p.ValidateEvent = nil
			case "text":
				p.Text = nil
			case "item":
				p.CollectionItem = nil
			case "readonly":
				p.ReadOnly = nil
			case "equals":
				p.StringEquals = nil
			case "set":
				p.SetText = nil
			}
			changed, err := LoadLinkDesktopTextBoxPostData(p, f.key, f.collection)
			if changed || err == nil || f.textAssigned {
				t.Fatalf("changed=%v assigned=%v error=%v", changed, f.textAssigned, err)
			}
		})
	}
}

func TestLinkDesktopTextBoxPostDataMissingChangedProvidersArePending(t *testing.T) {
	for _, stage := range []string{"auto", "page", "registered", "setauto", "causes", "group", "validate", "args", "changed"} {
		t.Run(stage, func(t *testing.T) {
			f, p := linkDesktopNewTextBoxPostDataFixture(t)
			f.auto, f.causes = true, true
			switch stage {
			case "auto":
				p.AutoPostBack = nil
			case "page":
				p.Page = nil
			case "registered":
				p.IsEventControlRegistered = nil
			case "setauto":
				p.SetAutoPostBackControl = nil
			case "causes":
				p.CausesValidation = nil
			case "group":
				p.ValidationGroup = nil
			case "validate":
				p.ValidatePage = nil
			case "args":
				p.EventArgsEmpty = nil
			case "changed":
				p.OnTextChanged = nil
			}
			if err := RaiseLinkDesktopTextBoxPostDataChangedEvent(p); err == nil || f.changed != 0 {
				t.Fatalf("changed=%d error=%v", f.changed, err)
			}
		})
	}
}

func TestLinkDesktopTextBoxPostDataInterfaceDispatchPreservesArgumentsAndOverrides(t *testing.T) {
	control, collection := new(int), new(int)
	key := legacy.Text{0xD800, 0}
	loads, raises := 0, 0
	failure := errors.New("derived")
	slots := LinkDesktopTextBoxPostDataSlots{
		LoadPostData: func(c any, k legacy.Text, values any) (bool, error) {
			if c != control || values != collection || !reflect.DeepEqual(k, key) {
				t.Fatal("interface arguments changed")
			}
			loads++
			return true, failure
		},
		RaisePostDataChangedEvent: func(c any) error {
			if c != control {
				t.Fatal("interface control changed")
			}
			raises++
			return failure
		},
	}
	changed, err := LoadLinkDesktopTextBoxPostDataInterface(slots, control, key, collection)
	if !changed || err != failure || loads != 1 {
		t.Fatalf("changed=%v loads=%d error=%v", changed, loads, err)
	}
	if err := RaiseLinkDesktopTextBoxPostDataChangedEventInterface(slots, control); err != failure || raises != 1 {
		t.Fatalf("raises=%d error=%v", raises, err)
	}
}

func TestLinkDesktopTextBoxPostDataUnresolvedInterfaceDoesNotInventBase(t *testing.T) {
	slots := LinkDesktopTextBoxPostDataSlots{}
	if changed, err := LoadLinkDesktopTextBoxPostDataInterface(slots, nil, nil, nil); changed || err == nil {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	if err := RaiseLinkDesktopTextBoxPostDataChangedEventInterface(slots, nil); err == nil {
		t.Fatal("unresolved changed slot did not remain pending")
	}
}

func TestLinkDesktopTextBoxPostDataExplicitBaseSlotsUseCallOwner(t *testing.T) {
	f, p := linkDesktopNewTextBoxPostDataFixture(t)
	p.Control = "template"
	slots := LinkDesktopTextBoxPostDataBaseSlots(p)
	if changed, err := LoadLinkDesktopTextBoxPostDataInterface(slots, f.control, f.key, f.collection); err != nil || !changed {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	if err := RaiseLinkDesktopTextBoxPostDataChangedEventInterface(slots, f.control); err != nil || f.changed != 1 || p.Control != "template" {
		t.Fatalf("changed=%d template=%v error=%v", f.changed, p.Control, err)
	}
}

func TestLinkDesktopTextBoxPostDataRendererBindingIsFreshAndPreservesOverrides(t *testing.T) {
	control := new(int)
	value := legacy.TextFromString("first")
	truth := false
	reads := []string{}
	h := LinkDesktopStandardTextBoxRenderSteps{
		Text: func(c any, property string) (legacy.Text, error) {
			if c != control {
				t.Fatal("wrong renderer owner")
			}
			reads = append(reads, property)
			return value, nil
		},
		Boolean: func(c any, property string) (bool, error) {
			if c != control {
				t.Fatal("wrong renderer owner")
			}
			reads = append(reads, property)
			return truth, nil
		},
	}
	p := LinkDesktopTextBoxPostDataRenderBindings(LinkDesktopTextBoxPostDataSteps{}, h)
	if got, _ := p.Text(control); !reflect.DeepEqual(got, value) {
		t.Fatal("first value lost")
	}
	value, truth = legacy.TextFromString("second"), true
	if got, _ := p.ValidationGroup(control); !reflect.DeepEqual(got, value) {
		t.Fatal("fresh value lost")
	}
	for _, read := range []func(any) (bool, error){p.ReadOnly, p.AutoPostBack, p.CausesValidation} {
		if got, err := read(control); err != nil || !got {
			t.Fatalf("value=%v error=%v", got, err)
		}
	}
	linkDesktopAssertTextBoxPostDataTrace(t, reads, []string{"Text", "ValidationGroup", "ReadOnly", "AutoPostBack", "CausesValidation"})
	override := func(any) (bool, error) { return false, nil }
	p.ReadOnly = override
	p = LinkDesktopTextBoxPostDataRenderBindings(p, h)
	if got, _ := p.ReadOnly(control); got {
		t.Fatal("explicit override replaced")
	}
	missing := LinkDesktopTextBoxPostDataRenderBindings(LinkDesktopTextBoxPostDataSteps{}, LinkDesktopStandardTextBoxRenderSteps{})
	if missing.Page != nil || missing.Text != nil || missing.ReadOnly != nil || missing.ValidationGroup != nil || missing.AutoPostBack != nil || missing.CausesValidation != nil {
		t.Fatal("unresolved renderer defaults invented")
	}
}
