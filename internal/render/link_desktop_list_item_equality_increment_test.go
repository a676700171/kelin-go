package render

import (
	"errors"
	"reflect"
	"testing"
)

// These object/type/String/hash/error services are explicit test fixtures, not
// CLR Object.Equals, ArrayList.IndexOf, runtime String hashing or native proof.
type linkDesktopListEqualityStringFixture struct {
	units []uint16
	hash  int32
}

type linkDesktopListEqualityItemFixture struct {
	value, text       any
	enabled, selected bool
}

type linkDesktopListEqualityFixture struct {
	self, other            *linkDesktopListEqualityItemFixture
	trace                  []string
	failAt                 string
	failure, nullString    error
	equalsCalls, hashCalls int
}

func (f *linkDesktopListEqualityFixture) hit(stage string) error {
	f.trace = append(f.trace, stage)
	if f.failAt == stage {
		return f.failure
	}
	return nil
}

func linkDesktopNewListEqualityFixture(t *testing.T) (*linkDesktopListEqualityFixture, LinkDesktopListItemEqualitySteps) {
	t.Helper()
	f := &linkDesktopListEqualityFixture{
		self:       &linkDesktopListEqualityItemFixture{value: &linkDesktopListEqualityStringFixture{[]uint16{'V'}, 7}, text: &linkDesktopListEqualityStringFixture{[]uint16{'T'}, 11}, enabled: true},
		other:      &linkDesktopListEqualityItemFixture{value: &linkDesktopListEqualityStringFixture{[]uint16{'V'}, 7}, text: &linkDesktopListEqualityStringFixture{[]uint16{'T'}, 11}, selected: true},
		failure:    errors.New("synthetic equality failure"),
		nullString: errors.New("synthetic null String receiver"),
	}
	getter := func(stage string, text bool) func(any) (any, error) {
		return func(owner any) (any, error) {
			if err := f.hit(stage); err != nil {
				return nil, err
			}
			item, ok := owner.(*linkDesktopListEqualityItemFixture)
			if !ok || item == nil {
				return nil, f.failure
			}
			if text {
				return item.text, nil
			}
			return item.value, nil
		}
	}
	p := LinkDesktopListItemEqualitySteps{
		Item: f.self,
		IsListItem: func(value any) (any, error) {
			if err := f.hit("isinst"); err != nil {
				return nil, err
			}
			item, ok := value.(*linkDesktopListEqualityItemFixture)
			if !ok || item == nil {
				return nil, nil
			}
			return item, nil
		},
		NonvirtualValue: getter("self.value", false),
		NonvirtualText:  getter("self.text", true),
		OtherValue:      getter("other.value", false),
		OtherText:       getter("other.text", true),
		CheckItemReceiver: func(item any) error {
			if err := f.hit("receiver"); err != nil {
				return err
			}
			if value, ok := item.(*linkDesktopListEqualityItemFixture); !ok || value == nil {
				return f.failure
			}
			return nil
		},
		StringEquals: func(receiver, argument any) (bool, error) {
			stage := "equals.value"
			if f.equalsCalls != 0 {
				stage = "equals.text"
			}
			f.equalsCalls++
			if err := f.hit(stage); err != nil {
				return false, err
			}
			left, ok := receiver.(*linkDesktopListEqualityStringFixture)
			if !ok || left == nil {
				return false, f.nullString
			}
			right, ok := argument.(*linkDesktopListEqualityStringFixture)
			if !ok || right == nil || len(left.units) != len(right.units) {
				return false, nil
			}
			for i, unit := range left.units {
				if unit != right.units[i] {
					return false, nil
				}
			}
			return true, nil
		},
		ObjectGetHashCode: func(receiver any) (int32, error) {
			stage := "hash.value"
			if f.hashCalls != 0 {
				stage = "hash.text"
			}
			f.hashCalls++
			if err := f.hit(stage); err != nil {
				return 0, err
			}
			value, ok := receiver.(*linkDesktopListEqualityStringFixture)
			if !ok || value == nil {
				return 0, f.nullString
			}
			return value.hash, nil
		},
		CombineHashCodes: func(valueHash, textHash int32) (int32, error) {
			if err := f.hit("combine"); err != nil {
				return 0, err
			}
			return CombineLinkDesktopListItemHashCodes(valueHash, textHash), nil
		},
	}
	return f, p
}

func linkDesktopListEqualityTrace(t *testing.T, f *linkDesktopListEqualityFixture, expected ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, expected) {
		t.Fatalf("trace=%v want=%v", f.trace, expected)
	}
}

func TestLinkDesktopListItemEqualityDistinctObjectsValueThenText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || !equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value", "self.text", "other.text", "equals.text")
}

func TestLinkDesktopListItemEqualityValueMismatchSkipsText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.other.value = &linkDesktopListEqualityStringFixture{units: []uint16{'X'}}
	p.NonvirtualText, p.OtherText = nil, nil
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value")
}

func TestLinkDesktopListItemEqualityTextMismatchReturnsFalse(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.other.text = &linkDesktopListEqualityStringFixture{units: []uint16{'X'}}
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || equal || f.equalsCalls != 2 {
		t.Fatalf("equal=%v calls=%d err=%v", equal, f.equalsCalls, err)
	}
}

func TestLinkDesktopListItemEqualityNullAndNonItemSkipSelf(t *testing.T) {
	for _, value := range []any{nil, "not a ListItem", (*linkDesktopListEqualityItemFixture)(nil)} {
		f, p := linkDesktopNewListEqualityFixture(t)
		p.Item, p.NonvirtualValue, p.NonvirtualText = nil, nil, nil
		equal, err := EqualLinkDesktopListItem(p, value)
		if err != nil || equal {
			t.Fatalf("value=%v equal=%v err=%v", value, equal, err)
		}
		linkDesktopListEqualityTrace(t, f, "isinst")
	}
}

func TestLinkDesktopListItemEqualitySameItemHasNoReferenceShortcut(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	equal, err := EqualLinkDesktopListItem(p, f.self)
	if err != nil || !equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value", "self.text", "other.text", "equals.text")
}

func TestLinkDesktopListItemEqualityNullSelfFailsAfterIsinst(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.Item = nil
	_, err := EqualLinkDesktopListItem(p, f.other)
	if err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value")
}

func TestLinkDesktopListItemEqualityIsinstResultOwnsOtherGetters(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	input := &struct{ derived bool }{true}
	p.IsListItem = func(value any) (any, error) {
		if value != input {
			t.Fatal("original input lost")
		}
		return f.other, f.hit("isinst")
	}
	equal, err := EqualLinkDesktopListItem(p, input)
	if err != nil || !equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
}

func TestLinkDesktopListItemEqualityNullStringChecksAfterOtherGetter(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.value = nil
	_, err := EqualLinkDesktopListItem(p, f.other)
	if err != f.nullString {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value")
}

func TestLinkDesktopListItemEqualityOtherGetterFailurePrecedesNullString(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.value, f.failAt = nil, "other.value"
	_, err := EqualLinkDesktopListItem(p, f.other)
	if err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value")
}

func TestLinkDesktopListItemEqualityNullArgumentReturnsFalse(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.other.value = nil
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value")
}

func TestLinkDesktopListItemEqualityUTF16IsNotNormalized(t *testing.T) {
	for _, units := range [][]uint16{{0xD800, 0, 0xFFFF}, {'A', 0, 'b'}, {0xD83D, 0xDE00}} {
		f, p := linkDesktopNewListEqualityFixture(t)
		f.self.value = &linkDesktopListEqualityStringFixture{units: units}
		f.other.value = &linkDesktopListEqualityStringFixture{units: append([]uint16(nil), units...)}
		equal, err := EqualLinkDesktopListItem(p, f.other)
		if err != nil || !equal {
			t.Fatalf("units=%v equal=%v err=%v", units, equal, err)
		}
	}
}

func TestLinkDesktopListItemEqualityCaseDifferenceNotFolded(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.other.value = &linkDesktopListEqualityStringFixture{units: []uint16{'v'}}
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
}

func TestLinkDesktopListItemEqualityFailuresPreserveExactPrefix(t *testing.T) {
	stages := []string{"isinst", "self.value", "other.value", "equals.value", "self.text", "other.text", "equals.text"}
	for i, stage := range stages {
		f, p := linkDesktopNewListEqualityFixture(t)
		f.failAt = stage
		_, err := EqualLinkDesktopListItem(p, f.other)
		if err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopListEqualityTrace(t, f, stages[:i+1]...)
	}
}

func TestLinkDesktopListItemEqualityValueSideEffectFeedsFreshText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	original := p.StringEquals
	p.StringEquals = func(receiver, argument any) (bool, error) {
		if f.equalsCalls == 0 {
			f.other.text = &linkDesktopListEqualityStringFixture{units: []uint16{'X'}}
		}
		return original(receiver, argument)
	}
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
}

func TestLinkDesktopListItemHashValueObjectBeforeText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	hash, err := HashLinkDesktopListItem(p)
	if err != nil || hash != 236 {
		t.Fatalf("hash=%d err=%v", hash, err)
	}
	linkDesktopListEqualityTrace(t, f, "self.value", "hash.value", "self.text", "hash.text", "combine")
}

func TestLinkDesktopListItemHashNoEqualityOrReceiverProvider(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.IsListItem, p.CheckItemReceiver, p.OtherValue, p.OtherText, p.StringEquals = nil, nil, nil, nil, nil
	_, err := HashLinkDesktopListItem(p)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopListEqualityTrace(t, f, "self.value", "hash.value", "self.text", "hash.text", "combine")
}

func TestLinkDesktopListItemHashNullValueSkipsText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.value = nil
	_, err := HashLinkDesktopListItem(p)
	if err != f.nullString {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListEqualityTrace(t, f, "self.value", "hash.value")
}

func TestLinkDesktopListItemHashNullTextKeepsFirstHashEffect(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.text = nil
	_, err := HashLinkDesktopListItem(p)
	if err != f.nullString || f.hashCalls != 2 {
		t.Fatalf("calls=%d err=%v", f.hashCalls, err)
	}
	linkDesktopListEqualityTrace(t, f, "self.value", "hash.value", "self.text", "hash.text")
}

func TestLinkDesktopListItemHashSameStringStillTwoVirtualCalls(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.text = f.self.value
	_, err := HashLinkDesktopListItem(p)
	if err != nil || f.hashCalls != 2 {
		t.Fatalf("calls=%d err=%v", f.hashCalls, err)
	}
}

func TestLinkDesktopListItemHashFirstHashSideEffectFeedsFreshText(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	original := p.ObjectGetHashCode
	p.ObjectGetHashCode = func(receiver any) (int32, error) {
		if f.hashCalls == 0 {
			f.self.text = &linkDesktopListEqualityStringFixture{hash: 100}
		}
		return original(receiver)
	}
	hash, err := HashLinkDesktopListItem(p)
	if err != nil || hash != 131 {
		t.Fatalf("hash=%d err=%v", hash, err)
	}
}

func TestLinkDesktopListItemHashFailuresPreserveExactPrefix(t *testing.T) {
	stages := []string{"self.value", "hash.value", "self.text", "hash.text", "combine"}
	for i, stage := range stages {
		f, p := linkDesktopNewListEqualityFixture(t)
		f.failAt = stage
		_, err := HashLinkDesktopListItem(p)
		if err != f.failure {
			t.Fatalf("stage=%s err=%v", stage, err)
		}
		linkDesktopListEqualityTrace(t, f, stages[:i+1]...)
	}
}

func TestLinkDesktopListItemHashCombineExactSignedArgumentsAndReturn(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	f.self.value.(*linkDesktopListEqualityStringFixture).hash = -2147483648
	f.self.text.(*linkDesktopListEqualityStringFixture).hash = 2147483647
	p.CombineHashCodes = func(valueHash, textHash int32) (int32, error) {
		if valueHash != -2147483648 || textHash != 2147483647 {
			t.Fatalf("arguments=%d,%d", valueHash, textHash)
		}
		return -123, nil
	}
	hash, err := HashLinkDesktopListItem(p)
	if err != nil || hash != -123 {
		t.Fatalf("hash=%d err=%v", hash, err)
	}
}

func TestLinkDesktopListItemHashCombinerUncheckedInt32(t *testing.T) {
	cases := []struct{ value, text, want int32 }{
		{0, 0, 0}, {1, 0, 33}, {7, 11, 236}, {-1, 0, -33},
		{2147483647, 0, 2147483615}, {-2147483648, 0, -2147483648},
		{-2147483648, 2147483647, -1}, {2147483647, -2147483648, -33},
	}
	for _, c := range cases {
		if got := CombineLinkDesktopListItemHashCodes(c.value, c.text); got != c.want {
			t.Fatalf("combine(%d,%d)=%d want=%d", c.value, c.text, got, c.want)
		}
	}
}

func TestLinkDesktopListItemEqualityBodyBindingsOtherReceiverBeforeBody(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.OtherValue, p.OtherText = nil, nil
	p = LinkDesktopListItemEqualityBodyBindings(p)
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || !equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "receiver", "self.value", "equals.value", "self.text", "receiver", "self.text", "equals.text")
}

func TestLinkDesktopListItemEqualityBodyBindingsReceiverFailureStopsOtherBody(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.OtherValue, p.OtherText, f.failAt = nil, nil, "receiver"
	p = LinkDesktopListItemEqualityBodyBindings(p)
	_, err := EqualLinkDesktopListItem(p, f.other)
	if err != f.failure {
		t.Fatalf("err=%v", err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "receiver")
}

func TestLinkDesktopListItemEqualityBodyBindingsPreserveProvidedHosts(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.CheckItemReceiver = nil
	p = LinkDesktopListItemEqualityBodyBindings(p)
	equal, err := EqualLinkDesktopListItem(p, f.other)
	if err != nil || !equal {
		t.Fatalf("equal=%v err=%v", equal, err)
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value", "other.value", "equals.value", "self.text", "other.text", "equals.text")
}

func TestLinkDesktopListItemEqualityBodyBindingsMissingReceiverIsPending(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.OtherValue, p.CheckItemReceiver = nil, nil
	p = LinkDesktopListItemEqualityBodyBindings(p)
	_, err := EqualLinkDesktopListItem(p, f.other)
	if err == nil {
		t.Fatal("missing managed receiver provider accepted")
	}
	linkDesktopListEqualityTrace(t, f, "isinst", "self.value")
}

func TestLinkDesktopListItemEqualityBodyBindingsFillOnlyStaticHashHelper(t *testing.T) {
	f, p := linkDesktopNewListEqualityFixture(t)
	p.CombineHashCodes, p.IsListItem, p.StringEquals = nil, nil, nil
	p = LinkDesktopListItemEqualityBodyBindings(p)
	if p.IsListItem != nil || p.StringEquals != nil {
		t.Fatal("runtime providers synthesized")
	}
	hash, err := HashLinkDesktopListItem(p)
	if err != nil || hash != 236 {
		t.Fatalf("hash=%d err=%v", hash, err)
	}
	linkDesktopListEqualityTrace(t, f, "self.value", "hash.value", "self.text", "hash.text")
}

func TestLinkDesktopListItemEqualityMissingExecutedProvidersRemainPending(t *testing.T) {
	for _, stage := range []string{"isinst", "self.value", "other.value", "equals", "self.text", "other.text"} {
		f, p := linkDesktopNewListEqualityFixture(t)
		switch stage {
		case "isinst":
			p.IsListItem = nil
		case "self.value":
			p.NonvirtualValue = nil
		case "other.value":
			p.OtherValue = nil
		case "equals":
			p.StringEquals = nil
		case "self.text":
			p.NonvirtualText = nil
		case "other.text":
			p.OtherText = nil
		}
		if _, err := EqualLinkDesktopListItem(p, f.other); err == nil {
			t.Fatalf("stage=%s accepted", stage)
		}
	}
}

func TestLinkDesktopListItemHashMissingExecutedProvidersRemainPending(t *testing.T) {
	for _, stage := range []string{"self.value", "hash", "self.text", "combine"} {
		_, p := linkDesktopNewListEqualityFixture(t)
		switch stage {
		case "self.value":
			p.NonvirtualValue = nil
		case "hash":
			p.ObjectGetHashCode = nil
		case "self.text":
			p.NonvirtualText = nil
		case "combine":
			p.CombineHashCodes = nil
		}
		if _, err := HashLinkDesktopListItem(p); err == nil {
			t.Fatalf("stage=%s accepted", stage)
		}
	}
}
