package render

type LinkDesktopWebControlAttributePresenceReadonlySteps struct {
	Control             any
	AttributeCollection func(control any) (any, error)
	AttributeState      func(control any) (any, error)
	AttributeCount      func(collection any) (int32, error)
	StateCount          func(state any) (int32, error)
}

func linkDesktopWebControlAttributePresencePending(stage string) error {
	return linkDesktopWebControlPending("attribute presence " + stage)
}

func (p LinkDesktopWebControlAttributePresenceReadonlySteps) collection() (any, error) {
	if p.AttributeCollection == nil {
		return nil, linkDesktopWebControlAttributePresencePending("ldfld attrColl")
	}
	return p.AttributeCollection(p.Control)
}

func (p LinkDesktopWebControlAttributePresenceReadonlySteps) state() (any, error) {
	if p.AttributeState == nil {
		return nil, linkDesktopWebControlAttributePresencePending("ldfld attrState")
	}
	return p.AttributeState(p.Control)
}

// Original RVA994977/49 bytes: attrColl.Count>0 OR attrState.Count>0.
// Each non-null gate is followed by a fresh field read before its Count call.
func ReadLinkDesktopWebControlHasAttributes(p LinkDesktopWebControlAttributePresenceReadonlySteps) (bool, error) {
	collection, err := p.collection()
	if err != nil {
		return false, err
	}
	if collection != nil {
		collection, err = p.collection()
		if err != nil {
			return false, err
		}
		if p.AttributeCount == nil {
			return false, linkDesktopWebControlAttributePresencePending("AttributeCollection.get_Count")
		}
		count, err := p.AttributeCount(collection)
		if err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	state, err := p.state()
	if err != nil {
		return false, err
	}
	if state == nil {
		return false, nil
	}
	state, err = p.state()
	if err != nil {
		return false, err
	}
	if p.StateCount == nil {
		return false, linkDesktopWebControlAttributePresencePending("StateBag.get_Count")
	}
	count, err := p.StateCount(state)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// The base renderer's raw attrState-null gate is not the HasAttributes getter.
func ReadLinkDesktopWebControlHasAttributeState(p LinkDesktopWebControlAttributePresenceReadonlySteps) (bool, error) {
	state, err := p.state()
	if err != nil {
		return false, err
	}
	return state != nil, nil
}

func LinkDesktopWebControlAttributePresenceBooleanReader(raw LinkDesktopWebControlAttributePresenceReadonlySteps, fallback func(any, string) (bool, error)) func(any, string) (bool, error) {
	return func(control any, property string) (bool, error) {
		if property == "HasAttributes" {
			steps := raw
			steps.Control = control
			return ReadLinkDesktopWebControlHasAttributes(steps)
		}
		if fallback != nil {
			return fallback(control, property)
		}
		return false, linkDesktopWebControlAttributePresencePending("unresolved get_" + property)
	}
}

func LinkDesktopWebControlAttributePresenceRenderSteps(p LinkDesktopWebControlRenderSteps, raw LinkDesktopWebControlAttributePresenceReadonlySteps) LinkDesktopWebControlRenderSteps {
	p.Boolean = LinkDesktopWebControlAttributePresenceBooleanReader(raw, p.Boolean)
	p.HasAttributeState = func(control any) (bool, error) {
		steps := raw
		steps.Control = control
		return ReadLinkDesktopWebControlHasAttributeState(steps)
	}
	return p
}

func LinkDesktopTextBoxAttributePresenceRenderSteps(p LinkDesktopStandardTextBoxRenderSteps, raw LinkDesktopWebControlAttributePresenceReadonlySteps) LinkDesktopStandardTextBoxRenderSteps {
	p.Boolean = LinkDesktopWebControlAttributePresenceBooleanReader(raw, p.Boolean)
	return p
}

func LinkDesktopButtonAttributePresenceRenderSteps(p LinkDesktopStandardButtonRenderSteps, raw LinkDesktopWebControlAttributePresenceReadonlySteps) LinkDesktopStandardButtonRenderSteps {
	p.Boolean = LinkDesktopWebControlAttributePresenceBooleanReader(raw, p.Boolean)
	return p
}
