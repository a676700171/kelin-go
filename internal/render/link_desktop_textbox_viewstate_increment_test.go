package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// State/dirty/save/exception behavior here is a declared fixture,not a CLR
// StateBag/WebControl save/native result or production state serialization.
type linkDesktopTextBoxSaveBagFixture struct {
	text, other           legacy.Text
	textDirty, otherDirty bool
}

type linkDesktopTextBoxSaveOwnerFixture struct {
	state *linkDesktopTextBoxSaveBagFixture
}

type linkDesktopTextBoxDerivedSaveFixture struct {
	owner          *linkDesktopTextBoxSaveOwnerFixture
	trace          []string
	save           bool
	failAt         string
	failure        error
	payload        any
	dirtyCalls     int
	lastDirtyState any
}

func (f *linkDesktopTextBoxDerivedSaveFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewTextBoxDerivedSaveFixture(t *testing.T) (*linkDesktopTextBoxDerivedSaveFixture, LinkDesktopTextBoxViewStateSteps) {
	t.Helper()
	f := &linkDesktopTextBoxDerivedSaveFixture{owner: &linkDesktopTextBoxSaveOwnerFixture{&linkDesktopTextBoxSaveBagFixture{text: legacy.Text{'T'}, other: legacy.Text{'X'}, textDirty: true, otherDirty: true}}, payload: &struct{ id int }{100}, failure: errors.New("synthetic derived save failure")}
	owner := func(control any) {
		if control != f.owner {
			t.Fatal("actual TextBox owner changed")
		}
	}
	p := LinkDesktopTextBoxViewStateSteps{
		Control:           f.owner,
		SaveTextViewState: func(control any) (bool, error) { owner(control); return f.save, f.hit("predicate") },
		ViewState:         func(control any) (any, error) { owner(control); return f.owner.state, f.hit("state") },
		SetItemDirty: func(state any, key legacy.Text, dirty bool) error {
			if err := f.hit("dirty"); err != nil {
				return err
			}
			if !reflect.DeepEqual(key, legacy.Text{'T', 'e', 'x', 't'}) || dirty {
				t.Fatal("wrong state key/dirty flag")
			}
			bag, ok := state.(*linkDesktopTextBoxSaveBagFixture)
			if !ok || bag == nil {
				return f.failure
			}
			bag.textDirty = false
			f.dirtyCalls++
			f.lastDirtyState = state
			return nil
		},
		BaseSave: func(control any) (any, error) { owner(control); return f.payload, f.hit("base") },
	}
	return f, p
}

func linkDesktopTextBoxDerivedSaveTrace(t *testing.T, f *linkDesktopTextBoxDerivedSaveFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("trace=%v want=%v", f.trace, want)
	}
}

func TestLinkDesktopTextBoxDerivedSaveFalseCleansOnlyTextBeforeBase(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	payload, err := SaveLinkDesktopTextBoxViewState(p)
	if err != nil || payload != f.payload || f.owner.state.textDirty || !f.owner.state.otherDirty || !reflect.DeepEqual(f.owner.state.text, legacy.Text{'T'}) {
		t.Fatalf("payload=%v state=%+v err=%v", payload, f.owner.state, err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "state", "dirty", "base")
}

func TestLinkDesktopTextBoxDerivedSaveTrueSkipsStateAndDirty(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	f.save = true
	p.ViewState, p.SetItemDirty = nil, nil
	payload, err := SaveLinkDesktopTextBoxViewState(p)
	if err != nil || payload != f.payload || !f.owner.state.textDirty {
		t.Fatalf("payload=%v err=%v", payload, err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "base")
}

func TestLinkDesktopTextBoxDerivedSaveRepeatedFalseStillCallsDirtySetter(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	for i := 0; i < 2; i++ {
		if _, err := SaveLinkDesktopTextBoxViewState(p); err != nil {
			t.Fatal(err)
		}
	}
	if f.dirtyCalls != 2 {
		t.Fatal("already-clean Text shortcut added")
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "state", "dirty", "base", "predicate", "state", "dirty", "base")
}

func TestLinkDesktopTextBoxDerivedSaveFailurePrefixes(t *testing.T) {
	stages := []string{"predicate", "state", "dirty", "base"}
	for i, stage := range stages {
		f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
		f.failAt = stage
		if _, err := SaveLinkDesktopTextBoxViewState(p); err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopTextBoxDerivedSaveTrace(t, f, stages[:i+1]...)
		if f.owner.state.textDirty != (stage != "base") {
			t.Fatalf("stage=%s preceding dirty state rolled back/advanced", stage)
		}
	}
}

func TestLinkDesktopTextBoxDerivedSaveDirtyHostPartialFailureIsNotRolledBack(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	original := p.SetItemDirty
	p.SetItemDirty = func(state any, key legacy.Text, dirty bool) error {
		if err := original(state, key, dirty); err != nil {
			return err
		}
		return f.failure
	}
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != f.failure || f.owner.state.textDirty {
		t.Fatalf("textDirty=%v err=%v", f.owner.state.textDirty, err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "state", "dirty")
}

func TestLinkDesktopTextBoxDerivedSaveNullStateReachesCallvirtSetter(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	f.owner.state = nil
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "state", "dirty")
}

func TestLinkDesktopTextBoxDerivedSaveSetterUsesCapturedStateBaseUsesOwner(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	captured := f.owner.state
	replacement := &linkDesktopTextBoxSaveBagFixture{textDirty: true}
	p.ViewState = func(control any) (any, error) {
		if control != f.owner {
			t.Fatal("ViewState owner changed")
		}
		f.owner.state = replacement
		return captured, f.hit("state")
	}
	original := p.BaseSave
	p.BaseSave = func(control any) (any, error) {
		if f.owner.state != replacement || !replacement.textDirty || captured.textDirty {
			t.Fatal("base state incorrectly captured or setter target switched")
		}
		return original(control)
	}
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != nil || f.lastDirtyState != captured {
		t.Fatal(err)
	}
}

func TestLinkDesktopTextBoxDerivedSaveReturnsExactBasePayloadWithoutWrapper(t *testing.T) {
	for _, payload := range []any{nil, &struct{ id int }{1}, "base payload"} {
		f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
		f.payload = payload
		got, err := SaveLinkDesktopTextBoxViewState(p)
		if err != nil || got != payload {
			t.Fatalf("got=%v want=%v err=%v", got, payload, err)
		}
	}
}

func TestLinkDesktopTextBoxDerivedSaveTrueBaseFailureDoesNotCleanText(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	f.save, f.failAt = true, "base"
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != f.failure || !f.owner.state.textDirty {
		t.Fatalf("err=%v", err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "base")
}

func TestLinkDesktopTextBoxDerivedSavePrivateBindingUsesCurrentControl(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	p.SaveTextViewState = nil
	state := LinkDesktopTextBoxSaveStateSteps{
		Control: &struct{ id int }{999},
		TextMode: func(control any) (int32, error) {
			if control != f.owner {
				t.Fatal("template private-helper owner captured")
			}
			return 2, f.hit("mode")
		},
	}
	p = LinkDesktopTextBoxViewStateSaveBinding(p, state)
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != nil || f.owner.state.textDirty {
		t.Fatalf("err=%v", err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "mode", "state", "dirty", "base")
}

func TestLinkDesktopTextBoxDerivedSavePrivateBindingPreservesSuppliedHost(t *testing.T) {
	f, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
	f.save = true
	p = LinkDesktopTextBoxViewStateSaveBinding(p, LinkDesktopTextBoxSaveStateSteps{})
	if _, err := SaveLinkDesktopTextBoxViewState(p); err != nil {
		t.Fatal(err)
	}
	linkDesktopTextBoxDerivedSaveTrace(t, f, "predicate", "base")
}

func TestLinkDesktopTextBoxDerivedSaveMissingExecutedHostsStayPending(t *testing.T) {
	for _, stage := range []string{"predicate", "state", "dirty", "base"} {
		_, p := linkDesktopNewTextBoxDerivedSaveFixture(t)
		switch stage {
		case "predicate":
			p.SaveTextViewState = nil
		case "state":
			p.ViewState = nil
		case "dirty":
			p.SetItemDirty = nil
		case "base":
			p.BaseSave = nil
		}
		if _, err := SaveLinkDesktopTextBoxViewState(p); err == nil {
			t.Fatalf("stage=%s silently accepted", stage)
		}
	}
}
