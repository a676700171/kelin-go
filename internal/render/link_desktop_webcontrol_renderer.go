package render

import "kelin-go/internal/legacy"

// Callbacks preserve CLR dispatch, raw fields, exact writer overloads and
// partially committed output. StateBag and Control loading belong to the host.
type LinkDesktopWebControlRenderSteps struct {
	Control, Writer any
	Text            func(control any, property string) (legacy.Text, error)
	// ControlStyleCreated and EnableLegacyRendering are nonvirtual; the other
	// Boolean callbacks preserve virtual dispatch at the recorded call site.
	Boolean                    func(control any, property string) (bool, error)
	Int32                      func(control any, property string) (int32, error)
	WebControlFlag             func(control any, mask int32) (bool, error)
	HasAttributeState          func(control any) (bool, error)
	StringLength               func(legacy.Text) (int32, error)
	InvariantInfo              func() (any, error)
	Int32ToString              func(value int32, provider any) (legacy.Text, error)
	TagKey                     func(control any) (int32, error)
	TagName                    func(control any) (legacy.Text, error)
	StoredTagKey               func(control any) (int32, error)
	StoredTagName              func(control any) (legacy.Text, error)
	StoreTagName               func(control any, value legacy.Text) error
	HtmlTextWriterTagType      func() (any, error)
	BoxTagKey                  func(value int32) (any, error)
	EnumFormat                 func(enumType, boxed any, format legacy.Text) (legacy.Text, error)
	InvariantCulture           func() (any, error)
	StringToLower              func(value legacy.Text, culture any) (legacy.Text, error)
	Unit                       func(control any, property string) (any, error)
	UnitIsEmpty                func(unit any) (bool, error)
	ControlStyle               func(control any) (any, error)
	StyleIsEmpty               func(style any) (bool, error)
	StyleAddAttributesToRender func(style, writer, control any) error
	Attributes                 func(control any) (any, error)
	AttributeKeys              func(attributes any) (any, error)
	GetEnumerator              func(keys any) (any, error)
	MoveNext                   func(enumerator any) (bool, error)
	Current                    func(enumerator any) (any, error)
	CastString                 func(value any) (legacy.Text, error)
	AttributeItem              func(attributes any, key legacy.Text) (legacy.Text, error)
	AddAttribute               func(writer any, attribute int32, value legacy.Text) error
	AddNamedAttribute          func(writer any, name, value legacy.Text) error
	AddStyleAttribute          func(writer any, style int32, value legacy.Text) error
	BeginEnumTag               func(writer any, tag int32) error
	BeginNamedTag              func(writer any, tag legacy.Text) error
	EndTag                     func(writer any) error
	AddAttributesToRender      func(control, writer any) error
	RenderBeginTag             func(control, writer any) error
	RenderContents             func(control, writer any) error
	RenderEndTag               func(control, writer any) error
	RenderChildren             func(control, writer any) error
}

func linkDesktopWebControlPending(stage string) error {
	return linkDesktopStandardControlPending("WebControl " + stage)
}

func (p LinkDesktopWebControlRenderSteps) text(property string) (legacy.Text, error) {
	if p.Text == nil {
		return nil, linkDesktopWebControlPending("get_" + property)
	}
	return p.Text(p.Control, property)
}
func (p LinkDesktopWebControlRenderSteps) boolean(property string) (bool, error) {
	if p.Boolean == nil {
		return false, linkDesktopWebControlPending("get_" + property)
	}
	return p.Boolean(p.Control, property)
}
func (p LinkDesktopWebControlRenderSteps) flag(mask int32) (bool, error) {
	if p.WebControlFlag == nil {
		return false, linkDesktopWebControlPending("_webControlFlags.get_Item")
	}
	return p.WebControlFlag(p.Control, mask)
}
func (p LinkDesktopWebControlRenderSteps) tagKey() (int32, error) {
	if p.TagKey == nil {
		return 0, linkDesktopWebControlPending("virtual get_TagKey")
	}
	return p.TagKey(p.Control)
}
func (p LinkDesktopWebControlRenderSteps) add(attribute int32, value legacy.Text) error {
	if p.AddAttribute == nil {
		return linkDesktopWebControlPending("HtmlTextWriter.AddAttribute(enum,string)")
	}
	return p.AddAttribute(p.Writer, attribute, value)
}
func (p LinkDesktopWebControlRenderSteps) flaggedText(mask, attribute int32, property string) error {
	set, err := p.flag(mask)
	if err != nil || !set {
		return err
	}
	value, err := p.text(property)
	if err != nil {
		return err
	}
	if p.StringLength == nil {
		return linkDesktopWebControlPending("String.get_Length")
	}
	length, err := p.StringLength(value)
	if err != nil {
		return err
	}
	if length > 0 {
		return p.add(attribute, value)
	}
	return nil
}

// Original WebControl.get_TagKey RVA995229/7 bytes; no enum normalization.
func GetLinkDesktopWebControlTagKey(p LinkDesktopWebControlRenderSteps) (int32, error) {
	if p.StoredTagKey == nil {
		return 0, linkDesktopWebControlPending("ldfld tagKey")
	}
	return p.StoredTagKey(p.Control)
}

// Original get_TagName RVA995240/70 bytes. The final field read is fresh even
// when the initial field is nonnull or the first virtual key is zero.
func GetLinkDesktopWebControlTagName(p LinkDesktopWebControlRenderSteps) (legacy.Text, error) {
	if p.StoredTagName == nil {
		return nil, linkDesktopWebControlPending("ldfld tagName")
	}
	name, err := p.StoredTagName(p.Control)
	if err != nil {
		return nil, err
	}
	if name == nil {
		key, err := p.tagKey()
		if err != nil {
			return nil, err
		}
		if key != 0 {
			if p.HtmlTextWriterTagType == nil {
				return nil, linkDesktopWebControlPending("Type.GetTypeFromHandle(HtmlTextWriterTag)")
			}
			typ, err := p.HtmlTextWriterTagType()
			if err != nil {
				return nil, err
			}
			key, err = p.tagKey()
			if err != nil {
				return nil, err
			}
			if p.BoxTagKey == nil {
				return nil, linkDesktopWebControlPending("box HtmlTextWriterTag")
			}
			boxed, err := p.BoxTagKey(key)
			if err != nil {
				return nil, err
			}
			if p.EnumFormat == nil {
				return nil, linkDesktopWebControlPending("Enum.Format")
			}
			name, err = p.EnumFormat(typ, boxed, legacy.TextFromString("G"))
			if err != nil {
				return nil, err
			}
			if p.InvariantCulture == nil {
				return nil, linkDesktopWebControlPending("CultureInfo.get_InvariantCulture")
			}
			culture, err := p.InvariantCulture()
			if err != nil {
				return nil, err
			}
			if p.StringToLower == nil {
				return nil, linkDesktopWebControlPending("String.ToLower(culture)")
			}
			name, err = p.StringToLower(name, culture)
			if err != nil {
				return nil, err
			}
			if p.StoreTagName == nil {
				return nil, linkDesktopWebControlPending("stfld tagName")
			}
			if err := p.StoreTagName(p.Control, name); err != nil {
				return nil, err
			}
		}
	}
	return p.StoredTagName(p.Control)
}

// Original AddDisplayInlineBlockIfNeeded RVA995764/86 bytes. RequiresLegacyRendering
// is virtual; EnableLegacyRendering is the nonvirtual Control getter.
func AddLinkDesktopWebControlDisplayInlineBlock(p LinkDesktopWebControlRenderSteps) error {
	requires, err := p.boolean("RequiresLegacyRendering")
	if err != nil {
		return err
	}
	if requires {
		legacyRendering, err := p.boolean("EnableLegacyRendering")
		if err != nil || legacyRendering {
			return err
		}
	}
	if p.Int32 == nil {
		return linkDesktopWebControlPending("virtual get_BorderStyle")
	}
	border, err := p.Int32(p.Control, "BorderStyle")
	if err != nil {
		return err
	}
	if border == 0 {
		for _, property := range []string{"BorderWidth", "Height", "Width"} {
			if p.Unit == nil {
				return linkDesktopWebControlPending("virtual get_" + property)
			}
			unit, err := p.Unit(p.Control, property)
			if err != nil {
				return err
			}
			if p.UnitIsEmpty == nil {
				return linkDesktopWebControlPending("Unit.get_IsEmpty")
			}
			empty, err := p.UnitIsEmpty(unit)
			if err != nil {
				return err
			}
			if !empty {
				border = 1
				break
			}
		}
		if border == 0 {
			return nil
		}
	}
	if p.AddStyleAttribute == nil {
		return linkDesktopWebControlPending("HtmlTextWriter.AddStyleAttribute(enum,string)")
	}
	return p.AddStyleAttribute(p.Writer, 18, legacy.TextFromString("inline-block"))
}

// Original AddAttributesToRender RVA995456/295 bytes. Enabled is not IsEnabled;
// each flag and virtual property is read at its own IL position.
func AddLinkDesktopWebControlAttributes(p LinkDesktopWebControlRenderSteps) error {
	id, err := p.text("ID")
	if err != nil {
		return err
	}
	if id != nil {
		clientID, err := p.text("ClientID")
		if err != nil {
			return err
		}
		if err := p.add(17, clientID); err != nil {
			return err
		}
	}
	if err := p.flaggedText(4, 0, "AccessKey"); err != nil {
		return err
	}
	enabled, err := p.boolean("Enabled")
	if err != nil {
		return err
	}
	if !enabled {
		if err := p.add(13, legacy.TextFromString("disabled")); err != nil {
			return err
		}
	}
	set, err := p.flag(16)
	if err != nil {
		return err
	}
	if set {
		if p.Int32 == nil {
			return linkDesktopWebControlPending("virtual get_TabIndex")
		}
		// The CLR Int16 getter is sign-extended into an Int32 local before formatting.
		index, err := p.Int32(p.Control, "TabIndex")
		if err != nil {
			return err
		}
		if index != 0 {
			if p.InvariantInfo == nil {
				return linkDesktopWebControlPending("NumberFormatInfo.get_InvariantInfo")
			}
			provider, err := p.InvariantInfo()
			if err != nil {
				return err
			}
			if p.Int32ToString == nil {
				return linkDesktopWebControlPending("Int32.ToString(provider)")
			}
			value, err := p.Int32ToString(index, provider)
			if err != nil {
				return err
			}
			if err := p.add(32, value); err != nil {
				return err
			}
		}
	}
	if err := p.flaggedText(8, 34, "ToolTip"); err != nil {
		return err
	}
	key, err := p.tagKey()
	if err != nil {
		return err
	}
	inline := key == 76
	if !inline {
		key, err = p.tagKey()
		if err != nil {
			return err
		}
		inline = key == 1
	}
	if inline {
		if err := AddLinkDesktopWebControlDisplayInlineBlock(p); err != nil {
			return err
		}
	}
	created, err := p.boolean("ControlStyleCreated")
	if err != nil {
		return err
	}
	if created {
		if p.ControlStyle == nil {
			return linkDesktopWebControlPending("nonvirtual get_ControlStyle")
		}
		style, err := p.ControlStyle(p.Control)
		if err != nil {
			return err
		}
		if p.StyleIsEmpty == nil {
			return linkDesktopWebControlPending("Style.get_IsEmpty")
		}
		empty, err := p.StyleIsEmpty(style)
		if err != nil {
			return err
		}
		if !empty {
			style, err = p.ControlStyle(p.Control)
			if err != nil {
				return err
			}
			if p.StyleAddAttributesToRender == nil {
				return linkDesktopWebControlPending("Style.AddAttributesToRender(writer,control)")
			}
			if err := p.StyleAddAttributesToRender(style, p.Writer, p.Control); err != nil {
				return err
			}
		}
	}
	if p.HasAttributeState == nil {
		return linkDesktopWebControlPending("ldfld attrState")
	}
	has, err := p.HasAttributeState(p.Control)
	if err != nil || !has {
		return err
	}
	if p.Attributes == nil {
		return linkDesktopWebControlPending("nonvirtual get_Attributes")
	}
	attributes, err := p.Attributes(p.Control)
	if err != nil {
		return err
	}
	if p.AttributeKeys == nil {
		return linkDesktopWebControlPending("AttributeCollection.get_Keys")
	}
	keys, err := p.AttributeKeys(attributes)
	if err != nil {
		return err
	}
	if p.GetEnumerator == nil {
		return linkDesktopWebControlPending("IEnumerable.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(keys)
	if err != nil {
		return err
	}
	for {
		if p.MoveNext == nil {
			return linkDesktopWebControlPending("IEnumerator.MoveNext")
		}
		next, err := p.MoveNext(enumerator)
		if err != nil || !next {
			return err
		}
		if p.Current == nil {
			return linkDesktopWebControlPending("IEnumerator.get_Current")
		}
		current, err := p.Current(enumerator)
		if err != nil {
			return err
		}
		if p.CastString == nil {
			return linkDesktopWebControlPending("castclass String")
		}
		name, err := p.CastString(current)
		if err != nil {
			return err
		}
		if p.AttributeItem == nil {
			return linkDesktopWebControlPending("AttributeCollection.get_Item")
		}
		value, err := p.AttributeItem(attributes, name)
		if err != nil {
			return err
		}
		if p.AddNamedAttribute == nil {
			return linkDesktopWebControlPending("HtmlTextWriter.AddAttribute(string,string)")
		}
		if err := p.AddNamedAttribute(p.Writer, name, value); err != nil {
			return err
		}
	}
}

// Original RenderBeginTag RVA996536/38 bytes. Attributes run first, so they can
// mutate the freshly read virtual tag key; zero selects the string overload.
func RenderLinkDesktopWebControlBeginTag(p LinkDesktopWebControlRenderSteps) error {
	if p.AddAttributesToRender == nil {
		return linkDesktopWebControlPending("virtual AddAttributesToRender")
	}
	if err := p.AddAttributesToRender(p.Control, p.Writer); err != nil {
		return err
	}
	key, err := p.tagKey()
	if err != nil {
		return err
	}
	if key != 0 {
		if p.BeginEnumTag == nil {
			return linkDesktopWebControlPending("HtmlTextWriter.RenderBeginTag(enum)")
		}
		return p.BeginEnumTag(p.Writer, key)
	}
	if p.TagName == nil {
		return linkDesktopWebControlPending("virtual get_TagName")
	}
	name, err := p.TagName(p.Control)
	if err != nil {
		return err
	}
	if p.BeginNamedTag == nil {
		return linkDesktopWebControlPending("HtmlTextWriter.RenderBeginTag(string)")
	}
	return p.BeginNamedTag(p.Writer, name)
}

func RenderLinkDesktopWebControlEndTag(p LinkDesktopWebControlRenderSteps) error {
	if p.EndTag == nil {
		return linkDesktopWebControlPending("HtmlTextWriter.RenderEndTag()")
	}
	return p.EndTag(p.Writer)
}

// WebControl.RenderContents RVA996594/8 bytes calls nonvirtual Control.Render
// RVA855969/8 bytes, which invokes virtual RenderChildren exactly once.
func RenderLinkDesktopWebControlContents(p LinkDesktopWebControlRenderSteps) error {
	if p.RenderChildren == nil {
		return linkDesktopWebControlPending("virtual Control.RenderChildren")
	}
	return p.RenderChildren(p.Control, p.Writer)
}

// Original Render RVA996511/22 bytes has no finally: contents failure does not
// call RenderEndTag, and virtual overrides are not replaced with base methods.
func RenderLinkDesktopWebControl(p LinkDesktopWebControlRenderSteps) error {
	if p.RenderBeginTag == nil {
		return linkDesktopWebControlPending("virtual RenderBeginTag")
	}
	if err := p.RenderBeginTag(p.Control, p.Writer); err != nil {
		return err
	}
	if p.RenderContents == nil {
		return linkDesktopWebControlPending("virtual RenderContents")
	}
	if err := p.RenderContents(p.Control, p.Writer); err != nil {
		return err
	}
	if p.RenderEndTag == nil {
		return linkDesktopWebControlPending("virtual RenderEndTag")
	}
	return p.RenderEndTag(p.Control, p.Writer)
}
