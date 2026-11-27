package httpapp

import (
	"math"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Direct writes use the saved constructor bodies, whose extraction
// batch has an acknowledged one-body overlap. This is not a NEW-only receipt,
// a native-constructor certificate, or a completed Page/provider implementation.
type linkDesktopAddUserOrderedObjectKind uint8

const (
	linkDesktopAddUserOrderedTextBox linkDesktopAddUserOrderedObjectKind = iota + 1
	linkDesktopAddUserOrderedButton
	linkDesktopAddUserOrderedDropdown
	linkDesktopAddUserOrderedHtmlHead
	linkDesktopAddUserOrderedHtmlTitle
	linkDesktopAddUserOrderedHtmlLink
	linkDesktopAddUserOrderedHtmlForm
	linkDesktopAddUserOrderedLiteral
	linkDesktopAddUserOrderedResourceLiteral
	linkDesktopAddUserOrderedEditor
)

func (k linkDesktopAddUserOrderedObjectKind) class() string {
	switch k {
	case linkDesktopAddUserOrderedTextBox:
		return "System.Web.UI.WebControls.TextBox"
	case linkDesktopAddUserOrderedButton:
		return "System.Web.UI.WebControls.Button"
	case linkDesktopAddUserOrderedDropdown:
		return "System.Web.UI.WebControls.DropDownList"
	case linkDesktopAddUserOrderedHtmlHead:
		return "System.Web.UI.HtmlControls.HtmlHead"
	case linkDesktopAddUserOrderedHtmlTitle:
		return "System.Web.UI.HtmlControls.HtmlTitle"
	case linkDesktopAddUserOrderedHtmlLink:
		return "System.Web.UI.HtmlControls.HtmlLink"
	case linkDesktopAddUserOrderedHtmlForm:
		return "System.Web.UI.HtmlControls.HtmlForm"
	case linkDesktopAddUserOrderedLiteral:
		return "System.Web.UI.LiteralControl"
	case linkDesktopAddUserOrderedResourceLiteral:
		return "System.Web.UI.ResourceBasedLiteralControl"
	case linkDesktopAddUserOrderedEditor:
		return "FreeTextBoxControls.FreeTextBox"
	default:
		return ""
	}
}

// These are allocated-object fields, not lazy getter or rendering defaults.
// Control/Style state stays in the SAME existing runtime/Web objects. Fields not
// represented by the existing adapters live here until their real binding exists.
type linkDesktopAddUserOrderedObject struct {
	Kind             linkDesktopAddUserOrderedObjectKind
	Runtime          *linkDesktopControlRuntime
	Web              *linkDesktopWebControlStateBinding
	TagKey           int32
	TagName          legacy.Text
	Attributes       any
	AttributeColl    any
	CachedIndex      int32
	Items            any
	CachedValue      legacy.Text
	CachedIndices    any
	StateLoaded      bool
	LiteralText      legacy.Text
	TitleText        legacy.Text
	HeadTitle        any
	CachedTitleText  legacy.Text
	StyleSheet       any
	DefaultFocus     legacy.Text
	DefaultButton    legacy.Text
	SubmitDisabled   bool
	Toolbars         *auth.LinkDesktopFreeTextBoxToolbarList
	ScrollbarStyle   any
	ButtonStyle      any
	ResourceManager  any
	SaveClick        any
	Template         *linkDesktopControlRuntime
	Offset           int32
	Size             int32
	ASCIIOnly        bool
	ConstructorDone  bool
	AdapterInstalled bool
}

type linkDesktopAddUserOrderedTemplateFields struct {
	StringResourcePointer any
	MaxResourceOffset     int32
	PageIntrinsics        *linkDesktopAddUserPageIntrinsicsFields
}

type linkDesktopAddUserOrderedProviderSteps struct {
	ObjectConstructor      func(*linkDesktopAddUserOrderedObject) error
	SetFlags               func(*linkDesktopControlState, uint32) error
	PreventAutoID          func(*linkDesktopControlRuntime) error
	SetEnableViewStateBase func(*linkDesktopControlRuntime, bool) error
	SetEnableViewState     func(*linkDesktopControlRuntime, bool) error
	// The intermediary constructor is not in the saved map. Its real provider
	// must invoke the actual bases itself, rather than a guessed no-op chain.
	HtmlGenericConstructor func(*linkDesktopAddUserOrderedProvider, *linkDesktopAddUserOrderedObject, legacy.Text) error
	NewToolbarList         func() (*auth.LinkDesktopFreeTextBoxToolbarList, error)
	MaxResourceOffset      func(*linkDesktopControlRuntime) (int32, error)
	// Install real typed/dispatch bindings against this completed object. The
	// dropdown adapter must retain this object's Web and cachedIndex=-1, not
	// allocate a second Web or substitute constructor values after markup.
	InstallCompleted       func(*linkDesktopAddUserOrderedObject) error
	CastSafeStringResource func(any) (any, error)
	StringResourcePointer  func(any) (any, error)
	ResourceSize           func(any) (int32, error)
	UnitConvertI4          func(float64) (int32, error)
	UnitRangeFailure       func(legacy.Text) error
}

type linkDesktopAddUserOrderedProvider struct {
	Owner   *linkDesktopControlRuntimeOwner
	Steps   linkDesktopAddUserOrderedProviderSteps
	Objects map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedObject
	// Register the same resource backing fields created by the original core
	// Page constructor; no lazy fixture fields are allocated by this provider.
	Templates map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedTemplateFields
}

func newLinkDesktopAddUserOrderedProvider(owner *linkDesktopControlRuntimeOwner, steps linkDesktopAddUserOrderedProviderSteps) (*linkDesktopAddUserOrderedProvider, error) {
	if owner == nil || owner.Lifecycle == nil || owner.Lifecycle.TreeOwner == nil {
		return nil, linkDesktopStateObjectPending("ordered constructor actual runtime/lifecycle/tree owner")
	}
	return &linkDesktopAddUserOrderedProvider{Owner: owner, Steps: steps,
		Objects:   make(map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedObject),
		Templates: make(map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedTemplateFields)}, nil
}

func (p *linkDesktopAddUserOrderedProvider) registerTemplateFields(page *linkDesktopControlRuntime, fields *linkDesktopAddUserOrderedTemplateFields) error {
	if p == nil || page == nil || page.Owner != p.Owner || page.Life == nil || page.Owner.Nodes[page.Life.Loading] != page || fields == nil || p.Templates[page] != nil {
		return linkDesktopStateObjectPending("ordered actual Page constructor resource field registration")
	}
	p.Templates[page] = fields
	return nil
}

func (p *linkDesktopAddUserOrderedProvider) allocate(kind linkDesktopAddUserOrderedObjectKind) (*linkDesktopAddUserOrderedObject, error) {
	if p == nil || p.Owner == nil || p.Owner.Lifecycle == nil || p.Owner.Lifecycle.TreeOwner == nil || kind.class() == "" {
		return nil, linkDesktopStateObjectPending("ordered exact constructor allocation type/owner")
	}
	// Allocation zeroes backing fields. No StateBag, controls collection, raw
	// markup ID, PageField, lifecycle execution or styling is created here.
	control := &linkDesktopControlState{}
	node := &linkDesktopControlTree{Control: control}
	loading, err := p.Owner.Lifecycle.TreeOwner.bind(node, nil)
	if err != nil {
		return nil, err
	}
	life, err := p.Owner.Lifecycle.bind(loading)
	if err != nil {
		return nil, err
	}
	runtime, err := p.Owner.bind(life)
	if err != nil {
		return nil, err
	}
	object := &linkDesktopAddUserOrderedObject{Kind: kind, Runtime: runtime}
	if kind == linkDesktopAddUserOrderedTextBox || kind == linkDesktopAddUserOrderedButton || kind == linkDesktopAddUserOrderedDropdown {
		object.Web = &linkDesktopWebControlStateBinding{Runtime: runtime}
	}
	p.Objects[runtime] = object
	return object, nil
}

func (p *linkDesktopAddUserOrderedProvider) controlConstructor(o *linkDesktopAddUserOrderedObject) error {
	if p.Steps.ObjectConstructor == nil {
		return linkDesktopStateObjectPending("System.Object.ctor actual provider")
	}
	if err := p.Steps.ObjectConstructor(o); err != nil {
		return err
	}
	// Only FTB in this closed allocation set implements INamingContainer. The
	// externally constructed Page is not allocated or reconstructed by this API.
	if o.Kind == linkDesktopAddUserOrderedEditor {
		if p.Steps.SetFlags == nil {
			return linkDesktopStateObjectPending("SimpleBitVector32.Set namingContainer=128")
		}
		return p.Steps.SetFlags(o.Runtime.Life.Loading.Node.Control, 128)
	}
	return nil
}

func (p *linkDesktopAddUserOrderedProvider) htmlControlConstructor(o *linkDesktopAddUserOrderedObject, tag legacy.Text) error {
	if err := p.controlConstructor(o); err != nil {
		return err
	}
	o.TagName = slices.Clone(tag)
	return nil
}

func (p *linkDesktopAddUserOrderedProvider) literalConstructor(o *linkDesktopAddUserOrderedObject) error {
	if err := p.controlConstructor(o); err != nil {
		return err
	}
	if p.Steps.PreventAutoID == nil {
		return linkDesktopStateObjectPending("Control.PreventAutoID")
	}
	if err := p.Steps.PreventAutoID(o.Runtime); err != nil {
		return err
	}
	if p.Steps.SetEnableViewStateBase == nil {
		return linkDesktopStateObjectPending("Control.SetEnableViewStateInternal")
	}
	return p.Steps.SetEnableViewStateBase(o.Runtime, false)
}

func linkDesktopAddUserOrderedTextArgument(arguments []any) (legacy.Text, error) {
	if len(arguments) != 1 {
		return nil, linkDesktopStateObjectPending("ordered exact string constructor overload")
	}
	if linkDesktopControlStateNull(arguments[0]) {
		return nil, nil
	}
	text, ok := arguments[0].(legacy.Text)
	if !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "ordered constructor String argument")
	}
	return text, nil
}

func (p *linkDesktopAddUserOrderedProvider) complete(o *linkDesktopAddUserOrderedObject) (linkDesktopAddUserOrderedConstructed, error) {
	o.ConstructorDone = true
	value := linkDesktopAddUserOrderedConstructed{Class: o.Kind.class(), Runtime: o.Runtime}
	if p.Steps.InstallCompleted == nil {
		return value, linkDesktopStateObjectPending("ordered completed constructor actual typed/dispatch adapter")
	}
	if err := p.Steps.InstallCompleted(o); err != nil {
		return value, err
	}
	o.AdapterInstalled = true
	return value, nil
}

func (p *linkDesktopAddUserOrderedProvider) construct(class string, arguments []any) (linkDesktopAddUserOrderedConstructed, error) {
	var kind linkDesktopAddUserOrderedObjectKind
	for candidate := linkDesktopAddUserOrderedTextBox; candidate <= linkDesktopAddUserOrderedEditor; candidate++ {
		if candidate.class() == class && candidate != linkDesktopAddUserOrderedResourceLiteral {
			kind = candidate
			break
		}
	}
	if kind == 0 {
		return linkDesktopAddUserOrderedConstructed{}, linkDesktopStateObjectPending("ordered unmapped constructor " + class)
	}
	var text legacy.Text
	if kind == linkDesktopAddUserOrderedHtmlHead || kind == linkDesktopAddUserOrderedLiteral {
		var err error
		text, err = linkDesktopAddUserOrderedTextArgument(arguments)
		if err != nil {
			return linkDesktopAddUserOrderedConstructed{}, err
		}
	} else if len(arguments) != 0 {
		return linkDesktopAddUserOrderedConstructed{}, linkDesktopStateObjectPending("ordered parameterless constructor overload " + class)
	}
	o, err := p.allocate(kind)
	if err != nil {
		return linkDesktopAddUserOrderedConstructed{}, err
	}
	value := linkDesktopAddUserOrderedConstructed{Class: class, Runtime: o.Runtime}
	switch kind {
	case linkDesktopAddUserOrderedTextBox, linkDesktopAddUserOrderedButton, linkDesktopAddUserOrderedDropdown:
		err = p.controlConstructor(o)
		if err == nil {
			if kind == linkDesktopAddUserOrderedDropdown {
				o.TagKey = 76
				o.CachedIndex = -1
			} else {
				o.TagKey = 47
			}
		}
	case linkDesktopAddUserOrderedHtmlHead:
		if p.Steps.HtmlGenericConstructor == nil {
			err = linkDesktopStateObjectPending("HtmlGenericControl(String).ctor actual intermediary")
		} else {
			err = p.Steps.HtmlGenericConstructor(p, o, text)
			if err == nil {
				if text == nil {
					text = legacy.Text{}
				}
				o.TagName = slices.Clone(text)
			}
		}
	case linkDesktopAddUserOrderedHtmlTitle:
		err = p.htmlControlConstructor(o, legacy.TextFromString("title"))
	case linkDesktopAddUserOrderedHtmlLink:
		err = p.htmlControlConstructor(o, legacy.TextFromString("link"))
	case linkDesktopAddUserOrderedHtmlForm:
		err = p.htmlControlConstructor(o, legacy.TextFromString("form"))
	case linkDesktopAddUserOrderedLiteral:
		err = p.literalConstructor(o)
		if err == nil {
			if text == nil {
				text = legacy.Text{}
			}
			o.LiteralText = slices.Clone(text)
		}
	case linkDesktopAddUserOrderedEditor:
		if p.Steps.NewToolbarList == nil {
			err = linkDesktopStateObjectPending("ToolbarList.ctor actual provider")
		} else {
			var toolbars *auth.LinkDesktopFreeTextBoxToolbarList
			toolbars, err = p.Steps.NewToolbarList()
			if err == nil && toolbars == nil {
				err = linkDesktopStateObjectPending("ToolbarList constructor returned null")
			}
			if err == nil {
				o.Toolbars = toolbars
				err = p.controlConstructor(o)
			}
		}
	}
	if err != nil {
		// Preserve allocation and any preceding writes when a later call fails.
		return value, err
	}
	return p.complete(o)
}

func (p *linkDesktopAddUserOrderedProvider) resourceLiteral(page *linkDesktopControlRuntime, offset, size int32, asciiOnly bool) (linkDesktopAddUserOrderedConstructed, error) {
	o, err := p.allocate(linkDesktopAddUserOrderedResourceLiteral)
	if err != nil {
		return linkDesktopAddUserOrderedConstructed{}, err
	}
	value := linkDesktopAddUserOrderedConstructed{Class: o.Kind.class(), Runtime: o.Runtime}
	if err := p.literalConstructor(o); err != nil {
		return value, err
	}
	if offset < 0 {
		return value, linkDesktopStateFailure("ArgumentException", "ResourceBasedLiteralControl.ctor")
	}
	// IL add wraps Int32; there is deliberately no size<0 or overflow guard.
	end := int32(uint32(offset) + uint32(size))
	if p.Steps.MaxResourceOffset == nil {
		return value, linkDesktopStateObjectPending("TemplateControl.get_MaxResourceOffset")
	}
	maximum, err := p.Steps.MaxResourceOffset(page)
	if err != nil {
		return value, err
	}
	if end > maximum {
		return value, linkDesktopStateFailure("ArgumentException", "ResourceBasedLiteralControl.ctor")
	}
	o.Template = page
	o.Offset = offset
	o.Size = size
	o.ASCIIOnly = asciiOnly
	if err := p.Steps.PreventAutoID(o.Runtime); err != nil {
		return value, err
	}
	if p.Steps.SetEnableViewState == nil {
		return value, linkDesktopStateObjectPending("Control.set_EnableViewState virtual slot")
	}
	if err := p.Steps.SetEnableViewState(o.Runtime, false); err != nil {
		return value, err
	}
	return p.complete(o)
}

func (p *linkDesktopAddUserOrderedProvider) setStringResourcePointer(page *linkDesktopControlRuntime, resource any, _ int32) error {
	if p.Steps.CastSafeStringResource == nil {
		return linkDesktopStateObjectPending("SafeStringResource actual castclass")
	}
	cast, err := p.Steps.CastSafeStringResource(resource)
	if err != nil {
		return err
	}
	if p.Steps.StringResourcePointer == nil {
		return linkDesktopStateObjectPending("SafeStringResource.get_StringResourcePointer")
	}
	pointer, err := p.Steps.StringResourcePointer(cast)
	if err != nil {
		return err
	}
	fields := p.Templates[page]
	if fields == nil {
		return linkDesktopStateObjectPending("actual Page TemplateControl field receiver")
	}
	fields.StringResourcePointer = pointer
	if p.Steps.ResourceSize == nil {
		return linkDesktopStateObjectPending("SafeStringResource.get_ResourceSize")
	}
	size, err := p.Steps.ResourceSize(cast)
	if err != nil {
		return err
	}
	fields.MaxResourceOffset = size
	return nil
}

func (p *linkDesktopAddUserOrderedProvider) newUnitDouble(value float64, unitType int32) (auth.LinkDesktopFreeTextBoxToolbarUnit, error) {
	// blt/ble.un admits NaN; Pixel's implementation-specific conv.i4 stays an
	// explicit primitive. Ordinary in-range finite Pixel conversion truncates.
	if value < -32768 || value > 32767 {
		if p.Steps.UnitRangeFailure == nil {
			return auth.LinkDesktopFreeTextBoxToolbarUnit{}, linkDesktopStateObjectPending("ArgumentOutOfRangeException(value) actual constructor")
		}
		err := p.Steps.UnitRangeFailure(legacy.TextFromString("value"))
		if err == nil {
			err = linkDesktopStateObjectPending("Unit range exception provider returned no exception")
		}
		return auth.LinkDesktopFreeTextBoxToolbarUnit{}, err
	}
	if unitType == 1 {
		if math.IsNaN(value) {
			if p.Steps.UnitConvertI4 == nil {
				return auth.LinkDesktopFreeTextBoxToolbarUnit{}, linkDesktopStateObjectPending("CLR2 conv.i4 NaN primitive")
			}
			integer, err := p.Steps.UnitConvertI4(value)
			if err != nil {
				return auth.LinkDesktopFreeTextBoxToolbarUnit{}, err
			}
			value = float64(integer)
		} else {
			value = float64(int32(value))
		}
	}
	// The saved body contains no enum-range check for non-Pixel unit types.
	return auth.LinkDesktopFreeTextBoxToolbarUnit{Value: value, Type: unitType}, nil
}

func (p *linkDesktopAddUserOrderedProvider) requireOriginalConstructor(value linkDesktopAddUserOrderedConstructed, web *linkDesktopWebControlStateBinding) error {
	if p == nil || value.Runtime == nil || p.Objects[value.Runtime] == nil {
		return linkDesktopStateObjectPending("ordered constructor object registry")
	}
	o := p.Objects[value.Runtime]
	if !o.ConstructorDone || o.Runtime.Owner != p.Owner || o.Kind.class() != value.Class || o.Web == nil || o.Web != web || web.Runtime != o.Runtime {
		return linkDesktopStateObjectPending("ordered completed constructor same object/Web/type")
	}
	// Installation may call this while its typed/Style binding is being created;
	// AdapterInstalled becomes true only when InstallCompleted actually returns.
	return nil
}
