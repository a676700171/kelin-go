package render

import "kelin-go/internal/legacy"

// Render-only dependencies. Page state/MAC, response buffers, resources and
// Control loading remain real host objects rather than fabricated HTML/state.
type LinkDesktopHtmlHeadFormRenderSteps struct {
	Control, Writer                        any
	Page                                   func(control any) (any, error)
	PageBoolean                            func(page any, property string) (bool, error)
	Request                                func(page any) (any, error)
	Browser                                func(request any) (any, error)
	BrowserItem                            func(browser any, key legacy.Text) (legacy.Text, error)
	StringNotEqual                         func(left, right legacy.Text) (bool, error)
	TitleField                             func(control any) (any, error)
	CachedTitleField                       func(control any) (legacy.Text, error)
	StyleSheetField                        func(control any) (any, error)
	RenderStyleSheetObject                 func(styleSheet, writer any) error
	BaseRenderChildren                     func(control, writer any) error
	UniqueID                               func(control any) (legacy.Text, error)
	OnFormRender                           func(page any) error
	BeginFormRender                        func(page, writer any, uniqueID legacy.Text) error
	EndFormRender                          func(page, writer any, uniqueID legacy.Text) error
	EndFormRenderHiddenFields              func(page, writer any, uniqueID legacy.Text) error
	EndFormRenderArrayAndExpandoAttribute  func(page, writer any, uniqueID legacy.Text) error
	EndFormRenderPostBackAndWebFormsScript func(page, writer any, uniqueID legacy.Text) error
	OnFormPostRender                       func(page any) error
	InnerWriter                            func(writer any) (any, error)
	AsHttpWriter                           func(innerWriter any) (any, error)
	Context                                func(control any) (any, error)
	RuntimeConfig                          func(context any) (any, error)
	PagesSection                           func(config any) (any, error)
	RenderAllHiddenFieldsAtTopOfForm       func(pagesSection any) (bool, error)
	SetHasBeenClearedRecently              func(httpWriter any, value bool) error
	HasBeenClearedRecently                 func(httpWriter any) (bool, error)
	ResponseBufferCountAfterFlush          func(httpWriter any) (int32, error)
	MoveResponseBufferRangeForward         func(httpWriter any, start, length, destination int32) error
	// This adapter performs SR.GetString(Form_Needs_Page), new HttpException,
	// throw. A nil returned error is a missing exception, not successful rendering.
	FormNeedsPage             func() error
	SetAttribute              func(control any, name, value legacy.Text) error
	NewStringBuilder          func(value legacy.Text) (any, error)
	StringBuilderAppend       func(builder any, value legacy.Text) (any, error)
	StringBuilderToString     func(builder any) (legacy.Text, error)
	ClientScript              func(page any) (any, error)
	HtmlFormType              func() (any, error)
	GetWebResourceURL         func(clientScript, typ any, resource legacy.Text) (legacy.Text, error)
	HtmlAttributeEncode       func(value legacy.Text) (legacy.Text, error)
	URLEncodeSpaces           func(value legacy.Text) (legacy.Text, error)
	WriteText                 func(writer any, value legacy.Text) error
	WriteLineText             func(writer any, value legacy.Text) error
	BeginEnumTag              func(writer any, tag int32) error
	EndTag                    func(writer any) error
	TagName                   func(control any) (legacy.Text, error)
	Text                      func(control any, property string) (legacy.Text, error)
	Attributes                func(control any) (any, error)
	RenderAttributeCollection func(attributes, writer any) error
	ViewState                 func(control any) (any, error)
	RemoveViewStateItem       func(viewState any, key legacy.Text) error
	WriteBeginTag             func(writer any, tag legacy.Text) error
	WriteEndTag               func(writer any, tag legacy.Text) error
	WriteAttribute            func(writer any, name, value legacy.Text) error
	WriteChar                 func(writer any, value uint16) error
	RenderAttributes          func(control, writer any) error
	RenderBeginTag            func(control, writer any) error
	RenderChildren            func(control, writer any) error
	RenderEndTag              func(control, writer any) error
	BaseContainerRender       func(control, writer any) error
}

func linkDesktopHtmlHeadFormPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlHead/Form " + stage)
}
func (p LinkDesktopHtmlHeadFormRenderSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopHtmlHeadFormPending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}
func (p LinkDesktopHtmlHeadFormRenderSteps) baseChildren() error {
	if p.BaseRenderChildren == nil {
		return linkDesktopHtmlHeadFormPending("nonvirtual Control.RenderChildren")
	}
	return p.BaseRenderChildren(p.Control, p.Writer)
}
func (p LinkDesktopHtmlHeadFormRenderSteps) uniqueID() (legacy.Text, error) {
	if p.UniqueID == nil {
		return nil, linkDesktopHtmlHeadFormPending("virtual Control.get_UniqueID")
	}
	return p.UniqueID(p.Control)
}
func (p LinkDesktopHtmlHeadFormRenderSteps) formEnd(page any, action func(page, writer any, uniqueID legacy.Text) error, stage string) error {
	// The getter is evaluated before the virtual Page call in the original IL.
	id, err := p.uniqueID()
	if err != nil {
		return err
	}
	if action == nil {
		return linkDesktopHtmlHeadFormPending(stage)
	}
	return action(page, p.Writer, id)
}

// HtmlHead.RenderStyleSheet RVA970063/21 bytes: do not lazily create a sheet,
// and do not cache the first raw field value before its null check.
func RenderLinkDesktopHtmlHeadStyleSheet(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.StyleSheetField == nil {
		return linkDesktopHtmlHeadFormPending("ldfld _styleSheet")
	}
	sheet, err := p.StyleSheetField(p.Control)
	if err != nil || sheet == nil {
		return err
	}
	sheet, err = p.StyleSheetField(p.Control)
	if err != nil {
		return err
	}
	if p.RenderStyleSheetObject == nil {
		return linkDesktopHtmlHeadFormPending("StyleSheetInternal.Render")
	}
	return p.RenderStyleSheetObject(sheet, p.Writer)
}

// HtmlHead.RenderChildren RVA969956/95 bytes. The fallback title is raw Write,
// not HtmlEncode, and browser CSS suppression is an exact string comparison.
func RenderLinkDesktopHtmlHeadChildren(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if err := p.baseChildren(); err != nil {
		return err
	}
	if p.TitleField == nil {
		return linkDesktopHtmlHeadFormPending("ldfld _title")
	}
	title, err := p.TitleField(p.Control)
	if err != nil {
		return err
	}
	if title == nil {
		if p.BeginEnumTag == nil {
			return linkDesktopHtmlHeadFormPending("HtmlTextWriter.RenderBeginTag(enum)")
		}
		if err := p.BeginEnumTag(p.Writer, 89); err != nil {
			return err
		}
		if p.CachedTitleField == nil {
			return linkDesktopHtmlHeadFormPending("ldfld _cachedTitleText")
		}
		text, err := p.CachedTitleField(p.Control)
		if err != nil {
			return err
		}
		if text != nil {
			text, err = p.CachedTitleField(p.Control)
			if err != nil {
				return err
			}
			if p.WriteText == nil {
				return linkDesktopHtmlHeadFormPending("TextWriter.Write(string)")
			}
			if err := p.WriteText(p.Writer, text); err != nil {
				return err
			}
		}
		if p.EndTag == nil {
			return linkDesktopHtmlHeadFormPending("HtmlTextWriter.RenderEndTag()")
		}
		if err := p.EndTag(p.Writer); err != nil {
			return err
		}
	}
	page, err := p.page()
	if err != nil {
		return err
	}
	if p.Request == nil {
		return linkDesktopHtmlHeadFormPending("Page.get_Request")
	}
	request, err := p.Request(page)
	if err != nil {
		return err
	}
	if p.Browser == nil {
		return linkDesktopHtmlHeadFormPending("HttpRequest.get_Browser")
	}
	browser, err := p.Browser(request)
	if err != nil {
		return err
	}
	if p.BrowserItem == nil {
		return linkDesktopHtmlHeadFormPending("Browser.get_Item")
	}
	suppression, err := p.BrowserItem(browser, legacy.TextFromString("requiresXhtmlCssSuppression"))
	if err != nil {
		return err
	}
	if p.StringNotEqual == nil {
		return linkDesktopHtmlHeadFormPending("String.op_Inequality")
	}
	render, err := p.StringNotEqual(suppression, legacy.TextFromString("true"))
	if err != nil || !render {
		return err
	}
	return RenderLinkDesktopHtmlHeadStyleSheet(p)
}

// HtmlForm.RenderChildren RVA905908/205 bytes. All Page calls use the initial
// cached Page, but every form identity read remains fresh at its IL location.
func RenderLinkDesktopHtmlFormChildren(p LinkDesktopHtmlHeadFormRenderSteps) error {
	page, err := p.page()
	if err != nil {
		return err
	}
	if page != nil {
		if p.OnFormRender == nil {
			return linkDesktopHtmlHeadFormPending("Page.OnFormRender")
		}
		if err := p.OnFormRender(page); err != nil {
			return err
		}
		if err := p.formEnd(page, p.BeginFormRender, "Page.BeginFormRender"); err != nil {
			return err
		}
	}
	if p.InnerWriter == nil {
		return linkDesktopHtmlHeadFormPending("HtmlTextWriter.get_InnerWriter")
	}
	inner, err := p.InnerWriter(p.Writer)
	if err != nil {
		return err
	}
	if p.AsHttpWriter == nil {
		return linkDesktopHtmlHeadFormPending("isinst HttpWriter")
	}
	httpWriter, err := p.AsHttpWriter(inner)
	if err != nil {
		return err
	}
	top := false
	if page != nil && httpWriter != nil {
		if p.Context == nil {
			return linkDesktopHtmlHeadFormPending("virtual Control.get_Context")
		}
		context, err := p.Context(p.Control)
		if err != nil {
			return err
		}
		if p.RuntimeConfig == nil {
			return linkDesktopHtmlHeadFormPending("RuntimeConfig.GetConfig(context)")
		}
		config, err := p.RuntimeConfig(context)
		if err != nil {
			return err
		}
		if p.PagesSection == nil {
			return linkDesktopHtmlHeadFormPending("RuntimeConfig.get_Pages")
		}
		section, err := p.PagesSection(config)
		if err != nil {
			return err
		}
		if p.RenderAllHiddenFieldsAtTopOfForm == nil {
			return linkDesktopHtmlHeadFormPending("PagesSection.get_RenderAllHiddenFieldsAtTopOfForm")
		}
		top, err = p.RenderAllHiddenFieldsAtTopOfForm(section)
		if err != nil {
			return err
		}
	}
	if top {
		if p.SetHasBeenClearedRecently == nil {
			return linkDesktopHtmlHeadFormPending("HttpWriter.set_HasBeenClearedRecently")
		}
		if err := p.SetHasBeenClearedRecently(httpWriter, false); err != nil {
			return err
		}
		if p.ResponseBufferCountAfterFlush == nil {
			return linkDesktopHtmlHeadFormPending("HttpWriter.GetResponseBufferCountAfterFlush")
		}
		start, err := p.ResponseBufferCountAfterFlush(httpWriter)
		if err != nil {
			return err
		}
		if err := p.baseChildren(); err != nil {
			return err
		}
		end, err := p.ResponseBufferCountAfterFlush(httpWriter)
		if err != nil {
			return err
		}
		if err := p.formEnd(page, p.EndFormRenderHiddenFields, "Page.EndFormRenderHiddenFields"); err != nil {
			return err
		}
		if p.HasBeenClearedRecently == nil {
			return linkDesktopHtmlHeadFormPending("HttpWriter.get_HasBeenClearedRecently")
		}
		cleared, err := p.HasBeenClearedRecently(httpWriter)
		if err != nil {
			return err
		}
		if !cleared {
			postHidden, err := p.ResponseBufferCountAfterFlush(httpWriter)
			if err != nil {
				return err
			}
			if p.MoveResponseBufferRangeForward == nil {
				return linkDesktopHtmlHeadFormPending("HttpWriter.MoveResponseBufferRangeForward")
			}
			if err := p.MoveResponseBufferRangeForward(httpWriter, end, postHidden-end, start); err != nil {
				return err
			}
		}
		if err := p.formEnd(page, p.EndFormRenderArrayAndExpandoAttribute, "Page.EndFormRenderArrayAndExpandoAttribute"); err != nil {
			return err
		}
		if err := p.formEnd(page, p.EndFormRenderPostBackAndWebFormsScript, "Page.EndFormRenderPostBackAndWebFormsScript"); err != nil {
			return err
		}
	} else {
		if err := p.baseChildren(); err != nil {
			return err
		}
		if page != nil {
			if err := p.formEnd(page, p.EndFormRender, "Page.EndFormRender"); err != nil {
				return err
			}
		}
	}
	if page != nil {
		if p.OnFormPostRender == nil {
			return linkDesktopHtmlHeadFormPending("Page.OnFormPostRender")
		}
		return p.OnFormPostRender(page)
	}
	return nil
}

// HtmlForm.Render RVA904524/141 bytes. SmartNavigation emits its iframe before
// nonvirtual HtmlContainerControl.Render, with all original encoding steps.
func RenderLinkDesktopHtmlForm(p LinkDesktopHtmlHeadFormRenderSteps) error {
	page, err := p.page()
	if err != nil {
		return err
	}
	if page == nil {
		if p.FormNeedsPage == nil {
			return linkDesktopHtmlHeadFormPending("throw Form_Needs_Page HttpException")
		}
		if err := p.FormNeedsPage(); err != nil {
			return err
		}
		return linkDesktopHtmlHeadFormPending("Form_Needs_Page adapter did not throw")
	}
	if p.PageBoolean == nil {
		return linkDesktopHtmlHeadFormPending("Page.get_SmartNavigation")
	}
	smart, err := p.PageBoolean(page, "SmartNavigation")
	if err != nil {
		return err
	}
	if smart {
		if p.SetAttribute == nil {
			return linkDesktopHtmlHeadFormPending("IAttributeAccessor.SetAttribute")
		}
		if err := p.SetAttribute(p.Control, legacy.TextFromString("__smartNavEnabled"), legacy.TextFromString("true")); err != nil {
			return err
		}
		if p.NewStringBuilder == nil {
			return linkDesktopHtmlHeadFormPending("new StringBuilder(string)")
		}
		builder, err := p.NewStringBuilder(legacy.TextFromString("<IFRAME id=\"__hifSmartNav\" name=\"__hifSmartNav\" style=\"display:none\" src=\""))
		if err != nil {
			return err
		}
		freshPage, err := p.page()
		if err != nil {
			return err
		}
		if p.ClientScript == nil {
			return linkDesktopHtmlHeadFormPending("Page.get_ClientScript")
		}
		clientScript, err := p.ClientScript(freshPage)
		if err != nil {
			return err
		}
		if p.HtmlFormType == nil {
			return linkDesktopHtmlHeadFormPending("Type.GetTypeFromHandle(HtmlForm)")
		}
		typ, err := p.HtmlFormType()
		if err != nil {
			return err
		}
		if p.GetWebResourceURL == nil {
			return linkDesktopHtmlHeadFormPending("ClientScriptManager.GetWebResourceUrl")
		}
		resource, err := p.GetWebResourceURL(clientScript, typ, legacy.TextFromString("SmartNav.htm"))
		if err != nil {
			return err
		}
		if p.HtmlAttributeEncode == nil {
			return linkDesktopHtmlHeadFormPending("HttpUtility.HtmlAttributeEncode")
		}
		resource, err = p.HtmlAttributeEncode(resource)
		if err != nil {
			return err
		}
		if p.URLEncodeSpaces == nil {
			return linkDesktopHtmlHeadFormPending("HttpUtility.UrlEncodeSpaces")
		}
		resource, err = p.URLEncodeSpaces(resource)
		if err != nil {
			return err
		}
		if p.StringBuilderAppend == nil {
			return linkDesktopHtmlHeadFormPending("StringBuilder.Append(string)")
		}
		if _, err := p.StringBuilderAppend(builder, resource); err != nil {
			return err
		}
		if _, err := p.StringBuilderAppend(builder, legacy.TextFromString("\"></IFRAME>")); err != nil {
			return err
		}
		if p.StringBuilderToString == nil {
			return linkDesktopHtmlHeadFormPending("virtual Object.ToString")
		}
		text, err := p.StringBuilderToString(builder)
		if err != nil {
			return err
		}
		if p.WriteLineText == nil {
			return linkDesktopHtmlHeadFormPending("TextWriter.WriteLine(string)")
		}
		if err := p.WriteLineText(p.Writer, text); err != nil {
			return err
		}
	}
	if p.BaseContainerRender == nil {
		return linkDesktopHtmlHeadFormPending("nonvirtual HtmlContainerControl.Render")
	}
	return p.BaseContainerRender(p.Control, p.Writer)
}

func RenderLinkDesktopHtmlControlAttributes(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.Text == nil {
		return linkDesktopHtmlHeadFormPending("virtual Control.get_ID")
	}
	id, err := p.Text(p.Control, "ID")
	if err != nil {
		return err
	}
	if id != nil {
		client, err := p.Text(p.Control, "ClientID")
		if err != nil {
			return err
		}
		if p.WriteAttribute == nil {
			return linkDesktopHtmlHeadFormPending("HtmlTextWriter.WriteAttribute(string,string)")
		}
		if err := p.WriteAttribute(p.Writer, legacy.TextFromString("id"), client); err != nil {
			return err
		}
	}
	if p.Attributes == nil {
		return linkDesktopHtmlHeadFormPending("nonvirtual HtmlControl.get_Attributes")
	}
	attributes, err := p.Attributes(p.Control)
	if err != nil {
		return err
	}
	if p.RenderAttributeCollection == nil {
		return linkDesktopHtmlHeadFormPending("AttributeCollection.Render")
	}
	return p.RenderAttributeCollection(attributes, p.Writer)
}

func RenderLinkDesktopHtmlContainerAttributes(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.ViewState == nil {
		return linkDesktopHtmlHeadFormPending("virtual Control.get_ViewState")
	}
	state, err := p.ViewState(p.Control)
	if err != nil {
		return err
	}
	if p.RemoveViewStateItem == nil {
		return linkDesktopHtmlHeadFormPending("StateBag.Remove(innerhtml)")
	}
	if err := p.RemoveViewStateItem(state, legacy.TextFromString("innerhtml")); err != nil {
		return err
	}
	return RenderLinkDesktopHtmlControlAttributes(p)
}

func RenderLinkDesktopHtmlBeginTag(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.TagName == nil {
		return linkDesktopHtmlHeadFormPending("virtual HtmlControl.get_TagName")
	}
	name, err := p.TagName(p.Control)
	if err != nil {
		return err
	}
	if p.WriteBeginTag == nil {
		return linkDesktopHtmlHeadFormPending("HtmlTextWriter.WriteBeginTag")
	}
	if err := p.WriteBeginTag(p.Writer, name); err != nil {
		return err
	}
	if p.RenderAttributes == nil {
		return linkDesktopHtmlHeadFormPending("virtual RenderAttributes")
	}
	if err := p.RenderAttributes(p.Control, p.Writer); err != nil {
		return err
	}
	if p.WriteChar == nil {
		return linkDesktopHtmlHeadFormPending("TextWriter.Write(char)")
	}
	return p.WriteChar(p.Writer, 62)
}

func RenderLinkDesktopHtmlEndTag(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.TagName == nil {
		return linkDesktopHtmlHeadFormPending("virtual HtmlControl.get_TagName")
	}
	name, err := p.TagName(p.Control)
	if err != nil {
		return err
	}
	if p.WriteEndTag == nil {
		return linkDesktopHtmlHeadFormPending("HtmlTextWriter.WriteEndTag")
	}
	return p.WriteEndTag(p.Writer, name)
}

func RenderLinkDesktopHtmlControl(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if p.RenderBeginTag == nil {
		return linkDesktopHtmlHeadFormPending("virtual RenderBeginTag")
	}
	return p.RenderBeginTag(p.Control, p.Writer)
}

func RenderLinkDesktopHtmlContainer(p LinkDesktopHtmlHeadFormRenderSteps) error {
	if err := RenderLinkDesktopHtmlControl(p); err != nil {
		return err
	}
	if p.RenderChildren == nil {
		return linkDesktopHtmlHeadFormPending("virtual Control.RenderChildren")
	}
	if err := p.RenderChildren(p.Control, p.Writer); err != nil {
		return err
	}
	if p.RenderEndTag == nil {
		return linkDesktopHtmlHeadFormPending("virtual RenderEndTag")
	}
	return p.RenderEndTag(p.Control, p.Writer)
}
