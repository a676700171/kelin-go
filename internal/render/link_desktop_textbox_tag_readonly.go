package render

// Recovered RVA1313959/15 bytes: one virtual TextMode read, exact comparison
// with MultiLine=1, then textarea=85 or input=47. Unknown modes are not clamped.
func ReadLinkDesktopTextBoxTagKey(p LinkDesktopStandardTextBoxRenderSteps) (int32, error) {
	mode, err := p.int32("TextMode")
	if err != nil {
		return 0, err
	}
	if mode == 1 {
		return 85, nil
	}
	return 47, nil
}

// Bind only an absent TagKey slot; preserve an explicitly resolved derived
// override. The getter uses each call's owner and never caches TextMode.
func LinkDesktopTextBoxReadonlyTagRenderSteps(p LinkDesktopWebControlRenderSteps, textbox LinkDesktopStandardTextBoxRenderSteps) LinkDesktopWebControlRenderSteps {
	if p.TagKey == nil {
		p.TagKey = func(control any) (int32, error) {
			steps := textbox
			steps.Control = control
			return ReadLinkDesktopTextBoxTagKey(steps)
		}
	}
	return p
}

// Explicitly select the original TextBox base TagKey and Render bodies. The
// existing factory still preserves actual derived property/begin/end slots.
func LinkDesktopTextBoxReadonlyTagRenderer(textbox LinkDesktopStandardTextBoxRenderSteps, web LinkDesktopWebControlRenderSteps) func(any, any) error {
	return LinkDesktopStandardTextBoxRenderer(textbox, LinkDesktopTextBoxReadonlyTagRenderSteps(web, textbox))
}
