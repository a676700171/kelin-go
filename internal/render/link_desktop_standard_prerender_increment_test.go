package render

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// These services are explicit fixtures, not actual Page/Type/event/CLR proofs.
type linkDesktopStandardPreRenderFixture struct {
	control, event, validators any
	pages                      []any
	reads                      int
	trace, registrations       []string
	registeredPages            []any
	validatorPage              any
	group, url                 legacy.Text
	enabled, auto, save        bool
	causes, submit             bool
	count                      int32
	failAt                     string
	failure                    error
}

func (f *linkDesktopStandardPreRenderFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewStandardPreRenderFixture(t *testing.T) (*linkDesktopStandardPreRenderFixture, LinkDesktopStandardPreRenderSteps) {
	t.Helper()
	f := &linkDesktopStandardPreRenderFixture{control: &struct{ id int }{1}, event: &struct{ id int }{2}, validators: &struct{ id int }{3}, enabled: true, auto: true, causes: true, group: legacy.Text{'g'}, url: legacy.Text{}, failure: errors.New("synthetic pre-render error")}
	for i := 0; i < 3; i++ {
		f.pages = append(f.pages, &struct{ id int }{100 + i})
	}
	owner := func(control any) {
		if control != f.control {
			t.Fatal("actual control changed")
		}
	}
	register := func(stage string) func(any) error {
		return func(page any) error {
			if err := f.hit(stage); err != nil {
				return err
			}
			if page == nil {
				return f.failure
			}
			f.registrations = append(f.registrations, stage)
			f.registeredPages = append(f.registeredPages, page)
			return nil
		}
	}
	p := LinkDesktopStandardPreRenderSteps{
		Control: f.control, Event: f.event,
		BaseOnPreRender: func(control, event any) error {
			owner(control)
			if event != f.event {
				t.Fatal("EventArgs changed")
			}
			return f.hit("base")
		},
		Page: func(control any) (any, error) {
			owner(control)
			f.reads++
			if err := f.hit(fmt.Sprintf("page.%d", f.reads)); err != nil {
				return nil, err
			}
			if f.reads > len(f.pages) {
				t.Fatal("extra Page read")
			}
			return f.pages[f.reads-1], nil
		},
		IsEnabled:         func(control any) (bool, error) { owner(control); return f.enabled, f.hit("enabled") },
		SaveTextViewState: func(control any) (bool, error) { owner(control); return f.save, f.hit("save") },
		AutoPostBack:      func(control any) (bool, error) { owner(control); return f.auto, f.hit("auto") },
		CausesValidation:  func(control any) (bool, error) { owner(control); return f.causes, f.hit("causes") },
		ValidationGroup:   func(control any) (legacy.Text, error) { owner(control); return f.group, f.hit("group") },
		GetValidators: func(page any, group legacy.Text) (any, error) {
			if err := f.hit("validators"); err != nil {
				return nil, err
			}
			if page == nil {
				return nil, f.failure
			}
			if !reflect.DeepEqual(group, f.group) {
				t.Fatal("raw group changed")
			}
			f.validatorPage = page
			return f.validators, nil
		},
		ValidatorCount: func(validators any) (int32, error) {
			if validators != f.validators {
				t.Fatal("validators object changed")
			}
			return f.count, f.hit("count")
		},
		PostBackURL: func(control any) (legacy.Text, error) { owner(control); return f.url, f.hit("url") },
		StringIsNullOrEmpty: func(value legacy.Text) (bool, error) {
			if !reflect.DeepEqual(value, f.url) {
				t.Fatal("raw URL changed")
			}
			return len(value) == 0, f.hit("nullOrEmpty")
		},
		UseSubmitBehavior:      func(control any) (bool, error) { owner(control); return f.submit, f.hit("submit") },
		RegisterEnabledControl: func(page, control any) error { owner(control); return register("enabledControl")(page) },
		RegisterWebFormsScript: register("webforms"), RegisterPostBackScript: register("postback"), RegisterFocusScript: register("focus"),
	}
	return f, p
}

func linkDesktopStandardPreRenderTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopTextBoxPreRenderCapturedPageAndOriginalRegistrationOrder(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	if err := PreRenderLinkDesktopTextBox(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"base", "page.1", "enabled", "save", "enabledControl", "auto", "webforms", "postback", "focus"})
	if f.reads != 1 || !reflect.DeepEqual(f.registeredPages, []any{f.pages[0], f.pages[0], f.pages[0], f.pages[0]}) {
		t.Fatal("TextBox Page was reread")
	}
}

func TestLinkDesktopTextBoxPreRenderSaveTrueSkipsEnabledRegistration(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.save = true
	p.RegisterEnabledControl = nil
	if err := PreRenderLinkDesktopTextBox(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, f.registrations, []string{"webforms", "postback", "focus"})
}

func TestLinkDesktopTextBoxPreRenderNoAutoStillRegistersEnabled(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.auto = false
	p.RegisterWebFormsScript = nil
	if err := PreRenderLinkDesktopTextBox(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"base", "page.1", "enabled", "save", "enabledControl", "auto"})
}

func TestLinkDesktopStandardPreRenderBaseNullPageDisabledGates(t *testing.T) {
	for _, run := range []func(LinkDesktopStandardPreRenderSteps) error{PreRenderLinkDesktopTextBox, PreRenderLinkDesktopButton} {
		for _, stage := range []string{"base", "null", "disabled"} {
			f, p := linkDesktopNewStandardPreRenderFixture(t)
			var want []string
			var expected error
			switch stage {
			case "base":
				f.failAt, expected, want = "base", f.failure, []string{"base"}
			case "null":
				f.pages[0], want = nil, []string{"base", "page.1"}
			case "disabled":
				f.enabled, want = false, []string{"base", "page.1", "enabled"}
			}
			if err := run(p); err != expected {
				t.Fatalf("stage=%s err=%v", stage, err)
			}
			linkDesktopStandardPreRenderTrace(t, f.trace, want)
		}
	}
}

func TestLinkDesktopTextBoxPreRenderFailurePrefixesRetainEarlierRegistrations(t *testing.T) {
	stages := []string{"base", "page.1", "enabled", "save", "enabledControl", "auto", "webforms", "postback", "focus"}
	for i, stage := range stages {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		f.failAt = stage
		if err := PreRenderLinkDesktopTextBox(p); err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopStandardPreRenderTrace(t, f.trace, stages[:i+1])
		var want []string
		for _, earlier := range stages[:i] {
			if earlier == "enabledControl" || earlier == "webforms" || earlier == "postback" {
				want = append(want, earlier)
			}
		}
		linkDesktopStandardPreRenderTrace(t, f.registrations, want)
	}
}

func TestLinkDesktopTextBoxPreRenderKeepsCapturedPageAfterGetterSideEffects(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	captured := f.pages[0]
	original := p.SaveTextViewState
	p.SaveTextViewState = func(control any) (bool, error) { f.pages[0] = nil; return original(control) }
	if err := PreRenderLinkDesktopTextBox(p); err != nil || f.reads != 1 {
		t.Fatalf("reads=%d err=%v", f.reads, err)
	}
	for _, page := range f.registeredPages {
		if page != captured {
			t.Fatal("captured Page replaced")
		}
	}
}

func TestLinkDesktopButtonPreRenderPositiveValidatorsSkipUrlAndSubmit(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.count = 1
	p.PostBackURL, p.UseSubmitBehavior = nil, nil
	if err := PreRenderLinkDesktopButton(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"base", "page.1", "enabled", "causes", "page.2", "group", "validators", "count", "page.3", "webforms"})
	if f.validatorPage != f.pages[1] || !reflect.DeepEqual(f.registeredPages, []any{f.pages[2]}) {
		t.Fatal("Button Page results cached")
	}
}

func TestLinkDesktopButtonPreRenderNoCausesSkipsValidatorServices(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.causes, f.submit = false, true
	p.GetValidators, p.ValidatorCount, p.ValidationGroup = nil, nil, nil
	if err := PreRenderLinkDesktopButton(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"base", "page.1", "enabled", "causes", "url", "nullOrEmpty", "submit"})
}

func TestLinkDesktopButtonPreRenderNonpositiveCountUsesPostBackTail(t *testing.T) {
	for _, count := range []int32{0, -1, -2147483648} {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		f.count = count
		if err := PreRenderLinkDesktopButton(p); err != nil {
			t.Fatal(err)
		}
		linkDesktopStandardPreRenderTrace(t, f.registrations, []string{"postback"})
		if f.registeredPages[0] != f.pages[2] {
			t.Fatal("postback Page not freshly read")
		}
	}
}

func TestLinkDesktopButtonPreRenderNonemptyUrlRegistersOnlyWebForms(t *testing.T) {
	for _, url := range []legacy.Text{{' '}, {0xD800, 0}, {'/'}} {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		f.causes, f.url = false, url
		p.UseSubmitBehavior, p.RegisterPostBackScript = nil, nil
		if err := PreRenderLinkDesktopButton(p); err != nil {
			t.Fatal(err)
		}
		linkDesktopStandardPreRenderTrace(t, f.registrations, []string{"webforms"})
	}
}

func TestLinkDesktopButtonPreRenderNullEmptyUrlAndSubmitTrueNeedNoScript(t *testing.T) {
	for _, url := range []legacy.Text{nil, {}} {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		f.causes, f.url, f.submit = false, url, true
		p.RegisterPostBackScript = nil
		if err := PreRenderLinkDesktopButton(p); err != nil || len(f.registrations) != 0 {
			t.Fatalf("registrations=%v err=%v", f.registrations, err)
		}
	}
}

func TestLinkDesktopButtonPreRenderGroupFailurePrecedesNullPageInvocation(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.pages[1], f.failAt = nil, "group"
	if err := PreRenderLinkDesktopButton(p); err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"base", "page.1", "enabled", "causes", "page.2", "group"})
}

func TestLinkDesktopButtonPreRenderPostBackFailurePrefixes(t *testing.T) {
	stages := []string{"base", "page.1", "enabled", "causes", "page.2", "group", "validators", "count", "url", "nullOrEmpty", "submit", "page.3", "postback"}
	for i, stage := range stages {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		f.failAt = stage
		if err := PreRenderLinkDesktopButton(p); err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopStandardPreRenderTrace(t, f.trace, stages[:i+1])
		if len(f.registrations) != 0 {
			t.Fatal("failed tail committed a registration")
		}
	}
}

type linkDesktopTextSaveFixture struct {
	control, events, key, kind, framework, handler any
	mode                                           int32
	enabled, visible, readOnly                     bool
	trace                                          []string
	failAt                                         string
	failure                                        error
}

func linkDesktopNewTextSaveFixture(t *testing.T) (*linkDesktopTextSaveFixture, LinkDesktopTextBoxSaveStateSteps) {
	t.Helper()
	typeObject := &struct{ id int }{100}
	f := &linkDesktopTextSaveFixture{control: &struct{ id int }{1}, events: &struct{ id int }{2}, key: &struct{ id int }{3}, kind: typeObject, framework: typeObject, enabled: true, visible: true, failure: errors.New("synthetic SaveText failure")}
	hit := func(stage string) error {
		f.trace = append(f.trace, stage)
		if f.failAt == stage {
			return f.failure
		}
		return nil
	}
	owner := func(control any) {
		if control != f.control {
			t.Fatal("SaveText control changed")
		}
	}
	p := LinkDesktopTextBoxSaveStateSteps{
		Control:      f.control,
		TextMode:     func(control any) (int32, error) { owner(control); return f.mode, hit("mode") },
		Events:       func(control any) (any, error) { owner(control); return f.events, hit("events") },
		EventTextKey: func() (any, error) { return f.key, hit("key") },
		EventItem: func(events, key any) (any, error) {
			if events != f.events || key != f.key {
				t.Fatal("actual event lookup changed")
			}
			return f.handler, hit("eventItem")
		},
		IsEnabled:      func(control any) (bool, error) { owner(control); return f.enabled, hit("enabled") },
		Visible:        func(control any) (bool, error) { owner(control); return f.visible, hit("visible") },
		ReadOnly:       func(control any) (bool, error) { owner(control); return f.readOnly, hit("readOnly") },
		RuntimeType:    func(control any) (any, error) { owner(control); return f.kind, hit("type") },
		TextBoxType:    func() (any, error) { return f.framework, hit("framework") },
		ReferenceEqual: func(left, right any) (bool, error) { return left == right, hit("reference") },
	}
	return f, p
}

func TestLinkDesktopTextBoxSaveStatePasswordSkipsEventsRegardlessOfHandler(t *testing.T) {
	f, p := linkDesktopNewTextSaveFixture(t)
	f.mode, f.handler = 2, "not a delegate"
	p.Events = nil
	save, err := ReadLinkDesktopTextBoxSaveTextViewState(p)
	if err != nil || save {
		t.Fatalf("save=%v err=%v", save, err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"mode"})
}

func TestLinkDesktopTextBoxSaveStateHandlerIsOnlyNullTested(t *testing.T) {
	f, p := linkDesktopNewTextSaveFixture(t)
	f.handler = "not a delegate"
	p.IsEnabled = nil
	save, err := ReadLinkDesktopTextBoxSaveTextViewState(p)
	if err != nil || !save {
		t.Fatalf("save=%v err=%v", save, err)
	}
	linkDesktopStandardPreRenderTrace(t, f.trace, []string{"mode", "events", "key", "eventItem"})
}

func TestLinkDesktopTextBoxSaveStateDisabledInvisibleReadonlyShortCircuits(t *testing.T) {
	for _, stage := range []string{"enabled", "visible", "readOnly"} {
		f, p := linkDesktopNewTextSaveFixture(t)
		want := []string{"mode", "events", "key", "eventItem", "enabled"}
		switch stage {
		case "enabled":
			f.enabled = false
		case "visible":
			f.visible = false
			want = append(want, "visible")
		case "readOnly":
			f.readOnly = true
			want = append(want, "visible", "readOnly")
		}
		p.RuntimeType = nil
		save, err := ReadLinkDesktopTextBoxSaveTextViewState(p)
		if err != nil || !save {
			t.Fatalf("stage=%s save=%v err=%v", stage, save, err)
		}
		linkDesktopStandardPreRenderTrace(t, f.trace, want)
	}
}

func TestLinkDesktopTextBoxSaveStateExactTypeFalseDerivedTypeTrue(t *testing.T) {
	for _, derived := range []bool{false, true} {
		f, p := linkDesktopNewTextSaveFixture(t)
		if derived {
			f.kind = &struct{ id int }{100}
		}
		save, err := ReadLinkDesktopTextBoxSaveTextViewState(p)
		if err != nil || save != derived {
			t.Fatalf("derived=%v save=%v err=%v", derived, save, err)
		}
		linkDesktopStandardPreRenderTrace(t, f.trace, []string{"mode", "events", "key", "eventItem", "enabled", "visible", "readOnly", "type", "framework", "reference"})
	}
}

func TestLinkDesktopTextBoxSaveStateOtherModeValuesAreNotClamped(t *testing.T) {
	for _, mode := range []int32{-2147483648, -1, 0, 1, 3, 2147483647} {
		f, p := linkDesktopNewTextSaveFixture(t)
		f.mode = mode
		save, err := ReadLinkDesktopTextBoxSaveTextViewState(p)
		if err != nil || save || len(f.trace) != 10 {
			t.Fatalf("mode=%d save=%v trace=%v err=%v", mode, save, f.trace, err)
		}
	}
}

func TestLinkDesktopTextBoxSaveStateFailuresPreserveOriginalPrefix(t *testing.T) {
	stages := []string{"mode", "events", "key", "eventItem", "enabled", "visible", "readOnly", "type", "framework", "reference"}
	for i, stage := range stages {
		f, p := linkDesktopNewTextSaveFixture(t)
		f.failAt = stage
		if _, err := ReadLinkDesktopTextBoxSaveTextViewState(p); err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopStandardPreRenderTrace(t, f.trace, stages[:i+1])
	}
}

func TestLinkDesktopTextBoxPreRenderSaveBindingUsesPrivateBodyAndCurrentOwner(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.auto = false
	s, state := linkDesktopNewTextSaveFixture(t)
	s.control = f.control
	state.Control = &struct{ id int }{999}
	s.mode = 2
	p.SaveTextViewState = nil
	p = LinkDesktopTextBoxPreRenderSaveStateBinding(p, state)
	if err := PreRenderLinkDesktopTextBox(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopStandardPreRenderTrace(t, s.trace, []string{"mode"})
	linkDesktopStandardPreRenderTrace(t, f.registrations, []string{"enabledControl"})
}

func TestLinkDesktopTextBoxPreRenderSaveBindingPreservesProvidedHost(t *testing.T) {
	f, p := linkDesktopNewStandardPreRenderFixture(t)
	f.save, f.auto = true, false
	p = LinkDesktopTextBoxPreRenderSaveStateBinding(p, LinkDesktopTextBoxSaveStateSteps{})
	if err := PreRenderLinkDesktopTextBox(p); err != nil || len(f.registrations) != 0 {
		t.Fatalf("registrations=%v err=%v", f.registrations, err)
	}
}

func TestLinkDesktopTextBoxSaveStateMissingExecutedHostsRemainPending(t *testing.T) {
	for _, stage := range []string{"mode", "events", "key", "eventItem", "enabled", "visible", "readOnly", "type", "framework", "reference"} {
		_, p := linkDesktopNewTextSaveFixture(t)
		switch stage {
		case "mode":
			p.TextMode = nil
		case "events":
			p.Events = nil
		case "key":
			p.EventTextKey = nil
		case "eventItem":
			p.EventItem = nil
		case "enabled":
			p.IsEnabled = nil
		case "visible":
			p.Visible = nil
		case "readOnly":
			p.ReadOnly = nil
		case "type":
			p.RuntimeType = nil
		case "framework":
			p.TextBoxType = nil
		case "reference":
			p.ReferenceEqual = nil
		}
		if _, err := ReadLinkDesktopTextBoxSaveTextViewState(p); err == nil {
			t.Fatalf("stage=%s accepted", stage)
		}
	}
}

func TestLinkDesktopStandardPreRenderMissingExecutedHostsRemainPending(t *testing.T) {
	for _, stage := range []string{"base", "page", "enabled", "save", "auto", "enabledControl", "focus", "causes", "group", "validators", "count", "url", "nullOrEmpty", "submit", "webforms", "postback"} {
		f, p := linkDesktopNewStandardPreRenderFixture(t)
		run := PreRenderLinkDesktopTextBox
		switch stage {
		case "base":
			p.BaseOnPreRender = nil
		case "page":
			p.Page = nil
		case "enabled":
			p.IsEnabled = nil
		case "save":
			p.SaveTextViewState = nil
		case "auto":
			p.AutoPostBack = nil
		case "enabledControl":
			p.RegisterEnabledControl = nil
		case "focus":
			p.RegisterFocusScript = nil
		case "causes":
			run, p.CausesValidation = PreRenderLinkDesktopButton, nil
		case "group":
			run, p.ValidationGroup = PreRenderLinkDesktopButton, nil
		case "validators":
			run, p.GetValidators = PreRenderLinkDesktopButton, nil
		case "count":
			run, p.ValidatorCount = PreRenderLinkDesktopButton, nil
		case "url":
			run, p.PostBackURL = PreRenderLinkDesktopButton, nil
		case "nullOrEmpty":
			run, p.StringIsNullOrEmpty = PreRenderLinkDesktopButton, nil
		case "submit":
			run, p.UseSubmitBehavior = PreRenderLinkDesktopButton, nil
		case "webforms":
			run, f.count, p.RegisterWebFormsScript = PreRenderLinkDesktopButton, 1, nil
		case "postback":
			run, p.RegisterPostBackScript = PreRenderLinkDesktopButton, nil
		}
		if err := run(p); err == nil {
			t.Fatalf("stage=%s accepted", stage)
		}
	}
}
