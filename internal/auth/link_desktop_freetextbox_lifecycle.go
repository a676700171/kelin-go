package auth

import "kelin-go/internal/legacy"

type LinkDesktopFreeTextBoxFormSteps struct {
	Parent func(control any) (any, error)
	// isinst HtmlForm includes subclasses and is false for CLR null.
	IsHtmlForm   func(control any) (bool, error)
	ClientID     func(control any) (legacy.Text, error)
	ID           func(control any) (legacy.Text, error)
	ControlType  func(control any) (any, error)
	TypeToString func(any) (legacy.Text, error)
	StringFormat func(pattern, id, typeName legacy.Text) (legacy.Text, error)
	NewException func(legacy.Text) error
}

func LinkDesktopFreeTextBoxGetFormClientID(p LinkDesktopFreeTextBoxFormSteps, control any) (legacy.Text, error) {
	if p.Parent == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID Control.get_Parent")
	}
	parent, err := p.Parent(control)
	if err != nil {
		return nil, err
	}
	if p.IsHtmlForm == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID isinst HtmlForm")
	}
	form, err := p.IsHtmlForm(parent)
	if err != nil {
		return nil, err
	}
	clientID := func(target any) (legacy.Text, error) {
		if p.ClientID == nil {
			return nil, linkDesktopFreeTextBoxPending("GetFormClientID Control.get_ClientID")
		}
		return p.ClientID(target)
	}
	if form {
		parent, err := p.Parent(control)
		if err != nil {
			return nil, err
		}
		return clientID(parent)
	}
	current, err := p.Parent(control)
	if err != nil {
		return nil, err
	}
	for current != nil {
		current, err = p.Parent(current)
		if err != nil {
			return nil, err
		}
		form, err := p.IsHtmlForm(current)
		if err != nil {
			return nil, err
		}
		if form {
			// Original RVA30060 returns the discovered form's PARENT ClientID.
			// Do not repair the nested-form branch to use the form itself.
			parent, err := p.Parent(current)
			if err != nil {
				return nil, err
			}
			return clientID(parent)
		}
	}
	if p.ID == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID Control.get_ID")
	}
	id, err := p.ID(control)
	if err != nil {
		return nil, err
	}
	if p.ControlType == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID Object.GetType")
	}
	typeObject, err := p.ControlType(control)
	if err != nil {
		return nil, err
	}
	if p.TypeToString == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID Type.ToString")
	}
	typeName, err := p.TypeToString(typeObject)
	if err != nil {
		return nil, err
	}
	if p.StringFormat == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID String.Format")
	}
	message, err := p.StringFormat(legacy.TextFromString("\u7c7b\u578b\u201c{1}\u201d\u7684\u63a7\u4ef6\u201c{0}\u201d\u5fc5\u987b\u653e\u5728\u5177\u6709 runat=server \u7684\u7a97\u4f53\u6807\u8bb0\u5185\u3002"), id, typeName)
	if err != nil {
		return nil, err
	}
	if p.NewException == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID new System.Exception")
	}
	failure := p.NewException(message)
	if failure == nil {
		return nil, linkDesktopFreeTextBoxPending("GetFormClientID exception adapter returned nil")
	}
	return nil, failure
}

type LinkDesktopFreeTextBoxLifecycleSteps struct {
	Control          any
	Configuration    LinkDesktopFreeTextBoxConfigurationSteps
	Forms            LinkDesktopFreeTextBoxFormSteps
	ToolbarSetup     LinkDesktopFreeTextBoxToolbarSetupSteps
	ToolbarTraversal LinkDesktopFreeTextBoxToolbarProcessTraversal
	Theme            LinkDesktopFreeTextBoxThemeSteps
	Styles           LinkDesktopFreeTextBoxStylesSteps
	FormClientID     func() (legacy.Text, error)
	BaseOnInit       func(eventArgs any) error
	// OnLoad uses the original nonvirtual Control.get_ID call.
	ID                       func() (legacy.Text, error)
	DownlevelMode            func() (int32, error)
	SetDownlevelMode         func(int32) error
	IsBasicEditorCapable     func() (bool, error)
	IsMshtmlEditorCapable    func() (bool, error)
	InitializeToolbars       func() error
	SetUpToolbarItems        func() error
	SetButtonStyle           func() error
	NewException             func(legacy.Text) error
	Page                     func() (any, error)
	RegisterRequiresPostBack func(page, control any) error
	RegisterClientScript     func() error
	BaseOnPreRender          func(eventArgs any) error
	Controls                 func() (any, error)
	WriteMshtmlEditor        func() (legacy.Text, error)
	WriteBasicEditor         func() (legacy.Text, error)
	WriteDownlevelHtml       func() (legacy.Text, error)
	NewLiteralControl        func(legacy.Text) (any, error)
	AddControl               func(collection, child any) error
	BaseSaveViewState        func() (any, error)
	SaveStyleViewState       func(*LinkDesktopFreeTextBoxDerivedStyle) (any, error)
	NewObjectArray           func(length int32) (any, error)
	SetObjectArrayElement    func(array any, index int32, value any) error
	// Actual CLR castclass object[] includes compatible reference array
	// covariance. Array/bounds/framework failures are runtime adapters.
	CastObjectArray    func(saved any) (any, error)
	ObjectArrayElement func(array any, index int32) (any, error)
	BaseLoadViewState  func(saved any) error
	ButtonStyle        func() (*LinkDesktopFreeTextBoxDerivedStyle, error)
	ScrollbarStyle     func() (*LinkDesktopFreeTextBoxDerivedStyle, error)
	LoadStyleViewState func(style *LinkDesktopFreeTextBoxDerivedStyle, saved any) error
}

type LinkDesktopFreeTextBoxViewStateArray struct{ Values []any }

func LinkDesktopFreeTextBoxOnInit(p LinkDesktopFreeTextBoxLifecycleSteps, eventArgs any) error {
	var err error
	if p.FormClientID != nil {
		_, err = p.FormClientID()
	} else {
		_, err = LinkDesktopFreeTextBoxGetFormClientID(p.Forms, p.Control)
	}
	if err != nil {
		return err
	}
	if p.BaseOnInit == nil {
		return linkDesktopFreeTextBoxPending("base Control.OnInit")
	}
	return p.BaseOnInit(eventArgs)
}

func (p LinkDesktopFreeTextBoxLifecycleSteps) downlevelMode() (int32, error) {
	if p.DownlevelMode != nil {
		return p.DownlevelMode()
	}
	value, err := ReadLinkDesktopFreeTextBoxConfiguration(p.Configuration, "DownlevelMode")
	return value.Int32, err
}

// Original OnLoad omits base.OnLoad; theme setup is not performed here.
func LinkDesktopFreeTextBoxOnLoad(p LinkDesktopFreeTextBoxLifecycleSteps) error {
	if p.ID == nil {
		return linkDesktopFreeTextBoxPending("OnLoad nonvirtual Control.get_ID")
	}
	id, err := p.ID()
	if err != nil {
		return err
	}
	var joined legacy.Text
	if p.Configuration.StringConcat != nil {
		joined, err = p.Configuration.StringConcat(id, legacy.Text{})
	} else {
		joined = append(legacy.Text{}, id...)
	}
	if err != nil {
		return err
	}
	empty, err := p.Configuration.equal(joined, legacy.Text{})
	if err != nil {
		return err
	}
	if empty {
		if p.NewException == nil {
			return linkDesktopFreeTextBoxPending("OnLoad new System.Exception")
		}
		failure := p.NewException(legacy.TextFromString("FreeTextBox \u63a7\u4ef6\u5fc5\u987b\u6307\u5b9a ID \u5c5e\u6027\u3002"))
		if failure == nil {
			return linkDesktopFreeTextBoxPending("OnLoad exception adapter returned nil")
		}
		return failure
	}
	mode, err := p.downlevelMode()
	if err != nil {
		return err
	}
	if mode == 0 {
		if p.IsBasicEditorCapable == nil {
			return linkDesktopFreeTextBoxPending("OnLoad get_IsBasicEditorCapable")
		}
		basic, err := p.IsBasicEditorCapable()
		if err != nil {
			return err
		}
		if !basic {
			if p.SetDownlevelMode != nil {
				err = p.SetDownlevelMode(3)
			} else {
				err = SetLinkDesktopFreeTextBoxConfiguration(p.Configuration, "DownlevelMode", LinkDesktopFreeTextBoxConfigurationValue{Int32: 3})
			}
			if err != nil {
				return err
			}
		}
	}
	if p.InitializeToolbars != nil {
		err = p.InitializeToolbars()
	} else {
		err = InitializeLinkDesktopFreeTextBoxToolbars(p.ToolbarSetup)
	}
	if err != nil {
		return err
	}
	if p.SetUpToolbarItems != nil {
		return p.SetUpToolbarItems()
	}
	return SetUpLinkDesktopFreeTextBoxToolbarItems(p.ToolbarTraversal)
}

func LinkDesktopFreeTextBoxOnPreRender(p LinkDesktopFreeTextBoxLifecycleSteps, eventArgs any) error {
	if p.Page == nil {
		return linkDesktopFreeTextBoxPending("OnPreRender Control.get_Page")
	}
	page, err := p.Page()
	if err != nil {
		return err
	}
	if p.RegisterRequiresPostBack == nil {
		return linkDesktopFreeTextBoxPending("Page.RegisterRequiresPostBack")
	}
	if err := p.RegisterRequiresPostBack(page, p.Control); err != nil {
		return err
	}
	if p.RegisterClientScript == nil {
		return linkDesktopFreeTextBoxPending("FreeTextBox.RegisterClientScript")
	}
	if err := p.RegisterClientScript(); err != nil {
		return err
	}
	if p.BaseOnPreRender == nil {
		return linkDesktopFreeTextBoxPending("base Control.OnPreRender")
	}
	return p.BaseOnPreRender(eventArgs)
}

func LinkDesktopFreeTextBoxCreateChildControls(p LinkDesktopFreeTextBoxLifecycleSteps, owner *LinkDesktopFreeTextBoxStyleOwner) error {
	if p.IsMshtmlEditorCapable == nil {
		return linkDesktopFreeTextBoxPending("CreateChildControls get_IsMshtmlEditorCapable")
	}
	mshtml, err := p.IsMshtmlEditorCapable()
	if err != nil {
		return err
	}
	var writer func() (legacy.Text, error)
	if mshtml {
		if p.SetButtonStyle != nil {
			err = p.SetButtonStyle()
		} else {
			err = SetLinkDesktopFreeTextBoxButtonTheme(p.Theme, owner)
		}
		if err != nil {
			return err
		}
		writer = p.WriteMshtmlEditor
	} else {
		if p.IsBasicEditorCapable == nil {
			return linkDesktopFreeTextBoxPending("CreateChildControls get_IsBasicEditorCapable")
		}
		basic, err := p.IsBasicEditorCapable()
		if err != nil {
			return err
		}
		writer = p.WriteDownlevelHtml
		if basic {
			mode, err := p.downlevelMode()
			if err != nil {
				return err
			}
			if mode == 0 {
				writer = p.WriteBasicEditor
			}
		}
	}
	if p.Controls == nil {
		return linkDesktopFreeTextBoxPending("Control.get_Controls")
	}
	collection, err := p.Controls()
	if err != nil {
		return err
	}
	if writer == nil {
		return linkDesktopFreeTextBoxPending("CreateChildControls original editor writer")
	}
	text, err := writer()
	if err != nil {
		return err
	}
	if p.NewLiteralControl == nil {
		return linkDesktopFreeTextBoxPending("LiteralControl..ctor")
	}
	child, err := p.NewLiteralControl(text)
	if err != nil {
		return err
	}
	if p.AddControl == nil {
		return linkDesktopFreeTextBoxPending("ControlCollection.Add")
	}
	return p.AddControl(collection, child)
}

// Save always allocates object[3], including when every member is null.
// It examines fields, never forces either style getter to instantiate a cache.
func LinkDesktopFreeTextBoxSaveViewState(p LinkDesktopFreeTextBoxLifecycleSteps, owner *LinkDesktopFreeTextBoxStyleOwner) (any, error) {
	if p.BaseSaveViewState == nil {
		return nil, linkDesktopFreeTextBoxPending("base Control.SaveViewState")
	}
	base, err := p.BaseSaveViewState()
	if err != nil {
		return nil, err
	}
	if owner == nil {
		return nil, linkDesktopFreeTextBoxPending("same FreeTextBox StyleOwner for SaveViewState")
	}
	var button, scrollbar any
	if owner.Button != nil {
		if p.SaveStyleViewState == nil {
			return nil, linkDesktopFreeTextBoxPending("button IStateManager.SaveViewState")
		}
		button, err = p.SaveStyleViewState(owner.Button)
		if err != nil {
			return nil, err
		}
	}
	if owner.Scrollbar != nil {
		if p.SaveStyleViewState == nil {
			return nil, linkDesktopFreeTextBoxPending("scrollbar IStateManager.SaveViewState")
		}
		scrollbar, err = p.SaveStyleViewState(owner.Scrollbar)
		if err != nil {
			return nil, err
		}
	}
	var array any
	if p.NewObjectArray != nil {
		array, err = p.NewObjectArray(3)
		if err != nil {
			return nil, err
		}
	} else {
		array = &LinkDesktopFreeTextBoxViewStateArray{Values: make([]any, 3)}
	}
	if array == nil {
		return nil, linkDesktopFreeTextBoxPending("SaveViewState newarr adapter returned null")
	}
	for index, value := range [3]any{base, button, scrollbar} {
		if p.SetObjectArrayElement != nil {
			err = p.SetObjectArrayElement(array, int32(index), value)
		} else if target, ok := array.(*LinkDesktopFreeTextBoxViewStateArray); ok && target != nil && index < len(target.Values) {
			target.Values[index] = value
		} else {
			err = linkDesktopFreeTextBoxPending("SaveViewState CLR stelem.ref adapter")
		}
		if err != nil {
			return nil, err
		}
	}
	return array, nil
}

// A nonnull saved object must undergo actual object[] cast and bounds semantics;
// there is no length preflight, null-slot collapse, or opacity bypass.
func LinkDesktopFreeTextBoxLoadViewState(p LinkDesktopFreeTextBoxLifecycleSteps, owner *LinkDesktopFreeTextBoxStyleOwner, saved any) error {
	if saved == nil {
		return nil
	}
	if p.CastObjectArray == nil {
		return linkDesktopFreeTextBoxPending("LoadViewState castclass System.Object[]")
	}
	array, err := p.CastObjectArray(saved)
	if err != nil {
		return err
	}
	read := func(index int32) (any, error) {
		if p.ObjectArrayElement == nil {
			return nil, linkDesktopFreeTextBoxPending("LoadViewState CLR ldelem.ref")
		}
		return p.ObjectArrayElement(array, index)
	}
	for index := int32(0); index < 3; index++ {
		value, err := read(index)
		if err != nil {
			return err
		}
		if value == nil {
			continue
		}
		var style *LinkDesktopFreeTextBoxDerivedStyle
		if index == 1 {
			if p.ButtonStyle != nil {
				style, err = p.ButtonStyle()
			} else {
				style, err = ReadLinkDesktopFreeTextBoxButtonStyle(p.Styles, owner)
			}
		} else if index == 2 {
			if p.ScrollbarStyle != nil {
				style, err = p.ScrollbarStyle()
			} else {
				style, err = ReadLinkDesktopFreeTextBoxScrollbarStyle(p.Styles, owner)
			}
		}
		if err != nil {
			return err
		}
		// Second ldelem occurs after style construction; keep any mutation to
		// the slot made by base LoadViewState or a style getter.
		value, err = read(index)
		if err != nil {
			return err
		}
		if index == 0 {
			if p.BaseLoadViewState == nil {
				return linkDesktopFreeTextBoxPending("base Control.LoadViewState")
			}
			err = p.BaseLoadViewState(value)
		} else {
			if p.LoadStyleViewState == nil {
				return linkDesktopFreeTextBoxPending("IStateManager.LoadViewState")
			}
			err = p.LoadStyleViewState(style, value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
