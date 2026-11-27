package httpapp

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type linkDesktopUnitNewFixtureException struct {
	Kind string
	Text legacy.Text
}

func (e *linkDesktopUnitNewFixtureException) Error() string { return e.Kind + ": " + e.Text.String() }

type linkDesktopUnitNewFixture struct {
	P                  linkDesktopUnitInputRuntime
	Trace              []string
	Culture, Invariant *struct{ Label string }
	Number             func(legacy.Text) (any, error)
	Key                string
	Args               []any
}

// Explicit ASCII casing/culture/raw Single/resource/conv fixtures. This is
// not a CLR2 numeric/casing oracle or a production culture implementation.
func linkDesktopUnitNewFixtureMake(t *testing.T) *linkDesktopUnitNewFixture {
	t.Helper()
	f := &linkDesktopUnitNewFixture{Culture: &struct{ Label string }{"culture"}, Invariant: &struct{ Label string }{"invariant"}}
	f.Number = func(text legacy.Text) (any, error) {
		values := map[string]float32{"610": 610, "300": 300, "12.5": 12.5, "1": 1, "1,25": 1.25, "-1.9": -1.9, "32767.5": 32767.5, "32767.9999": float32(32767.9999), "-32768.5": -32768.5}
		if value, ok := values[text.String()]; ok {
			return value, nil
		}
		return nil, &linkDesktopUnitNewFixtureException{Kind: "System.FormatException", Text: legacy.TextFromString("Single fixture failure")}
	}
	f.P = linkDesktopUnitInputRuntime{
		CurrentCulture:   func() (any, error) { f.Trace = append(f.Trace, "current"); return f.Culture, nil },
		InvariantCulture: func() (any, error) { f.Trace = append(f.Trace, "invariant"); return f.Invariant, nil },
		ToLower: func(text legacy.Text, culture any) (legacy.Text, error) {
			f.Trace = append(f.Trace, "lower")
			if culture != f.Invariant {
				t.Fatal("invariant identity changed")
			}
			out := slices.Clone(text)
			for i, char := range out {
				if char > 127 {
					return nil, linkDesktopStateObjectPending("unconfigured fixture CLR2 casing")
				}
				if char >= 'A' && char <= 'Z' {
					out[i] += 'a' - 'A'
				}
			}
			return out, nil
		},
		NewSingleConverter: func() (any, error) {
			f.Trace = append(f.Trace, "new")
			return &struct{ Label string }{"SingleConverter"}, nil
		},
		ConvertFromString: func(converter, context, culture any, text legacy.Text) (any, error) {
			f.Trace = append(f.Trace, "convert:"+text.String())
			if converter == nil || context != nil || culture != f.Culture {
				t.Fatal("three-arg conversion identities changed")
			}
			return f.Number(text)
		},
		PixelInt32: func(value float64) (int32, error) {
			f.Trace = append(f.Trace, "pixel")
			if math.IsNaN(value) || math.IsInf(value, 0) || value >= 2147483648 || value < -2147483648 {
				return math.MinInt32, nil
			}
			return int32(math.Trunc(value)), nil
		},
		UnitTypeToString: func(kind int32) (legacy.Text, error) {
			f.Trace = append(f.Trace, "enum")
			return legacy.TextFromString("fixture UnitType"), nil
		},
		ResourceString: func(key string, args []any) (legacy.Text, error) {
			f.Trace = append(f.Trace, "resource:"+key)
			f.Key, f.Args = key, args
			return legacy.TextFromString("fixture " + key), nil
		},
		NewFormatException: func(text legacy.Text) error {
			f.Trace = append(f.Trace, "format")
			return &linkDesktopUnitNewFixtureException{Kind: "System.FormatException", Text: slices.Clone(text)}
		},
		NewArgumentOutOfRange: func(text legacy.Text) error {
			f.Trace = append(f.Trace, "range")
			return &linkDesktopUnitNewFixtureException{Kind: "System.ArgumentOutOfRangeException", Text: slices.Clone(text)}
		},
	}
	return f
}

func TestLinkDesktopUnitNewTypeDispatch(t *testing.T) {
	f := linkDesktopUnitNewFixtureMake(t)
	for _, row := range []struct {
		Text legacy.Text
		Kind int32
	}{{nil, 1}, {legacy.Text{}, 1}, {legacy.TextFromString("px"), 1}, {legacy.TextFromString("pt"), 2}, {legacy.TextFromString("pc"), 3}, {legacy.TextFromString("in"), 4}, {legacy.TextFromString("mm"), 5}, {legacy.TextFromString("cm"), 6}, {legacy.TextFromString("%"), 7}, {legacy.TextFromString("em"), 8}, {legacy.TextFromString("ex"), 9}} {
		if got, err := f.P.typeFromString(row.Text); err != nil || got != row.Kind {
			t.Fatal("type dispatch changed", got, err)
		}
	}
	if len(f.Trace) != 0 {
		t.Fatal("type dispatch queried culture/converter", f.Trace)
	}
	for _, value := range []legacy.Text{legacy.TextFromString("PX"), legacy.TextFromString(" px "), {0xD800}} {
		var failure *linkDesktopUnitNewFixtureException
		if _, err := f.P.typeFromString(value); !errors.As(err, &failure) || failure.Kind != "System.ArgumentOutOfRangeException" || failure.Text.String() != "value" {
			t.Fatal("invalid suffix exception changed", err)
		}
	}
}

func TestLinkDesktopUnitNewEmptyEntryOrder(t *testing.T) {
	f := linkDesktopUnitNewFixtureMake(t)
	for _, value := range []legacy.Text{nil, legacy.Text{}} {
		got, err := f.P.newString(value)
		if err != nil || got != (auth.LinkDesktopFreeTextBoxToolbarUnit{}) {
			t.Fatal("empty String constructor changed", got, err)
		}
	}
	if !slices.Equal(f.Trace, []string{"current", "current"}) {
		t.Fatal("String entry failed to obtain culture on empty", f.Trace)
	}
	target := render.LinkDesktopStyleUnitValue{Type: 9, Value: 88}
	if err := (linkDesktopUnitInputRuntime{}).construct(&target, nil, nil, 7); err != nil || target != (render.LinkDesktopStyleUnitValue{}) {
		t.Fatal("three-arg empty path accessed culture", target, err)
	}
	stop := errors.New("current acquisition failure")
	f.P.CurrentCulture = func() (any, error) { return nil, stop }
	if _, err := f.P.newString(nil); !errors.Is(err, stop) {
		t.Fatal("empty path concealed String-entry failure", err)
	}
}

func TestLinkDesktopUnitNewConstructorFlow(t *testing.T) {
	for _, row := range []struct {
		Input  string
		Kind   int32
		Number float64
	}{{"12.5PX", 1, 12}, {"12.5PT", 2, 12.5}, {"12.5PC", 3, 12.5}, {"12.5IN", 4, 12.5}, {"12.5MM", 5, 12.5}, {"12.5CM", 6, 12.5}, {"12.5%", 7, 12.5}, {"12.5EM", 8, 12.5}, {"12.5EX", 9, 12.5}, {"12.5", 1, 12}, {"1,25pt", 2, 1.25}, {"-1.9px", 1, -1}, {"1 px", 1, 1}} {
		f := linkDesktopUnitNewFixtureMake(t)
		got, err := f.P.newString(legacy.TextFromString("\uFEFF" + row.Input + "\uFEFF"))
		if err != nil || got.Type != row.Kind || got.Value != row.Number {
			t.Fatal("String/three-arg flow changed", row, got, err)
		}
		if !slices.Equal(f.Trace[:4], []string{"current", "invariant", "lower", "new"}) {
			t.Fatal("culture/trim/lower/construction order changed", f.Trace)
		}
	}
	f := linkDesktopUnitNewFixtureMake(t)
	target := render.LinkDesktopStyleUnitValue{}
	if err := f.P.construct(&target, legacy.TextFromString("12.5"), f.Culture, 7); err != nil || target.Type != 7 || target.Value != 12.5 || f.Trace[0] != "invariant" {
		t.Fatal("supplied culture/default type ignored", target, f.Trace, err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	if err := f.P.construct(&target, legacy.TextFromString("1pt"), nil, 8); err != nil || !slices.Equal(f.Trace[:3], []string{"current", "invariant", "lower"}) {
		t.Fatal("null three-arg culture fallback changed", f.Trace, err)
	}
}

func TestLinkDesktopUnitNewExceptionFrontiers(t *testing.T) {
	f := linkDesktopUnitNewFixtureMake(t)
	target := render.LinkDesktopStyleUnitValue{Type: 6, Value: 33}
	var failure *linkDesktopUnitNewFixtureException
	if err := f.P.construct(&target, legacy.TextFromString("  +1px  "), f.Culture, 2); !errors.As(err, &failure) || f.Key != "UnitParseNoDigits" || target.Type != 6 || target.Value != 33 || f.Args[0].(legacy.Text).String() != "  +1px  " {
		t.Fatal("no-digits ordering/raw resource argument changed", target, err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	if err := f.P.construct(&target, legacy.TextFromString("1e2px"), f.Culture, 2); !errors.As(err, &failure) || failure.Kind != "System.ArgumentOutOfRangeException" || target.Type != 6 || f.Key != "" {
		t.Fatal("suffix error was caught as numeric", target, err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	stop := errors.New("lower fixture failure")
	f.P.ToLower = func(legacy.Text, any) (legacy.Text, error) { return nil, stop }
	if err := f.P.construct(&target, legacy.TextFromString("1px"), f.Culture, 2); !errors.Is(err, stop) || f.Key != "" {
		t.Fatal("lower failure entered numeric catch", err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	f.P.NewSingleConverter = func() (any, error) { return nil, stop }
	if err := f.P.construct(&target, legacy.TextFromString("1pt"), f.Culture, 1); !errors.As(err, &failure) || failure.Kind != "System.FormatException" || errors.Is(err, stop) || target.Type != 2 || target.Value != 33 || f.Key != "UnitParseNumericPart" {
		t.Fatal("constructor catch Object/partial fields/fresh error changed", target, err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	f.Number = func(legacy.Text) (any, error) { return float64(12.5), nil }
	if _, err := f.P.newString(legacy.TextFromString("12.5pt")); !errors.As(err, &failure) || f.Key != "UnitParseNumericPart" {
		t.Fatal("wrong Single box accepted", err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	f.P.PixelInt32 = nil
	if err := f.P.construct(&target, legacy.TextFromString("12.5px"), f.Culture, 2); !errors.Is(err, errLinkDesktopStateObjectPending) || target.Type != 1 || target.Value != 12.5 || f.Key != "" {
		t.Fatal("missing primitive became native format failure", target, err)
	}
	f = linkDesktopUnitNewFixtureMake(t)
	f.Number = func(legacy.Text) (any, error) { return nil, stop }
	f.P.ResourceString = func(string, []any) (legacy.Text, error) { return nil, stop }
	if _, err := f.P.newString(legacy.TextFromString("1pt")); !errors.Is(err, stop) {
		t.Fatal("resource exception was recaught", err)
	}
}

func TestLinkDesktopUnitNewSingleAndBounds(t *testing.T) {
	for _, input := range []string{"32767.9999pt", "32767.9999px", "-32768.5ex", "32767.5pt"} {
		f := linkDesktopUnitNewFixtureMake(t)
		var failure *linkDesktopUnitNewFixtureException
		if _, err := f.P.newString(legacy.TextFromString(input)); !errors.As(err, &failure) || failure.Kind != "System.ArgumentOutOfRangeException" || f.Key != "" {
			t.Fatal("final range was numeric-caught", input, err)
		}
	}
	f := linkDesktopUnitNewFixtureMake(t)
	if got, err := f.P.newString(legacy.TextFromString("32767.5px")); err != nil || got.Value != 32767 {
		t.Fatal("pixel truncation happened after final range", got, err)
	}
	f.Number = func(legacy.Text) (any, error) { return float32(math.NaN()), nil }
	if got, err := f.P.newString(legacy.TextFromString("1pt")); err != nil || !math.IsNaN(got.Value) {
		t.Fatal("source ble.un NaN branch rejected", got, err)
	}
	if _, err := f.P.newString(legacy.TextFromString("1px")); err == nil || f.Key != "" {
		t.Fatal("fixture unchecked conv/range frontier changed", err)
	}
}

func TestLinkDesktopUnitNewTypedBoxes(t *testing.T) {
	f := linkDesktopUnitNewFixtureMake(t)
	p := bindLinkDesktopFreeTextBoxUnitValues(bindLinkDesktopFreeTextBoxColorValues(bindLinkDesktopFreeTextBoxConfiguration(auth.LinkDesktopFreeTextBoxConfigurationSteps{}, &linkDesktopControlState{})), f.P)
	value := auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Web.UI.WebControls.Unit", Unit: auth.LinkDesktopFreeTextBoxToolbarUnit{Type: 7, Value: math.Copysign(0, -1)}}
	boxed, err := p.Box(value)
	if err != nil {
		t.Fatal(err)
	}
	address, err := p.Unbox(boxed, value.Type)
	if err != nil {
		t.Fatal(err)
	}
	box := boxed.(*linkDesktopStyleUnitBox)
	box.Value.Value = 1.75
	got, err := p.ReadUnboxed(address, "ldobj", value.Type)
	if err != nil || got.Unit.Type != 7 || got.Unit.Value != 1.75 {
		t.Fatal("Unit address/ldobj did not observe actual box", got, err)
	}
	got.Unit.Value = 9
	if box.Value.Value != 1.75 {
		t.Fatal("Unit ldobj result aliased storage")
	}
	for _, wrong := range []any{int32(1), legacy.TextFromString("1px"), &linkDesktopFreeTextBoxColorBox{}} {
		if _, err := p.Unbox(wrong, value.Type); err == nil {
			t.Fatal("wrong CLR box accepted as Unit")
		}
	}
	var nullUnit *linkDesktopStyleUnitBox
	if _, err := p.Unbox(nullUnit, value.Type); err == nil {
		t.Fatal("typed null Unit accepted")
	}
	if _, err := p.ReadUnboxed(address, "ldind.i4", value.Type); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("wrong Unit load opcode accepted", err)
	}
	color, err := p.Box(auth.LinkDesktopFreeTextBoxConfigurationValue{Type: "System.Drawing.Color", Color: auth.LinkDesktopFreeTextBoxToolbarColor{State: 8, Name: legacy.Text{0xD800}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Unbox(color, "System.Drawing.Color"); err != nil {
		t.Fatal("Unit overlay broke Color identity", err)
	}
}

func TestLinkDesktopUnitNewSameControlDefaults(t *testing.T) {
	_, h := linkDesktopFTBStyleNewFixture(t)
	f := linkDesktopUnitNewFixtureMake(t)
	if err := bindLinkDesktopFreeTextBoxStyleUnitInput(h, f.P); err != nil {
		t.Fatal(err)
	}
	if err := bindLinkDesktopFreeTextBoxStyleUnitInput(h, f.P); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unit provider was overwritten", err)
	}
	bag := h.Binding.Control.Bag
	before := len(bag.Entries)
	for _, row := range []struct {
		Key   string
		Value float64
	}{{"Width", 610}, {"Height", 300}, {"Width", 610}} {
		got, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(h.Binding.Configuration, row.Key)
		if err != nil || got.Unit.Type != 1 || got.Unit.Value != row.Value || len(bag.Entries) != before || h.Owner.Button != nil || h.Owner.Scrollbar != nil {
			t.Fatal("default Unit wrote state/forced Style", got, err)
		}
	}
	if err := h.track(); err != nil {
		t.Fatal(err)
	}
	unit := auth.LinkDesktopFreeTextBoxToolbarUnit{Type: 7, Value: 1.75}
	if err := auth.SetLinkDesktopFreeTextBoxConfiguration(h.Binding.Configuration, "Width", auth.LinkDesktopFreeTextBoxConfigurationValue{Unit: unit}); err != nil {
		t.Fatal(err)
	}
	count := len(f.Trace)
	got, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(h.Binding.Configuration, "Width")
	if err != nil || got.Unit != unit || len(f.Trace) != count || h.Binding.Control.Bag != bag {
		t.Fatal("stored Unit parsed defaults/copied Control state", got, err)
	}
	saved, err := h.save()
	if err != nil {
		t.Fatal(err)
	}
	_, restored := linkDesktopFTBStyleNewFixture(t)
	if err := bindLinkDesktopFreeTextBoxStyleUnitInput(restored, linkDesktopUnitNewFixtureMake(t).P); err != nil {
		t.Fatal(err)
	}
	if err := restored.track(); err != nil {
		t.Fatal(err)
	}
	if err := restored.load(saved); err != nil {
		t.Fatal(err)
	}
	got, err = auth.ReadLinkDesktopFreeTextBoxConfiguration(restored.Binding.Configuration, "Width")
	if err != nil || got.Unit != unit {
		t.Fatal("same-Control restored Unit was not an exact box", got, err)
	}
	again, err := restored.save()
	if err != nil || !reflect.DeepEqual(saved, again) {
		t.Fatal("typed Unit in-memory envelope changed", err)
	}
}
