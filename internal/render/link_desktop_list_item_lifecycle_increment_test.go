package render

import (
	"errors"
	"reflect"
	"testing"
)

type linkDesktopListItemLifeFixture struct {
	base          *linkDesktopListPrimitiveFixture
	marked        map[*linkDesktopListPrimitiveItemFixture]bool
	lastAllocated *linkDesktopListPrimitiveItemFixture
}

func linkDesktopNewListItemLifeFixture(t *testing.T) (*linkDesktopListItemLifeFixture, LinkDesktopListItemLifecycleSteps) {
	t.Helper()
	base, _ := linkDesktopNewListPrimitiveFixture(t)
	f := &linkDesktopListItemLifeFixture{base: base, marked: map[*linkDesktopListPrimitiveItemFixture]bool{}}
	p := LinkDesktopListItemLifecycleSteps{
		Item: base.item,
		Allocate: func() (any, error) {
			f.lastAllocated = &linkDesktopListPrimitiveItemFixture{}
			return f.lastAllocated, base.hit("allocate")
		},
		ObjectCtor: func(item any) error { return base.hit("object.ctor") },
		StoreString: func(value any, field string, text any) error {
			item, ok := value.(*linkDesktopListPrimitiveItemFixture)
			if !ok || item == nil {
				return base.nullFailure
			}
			switch field {
			case "text":
				item.text = text
			case "value":
				item.value = text
			default:
				t.Fatal("wrong raw String field")
			}
			return base.hit("raw." + field + ".store")
		},
		ReadFlag: func(value any, field string) (bool, error) {
			item, ok := value.(*linkDesktopListPrimitiveItemFixture)
			if !ok || item == nil {
				return false, base.nullFailure
			}
			err := base.hit("flag." + field + ".read")
			switch field {
			case "marked":
				return f.marked[item], err
			case "textisdirty":
				return item.textDirty, err
			case "valueisdirty":
				return item.valueDirty, err
			case "enabledisdirty":
				return item.enabledDirty, err
			}
			t.Fatal("wrong raw Boolean read")
			return false, nil
		},
		StoreFlag: func(value any, field string, bit bool) error {
			item, ok := value.(*linkDesktopListPrimitiveItemFixture)
			if !ok || item == nil {
				return base.nullFailure
			}
			switch field {
			case "marked":
				f.marked[item] = bit
			case "enabled":
				item.enabled = bit
			case "textisdirty":
				item.textDirty = bit
			case "valueisdirty":
				item.valueDirty = bit
			case "enabledisdirty":
				item.enabledDirty = bit
			default:
				t.Fatal("wrong raw Boolean store")
			}
			return base.hit("flag." + field + ".store")
		},
	}
	p = LinkDesktopListItemConstructorBodyBindings(p)
	p.TrackBody = LinkDesktopListItemTrackBaseReader(p)
	getter := LinkDesktopListItemTrackingBaseReader(p)
	p.Tracking = func(item any) (bool, error) {
		if err := base.hit("interface.tracking"); err != nil {
			return false, err
		}
		return getter(item)
	}
	return f, p
}

func linkDesktopAssertListItemLifeTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopListItemLifeDefaultAllocationAndConstructorChain(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	p.Tracking, p.ReadFlag = nil, nil
	value, err := NewLinkDesktopListItemDefault(p)
	if err != nil || value != f.lastAllocated {
		t.Fatalf("value=%v error=%v", value, err)
	}
	item := value.(*linkDesktopListPrimitiveItemFixture)
	if item.text != nil || item.value != nil || !item.enabled || item.selected || item.textDirty || item.valueDirty || item.enabledDirty {
		t.Fatal("default raw field state changed")
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"allocate", "object.ctor", "raw.text.store", "raw.value.store", "flag.enabled.store"})
}

func TestLinkDesktopListItemLifeTextConstructorKeepsRawStringAndNullValue(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	text := &linkDesktopListPrimitiveStringFixture{[]uint16{0xD800, 0}}
	if err := ConstructLinkDesktopListItemText(p, text); err != nil || f.base.item.text != text || f.base.item.value != nil || !f.base.item.enabled {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeTextValueConstructorForcesTrueWithoutSetters(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	text, value := f.base.item.text, f.base.item.value
	f.base.item.enabled = false
	p.Tracking = nil
	if err := ConstructLinkDesktopListItemTextValue(p, text, value); err != nil || !f.base.item.enabled || f.base.item.text != text || f.base.item.value != value {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"object.ctor", "raw.text.store", "raw.value.store", "flag.enabled.store"})
}

func TestLinkDesktopListItemLifeFullConstructorDoesNotResetOtherFields(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	f.base.item.textDirty, f.base.item.valueDirty, f.base.item.enabledDirty, f.base.item.selected = true, true, true, true
	p.Tracking = nil
	if err := ConstructLinkDesktopListItemFull(p, nil, nil, false); err != nil || f.base.item.enabled || !f.base.item.textDirty || !f.base.item.valueDirty || !f.base.item.enabledDirty || !f.base.item.selected || !f.marked[f.base.item] {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeConstructorErrorsKeepPartialEffectsButReturnNoObject(t *testing.T) {
	for _, stage := range []string{"allocate", "object.ctor", "raw.text.store", "raw.value.store", "flag.enabled.store"} {
		f, p := linkDesktopNewListItemLifeFixture(t)
		text, value := f.base.item.text, f.base.item.value
		f.base.failAt = stage
		result, err := NewLinkDesktopListItemFull(p, text, value, true)
		if err != f.base.failure || result != nil {
			t.Fatalf("stage=%s result=%v error=%v", stage, result, err)
		}
		if stage == "raw.value.store" && (f.lastAllocated.text != text || f.lastAllocated.value != value) {
			t.Fatal("constructor stores rolled back")
		}
		if stage == "flag.enabled.store" && !f.lastAllocated.enabled {
			t.Fatal("failed enabled store effect lost")
		}
		if f.base.trace[len(f.base.trace)-1] != stage {
			t.Fatal("constructor continued after failure")
		}
	}
}

func TestLinkDesktopListItemLifeMissingAllocationAndBaseCtorRemainPending(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	p.Allocate = nil
	if value, err := NewLinkDesktopListItemDefault(p); value != nil || err == nil || len(f.base.trace) != 0 {
		t.Fatalf("value=%v error=%v", value, err)
	}
	_, p = linkDesktopNewListItemLifeFixture(t)
	p.ObjectCtor, p.CtorFull, p.CtorTextValue = nil, nil, nil
	p = LinkDesktopListItemConstructorBodyBindings(p)
	if value, err := NewLinkDesktopListItemDefault(p); value != nil || err == nil {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListItemLifeConstructorBindingPreservesExactProvidedHost(t *testing.T) {
	owner, text, value := new(int), new(int), new(int)
	failure := errors.New("exact ctor")
	calls := 0
	p := LinkDesktopListItemLifecycleSteps{
		Item: owner,
		CtorFull: func(item, gotText, gotValue any, enabled bool) error {
			if item != owner || gotText != text || gotValue != value || !enabled {
				t.Fatal("ctor arguments replaced")
			}
			calls++
			return failure
		},
	}
	p = LinkDesktopListItemConstructorBodyBindings(p)
	if err := ConstructLinkDesktopListItemTextValue(p, text, value); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestLinkDesktopListItemLifeTrackedTextSetterWritesThenInterfaceThenDirty(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	text := &linkDesktopListPrimitiveStringFixture{[]uint16{0xDFFF, 0}}
	if err := WriteLinkDesktopListItemText(p, text); err != nil || f.base.item.text != text || !f.base.item.textDirty || f.base.item.valueDirty || f.base.item.enabledDirty {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"raw.text.store", "interface.tracking", "flag.marked.read", "flag.textisdirty.store"})
}

func TestLinkDesktopListItemLifeTrackedValueSetterPreservesStringNull(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	if err := WriteLinkDesktopListItemValue(p, nil); err != nil || f.base.item.value != nil || !f.base.item.valueDirty || f.base.item.textDirty {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"raw.value.store", "interface.tracking", "flag.marked.read", "flag.valueisdirty.store"})
}

func TestLinkDesktopListItemLifeEnabledFalseSetterMarksOnlyEnabledDirty(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	if err := WriteLinkDesktopListItemEnabled(p, false); err != nil || f.base.item.enabled || !f.base.item.enabledDirty || f.base.item.textDirty || f.base.item.valueDirty {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeRepeatedSetterDoesNotSkipStoreOrTracking(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	for i := 0; i < 2; i++ {
		if err := WriteLinkDesktopListItemText(p, f.base.item.text); err != nil {
			t.Fatal(err)
		}
	}
	counts := map[string]int{}
	for _, stage := range f.base.trace {
		counts[stage]++
	}
	if counts["raw.text.store"] != 2 || counts["interface.tracking"] != 2 || counts["flag.textisdirty.store"] != 2 {
		t.Fatal("unchanged property short-circuit invented")
	}
}

func TestLinkDesktopListItemLifeUntrackedSetterLeavesExistingDirtyTrue(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.base.item.textDirty = true
	if err := WriteLinkDesktopListItemText(p, nil); err != nil || !f.base.item.textDirty || f.base.item.text != nil {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"raw.text.store", "interface.tracking", "flag.marked.read"})
}

func TestLinkDesktopListItemLifeInterfaceTrackingDoesNotUseRawMarkedDefault(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	calls := 0
	p.Tracking = func(item any) (bool, error) {
		if item != f.base.item || f.base.item.text != nil {
			t.Fatal("tracking read before property store")
		}
		calls++
		return false, nil
	}
	if err := WriteLinkDesktopListItemText(p, nil); err != nil || f.base.item.textDirty || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"raw.text.store"})
}

func TestLinkDesktopListItemLifeTrackingFailureRetainsStoredProperty(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.base.failAt = "interface.tracking"
	if err := WriteLinkDesktopListItemValue(p, nil); err != f.base.failure || f.base.item.value != nil || f.base.item.valueDirty {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeDirtyStoreFailureKeepsDataAndFlag(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.marked[f.base.item] = true
	f.base.failAt = "flag.enabledisdirty.store"
	if err := WriteLinkDesktopListItemEnabled(p, false); err != f.base.failure || f.base.item.enabled || !f.base.item.enabledDirty {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeNullSetterReceiverReachesRawHost(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	p.Item = nil
	p.Tracking = nil
	if err := WriteLinkDesktopListItemText(p, nil); err != f.base.nullFailure {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifeTrackOnlyStoresMarkedEvenRepeated(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	p.Tracking = nil
	for i := 0; i < 2; i++ {
		if err := TrackLinkDesktopListItemViewState(p); err != nil {
			t.Fatal(err)
		}
	}
	if !f.marked[f.base.item] || f.base.item.textDirty || f.base.item.valueDirty || f.base.item.enabledDirty {
		t.Fatal("Track marked dirty or skipped store")
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"flag.marked.store", "flag.marked.store"})
}

func TestLinkDesktopListItemLifeFinalTrackInterfaceInvokesExactBodyOnce(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	calls := 0
	body := p.TrackBody
	p.TrackBody = func(item any) error {
		calls++
		if err := body(item); err != nil {
			return err
		}
		return f.base.failure
	}
	if err := TrackLinkDesktopListItemViewStateInterface(p); err != f.base.failure || calls != 1 || !f.marked[f.base.item] {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestLinkDesktopListItemLifeMissingInterfaceTrackingDoesNotInventBaseGetter(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	p.Tracking = nil
	if err := WriteLinkDesktopListItemText(p, nil); err == nil || f.base.item.text != nil || f.base.item.textDirty {
		t.Fatalf("error=%v", err)
	}
	linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"raw.text.store"})
}

func TestLinkDesktopListItemLifeTrackingBaseReaderUsesSuppliedOwner(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	actual := &linkDesktopListPrimitiveItemFixture{}
	f.marked[actual] = true
	p.Item = "template"
	read := LinkDesktopListItemTrackingBaseReader(p)
	if marked, err := read(actual); !marked || err != nil || p.Item != "template" {
		t.Fatalf("marked=%v error=%v", marked, err)
	}
}

func TestLinkDesktopListItemLifeDirtyGetterExactShortCircuitOrder(t *testing.T) {
	for _, field := range []string{"textisdirty", "valueisdirty", "enabledisdirty", "none"} {
		f, p := linkDesktopNewListItemLifeFixture(t)
		f.base.item.textDirty = field == "textisdirty"
		f.base.item.valueDirty = field == "valueisdirty"
		f.base.item.enabledDirty = field == "enabledisdirty"
		dirty, err := ReadLinkDesktopListItemDirty(p)
		if err != nil || dirty != (field != "none") {
			t.Fatalf("field=%s dirty=%v error=%v", field, dirty, err)
		}
		want := []string{"flag.textisdirty.read"}
		if field != "textisdirty" {
			want = append(want, "flag.valueisdirty.read")
		}
		if field != "textisdirty" && field != "valueisdirty" {
			want = append(want, "flag.enabledisdirty.read")
		}
		linkDesktopAssertListItemLifeTrace(t, f.base.trace, want)
	}
}

func TestLinkDesktopListItemLifeDirtySetterStoresTrueAndFalseWithoutTracking(t *testing.T) {
	for _, bit := range []bool{true, false} {
		f, p := linkDesktopNewListItemLifeFixture(t)
		f.base.item.textDirty, f.base.item.valueDirty, f.base.item.enabledDirty = !bit, !bit, !bit
		p.Tracking, p.ReadFlag = nil, nil
		if err := WriteLinkDesktopListItemDirty(p, bit); err != nil || f.base.item.textDirty != bit || f.base.item.valueDirty != bit || f.base.item.enabledDirty != bit {
			t.Fatalf("bit=%v error=%v", bit, err)
		}
		linkDesktopAssertListItemLifeTrace(t, f.base.trace, []string{"flag.textisdirty.store", "flag.valueisdirty.store", "flag.enabledisdirty.store"})
	}
}

func TestLinkDesktopListItemLifeDirtySetterFailureRetainsEarlierFlags(t *testing.T) {
	f, p := linkDesktopNewListItemLifeFixture(t)
	f.base.item.textDirty, f.base.item.valueDirty, f.base.item.enabledDirty = true, true, true
	f.base.failAt = "flag.valueisdirty.store"
	if err := WriteLinkDesktopListItemDirty(p, false); err != f.base.failure || f.base.item.textDirty || f.base.item.valueDirty || !f.base.item.enabledDirty {
		t.Fatalf("error=%v", err)
	}
}

func TestLinkDesktopListItemLifePrimitiveBindingComposesLoadTrackSetterSave(t *testing.T) {
	f, lifecycle := linkDesktopNewListItemLifeFixture(t)
	_, primitive := linkDesktopNewListPrimitiveFixture(t)
	primitive.NewDefaultItem, primitive.NewItem, primitive.SetText, primitive.SetValue, primitive.SetEnabled = nil, nil, nil, nil, nil
	primitive.LoadItem, primitive.SaveItem = nil, nil
	primitive = LinkDesktopListItemLifecyclePrimitiveBindings(primitive, lifecycle)
	primitive = LinkDesktopListStatePrimitiveItemBodyBindings(primitive)
	item, err := primitive.NewDefaultItem()
	if err != nil {
		t.Fatal(err)
	}
	text := f.base.item.text
	if err := primitive.LoadItem(item, text); err != nil {
		t.Fatal(err)
	}
	if item.(*linkDesktopListPrimitiveItemFixture).textDirty {
		t.Fatal("untracked load became dirty")
	}
	if err := lifecycle.TrackBody(item); err != nil {
		t.Fatal(err)
	}
	if err := primitive.SetText(item, text); err != nil {
		t.Fatal(err)
	}
	value, err := primitive.SaveItem(item)
	if err != nil || value != text || lifecycle.Item != f.base.item {
		t.Fatalf("value=%v error=%v", value, err)
	}
}

func TestLinkDesktopListItemLifePrimitiveBindingPreservesExactExistingSetter(t *testing.T) {
	owner, text := new(int), new(int)
	failure := errors.New("provided setter")
	calls := 0
	primitive := LinkDesktopListStatePrimitiveSteps{SetText: func(item, value any) error {
		if item != owner || value != text {
			t.Fatal("owner/value replaced")
		}
		calls++
		return failure
	}}
	primitive = LinkDesktopListItemLifecyclePrimitiveBindings(primitive, LinkDesktopListItemLifecycleSteps{})
	if err := primitive.SetText(owner, text); err != failure || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
	if primitive.SaveItem != nil {
		t.Fatal("unrelated state body invented")
	}
}

func TestLinkDesktopListItemLifeNewFullFactoryUsesExactProvidedConstructor(t *testing.T) {
	owner, text, value := new(int), new(int), new(int)
	calls := 0
	p := LinkDesktopListItemLifecycleSteps{
		Allocate: func() (any, error) { return owner, nil },
		CtorFull: func(item, gotText, gotValue any, enabled bool) error {
			if item != owner || gotText != text || gotValue != value || enabled {
				t.Fatal("newobj arguments changed")
			}
			calls++
			return nil
		},
	}
	result, err := NewLinkDesktopListItemFull(p, text, value, false)
	if err != nil || result != owner || calls != 1 {
		t.Fatalf("result=%v calls=%d error=%v", result, calls, err)
	}
}
