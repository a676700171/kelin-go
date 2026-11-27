package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic typed boxes/arrays and traces, not a CLR or state-serialization oracle.
type desktopFontReadonlyIncrementBoolBox struct{ value bool }
type desktopFontReadonlyIncrementSizeBox struct{ value LinkDesktopStyleFontUnitValue }
type desktopFontReadonlyIncrementArray struct{ values []legacy.Text }
type desktopFontReadonlyIncrementBag struct {
	name  string
	items map[string]any
}
type desktopFontReadonlyIncrementStyle struct {
	name string
	bits int32
	bag  *desktopFontReadonlyIncrementBag
}
type desktopFontReadonlyIncrementFont struct {
	owner *desktopFontReadonlyIncrementStyle
}
type desktopFontReadonlyIncrementFixture struct {
	p         LinkDesktopFontInfoReadonlySteps
	font      *desktopFontReadonlyIncrementFont
	a, b      *desktopFontReadonlyIncrementStyle
	events    []string
	hook      func(string) error
	fail      error
	failAt    string
	allocated []*desktopFontReadonlyIncrementArray
	culture   any
	sizeText  legacy.Text
}

func desktopFontReadonlyIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func (f *desktopFontReadonlyIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		if err := f.hook(stage); err != nil {
			return err
		}
	}
	if stage == f.failAt {
		return f.fail
	}
	return nil
}
func desktopFontReadonlyIncrementLabel(style *desktopFontReadonlyIncrementStyle) string {
	if style == nil {
		return "null"
	}
	return style.name
}
func desktopFontReadonlyIncrementException(t *testing.T, err error, kind string) {
	t.Helper()
	var exception *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &exception) || exception.Kind != kind {
		t.Fatal(err, "want", kind)
	}
}
func desktopFontReadonlyIncrementTrace(t *testing.T, f *desktopFontReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func desktopFontReadonlyIncrementResult(t *testing.T, got legacy.Text, err error, want string) {
	t.Helper()
	if err != nil || got == nil || got.String() != want {
		t.Fatal(got, err, "want", want)
	}
}
func desktopFontReadonlyIncrementNew(t *testing.T) *desktopFontReadonlyIncrementFixture {
	t.Helper()
	f := &desktopFontReadonlyIncrementFixture{
		a:    &desktopFontReadonlyIncrementStyle{name: "a", bag: &desktopFontReadonlyIncrementBag{name: "a", items: map[string]any{}}},
		b:    &desktopFontReadonlyIncrementStyle{name: "b", bag: &desktopFontReadonlyIncrementBag{name: "b", items: map[string]any{}}},
		fail: errors.New("synthetic FontInfo failure"), culture: &struct{ value string }{"invariant"},
		sizeText: desktopFontReadonlyIncrementText("12pt"),
	}
	f.font = &desktopFontReadonlyIncrementFont{owner: f.a}
	f.p = LinkDesktopFontInfoReadonlySteps{
		Font: f.font,
		Owner: func(font any) (any, error) {
			if font == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			object := font.(*desktopFontReadonlyIncrementFont)
			owner := object.owner
			if err := f.step("owner:" + desktopFontReadonlyIncrementLabel(owner)); err != nil {
				return nil, err
			}
			if owner == nil {
				return nil, nil
			}
			return owner, nil
		},
		IsSet: func(owner any, mask int32) (bool, error) {
			var style *desktopFontReadonlyIncrementStyle
			if owner != nil {
				style = owner.(*desktopFontReadonlyIncrementStyle)
			}
			if err := f.step("isset:" + desktopFontReadonlyIncrementLabel(style) + ":" + strconv.FormatInt(int64(mask), 10)); err != nil {
				return false, err
			}
			if style == nil {
				return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return style.bits&mask != 0, nil
		},
		ViewState: func(owner any) (any, error) {
			var style *desktopFontReadonlyIncrementStyle
			if owner != nil {
				style = owner.(*desktopFontReadonlyIncrementStyle)
			}
			if err := f.step("state:" + desktopFontReadonlyIncrementLabel(style)); err != nil {
				return nil, err
			}
			if style == nil {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return style.bag, nil
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			bag := state.(*desktopFontReadonlyIncrementBag)
			if err := f.step("item:" + bag.name + ":" + key.String()); err != nil {
				return nil, err
			}
			return bag.items[key.String()], nil
		},
		UnboxBoolean: func(value any) (bool, error) {
			if err := f.step("unbox-bool"); err != nil {
				return false, err
			}
			if value == nil {
				return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			box, ok := value.(desktopFontReadonlyIncrementBoolBox)
			if !ok {
				return false, &LinkDesktopHtmlTextWriterException{Kind: "InvalidCastException"}
			}
			return box.value, nil
		},
		CastStringArray: func(value any) (any, error) {
			if err := f.step("cast-array"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			array, ok := value.(*desktopFontReadonlyIncrementArray)
			if !ok {
				return nil, &LinkDesktopHtmlTextWriterException{Kind: "InvalidCastException"}
			}
			if array == nil {
				return nil, nil
			}
			return array, nil
		},
		NewStringArray: func(length int32) (any, error) {
			if length != 0 {
				t.Fatal("not string[0]", length)
			}
			if err := f.step("new-array:0"); err != nil {
				return nil, err
			}
			array := &desktopFontReadonlyIncrementArray{values: []legacy.Text{}}
			f.allocated = append(f.allocated, array)
			return array, nil
		},
		StringArrayLength: func(array any) (int32, error) {
			if err := f.step("array-length"); err != nil {
				return 0, err
			}
			if array == nil {
				return 0, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			return int32(len(array.(*desktopFontReadonlyIncrementArray).values)), nil
		},
		StringArrayItem: func(array any, index int32) (legacy.Text, error) {
			if index != 0 {
				t.Fatal("Name index", index)
			}
			if err := f.step("array-item:0"); err != nil {
				return nil, err
			}
			return array.(*desktopFontReadonlyIncrementArray).values[index], nil
		},
		UnboxFontUnit: func(value any) (LinkDesktopStyleFontUnitValue, error) {
			if err := f.step("unbox-size"); err != nil {
				return LinkDesktopStyleFontUnitValue{}, err
			}
			if value == nil {
				return LinkDesktopStyleFontUnitValue{}, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
			}
			box, ok := value.(desktopFontReadonlyIncrementSizeBox)
			if !ok {
				return LinkDesktopStyleFontUnitValue{}, &LinkDesktopHtmlTextWriterException{Kind: "InvalidCastException"}
			}
			return box.value, nil
		},
		FontUnitEmpty: func() (LinkDesktopStyleFontUnitValue, error) {
			return LinkDesktopStyleFontUnitValue{}, f.step("font-empty")
		},
		InvariantCulture: func() (any, error) { return f.culture, f.step("invariant") },
		FontUnitToStringWithCulture: func(value LinkDesktopStyleFontUnitValue, culture any) (legacy.Text, error) {
			if culture != f.culture {
				t.Fatal("culture identity", culture)
			}
			return f.sizeText, f.step("font-format:" + strconv.FormatInt(int64(value.Type), 10))
		},
	}
	return f
}
func desktopFontReadonlyIncrementNamed(t *testing.T, name legacy.Text) *desktopFontReadonlyIncrementFixture {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512 | 1024
	f.a.bag.items["Font_Names"] = &desktopFontReadonlyIncrementArray{values: []legacy.Text{name}}
	f.a.bag.items["Font_Size"] = desktopFontReadonlyIncrementSizeBox{value: LinkDesktopStyleFontUnitValue{Type: 1, Value: LinkDesktopStyleUnitValue{Type: 2, Value: 12}}}
	return f
}
func desktopFontReadonlyIncrementFormatTrace() []string {
	return []string{"owner:a", "isset:a:1024", "owner:a", "state:a", "item:a:Font_Size", "unbox-size", "invariant", "font-format:1", "owner:a", "isset:a:512", "owner:a", "state:a", "item:a:Font_Names", "cast-array", "array-length", "array-item:0"}
}

func TestDesktopFontReadonlyIncrementOwnerRawNullDoesNotDereferenceStyle(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.font.owner = nil
	owner, err := ReadLinkDesktopFontInfoOwner(f.p)
	if err != nil || owner != nil {
		t.Fatal(owner, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:null")
}
func TestDesktopFontReadonlyIncrementOwnerNullFontIsHostException(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.p.Font = nil
	_, err := ReadLinkDesktopFontInfoOwner(f.p)
	desktopFontReadonlyIncrementException(t, err, "NullReferenceException")
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}
func TestDesktopFontReadonlyIncrementOwnerPendingAndFailure(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.failAt = "owner:a"
	if _, err := ReadLinkDesktopFontInfoOwner(f.p); err != f.fail {
		t.Fatal(err)
	}
	f.p.Owner = nil
	if _, err := ReadLinkDesktopFontInfoOwner(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
func TestDesktopFontReadonlyIncrementBooleanMasksKeysAndExactUnbox(t *testing.T) {
	for _, c := range []struct {
		property, key string
		mask          int32
		read          func(LinkDesktopFontInfoReadonlySteps) (bool, error)
	}{
		{"Bold", "Font_Bold", 2048, ReadLinkDesktopFontInfoBold}, {"Italic", "Font_Italic", 4096, ReadLinkDesktopFontInfoItalic},
		{"Underline", "Font_Underline", 8192, ReadLinkDesktopFontInfoUnderline}, {"Overline", "Font_Overline", 16384, ReadLinkDesktopFontInfoOverline},
		{"Strikeout", "Font_Strikeout", 32768, ReadLinkDesktopFontInfoStrikeout},
	} {
		t.Run(c.property, func(t *testing.T) {
			f := desktopFontReadonlyIncrementNew(t)
			f.a.bits = c.mask
			f.a.bag.items[c.key] = desktopFontReadonlyIncrementBoolBox{true}
			got, err := c.read(f.p)
			if err != nil || !got {
				t.Fatal(got, err)
			}
			desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:"+strconv.FormatInt(int64(c.mask), 10), "owner:a", "state:a", "item:a:"+c.key, "unbox-bool")
		})
	}
}
func TestDesktopFontReadonlyIncrementBooleanUnsetSkipsStateAndUnbox(t *testing.T) {
	for _, property := range []string{"Bold", "Italic", "Underline", "Overline", "Strikeout"} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 512 | 1024
		f.p.ViewState, f.p.StateItem, f.p.UnboxBoolean = nil, nil, nil
		got, err := ReadLinkDesktopFontInfoBoolean(f.p, property)
		if err != nil || got || len(f.events) != 2 {
			t.Fatal(property, got, err, f.events)
		}
	}
}
func TestDesktopFontReadonlyIncrementBooleanSetFalseIsNotBitValue(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 2048
	f.a.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{false}
	got, err := ReadLinkDesktopFontInfoBold(f.p)
	if err != nil || got || len(f.events) != 6 {
		t.Fatal(got, err, f.events)
	}
}
func TestDesktopFontReadonlyIncrementBooleanNullAndWrongBoxThrow(t *testing.T) {
	for _, c := range []struct {
		value any
		kind  string
	}{{nil, "NullReferenceException"}, {true, "InvalidCastException"}, {int32(1), "InvalidCastException"}} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 2048
		f.a.bag.items["Font_Bold"] = c.value
		_, err := ReadLinkDesktopFontInfoBold(f.p)
		desktopFontReadonlyIncrementException(t, err, c.kind)
		desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:2048", "owner:a", "state:a", "item:a:Font_Bold", "unbox-bool")
	}
}
func TestDesktopFontReadonlyIncrementBooleanRereadsOwnerAfterIsSet(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 2048
	f.b.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{true}
	f.hook = func(stage string) error {
		if stage == "isset:a:2048" {
			f.font.owner = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopFontInfoBold(f.p)
	if err != nil || !got {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:2048", "owner:b", "state:b", "item:b:Font_Bold", "unbox-bool")
}
func TestDesktopFontReadonlyIncrementBooleanDoesNotRereadOwnerForFalseGate(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.b.bits = 2048
	f.hook = func(stage string) error {
		if stage == "isset:a:2048" {
			f.font.owner = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopFontInfoBold(f.p)
	if err != nil || got {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:2048")
}
func TestDesktopFontReadonlyIncrementBooleanOwnerBecomesNullBeforeState(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 2048
	f.hook = func(stage string) error {
		if stage == "isset:a:2048" {
			f.font.owner = nil
		}
		return nil
	}
	_, err := ReadLinkDesktopFontInfoBold(f.p)
	desktopFontReadonlyIncrementException(t, err, "NullReferenceException")
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:2048", "owner:null", "state:null")
}
func TestDesktopFontReadonlyIncrementBooleanNullOwnerFailsEvenUnset(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.font.owner = nil
	_, err := ReadLinkDesktopFontInfoBold(f.p)
	desktopFontReadonlyIncrementException(t, err, "NullReferenceException")
	desktopFontReadonlyIncrementTrace(t, f, "owner:null", "isset:null:2048")
}
func TestDesktopFontReadonlyIncrementBooleanFailurePreservesPrefix(t *testing.T) {
	want := []string{"owner:a", "isset:a:2048", "owner:a", "state:a", "item:a:Font_Bold", "unbox-bool"}
	for _, index := range []int{1, 3, 4, 5} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 2048
		f.a.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{true}
		f.failAt = want[index]
		if _, err := ReadLinkDesktopFontInfoBold(f.p); err != f.fail {
			t.Fatal(err)
		}
		desktopFontReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopFontReadonlyIncrementPendingCallbacksAreLazy(t *testing.T) {
	for _, c := range []struct {
		clear  func(*LinkDesktopFontInfoReadonlySteps)
		prefix int
	}{
		{func(p *LinkDesktopFontInfoReadonlySteps) { p.IsSet = nil }, 1},
		{func(p *LinkDesktopFontInfoReadonlySteps) { p.ViewState = nil }, 3},
		{func(p *LinkDesktopFontInfoReadonlySteps) { p.StateItem = nil }, 4},
		{func(p *LinkDesktopFontInfoReadonlySteps) { p.UnboxBoolean = nil }, 5},
	} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 2048
		c.clear(&f.p)
		if _, err := ReadLinkDesktopFontInfoBold(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err)
		}
		want := []string{"owner:a", "isset:a:2048", "owner:a", "state:a", "item:a:Font_Bold"}
		desktopFontReadonlyIncrementTrace(t, f, want[:c.prefix]...)
	}
}
func TestDesktopFontReadonlyIncrementUnknownPropertyDoesNotTouchOwner(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	if _, err := ReadLinkDesktopFontInfoBoolean(f.p, "bold"); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if len(f.events) != 0 {
		t.Fatal(f.events)
	}
}

func TestDesktopFontReadonlyIncrementNamesUnsetCreatesFreshEmptyArrays(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.p.ViewState, f.p.StateItem, f.p.CastStringArray = nil, nil, nil
	first, err := ReadLinkDesktopFontInfoNames(f.p)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReadLinkDesktopFontInfoNames(f.p)
	if err != nil || first == second || len(f.allocated) != 2 {
		t.Fatal(first, second, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "new-array:0", "owner:a", "isset:a:512", "new-array:0")
}
func TestDesktopFontReadonlyIncrementNamesSetNullCastsBeforeFreshAllocation(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512
	first, err := ReadLinkDesktopFontInfoNames(f.p)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReadLinkDesktopFontInfoNames(f.p)
	if err != nil || first == second || len(f.allocated) != 2 {
		t.Fatal(err)
	}
	want := []string{"owner:a", "isset:a:512", "owner:a", "state:a", "item:a:Font_Names", "cast-array", "new-array:0"}
	desktopFontReadonlyIncrementTrace(t, f, append(want, want...)...)
}
func TestDesktopFontReadonlyIncrementNamesExistingArrayIdentityEvenEmpty(t *testing.T) {
	for _, values := range [][]legacy.Text{{}, {nil}, {desktopFontReadonlyIncrementText("Arial")}} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 512
		array := &desktopFontReadonlyIncrementArray{values: values}
		f.a.bag.items["Font_Names"] = array
		f.p.NewStringArray, f.p.StringArrayLength = nil, nil
		got, err := ReadLinkDesktopFontInfoNames(f.p)
		if err != nil || got != array || len(f.allocated) != 0 {
			t.Fatal(got, err)
		}
	}
}
func TestDesktopFontReadonlyIncrementNamesObjectArrayRejectedWithoutAllocation(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512
	f.a.bag.items["Font_Names"] = []any{"Arial"}
	_, err := ReadLinkDesktopFontInfoNames(f.p)
	desktopFontReadonlyIncrementException(t, err, "InvalidCastException")
	if len(f.allocated) != 0 {
		t.Fatal(f.allocated)
	}
}
func TestDesktopFontReadonlyIncrementNamesFreshOwnerAndFreshBag(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512
	array := &desktopFontReadonlyIncrementArray{values: []legacy.Text{nil}}
	f.b.bag.items["Font_Names"] = array
	f.hook = func(stage string) error {
		if stage == "isset:a:512" {
			f.font.owner = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopFontInfoNames(f.p)
	if err != nil || got != array {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "owner:b", "state:b", "item:b:Font_Names", "cast-array")
}
func TestDesktopFontReadonlyIncrementNamesAllocationFailureNotEmptySuccess(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.failAt = "new-array:0"
	if _, err := ReadLinkDesktopFontInfoNames(f.p); err != f.fail {
		t.Fatal(err)
	}
	if len(f.allocated) != 0 {
		t.Fatal(f.allocated)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "new-array:0")
}
func TestDesktopFontReadonlyIncrementNamesCastAndAllocationPendingAreLazy(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512
	f.p.CastStringArray = nil
	if _, err := ReadLinkDesktopFontInfoNames(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "owner:a", "state:a", "item:a:Font_Names")
	f.events = nil
	f.a.bits = 0
	f.p.NewStringArray = nil
	if _, err := ReadLinkDesktopFontInfoNames(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512")
}
func TestDesktopFontReadonlyIncrementNameEmptyUsesOneNamesReadNoElement(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.p.StringArrayItem = nil
	got, err := ReadLinkDesktopFontInfoName(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "")
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "new-array:0", "array-length")
}
func TestDesktopFontReadonlyIncrementNameFirstNullIsReturnedUnchanged(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, nil)
	got, err := ReadLinkDesktopFontInfoName(f.p)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "owner:a", "state:a", "item:a:Font_Names", "cast-array", "array-length", "array-item:0")
}
func TestDesktopFontReadonlyIncrementNameCapturesArrayButReadsLiveFirstElement(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("old"))
	array := f.a.bag.items["Font_Names"].(*desktopFontReadonlyIncrementArray)
	f.hook = func(stage string) error {
		if stage == "array-length" {
			f.a.bag.items["Font_Names"] = &desktopFontReadonlyIncrementArray{values: []legacy.Text{desktopFontReadonlyIncrementText("replacement")}}
			array.values[0] = desktopFontReadonlyIncrementText("live")
		}
		return nil
	}
	got, err := ReadLinkDesktopFontInfoName(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "live")
}
func TestDesktopFontReadonlyIncrementNameArrayLengthAndElementFailures(t *testing.T) {
	for _, stage := range []string{"array-length", "array-item:0"} {
		f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
		f.failAt = stage
		if _, err := ReadLinkDesktopFontInfoName(f.p); err != f.fail {
			t.Fatal(err)
		}
		if f.events[len(f.events)-1] != stage {
			t.Fatal(f.events)
		}
	}
}
func TestDesktopFontReadonlyIncrementNamePendingLengthAndElement(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
	f.p.StringArrayLength = nil
	if _, err := ReadLinkDesktopFontInfoName(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if f.events[len(f.events)-1] != "cast-array" {
		t.Fatal(f.events)
	}
	f = desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
	f.p.StringArrayItem = nil
	if _, err := ReadLinkDesktopFontInfoName(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if f.events[len(f.events)-1] != "array-length" {
		t.Fatal(f.events)
	}
}

func TestDesktopFontReadonlyIncrementSizeUnsetReadsStaticEmptyOnly(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.p.ViewState, f.p.StateItem, f.p.UnboxFontUnit = nil, nil, nil
	got, err := ReadLinkDesktopFontInfoSize(f.p)
	if err != nil || got != (LinkDesktopStyleFontUnitValue{}) {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024", "font-empty")
}
func TestDesktopFontReadonlyIncrementSizeSetPreservesAllRawFields(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 1024
	value := LinkDesktopStyleFontUnitValue{Type: -19, Value: LinkDesktopStyleUnitValue{Type: 9, Value: 7.25}}
	f.a.bag.items["Font_Size"] = desktopFontReadonlyIncrementSizeBox{value}
	f.p.FontUnitEmpty = nil
	got, err := ReadLinkDesktopFontInfoSize(f.p)
	if err != nil || got != value {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024", "owner:a", "state:a", "item:a:Font_Size", "unbox-size")
}
func TestDesktopFontReadonlyIncrementSizeNullAndUnitBoxAreNotEmpty(t *testing.T) {
	for _, c := range []struct {
		value any
		kind  string
	}{{nil, "NullReferenceException"}, {LinkDesktopStyleUnitValue{}, "InvalidCastException"}, {LinkDesktopStyleFontUnitValue{}, "InvalidCastException"}} {
		f := desktopFontReadonlyIncrementNew(t)
		f.a.bits = 1024
		f.a.bag.items["Font_Size"] = c.value
		_, err := ReadLinkDesktopFontInfoSize(f.p)
		desktopFontReadonlyIncrementException(t, err, c.kind)
		if f.events[len(f.events)-1] != "unbox-size" {
			t.Fatal(f.events)
		}
	}
}
func TestDesktopFontReadonlyIncrementSizeFreshOwnerNoSecondBitTest(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 1024
	value := LinkDesktopStyleFontUnitValue{Type: 10}
	f.b.bag.items["Font_Size"] = desktopFontReadonlyIncrementSizeBox{value}
	f.hook = func(stage string) error {
		if stage == "isset:a:1024" {
			f.font.owner = f.b
		}
		return nil
	}
	got, err := ReadLinkDesktopFontInfoSize(f.p)
	if err != nil || got != value {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024", "owner:b", "state:b", "item:b:Font_Size", "unbox-size")
}
func TestDesktopFontReadonlyIncrementSizeEmptyStaticFailureAndPending(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.failAt = "font-empty"
	if _, err := ReadLinkDesktopFontInfoSize(f.p); err != f.fail {
		t.Fatal(err)
	}
	f.events = nil
	f.p.FontUnitEmpty = nil
	if _, err := ReadLinkDesktopFontInfoSize(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024")
}
func TestDesktopFontReadonlyIncrementSizeUnboxPendingAfterStateRead(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 1024
	f.p.UnboxFontUnit = nil
	if _, err := ReadLinkDesktopFontInfoSize(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024", "owner:a", "state:a", "item:a:Font_Size")
}

func TestDesktopFontReadonlyIncrementToStringSizeCultureFormatNameOrder(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("Arial"))
	got, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "Arial, 12pt")
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringEmptySizeStillReadsName(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("Arial"))
	f.sizeText = legacy.Text{}
	got, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "Arial")
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringEmptySizeReturnsNullName(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, nil)
	f.sizeText = legacy.Text{}
	got, err := FormatLinkDesktopFontInfo(f.p)
	if err != nil || got != nil {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringNonemptySizeEmptyNameReturnsSize(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, legacy.Text{})
	got, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "12pt")
	if &got[0] != &f.sizeText[0] {
		t.Fatal("size-only result cloned")
	}
}
func TestDesktopFontReadonlyIncrementToStringNullSizeFailsAfterName(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
	f.sizeText = nil
	_, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementException(t, err, "NullReferenceException")
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringNonemptySizeNullNameThrows(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, nil)
	_, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementException(t, err, "NullReferenceException")
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringNameErrorWinsOverNullSize(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, nil)
	f.sizeText = nil
	f.failAt = "array-item:0"
	if _, err := FormatLinkDesktopFontInfo(f.p); err != f.fail {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()...)
}
func TestDesktopFontReadonlyIncrementToStringEarlierErrorsStopBeforeName(t *testing.T) {
	want := desktopFontReadonlyIncrementFormatTrace()
	for _, index := range []int{5, 6, 7} {
		f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
		f.failAt = want[index]
		if _, err := FormatLinkDesktopFontInfo(f.p); err != f.fail {
			t.Fatal(err)
		}
		desktopFontReadonlyIncrementTrace(t, f, want[:index+1]...)
	}
}
func TestDesktopFontReadonlyIncrementToStringMissingCultureAndFormatterAreLazy(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
	f.p.InvariantCulture = nil
	if _, err := FormatLinkDesktopFontInfo(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()[:6]...)
	f = desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("name"))
	f.p.FontUnitToStringWithCulture = nil
	if _, err := FormatLinkDesktopFontInfo(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, desktopFontReadonlyIncrementFormatTrace()[:7]...)
}
func TestDesktopFontReadonlyIncrementToStringFormattingCanChangeNameOwner(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("old"))
	f.b.bits = 512
	f.b.bag.items["Font_Names"] = &desktopFontReadonlyIncrementArray{values: []legacy.Text{desktopFontReadonlyIncrementText("new")}}
	f.hook = func(stage string) error {
		if stage == "font-format:1" {
			f.font.owner = f.b
		}
		return nil
	}
	got, err := FormatLinkDesktopFontInfo(f.p)
	desktopFontReadonlyIncrementResult(t, got, err, "new, 12pt")
	want := append(desktopFontReadonlyIncrementFormatTrace()[:8], "owner:b", "isset:b:512", "owner:b", "state:b", "item:b:Font_Names", "cast-array", "array-length", "array-item:0")
	desktopFontReadonlyIncrementTrace(t, f, want...)
}
func TestDesktopFontReadonlyIncrementToStringUTF16PreservesSurrogates(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, legacy.Text{0xD800, 0, 'A'})
	f.sizeText = legacy.Text{0xDC00}
	got, err := FormatLinkDesktopFontInfo(f.p)
	if err != nil || !reflect.DeepEqual(got, legacy.Text{0xD800, 0, 'A', ',', ' ', 0xDC00}) {
		t.Fatal(got, err)
	}
}

func TestDesktopFontReadonlyIncrementValueBindingUsesCultureOverload(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("Arial"))
	h := LinkDesktopStyleValueFormatHost{
		CurrentCulture: func() (any, error) { t.Fatal("unexpected CurrentCulture"); return nil, nil },
		ConvR4: func(v float64) (float32, error) {
			if v != 12 {
				t.Fatal(v)
			}
			return float32(v), f.step("conv.r4")
		},
		SingleToString: func(v float32, provider any) (legacy.Text, error) {
			if v != 12 || provider != f.culture {
				t.Fatal(v, provider)
			}
			return desktopFontReadonlyIncrementText("12"), f.step("single-format")
		},
	}
	p := LinkDesktopFontInfoValueFormatSteps(f.p, h)
	got, err := FormatLinkDesktopFontInfo(p)
	desktopFontReadonlyIncrementResult(t, got, err, "Arial, 12pt")
	want := append(desktopFontReadonlyIncrementFormatTrace()[:7], "conv.r4", "single-format")
	want = append(want, desktopFontReadonlyIncrementFormatTrace()[8:]...)
	desktopFontReadonlyIncrementTrace(t, f, want...)
	if f.p.FontUnitToStringWithCulture == nil {
		t.Fatal("input steps mutated")
	}
}
func TestDesktopFontReadonlyIncrementValueBindingEmptyStillGetsInvariantAndName(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	p := LinkDesktopFontInfoValueFormatSteps(f.p, LinkDesktopStyleValueFormatHost{})
	got, err := FormatLinkDesktopFontInfo(p)
	desktopFontReadonlyIncrementResult(t, got, err, "")
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:1024", "font-empty", "invariant", "owner:a", "isset:a:512", "new-array:0", "array-length")
}
func TestDesktopFontReadonlyIncrementStyleBindingUsesPassedFontNotStoredFont(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.b.bits = 512 | 1024 | 2048
	array := &desktopFontReadonlyIncrementArray{values: []legacy.Text{desktopFontReadonlyIncrementText("B")}}
	f.b.bag.items["Font_Names"] = array
	f.b.bag.items["Font_Size"] = desktopFontReadonlyIncrementSizeBox{LinkDesktopStyleFontUnitValue{Type: 10}}
	f.b.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{true}
	other := &desktopFontReadonlyIncrementFont{owner: f.b}
	p := LinkDesktopFontInfoStyleRenderSteps(LinkDesktopStyleRenderSteps{}, f.p, func(object any) ([]legacy.Text, error) {
		if object != array {
			t.Fatal("array identity")
		}
		return object.(*desktopFontReadonlyIncrementArray).values, nil
	})
	names, err := p.FontNames(other)
	if err != nil || names[0].String() != "B" {
		t.Fatal(names, err)
	}
	size, err := p.FontSize(other)
	if err != nil || size.(LinkDesktopStyleFontUnitValue).Type != 10 {
		t.Fatal(size, err)
	}
	bold, err := p.FontBoolean(other, "Bold")
	if err != nil || !bold || f.p.Font != f.font {
		t.Fatal(bold, err, f.p.Font)
	}
}
func TestDesktopFontReadonlyIncrementStyleBindingArrayViewAliasesLiveElements(t *testing.T) {
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("before"))
	array := f.a.bag.items["Font_Names"].(*desktopFontReadonlyIncrementArray)
	p := LinkDesktopFontInfoStyleRenderSteps(LinkDesktopStyleRenderSteps{}, f.p, func(object any) ([]legacy.Text, error) {
		return object.(*desktopFontReadonlyIncrementArray).values, nil
	})
	names, err := p.FontNames(f.font)
	if err != nil {
		t.Fatal(err)
	}
	array.values[0] = desktopFontReadonlyIncrementText("after")
	if names[0].String() != "after" {
		t.Fatal("view cloned", names)
	}
}
func TestDesktopFontReadonlyIncrementStyleBindingPreservesOtherCallbacksAndInput(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	calls := []string{}
	old := LinkDesktopStyleRenderSteps{Style: "style", Writer: "writer", Resolver: "resolver",
		FontNames:        func(any) ([]legacy.Text, error) { calls = append(calls, "old-names"); return nil, nil },
		ViewState:        func(any) (any, error) { calls = append(calls, "state"); return "state", nil },
		FontUnitIsEmpty:  func(any) (bool, error) { calls = append(calls, "is-empty"); return true, nil },
		FontUnitToString: func(any, any) (legacy.Text, error) { calls = append(calls, "provider-format"); return nil, nil },
	}
	p := LinkDesktopFontInfoStyleRenderSteps(old, f.p, nil)
	if p.Style != old.Style || p.Writer != old.Writer || p.Resolver != old.Resolver {
		t.Fatal("object identity replaced")
	}
	_, _ = p.ViewState(p.Style)
	_, _ = p.FontUnitIsEmpty(nil)
	_, _ = p.FontUnitToString(nil, nil)
	_, _ = old.FontNames(nil)
	if !reflect.DeepEqual(calls, []string{"state", "is-empty", "provider-format", "old-names"}) {
		t.Fatal(calls)
	}
}
func TestDesktopFontReadonlyIncrementStyleBindingViewPendingAfterArrayRead(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	p := LinkDesktopFontInfoStyleRenderSteps(LinkDesktopStyleRenderSteps{}, f.p, nil)
	if _, err := p.FontNames(f.font); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "isset:a:512", "new-array:0")
}
func TestDesktopFontReadonlyIncrementStyleBindingGetterErrorSkipsView(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 512
	f.a.bag.items["Font_Names"] = []any{"wrong"}
	p := LinkDesktopFontInfoStyleRenderSteps(LinkDesktopStyleRenderSteps{}, f.p, func(any) ([]legacy.Text, error) {
		t.Fatal("view entered after cast failed")
		return nil, nil
	})
	_, err := p.FontNames(f.font)
	desktopFontReadonlyIncrementException(t, err, "InvalidCastException")
}
func TestDesktopFontReadonlyIncrementActualStyleFillReadsReadonlyFont(t *testing.T) {
	style := desktopStyleIncrementNew(t)
	f := desktopFontReadonlyIncrementNamed(t, desktopFontReadonlyIncrementText("Arial"))
	f.a.bits |= 2048
	f.a.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{true}
	style.p.SetBits = func(any) (int32, error) { return f.a.bits, nil }
	style.p.Font = func(any) (any, error) { return f.font, nil }
	p := LinkDesktopFontInfoStyleRenderSteps(style.p, f.p, func(object any) ([]legacy.Text, error) {
		return object.(*desktopFontReadonlyIncrementArray).values, nil
	})
	p.FontUnitIsEmpty = func(value any) (bool, error) {
		return LinkDesktopStyleFontUnitIsEmpty(value.(LinkDesktopStyleFontUnitValue)), nil
	}
	p.FontUnitToString = func(value, provider any) (legacy.Text, error) {
		if provider != "invariant" {
			t.Fatal(provider)
		}
		return FormatLinkDesktopStyleFontUnitWithProvider(value.(LinkDesktopStyleFontUnitValue), provider, LinkDesktopStyleValueFormatHost{
			ConvR4:         func(v float64) (float32, error) { return float32(v), nil },
			SingleToString: func(float32, any) (legacy.Text, error) { return desktopFontReadonlyIncrementText("12"), nil },
		})
	}
	c := NewLinkDesktopCssStyleCollection(style.css.host, nil)
	if err := FillLinkDesktopStyleAttributes(p, c, p.Resolver); err != nil {
		t.Fatal(err)
	}
	items := desktopStyleIncrementItems(t, c)
	if items[7].String() != "Arial" || items[8].String() != "12pt" || items[10].String() != "bold" {
		t.Fatal(items)
	}
}

func TestDesktopFontReadonlyIncrementStyleStateBindingForwardsFreshOwner(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	f.a.bits = 2048
	f.b.bag.items["Font_Bold"] = desktopFontReadonlyIncrementBoolBox{true}
	p := LinkDesktopFontInfoStyleStateSteps(f.p, LinkDesktopStyleRenderSteps{
		Style: "not-the-owner",
		SetBits: func(owner any) (int32, error) {
			if owner != f.a {
				t.Fatal(owner)
			}
			bits := owner.(*desktopFontReadonlyIncrementStyle).bits
			f.font.owner = f.b
			return bits, f.step("style-bits:a")
		},
		ViewState: f.p.ViewState, StateItem: f.p.StateItem,
	})
	got, err := ReadLinkDesktopFontInfoBold(p)
	if err != nil || !got {
		t.Fatal(got, err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a", "style-bits:a", "owner:b", "state:b", "item:b:Font_Bold", "unbox-bool")
}
func TestDesktopFontReadonlyIncrementStyleStateBindingBitFailureAndPendingAreLazy(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	p := LinkDesktopFontInfoStyleStateSteps(f.p, LinkDesktopStyleRenderSteps{})
	if _, err := ReadLinkDesktopFontInfoBold(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a")
	f.events = nil
	p = LinkDesktopFontInfoStyleStateSteps(f.p, LinkDesktopStyleRenderSteps{
		SetBits: func(any) (int32, error) { return 2048, f.fail },
	})
	if _, err := ReadLinkDesktopFontInfoBold(p); err != f.fail {
		t.Fatal(err)
	}
	desktopFontReadonlyIncrementTrace(t, f, "owner:a")
}
func TestDesktopFontReadonlyIncrementStyleStateBindingDoesNotReplaceValueAdapters(t *testing.T) {
	f := desktopFontReadonlyIncrementNew(t)
	p := LinkDesktopFontInfoStyleStateSteps(f.p, LinkDesktopStyleRenderSteps{
		SetBits: func(any) (int32, error) { return 0, nil },
	})
	owner, err := ReadLinkDesktopFontInfoOwner(p)
	if err != nil || owner != f.a || p.Font != f.p.Font {
		t.Fatal(owner, err)
	}
	got, err := ReadLinkDesktopFontInfoName(p)
	desktopFontReadonlyIncrementResult(t, got, err, "")
	size, err := ReadLinkDesktopFontInfoSize(p)
	if err != nil || size != (LinkDesktopStyleFontUnitValue{}) {
		t.Fatal(size, err)
	}
	culture, err := p.InvariantCulture()
	if err != nil || culture != f.culture {
		t.Fatal(culture, err)
	}
	got, err = p.FontUnitToStringWithCulture(size, culture)
	desktopFontReadonlyIncrementResult(t, got, err, "12pt")
	if p.ViewState != nil || p.StateItem != nil || f.p.ViewState == nil {
		t.Fatal("state callbacks/input mutation")
	}
}
