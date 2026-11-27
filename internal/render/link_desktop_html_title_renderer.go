package render

import "kelin-go/internal/legacy"

// Control tree, CLR casts/resources/decoding and virtual dispatch remain actual
// host objects. These steps implement only the observed content getter/render IL.
type LinkDesktopHtmlContentRenderSteps struct {
	Control, Writer             any
	TitleTextField              func(control any) (legacy.Text, error)
	LiteralTextField            func(control any) (legacy.Text, error)
	HasControls                 func(control any) (bool, error)
	HasRenderDelegate           func(control any) (bool, error)
	RenderChildren              func(control, writer any) error
	BeginEnumTag                func(writer any, tag int32) error
	EndTag                      func(writer any) error
	WriteText                   func(writer any, value legacy.Text) error
	IsLiteralContent            func(control any) (bool, error)
	Controls                    func(control any) (any, error)
	ControlCount                func(controls any) (int32, error)
	ControlItem                 func(controls any, index int32) (any, error)
	CastLiteralControl          func(value any) (any, error)
	LiteralText                 func(control any) (legacy.Text, error)
	AsDataBoundLiteralControl   func(value any) (any, error)
	CastDataBoundLiteralControl func(value any) (any, error)
	DataBoundLiteralText        func(control any) (legacy.Text, error)
	InnerHtml                   func(control any) (legacy.Text, error)
	HtmlDecode                  func(value legacy.Text) (legacy.Text, error)
	NewObjectArray              func(length int32) (any, error)
	ID                          func(control any) (legacy.Text, error)
	SetObjectElement            func(array any, index int32, value any) error
	ResourceString              func(key legacy.Text, arguments any) (legacy.Text, error)
	ThrowHttpException          func(message legacy.Text) error
}

func linkDesktopHtmlContentPending(stage string) error {
	return linkDesktopStandardControlPending("Html content " + stage)
}
func (p LinkDesktopHtmlContentRenderSteps) titleField() (legacy.Text, error) {
	if p.TitleTextField == nil {
		return nil, linkDesktopHtmlContentPending("ldfld HtmlTitle._text")
	}
	return p.TitleTextField(p.Control)
}
func (p LinkDesktopHtmlContentRenderSteps) literalField() (legacy.Text, error) {
	if p.LiteralTextField == nil {
		return nil, linkDesktopHtmlContentPending("ldfld LiteralControl._text")
	}
	return p.LiteralTextField(p.Control)
}
func (p LinkDesktopHtmlContentRenderSteps) write(value legacy.Text) error {
	if p.WriteText == nil {
		return linkDesktopHtmlContentPending("TextWriter.Write(string)")
	}
	return p.WriteText(p.Writer, value)
}

// HtmlTitle.Text RVA983653/21 bytes: null alone selects Empty. A nonnull field
// is reread for return, so an empty or subsequently null value is not normalized.
func ReadLinkDesktopHtmlTitleText(p LinkDesktopHtmlContentRenderSteps) (legacy.Text, error) {
	value, err := p.titleField()
	if err != nil {
		return nil, err
	}
	if value == nil {
		return legacy.Text{}, nil
	}
	return p.titleField()
}

// LiteralControl.Text RVA907490/7 bytes reads the field once, with no fallback.
func ReadLinkDesktopLiteralControlText(p LinkDesktopHtmlContentRenderSteps) (legacy.Text, error) {
	return p.literalField()
}

// LiteralControl.Render RVA907525/13 bytes bypasses virtual get_Text.
func RenderLinkDesktopLiteralControl(p LinkDesktopHtmlContentRenderSteps) error {
	value, err := p.literalField()
	if err != nil {
		return err
	}
	return p.write(value)
}

// HtmlTitle.Render RVA983727/60 bytes writes the enum title tag before testing
// children/delegate. Only the no-children/no-delegate branch reads raw _text.
func RenderLinkDesktopHtmlTitle(p LinkDesktopHtmlContentRenderSteps) error {
	if p.BeginEnumTag == nil {
		return linkDesktopHtmlContentPending("HtmlTextWriter.RenderBeginTag(enum)")
	}
	if err := p.BeginEnumTag(p.Writer, 89); err != nil {
		return err
	}
	if p.HasControls == nil {
		return linkDesktopHtmlContentPending("virtual Control.HasControls")
	}
	children, err := p.HasControls(p.Control)
	if err != nil {
		return err
	}
	if !children {
		if p.HasRenderDelegate == nil {
			return linkDesktopHtmlContentPending("nonvirtual Control.HasRenderDelegate")
		}
		children, err = p.HasRenderDelegate(p.Control)
		if err != nil {
			return err
		}
	}
	if children {
		if p.RenderChildren == nil {
			return linkDesktopHtmlContentPending("virtual Control.RenderChildren")
		}
		if err := p.RenderChildren(p.Control, p.Writer); err != nil {
			return err
		}
	} else {
		value, err := p.titleField()
		if err != nil {
			return err
		}
		if value != nil {
			value, err = p.titleField()
			if err != nil {
				return err
			}
			if err := p.write(value); err != nil {
				return err
			}
		}
	}
	if p.EndTag == nil {
		return linkDesktopHtmlContentPending("HtmlTextWriter.RenderEndTag()")
	}
	return p.EndTag(p.Writer)
}

func (p LinkDesktopHtmlContentRenderSteps) controls() (any, error) {
	if p.Controls == nil {
		return nil, linkDesktopHtmlContentPending("virtual Control.get_Controls")
	}
	return p.Controls(p.Control)
}
func (p LinkDesktopHtmlContentRenderSteps) count() (int32, error) {
	controls, err := p.controls()
	if err != nil {
		return 0, err
	}
	if p.ControlCount == nil {
		return 0, linkDesktopHtmlContentPending("ControlCollection.get_Count")
	}
	return p.ControlCount(controls)
}
func (p LinkDesktopHtmlContentRenderSteps) itemZero() (any, error) {
	controls, err := p.controls()
	if err != nil {
		return nil, err
	}
	if p.ControlItem == nil {
		return nil, linkDesktopHtmlContentPending("ControlCollection.get_Item")
	}
	return p.ControlItem(controls, 0)
}

// HtmlContainerControl.InnerHtml RVA903772/147 bytes. Every count/item call
// rereads Controls. The data-bound isinst gate is NOT the object later cast.
func ReadLinkDesktopHtmlContainerInnerHtml(p LinkDesktopHtmlContentRenderSteps) (legacy.Text, error) {
	if p.IsLiteralContent == nil {
		return nil, linkDesktopHtmlContentPending("nonvirtual Control.IsLiteralContent")
	}
	literal, err := p.IsLiteralContent(p.Control)
	if err != nil {
		return nil, err
	}
	if literal {
		item, err := p.itemZero()
		if err != nil {
			return nil, err
		}
		if p.CastLiteralControl == nil {
			return nil, linkDesktopHtmlContentPending("castclass LiteralControl")
		}
		item, err = p.CastLiteralControl(item)
		if err != nil {
			return nil, err
		}
		if p.LiteralText == nil {
			return nil, linkDesktopHtmlContentPending("virtual LiteralControl.get_Text")
		}
		return p.LiteralText(item)
	}
	if p.HasControls == nil {
		return nil, linkDesktopHtmlContentPending("virtual Control.HasControls")
	}
	has, err := p.HasControls(p.Control)
	if err != nil {
		return nil, err
	}
	if has {
		count, err := p.count()
		if err != nil {
			return nil, err
		}
		if count == 1 {
			item, err := p.itemZero()
			if err != nil {
				return nil, err
			}
			if p.AsDataBoundLiteralControl == nil {
				return nil, linkDesktopHtmlContentPending("isinst DataBoundLiteralControl")
			}
			match, err := p.AsDataBoundLiteralControl(item)
			if err != nil {
				return nil, err
			}
			if match != nil {
				item, err = p.itemZero()
				if err != nil {
					return nil, err
				}
				if p.CastDataBoundLiteralControl == nil {
					return nil, linkDesktopHtmlContentPending("castclass DataBoundLiteralControl")
				}
				item, err = p.CastDataBoundLiteralControl(item)
				if err != nil {
					return nil, err
				}
				if p.DataBoundLiteralText == nil {
					return nil, linkDesktopHtmlContentPending("DataBoundLiteralControl.get_Text")
				}
				return p.DataBoundLiteralText(item)
			}
		}
	}
	count, err := p.count()
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return legacy.Text{}, nil
	}
	if p.NewObjectArray == nil {
		return nil, linkDesktopHtmlContentPending("newarr Object")
	}
	args, err := p.NewObjectArray(1)
	if err != nil {
		return nil, err
	}
	if p.ID == nil {
		return nil, linkDesktopHtmlContentPending("virtual Control.get_ID")
	}
	id, err := p.ID(p.Control)
	if err != nil {
		return nil, err
	}
	if p.SetObjectElement == nil {
		return nil, linkDesktopHtmlContentPending("stelem.ref")
	}
	if err := p.SetObjectElement(args, 0, id); err != nil {
		return nil, err
	}
	if p.ResourceString == nil {
		return nil, linkDesktopHtmlContentPending("SR.GetString(Inner_Content_not_literal)")
	}
	message, err := p.ResourceString(legacy.TextFromString("Inner_Content_not_literal"), args)
	if err != nil {
		return nil, err
	}
	if p.ThrowHttpException == nil {
		return nil, linkDesktopHtmlContentPending("new HttpException, throw")
	}
	if err := p.ThrowHttpException(message); err != nil {
		return nil, err
	}
	return nil, linkDesktopHtmlContentPending("HttpException adapter did not throw")
}

// InnerText RVA903978/12 bytes uses VIRTUAL InnerHtml, then the original decoder.
// Do not call the base getter directly or replace CLR2 HtmlDecode with Go HTML.
func ReadLinkDesktopHtmlContainerInnerText(p LinkDesktopHtmlContentRenderSteps) (legacy.Text, error) {
	if p.InnerHtml == nil {
		return nil, linkDesktopHtmlContentPending("virtual HtmlContainerControl.get_InnerHtml")
	}
	value, err := p.InnerHtml(p.Control)
	if err != nil {
		return nil, err
	}
	if p.HtmlDecode == nil {
		return nil, linkDesktopHtmlContentPending("HttpUtility.HtmlDecode(string)")
	}
	return p.HtmlDecode(value)
}

func LinkDesktopHtmlTitleRenderer(p LinkDesktopHtmlContentRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := p
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopHtmlTitle(steps)
	}
}
func LinkDesktopLiteralControlRenderer(p LinkDesktopHtmlContentRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := p
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopLiteralControl(steps)
	}
}
func LinkDesktopHtmlContainerInnerHtmlReader(p LinkDesktopHtmlContentRenderSteps) func(any) (legacy.Text, error) {
	return func(control any) (legacy.Text, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopHtmlContainerInnerHtml(steps)
	}
}

// Only bind the three virtual writer operations; all Control/cast/decoder/
// delegate callbacks and owners remain unchanged.
func LinkDesktopHtmlContentHtmlWriterSteps(p LinkDesktopHtmlContentRenderSteps) LinkDesktopHtmlContentRenderSteps {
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
	return p
}
