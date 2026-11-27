package auth

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func desktopFTBMenuDefaultsIncrementSteps(trace *[]string) LinkDesktopFreeTextBoxMenuArraySteps {
	add := func(value string) {
		if trace != nil {
			*trace = append(*trace, value)
		}
	}
	return LinkDesktopFreeTextBoxMenuArraySteps{
		ViewState: func() (any, error) { add("state"); return "state-owner", nil },
		StateItem: func(bag any, key legacy.Text) (any, error) { add("item:" + key.String()); return nil, nil },
		KnownColor: func(name string) (LinkDesktopFreeTextBoxToolbarColor, error) {
			add("color:" + name)
			// Named-color fixture; it does not prove CLR KnownColor/ARGB values.
			return LinkDesktopFreeTextBoxToolbarColor{State: 1, Name: legacy.TextFromString(name)}, nil
		},
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsThirteenFreshArraysIncrement(t *testing.T) {
	counts := map[string]int{
		"FontFacesMenuList": 13, "FontSizesMenuList": 6,
		"FontForeColorsMenuNames": 21, "FontForeColorsMenuList": 21,
		"FontBackColorsMenuNames": 21, "FontBackColorsMenuList": 21,
		"StyleMenuNames": 0, "StyleMenuList": 0, "InsertHtmlMenuNames": 0, "InsertHtmlMenuList": 0,
		"SymbolsMenuList": 35, "ParagraphMenuNames": 9, "ParagraphMenuList": 9,
	}
	if len(linkDesktopFreeTextBoxMenuDefaults) != len(counts) {
		t.Fatal("all13 original array getters required")
	}
	for property, count := range counts {
		var trace []string
		p := desktopFTBMenuDefaultsIncrementSteps(&trace)
		first, err := ReadLinkDesktopFreeTextBoxMenuArray(p, property)
		if err != nil {
			t.Fatal(property, err)
		}
		second, err := ReadLinkDesktopFreeTextBoxMenuArray(p, property)
		if err != nil || first == second {
			t.Fatal("fresh arrays, including zero-length arrays", property, err)
		}
		switch first := first.(type) {
		case *LinkDesktopFreeTextBoxStringArray:
			if len(first.Values) != count || first.Values == nil {
				t.Fatal(property, first)
			}
			if count > 0 {
				first.Values[0][0] = 'X'
				if reflect.DeepEqual(first.Values[0], second.(*LinkDesktopFreeTextBoxStringArray).Values[0]) {
					t.Fatal("default UTF16 mutable fixture cannot share elements", property)
				}
			}
		case *LinkDesktopFreeTextBoxColorArray:
			if len(first.Values) != count || first.Values[0].Name.String() != "Black" {
				t.Fatal(property, first)
			}
		default:
			t.Fatal(property, first)
		}
		if len(trace) < 4 || trace[0] != "state" || trace[1] != "item:"+property {
			t.Fatal(property, trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsGoldenTextIncrement(t *testing.T) {
	p := desktopFTBMenuDefaultsIncrementSteps(nil)
	get := func(property string) []string {
		t.Helper()
		array, err := ReadLinkDesktopFreeTextBoxMenuArray(p, property)
		if err != nil {
			t.Fatal(err)
		}
		result := []string{}
		for _, text := range array.(*LinkDesktopFreeTextBoxStringArray).Values {
			result = append(result, text.String())
		}
		return result
	}
	faces := []string{"Arial", "Courier New", "Garamond", "Georgia", "Tahoma", "Times New Roman", "Verdana", "\u5b8b\u4f53", "\u5e7c\u5706", "\u6977\u4f53_GB2312", "\u4eff\u5b8b_GB2312", "\u9ed1\u4f53", "\u96b6\u4e66"}
	if !reflect.DeepEqual(get("FontFacesMenuList"), faces) || !reflect.DeepEqual(get("FontSizesMenuList"), []string{"1", "2", "3", "4", "5", "6"}) {
		t.Fatal("font defaults differ")
	}
	symbols := get("SymbolsMenuList")
	if symbols[5] != "&#161" || symbols[9] != "-" || symbols[34] != "&#215;" {
		t.Fatal("preserve malformed entity and raw dash", symbols)
	}
	if !reflect.DeepEqual(get("ParagraphMenuList"), []string{"<body>", "<h1>", "<h2>", "<h3>", "<h4>", "<h5>", "<h6>", "<pre>", "<address>"}) {
		t.Fatal("paragraph tags differ")
	}
	if !reflect.DeepEqual(get("FontForeColorsMenuNames"), get("FontBackColorsMenuNames")) {
		t.Fatal("original names palettes match")
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsColorGetterOrderIncrement(t *testing.T) {
	want := []string{"Black", "Gray", "DarkGray", "LightGray", "White", "Aquamarine", "Blue", "Navy", "Purple", "DeepPink", "Violet", "Pink", "DarkGreen", "Green", "YellowGreen", "Yellow", "Orange", "Red", "Brown", "BurlyWood", "Beige"}
	for _, property := range []string{"FontForeColorsMenuList", "FontBackColorsMenuList"} {
		var trace []string
		array, err := ReadLinkDesktopFreeTextBoxMenuArray(desktopFTBMenuDefaultsIncrementSteps(&trace), property)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, value := range array.(*LinkDesktopFreeTextBoxColorArray).Values {
			got = append(got, value.Name.String())
		}
		if !reflect.DeepEqual(got, want) || len(trace) != 23 {
			t.Fatal(property, got, trace)
		}
		for index, name := range want {
			if trace[index+2] != "color:"+name {
				t.Fatal(trace)
			}
		}
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsStoredArrayIdentityIncrement(t *testing.T) {
	for _, property := range []string{"FontFacesMenuList", "FontForeColorsMenuList"} {
		stored := &struct{ Identity string }{Identity: property}
		var trace []string
		p := desktopFTBMenuDefaultsIncrementSteps(&trace)
		p.StateItem = func(bag any, key legacy.Text) (any, error) {
			if bag != "state-owner" || key.String() != property {
				t.Fatal(bag, key)
			}
			return stored, nil
		}
		p.CastArray = func(value any, arrayType string) (any, error) {
			trace = append(trace, "cast:"+arrayType)
			if value != stored {
				t.Fatal(value)
			}
			return value, nil
		}
		value, err := ReadLinkDesktopFreeTextBoxMenuArray(p, property)
		if err != nil || value != stored || len(trace) != 2 || trace[1] != "cast:"+linkDesktopFreeTextBoxMenuDefaults[property].elementType+"[]" {
			t.Fatal(value, err, trace)
		}
		failure := errors.New("original castclass failure fixture")
		p.CastArray = func(any, string) (any, error) { return nil, failure }
		if _, err := ReadLinkDesktopFreeTextBoxMenuArray(p, property); err != failure {
			t.Fatal("stored invalid type is not replaced by defaults", err)
		}
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsColorAddressBeforeGetterIncrement(t *testing.T) {
	var trace []string
	p := desktopFTBMenuDefaultsIncrementSteps(&trace)
	allocated := &LinkDesktopFreeTextBoxColorArray{Values: make([]LinkDesktopFreeTextBoxToolbarColor, 21)}
	failure := errors.New("original ldelema failure fixture")
	p.NewArray = func(elementType string, length int32) (any, error) {
		if elementType != "System.Drawing.Color" || length != 21 {
			t.Fatal(elementType, length)
		}
		trace = append(trace, "newarr")
		return allocated, nil
	}
	p.ColorElementAddress = func(array any, index int32) (any, error) {
		if array != allocated {
			t.Fatal(array)
		}
		trace = append(trace, "address:"+strconv.Itoa(int(index)))
		if index == 1 {
			return nil, failure
		}
		return &allocated.Values[index], nil
	}
	p.StoreColor = func(address any, value LinkDesktopFreeTextBoxToolbarColor) error {
		trace = append(trace, "stobj")
		*address.(*LinkDesktopFreeTextBoxToolbarColor) = value
		return nil
	}
	if _, err := ReadLinkDesktopFreeTextBoxMenuArray(p, "FontForeColorsMenuList"); err != failure {
		t.Fatal(err)
	}
	want := []string{"state", "item:FontForeColorsMenuList", "newarr", "address:0", "color:Black", "stobj", "address:1"}
	if !reflect.DeepEqual(trace, want) || allocated.Values[0].Name.String() != "Black" || allocated.Values[1].Name != nil {
		t.Fatal(trace, allocated)
	}
}

func TestLinkDesktopFreeTextBoxMenuDefaultsFailureAndPendingIncrement(t *testing.T) {
	p := desktopFTBMenuDefaultsIncrementSteps(nil)
	failure := errors.New("original StateBag failure fixture")
	p.StateItem = func(any, legacy.Text) (any, error) { return nil, failure }
	if _, err := ReadLinkDesktopFreeTextBoxMenuArray(p, "StyleMenuList"); err != failure {
		t.Fatal(err)
	}
	p = desktopFTBMenuDefaultsIncrementSteps(nil)
	p.KnownColor = nil
	if _, err := ReadLinkDesktopFreeTextBoxMenuArray(p, "FontForeColorsMenuList"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal("do not manufacture KnownColor numeric values", err)
	}
	p.NewArray = func(string, int32) (any, error) { return nil, nil }
	if _, err := ReadLinkDesktopFreeTextBoxMenuArray(p, "StyleMenuList"); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal("newarr cannot return CLR null", err)
	}
}

func desktopFTBColorToHtmlIncrementSteps(channels [3]byte, trace *[]string) LinkDesktopFreeTextBoxColorToHtmlSteps {
	add := func(value string) {
		if trace != nil {
			*trace = append(*trace, value)
		}
	}
	return LinkDesktopFreeTextBoxColorToHtmlSteps{
		Channel: func(_ LinkDesktopFreeTextBoxToolbarColor, channel string) (byte, error) {
			add("channel:" + channel)
			index := map[string]int{"R": 0, "G": 1, "B": 2}[channel]
			return channels[index], nil
		},
		ByteToString: func(value byte, format legacy.Text) (legacy.Text, error) {
			add("format:" + format.String())
			if format.String() != "X" {
				return nil, errors.New("wrong uppercase hex format fixture")
			}
			return legacy.TextFromString(strings.ToUpper(strconv.FormatUint(uint64(value), 16))), nil
		},
		StringLength: func(value legacy.Text) (int32, error) {
			add("length:" + value.String())
			return int32(len(value)), nil
		},
	}
}

func TestLinkDesktopFreeTextBoxColorToHtmlSuffixPaddingIncrement(t *testing.T) {
	cases := []struct {
		channels [3]byte
		want     string
	}{
		{[3]byte{1, 2, 3}, "#102030"},
		{[3]byte{10, 11, 12}, "#A0B0C0"},
		{[3]byte{255, 0, 15}, "#FF00F0"},
		{[3]byte{255, 255, 255}, "#FFFFFF"},
		{[3]byte{0, 0, 0}, "#000000"},
	}
	for _, test := range cases {
		value, err := LinkDesktopFreeTextBoxColorToHtml(desktopFTBColorToHtmlIncrementSteps(test.channels, nil), LinkDesktopFreeTextBoxToolbarColor{})
		if err != nil || value.String() != test.want {
			t.Fatal(test.channels, value.String(), err)
		}
	}
	var trace []string
	_, err := LinkDesktopFreeTextBoxColorToHtml(desktopFTBColorToHtmlIncrementSteps([3]byte{1, 2, 3}, &trace), LinkDesktopFreeTextBoxToolbarColor{})
	want := []string{"channel:R", "format:X", "length:1", "channel:G", "format:X", "length:102", "channel:B", "format:X", "length:10203"}
	if err != nil || !reflect.DeepEqual(trace, want) {
		t.Fatal(err, trace)
	}
}

func TestLinkDesktopFreeTextBoxColorToHtmlFailureOrderIncrement(t *testing.T) {
	var trace []string
	p := desktopFTBColorToHtmlIncrementSteps([3]byte{1, 2, 3}, &trace)
	failure := errors.New("original Byte.ToString failure fixture")
	formatCalls := 0
	p.ByteToString = func(value byte, format legacy.Text) (legacy.Text, error) {
		trace = append(trace, "format:"+format.String())
		formatCalls++
		if formatCalls == 2 {
			return nil, failure
		}
		return legacy.TextFromString("1"), nil
	}
	if _, err := LinkDesktopFreeTextBoxColorToHtml(p, LinkDesktopFreeTextBoxToolbarColor{}); err != failure || !reflect.DeepEqual(trace, []string{"channel:R", "format:X", "length:1", "channel:G", "format:X"}) {
		t.Fatal(err, trace)
	}
	p = desktopFTBColorToHtmlIncrementSteps([3]byte{}, nil)
	p.ByteToString = nil
	if _, err := LinkDesktopFreeTextBoxColorToHtml(p, LinkDesktopFreeTextBoxToolbarColor{}); !errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		t.Fatal(err)
	}
}
