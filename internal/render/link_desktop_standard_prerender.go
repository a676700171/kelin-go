package render

import "kelin-go/internal/legacy"

// Fields/type identity/events are runtime providers, not Go-type/name tests.
type LinkDesktopTextBoxSaveStateSteps struct {
	Control        any
	TextMode       func(control any) (int32, error)
	Events         func(control any) (any, error)
	EventTextKey   func() (any, error)
	EventItem      func(events, key any) (any, error)
	IsEnabled      func(control any) (bool, error)
	Visible        func(control any) (bool, error)
	ReadOnly       func(control any) (bool, error)
	RuntimeType    func(control any) (any, error)
	TextBoxType    func() (any, error)
	ReferenceEqual func(left, right any) (bool, error)
}

// BaseOnPreRender selects nonvirtual Control.OnPreRender for BOTH controls.
// TextBox caches Page; Button's distinct body reads it freshly at every site.
type LinkDesktopStandardPreRenderSteps struct {
	Control, Event         any
	BaseOnPreRender        func(control, event any) error
	Page                   func(control any) (any, error)
	IsEnabled              func(control any) (bool, error)
	SaveTextViewState      func(control any) (bool, error)
	AutoPostBack           func(control any) (bool, error)
	CausesValidation       func(control any) (bool, error)
	ValidationGroup        func(control any) (legacy.Text, error)
	GetValidators          func(page any, group legacy.Text) (any, error)
	ValidatorCount         func(validators any) (int32, error)
	PostBackURL            func(control any) (legacy.Text, error)
	StringIsNullOrEmpty    func(value legacy.Text) (bool, error)
	UseSubmitBehavior      func(control any) (bool, error)
	RegisterEnabledControl func(page, control any) error
	RegisterWebFormsScript func(page any) error
	RegisterPostBackScript func(page any) error
	RegisterFocusScript    func(page any) error
}

func linkDesktopStandardPreRenderPending(stage string) error {
	return linkDesktopStandardControlPending("TextBox/Button pre-render " + stage)
}

// Original private TextBox predicate RVA1313872/75. Password(2) returns false
// before Events. The final beq tests exact runtime/framework Type references.
func ReadLinkDesktopTextBoxSaveTextViewState(p LinkDesktopTextBoxSaveStateSteps) (bool, error) {
	if p.TextMode == nil {
		return false, linkDesktopStandardPreRenderPending("virtual TextBox.get_TextMode")
	}
	mode, err := p.TextMode(p.Control)
	if err != nil || mode == 2 {
		return false, err
	}
	if p.Events == nil {
		return false, linkDesktopStandardPreRenderPending("nonvirtual Control.get_Events")
	}
	events, err := p.Events(p.Control)
	if err != nil {
		return false, err
	}
	if p.EventTextKey == nil {
		return false, linkDesktopStandardPreRenderPending("static TextBox.EventTextChanged")
	}
	key, err := p.EventTextKey()
	if err != nil {
		return false, err
	}
	if p.EventItem == nil {
		return false, linkDesktopStandardPreRenderPending("callvirt EventHandlerList.get_Item")
	}
	value, err := p.EventItem(events, key)
	if err != nil || value != nil {
		return err == nil, err
	}
	if p.IsEnabled == nil {
		return false, linkDesktopStandardPreRenderPending("nonvirtual WebControl.get_IsEnabled")
	}
	enabled, err := p.IsEnabled(p.Control)
	if err != nil || !enabled {
		return err == nil, err
	}
	if p.Visible == nil {
		return false, linkDesktopStandardPreRenderPending("virtual Control.get_Visible")
	}
	visible, err := p.Visible(p.Control)
	if err != nil || !visible {
		return err == nil, err
	}
	if p.ReadOnly == nil {
		return false, linkDesktopStandardPreRenderPending("virtual TextBox.get_ReadOnly")
	}
	readOnly, err := p.ReadOnly(p.Control)
	if err != nil || readOnly {
		return err == nil, err
	}
	if p.RuntimeType == nil {
		return false, linkDesktopStandardPreRenderPending("nonvirtual Object.GetType")
	}
	kind, err := p.RuntimeType(p.Control)
	if err != nil {
		return false, err
	}
	if p.TextBoxType == nil {
		return false, linkDesktopStandardPreRenderPending("Type.GetTypeFromHandle TextBox")
	}
	textBox, err := p.TextBoxType()
	if err != nil {
		return false, err
	}
	if p.ReferenceEqual == nil {
		return false, linkDesktopStandardPreRenderPending("beq Type reference identity")
	}
	same, err := p.ReferenceEqual(kind, textBox)
	if err != nil {
		return false, err
	}
	return !same, nil
}

func (p LinkDesktopStandardPreRenderSteps) base() error {
	if p.BaseOnPreRender == nil {
		return linkDesktopStandardPreRenderPending("nonvirtual Control.OnPreRender")
	}
	return p.BaseOnPreRender(p.Control, p.Event)
}

func (p LinkDesktopStandardPreRenderSteps) page() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopStandardPreRenderPending("virtual Control.get_Page")
	}
	return p.Page(p.Control)
}

func (p LinkDesktopStandardPreRenderSteps) enabled() (bool, error) {
	if p.IsEnabled == nil {
		return false, linkDesktopStandardPreRenderPending("nonvirtual WebControl.get_IsEnabled")
	}
	return p.IsEnabled(p.Control)
}

func linkDesktopStandardPreRenderRegister(page any, host func(any) error, name string) error {
	if host == nil {
		return linkDesktopStandardPreRenderPending("callvirt Page." + name)
	}
	return host(page)
}

func (p LinkDesktopStandardPreRenderSteps) freshRegister(host func(any) error, name string) error {
	page, err := p.page()
	if err != nil {
		return err
	}
	return linkDesktopStandardPreRenderRegister(page, host, name)
}

// Original TextBox.OnPreRender RVA1315276/67 captures Page once in local0.
// Enabled-control registration precedes AutoPostBack and its THREE scripts.
func PreRenderLinkDesktopTextBox(p LinkDesktopStandardPreRenderSteps) error {
	if err := p.base(); err != nil {
		return err
	}
	page, err := p.page()
	if err != nil || page == nil {
		return err
	}
	enabled, err := p.enabled()
	if err != nil || !enabled {
		return err
	}
	if p.SaveTextViewState == nil {
		return linkDesktopStandardPreRenderPending("nonvirtual private TextBox.get_SaveTextViewState")
	}
	save, err := p.SaveTextViewState(p.Control)
	if err != nil {
		return err
	}
	if !save {
		if p.RegisterEnabledControl == nil {
			return linkDesktopStandardPreRenderPending("callvirt Page.RegisterEnabledControl")
		}
		if err := p.RegisterEnabledControl(page, p.Control); err != nil {
			return err
		}
	}
	if p.AutoPostBack == nil {
		return linkDesktopStandardPreRenderPending("virtual TextBox.get_AutoPostBack")
	}
	auto, err := p.AutoPostBack(p.Control)
	if err != nil || !auto {
		return err
	}
	if err := linkDesktopStandardPreRenderRegister(page, p.RegisterWebFormsScript, "RegisterWebFormsScript"); err != nil {
		return err
	}
	if err := linkDesktopStandardPreRenderRegister(page, p.RegisterPostBackScript, "RegisterPostBackScript"); err != nil {
		return err
	}
	return linkDesktopStandardPreRenderRegister(page, p.RegisterFocusScript, "RegisterFocusScript")
}

// Original Button.OnPreRender RVA1025664/101 has two exclusive registration
// tails. Validators>0 skips PostBackUrl/UseSubmitBehavior; WebForms returns.
func PreRenderLinkDesktopButton(p LinkDesktopStandardPreRenderSteps) error {
	if err := p.base(); err != nil {
		return err
	}
	page, err := p.page()
	if err != nil || page == nil {
		return err
	}
	enabled, err := p.enabled()
	if err != nil || !enabled {
		return err
	}
	if p.CausesValidation == nil {
		return linkDesktopStandardPreRenderPending("virtual Button.get_CausesValidation")
	}
	causes, err := p.CausesValidation(p.Control)
	if err != nil {
		return err
	}
	if causes {
		page, err := p.page()
		if err != nil {
			return err
		}
		if p.ValidationGroup == nil {
			return linkDesktopStandardPreRenderPending("virtual Button.get_ValidationGroup")
		}
		group, err := p.ValidationGroup(p.Control)
		if err != nil {
			return err
		}
		if p.GetValidators == nil {
			return linkDesktopStandardPreRenderPending("callvirt Page.GetValidators")
		}
		validators, err := p.GetValidators(page, group)
		if err != nil {
			return err
		}
		if p.ValidatorCount == nil {
			return linkDesktopStandardPreRenderPending("callvirt ValidatorCollection.get_Count")
		}
		count, err := p.ValidatorCount(validators)
		if err != nil {
			return err
		}
		if count > 0 {
			return p.freshRegister(p.RegisterWebFormsScript, "RegisterWebFormsScript")
		}
	}
	if p.PostBackURL == nil {
		return linkDesktopStandardPreRenderPending("virtual Button.get_PostBackUrl")
	}
	url, err := p.PostBackURL(p.Control)
	if err != nil {
		return err
	}
	if p.StringIsNullOrEmpty == nil {
		return linkDesktopStandardPreRenderPending("static String.IsNullOrEmpty")
	}
	empty, err := p.StringIsNullOrEmpty(url)
	if err != nil {
		return err
	}
	if !empty {
		return p.freshRegister(p.RegisterWebFormsScript, "RegisterWebFormsScript")
	}
	if p.UseSubmitBehavior == nil {
		return linkDesktopStandardPreRenderPending("virtual Button.get_UseSubmitBehavior")
	}
	submit, err := p.UseSubmitBehavior(p.Control)
	if err != nil || submit {
		return err
	}
	return p.freshRegister(p.RegisterPostBackScript, "RegisterPostBackScript")
}

func LinkDesktopTextBoxPreRenderSaveStateBinding(p LinkDesktopStandardPreRenderSteps, state LinkDesktopTextBoxSaveStateSteps) LinkDesktopStandardPreRenderSteps {
	if p.SaveTextViewState == nil {
		p.SaveTextViewState = func(control any) (bool, error) {
			steps := state
			steps.Control = control
			return ReadLinkDesktopTextBoxSaveTextViewState(steps)
		}
	}
	return p
}
