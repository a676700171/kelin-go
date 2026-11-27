package render

import "kelin-go/internal/legacy"

// HtmlForm.RenderAttributes uses two CLR enumerators with finally/Dispose,
// unlike WebControl's attribute loop. No sorting or rollback is introduced.
type LinkDesktopHtmlFormAttributesSteps struct {
	Host                  LinkDesktopHtmlHeadFormRenderSteps
	NewArrayList          func() (any, error)
	ArrayListAdd          func(list any, value legacy.Text) (int32, error)
	ArrayListEnumerator   func(list any) (any, error)
	AttributeKeys         func(attributes any) (any, error)
	GetEnumerator         func(keys any) (any, error)
	MoveNext              func(enumerator any) (bool, error)
	Current               func(enumerator any) (any, error)
	CastString            func(value any) (legacy.Text, error)
	AsDisposable          func(enumerator any) (any, error)
	Dispose               func(disposable any) error
	IsValidFormAttribute  func(writer any, name legacy.Text) (bool, error)
	AttributeItem         func(attributes any, name legacy.Text) (legacy.Text, error)
	RemoveAttribute       func(attributes any, name legacy.Text) error
	EnableLegacyRendering func(control any) (bool, error)
	// Name is virtual; Method and DefaultButton are nonvirtual original getters.
	Text                        func(control any, property string) (legacy.Text, error)
	GetActionAttribute          func(control any) (legacy.Text, error)
	WriteEncodedAttribute       func(writer any, name, value legacy.Text, encode bool) error
	RequestInternal             func(page any) (any, error)
	BrowserVersion              func(browser any, property string) (any, error)
	VersionMajor                func(version any) (int32, error)
	XhtmlConformanceMode        func(page any) (int32, error)
	PageText                    func(page any, property string) (legacy.Text, error)
	StringIsNullOrEmpty         func(value legacy.Text) (bool, error)
	StringLength                func(value legacy.Text) (int32, error)
	StringEndsWithChar          func(value legacy.Text, ch uint16) (bool, error)
	StringConcat                func(left, right legacy.Text) (legacy.Text, error)
	CurrentCulture              func() (any, error)
	StringToLower               func(value legacy.Text, culture any) (legacy.Text, error)
	StringContains              func(value, needle legacy.Text) (bool, error)
	ClientSupportsJavaScript    func(page any) (bool, error)
	RegisterOnSubmitStatement   func(clientScript, typ any, key, script legacy.Text) error
	FindControl                 func(owner any, id legacy.Text) (any, error)
	NewCharArray                func(length int32) (any, error)
	SetCharElement              func(array any, index int32, ch uint16) error
	StringIndexOfAny            func(value legacy.Text, chars any) (int32, error)
	AsButtonControl             func(control any) (any, error)
	RegisterDefaultButtonScript func(clientScript, control, writer any, useAddAttribute bool) error
	NewObjectArray              func(length int32) (any, error)
	SetObjectElement            func(array any, index int32, value legacy.Text) error
	ResourceString              func(key legacy.Text, args any) (legacy.Text, error)
	// Performs new InvalidOperationException(message), throw. Nil is pending.
	ThrowInvalidDefaultButton func(message legacy.Text) error
	EnsureID                  func(control any) error
}

func linkDesktopHtmlFormAttributesPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlForm.RenderAttributes " + stage)
}
func (p LinkDesktopHtmlFormAttributesSteps) attributes() (any, error) {
	if p.Host.Attributes == nil {
		return nil, linkDesktopHtmlFormAttributesPending("nonvirtual HtmlControl.get_Attributes")
	}
	return p.Host.Attributes(p.Host.Control)
}
func (p LinkDesktopHtmlFormAttributesSteps) text(property string) (legacy.Text, error) {
	if p.Text == nil {
		return nil, linkDesktopHtmlFormAttributesPending("get_" + property)
	}
	return p.Text(p.Host.Control, property)
}
func (p LinkDesktopHtmlFormAttributesSteps) add(name string, value legacy.Text) error {
	if p.Host.WriteAttribute == nil {
		return linkDesktopHtmlFormAttributesPending("HtmlTextWriter.WriteAttribute(string,string)")
	}
	return p.Host.WriteAttribute(p.Host.Writer, legacy.TextFromString(name), value)
}
func (p LinkDesktopHtmlFormAttributesSteps) remove(name legacy.Text) error {
	attributes, err := p.attributes()
	if err != nil {
		return err
	}
	if p.RemoveAttribute == nil {
		return linkDesktopHtmlFormAttributesPending("AttributeCollection.Remove")
	}
	return p.RemoveAttribute(attributes, name)
}
func (p LinkDesktopHtmlFormAttributesSteps) item(name string) (legacy.Text, error) {
	attributes, err := p.attributes()
	if err != nil {
		return nil, err
	}
	if p.AttributeItem == nil {
		return nil, linkDesktopHtmlFormAttributesPending("AttributeCollection.get_Item")
	}
	return p.AttributeItem(attributes, legacy.TextFromString(name))
}

// Cleanup belongs only to an already acquired enumerator. A finally failure
// replaces the body error rather than joining or silently discarding it.
func (p LinkDesktopHtmlFormAttributesSteps) enumerate(enumerator any, visit func(legacy.Text) error) (err error) {
	defer func() {
		if p.AsDisposable == nil {
			err = linkDesktopHtmlFormAttributesPending("isinst IDisposable")
			return
		}
		disposable, finalErr := p.AsDisposable(enumerator)
		if finalErr != nil {
			err = finalErr
			return
		}
		if disposable == nil {
			return
		}
		if p.Dispose == nil {
			err = linkDesktopHtmlFormAttributesPending("IDisposable.Dispose")
			return
		}
		if finalErr := p.Dispose(disposable); finalErr != nil {
			err = finalErr
		}
	}()
	for {
		if p.MoveNext == nil {
			return linkDesktopHtmlFormAttributesPending("IEnumerator.MoveNext")
		}
		next, err := p.MoveNext(enumerator)
		if err != nil || !next {
			return err
		}
		if p.Current == nil {
			return linkDesktopHtmlFormAttributesPending("IEnumerator.get_Current")
		}
		current, err := p.Current(enumerator)
		if err != nil {
			return err
		}
		if p.CastString == nil {
			return linkDesktopHtmlFormAttributesPending("castclass String")
		}
		name, err := p.CastString(current)
		if err != nil {
			return err
		}
		if err := visit(name); err != nil {
			return err
		}
	}
}

func (p LinkDesktopHtmlFormAttributesSteps) requestInternal(page any) (any, error) {
	if p.RequestInternal == nil {
		return nil, linkDesktopHtmlFormAttributesPending("Page.get_RequestInternal")
	}
	return p.RequestInternal(page)
}
func (p LinkDesktopHtmlFormAttributesSteps) browserMajor(page any, property string) (int32, error) {
	request, err := p.requestInternal(page)
	if err != nil {
		return 0, err
	}
	if p.Host.Browser == nil {
		return 0, linkDesktopHtmlFormAttributesPending("HttpRequest.get_Browser")
	}
	browser, err := p.Host.Browser(request)
	if err != nil {
		return 0, err
	}
	if p.BrowserVersion == nil {
		return 0, linkDesktopHtmlFormAttributesPending("Browser.get_" + property)
	}
	version, err := p.BrowserVersion(browser, property)
	if err != nil {
		return 0, err
	}
	if p.VersionMajor == nil {
		return 0, linkDesktopHtmlFormAttributesPending("Version.get_Major")
	}
	return p.VersionMajor(version)
}

func (p LinkDesktopHtmlFormAttributesSteps) scriptAllowed(page any, script legacy.Text) (bool, error) {
	if p.ClientSupportsJavaScript == nil {
		return false, linkDesktopHtmlFormAttributesPending("Page.get_ClientSupportsJavaScript")
	}
	supports, err := p.ClientSupportsJavaScript(page)
	if err != nil || supports {
		return supports, err
	}
	if p.CurrentCulture == nil {
		return false, linkDesktopHtmlFormAttributesPending("CultureInfo.get_CurrentCulture")
	}
	culture, err := p.CurrentCulture()
	if err != nil {
		return false, err
	}
	if p.StringToLower == nil {
		return false, linkDesktopHtmlFormAttributesPending("String.ToLower(culture)")
	}
	lower, err := p.StringToLower(script, culture)
	if err != nil {
		return false, err
	}
	if p.StringContains == nil {
		return false, linkDesktopHtmlFormAttributesPending("String.Contains(javascript)")
	}
	contains, err := p.StringContains(lower, legacy.TextFromString("javascript"))
	return !contains, err
}

func (p LinkDesktopHtmlFormAttributesSteps) onSubmit(page any, legacyRendering bool) error {
	if p.PageText == nil {
		return linkDesktopHtmlFormAttributesPending("Page.get_ClientOnSubmitEvent")
	}
	script, err := p.PageText(page, "ClientOnSubmitEvent")
	if err != nil {
		return err
	}
	if p.StringIsNullOrEmpty == nil {
		return linkDesktopHtmlFormAttributesPending("String.IsNullOrEmpty")
	}
	empty, err := p.StringIsNullOrEmpty(script)
	if err != nil || empty {
		return err
	}
	previous, err := p.item("onsubmit")
	if err != nil {
		return err
	}
	if previous != nil {
		previous, err = p.item("onsubmit")
		if err != nil {
			return err
		}
		if p.StringLength == nil {
			return linkDesktopHtmlFormAttributesPending("String.get_Length")
		}
		length, err := p.StringLength(previous)
		if err != nil {
			return err
		}
		if length > 0 {
			if p.StringEndsWithChar == nil {
				return linkDesktopHtmlFormAttributesPending("StringUtil.StringEndsWith")
			}
			semicolon, err := p.StringEndsWithChar(previous, 59)
			if err != nil {
				return err
			}
			if !semicolon {
				if p.StringConcat == nil {
					return linkDesktopHtmlFormAttributesPending("String.Concat")
				}
				previous, err = p.StringConcat(previous, legacy.TextFromString(";"))
				if err != nil {
					return err
				}
			}
			allowed, err := p.scriptAllowed(page, previous)
			if err != nil {
				return err
			}
			if allowed {
				if p.Host.ClientScript == nil {
					return linkDesktopHtmlFormAttributesPending("Page.get_ClientScript")
				}
				client, err := p.Host.ClientScript(page)
				if err != nil {
					return err
				}
				if p.Host.HtmlFormType == nil {
					return linkDesktopHtmlFormAttributesPending("Type.GetTypeFromHandle(HtmlForm)")
				}
				typ, err := p.Host.HtmlFormType()
				if err != nil {
					return err
				}
				if p.RegisterOnSubmitStatement == nil {
					return linkDesktopHtmlFormAttributesPending("RegisterOnSubmitStatement")
				}
				if err := p.RegisterOnSubmitStatement(client, typ, legacy.TextFromString("OnSubmitScript"), previous); err != nil {
					return err
				}
			}
			if err := p.remove(legacy.TextFromString("onsubmit")); err != nil {
				return err
			}
		}
	}
	allowed, err := p.scriptAllowed(page, script)
	if err != nil || !allowed {
		return err
	}
	if legacyRendering {
		if p.WriteEncodedAttribute == nil {
			return linkDesktopHtmlFormAttributesPending("WriteAttribute(string,string,false)")
		}
		if err := p.WriteEncodedAttribute(p.Host.Writer, legacy.TextFromString("language"), legacy.TextFromString("javascript"), false); err != nil {
			return err
		}
	}
	return p.add("onsubmit", script)
}

func (p LinkDesktopHtmlFormAttributesSteps) defaultButton(page any) error {
	request, err := p.requestInternal(page)
	if err != nil || request == nil {
		return err
	}
	major, err := p.browserMajor(page, "EcmaScriptVersion")
	if err != nil || major <= 0 {
		return err
	}
	major, err = p.browserMajor(page, "W3CDomVersion")
	if err != nil || major <= 0 {
		return err
	}
	id, err := p.text("DefaultButton")
	if err != nil {
		return err
	}
	if p.StringLength == nil {
		return linkDesktopHtmlFormAttributesPending("String.get_Length")
	}
	length, err := p.StringLength(id)
	if err != nil || length <= 0 {
		return err
	}
	id, err = p.text("DefaultButton")
	if err != nil {
		return err
	}
	if p.FindControl == nil {
		return linkDesktopHtmlFormAttributesPending("virtual Control.FindControl")
	}
	button, err := p.FindControl(p.Host.Control, id)
	if err != nil {
		return err
	}
	if button == nil {
		freshPage, err := p.Host.page()
		if err != nil {
			return err
		}
		if freshPage != nil {
			if p.NewCharArray == nil {
				return linkDesktopHtmlFormAttributesPending("newarr Char[2]")
			}
			chars, err := p.NewCharArray(2)
			if err != nil {
				return err
			}
			if p.SetCharElement == nil {
				return linkDesktopHtmlFormAttributesPending("stelem.i2")
			}
			if err := p.SetCharElement(chars, 0, 36); err != nil {
				return err
			}
			if err := p.SetCharElement(chars, 1, 58); err != nil {
				return err
			}
			id, err = p.text("DefaultButton")
			if err != nil {
				return err
			}
			if p.StringIndexOfAny == nil {
				return linkDesktopHtmlFormAttributesPending("String.IndexOfAny")
			}
			index, err := p.StringIndexOfAny(id, chars)
			if err != nil {
				return err
			}
			if index != -1 {
				freshPage, err = p.Host.page()
				if err != nil {
					return err
				}
				id, err = p.text("DefaultButton")
				if err != nil {
					return err
				}
				button, err = p.FindControl(freshPage, id)
				if err != nil {
					return err
				}
			}
		}
	}
	if p.AsButtonControl == nil {
		return linkDesktopHtmlFormAttributesPending("isinst IButtonControl")
	}
	iface, err := p.AsButtonControl(button)
	if err != nil {
		return err
	}
	if iface != nil {
		if p.Host.ClientScript == nil {
			return linkDesktopHtmlFormAttributesPending("Page.get_ClientScript")
		}
		client, err := p.Host.ClientScript(page)
		if err != nil {
			return err
		}
		if p.RegisterDefaultButtonScript == nil {
			return linkDesktopHtmlFormAttributesPending("RegisterDefaultButtonScript")
		}
		return p.RegisterDefaultButtonScript(client, button, p.Host.Writer, false)
	}
	if p.NewObjectArray == nil {
		return linkDesktopHtmlFormAttributesPending("newarr Object[1]")
	}
	args, err := p.NewObjectArray(1)
	if err != nil {
		return err
	}
	id, err = p.hostTextID()
	if err != nil {
		return err
	}
	if p.SetObjectElement == nil {
		return linkDesktopHtmlFormAttributesPending("stelem.ref")
	}
	if err := p.SetObjectElement(args, 0, id); err != nil {
		return err
	}
	if p.ResourceString == nil {
		return linkDesktopHtmlFormAttributesPending("SR.GetString")
	}
	message, err := p.ResourceString(legacy.TextFromString("HtmlForm_OnlyIButtonControlCanBeDefaultButton"), args)
	if err != nil {
		return err
	}
	if p.ThrowInvalidDefaultButton == nil {
		return linkDesktopHtmlFormAttributesPending("throw InvalidOperationException")
	}
	if err := p.ThrowInvalidDefaultButton(message); err != nil {
		return err
	}
	return linkDesktopHtmlFormAttributesPending("InvalidOperationException adapter did not throw")
}

func (p LinkDesktopHtmlFormAttributesSteps) hostTextID() (legacy.Text, error) {
	if p.Host.Text == nil {
		return nil, linkDesktopHtmlFormAttributesPending("virtual Control.get_ID")
	}
	return p.Host.Text(p.Host.Control, "ID")
}

// Original HtmlForm.RenderAttributes RVA905044/823 bytes, two finally regions.
func RenderLinkDesktopHtmlFormAttributes(p LinkDesktopHtmlFormAttributesSteps) error {
	if p.NewArrayList == nil {
		return linkDesktopHtmlFormAttributesPending("new ArrayList")
	}
	invalid, err := p.NewArrayList()
	if err != nil {
		return err
	}
	attributes, err := p.attributes()
	if err != nil {
		return err
	}
	if p.AttributeKeys == nil {
		return linkDesktopHtmlFormAttributesPending("AttributeCollection.get_Keys")
	}
	keys, err := p.AttributeKeys(attributes)
	if err != nil {
		return err
	}
	if p.GetEnumerator == nil {
		return linkDesktopHtmlFormAttributesPending("IEnumerable.GetEnumerator")
	}
	enumerator, err := p.GetEnumerator(keys)
	if err != nil {
		return err
	}
	if err := p.enumerate(enumerator, func(name legacy.Text) error {
		if p.IsValidFormAttribute == nil {
			return linkDesktopHtmlFormAttributesPending("HtmlTextWriter.IsValidFormAttribute")
		}
		valid, err := p.IsValidFormAttribute(p.Host.Writer, name)
		if err != nil || valid {
			return err
		}
		if p.ArrayListAdd == nil {
			return linkDesktopHtmlFormAttributesPending("ArrayList.Add")
		}
		_, err = p.ArrayListAdd(invalid, name)
		return err
	}); err != nil {
		return err
	}
	if p.ArrayListEnumerator == nil {
		return linkDesktopHtmlFormAttributesPending("ArrayList.GetEnumerator")
	}
	enumerator, err = p.ArrayListEnumerator(invalid)
	if err != nil {
		return err
	}
	if err := p.enumerate(enumerator, func(name legacy.Text) error { return p.remove(name) }); err != nil {
		return err
	}
	if p.EnableLegacyRendering == nil {
		return linkDesktopHtmlFormAttributesPending("nonvirtual Control.get_EnableLegacyRendering")
	}
	legacyRendering, err := p.EnableLegacyRendering(p.Host.Control)
	if err != nil {
		return err
	}
	page, err := p.Host.page()
	if err != nil {
		return err
	}
	if p.IsValidFormAttribute == nil {
		return linkDesktopHtmlFormAttributesPending("HtmlTextWriter.IsValidFormAttribute")
	}
	valid, err := p.IsValidFormAttribute(p.Host.Writer, legacy.TextFromString("name"))
	if err != nil {
		return err
	}
	if valid {
		writeName := false
		if page != nil {
			request, err := p.requestInternal(page)
			if err != nil {
				return err
			}
			if request != nil {
				major, err := p.browserMajor(page, "W3CDomVersion")
				if err != nil {
					return err
				}
				if major == 0 {
					writeName = true
				} else {
					if p.XhtmlConformanceMode == nil {
						return linkDesktopHtmlFormAttributesPending("Page.get_XhtmlConformanceMode")
					}
					mode, err := p.XhtmlConformanceMode(page)
					if err != nil {
						return err
					}
					writeName = mode != 2
				}
			}
		}
		if writeName {
			name, err := p.text("Name")
			if err != nil {
				return err
			}
			if err := p.add("name", name); err != nil {
				return err
			}
		}
		if err := p.remove(legacy.TextFromString("name")); err != nil {
			return err
		}
	}
	method, err := p.text("Method")
	if err != nil {
		return err
	}
	if err := p.add("method", method); err != nil {
		return err
	}
	if err := p.remove(legacy.TextFromString("method")); err != nil {
		return err
	}
	if p.GetActionAttribute == nil {
		return linkDesktopHtmlFormAttributesPending("nonvirtual GetActionAttribute")
	}
	action, err := p.GetActionAttribute(p.Host.Control)
	if err != nil {
		return err
	}
	if p.WriteEncodedAttribute == nil {
		return linkDesktopHtmlFormAttributesPending("WriteAttribute(string,string,true)")
	}
	if err := p.WriteEncodedAttribute(p.Host.Writer, legacy.TextFromString("action"), action, true); err != nil {
		return err
	}
	if err := p.remove(legacy.TextFromString("action")); err != nil {
		return err
	}
	if page != nil {
		if err := p.onSubmit(page, legacyRendering); err != nil {
			return err
		}
		if err := p.defaultButton(page); err != nil {
			return err
		}
	}
	if p.EnsureID == nil {
		return linkDesktopHtmlFormAttributesPending("nonvirtual Control.EnsureID")
	}
	if err := p.EnsureID(p.Host.Control); err != nil {
		return err
	}
	return RenderLinkDesktopHtmlContainerAttributes(p.Host)
}
