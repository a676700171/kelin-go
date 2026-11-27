package render

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// These Page/validator/registration/exception services are declared fixtures.
// They do not qualify real Page registration, browser JS or HTTP state.
type linkDesktopListPreRenderFixture struct {
	control, event, validators any
	pages                      []any
	pageReads                  int
	trace                      []string
	failAt                     string
	failure                    error
	enabled, auto, causes      bool
	save                       bool
	count                      int32
	group, lastGroup           legacy.Text
	validatorPage              any
	registrations              []string
	registeredPages            []any
}

func (f *linkDesktopListPreRenderFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewListPreRenderFixture(t *testing.T) (*linkDesktopListPreRenderFixture, LinkDesktopListControlPreRenderSteps) {
	t.Helper()
	f := &linkDesktopListPreRenderFixture{
		control: &struct{ id int }{100}, event: &struct{ id int }{200}, validators: &struct{ id int }{300},
		failure: errors.New("synthetic pre-render failure"), enabled: true, auto: true, causes: true,
		count: 1, group: legacy.Text{'g'},
	}
	for i := 0; i < 6; i++ {
		f.pages = append(f.pages, &struct{ id int }{i})
	}
	checkControl := func(control any) {
		if control != f.control {
			t.Fatal("actual control lost")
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
	p := LinkDesktopListControlPreRenderSteps{
		Control: f.control, Event: f.event,
		BaseOnPreRender: func(control, event any) error {
			checkControl(control)
			if event != f.event {
				t.Fatal("original EventArgs lost")
			}
			return f.hit("base")
		},
		Page: func(control any) (any, error) {
			checkControl(control)
			f.pageReads++
			if err := f.hit(fmt.Sprintf("page.%d", f.pageReads)); err != nil {
				return nil, err
			}
			if f.pageReads > len(f.pages) {
				t.Fatal("unexpected extra Page read")
			}
			return f.pages[f.pageReads-1], nil
		},
		IsEnabled: func(control any) (bool, error) {
			checkControl(control)
			return f.enabled, f.hit("enabled")
		},
		AutoPostBack: func(control any) (bool, error) {
			checkControl(control)
			return f.auto, f.hit("auto")
		},
		CausesValidation: func(control any) (bool, error) {
			checkControl(control)
			return f.causes, f.hit("causes")
		},
		ValidationGroup: func(control any) (legacy.Text, error) {
			checkControl(control)
			return f.group, f.hit("group")
		},
		GetValidators: func(page any, group legacy.Text) (any, error) {
			if err := f.hit("validators"); err != nil {
				return nil, err
			}
			if page == nil {
				return nil, f.failure
			}
			f.validatorPage, f.lastGroup = page, group
			return f.validators, nil
		},
		ValidatorCount: func(validators any) (int32, error) {
			if validators != f.validators {
				t.Fatal("validator collection changed")
			}
			return f.count, f.hit("count")
		},
		RegisterPostBackScript: register("postback"),
		RegisterFocusScript:    register("focus"),
		RegisterWebFormsScript: register("webforms"),
		SaveSelectedIndicesViewState: func(control any) (bool, error) {
			checkControl(control)
			return f.save, f.hit("save")
		},
		RegisterEnabledControl: func(page, control any) error {
			checkControl(control)
			return register("enabledControl")(page)
		},
	}
	return f, p
}

func linkDesktopListPreRenderTrace(t *testing.T, f *linkDesktopListPreRenderFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("trace=%v want=%v", f.trace, want)
	}
}

func TestLinkDesktopListControlPreRenderOriginalOrderAndFreshPages(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "page.2", "postback", "page.3", "focus", "causes", "page.4", "group", "validators", "count", "page.5", "webforms", "save", "page.6", "enabledControl")
	if f.validatorPage != f.pages[3] || !reflect.DeepEqual(f.registeredPages, []any{f.pages[1], f.pages[2], f.pages[4], f.pages[5]}) {
		t.Fatal("Page getter results cached/reordered")
	}
}

func TestLinkDesktopListControlPreRenderBaseFailureStopsEverything(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.failAt = "base"
	if err := PreRenderLinkDesktopListControl(p); err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListPreRenderTrace(t, f, "base")
}

func TestLinkDesktopListControlPreRenderNullPageAfterBaseSkipsEnabled(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.pages[0] = nil
	p.IsEnabled = nil
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1")
}

func TestLinkDesktopListControlPreRenderDisabledSkipsAutoAndSave(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.enabled = false
	p.AutoPostBack, p.SaveSelectedIndicesViewState = nil, nil
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled")
}

func TestLinkDesktopListControlPreRenderNoAutoStillRegistersEnabled(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.auto = false
	p.CausesValidation, p.RegisterPostBackScript = nil, nil
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "save", "page.2", "enabledControl")
}

func TestLinkDesktopListControlPreRenderNoAutoSaveTrueHasNoRegistration(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.auto, f.save = false, true
	if err := PreRenderLinkDesktopListControl(p); err != nil || len(f.registrations) != 0 {
		t.Fatalf("registrations=%v err=%v", f.registrations, err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "save")
}

func TestLinkDesktopListControlPreRenderNoCausesSkipsValidators(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.causes = false
	p.GetValidators, p.ValidationGroup, p.ValidatorCount = nil, nil, nil
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "page.2", "postback", "page.3", "focus", "causes", "save", "page.4", "enabledControl")
}

func TestLinkDesktopListControlPreRenderNonpositiveValidatorCountSkipsWebForms(t *testing.T) {
	for _, count := range []int32{0, -1, -2147483648} {
		f, p := linkDesktopNewListPreRenderFixture(t)
		f.count = count
		p.RegisterWebFormsScript = nil
		if err := PreRenderLinkDesktopListControl(p); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(f.registrations, []string{"postback", "focus", "enabledControl"}) || f.pageReads != 5 {
			t.Fatalf("count=%d registrations=%v reads=%d", count, f.registrations, f.pageReads)
		}
	}
}

func TestLinkDesktopListControlPreRenderPositiveValidatorCountRegistersWebForms(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.count, f.save = 2147483647, true
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.registrations, []string{"postback", "focus", "webforms"}) || f.pageReads != 5 {
		t.Fatalf("registrations=%v reads=%d", f.registrations, f.pageReads)
	}
}

func TestLinkDesktopListControlPreRenderRawAndNullValidationGroups(t *testing.T) {
	for _, group := range []legacy.Text{nil, {}, {0xD800, 0, 'g'}} {
		f, p := linkDesktopNewListPreRenderFixture(t)
		f.group = group
		if err := PreRenderLinkDesktopListControl(p); err != nil || !reflect.DeepEqual(f.lastGroup, group) {
			t.Fatalf("group=%v got=%v err=%v", group, f.lastGroup, err)
		}
	}
}

func TestLinkDesktopListControlPreRenderLaterNullPageReachesCallvirtHost(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.pages[1] = nil
	if err := PreRenderLinkDesktopListControl(p); err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "page.2", "postback")
}

func TestLinkDesktopListControlPreRenderGroupReadBeforeNullValidatorPageFailure(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.pages[3], f.failAt = nil, "group"
	if err := PreRenderLinkDesktopListControl(p); err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "page.2", "postback", "page.3", "focus", "causes", "page.4", "group")
}

func TestLinkDesktopListControlPreRenderFailurePrefixesAndCommittedRegistrations(t *testing.T) {
	stages := []string{"base", "page.1", "enabled", "auto", "page.2", "postback", "page.3", "focus", "causes", "page.4", "group", "validators", "count", "page.5", "webforms", "save", "page.6", "enabledControl"}
	for i, stage := range stages {
		f, p := linkDesktopNewListPreRenderFixture(t)
		f.failAt = stage
		if err := PreRenderLinkDesktopListControl(p); err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopListPreRenderTrace(t, f, stages[:i+1]...)
		var want []string
		for _, earlier := range stages[:i] {
			if earlier == "postback" || earlier == "focus" || earlier == "webforms" {
				want = append(want, earlier)
			}
		}
		if !reflect.DeepEqual(f.registrations, want) {
			t.Fatalf("stage=%s retained=%v want=%v", stage, f.registrations, want)
		}
	}
}

func TestLinkDesktopListControlPreRenderBaseSideEffectControlsLaterEnabledGate(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	original := p.BaseOnPreRender
	p.BaseOnPreRender = func(control, event any) error {
		f.enabled = false
		return original(control, event)
	}
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled")
}

func TestLinkDesktopListControlPreRenderScriptSideEffectControlsSaveTail(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	original := p.RegisterWebFormsScript
	p.RegisterWebFormsScript = func(page any) error {
		f.save = true
		return original(page)
	}
	if err := PreRenderLinkDesktopListControl(p); err != nil || f.pageReads != 5 {
		t.Fatalf("reads=%d err=%v", f.pageReads, err)
	}
	if !reflect.DeepEqual(f.registrations, []string{"postback", "focus", "webforms"}) {
		t.Fatal(f.registrations)
	}
}

func TestLinkDesktopListControlPreRenderMissingExecutedHostsStayPending(t *testing.T) {
	for _, stage := range []string{"base", "page", "enabled", "auto", "postback", "focus", "causes", "group", "validators", "count", "webforms", "save", "enabledControl"} {
		_, p := linkDesktopNewListPreRenderFixture(t)
		switch stage {
		case "base":
			p.BaseOnPreRender = nil
		case "page":
			p.Page = nil
		case "enabled":
			p.IsEnabled = nil
		case "auto":
			p.AutoPostBack = nil
		case "postback":
			p.RegisterPostBackScript = nil
		case "focus":
			p.RegisterFocusScript = nil
		case "causes":
			p.CausesValidation = nil
		case "group":
			p.ValidationGroup = nil
		case "validators":
			p.GetValidators = nil
		case "count":
			p.ValidatorCount = nil
		case "webforms":
			p.RegisterWebFormsScript = nil
		case "save":
			p.SaveSelectedIndicesViewState = nil
		case "enabledControl":
			p.RegisterEnabledControl = nil
		}
		if err := PreRenderLinkDesktopListControl(p); err == nil {
			t.Fatalf("missing stage=%s accepted", stage)
		}
	}
}

func TestLinkDesktopListControlPreRenderStateBindingUsesOriginalBodyAndCurrentOwner(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	p.SaveSelectedIndicesViewState = nil
	key := &struct{ id int }{1}
	events := &struct{ id int }{2}
	state := LinkDesktopListControlStateSteps{
		Control: &struct{ id int }{999},
		Events: func(control any) (any, error) {
			if control != f.control {
				t.Fatal("template owner captured")
			}
			return events, f.hit("state.events")
		},
		EventSelectedKey: func() (any, error) { return key, f.hit("state.key") },
		EventItem: func(table, lookup any) (any, error) {
			if table != events || lookup != key {
				t.Fatal("event lookup object lost")
			}
			return &struct{}{}, f.hit("state.event")
		},
		SaveSelectedIndices: func(any) (bool, error) {
			t.Fatal("raw nonvirtual body replaced by unrelated host")
			return false, nil
		},
	}
	p = LinkDesktopListControlPreRenderStateBindings(p, state)
	if err := PreRenderLinkDesktopListControl(p); err != nil || f.pageReads != 5 {
		t.Fatalf("reads=%d err=%v", f.pageReads, err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "page.2", "postback", "page.3", "focus", "causes", "page.4", "group", "validators", "count", "page.5", "webforms", "state.events", "state.key", "state.event")
}

func TestLinkDesktopListControlPreRenderStateBindingPreservesSuppliedHosts(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	f.auto = false
	state := LinkDesktopListControlStateSteps{
		Page:         func(any) (any, error) { t.Fatal("Page host overwritten"); return nil, nil },
		IsEnabled:    func(any) (bool, error) { t.Fatal("IsEnabled host overwritten"); return false, nil },
		AutoPostBack: func(any) (bool, error) { t.Fatal("AutoPostBack host overwritten"); return false, nil },
	}
	p = LinkDesktopListControlPreRenderStateBindings(p, state)
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "save", "page.2", "enabledControl")
}

func TestLinkDesktopListControlPreRenderStateBindingFillsOnlyDeclaredProviders(t *testing.T) {
	f, p := linkDesktopNewListPreRenderFixture(t)
	state := LinkDesktopListControlStateSteps{Page: p.Page, IsEnabled: p.IsEnabled, AutoPostBack: p.AutoPostBack}
	f.auto = false
	p.Page, p.IsEnabled, p.AutoPostBack = nil, nil, nil
	p = LinkDesktopListControlPreRenderStateBindings(p, state)
	if err := PreRenderLinkDesktopListControl(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopListPreRenderTrace(t, f, "base", "page.1", "enabled", "auto", "save", "page.2", "enabledControl")
}

func TestLinkDesktopListControlPreRenderStateBindingMissingServicesAreNotNoops(t *testing.T) {
	_, p := linkDesktopNewListPreRenderFixture(t)
	p.BaseOnPreRender = nil
	p = LinkDesktopListControlPreRenderStateBindings(p, LinkDesktopListControlStateSteps{})
	if err := PreRenderLinkDesktopListControl(p); err == nil {
		t.Fatal("missing base DataBind/lifecycle silently accepted")
	}
}
