package render

import (
	"fmt"

	"kelin-go/internal/legacy"
)

// Writer callbacks are the exact HtmlTextWriter/TextWriter overloads. They
// retain partial output and registrations when a later operation fails.
type LinkDesktopStandardControlWriterSteps struct {
	AddAttribute          func(writer any, attribute int32, value legacy.Text) error
	AddNamedAttribute     func(writer any, name, value legacy.Text, encode bool) error
	WriteBeginTag         func(writer any, tag legacy.Text) error
	WriteAttribute        func(writer any, name, value legacy.Text) error
	WriteEncodedAttribute func(writer any, name, value legacy.Text, encode bool) error
	WriteChar             func(writer any, value uint16) error
	HtmlEncode            func(value legacy.Text, writer any) error
	WriteEndTag           func(writer any, tag legacy.Text) error
	WriteLine             func(writer any) error
}

// These are control-stage dependencies, not a replacement Page lifecycle,
// eventvalidation/MAC codec, or a restored-object interpretation of wire nodes.
type LinkDesktopStandardListRenderSteps struct {
	Control, Writer             any
	Output                      LinkDesktopStandardControlWriterSteps
	Page                        func(control any) (any, error)
	VerifyRenderingInServerForm func(page, control any) error
	UniqueID                    func(control any) (legacy.Text, error)
	Boolean                     func(control any, property string) (bool, error)
	Text                        func(control any, property string) (legacy.Text, error)
	ClientSupportsJavaScript    func(page any) (bool, error)
	Form                        func(page any) (any, error)
	ClientScript                func(page any) (any, error)
	Attributes                  func(control any) (any, error)
	AttributeItem               func(attributes any, key legacy.Text) (legacy.Text, error)
	RemoveAttribute             func(attributes any, key legacy.Text) error
	EnsureEndWithSemiColon      func(legacy.Text) (legacy.Text, error)
	MergeScript                 func(first, second legacy.Text) (legacy.Text, error)
	NewPostBackOptions          func(control any, argument legacy.Text) (any, error)
	SetOptionBoolean            func(options any, property string, value bool) error
	SetOptionText               func(options any, property string, value legacy.Text) error
	GetPostBackEventReference   func(clientScript, options any, registerForEventValidation bool) (legacy.Text, error)
	BaseAddAttributesToRender   func(control, writer any) error
	Items                       func(control any) (any, error)
	Count                       func(items any) (int32, error)
	Item                        func(items any, index int32) (any, error)
	ItemBoolean                 func(item any, property string) (bool, error)
	ItemValue                   func(item any) (legacy.Text, error)
	ItemText                    func(item any) (legacy.Text, error)
	ItemAttributes              func(item any) (any, error)
	RenderItemAttributes        func(attributes, writer any) error
	VerifyMultiSelect           func(control any) error
	RegisterForEventValidation  func(clientScript any, uniqueID, value legacy.Text) error
}

func linkDesktopStandardControlPending(stage string) error {
	return fmt.Errorf("%w: standard control %s", ErrLinkDesktopAddUserRenderPending, stage)
}

func (p LinkDesktopStandardListRenderSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopStandardControlPending("Control.get_Page")
	}
	return p.Page(p.Control)
}

func (p LinkDesktopStandardListRenderSteps) boolean(property string) (bool, error) {
	if p.Boolean == nil {
		return false, linkDesktopStandardControlPending("get_" + property)
	}
	return p.Boolean(p.Control, property)
}

func (p LinkDesktopStandardListRenderSteps) text(property string) (legacy.Text, error) {
	if p.Text == nil {
		return nil, linkDesktopStandardControlPending("get_" + property)
	}
	return p.Text(p.Control, property)
}

func (p LinkDesktopStandardListRenderSteps) attributes() (any, error) {
	if p.Attributes == nil {
		return nil, linkDesktopStandardControlPending("WebControl.get_Attributes")
	}
	return p.Attributes(p.Control)
}

func (p LinkDesktopStandardListRenderSteps) clientScript(page any) (any, error) {
	if p.ClientScript == nil {
		return nil, linkDesktopStandardControlPending("Page.get_ClientScript")
	}
	return p.ClientScript(page)
}

func (p LinkDesktopStandardListRenderSteps) uniqueID() (legacy.Text, error) {
	if p.UniqueID == nil {
		return nil, linkDesktopStandardControlPending("Control.get_UniqueID")
	}
	return p.UniqueID(p.Control)
}

func (p LinkDesktopStandardListRenderSteps) add(attribute int32, value legacy.Text) error {
	if p.Output.AddAttribute == nil {
		return linkDesktopStandardControlPending("HtmlTextWriter.AddAttribute(enum,string)")
	}
	return p.Output.AddAttribute(p.Writer, attribute, value)
}

// Original DropDownList.AddAttributesToRender RVA1154004/27 bytes.
func AddLinkDesktopDropDownListAttributes(p LinkDesktopStandardListRenderSteps) error {
	id, err := p.uniqueID()
	if err != nil {
		return err
	}
	if id != nil {
		if err := p.add(20, id); err != nil {
			return err
		}
	}
	return AddLinkDesktopListControlAttributes(p)
}

// Original ListControl.AddAttributesToRender RVA1020812/287 bytes.
func AddLinkDesktopListControlAttributes(p LinkDesktopStandardListRenderSteps) error {
	page, err := p.page()
	if err != nil {
		return err
	}
	if page != nil {
		page, err = p.page()
		if err != nil {
			return err
		}
		if p.VerifyRenderingInServerForm == nil {
			return linkDesktopStandardControlPending("Page.VerifyRenderingInServerForm")
		}
		if err := p.VerifyRenderingInServerForm(page, p.Control); err != nil {
			return err
		}
	}
	multi, err := p.boolean("IsMultiSelectInternal")
	if err != nil {
		return err
	}
	if multi {
		if err := p.add(19, legacy.TextFromString("multiple")); err != nil {
			return err
		}
	}
	auto, err := p.boolean("AutoPostBack")
	if err != nil {
		return err
	}
	if auto {
		page, err = p.page()
		if err != nil {
			return err
		}
		if page != nil {
			page, err = p.page()
			if err != nil {
				return err
			}
			if p.ClientSupportsJavaScript == nil {
				return linkDesktopStandardControlPending("Page.get_ClientSupportsJavaScript")
			}
			javascript, err := p.ClientSupportsJavaScript(page)
			if err != nil {
				return err
			}
			if javascript {
				if err := p.addAutoPostBack(); err != nil {
					return err
				}
			}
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
		return linkDesktopStandardControlPending("WebControl.AddAttributesToRender")
	}
	return p.BaseAddAttributesToRender(p.Control, p.Writer)
}

func (p LinkDesktopStandardListRenderSteps) addAutoPostBack() error {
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
			return linkDesktopStandardControlPending("AttributeCollection.get_Item(onchange)")
		}
		script, err = p.AttributeItem(attributes, legacy.TextFromString("onchange"))
		if err != nil {
			return err
		}
		if script != nil {
			if p.EnsureEndWithSemiColon == nil {
				return linkDesktopStandardControlPending("Util.EnsureEndWithSemiColon")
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
				return linkDesktopStandardControlPending("AttributeCollection.Remove(onchange)")
			}
			if err := p.RemoveAttribute(attributes, legacy.TextFromString("onchange")); err != nil {
				return err
			}
		}
	}
	if p.NewPostBackOptions == nil {
		return linkDesktopStandardControlPending("new PostBackOptions(control,empty)")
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
			return linkDesktopStandardControlPending("PostBackOptions.set_" + property)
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
			return linkDesktopStandardControlPending("PostBackOptions.set_ValidationGroup")
		}
		if err := p.SetOptionText(options, "ValidationGroup", group); err != nil {
			return err
		}
	}
	page, err := p.page()
	if err != nil {
		return err
	}
	if p.Form == nil {
		return linkDesktopStandardControlPending("Page.get_Form")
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
	page, err = p.page()
	if err != nil {
		return err
	}
	client, err := p.clientScript(page)
	if err != nil {
		return err
	}
	if p.GetPostBackEventReference == nil {
		return linkDesktopStandardControlPending("ClientScriptManager.GetPostBackEventReference(options,true)")
	}
	postback, err := p.GetPostBackEventReference(client, options, true)
	if err != nil {
		return err
	}
	if p.MergeScript == nil {
		return linkDesktopStandardControlPending("Util.MergeScript")
	}
	script, err = p.MergeScript(script, postback)
	if err != nil {
		return err
	}
	if err := p.add(22, script); err != nil {
		return err
	}
	legacyRendering, err := p.boolean("EnableLegacyRendering")
	if err != nil {
		return err
	}
	if legacyRendering {
		if p.Output.AddNamedAttribute == nil {
			return linkDesktopStandardControlPending("HtmlTextWriter.AddAttribute(name,string,false)")
		}
		return p.Output.AddNamedAttribute(p.Writer, legacy.TextFromString("language"), legacy.TextFromString("javascript"), false)
	}
	return nil
}

// Original ListControl.RenderContents RVA1022144/226 bytes. Count and the
// collection are captured once; per-item getters and Page remain fresh.
func RenderLinkDesktopListControlContents(p LinkDesktopStandardListRenderSteps) error {
	if p.Items == nil {
		return linkDesktopStandardControlPending("ListControl.get_Items")
	}
	items, err := p.Items(p.Control)
	if err != nil {
		return err
	}
	if p.Count == nil {
		return linkDesktopStandardControlPending("ListItemCollection.get_Count")
	}
	count, err := p.Count(items)
	if err != nil {
		return err
	}
	selected := false
	for index := int32(0); index < count; index++ {
		if p.Item == nil {
			return linkDesktopStandardControlPending("ListItemCollection.get_Item")
		}
		item, err := p.Item(items, index)
		if err != nil {
			return err
		}
		if p.ItemBoolean == nil {
			return linkDesktopStandardControlPending("ListItem.get_Enabled")
		}
		enabled, err := p.ItemBoolean(item, "Enabled")
		if err != nil {
			return err
		}
		if !enabled {
			continue
		}
		if p.Output.WriteBeginTag == nil {
			return linkDesktopStandardControlPending("HtmlTextWriter.WriteBeginTag")
		}
		if err := p.Output.WriteBeginTag(p.Writer, legacy.TextFromString("option")); err != nil {
			return err
		}
		isSelected, err := p.ItemBoolean(item, "Selected")
		if err != nil {
			return err
		}
		if isSelected {
			if selected {
				if p.VerifyMultiSelect == nil {
					return linkDesktopStandardControlPending("ListControl.VerifyMultiSelect virtual")
				}
				if err := p.VerifyMultiSelect(p.Control); err != nil {
					return err
				}
			}
			selected = true
			if p.Output.WriteAttribute == nil {
				return linkDesktopStandardControlPending("HtmlTextWriter.WriteAttribute(name,value)")
			}
			if err := p.Output.WriteAttribute(p.Writer, legacy.TextFromString("selected"), legacy.TextFromString("selected")); err != nil {
				return err
			}
		}
		if p.ItemValue == nil {
			return linkDesktopStandardControlPending("ListItem.get_Value")
		}
		value, err := p.ItemValue(item)
		if err != nil {
			return err
		}
		if p.Output.WriteEncodedAttribute == nil {
			return linkDesktopStandardControlPending("HtmlTextWriter.WriteAttribute(name,value,true)")
		}
		if err := p.Output.WriteEncodedAttribute(p.Writer, legacy.TextFromString("value"), value, true); err != nil {
			return err
		}
		hasAttributes, err := p.ItemBoolean(item, "HasAttributes")
		if err != nil {
			return err
		}
		if hasAttributes {
			if p.ItemAttributes == nil {
				return linkDesktopStandardControlPending("ListItem.get_Attributes")
			}
			attributes, err := p.ItemAttributes(item)
			if err != nil {
				return err
			}
			if p.RenderItemAttributes == nil {
				return linkDesktopStandardControlPending("AttributeCollection.Render")
			}
			if err := p.RenderItemAttributes(attributes, p.Writer); err != nil {
				return err
			}
		}
		page, err := p.page()
		if err != nil {
			return err
		}
		if page != nil {
			page, err = p.page()
			if err != nil {
				return err
			}
			client, err := p.clientScript(page)
			if err != nil {
				return err
			}
			id, err := p.uniqueID()
			if err != nil {
				return err
			}
			value, err := p.ItemValue(item)
			if err != nil {
				return err
			}
			if p.RegisterForEventValidation == nil {
				return linkDesktopStandardControlPending("ClientScriptManager.RegisterForEventValidation(uniqueID,value)")
			}
			if err := p.RegisterForEventValidation(client, id, value); err != nil {
				return err
			}
		}
		if p.Output.WriteChar == nil {
			return linkDesktopStandardControlPending("TextWriter.Write(char)")
		}
		if err := p.Output.WriteChar(p.Writer, '>'); err != nil {
			return err
		}
		if p.ItemText == nil {
			return linkDesktopStandardControlPending("ListItem.get_Text")
		}
		text, err := p.ItemText(item)
		if err != nil {
			return err
		}
		if p.Output.HtmlEncode == nil {
			return linkDesktopStandardControlPending("HttpUtility.HtmlEncode(string,writer)")
		}
		if err := p.Output.HtmlEncode(text, p.Writer); err != nil {
			return err
		}
		if p.Output.WriteEndTag == nil {
			return linkDesktopStandardControlPending("HtmlTextWriter.WriteEndTag")
		}
		if err := p.Output.WriteEndTag(p.Writer, legacy.TextFromString("option")); err != nil {
			return err
		}
		if p.Output.WriteLine == nil {
			return linkDesktopStandardControlPending("TextWriter.WriteLine()")
		}
		if err := p.Output.WriteLine(p.Writer); err != nil {
			return err
		}
	}
	return nil
}
