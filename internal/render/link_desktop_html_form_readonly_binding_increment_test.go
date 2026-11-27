package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestDesktopFormReadonlyBindingIncrementMethodAndActionNullDefaults(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)
	method, err := read("control", "Method")
	if err != nil || method.String() != "post" {
		t.Fatal(method, err)
	}
	action, err := read("control", "Action")
	if err != nil || action == nil || len(action) != 0 {
		t.Fatal(action, err)
	}
	if !reflect.DeepEqual(f.h.trace, []string{"attributes", "item:method", "attributes", "item:action"}) {
		t.Fatal(f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementEmptyValuesDoNotBecomeDefaults(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["method"], f.attributes["action"] = legacy.Text{}, legacy.Text{}
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)
	for _, property := range []string{"Method", "Action"} {
		value, err := read("control", property)
		if err != nil || value == nil || len(value) != 0 {
			t.Fatal(property, value, err)
		}
	}
}

func TestDesktopFormReadonlyBindingIncrementNonvirtualGettersDoNotUseTextFallback(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, func(any, string) (legacy.Text, error) {
		t.Fatal("used a virtual/unknown text provider for a nonvirtual getter")
		return nil, nil
	})
	for _, property := range []string{"Method", "DefaultButton", "Action"} {
		if _, err := read("control", property); err != nil {
			t.Fatal(property, err)
		}
	}
}

func TestDesktopFormReadonlyBindingIncrementOriginalNameCallsFreshVirtualUniqueID(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)
	first, err := read("control", "Name")
	if err != nil {
		t.Fatal(err)
	}
	second, err := read("control", "Name")
	if err != nil || first.String() != "uid1" || second.String() != "uid2" || !reflect.DeepEqual(f.h.trace, []string{"unique:1", "unique:2"}) {
		t.Fatal(first, second, err, f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementExplicitNameSlotHasPriority(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	failure := errors.New("derived Name")
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, func(control any) (legacy.Text, error) {
		if control != "actual-control" {
			t.Fatal(control)
		}
		return legacy.TextFromString("derived"), failure
	}, func(any, string) (legacy.Text, error) { t.Fatal("previous Name used"); return nil, nil })
	value, err := read("actual-control", "Name")
	if err != failure || value.String() != "derived" || len(f.h.trace) != 0 {
		t.Fatal(value, err, f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementExistingNameAndUnknownProviderRetained(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	var properties []string
	read := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, func(control any, property string) (legacy.Text, error) {
		if control != "actual-control" {
			t.Fatal(control)
		}
		properties = append(properties, property)
		return legacy.TextFromString(property), nil
	})
	for _, property := range []string{"Name", "Other"} {
		value, err := read("actual-control", property)
		if err != nil || value.String() != property {
			t.Fatal(value, err)
		}
	}
	if !reflect.DeepEqual(properties, []string{"Name", "Other"}) || len(f.h.trace) != 0 {
		t.Fatal(properties, f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementUnknownPropertyIsPendingNotEmpty(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	value, err := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)("control", "Other")
	if value != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.h.trace) != 0 {
		t.Fatal(value, err, f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementDefaultButtonPreservesFreshSecondField(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	reads := 0
	f.p.DefaultButtonField = func(control any) (legacy.Text, error) {
		if control != "actual-control" {
			t.Fatal(control)
		}
		reads++
		if reads == 1 {
			return legacy.TextFromString("nonnull"), nil
		}
		return nil, nil
	}
	value, err := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)("actual-control", "DefaultButton")
	if err != nil || value != nil || reads != 2 {
		t.Fatal(value, err, reads)
	}
}

func TestDesktopFormReadonlyBindingIncrementGetterErrorDoesNotNormalizeReturnedValue(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	failure := errors.New("attribute item")
	f.p.AttributeItem = func(any, legacy.Text) (legacy.Text, error) { return legacy.TextFromString("discarded"), failure }
	value, err := LinkDesktopHtmlFormReadonlyTextReader(f.p, nil, nil)("control", "Method")
	if value != nil || err != failure {
		t.Fatal(value, err)
	}
}

func TestDesktopFormReadonlyBindingIncrementActionReaderExplicitShortCircuit(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["action"] = legacy.Text{0xd800, '&', 0xdc00}
	value, err := LinkDesktopHtmlFormActionAttributeReader(f.p)("control")
	if err != nil || !reflect.DeepEqual(value, f.attributes["action"]) || f.contextReads != 0 || f.responseReads != 0 || !reflect.DeepEqual(f.h.trace, []string{"attributes", "item:action", "null-or-empty", "ignore-action"}) {
		t.Fatal(value, err, f.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementActionReaderKeepsFallbackContextSequence(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	value, err := LinkDesktopHtmlFormActionAttributeReader(f.p)("control")
	if err != nil || value.String() != "addUser.aspx?siteid=1" || f.contextReads != 5 || f.workerReads != 2 || f.requestReads != 2 {
		t.Fatal(value, err, f.contextReads, f.workerReads, f.requestReads)
	}
}

func TestDesktopFormReadonlyBindingIncrementStepsUseRenderHostAndShareOnlyMissingDependencies(t *testing.T) {
	a := desktopHtmlFormAttrsIncrementFixtureNew()
	a.p.Text, a.p.GetActionAttribute = nil, nil
	a.attributes["action"] = legacy.TextFromString("/original")
	action := LinkDesktopHtmlFormActionSteps{
		Host:                      LinkDesktopHtmlHeadFormRenderSteps{Attributes: func(any) (any, error) { t.Fatal("stale action Host"); return nil, nil }},
		IgnoreFormActionAttribute: func() (bool, error) { return false, nil },
	}
	steps := LinkDesktopHtmlFormReadonlyRenderSteps(a.p, action, nil)
	method, err := steps.Text("control", "Method")
	if err != nil || method.String() != "post" {
		t.Fatal(method, err)
	}
	value, err := steps.GetActionAttribute("control")
	if err != nil || value.String() != "/original" || a.attributeReads != 2 || a.p.Text != nil || a.p.GetActionAttribute != nil || action.AttributeItem != nil || action.StringIsNullOrEmpty != nil {
		t.Fatal(value, err, a.attributeReads)
	}
}

func TestDesktopFormReadonlyBindingIncrementStepsPreserveExplicitActionDependencies(t *testing.T) {
	a := desktopHtmlFormAttrsIncrementFixtureNew()
	a.p.Text, a.p.GetActionAttribute = nil, nil
	a.p.AttributeItem = func(any, legacy.Text) (legacy.Text, error) { t.Fatal("overrode explicit action item"); return nil, nil }
	a.p.StringIsNullOrEmpty = func(legacy.Text) (bool, error) {
		t.Fatal("overrode explicit action string provider")
		return false, nil
	}
	action := LinkDesktopHtmlFormActionSteps{
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString("explicit"), nil
		},
		StringIsNullOrEmpty:       func(value legacy.Text) (bool, error) { return false, nil },
		IgnoreFormActionAttribute: func() (bool, error) { return false, nil },
	}
	steps := LinkDesktopHtmlFormReadonlyRenderSteps(a.p, action, nil)
	value, err := steps.GetActionAttribute("control")
	if err != nil || value.String() != "explicit" {
		t.Fatal(value, err)
	}
}

func TestDesktopFormReadonlyBindingIncrementStepsPreserveExistingActionBinding(t *testing.T) {
	a := desktopHtmlFormAttrsIncrementFixtureNew()
	failure := errors.New("host original action")
	a.p.GetActionAttribute = func(control any) (legacy.Text, error) {
		if control != "actual-control" {
			t.Fatal(control)
		}
		return nil, failure
	}
	steps := LinkDesktopHtmlFormReadonlyRenderSteps(a.p, LinkDesktopHtmlFormActionSteps{}, nil)
	if value, err := steps.GetActionAttribute("actual-control"); value != nil || err != failure {
		t.Fatal(value, err)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualFormOriginalNameAndMethod(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	a.attributes["action"] = legacy.TextFromString("/<&\"")
	action := LinkDesktopHtmlFormActionSteps{IgnoreFormActionAttribute: func() (bool, error) { return false, nil }}
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, action, nil)("control", f.w.w)
	want := "<form name=\"form1\" method=\"post\" action=\"/&lt;&amp;&quot;\">body</form>"
	if err != nil || f.w.output.String() != want || f.uniqueReads != 3 || a.p.Text != nil || a.p.GetActionAttribute != nil || action.Host.Control != nil {
		t.Fatal(err, f.w.output.String(), f.uniqueReads)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualFormExplicitVirtualNameKeepsNonvirtualMethod(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.GetActionAttribute = nil
	a.attributes["method"], a.attributes["action"] = legacy.Text{}, legacy.TextFromString("/same")
	action := LinkDesktopHtmlFormActionSteps{IgnoreFormActionAttribute: func() (bool, error) { return false, nil }}
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, action, func(control any) (legacy.Text, error) {
		if control != "control" {
			t.Fatal(control)
		}
		return legacy.TextFromString("virtual-name"), nil
	})("control", f.w.w)
	want := "<form name=\"virtual-name\" method=\"\" action=\"/same\">body</form>"
	if err != nil || f.w.output.String() != want || f.uniqueReads != 2 {
		t.Fatal(err, f.w.output.String(), f.uniqueReads)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualFormFallbackUsesSameContextOwner(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	action := desktopHtmlFormActionIncrementFixtureNew()
	f.p.Context = action.p.Host.Context
	action.p.Host.Context = func(any) (any, error) { t.Fatal("stale action Context"); return nil, nil }
	action.p.AttributeItem = nil
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, action.p, nil)("control", f.w.w)
	want := "<form name=\"form1\" method=\"post\" action=\"addUser.aspx?siteid=1\">body</form>"
	if err != nil || f.w.output.String() != want || action.contextReads != 5 || action.workerReads != 2 || action.requestReads != 2 {
		t.Fatal(err, f.w.output.String(), action.contextReads, action.h.trace)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualFormActionFailureKeepsMethodRemoval(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	failure := errors.New("action property lookup")
	raw := a.p.AttributeItem
	a.p.AttributeItem = func(attributes any, key legacy.Text) (legacy.Text, error) {
		if key.String() == "action" {
			return legacy.TextFromString("discarded"), failure
		}
		return raw(attributes, key)
	}
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, LinkDesktopHtmlFormActionSteps{}, nil)("control", f.w.w)
	if err != failure || f.w.output.String() != "<form name=\"form1\" method=\"post\"" || !reflect.DeepEqual(a.removed, []legacy.Text{legacy.TextFromString("name"), legacy.TextFromString("method")}) || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), a.removed)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualFormNameErrorKeepsTagWithoutRemoval(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	failure := errors.New("virtual Name")
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, LinkDesktopHtmlFormActionSteps{}, func(any) (legacy.Text, error) { return nil, failure })("control", f.w.w)
	if err != failure || f.w.output.String() != "<form" || len(a.removed) != 0 || f.idReads != 0 {
		t.Fatal(err, f.w.output.String(), a.removed)
	}
}

func TestDesktopFormReadonlyBindingIncrementMissingDefaultButtonFieldRemainsPending(t *testing.T) {
	a := desktopHtmlFormAttrsIncrementFixtureNew()
	a.p.Text = nil
	steps := LinkDesktopHtmlFormReadonlyRenderSteps(a.p, LinkDesktopHtmlFormActionSteps{}, nil)
	value, err := steps.Text("control", "DefaultButton")
	if value != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(value, err)
	}
}

func TestDesktopFormReadonlyBindingIncrementActualDefaultButtonReadsRawFieldFourTimes(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	a.attributes["action"] = legacy.TextFromString("/same")
	a.major["W3CDomVersion"] = 1
	reads, registrations := 0, 0
	action := LinkDesktopHtmlFormActionSteps{
		IgnoreFormActionAttribute: func() (bool, error) { return false, nil },
		DefaultButtonField: func(control any) (legacy.Text, error) {
			if control != "control" {
				t.Fatal(control)
			}
			reads++
			return legacy.TextFromString("button"), nil
		},
	}
	f.p.ClientScript = func(page any) (any, error) {
		if page != "page" {
			t.Fatal(page)
		}
		return "client", nil
	}
	a.p.RegisterDefaultButtonScript = func(client, button, writer any, useAddAttribute bool) error {
		if client != "client" || button != "button" || writer != f.w.w || useAddAttribute {
			t.Fatal(client, button, writer, useAddAttribute)
		}
		registrations++
		return nil
	}
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, action, nil)("control", f.w.w)
	if err != nil || reads != 4 || registrations != 1 || a.findReads != 1 || f.w.output.String() != "<form name=\"form1\" method=\"post\" action=\"/same\">body</form>" {
		t.Fatal(err, reads, registrations, a.findReads, f.w.output.String())
	}
}

func TestDesktopFormReadonlyBindingIncrementDerivedAttributeSlotDoesNotForceGetters(t *testing.T) {
	f := desktopHtmlContainerPipelineIncrementActual(t, "form")
	calls := 0
	f.p.RenderAttributes = func(control, writer any) error {
		if control != "control" || writer != f.w.w {
			t.Fatal(control, writer)
		}
		calls++
		return nil
	}
	err := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, LinkDesktopHtmlFormAttributesSteps{}, LinkDesktopHtmlFormActionSteps{}, nil)("control", f.w.w)
	if err != nil || calls != 1 || f.w.output.String() != "<form>body</form>" || f.idReads != 0 {
		t.Fatal(err, calls, f.w.output.String())
	}
}

func TestDesktopFormReadonlyBindingIncrementRepeatedRenderRebindsCurrentAction(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.Text, a.p.GetActionAttribute = nil, nil
	action := LinkDesktopHtmlFormActionSteps{IgnoreFormActionAttribute: func() (bool, error) { return false, nil }}
	render := LinkDesktopHtmlFormReadonlyBaseRenderer(f.p, a.p, action, nil)
	a.attributes["action"] = legacy.TextFromString("/first")
	if err := render("control", f.w.w); err != nil {
		t.Fatal(err)
	}
	a.attributes["action"] = legacy.TextFromString("/second")
	if err := render("control", f.w.w); err != nil {
		t.Fatal(err)
	}
	want := "<form name=\"form1\" method=\"post\" action=\"/first\">body</form><form name=\"form1\" method=\"post\" action=\"/second\">body</form>"
	if f.w.output.String() != want || f.uniqueReads != 6 {
		t.Fatal(f.w.output.String(), f.uniqueReads)
	}
}
