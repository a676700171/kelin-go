package render

import "kelin-go/internal/legacy"

type LinkDesktopStandardTextBoxRenderSteps struct {
	Control, Writer             any
	Output                      LinkDesktopStandardControlWriterSteps
	Page                        func(control any) (any, error)
	VerifyRenderingInServerForm func(page, control any) error
	UniqueID                    func(control any) (legacy.Text, error)
	Int32                       func(control any, property string) (int32, error)
	Boolean                     func(control any, property string) (bool, error)
	Text                        func(control any, property string) (legacy.Text, error)
	InvariantInfo               func() (any, error)
	Int32ToString               func(value int32, provider any) (legacy.Text, error)
	StringLength                func(legacy.Text) (int32, error)
	StringEqual                 func(left, right legacy.Text) (bool, error)
	StringConcat                func(left, right legacy.Text) (legacy.Text, error)
	StartsWith                  func(value, prefix legacy.Text, comparison int32) (bool, error)
	StringInsert                func(value legacy.Text, index int32, insertion legacy.Text) (legacy.Text, error)
	Context                     func(control any) (any, error)
	Request                     func(context any) (any, error)
	Browser                     func(request any) (any, error)
	CapabilityItem              func(browser any, key legacy.Text) (legacy.Text, error)
	AutoCompleteTypeObject      func() (any, error)
	BoxAutoCompleteType         func(value int32) (any, error)
	EnumFormat                  func(typeObject, boxed any, format legacy.Text) (legacy.Text, error)
	ClientSupportsJavaScript    func(page any) (bool, error)
	Attributes                  func(control any) (any, error)
	AttributeItem               func(attributes any, key legacy.Text) (legacy.Text, error)
	RemoveAttribute             func(attributes any, key legacy.Text) error
	EnsureEndWithSemiColon      func(legacy.Text) (legacy.Text, error)
	NewPostBackOptions          func(control any, argument legacy.Text) (any, error)
	SetOptionBoolean            func(options any, property string, value bool) error
	SetOptionText               func(options any, property string, value legacy.Text) error
	Form                        func(page any) (any, error)
	ClientScript                func(page any) (any, error)
	GetPostBackEventReference   func(clientScript, options any, registerForEventValidation bool) (legacy.Text, error)
	RegisterForEventValidation  func(clientScript any, uniqueID, argument legacy.Text) error
	MergeScript                 func(first, second legacy.Text) (legacy.Text, error)
	// The two-argument named overload differs from the explicit false language
	// overload in Output.AddNamedAttribute. Preserve their writer dispatch.
	AddNamedAttribute         func(writer any, name, value legacy.Text) error
	BaseAddAttributesToRender func(control, writer any) error
	RenderBeginTag            func(control, writer any) error
	RenderEndTag              func(control, writer any) error
}

func (p LinkDesktopStandardTextBoxRenderSteps) int32(property string) (int32, error) {
	if p.Int32 == nil {
		return 0, linkDesktopStandardControlPending("TextBox get_" + property)
	}
	return p.Int32(p.Control, property)
}
func (p LinkDesktopStandardTextBoxRenderSteps) boolean(property string) (bool, error) {
	if p.Boolean == nil {
		return false, linkDesktopStandardControlPending("TextBox get_" + property)
	}
	return p.Boolean(p.Control, property)
}
func (p LinkDesktopStandardTextBoxRenderSteps) text(property string) (legacy.Text, error) {
	if p.Text == nil {
		return nil, linkDesktopStandardControlPending("TextBox get_" + property)
	}
	return p.Text(p.Control, property)
}
func (p LinkDesktopStandardTextBoxRenderSteps) uniqueID() (legacy.Text, error) {
	if p.UniqueID == nil {
		return nil, linkDesktopStandardControlPending("TextBox Control.get_UniqueID")
	}
	return p.UniqueID(p.Control)
}
func (p LinkDesktopStandardTextBoxRenderSteps) add(attribute int32, value legacy.Text) error {
	if p.Output.AddAttribute == nil {
		return linkDesktopStandardControlPending("TextBox HtmlTextWriter.AddAttribute(enum,string)")
	}
	return p.Output.AddAttribute(p.Writer, attribute, value)
}
func (p LinkDesktopStandardTextBoxRenderSteps) addInt(attribute, value int32) error {
	if p.InvariantInfo == nil {
		return linkDesktopStandardControlPending("NumberFormatInfo.get_InvariantInfo")
	}
	provider, err := p.InvariantInfo()
	if err != nil {
		return err
	}
	if p.Int32ToString == nil {
		return linkDesktopStandardControlPending("Int32.ToString(IFormatProvider)")
	}
	text, err := p.Int32ToString(value, provider)
	if err != nil {
		return err
	}
	return p.add(attribute, text)
}
func (p LinkDesktopStandardTextBoxRenderSteps) attributes() (any, error) {
	if p.Attributes == nil {
		return nil, linkDesktopStandardControlPending("TextBox WebControl.get_Attributes")
	}
	return p.Attributes(p.Control)
}
func (p LinkDesktopStandardTextBoxRenderSteps) clientScript(page any) (any, error) {
	if p.ClientScript == nil {
		return nil, linkDesktopStandardControlPending("TextBox Page.get_ClientScript")
	}
	return p.ClientScript(page)
}
func (p LinkDesktopStandardTextBoxRenderSteps) concat(left, right legacy.Text) (legacy.Text, error) {
	if p.StringConcat != nil {
		return p.StringConcat(left, right)
	}
	return append(append(legacy.Text{}, left...), right...), nil
}

// Original TextBox.AddAttributesToRender RVA1314208/958 bytes. This getter
// caches Page once, unlike Button/ListControl's repeated Page reads.
func AddLinkDesktopTextBoxAttributes(p LinkDesktopStandardTextBoxRenderSteps) error {
	if p.Page == nil {
		return linkDesktopStandardControlPending("TextBox Control.get_Page")
	}
	page, err := p.Page(p.Control)
	if err != nil {
		return err
	}
	if page != nil {
		if p.VerifyRenderingInServerForm == nil {
			return linkDesktopStandardControlPending("TextBox Page.VerifyRenderingInServerForm")
		}
		if err := p.VerifyRenderingInServerForm(page, p.Control); err != nil {
			return err
		}
	}
	id, err := p.uniqueID()
	if err != nil {
		return err
	}
	if id != nil {
		if err := p.add(20, id); err != nil {
			return err
		}
	}
	mode, err := p.int32("TextMode")
	if err != nil {
		return err
	}
	if mode == 1 {
		rows, err := p.int32("Rows")
		if err != nil {
			return err
		}
		columns, err := p.int32("Columns")
		if err != nil {
			return err
		}
		legacyRendering, err := p.boolean("EnableLegacyRendering")
		if err != nil {
			return err
		}
		if !legacyRendering {
			if rows == 0 {
				rows = 2
			}
			if columns == 0 {
				columns = 20
			}
		}
		// Original local5 is always false. Nonpositive values are not emitted.
		if rows > 0 {
			if err := p.addInt(25, rows); err != nil {
				return err
			}
		}
		if columns > 0 {
			if err := p.addInt(11, columns); err != nil {
				return err
			}
		}
		wrap, err := p.boolean("Wrap")
		if err != nil {
			return err
		}
		if !wrap {
			if err := p.add(39, legacy.TextFromString("off")); err != nil {
				return err
			}
		}
	} else {
		if mode == 0 {
			if err := p.add(35, legacy.TextFromString("text")); err != nil {
				return err
			}
			if err := p.addAutoComplete(); err != nil {
				return err
			}
			text, err := p.text("Text")
			if err != nil {
				return err
			}
			if p.StringLength == nil {
				return linkDesktopStandardControlPending("TextBox String.get_Length")
			}
			length, err := p.StringLength(text)
			if err != nil {
				return err
			}
			if length > 0 {
				if err := p.add(37, text); err != nil {
					return err
				}
			}
		} else if mode == 2 {
			if err := p.add(35, legacy.TextFromString("password")); err != nil {
				return err
			}
		}
		maxlength, err := p.int32("MaxLength")
		if err != nil {
			return err
		}
		if maxlength > 0 {
			if err := p.addInt(18, maxlength); err != nil {
				return err
			}
		}
		columns, err := p.int32("Columns")
		if err != nil {
			return err
		}
		if columns > 0 {
			if err := p.addInt(29, columns); err != nil {
				return err
			}
		}
	}
	readOnly, err := p.boolean("ReadOnly")
	if err != nil {
		return err
	}
	if readOnly {
		if err := p.add(24, legacy.TextFromString("readonly")); err != nil {
			return err
		}
	}
	auto, err := p.boolean("AutoPostBack")
	if err != nil {
		return err
	}
	scriptBranch := false
	if auto && page != nil {
		if p.ClientSupportsJavaScript == nil {
			return linkDesktopStandardControlPending("TextBox Page.get_ClientSupportsJavaScript")
		}
		scriptBranch, err = p.ClientSupportsJavaScript(page)
		if err != nil {
			return err
		}
	}
	if scriptBranch {
		if err := p.addAutoPostBack(page, mode); err != nil {
			return err
		}
	} else if page != nil {
		client, err := p.clientScript(page)
		if err != nil {
			return err
		}
		id, err := p.uniqueID()
		if err != nil {
			return err
		}
		if p.RegisterForEventValidation == nil {
			return linkDesktopStandardControlPending("TextBox RegisterForEventValidation(uniqueID,empty)")
		}
		if err := p.RegisterForEventValidation(client, id, legacy.Text{}); err != nil {
			return err
		}
	}
	enabled, err := p.boolean("Enabled")
	if err != nil {
		return err
	}
	if enabled {
		isEnabled, err := p.boolean("IsEnabled")
		if err != nil {
			return err
		}
		if !isEnabled {
			if err := p.add(13, legacy.TextFromString("disabled")); err != nil {
				return err
			}
		}
	}
	if p.BaseAddAttributesToRender == nil {
		return linkDesktopStandardControlPending("TextBox WebControl.AddAttributesToRender")
	}
	return p.BaseAddAttributesToRender(p.Control, p.Writer)
}

func (p LinkDesktopStandardTextBoxRenderSteps) addAutoComplete() error {
	auto, err := p.int32("AutoCompleteType")
	if err != nil {
		return err
	}
	if auto == 0 {
		return nil
	}
	if p.Context == nil {
		return linkDesktopStandardControlPending("TextBox Control.get_Context")
	}
	context, err := p.Context(p.Control)
	if err != nil {
		return err
	}
	if context == nil {
		return nil
	}
	context, err = p.Context(p.Control)
	if err != nil {
		return err
	}
	if p.Request == nil {
		return linkDesktopStandardControlPending("TextBox HttpContext.get_Request")
	}
	request, err := p.Request(context)
	if err != nil {
		return err
	}
	if p.Browser == nil {
		return linkDesktopStandardControlPending("TextBox HttpRequest.get_Browser")
	}
	browser, err := p.Browser(request)
	if err != nil {
		return err
	}
	if p.CapabilityItem == nil {
		return linkDesktopStandardControlPending("TextBox HttpCapabilitiesBase.get_Item")
	}
	capability, err := p.CapabilityItem(browser, legacy.TextFromString("supportsVCard"))
	if err != nil {
		return err
	}
	var supported bool
	if p.StringEqual != nil {
		supported, err = p.StringEqual(capability, legacy.TextFromString("true"))
	} else {
		supported = capability != nil && capability.String() == "true"
	}
	if err != nil {
		return err
	}
	if !supported {
		return nil
	}
	// Each comparison reads the enum afresh. Only the matching branch stops.
	for _, branch := range [...]struct {
		value, attribute int32
		literal          string
	}{{1, 41, "off"}, {31, 53, "search"}, {10, 53, "HomeCountry"}, {24, 53, "BusinessCountry"}} {
		auto, err = p.int32("AutoCompleteType")
		if err != nil {
			return err
		}
		if auto == branch.value {
			return p.add(branch.attribute, legacy.TextFromString(branch.literal))
		}
	}
	if p.AutoCompleteTypeObject == nil {
		return linkDesktopStandardControlPending("AutoCompleteType Type.GetTypeFromHandle")
	}
	typeObject, err := p.AutoCompleteTypeObject()
	if err != nil {
		return err
	}
	auto, err = p.int32("AutoCompleteType")
	if err != nil {
		return err
	}
	if p.BoxAutoCompleteType == nil {
		return linkDesktopStandardControlPending("box AutoCompleteType")
	}
	boxed, err := p.BoxAutoCompleteType(auto)
	if err != nil {
		return err
	}
	if p.EnumFormat == nil {
		return linkDesktopStandardControlPending("Enum.Format(type,object,G)")
	}
	name, err := p.EnumFormat(typeObject, boxed, legacy.TextFromString("G"))
	if err != nil {
		return err
	}
	if p.StartsWith == nil {
		return linkDesktopStandardControlPending("String.StartsWith(string,StringComparison.Ordinal)")
	}
	business, err := p.StartsWith(name, legacy.TextFromString("Business"), 4)
	if err != nil {
		return err
	}
	if business {
		if p.StringInsert == nil {
			return linkDesktopStandardControlPending("String.Insert(8,dot)")
		}
		name, err = p.StringInsert(name, 8, legacy.TextFromString("."))
	} else {
		home, fail := p.StartsWith(name, legacy.TextFromString("Home"), 4)
		if fail != nil {
			return fail
		}
		if home {
			if p.StringInsert == nil {
				return linkDesktopStandardControlPending("String.Insert(4,dot)")
			}
			name, err = p.StringInsert(name, 4, legacy.TextFromString("."))
		}
	}
	if err != nil {
		return err
	}
	name, err = p.concat(legacy.TextFromString("vCard."), name)
	if err != nil {
		return err
	}
	return p.add(53, name)
}

func (p LinkDesktopStandardTextBoxRenderSteps) addAutoPostBack(page any, mode int32) error {
	var script legacy.Text
	hasAttributes, err := p.boolean("HasAttributes")
	if err != nil {
		return err
	}
	if hasAttributes {
		attributes, err := p.attributes()
		if err != nil {
			return err
		}
		if p.AttributeItem == nil {
			return linkDesktopStandardControlPending("TextBox Attributes[onchange]")
		}
		script, err = p.AttributeItem(attributes, legacy.TextFromString("onchange"))
		if err != nil {
			return err
		}
		if script != nil {
			if p.EnsureEndWithSemiColon == nil {
				return linkDesktopStandardControlPending("TextBox Util.EnsureEndWithSemiColon")
			}
			script, err = p.EnsureEndWithSemiColon(script)
			if err != nil {
				return err
			}
			attributes, err = p.attributes()
			if err != nil {
				return err
			}
			if p.RemoveAttribute == nil {
				return linkDesktopStandardControlPending("TextBox AttributeCollection.Remove(onchange)")
			}
			if err := p.RemoveAttribute(attributes, legacy.TextFromString("onchange")); err != nil {
				return err
			}
		}
	}
	if p.NewPostBackOptions == nil {
		return linkDesktopStandardControlPending("TextBox new PostBackOptions(control,empty)")
	}
	options, err := p.NewPostBackOptions(p.Control, legacy.Text{})
	if err != nil {
		return err
	}
	validation, err := p.boolean("CausesValidation")
	if err != nil {
		return err
	}
	setBoolean := func(property string) error {
		if p.SetOptionBoolean == nil {
			return linkDesktopStandardControlPending("TextBox PostBackOptions.set_" + property)
		}
		return p.SetOptionBoolean(options, property, true)
	}
	if validation {
		if err := setBoolean("PerformValidation"); err != nil {
			return err
		}
		group, err := p.text("ValidationGroup")
		if err != nil {
			return err
		}
		if p.SetOptionText == nil {
			return linkDesktopStandardControlPending("TextBox PostBackOptions.set_ValidationGroup")
		}
		if err := p.SetOptionText(options, "ValidationGroup", group); err != nil {
			return err
		}
	}
	if p.Form == nil {
		return linkDesktopStandardControlPending("TextBox Page.get_Form")
	}
	form, err := p.Form(page)
	if err != nil {
		return err
	}
	if form != nil {
		if err := setBoolean("AutoPostBack"); err != nil {
			return err
		}
	}
	client, err := p.clientScript(page)
	if err != nil {
		return err
	}
	if p.GetPostBackEventReference == nil {
		return linkDesktopStandardControlPending("TextBox GetPostBackEventReference(options,true)")
	}
	postback, err := p.GetPostBackEventReference(client, options, true)
	if err != nil {
		return err
	}
	if p.MergeScript == nil {
		return linkDesktopStandardControlPending("TextBox Util.MergeScript")
	}
	script, err = p.MergeScript(script, postback)
	if err != nil {
		return err
	}
	if err := p.add(22, script); err != nil {
		return err
	}
	if mode != 1 {
		keypress := legacy.TextFromString("if (WebForm_TextBoxKeyHandler(event) == false) return false;")
		hasAttributes, err := p.boolean("HasAttributes")
		if err != nil {
			return err
		}
		if hasAttributes {
			attributes, err := p.attributes()
			if err != nil {
				return err
			}
			if p.AttributeItem == nil {
				return linkDesktopStandardControlPending("TextBox Attributes[onkeypress]")
			}
			attribute, err := p.AttributeItem(attributes, legacy.TextFromString("onkeypress"))
			if err != nil {
				return err
			}
			if attribute != nil {
				keypress, err = p.concat(keypress, attribute)
				if err != nil {
					return err
				}
				attributes, err = p.attributes()
				if err != nil {
					return err
				}
				if p.RemoveAttribute == nil {
					return linkDesktopStandardControlPending("TextBox AttributeCollection.Remove(onkeypress)")
				}
				if err := p.RemoveAttribute(attributes, legacy.TextFromString("onkeypress")); err != nil {
					return err
				}
			}
		}
		if p.AddNamedAttribute == nil {
			return linkDesktopStandardControlPending("TextBox HtmlTextWriter.AddAttribute(name,string)")
		}
		if err := p.AddNamedAttribute(p.Writer, legacy.TextFromString("onkeypress"), keypress); err != nil {
			return err
		}
	}
	legacyRendering, err := p.boolean("EnableLegacyRendering")
	if err != nil {
		return err
	}
	if legacyRendering {
		if p.Output.AddNamedAttribute == nil {
			return linkDesktopStandardControlPending("TextBox HtmlTextWriter.AddAttribute(name,string,false)")
		}
		return p.Output.AddNamedAttribute(p.Writer, legacy.TextFromString("language"), legacy.TextFromString("javascript"), false)
	}
	return nil
}

// Original TextBox.Render RVA1315570/36 bytes; RenderBeginTag may execute the
// attributes stage first, so TextMode here must be a new virtual getter call.
func RenderLinkDesktopTextBox(p LinkDesktopStandardTextBoxRenderSteps) error {
	if p.RenderBeginTag == nil {
		return linkDesktopStandardControlPending("TextBox WebControl.RenderBeginTag")
	}
	if err := p.RenderBeginTag(p.Control, p.Writer); err != nil {
		return err
	}
	mode, err := p.int32("TextMode")
	if err != nil {
		return err
	}
	if mode == 1 {
		text, err := p.text("Text")
		if err != nil {
			return err
		}
		if p.Output.HtmlEncode == nil {
			return linkDesktopStandardControlPending("TextBox HttpUtility.HtmlEncode(string,writer)")
		}
		if err := p.Output.HtmlEncode(text, p.Writer); err != nil {
			return err
		}
	}
	if p.RenderEndTag == nil {
		return linkDesktopStandardControlPending("TextBox WebControl.RenderEndTag")
	}
	return p.RenderEndTag(p.Control, p.Writer)
}
