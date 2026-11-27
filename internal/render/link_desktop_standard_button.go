package render

import "kelin-go/internal/legacy"

type LinkDesktopStandardButtonRenderSteps struct {
	Control, Writer             any
	Output                      LinkDesktopStandardControlWriterSteps
	Page                        func(control any) (any, error)
	VerifyRenderingInServerForm func(page, control any) error
	Boolean                     func(control any, property string) (bool, error)
	// Text is nonvirtual for Button.Text, virtual for the other properties.
	Text                       func(control any, property string) (legacy.Text, error)
	UniqueID                   func(control any) (legacy.Text, error)
	Attributes                 func(control any) (any, error)
	AttributeItem              func(attributes any, key legacy.Text) (legacy.Text, error)
	RemoveAttribute            func(attributes any, key legacy.Text) error
	EnsureEndWithSemiColon     func(legacy.Text) (legacy.Text, error)
	StringConcat               func(left, right legacy.Text) (legacy.Text, error)
	StringLength               func(legacy.Text) (int32, error)
	MergeScript                func(first, second legacy.Text) (legacy.Text, error)
	ClientScript               func(page any) (any, error)
	GetPostBackEventReference  func(clientScript, options any, registerForEventValidation bool) (legacy.Text, error)
	RegisterForEventValidation func(clientScript, options any) error
	GetPostBackOptions         func() (any, error)
	NewPostBackOptions         func(control any, argument legacy.Text) (any, error)
	SetOptionBoolean           func(options any, property string, value bool) error
	SetOptionText              func(options any, property string, value legacy.Text) error
	TargetControl              func(options any) (any, error)
	SameControl                func(left, right any) (bool, error)
	GetValidators              func(page any, group legacy.Text) (any, error)
	ValidatorCount             func(validators any) (int32, error)
	ResolveClientURL           func(control any, url legacy.Text) (legacy.Text, error)
	URLPathEncode              func(legacy.Text) (legacy.Text, error)
	BaseAddAttributesToRender  func(control, writer any) error
}

func (p LinkDesktopStandardButtonRenderSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopStandardControlPending("Button Control.get_Page")
	}
	return p.Page(p.Control)
}
func (p LinkDesktopStandardButtonRenderSteps) boolean(property string) (bool, error) {
	if p.Boolean == nil {
		return false, linkDesktopStandardControlPending("Button get_" + property)
	}
	return p.Boolean(p.Control, property)
}
func (p LinkDesktopStandardButtonRenderSteps) text(property string) (legacy.Text, error) {
	if p.Text == nil {
		return nil, linkDesktopStandardControlPending("Button get_" + property)
	}
	return p.Text(p.Control, property)
}
func (p LinkDesktopStandardButtonRenderSteps) setBoolean(options any, property string, value bool) error {
	if p.SetOptionBoolean == nil {
		return linkDesktopStandardControlPending("Button PostBackOptions.set_" + property)
	}
	return p.SetOptionBoolean(options, property, value)
}
func (p LinkDesktopStandardButtonRenderSteps) setText(options any, property string, value legacy.Text) error {
	if p.SetOptionText == nil {
		return linkDesktopStandardControlPending("Button PostBackOptions.set_" + property)
	}
	return p.SetOptionText(options, property, value)
}
func (p LinkDesktopStandardButtonRenderSteps) attributes() (any, error) {
	if p.Attributes == nil {
		return nil, linkDesktopStandardControlPending("Button WebControl.get_Attributes")
	}
	return p.Attributes(p.Control)
}
func (p LinkDesktopStandardButtonRenderSteps) clientScript(page any) (any, error) {
	if p.ClientScript == nil {
		return nil, linkDesktopStandardControlPending("Button Page.get_ClientScript")
	}
	return p.ClientScript(page)
}
func (p LinkDesktopStandardButtonRenderSteps) add(attribute int32, value legacy.Text) error {
	if p.Output.AddAttribute == nil {
		return linkDesktopStandardControlPending("Button HtmlTextWriter.AddAttribute(enum,string)")
	}
	return p.Output.AddAttribute(p.Writer, attribute, value)
}

// Original Button.GetPostBackOptions RVA1025416/132 bytes, distinct from
// ListControl's auto-postback path and FreeTextBox's toolbar Save event.
func GetLinkDesktopButtonPostBackOptions(p LinkDesktopStandardButtonRenderSteps) (any, error) {
	if p.NewPostBackOptions == nil {
		return nil, linkDesktopStandardControlPending("Button new PostBackOptions(control,empty)")
	}
	options, err := p.NewPostBackOptions(p.Control, legacy.Text{})
	if err != nil {
		return nil, err
	}
	if err := p.setBoolean(options, "ClientSubmit", false); err != nil {
		return nil, err
	}
	page, err := p.page()
	if err != nil {
		return nil, err
	}
	if page == nil {
		return options, nil
	}
	validation, err := p.boolean("CausesValidation")
	if err != nil {
		return nil, err
	}
	if validation {
		page, err = p.page()
		if err != nil {
			return nil, err
		}
		group, err := p.text("ValidationGroup")
		if err != nil {
			return nil, err
		}
		if p.GetValidators == nil {
			return nil, linkDesktopStandardControlPending("Button Page.GetValidators")
		}
		validators, err := p.GetValidators(page, group)
		if err != nil {
			return nil, err
		}
		if p.ValidatorCount == nil {
			return nil, linkDesktopStandardControlPending("ValidatorCollection.get_Count")
		}
		count, err := p.ValidatorCount(validators)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			if err := p.setBoolean(options, "PerformValidation", true); err != nil {
				return nil, err
			}
			group, err := p.text("ValidationGroup")
			if err != nil {
				return nil, err
			}
			if err := p.setText(options, "ValidationGroup", group); err != nil {
				return nil, err
			}
		}
	}
	url, err := p.text("PostBackUrl")
	if err != nil {
		return nil, err
	}
	if len(url) > 0 {
		url, err = p.text("PostBackUrl")
		if err != nil {
			return nil, err
		}
		if p.ResolveClientURL == nil {
			return nil, linkDesktopStandardControlPending("Button Control.ResolveClientUrl")
		}
		url, err = p.ResolveClientURL(p.Control, url)
		if err != nil {
			return nil, err
		}
		if p.URLPathEncode == nil {
			return nil, linkDesktopStandardControlPending("Button HttpUtility.UrlPathEncode")
		}
		url, err = p.URLPathEncode(url)
		if err != nil {
			return nil, err
		}
		if err := p.setText(options, "ActionUrl", url); err != nil {
			return nil, err
		}
	}
	submit, err := p.boolean("UseSubmitBehavior")
	if err != nil {
		return nil, err
	}
	if err := p.setBoolean(options, "ClientSubmit", !submit); err != nil {
		return nil, err
	}
	return options, nil
}

// Original Button.AddAttributesToRender RVA1025056/347 bytes.
func AddLinkDesktopButtonAttributes(p LinkDesktopStandardButtonRenderSteps) error {
	submit, err := p.boolean("UseSubmitBehavior")
	if err != nil {
		return err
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
		if p.VerifyRenderingInServerForm == nil {
			return linkDesktopStandardControlPending("Button Page.VerifyRenderingInServerForm")
		}
		if err := p.VerifyRenderingInServerForm(page, p.Control); err != nil {
			return err
		}
	}
	typeValue := "button"
	if submit {
		typeValue = "submit"
	}
	if err := p.add(35, legacy.TextFromString(typeValue)); err != nil {
		return err
	}
	var options any
	if p.GetPostBackOptions != nil {
		options, err = p.GetPostBackOptions()
	} else {
		options, err = GetLinkDesktopButtonPostBackOptions(p)
	}
	if err != nil {
		return err
	}
	if p.UniqueID == nil {
		return linkDesktopStandardControlPending("Button Control.get_UniqueID")
	}
	id, err := p.UniqueID(p.Control)
	if err != nil {
		return err
	}
	if id != nil {
		addName := options == nil
		if options != nil {
			if p.TargetControl == nil {
				return linkDesktopStandardControlPending("PostBackOptions.get_TargetControl")
			}
			target, err := p.TargetControl(options)
			if err != nil {
				return err
			}
			if p.SameControl == nil {
				return linkDesktopStandardControlPending("Button original reference identity comparison")
			}
			addName, err = p.SameControl(target, p.Control)
			if err != nil {
				return err
			}
		}
		if addName {
			if err := p.add(20, id); err != nil {
				return err
			}
		}
	}
	text, err := p.text("Text")
	if err != nil {
		return err
	}
	if err := p.add(37, text); err != nil {
		return err
	}
	isEnabled, err := p.boolean("IsEnabled")
	if err != nil {
		return err
	}
	script := legacy.Text{}
	if isEnabled {
		clientClick, err := p.text("OnClientClick")
		if err != nil {
			return err
		}
		if p.EnsureEndWithSemiColon == nil {
			return linkDesktopStandardControlPending("Button Util.EnsureEndWithSemiColon")
		}
		script, err = p.EnsureEndWithSemiColon(clientClick)
		if err != nil {
			return err
		}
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
				return linkDesktopStandardControlPending("Button AttributeCollection.get_Item(onclick)")
			}
			attribute, err := p.AttributeItem(attributes, legacy.TextFromString("onclick"))
			if err != nil {
				return err
			}
			if attribute != nil {
				attribute, err = p.EnsureEndWithSemiColon(attribute)
				if err != nil {
					return err
				}
				if p.StringConcat != nil {
					script, err = p.StringConcat(script, attribute)
				} else {
					script = append(append(legacy.Text{}, script...), attribute...)
				}
				if err != nil {
					return err
				}
				attributes, err = p.attributes()
				if err != nil {
					return err
				}
				if p.RemoveAttribute == nil {
					return linkDesktopStandardControlPending("Button AttributeCollection.Remove(onclick)")
				}
				if err := p.RemoveAttribute(attributes, legacy.TextFromString("onclick")); err != nil {
					return err
				}
			}
		}
		page, err = p.page()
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
			if p.GetPostBackEventReference == nil {
				return linkDesktopStandardControlPending("Button GetPostBackEventReference(options,false)")
			}
			postback, err := p.GetPostBackEventReference(client, options, false)
			if err != nil {
				return err
			}
			if postback != nil {
				if p.MergeScript == nil {
					return linkDesktopStandardControlPending("Button Util.MergeScript")
				}
				script, err = p.MergeScript(script, postback)
				if err != nil {
					return err
				}
			}
		}
	}
	page, err = p.page()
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
		if p.RegisterForEventValidation == nil {
			return linkDesktopStandardControlPending("Button RegisterForEventValidation(options)")
		}
		if err := p.RegisterForEventValidation(client, options); err != nil {
			return err
		}
	}
	if p.StringLength == nil {
		return linkDesktopStandardControlPending("Button String.get_Length")
	}
	length, err := p.StringLength(script)
	if err != nil {
		return err
	}
	if length > 0 {
		if err := p.add(23, script); err != nil {
			return err
		}
		legacyRendering, err := p.boolean("EnableLegacyRendering")
		if err != nil {
			return err
		}
		if legacyRendering {
			if p.Output.AddNamedAttribute == nil {
				return linkDesktopStandardControlPending("Button HtmlTextWriter.AddAttribute(name,string,false)")
			}
			if err := p.Output.AddNamedAttribute(p.Writer, legacy.TextFromString("language"), legacy.TextFromString("javascript"), false); err != nil {
				return err
			}
		}
	}
	enabled, err := p.boolean("Enabled")
	if err != nil {
		return err
	}
	if enabled && !isEnabled {
		if err := p.add(13, legacy.TextFromString("disabled")); err != nil {
			return err
		}
	}
	if p.BaseAddAttributesToRender == nil {
		return linkDesktopStandardControlPending("Button WebControl.AddAttributesToRender")
	}
	return p.BaseAddAttributesToRender(p.Control, p.Writer)
}

// Original Button.RenderContents RVA1025777 is just ret; Text is the input
// value attribute, not child text, and no Page/button event is raised here.
func RenderLinkDesktopButtonContents(LinkDesktopStandardButtonRenderSteps) error { return nil }
