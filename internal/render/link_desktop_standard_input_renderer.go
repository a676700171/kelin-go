package render

// Button inherits WebControl.Render/Begin/End/TagKey. Its two overrides are
// attributes and the empty RenderContents, not the generic child renderer.
func LinkDesktopStandardButtonRenderer(button LinkDesktopStandardButtonRenderSteps, web LinkDesktopWebControlRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		b, w := button, web
		b.Control, b.Writer = control, writer
		w.Control, w.Writer = control, writer
		if b.BaseAddAttributesToRender == nil {
			b.BaseAddAttributesToRender = func(c, out any) error {
				steps := w
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopWebControlAttributes(steps)
			}
		}
		if b.GetPostBackOptions == nil {
			b.GetPostBackOptions = func() (any, error) {
				return GetLinkDesktopButtonPostBackOptions(b)
			}
		}
		if w.AddAttributesToRender == nil {
			w.AddAttributesToRender = func(c, out any) error {
				steps := b
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopButtonAttributes(steps)
			}
		}
		if w.RenderContents == nil {
			w.RenderContents = func(c, out any) error {
				steps := b
				steps.Control, steps.Writer = c, out
				return RenderLinkDesktopButtonContents(steps)
			}
		}
		w = LinkDesktopWebControlBaseRenderSteps(w)
		return RenderLinkDesktopWebControl(w)
	}
}

// TextBox overrides Render and TagKey, but inherits Begin/End. TagKey must be
// an actually resolved TextBox/derived provider; the base stored key is wrong.
func LinkDesktopStandardTextBoxRenderer(textbox LinkDesktopStandardTextBoxRenderSteps, web LinkDesktopWebControlRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		t, w := textbox, web
		t.Control, t.Writer = control, writer
		w.Control, w.Writer = control, writer
		if w.TagKey == nil {
			w.TagKey = func(any) (int32, error) {
				return 0, linkDesktopStandardControlPending("TextBox resolved virtual get_TagKey")
			}
		}
		if t.BaseAddAttributesToRender == nil {
			t.BaseAddAttributesToRender = func(c, out any) error {
				steps := w
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopWebControlAttributes(steps)
			}
		}
		if w.AddAttributesToRender == nil {
			w.AddAttributesToRender = func(c, out any) error {
				steps := t
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopTextBoxAttributes(steps)
			}
		}
		w = LinkDesktopWebControlBaseRenderSteps(w)
		if t.RenderBeginTag == nil {
			t.RenderBeginTag = w.RenderBeginTag
		}
		if t.RenderEndTag == nil {
			t.RenderEndTag = w.RenderEndTag
		}
		return RenderLinkDesktopTextBox(t)
	}
}
