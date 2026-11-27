package render

import "kelin-go/internal/legacy"

// Actual StyleSheetInternal/ArrayList/StyleInfo/SelectorStyleInfo owners and
// fields stay in the host. This is output-only, not style registration/state.
type LinkDesktopHtmlHeadStylesheetRenderSteps struct {
	StyleSheet, Writer      any
	StylesField             func(sheet any) (any, error)
	SelectorStylesField     func(sheet any) (any, error)
	CSSStyleStringField     func(sheet any) (legacy.Text, error)
	ArrayListCount          func(list any) (int32, error)
	ArrayListItem           func(list any, index int32) (any, error)
	CastStyleInfo           func(value any) (any, error)
	CastSelectorStyleInfo   func(value any) (any, error)
	StyleInfoStyle          func(info any) (any, error)
	StyleInfoResolver       func(info any) (any, error)
	SelectorInfoSelector    func(info any) (legacy.Text, error)
	SelectorInfoStyle       func(info any) (any, error)
	SelectorInfoResolver    func(info any) (any, error)
	RegisteredCssClassField func(style any) (legacy.Text, error)
	StringLength            func(value legacy.Text) (int32, error)
	StringConcat            func(left, right legacy.Text) (legacy.Text, error)
	AddAttribute            func(writer any, key int32, value legacy.Text) error
	BeginEnumTag            func(writer any, tag int32) error
	EndTag                  func(writer any) error
	WriteText               func(writer any, value legacy.Text) error
	NewCssWriter            func(writer any) (any, error)
	CssBeginRule            func(cssWriter any, selector legacy.Text) error
	GetStyleAttributes      func(style, resolver any) (any, error)
	RenderStyleAttributes   func(attributes, cssWriter any) error
	CssEndRule              func(cssWriter any) error
}

func linkDesktopHeadStylesheetPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlHead stylesheet " + stage)
}
func (p LinkDesktopHtmlHeadStylesheetRenderSteps) list(selectors bool) (any, error) {
	if selectors {
		if p.SelectorStylesField == nil {
			return nil, linkDesktopHeadStylesheetPending("ldfld _selectorStyles")
		}
		return p.SelectorStylesField(p.StyleSheet)
	}
	if p.StylesField == nil {
		return nil, linkDesktopHeadStylesheetPending("ldfld _styles")
	}
	return p.StylesField(p.StyleSheet)
}
func (p LinkDesktopHtmlHeadStylesheetRenderSteps) count(selectors bool) (int32, error) {
	list, err := p.list(selectors)
	if err != nil {
		return 0, err
	}
	if p.ArrayListCount == nil {
		return 0, linkDesktopHeadStylesheetPending("ArrayList.get_Count")
	}
	return p.ArrayListCount(list)
}
func (p LinkDesktopHtmlHeadStylesheetRenderSteps) item(selectors bool, index int32) (any, error) {
	list, err := p.list(selectors)
	if err != nil {
		return nil, err
	}
	if p.ArrayListItem == nil {
		return nil, linkDesktopHeadStylesheetPending("ArrayList.get_Item")
	}
	return p.ArrayListItem(list, index)
}

// StyleSheetInternal.CSSStyleString RVA970144/7 bytes is one raw field read.
func ReadLinkDesktopHtmlHeadCSSStyleString(p LinkDesktopHtmlHeadStylesheetRenderSteps) (legacy.Text, error) {
	if p.CSSStyleStringField == nil {
		return nil, linkDesktopHeadStylesheetPending("ldfld _cssStyleString")
	}
	return p.CSSStyleStringField(p.StyleSheet)
}

// Style.RegisteredCssClass RVA1123827/21 bytes is NOT the raw field reader used
// by Style.AddAttributesToRender: null selects Empty, nonnull returns fresh field.
func ReadLinkDesktopHtmlHeadRegisteredCssClass(p LinkDesktopHtmlHeadStylesheetRenderSteps, style any) (legacy.Text, error) {
	if p.RegisteredCssClassField == nil {
		return nil, linkDesktopHeadStylesheetPending("ldfld registeredCssClass")
	}
	value, err := p.RegisteredCssClassField(style)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return legacy.Text{}, nil
	}
	return p.RegisteredCssClassField(style)
}

// HtmlHead.RenderCssRule RVA970088/29 bytes submits the raw selector/rule prefix
// BEFORE virtual Style.GetStyleAttributes, then RenderCSS, then End. No finally.
func RenderLinkDesktopHtmlHeadCssRule(p LinkDesktopHtmlHeadStylesheetRenderSteps, cssWriter any, selector legacy.Text, style, resolver any) error {
	if p.CssBeginRule == nil {
		return linkDesktopHeadStylesheetPending("CssTextWriter.WriteBeginCssRule")
	}
	if err := p.CssBeginRule(cssWriter, selector); err != nil {
		return err
	}
	if p.GetStyleAttributes == nil {
		return linkDesktopHeadStylesheetPending("virtual Style.GetStyleAttributes")
	}
	attributes, err := p.GetStyleAttributes(style, resolver)
	if err != nil {
		return err
	}
	if p.RenderStyleAttributes == nil {
		return linkDesktopHeadStylesheetPending("CssStyleCollection.Render(CssTextWriter)")
	}
	if err := p.RenderStyleAttributes(attributes, cssWriter); err != nil {
		return err
	}
	if p.CssEndRule == nil {
		return linkDesktopHeadStylesheetPending("CssTextWriter.WriteEndCssRule")
	}
	return p.CssEndRule(cssWriter)
}

func (p LinkDesktopHtmlHeadStylesheetRenderSteps) renderStyles(cssWriter any) error {
	for index := int32(0); ; index++ {
		count, err := p.count(false)
		if err != nil {
			return err
		}
		if index >= count {
			return nil
		}
		value, err := p.item(false, index)
		if err != nil {
			return err
		}
		if p.CastStyleInfo == nil {
			return linkDesktopHeadStylesheetPending("castclass StyleInfo")
		}
		info, err := p.CastStyleInfo(value)
		if err != nil {
			return err
		}
		if p.StyleInfoStyle == nil {
			return linkDesktopHeadStylesheetPending("ldfld StyleInfo.style")
		}
		style, err := p.StyleInfoStyle(info)
		if err != nil {
			return err
		}
		class, err := ReadLinkDesktopHtmlHeadRegisteredCssClass(p, style)
		if err != nil {
			return err
		}
		if p.StringLength == nil {
			return linkDesktopHeadStylesheetPending("String.get_Length")
		}
		length, err := p.StringLength(class)
		if err != nil {
			return err
		}
		if length != 0 {
			if p.StringConcat == nil {
				return linkDesktopHeadStylesheetPending("String.Concat(dot,class)")
			}
			selector, err := p.StringConcat(legacy.TextFromString("."), class)
			if err != nil {
				return err
			}
			style, err = p.StyleInfoStyle(info)
			if err != nil {
				return err
			}
			if p.StyleInfoResolver == nil {
				return linkDesktopHeadStylesheetPending("ldfld StyleInfo.urlResolver")
			}
			resolver, err := p.StyleInfoResolver(info)
			if err != nil {
				return err
			}
			if err := RenderLinkDesktopHtmlHeadCssRule(p, cssWriter, selector, style, resolver); err != nil {
				return err
			}
		}
	}
}
func (p LinkDesktopHtmlHeadStylesheetRenderSteps) renderSelectors(cssWriter any) error {
	for index := int32(0); ; index++ {
		count, err := p.count(true)
		if err != nil {
			return err
		}
		if index >= count {
			return nil
		}
		value, err := p.item(true, index)
		if err != nil {
			return err
		}
		if p.CastSelectorStyleInfo == nil {
			return linkDesktopHeadStylesheetPending("castclass SelectorStyleInfo")
		}
		info, err := p.CastSelectorStyleInfo(value)
		if err != nil {
			return err
		}
		if p.SelectorInfoSelector == nil {
			return linkDesktopHeadStylesheetPending("ldfld SelectorStyleInfo.selector")
		}
		selector, err := p.SelectorInfoSelector(info)
		if err != nil {
			return err
		}
		if p.SelectorInfoStyle == nil {
			return linkDesktopHeadStylesheetPending("ldfld SelectorStyleInfo.style")
		}
		style, err := p.SelectorInfoStyle(info)
		if err != nil {
			return err
		}
		if p.SelectorInfoResolver == nil {
			return linkDesktopHeadStylesheetPending("ldfld SelectorStyleInfo.urlResolver")
		}
		resolver, err := p.SelectorInfoResolver(info)
		if err != nil {
			return err
		}
		if err := RenderLinkDesktopHtmlHeadCssRule(p, cssWriter, selector, style, resolver); err != nil {
			return err
		}
	}
}

// StyleSheetInternal.Render RVA970164/258 bytes. Nonnull empty lists/empty CSS
// strings still render a style wrapper. Lists/counts/fields remain fresh.
func RenderLinkDesktopHtmlHeadStylesheet(p LinkDesktopHtmlHeadStylesheetRenderSteps) error {
	styles, err := p.list(false)
	if err != nil {
		return err
	}
	if styles == nil {
		selectors, err := p.list(true)
		if err != nil {
			return err
		}
		if selectors == nil {
			text, err := ReadLinkDesktopHtmlHeadCSSStyleString(p)
			if err != nil {
				return err
			}
			if text == nil {
				return nil
			}
		}
	}
	if p.AddAttribute == nil {
		return linkDesktopHeadStylesheetPending("HtmlTextWriter.AddAttribute(Type)")
	}
	if err := p.AddAttribute(p.Writer, 35, legacy.TextFromString("text/css")); err != nil {
		return err
	}
	if p.BeginEnumTag == nil {
		return linkDesktopHeadStylesheetPending("HtmlTextWriter.RenderBeginTag(Style)")
	}
	if err := p.BeginEnumTag(p.Writer, 79); err != nil {
		return err
	}
	if p.NewCssWriter == nil {
		return linkDesktopHeadStylesheetPending("new CssTextWriter(HtmlTextWriter)")
	}
	cssWriter, err := p.NewCssWriter(p.Writer)
	if err != nil {
		return err
	}
	styles, err = p.list(false)
	if err != nil {
		return err
	}
	if styles != nil {
		if err := p.renderStyles(cssWriter); err != nil {
			return err
		}
	}
	selectors, err := p.list(true)
	if err != nil {
		return err
	}
	if selectors != nil {
		if err := p.renderSelectors(cssWriter); err != nil {
			return err
		}
	}
	text, err := ReadLinkDesktopHtmlHeadCSSStyleString(p)
	if err != nil {
		return err
	}
	if text != nil {
		text, err = ReadLinkDesktopHtmlHeadCSSStyleString(p)
		if err != nil {
			return err
		}
		if p.WriteText == nil {
			return linkDesktopHeadStylesheetPending("TextWriter.Write(CSSStyleString)")
		}
		if err := p.WriteText(p.Writer, text); err != nil {
			return err
		}
	}
	if p.EndTag == nil {
		return linkDesktopHeadStylesheetPending("HtmlTextWriter.RenderEndTag")
	}
	return p.EndTag(p.Writer)
}

func LinkDesktopHtmlHeadStylesheetRenderer(p LinkDesktopHtmlHeadStylesheetRenderSteps) func(any, any) error {
	return func(sheet, writer any) error {
		steps := p
		steps.StyleSheet, steps.Writer = sheet, writer
		return RenderLinkDesktopHtmlHeadStylesheet(steps)
	}
}

// Only replace the sheet-object render call. HtmlHead's two raw sheet reads,
// children/title/browser gate, Page identity and every other callback stay.
func LinkDesktopHtmlHeadStylesheetSteps(p LinkDesktopHtmlHeadFormRenderSteps, h LinkDesktopHtmlHeadStylesheetRenderSteps) LinkDesktopHtmlHeadFormRenderSteps {
	p.RenderStyleSheetObject = LinkDesktopHtmlHeadStylesheetRenderer(h)
	return p
}

// RegisteredCssClass in the Style renderer is the raw field adapter. Keep it
// raw there; only this head renderer applies the public getter's null branch.
func LinkDesktopHtmlHeadStylesheetStyleSteps(p LinkDesktopHtmlHeadStylesheetRenderSteps, h LinkDesktopStyleRenderSteps) LinkDesktopHtmlHeadStylesheetRenderSteps {
	p.RegisteredCssClassField = h.RegisteredCssClass
	p.GetStyleAttributes = func(style, resolver any) (any, error) {
		steps := h
		steps.Style = style
		return GetLinkDesktopStyleAttributes(steps, resolver)
	}
	p.RenderStyleAttributes = func(attributes, writer any) error {
		collection, ok := attributes.(*LinkDesktopCssStyleCollection)
		if !ok || collection == nil {
			return linkDesktopHeadStylesheetPending("unbound CssStyleCollection")
		}
		return collection.RenderCSS(writer)
	}
	return p
}

// CssTextWriter wraps the provided HtmlTextWriter itself, NOT InnerWriter.
// Its host dispatches raw virtual TextWriter calls on that actual wrapper.
func LinkDesktopHtmlHeadStylesheetWriterSteps(p LinkDesktopHtmlHeadStylesheetRenderSteps, h LinkDesktopCssTextWriterHost, r *LinkDesktopCssStyleRegistry) LinkDesktopHtmlHeadStylesheetRenderSteps {
	p.AddAttribute = func(writer any, key int32, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.AddAttribute(key, value)
	}
	p.BeginEnumTag = func(writer any, tag int32) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.RenderBeginTag(tag)
	}
	p.EndTag = func(writer any) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.RenderEndTag()
	}
	p.WriteText = func(writer any, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.WriteText(value)
	}
	p.NewCssWriter = func(writer any) (any, error) { return NewLinkDesktopCssTextWriter(h, r, writer) }
	p.CssBeginRule = func(writer any, selector legacy.Text) error {
		w, ok := writer.(*LinkDesktopCssTextWriter)
		if !ok || w == nil {
			return linkDesktopHeadStylesheetPending("unbound CssTextWriter")
		}
		return w.WriteBeginCssRule(selector)
	}
	p.CssEndRule = func(writer any) error {
		w, ok := writer.(*LinkDesktopCssTextWriter)
		if !ok || w == nil {
			return linkDesktopHeadStylesheetPending("unbound CssTextWriter")
		}
		return w.WriteEndCssRule()
	}
	return p
}
