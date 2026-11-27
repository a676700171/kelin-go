package auth

import "kelin-go/internal/legacy"

// Pointer-backed array objects keep fresh empty arrays distinct and allow
// persisted arrays to retain their CLR-style identity. These are not state bytes.
type LinkDesktopFreeTextBoxStringArray struct{ Values []legacy.Text }
type LinkDesktopFreeTextBoxColorArray struct {
	Values []LinkDesktopFreeTextBoxToolbarColor
}

type LinkDesktopFreeTextBoxMenuArraySteps struct {
	ViewState func() (any, error)
	StateItem func(bag any, key legacy.Text) (any, error)
	// StateItem returns nil for CLR null; a nonnull object goes through castclass.
	CastArray           func(value any, arrayType string) (any, error)
	NewArray            func(elementType string, length int32) (any, error)
	SetStringElement    func(array any, index int32, value legacy.Text) error
	ColorElementAddress func(array any, index int32) (any, error)
	StoreColor          func(address any, value LinkDesktopFreeTextBoxToolbarColor) error
	KnownColor          func(name string) (LinkDesktopFreeTextBoxToolbarColor, error)
}

type linkDesktopFreeTextBoxMenuDefault struct {
	elementType string
	values      []string
}

// Original array getters: read StateBag once; if nonnull, return the original
// cast array. Otherwise allocate a fresh default without caching in ViewState.
func ReadLinkDesktopFreeTextBoxMenuArray(p LinkDesktopFreeTextBoxMenuArraySteps, property string) (any, error) {
	defaults, known := linkDesktopFreeTextBoxMenuDefaults[property]
	if !known {
		return nil, linkDesktopFreeTextBoxPending("unmapped FreeTextBox menu array getter: " + property)
	}
	if p.ViewState == nil {
		return nil, linkDesktopFreeTextBoxPending("menu array Control.get_ViewState")
	}
	bag, err := p.ViewState()
	if err != nil {
		return nil, err
	}
	if p.StateItem == nil {
		return nil, linkDesktopFreeTextBoxPending("menu array StateBag.get_Item")
	}
	value, err := p.StateItem(bag, legacy.TextFromString(property))
	if err != nil {
		return nil, err
	}
	if value != nil {
		if p.CastArray == nil {
			return nil, linkDesktopFreeTextBoxPending("menu array CLR castclass")
		}
		return p.CastArray(value, defaults.elementType+"[]")
	}
	var array any
	length := int32(len(defaults.values))
	if p.NewArray != nil {
		array, err = p.NewArray(defaults.elementType, length)
		if err != nil {
			return nil, err
		}
	} else if defaults.elementType == "System.String" {
		array = &LinkDesktopFreeTextBoxStringArray{Values: make([]legacy.Text, length)}
	} else {
		array = &LinkDesktopFreeTextBoxColorArray{Values: make([]LinkDesktopFreeTextBoxToolbarColor, length)}
	}
	if array == nil {
		return nil, linkDesktopFreeTextBoxPending("menu newarr adapter returned null")
	}
	for index, literal := range defaults.values {
		if defaults.elementType == "System.String" {
			text := legacy.TextFromString(literal)
			if p.SetStringElement != nil {
				err = p.SetStringElement(array, int32(index), text)
			} else if strings, ok := array.(*LinkDesktopFreeTextBoxStringArray); ok && strings != nil && index < len(strings.Values) {
				strings.Values[index] = text
			} else {
				err = linkDesktopFreeTextBoxPending("menu defaults CLR stelem.ref adapter")
			}
		} else {
			// Original ldelema runs before Color.get_*; retain that address
			// even if a color getter changes the array owner's other fields.
			var address any
			if p.ColorElementAddress != nil {
				address, err = p.ColorElementAddress(array, int32(index))
			} else if colors, ok := array.(*LinkDesktopFreeTextBoxColorArray); ok && colors != nil && index < len(colors.Values) {
				address = &colors.Values[index]
			} else {
				err = linkDesktopFreeTextBoxPending("menu defaults CLR Color ldelema adapter")
			}
			if err != nil {
				return nil, err
			}
			if p.KnownColor == nil {
				return nil, linkDesktopFreeTextBoxPending("System.Drawing.Color.get_" + literal)
			}
			color, failure := p.KnownColor(literal)
			if failure != nil {
				return nil, failure
			}
			if p.StoreColor != nil {
				err = p.StoreColor(address, color)
			} else if target, ok := address.(*LinkDesktopFreeTextBoxToolbarColor); ok && target != nil {
				color.Name = cloneLinkDesktopAddUserSaveText(color.Name)
				*target = color
			} else {
				err = linkDesktopFreeTextBoxPending("menu defaults CLR Color stobj adapter")
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return array, nil
}

type LinkDesktopFreeTextBoxColorToHtmlSteps struct {
	Channel      func(color LinkDesktopFreeTextBoxToolbarColor, channel string) (byte, error)
	ByteToString func(value byte, format legacy.Text) (legacy.Text, error)
	StringLength func(legacy.Text) (int32, error)
}

// Original RVA36544 appends "0" AFTER each accumulated segment when too short.
// Do not replace this with ColorTranslator.ToHtml or standard zero-prefixed RGB.
func LinkDesktopFreeTextBoxColorToHtml(p LinkDesktopFreeTextBoxColorToHtmlSteps, color LinkDesktopFreeTextBoxToolbarColor) (legacy.Text, error) {
	result := legacy.Text{}
	for index, channel := range []string{"R", "G", "B"} {
		if p.Channel == nil {
			return nil, linkDesktopFreeTextBoxPending("Color.get_" + channel)
		}
		component, err := p.Channel(color, channel)
		if err != nil {
			return nil, err
		}
		if p.ByteToString == nil {
			return nil, linkDesktopFreeTextBoxPending("ColorToHtml Byte.ToString")
		}
		formatted, err := p.ByteToString(component, legacy.TextFromString("X"))
		if err != nil {
			return nil, err
		}
		if index == 0 {
			result = cloneLinkDesktopAddUserSaveText(formatted)
		} else {
			// CLR String.Concat treats null operands as empty strings.
			result = append(append(legacy.Text{}, result...), formatted...)
		}
		var length int32
		if p.StringLength != nil {
			length, err = p.StringLength(result)
		} else if result == nil {
			err = linkDesktopAddUserSaveNull("ColorToHtml String.get_Length")
		} else {
			length = int32(len(result))
		}
		if err != nil {
			return nil, err
		}
		if length < int32((index+1)*2) {
			result = append(result, '0')
		}
	}
	return append(legacy.TextFromString("#"), result...), nil
}

var linkDesktopFreeTextBoxMenuDefaults = map[string]linkDesktopFreeTextBoxMenuDefault{
	"FontFacesMenuList":       {elementType: "System.String", values: []string{"Arial", "Courier New", "Garamond", "Georgia", "Tahoma", "Times New Roman", "Verdana", "\u5b8b\u4f53", "\u5e7c\u5706", "\u6977\u4f53_GB2312", "\u4eff\u5b8b_GB2312", "\u9ed1\u4f53", "\u96b6\u4e66"}},
	"FontSizesMenuList":       {elementType: "System.String", values: []string{"1", "2", "3", "4", "5", "6"}},
	"FontForeColorsMenuList":  {elementType: "System.Drawing.Color", values: []string{"Black", "Gray", "DarkGray", "LightGray", "White", "Aquamarine", "Blue", "Navy", "Purple", "DeepPink", "Violet", "Pink", "DarkGreen", "Green", "YellowGreen", "Yellow", "Orange", "Red", "Brown", "BurlyWood", "Beige"}},
	"FontForeColorsMenuNames": {elementType: "System.String", values: []string{"\u9ed1\u8272", "\u7070\u8272", "\u6df1\u7070\u8272", "\u6d45\u7070\u8272", "\u767d\u8272", "\u78a7\u7eff\u8272", "\u84dd\u8272", "\u6d77\u519b\u84dd", "\u7d2b\u8272", "\u7d2b\u7ea2\u8272", "\u7d2b\u7f57\u5170\u8272", "\u7c89\u7ea2\u8272", "\u6df1\u7eff\u8272", "\u7eff\u8272", "\u8349\u7eff\u8272", "\u9ec4\u8272", "\u6a59\u8272", "\u7ea2\u8272", "\u7ea2\u68d5\u8272", "\u68d5\u8272", "\u6d45\u8910\u8272"}},
	"FontBackColorsMenuList":  {elementType: "System.Drawing.Color", values: []string{"Black", "Gray", "DarkGray", "LightGray", "White", "Aquamarine", "Blue", "Navy", "Purple", "DeepPink", "Violet", "Pink", "DarkGreen", "Green", "YellowGreen", "Yellow", "Orange", "Red", "Brown", "BurlyWood", "Beige"}},
	"FontBackColorsMenuNames": {elementType: "System.String", values: []string{"\u9ed1\u8272", "\u7070\u8272", "\u6df1\u7070\u8272", "\u6d45\u7070\u8272", "\u767d\u8272", "\u78a7\u7eff\u8272", "\u84dd\u8272", "\u6d77\u519b\u84dd", "\u7d2b\u8272", "\u7d2b\u7ea2\u8272", "\u7d2b\u7f57\u5170\u8272", "\u7c89\u7ea2\u8272", "\u6df1\u7eff\u8272", "\u7eff\u8272", "\u8349\u7eff\u8272", "\u9ec4\u8272", "\u6a59\u8272", "\u7ea2\u8272", "\u7ea2\u68d5\u8272", "\u68d5\u8272", "\u6d45\u8910\u8272"}},
	"SymbolsMenuList":         {elementType: "System.String", values: []string{"&#162;", "&#163;", "&#165;", "&#167;", "&#191;", "&#161", "&#169;", "&#174;", "&#8482;", "-", "&#8211;", "&#8212;", "&#8216;", "&#8217;", "&#8220;", "&#8221;", "&#225;", "&#233;", "&#237;", "&#239;", "&#241;", "&#243;", "&#176;", "&#183;", "&#171;", "&#187;", "&#188;", "&#189;", "&#190;", "&#185;", "&#178;", "&#179;", "&#247;", "&#177;", "&#215;"}},
	"StyleMenuNames":          {elementType: "System.String", values: []string{}},
	"StyleMenuList":           {elementType: "System.String", values: []string{}},
	"InsertHtmlMenuNames":     {elementType: "System.String", values: []string{}},
	"InsertHtmlMenuList":      {elementType: "System.String", values: []string{}},
	"ParagraphMenuNames":      {elementType: "System.String", values: []string{"\u6b63\u6587", "\u6807\u9898 1", "\u6807\u9898 2", "\u6807\u9898 3", "\u6807\u9898 4", "\u6807\u9898 5", "\u6807\u9898 6", "\u5e26\u683c\u5f0f\u7684", "\u5730\u5740"}},
	"ParagraphMenuList":       {elementType: "System.String", values: []string{"<body>", "<h1>", "<h2>", "<h3>", "<h4>", "<h5>", "<h6>", "<pre>", "<address>"}},
}
