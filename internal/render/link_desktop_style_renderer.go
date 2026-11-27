package render

import "kelin-go/internal/legacy"

// Field/CLR-object adapters refer to the same B-owned Style, StateBag, FontInfo,
// Unit and Color objects. No ViewState, bit mutation or Control loading is here.
type LinkDesktopStyleRenderSteps struct {
	Style, Writer, Resolver any
	SetBits                 func(style any) (int32, error)
	ViewState               func(style any) (any, error)
	StateItem               func(state any, key legacy.Text) (any, error)
	CastString              func(any) (legacy.Text, error)
	RegisteredCssClass      func(style any) (legacy.Text, error)
	Unbox                   func(value any, typeName string) (any, error)
	ColorIsEmpty            func(color any) (bool, error)
	ColorToHtml             func(color any) (legacy.Text, error)
	BorderStyle             func(style any) (int32, error)
	BorderWidth             func(style any) (any, error)
	UnitIsEmpty             func(unit any) (bool, error)
	UnitValue               func(unit any) (float64, error)
	UnitToString            func(unit, provider any) (legacy.Text, error)
	InvariantCulture        func() (any, error)
	Font                    func(style any) (any, error)
	FontNames               func(font any) ([]legacy.Text, error)
	FontSize                func(font any) (any, error)
	FontUnitIsEmpty         func(size any) (bool, error)
	FontUnitToString        func(size, provider any) (legacy.Text, error)
	FontBoolean             func(font any, property string) (bool, error)
	InvariantCharToString   func(uint16) (legacy.Text, error)
	CollectionHost          LinkDesktopCssStyleCollectionHost
	AddWriterAttribute      func(writer any, key int32, value legacy.Text) error
	// Overrides are only the observed virtual Style call sites.
	AddAttributesToRender func(style, writer, owner any) error
	FillStyleAttributes   func(style any, collection *LinkDesktopCssStyleCollection, resolver any) error
}

func linkDesktopStyleRenderPending(stage string) error {
	return linkDesktopStandardControlPending("Style/CssStyleCollection " + stage)
}
func (p LinkDesktopStyleRenderSteps) isSet(mask int32) (bool, error) {
	if p.SetBits == nil {
		return false, linkDesktopStyleRenderPending("ldfld Style.setBits")
	}
	bits, err := p.SetBits(p.Style)
	return bits&mask != 0, err
}
func (p LinkDesktopStyleRenderSteps) state() (any, error) {
	if p.ViewState == nil {
		return nil, linkDesktopStyleRenderPending("nonvirtual Style.get_ViewState")
	}
	return p.ViewState(p.Style)
}
func (p LinkDesktopStyleRenderSteps) stateItem(state any, key string) (any, error) {
	if p.StateItem == nil {
		return nil, linkDesktopStyleRenderPending("StateBag.get_Item")
	}
	return p.StateItem(state, legacy.TextFromString(key))
}
func (p LinkDesktopStyleRenderSteps) castString(value any) (legacy.Text, error) {
	if p.CastString == nil {
		return nil, linkDesktopStyleRenderPending("castclass System.String")
	}
	return p.CastString(value)
}
func (p LinkDesktopStyleRenderSteps) registeredClass() (legacy.Text, error) {
	if p.RegisteredCssClass == nil {
		return nil, linkDesktopStyleRenderPending("ldfld registeredCssClass")
	}
	return p.RegisteredCssClass(p.Style)
}
func (p LinkDesktopStyleRenderSteps) unbox(value any, typeName string) (any, error) {
	if p.Unbox == nil {
		return nil, linkDesktopStyleRenderPending("unbox.any " + typeName)
	}
	return p.Unbox(value, typeName)
}
func (p LinkDesktopStyleRenderSteps) invariant() (any, error) {
	if p.InvariantCulture == nil {
		return nil, linkDesktopStyleRenderPending("InvariantCulture")
	}
	return p.InvariantCulture()
}

// Original one-argument wrapper calls the virtual overload with owner=null.
func AddLinkDesktopStyleAttributes(p LinkDesktopStyleRenderSteps) error {
	if p.AddAttributesToRender != nil {
		return p.AddAttributesToRender(p.Style, p.Writer, nil)
	}
	p.Resolver = nil
	return AddLinkDesktopStyleAttributesForOwner(p)
}

// Original two-argument AddAttributesToRender135: do not substitute CssClass's
// getter, registered-class getter normalization, or eager inline-style filling.
func AddLinkDesktopStyleAttributesForOwner(p LinkDesktopStyleRenderSteps) error {
	class := legacy.Text{}
	inline := true
	set, err := p.isSet(2)
	if err != nil {
		return err
	}
	if set {
		state, err := p.state()
		if err != nil {
			return err
		}
		value, err := p.stateItem(state, "CssClass")
		if err != nil {
			return err
		}
		class, err = p.castString(value)
		if err != nil {
			return err
		}
		if class == nil {
			class = legacy.Text{}
		}
	}
	registered, err := p.registeredClass()
	if err != nil {
		return err
	}
	if len(registered) != 0 {
		inline = false
		registered, err = p.registeredClass()
		if err != nil {
			return err
		}
		if len(class) != 0 {
			class = linkDesktopHtmlWriterConcat(linkDesktopHtmlWriterConcat(class, legacy.TextFromString(" ")), registered)
		} else {
			class = registered
		}
	}
	// The fresh registered field may be null even after the earlier gate.
	if class == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(class) > 0 {
		if p.AddWriterAttribute == nil {
			return linkDesktopStyleRenderPending("HtmlTextWriter.AddAttribute(class)")
		}
		if err := p.AddWriterAttribute(p.Writer, 10, class); err != nil {
			return err
		}
	}
	if inline {
		collection, err := GetLinkDesktopStyleAttributes(p, p.Resolver)
		if err != nil {
			return err
		}
		return collection.RenderHTML(p.Writer)
	}
	return nil
}
func GetLinkDesktopStyleAttributes(p LinkDesktopStyleRenderSteps, resolver any) (*LinkDesktopCssStyleCollection, error) {
	collection := NewLinkDesktopCssStyleCollection(p.CollectionHost, nil)
	var err error
	if p.FillStyleAttributes != nil {
		err = p.FillStyleAttributes(p.Style, collection, resolver)
	} else {
		err = FillLinkDesktopStyleAttributes(p, collection, resolver)
	}
	if err != nil {
		return nil, err
	}
	return collection, nil
}

// FontInfo remains the B-owned runtime object. This only reproduces the saved
// font formatting calls made by Style.FillStyleAttributes.
func FormatLinkDesktopStyleStringArray(p LinkDesktopStyleRenderSteps, values []legacy.Text, separator uint16) (legacy.Text, error) {
	if values == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(values) == 1 {
		return values[0], nil
	}
	if len(values) == 0 {
		return legacy.Text{}, nil
	}
	if p.InvariantCharToString == nil {
		return nil, linkDesktopStyleRenderPending("InvariantCulture/Char.ToString")
	}
	sep, err := p.InvariantCharToString(separator)
	if err != nil {
		return nil, err
	}
	result := legacy.Text{}
	for i, value := range values {
		if i != 0 {
			result = append(result, sep...)
		}
		result = append(result, value...)
	}
	return result, nil
}
func (p LinkDesktopStyleRenderSteps) addColor(collection *LinkDesktopCssStyleCollection, state any, mask int32, property string, cssKey int32) error {
	set, err := p.isSet(mask)
	if err != nil || !set {
		return err
	}
	value, err := p.stateItem(state, property)
	if err != nil {
		return err
	}
	color, err := p.unbox(value, "System.Drawing.Color")
	if err != nil {
		return err
	}
	if p.ColorIsEmpty == nil {
		return linkDesktopStyleRenderPending("Color.get_IsEmpty")
	}
	empty, err := p.ColorIsEmpty(color)
	if err != nil || empty {
		return err
	}
	if p.ColorToHtml == nil {
		return linkDesktopStyleRenderPending("ColorTranslator.ToHtml")
	}
	text, err := p.ColorToHtml(color)
	if err != nil {
		return err
	}
	return collection.AddStyle(cssKey, text)
}
func (p LinkDesktopStyleRenderSteps) addUnit(collection *LinkDesktopCssStyleCollection, state any, mask int32, property string, cssKey int32) error {
	set, err := p.isSet(mask)
	if err != nil || !set {
		return err
	}
	value, err := p.stateItem(state, property)
	if err != nil {
		return err
	}
	unit, err := p.unbox(value, "System.Web.UI.WebControls.Unit")
	if err != nil {
		return err
	}
	if p.UnitIsEmpty == nil {
		return linkDesktopStyleRenderPending("Unit.get_IsEmpty")
	}
	empty, err := p.UnitIsEmpty(unit)
	if err != nil || empty {
		return err
	}
	provider, err := p.invariant()
	if err != nil {
		return err
	}
	if p.UnitToString == nil {
		return linkDesktopStyleRenderPending("Unit.ToString(provider)")
	}
	text, err := p.UnitToString(unit, provider)
	if err != nil {
		return err
	}
	return collection.AddStyle(cssKey, text)
}
func (p LinkDesktopStyleRenderSteps) fontBoolean(font any, property string) (bool, error) {
	if p.FontBoolean == nil {
		return false, linkDesktopStyleRenderPending("FontInfo.get_" + property)
	}
	return p.FontBoolean(font, property)
}

// Original FillStyleAttributes703. The state and FontInfo are cached locals,
// while IsSet reads fresh Style bits; values/conversions/additions stay ordered.
func FillLinkDesktopStyleAttributes(p LinkDesktopStyleRenderSteps, collection *LinkDesktopCssStyleCollection, resolver any) error {
	_ = resolver // Original base body never uses its IUrlResolutionService argument.
	state, err := p.state()
	if err != nil {
		return err
	}
	for _, color := range []struct {
		mask, key int32
		property  string
	}{{4, 6, "ForeColor"}, {8, 0, "BackColor"}, {16, 3, "BorderColor"}} {
		if err := p.addColor(collection, state, color.mask, color.property, color.key); err != nil {
			return err
		}
	}
	if p.BorderStyle == nil {
		return linkDesktopStyleRenderPending("Style.get_BorderStyle")
	}
	border, err := p.BorderStyle(p.Style)
	if err != nil {
		return err
	}
	if p.BorderWidth == nil {
		return linkDesktopStyleRenderPending("Style.get_BorderWidth")
	}
	width, err := p.BorderWidth(p.Style)
	if err != nil {
		return err
	}
	if p.UnitIsEmpty == nil {
		return linkDesktopStyleRenderPending("Unit.get_IsEmpty")
	}
	empty, err := p.UnitIsEmpty(width)
	if err != nil {
		return err
	}
	if !empty {
		provider, err := p.invariant()
		if err != nil {
			return err
		}
		if p.UnitToString == nil {
			return linkDesktopStyleRenderPending("Unit.ToString(provider)")
		}
		text, err := p.UnitToString(width, provider)
		if err != nil {
			return err
		}
		if err := collection.AddStyle(5, text); err != nil {
			return err
		}
		if border == 0 {
			if p.UnitValue == nil {
				return linkDesktopStyleRenderPending("Unit.get_Value")
			}
			value, err := p.UnitValue(width)
			if err != nil {
				return err
			}
			if value != 0 {
				if err := collection.AddStyle(4, legacy.TextFromString("solid")); err != nil {
					return err
				}
			}
		} else {
			text, err := linkDesktopStyleRenderBorderName(border)
			if err != nil {
				return err
			}
			if err := collection.AddStyle(4, text); err != nil {
				return err
			}
		}
	} else if border != 0 {
		text, err := linkDesktopStyleRenderBorderName(border)
		if err != nil {
			return err
		}
		if err := collection.AddStyle(4, text); err != nil {
			return err
		}
	}
	if p.Font == nil {
		return linkDesktopStyleRenderPending("Style.get_Font")
	}
	font, err := p.Font(p.Style)
	if err != nil {
		return err
	}
	if p.FontNames == nil {
		return linkDesktopStyleRenderPending("FontInfo.get_Names")
	}
	names, err := p.FontNames(font)
	if err != nil {
		return err
	}
	if names == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(names) > 0 {
		text, err := FormatLinkDesktopStyleStringArray(p, names, ',')
		if err != nil {
			return err
		}
		if err := collection.AddStyle(7, text); err != nil {
			return err
		}
	}
	if p.FontSize == nil {
		return linkDesktopStyleRenderPending("FontInfo.get_Size")
	}
	size, err := p.FontSize(font)
	if err != nil {
		return err
	}
	if p.FontUnitIsEmpty == nil {
		return linkDesktopStyleRenderPending("FontUnit.get_IsEmpty")
	}
	empty, err = p.FontUnitIsEmpty(size)
	if err != nil {
		return err
	}
	if !empty {
		provider, err := p.invariant()
		if err != nil {
			return err
		}
		if p.FontUnitToString == nil {
			return linkDesktopStyleRenderPending("FontUnit.ToString(provider)")
		}
		text, err := p.FontUnitToString(size, provider)
		if err != nil {
			return err
		}
		if err := collection.AddStyle(8, text); err != nil {
			return err
		}
	}
	for _, flag := range []struct {
		mask, key    int32
		property, on string
	}{{2048, 10, "Bold", "bold"}, {4096, 9, "Italic", "italic"}} {
		set, err := p.isSet(flag.mask)
		if err != nil {
			return err
		}
		if set {
			on, err := p.fontBoolean(font, flag.property)
			if err != nil {
				return err
			}
			text := "normal"
			if on {
				text = flag.on
			}
			if err := collection.AddStyle(flag.key, legacy.TextFromString(text)); err != nil {
				return err
			}
		}
	}
	decoration := legacy.Text{}
	underline, err := p.fontBoolean(font, "Underline")
	if err != nil {
		return err
	}
	if underline {
		decoration = legacy.TextFromString("underline")
	}
	overline, err := p.fontBoolean(font, "Overline")
	if err != nil {
		return err
	}
	if overline {
		decoration = linkDesktopHtmlWriterConcat(decoration, legacy.TextFromString(" overline"))
	}
	strikeout, err := p.fontBoolean(font, "Strikeout")
	if err != nil {
		return err
	}
	if strikeout {
		decoration = linkDesktopHtmlWriterConcat(decoration, legacy.TextFromString(" line-through"))
	}
	if len(decoration) > 0 {
		if err := collection.AddStyle(12, decoration); err != nil {
			return err
		}
	} else {
		for _, mask := range []int32{8192, 16384, 32768} {
			set, err := p.isSet(mask)
			if err != nil {
				return err
			}
			if set {
				if err := collection.AddStyle(12, legacy.TextFromString("none")); err != nil {
					return err
				}
				break
			}
		}
	}
	if err := p.addUnit(collection, state, 128, "Height", 11); err != nil {
		return err
	}
	return p.addUnit(collection, state, 256, "Width", 13)
}

var linkDesktopStyleRenderBorderNames = [...]string{"NotSet", "None", "Dotted", "Dashed", "Solid", "Double", "Groove", "Ridge", "Inset", "Outset"}

func linkDesktopStyleRenderBorderName(key int32) (legacy.Text, error) {
	if key < 0 || key >= int32(len(linkDesktopStyleRenderBorderNames)) {
		return nil, linkDesktopHtmlWriterIndexError()
	}
	return legacy.TextFromString(linkDesktopStyleRenderBorderNames[key]), nil
}

// Dictionaries, boxed-key identity, CLR enumeration/casts and Regex capture
// semantics are host boundaries, not Go map/split/regexp substitutes.
type LinkDesktopCssStyleCollectionHost struct {
	NewHybridDictionary        func(hasBooleanArgument, caseInsensitive bool) (any, error)
	DictionaryCount            func(dictionary any) (int32, error)
	DictionaryItem             func(dictionary, key any) (any, error)
	DictionarySet              func(dictionary, key any, value legacy.Text) error
	DictionaryRemove           func(dictionary, key any) error
	DictionaryKeys             func(dictionary any) (any, error)
	DictionaryEnumerator       func(dictionary any) (any, error)
	EnumerableEnumerator       func(keys any) (any, error)
	MoveNext                   func(enumerator any) (bool, error)
	Current                    func(enumerator any) (any, error)
	UnboxDictionaryEntry       func(any) (any, error)
	EntryKey                   func(entry any) (any, error)
	EntryValue                 func(entry any) (any, error)
	AsDisposable               func(enumerator any) (any, error)
	Dispose                    func(disposable any) error
	CastString                 func(any) (legacy.Text, error)
	BoxInt32                   func(int32) (any, error)
	BoxStyle                   func(int32) (any, error)
	UnboxStyle                 func(any) (int32, error)
	LowerInvariant             func(legacy.Text) (legacy.Text, error)
	StateItem                  func(state any, key legacy.Text) (any, error)
	StateSet                   func(state any, key, value legacy.Text) error
	StateRemove                func(state any, key legacy.Text) error
	NewStringArray             func(length int32) (any, error)
	StringArraySet             func(array any, index int32, value legacy.Text) error
	Regex                      any
	RegexMatch                 func(regex any, value legacy.Text, start int32) (any, error)
	MatchSuccess               func(match any) (bool, error)
	MatchGroups                func(match any) (any, error)
	GroupItem                  func(groups any, name legacy.Text) (any, error)
	GroupCaptures              func(group any) (any, error)
	CaptureCount               func(captures any) (int32, error)
	CaptureItem                func(captures any, index int32) (any, error)
	CaptureToString            func(capture any) (legacy.Text, error)
	NewStringWriter            func() (any, error)
	NewCssTextWriter           func(inner any) (any, error)
	StringWriterToString       func(inner any) (legacy.Text, error)
	CssWriteNamedAttribute     func(writer any, name, value legacy.Text) error
	CssWriteStyleAttribute     func(writer any, key int32, value legacy.Text) error
	HtmlAddNamedStyleAttribute func(writer any, name, value legacy.Text) error
	HtmlAddStyleAttribute      func(writer any, key int32, value legacy.Text) error
}
type LinkDesktopCssStyleCollection struct {
	Host            LinkDesktopCssStyleCollectionHost
	state           any
	style           legacy.Text
	table, intTable any
}

const LinkDesktopCssStyleCollectionRegexPattern = `\G(\s*(;\s*)*(?<stylename>[^:]+?)\s*:\s*(?<styleval>[^;]*))*\s*(;\s*)*$`
const LinkDesktopCssStyleCollectionRegexOptions int32 = 22

// Only the original Object ctor field tail is modeled. state must be the actual
// owner StateBag or nil; this constructor never creates/replaces that StateBag.
func NewLinkDesktopCssStyleCollection(host LinkDesktopCssStyleCollectionHost, state any) *LinkDesktopCssStyleCollection {
	return &LinkDesktopCssStyleCollection{Host: host, state: state}
}
func (c *LinkDesktopCssStyleCollection) cast(value any) (legacy.Text, error) {
	if c.Host.CastString == nil {
		return nil, linkDesktopStyleRenderPending("castclass System.String")
	}
	return c.Host.CastString(value)
}
func (c *LinkDesktopCssStyleCollection) count(dictionary any) (int32, error) {
	if c.Host.DictionaryCount == nil {
		return 0, linkDesktopStyleRenderPending("ICollection.get_Count")
	}
	return c.Host.DictionaryCount(dictionary)
}
func (c *LinkDesktopCssStyleCollection) item(dictionary, key any) (any, error) {
	if c.Host.DictionaryItem == nil {
		return nil, linkDesktopStyleRenderPending("IDictionary.get_Item")
	}
	return c.Host.DictionaryItem(dictionary, key)
}
func (c *LinkDesktopCssStyleCollection) set(dictionary, key any, value legacy.Text) error {
	if c.Host.DictionarySet == nil {
		return linkDesktopStyleRenderPending("IDictionary.set_Item")
	}
	return c.Host.DictionarySet(dictionary, key, value)
}
func (c *LinkDesktopCssStyleCollection) remove(dictionary, key any) error {
	if c.Host.DictionaryRemove == nil {
		return linkDesktopStyleRenderPending("IDictionary.Remove")
	}
	return c.Host.DictionaryRemove(dictionary, key)
}
func (c *LinkDesktopCssStyleCollection) box(key int32, enum bool) (any, error) {
	if enum {
		if c.Host.BoxStyle == nil {
			return nil, linkDesktopStyleRenderPending("box HtmlTextWriterStyle")
		}
		return c.Host.BoxStyle(key)
	}
	if c.Host.BoxInt32 == nil {
		return nil, linkDesktopStyleRenderPending("box Int32")
	}
	return c.Host.BoxInt32(key)
}
func (c *LinkDesktopCssStyleCollection) styleKey(name legacy.Text) (int32, error) {
	if len(name) == 0 {
		return -1, nil
	}
	if c.Host.LowerInvariant == nil {
		return -1, linkDesktopStyleRenderPending("CssTextWriter.GetStyleKey invariant lower")
	}
	lower, err := c.Host.LowerInvariant(name)
	if err != nil {
		return -1, err
	}
	for i, info := range linkDesktopHtmlWriterStyles {
		if linkDesktopHtmlWriterEqual(lower, legacy.TextFromString(info.name)) {
			return int32(i), nil
		}
	}
	return -1, nil
}
func linkDesktopCssCollectionStyleName(key int32) legacy.Text {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterStyles)) {
		return legacy.Text{}
	}
	return legacy.TextFromString(linkDesktopHtmlWriterStyles[key].name)
}
func (c *LinkDesktopCssStyleCollection) readStateStyle(state any) (legacy.Text, error) {
	if c.Host.StateItem == nil {
		return nil, linkDesktopStyleRenderPending("StateBag.get_Item(style)")
	}
	value, err := c.Host.StateItem(state, legacy.TextFromString("style"))
	if err != nil {
		return nil, err
	}
	return c.cast(value)
}
func (c *LinkDesktopCssStyleCollection) commitStateStyle() error {
	if c.state != nil {
		state := c.state
		value, err := c.BuildString()
		if err != nil {
			return err
		}
		if c.Host.StateSet == nil {
			return linkDesktopStyleRenderPending("StateBag.set_Item(style)")
		}
		if err := c.Host.StateSet(state, legacy.TextFromString("style"), value); err != nil {
			return err
		}
	}
	c.style = nil
	return nil
}
func (c *LinkDesktopCssStyleCollection) GetValue() (legacy.Text, error) {
	if c.state != nil {
		return c.readStateStyle(c.state)
	}
	if c.style == nil {
		value, err := c.BuildString()
		if err != nil {
			return nil, err
		}
		c.style = value
	}
	return c.style, nil
}
func (c *LinkDesktopCssStyleCollection) SetValue(value legacy.Text) error {
	if c.state == nil {
		c.style = value
	} else {
		state := c.state
		if c.Host.StateSet == nil {
			return linkDesktopStyleRenderPending("StateBag.set_Item(style)")
		}
		if err := c.Host.StateSet(state, legacy.TextFromString("style"), value); err != nil {
			return err
		}
	}
	// Original setter leaves _intTable intact.
	c.table = nil
	return nil
}
func (c *LinkDesktopCssStyleCollection) GetNamedItem(name legacy.Text) (legacy.Text, error) {
	if c.table == nil {
		if err := c.ParseString(); err != nil {
			return nil, err
		}
	}
	value, err := c.item(c.table, name)
	if err != nil {
		return nil, err
	}
	text, err := c.cast(value)
	if err != nil {
		return nil, err
	}
	if text == nil {
		key, err := c.styleKey(name)
		if err != nil {
			return nil, err
		}
		if key != -1 {
			return c.GetStyleItem(key)
		}
	}
	return text, nil
}
func (c *LinkDesktopCssStyleCollection) GetStyleItem(key int32) (legacy.Text, error) {
	if c.intTable == nil {
		return nil, nil
	}
	dictionary := c.intTable
	boxed, err := c.box(key, false)
	if err != nil {
		return nil, err
	}
	value, err := c.item(dictionary, boxed)
	if err != nil {
		return nil, err
	}
	return c.cast(value)
}
func (c *LinkDesktopCssStyleCollection) AddNamed(name, value legacy.Text) error {
	if len(name) == 0 {
		return &LinkDesktopHtmlTextWriterException{Kind: "ArgumentNullException", Parameter: "key"}
	}
	if c.table == nil {
		if err := c.ParseString(); err != nil {
			return err
		}
	}
	if err := c.set(c.table, name, value); err != nil {
		return err
	}
	if c.intTable != nil {
		key, err := c.styleKey(name)
		if err != nil {
			return err
		}
		if key != -1 {
			dictionary := c.intTable
			boxed, err := c.box(key, true)
			if err != nil {
				return err
			}
			if err := c.remove(dictionary, boxed); err != nil {
				return err
			}
		}
	}
	return c.commitStateStyle()
}
func (c *LinkDesktopCssStyleCollection) AddStyle(key int32, value legacy.Text) error {
	if c.intTable == nil {
		if c.Host.NewHybridDictionary == nil {
			return linkDesktopStyleRenderPending("HybridDictionary..ctor()")
		}
		dictionary, err := c.Host.NewHybridDictionary(false, false)
		if err != nil {
			return err
		}
		if dictionary == nil {
			return linkDesktopStyleRenderPending("HybridDictionary constructor returned no owner")
		}
		c.intTable = dictionary
	}
	dictionary := c.intTable
	boxed, err := c.box(key, false)
	if err != nil {
		return err
	}
	if err := c.set(dictionary, boxed, value); err != nil {
		return err
	}
	name := linkDesktopCssCollectionStyleName(key)
	if len(name) != 0 {
		if c.table == nil {
			if err := c.ParseString(); err != nil {
				return err
			}
		}
		if err := c.remove(c.table, name); err != nil {
			return err
		}
	}
	return c.commitStateStyle()
}
func (c *LinkDesktopCssStyleCollection) RemoveNamed(name legacy.Text) error {
	if c.table == nil {
		if err := c.ParseString(); err != nil {
			return err
		}
	}
	value, err := c.item(c.table, name)
	if err != nil {
		return err
	}
	if value == nil {
		return nil
	}
	if err := c.remove(c.table, name); err != nil {
		return err
	}
	return c.commitStateStyle()
}
func (c *LinkDesktopCssStyleCollection) RemoveStyle(key int32) error {
	if c.intTable == nil {
		return nil
	}
	dictionary := c.intTable
	boxed, err := c.box(key, false)
	if err != nil {
		return err
	}
	if err := c.remove(dictionary, boxed); err != nil {
		return err
	}
	return c.commitStateStyle()
}
func (c *LinkDesktopCssStyleCollection) Clear() error {
	c.table = nil
	c.intTable = nil
	if c.state != nil {
		if c.Host.StateRemove == nil {
			return linkDesktopStyleRenderPending("StateBag.Remove(style)")
		}
		if err := c.Host.StateRemove(c.state, legacy.TextFromString("style")); err != nil {
			return err
		}
	}
	c.style = nil
	return nil
}
func (c *LinkDesktopCssStyleCollection) GetCount() (int32, error) {
	if c.table == nil {
		if err := c.ParseString(); err != nil {
			return 0, err
		}
	}
	n, err := c.count(c.table)
	if err != nil {
		return 0, err
	}
	if c.intTable != nil {
		m, err := c.count(c.intTable)
		if err != nil {
			return 0, err
		}
		n += m
	}
	return n, nil
}
func (c *LinkDesktopCssStyleCollection) ParseString() error {
	if c.Host.NewHybridDictionary == nil {
		return linkDesktopStyleRenderPending("HybridDictionary..ctor(true)")
	}
	dictionary, err := c.Host.NewHybridDictionary(true, true)
	if err != nil {
		return err
	}
	if dictionary == nil {
		return linkDesktopStyleRenderPending("HybridDictionary constructor returned no owner")
	}
	c.table = dictionary
	value := c.style
	if c.state != nil {
		value, err = c.readStateStyle(c.state)
		if err != nil {
			return err
		}
	}
	if value == nil {
		return nil
	}
	if c.Host.RegexMatch == nil {
		return linkDesktopStyleRenderPending("Regex.Match(style,0)")
	}
	if c.Host.Regex == nil {
		return linkDesktopStyleRenderPending("unbound static _styleAttribRegex")
	}
	match, err := c.Host.RegexMatch(c.Host.Regex, value, 0)
	if err != nil {
		return err
	}
	if c.Host.MatchSuccess == nil {
		return linkDesktopStyleRenderPending("Match.Success")
	}
	success, err := c.Host.MatchSuccess(match)
	if err != nil || !success {
		return err
	}
	if c.Host.MatchGroups == nil {
		return linkDesktopStyleRenderPending("Match.Groups")
	}
	groups, err := c.Host.MatchGroups(match)
	if err != nil {
		return err
	}
	if c.Host.GroupItem == nil {
		return linkDesktopStyleRenderPending("GroupCollection.get_Item")
	}
	group, err := c.Host.GroupItem(groups, legacy.TextFromString("stylename"))
	if err != nil {
		return err
	}
	if c.Host.GroupCaptures == nil {
		return linkDesktopStyleRenderPending("Group.Captures")
	}
	names, err := c.Host.GroupCaptures(group)
	if err != nil {
		return err
	}
	if c.Host.MatchGroups == nil {
		return linkDesktopStyleRenderPending("Match.Groups")
	}
	groups, err = c.Host.MatchGroups(match)
	if err != nil {
		return err
	}
	if c.Host.GroupItem == nil {
		return linkDesktopStyleRenderPending("GroupCollection.get_Item")
	}
	group, err = c.Host.GroupItem(groups, legacy.TextFromString("styleval"))
	if err != nil {
		return err
	}
	if c.Host.GroupCaptures == nil {
		return linkDesktopStyleRenderPending("Group.Captures")
	}
	values, err := c.Host.GroupCaptures(group)
	if err != nil {
		return err
	}
	for i := int32(0); ; i++ {
		if c.Host.CaptureCount == nil {
			return linkDesktopStyleRenderPending("CaptureCollection.get_Count")
		}
		count, err := c.Host.CaptureCount(names)
		if err != nil {
			return err
		}
		if i >= count {
			return nil
		}
		if c.Host.CaptureItem == nil {
			return linkDesktopStyleRenderPending("CaptureCollection.get_Item")
		}
		capture, err := c.Host.CaptureItem(names, i)
		if err != nil {
			return err
		}
		if c.Host.CaptureToString == nil {
			return linkDesktopStyleRenderPending("Capture.ToString")
		}
		name, err := c.Host.CaptureToString(capture)
		if err != nil {
			return err
		}
		if c.Host.CaptureItem == nil {
			return linkDesktopStyleRenderPending("CaptureCollection.get_Item")
		}
		capture, err = c.Host.CaptureItem(values, i)
		if err != nil {
			return err
		}
		if c.Host.CaptureToString == nil {
			return linkDesktopStyleRenderPending("Capture.ToString")
		}
		text, err := c.Host.CaptureToString(capture)
		if err != nil {
			return err
		}
		if err := c.set(c.table, name, text); err != nil {
			return err
		}
	}
}
func (c *LinkDesktopCssStyleCollection) dictionaryEnumerator(dictionary any) (any, error) {
	if c.Host.DictionaryEnumerator == nil {
		return nil, linkDesktopStyleRenderPending("IDictionary.GetEnumerator")
	}
	return c.Host.DictionaryEnumerator(dictionary)
}
func (c *LinkDesktopCssStyleCollection) keys(dictionary any) (any, error) {
	if c.Host.DictionaryKeys == nil {
		return nil, linkDesktopStyleRenderPending("IDictionary.get_Keys")
	}
	return c.Host.DictionaryKeys(dictionary)
}
func (c *LinkDesktopCssStyleCollection) enumerableEnumerator(keys any) (any, error) {
	if c.Host.EnumerableEnumerator == nil {
		return nil, linkDesktopStyleRenderPending("IEnumerable.GetEnumerator")
	}
	return c.Host.EnumerableEnumerator(keys)
}
func (c *LinkDesktopCssStyleCollection) foreach(enumerator any, visit func(any) error) (err error) {
	// Acquisition is outside the original protected region. A Dispose error
	// replaces the body error, and the next table phase starts after finally.
	defer func() {
		if c.Host.AsDisposable == nil {
			err = linkDesktopStyleRenderPending("isinst IDisposable")
			return
		}
		disposable, e := c.Host.AsDisposable(enumerator)
		if e != nil {
			err = e
			return
		}
		if disposable != nil {
			if c.Host.Dispose == nil {
				err = linkDesktopStyleRenderPending("IDisposable.Dispose")
				return
			}
			if e := c.Host.Dispose(disposable); e != nil {
				err = e
			}
		}
	}()
	for {
		if c.Host.MoveNext == nil {
			return linkDesktopStyleRenderPending("IEnumerator.MoveNext")
		}
		next, e := c.Host.MoveNext(enumerator)
		if e != nil {
			return e
		}
		if !next {
			return nil
		}
		if c.Host.Current == nil {
			return linkDesktopStyleRenderPending("IEnumerator.Current")
		}
		value, e := c.Host.Current(enumerator)
		if e != nil {
			return e
		}
		if e := visit(value); e != nil {
			return e
		}
	}
}
func (c *LinkDesktopCssStyleCollection) GetKeys() (any, error) {
	if c.table == nil {
		if err := c.ParseString(); err != nil {
			return nil, err
		}
	}
	if c.intTable == nil {
		return c.keys(c.table)
	}
	n, err := c.count(c.table)
	if err != nil {
		return nil, err
	}
	m, err := c.count(c.intTable)
	if err != nil {
		return nil, err
	}
	if c.Host.NewStringArray == nil {
		return nil, linkDesktopStyleRenderPending("newarr System.String")
	}
	array, err := c.Host.NewStringArray(n + m)
	if err != nil {
		return nil, err
	}
	if array == nil {
		return nil, linkDesktopStyleRenderPending("newarr string returned no array")
	}
	index := int32(0)
	keys, err := c.keys(c.table)
	if err != nil {
		return nil, err
	}
	enumerator, err := c.enumerableEnumerator(keys)
	if err != nil {
		return nil, err
	}
	if err := c.foreach(enumerator, func(value any) error {
		name, err := c.cast(value)
		if err != nil {
			return err
		}
		if c.Host.StringArraySet == nil {
			return linkDesktopStyleRenderPending("stelem.ref System.String")
		}
		if err := c.Host.StringArraySet(array, index, name); err != nil {
			return err
		}
		index++
		return nil
	}); err != nil {
		return nil, err
	}
	keys, err = c.keys(c.intTable)
	if err != nil {
		return nil, err
	}
	enumerator, err = c.enumerableEnumerator(keys)
	if err != nil {
		return nil, err
	}
	if err := c.foreach(enumerator, func(value any) error {
		if c.Host.UnboxStyle == nil {
			return linkDesktopStyleRenderPending("unbox.any HtmlTextWriterStyle")
		}
		key, err := c.Host.UnboxStyle(value)
		if err != nil {
			return err
		}
		name := linkDesktopCssCollectionStyleName(key)
		if c.Host.StringArraySet == nil {
			return linkDesktopStyleRenderPending("stelem.ref System.String")
		}
		if err := c.Host.StringArraySet(array, index, name); err != nil {
			return err
		}
		index++
		return nil
	}); err != nil {
		return nil, err
	}
	return array, nil
}
func (c *LinkDesktopCssStyleCollection) RenderHTML(writer any) error { return c.render(writer, true) }
func (c *LinkDesktopCssStyleCollection) RenderCSS(writer any) error  { return c.render(writer, false) }

// Neither original Render overload calls ParseString; raw _style is not rendered
// until an accessor/mutator has materialized its named dictionary.
func (c *LinkDesktopCssStyleCollection) render(writer any, html bool) error {
	for _, enum := range []bool{false, true} {
		dictionary := c.table
		if enum {
			dictionary = c.intTable
		}
		if dictionary == nil {
			continue
		}
		count, err := c.count(dictionary)
		if err != nil {
			return err
		}
		if count <= 0 {
			continue
		}
		dictionary = c.table
		if enum {
			dictionary = c.intTable
		}
		enumerator, err := c.dictionaryEnumerator(dictionary)
		if err != nil {
			return err
		}
		if err := c.foreach(enumerator, func(value any) error {
			if c.Host.UnboxDictionaryEntry == nil {
				return linkDesktopStyleRenderPending("unbox.any DictionaryEntry")
			}
			entry, err := c.Host.UnboxDictionaryEntry(value)
			if err != nil {
				return err
			}
			if c.Host.EntryKey == nil {
				return linkDesktopStyleRenderPending("DictionaryEntry.get_Key")
			}
			key, err := c.Host.EntryKey(entry)
			if err != nil {
				return err
			}
			var name legacy.Text
			var style int32
			if enum {
				if c.Host.UnboxStyle == nil {
					return linkDesktopStyleRenderPending("unbox.any HtmlTextWriterStyle")
				}
				style, err = c.Host.UnboxStyle(key)
			} else {
				name, err = c.cast(key)
			}
			if err != nil {
				return err
			}
			if c.Host.EntryValue == nil {
				return linkDesktopStyleRenderPending("DictionaryEntry.get_Value")
			}
			val, err := c.Host.EntryValue(entry)
			if err != nil {
				return err
			}
			text, err := c.cast(val)
			if err != nil {
				return err
			}
			if html {
				if enum {
					if c.Host.HtmlAddStyleAttribute == nil {
						return linkDesktopStyleRenderPending("HtmlTextWriter.AddStyleAttribute(enum)")
					}
					return c.Host.HtmlAddStyleAttribute(writer, style, text)
				}
				if c.Host.HtmlAddNamedStyleAttribute == nil {
					return linkDesktopStyleRenderPending("HtmlTextWriter.AddStyleAttribute(name)")
				}
				return c.Host.HtmlAddNamedStyleAttribute(writer, name, text)
			}
			if enum {
				if c.Host.CssWriteStyleAttribute == nil {
					return linkDesktopStyleRenderPending("CssTextWriter.WriteAttribute(enum)")
				}
				return c.Host.CssWriteStyleAttribute(writer, style, text)
			}
			if c.Host.CssWriteNamedAttribute == nil {
				return linkDesktopStyleRenderPending("CssTextWriter.WriteAttribute(name)")
			}
			return c.Host.CssWriteNamedAttribute(writer, name, text)
		}); err != nil {
			return err
		}
	}
	return nil
}
func (c *LinkDesktopCssStyleCollection) BuildString() (legacy.Text, error) {
	hasEntries := false
	if c.table != nil {
		n, err := c.count(c.table)
		if err != nil {
			return nil, err
		}
		hasEntries = n != 0
	}
	if !hasEntries && c.intTable != nil {
		n, err := c.count(c.intTable)
		if err != nil {
			return nil, err
		}
		hasEntries = n != 0
	}
	if !hasEntries {
		return nil, nil
	}
	if c.Host.NewStringWriter == nil {
		return nil, linkDesktopStyleRenderPending("StringWriter..ctor()")
	}
	inner, err := c.Host.NewStringWriter()
	if err != nil {
		return nil, err
	}
	if inner == nil {
		return nil, linkDesktopStyleRenderPending("StringWriter constructor returned no owner")
	}
	if c.Host.NewCssTextWriter == nil {
		return nil, linkDesktopStyleRenderPending("CssTextWriter..ctor(inner)")
	}
	writer, err := c.Host.NewCssTextWriter(inner)
	if err != nil {
		return nil, err
	}
	if writer == nil {
		return nil, linkDesktopStyleRenderPending("CssTextWriter constructor returned no owner")
	}
	if err := c.RenderCSS(writer); err != nil {
		return nil, err
	}
	if c.Host.StringWriterToString == nil {
		return nil, linkDesktopStyleRenderPending("StringWriter.ToString")
	}
	return c.Host.StringWriterToString(inner)
}
