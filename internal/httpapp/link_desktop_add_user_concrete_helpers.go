package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

// IntPtr is a signed native 64-bit field in the original CLR2 x64 capture.
// This is a field model, not a synthetic native resource address or byte reader.
type linkDesktopAddUserSafeStringResource struct {
	Pointer int64
	Size    int32
}

// System.Web 060009E4 calls Object.ctor (the saved mscorlib body is just ret),
// then writes pointer and size. Neither pointer zero nor negative size is gated.
func newLinkDesktopAddUserSafeStringResource(pointer int64, size int32) *linkDesktopAddUserSafeStringResource {
	r := &linkDesktopAddUserSafeStringResource{}
	r.Pointer = pointer
	r.Size = size
	return r
}

type linkDesktopAddUserConcreteConstructorSteps struct {
	// Optional concrete slots; nil selects the separately captured exact bodies.
	FlagsItem  func(*linkDesktopControlState, uint32) (bool, error)
	FlagsClear func(*linkDesktopControlState, uint32) error
}

// get_Item 06005CBE tests ALL mask bits; a zero mask is therefore true.
func linkDesktopAddUserConcreteFlagsItem(control *linkDesktopControlState, mask uint32) (bool, error) {
	if control == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "SimpleBitVector32.get_Item receiver")
	}
	return control.Flags&mask == mask, nil
}

func linkDesktopAddUserConcreteFlagsClear(control *linkDesktopControlState, mask uint32) error {
	if control == nil {
		return linkDesktopStateFailure("NullReferenceException", "SimpleBitVector32.Clear receiver")
	}
	control.Flags &= ^mask
	return nil
}

// SimpleBitVector32.Set 06005CC0, from first absent-body capture A3A8FAD2.
func linkDesktopAddUserConcreteFlagsSet(control *linkDesktopControlState, mask uint32) error {
	if control == nil {
		return linkDesktopStateFailure("NullReferenceException", "SimpleBitVector32.Set receiver")
	}
	control.Flags |= mask
	return nil
}

func linkDesktopAddUserConcreteControl(p *linkDesktopAddUserOrderedProvider, r *linkDesktopControlRuntime) (*linkDesktopControlState, error) {
	if p == nil || p.Owner == nil || r == nil || r.Owner != p.Owner || r.Life == nil || r.Life.Loading == nil || r.Life.Loading.Node == nil || r.Life.Loading.Node.Control == nil || p.Owner.Nodes[r.Life.Loading] != r {
		return nil, linkDesktopStateObjectPending("concrete helper same Control constructor/runtime")
	}
	return r.Life.Loading.Node.Control, nil
}

// Install only the directly captured bodies. ToolbarList's reached ArrayList
// constructor, original resource allocation and virtual EnableViewState remain
// separate providers; this does not replace them with empty/default objects.
func bindLinkDesktopAddUserConcreteConstructorHelpers(p *linkDesktopAddUserOrderedProvider, steps linkDesktopAddUserConcreteConstructorSteps) error {
	if p == nil || p.Owner == nil || p.Steps.ObjectConstructor != nil || p.Steps.SetFlags != nil || p.Steps.PreventAutoID != nil || p.Steps.SetEnableViewStateBase != nil || p.Steps.HtmlGenericConstructor != nil || p.Steps.CastSafeStringResource != nil || p.Steps.StringResourcePointer != nil || p.Steps.ResourceSize != nil || p.Steps.MaxResourceOffset != nil {
		return linkDesktopStateObjectPending("concrete constructor helper slots already owned")
	}
	if steps.FlagsItem == nil {
		steps.FlagsItem = linkDesktopAddUserConcreteFlagsItem
	}
	if steps.FlagsClear == nil {
		steps.FlagsClear = linkDesktopAddUserConcreteFlagsClear
	}
	p.Steps.ObjectConstructor = func(object *linkDesktopAddUserOrderedObject) error {
		// System.Object.ctor 06000001 contains ret only: no finalizer suppression
		// or late field/default writes may be inserted here.
		if object == nil || p.Objects[object.Runtime] != object {
			return linkDesktopStateObjectPending("concrete Object constructor allocated receiver")
		}
		return nil
	}
	p.Steps.SetFlags = linkDesktopAddUserConcreteFlagsSet
	p.Steps.PreventAutoID = func(r *linkDesktopControlRuntime) error {
		control, err := linkDesktopAddUserConcreteControl(p, r)
		if err != nil {
			return err
		}
		if steps.FlagsItem == nil {
			return linkDesktopStateObjectPending("SimpleBitVector32.get_Item actual body")
		}
		naming, err := steps.FlagsItem(control, 128)
		if err != nil || naming {
			return err
		}
		return linkDesktopAddUserConcreteFlagsSet(control, 64)
	}
	p.Steps.SetEnableViewStateBase = func(r *linkDesktopControlRuntime, enabled bool) error {
		control, err := linkDesktopAddUserConcreteControl(p, r)
		if err != nil {
			return err
		}
		if !enabled {
			return linkDesktopAddUserConcreteFlagsSet(control, 4)
		}
		if steps.FlagsClear == nil {
			return linkDesktopStateObjectPending("SimpleBitVector32.Clear actual body")
		}
		return steps.FlagsClear(control, 4)
	}
	p.Steps.HtmlGenericConstructor = func(actual *linkDesktopAddUserOrderedProvider, object *linkDesktopAddUserOrderedObject, text legacy.Text) error {
		if actual != p || object == nil || object.Kind != linkDesktopAddUserOrderedHtmlHead || p.Objects[object.Runtime] != object {
			return linkDesktopStateObjectPending("actual HtmlGenericControl constructor receiver")
		}
		// 060036E0 calls the PARAMETERLESS HtmlContainerControl constructor,
		// whose saved chain uses span, then normalizes and overwrites _tagName.
		if err := p.htmlControlConstructor(object, legacy.TextFromString("span")); err != nil {
			return err
		}
		if text == nil {
			text = legacy.Text{}
		}
		object.TagName = slices.Clone(text)
		return nil
	}
	p.Steps.CastSafeStringResource = func(value any) (any, error) {
		if linkDesktopControlStateNull(value) {
			return nil, nil
		}
		resource, ok := value.(*linkDesktopAddUserSafeStringResource)
		if !ok {
			return nil, linkDesktopStateFailure("InvalidCastException", "SafeStringResource castclass")
		}
		return resource, nil
	}
	p.Steps.StringResourcePointer = func(value any) (any, error) {
		if linkDesktopControlStateNull(value) {
			return nil, linkDesktopStateFailure("NullReferenceException", "SafeStringResource.get_StringResourcePointer")
		}
		resource, ok := value.(*linkDesktopAddUserSafeStringResource)
		if !ok {
			return nil, linkDesktopStateObjectPending("actual SafeStringResource pointer receiver")
		}
		return resource.Pointer, nil
	}
	p.Steps.ResourceSize = func(value any) (int32, error) {
		if linkDesktopControlStateNull(value) {
			return 0, linkDesktopStateFailure("NullReferenceException", "SafeStringResource.get_ResourceSize")
		}
		resource, ok := value.(*linkDesktopAddUserSafeStringResource)
		if !ok {
			return 0, linkDesktopStateObjectPending("actual SafeStringResource size receiver")
		}
		return resource.Size, nil
	}
	p.Steps.MaxResourceOffset = func(page *linkDesktopControlRuntime) (int32, error) {
		if page == nil {
			return 0, linkDesktopStateFailure("NullReferenceException", "TemplateControl.get_MaxResourceOffset")
		}
		if _, err := linkDesktopAddUserConcreteControl(p, page); err != nil {
			return 0, err
		}
		fields := p.Templates[page]
		if fields == nil {
			return 0, linkDesktopStateObjectPending("original Page constructor TemplateControl fields")
		}
		return fields.MaxResourceOffset, nil
	}
	return nil
}

// The same exact Control base body backs the virtual setter only AFTER a
// concrete original-type selector has proved that no override is applicable.
func linkDesktopAddUserConcreteEnableViewState(p *linkDesktopAddUserOrderedProvider, r *linkDesktopControlRuntime, enabled bool) error {
	if p == nil || p.Steps.SetEnableViewStateBase == nil {
		return linkDesktopStateObjectPending("actual Control.set_EnableViewState base body")
	}
	return p.Steps.SetEnableViewStateBase(r, enabled)
}
