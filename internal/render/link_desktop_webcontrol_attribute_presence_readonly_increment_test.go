package render

import (
	"errors"
	"reflect"
	"testing"
)

type desktopAttributePresenceIncrementFixture struct {
	p                 LinkDesktopWebControlAttributePresenceReadonlySteps
	collection, state any
	collectionCount   int32
	stateCount        int32
	trace             []string
	failure           error
	failAt            string
}

func (f *desktopAttributePresenceIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func desktopAttributePresenceIncrementNew(t *testing.T) *desktopAttributePresenceIncrementFixture {
	t.Helper()
	f := &desktopAttributePresenceIncrementFixture{failure: errors.New("synthetic attribute presence failure")}
	f.p = LinkDesktopWebControlAttributePresenceReadonlySteps{
		Control: "control",
		AttributeCollection: func(owner any) (any, error) {
			if owner != "control" {
				t.Fatal(owner)
			}
			return f.collection, f.step("collection")
		},
		AttributeState: func(owner any) (any, error) {
			if owner != "control" {
				t.Fatal(owner)
			}
			return f.state, f.step("state")
		},
		AttributeCount: func(value any) (int32, error) {
			if value != f.collection {
				t.Fatal(value, f.collection)
			}
			return f.collectionCount, f.step("collection-count")
		},
		StateCount: func(value any) (int32, error) {
			if value != f.state {
				t.Fatal(value, f.state)
			}
			return f.stateCount, f.step("state-count")
		},
	}
	return f
}

func TestDesktopAttributePresenceIncrementBothNullSkipCountAndConstruction(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	f.p.AttributeCount, f.p.StateCount = nil, nil
	if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has || err != nil || !reflect.DeepEqual(f.trace, []string{"collection", "state"}) {
		t.Fatal(has, err, f.trace)
	}
}

func TestDesktopAttributePresenceIncrementPositiveCollectionShortCircuitsState(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	f.collection, f.collectionCount, f.p.AttributeState = "coll", 1, nil
	if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); !has || err != nil || !reflect.DeepEqual(f.trace, []string{"collection", "collection", "collection-count"}) {
		t.Fatal(has, err, f.trace)
	}
}

func TestDesktopAttributePresenceIncrementNonpositiveCollectionFallsBackToState(t *testing.T) {
	for _, count := range []int32{-2147483648, -1, 0} {
		f := desktopAttributePresenceIncrementNew(t)
		f.collection, f.collectionCount, f.state, f.stateCount = "coll", count, "state", 2
		if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); !has || err != nil || !reflect.DeepEqual(f.trace, []string{"collection", "collection", "collection-count", "state", "state", "state-count"}) {
			t.Fatal(count, has, err, f.trace)
		}
	}
}

func TestDesktopAttributePresenceIncrementStateCountIsSignedGreaterThanZero(t *testing.T) {
	for _, count := range []int32{-2147483648, -1, 0, 1, 2147483647} {
		f := desktopAttributePresenceIncrementNew(t)
		f.state, f.stateCount = "state", count
		if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has != (count > 0) || err != nil || !reflect.DeepEqual(f.trace, []string{"collection", "state", "state", "state-count"}) {
			t.Fatal(count, has, err, f.trace)
		}
	}
}

func TestDesktopAttributePresenceIncrementFreshCollectionFieldBeforeCount(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	reads := 0
	f.p.AttributeCollection = func(any) (any, error) { reads++; return reads, nil }
	f.p.AttributeCount = func(value any) (int32, error) {
		if value != 2 {
			t.Fatal(value)
		}
		return 1, nil
	}
	if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); !has || err != nil || reads != 2 {
		t.Fatal(has, err, reads)
	}
}

func TestDesktopAttributePresenceIncrementFreshStateFieldBeforeCount(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	reads := 0
	f.p.AttributeState = func(any) (any, error) { reads++; return reads, nil }
	f.p.StateCount = func(value any) (int32, error) {
		if value != 2 {
			t.Fatal(value)
		}
		return 1, nil
	}
	if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); !has || err != nil || reads != 2 {
		t.Fatal(has, err, reads)
	}
}

func TestDesktopAttributePresenceIncrementFieldBecomesNullStillCallsCount(t *testing.T) {
	for _, collectionPath := range []bool{true, false} {
		f := desktopAttributePresenceIncrementNew(t)
		reads := 0
		field := func(any) (any, error) {
			reads++
			if reads == 1 {
				return "first", nil
			}
			return nil, nil
		}
		count := func(value any) (int32, error) {
			if value != nil {
				t.Fatal(value)
			}
			return 0, f.failure
		}
		if collectionPath {
			f.p.AttributeCollection, f.p.AttributeCount = field, count
		} else {
			f.p.AttributeState, f.p.StateCount = field, count
		}
		if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has || err != f.failure || reads != 2 {
			t.Fatal(collectionPath, has, err, reads)
		}
	}
}

func TestDesktopAttributePresenceIncrementOrderedErrorsStopBeforeFallback(t *testing.T) {
	stages := []string{"collection", "collection-count", "state", "state-count"}
	for _, stage := range stages {
		f := desktopAttributePresenceIncrementNew(t)
		f.collection, f.state, f.failAt = "coll", "state", stage
		if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has || err != f.failure || f.trace[len(f.trace)-1] != stage {
			t.Fatal(stage, has, err, f.trace)
		}
	}
}

func TestDesktopAttributePresenceIncrementMissingProvidersArePendingAtRead(t *testing.T) {
	for _, missing := range []string{"collection", "collection-count", "state", "state-count"} {
		f := desktopAttributePresenceIncrementNew(t)
		f.collection, f.state = "coll", "state"
		switch missing {
		case "collection":
			f.p.AttributeCollection = nil
		case "collection-count":
			f.p.AttributeCount = nil
		case "state":
			f.p.AttributeState = nil
		case "state-count":
			f.p.StateCount = nil
		}
		if _, err := ReadLinkDesktopWebControlHasAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(missing, err)
		}
	}
}

func TestDesktopAttributePresenceIncrementRawStateGateDoesNotReadCollectionOrCount(t *testing.T) {
	for _, state := range []any{nil, "empty-but-present"} {
		f := desktopAttributePresenceIncrementNew(t)
		f.state = state
		f.p.AttributeCollection, f.p.AttributeCount, f.p.StateCount = nil, nil, nil
		if has, err := ReadLinkDesktopWebControlHasAttributeState(f.p); has != (state != nil) || err != nil || !reflect.DeepEqual(f.trace, []string{"state"}) {
			t.Fatal(state, has, err, f.trace)
		}
	}
}

func TestDesktopAttributePresenceIncrementStatePresentIsNotHasAttributes(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	f.state, f.stateCount = "state", 0
	if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has || err != nil {
		t.Fatal(has, err)
	}
	if present, err := ReadLinkDesktopWebControlHasAttributeState(f.p); !present || err != nil {
		t.Fatal(present, err)
	}
}

func TestDesktopAttributePresenceIncrementNonvirtualHasAttributesBypassesFallback(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	reader := LinkDesktopWebControlAttributePresenceBooleanReader(f.p, func(any, string) (bool, error) { t.Fatal("virtual HasAttributes fallback"); return true, nil })
	if has, err := reader("control", "HasAttributes"); has || err != nil {
		t.Fatal(has, err)
	}
}

func TestDesktopAttributePresenceIncrementActualOwnerDoesNotMutateTemplate(t *testing.T) {
	seen := []any{}
	p := LinkDesktopWebControlAttributePresenceReadonlySteps{Control: "template", AttributeCollection: func(owner any) (any, error) { seen = append(seen, owner); return nil, nil }, AttributeState: func(owner any) (any, error) { seen = append(seen, owner); return nil, nil }}
	reader := LinkDesktopWebControlAttributePresenceBooleanReader(p, nil)
	if _, err := reader("actual", "HasAttributes"); err != nil || p.Control != "template" || !reflect.DeepEqual(seen, []any{"actual", "actual"}) {
		t.Fatal(err, p.Control, seen)
	}
}

func TestDesktopAttributePresenceIncrementOtherPropertyKeepsFallback(t *testing.T) {
	reader := LinkDesktopWebControlAttributePresenceBooleanReader(LinkDesktopWebControlAttributePresenceReadonlySteps{}, func(owner any, property string) (bool, error) {
		if owner != "actual" || property != "Enabled" {
			t.Fatal(owner, property)
		}
		return true, nil
	})
	if value, err := reader("actual", "Enabled"); !value || err != nil {
		t.Fatal(value, err)
	}
	if _, err := LinkDesktopWebControlAttributePresenceBooleanReader(LinkDesktopWebControlAttributePresenceReadonlySteps{}, nil)(nil, "Enabled"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopAttributePresenceIncrementBindersDoNotMaterializeFields(t *testing.T) {
	f := desktopAttributePresenceIncrementNew(t)
	web := LinkDesktopWebControlAttributePresenceRenderSteps(LinkDesktopWebControlRenderSteps{Control: "template"}, f.p)
	textbox := LinkDesktopTextBoxAttributePresenceRenderSteps(LinkDesktopStandardTextBoxRenderSteps{Control: "template"}, f.p)
	button := LinkDesktopButtonAttributePresenceRenderSteps(LinkDesktopStandardButtonRenderSteps{Control: "template"}, f.p)
	if len(f.trace) != 0 || web.Control != "template" || textbox.Control != "template" || button.Control != "template" {
		t.Fatal(f.trace, web.Control, textbox.Control, button.Control)
	}
	if has, err := web.HasAttributeState("control"); has || err != nil {
		t.Fatal(has, err)
	}
	for _, read := range []func(any, string) (bool, error){web.Boolean, textbox.Boolean, button.Boolean} {
		if has, err := read("control", "HasAttributes"); has || err != nil {
			t.Fatal(has, err)
		}
	}
}

func TestDesktopAttributePresenceIncrementSecondFieldFailureSkipsCount(t *testing.T) {
	for _, collectionPath := range []bool{true, false} {
		f := desktopAttributePresenceIncrementNew(t)
		reads := 0
		field := func(any) (any, error) {
			reads++
			if reads == 2 {
				return nil, f.failure
			}
			return "first", nil
		}
		count := func(any) (int32, error) { t.Fatal("Count after field failure"); return 0, nil }
		if collectionPath {
			f.p.AttributeCollection, f.p.AttributeCount = field, count
		} else {
			f.p.AttributeState, f.p.StateCount = field, count
		}
		if has, err := ReadLinkDesktopWebControlHasAttributes(f.p); has || err != f.failure || reads != 2 {
			t.Fatal(collectionPath, has, err, reads)
		}
	}
}

func TestDesktopAttributePresenceIncrementBaseRendererUsesPresenceNotCount(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	raw := desktopAttributePresenceIncrementNew(t)
	raw.state = "empty-state"
	raw.p.AttributeCollection, raw.p.AttributeCount, raw.p.StateCount = nil, nil, nil
	p := LinkDesktopWebControlAttributePresenceRenderSteps(f.p, raw.p)
	if err := AddLinkDesktopWebControlAttributes(p); err != nil || !reflect.DeepEqual(raw.trace, []string{"state"}) || desktopStyleIncrementCount(f.trace, "attributes") != 1 {
		t.Fatal(err, raw.trace, f.trace)
	}
}
