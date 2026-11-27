package httpapp

// The captured3097 source is provisional until independent saved-source
// qualification closes. Native binding/casts and the uncaptured Info ctor stay
// explicit providers; this host does not manufacture an automatic callback.
type linkDesktopAddUserAutoFromMethodSteps struct {
	TypeFromHandle     func(typeToken uint32) (any, error)
	CreateDelegate     func(delegateType any, receiver *linkDesktopControlRuntime, name any, ignoreCase, throwOnBindFailure bool) (any, error)
	CastClass          func(typeToken uint32, value any) (any, error)
	DelegateMethod     func(delegate any) (any, error)
	NewEventMethodInfo func(method any, argless bool) (any, error)
	DictionarySetItem  func(dictionary, name, info any) error
}

type linkDesktopAddUserAutoFromMethodHost struct {
	Fields *linkDesktopAddUserSharedFieldHost
	Steps  linkDesktopAddUserAutoFromMethodSteps
}

const (
	linkDesktopAddUserAutoEventHandlerType uint32 = 0x01000067
	linkDesktopAddUserAutoVoidMethodType   uint32 = 0x02000753
)

// This method value binds directly to AutoDiscovery.Steps.FromMethod. Nonnull
// receivers must be the registered canonical Control. A synthetic nil this is
// still passed to CreateDelegate after Type.GetTypeFromHandle, not preempted by
// a fabricated receiver-null check absent from the nonvirtual original body.
func (h *linkDesktopAddUserAutoFromMethodHost) getDelegateInformationFromMethod(r *linkDesktopControlRuntime, name, dictionary any) (bool, error) {
	if h == nil || h.Fields == nil || h.Fields.Provider == nil || h.Fields.Provider.Owner == nil || h.Fields.Controls == nil {
		return false, linkDesktopStateObjectPending("automatic per-method canonical Control field host")
	}
	if r != nil {
		if _, err := h.Fields.control(r); err != nil {
			return false, err
		}
	}
	for _, candidate := range [...]struct {
		token   uint32
		argless bool
	}{
		{linkDesktopAddUserAutoEventHandlerType, false},
		{linkDesktopAddUserAutoVoidMethodType, true},
	} {
		if h.Steps.TypeFromHandle == nil {
			return false, linkDesktopStateObjectPending("actual automatic delegate ldtoken/GetTypeFromHandle0A00014F provider")
		}
		delegateType, err := h.Steps.TypeFromHandle(candidate.token)
		if err != nil {
			return false, err
		}
		if h.Steps.CreateDelegate == nil {
			return false, linkDesktopStateObjectPending("actual automatic Delegate.CreateDelegate0A000858 provider")
		}
		delegate, err := h.Steps.CreateDelegate(delegateType, r, name, true, false)
		if err != nil {
			return false, err
		}
		if h.Steps.CastClass == nil {
			return false, linkDesktopStateObjectPending("actual automatic delegate castclass provider")
		}
		delegate, err = h.Steps.CastClass(candidate.token, delegate)
		if err != nil {
			return false, err
		}
		if linkDesktopControlStateNull(delegate) {
			continue
		}
		// Original ldarg.2/ldarg.1 precede get_Method and newobj. Do not reload a
		// static dictionary or check this retained dictionary until callvirt.
		table, key := dictionary, name
		if h.Steps.DelegateMethod == nil {
			return false, linkDesktopStateObjectPending("actual automatic Delegate.get_Method0A000174 provider")
		}
		method, err := h.Steps.DelegateMethod(delegate)
		if err != nil {
			return false, err
		}
		if h.Steps.NewEventMethodInfo == nil {
			return false, linkDesktopStateObjectPending("actual automatic EventMethodInfo.ctor060030B2 provider")
		}
		info, err := h.Steps.NewEventMethodInfo(method, candidate.argless)
		if err != nil {
			return false, err
		}
		if linkDesktopControlStateNull(table) {
			return false, linkDesktopStateFailure("NullReferenceException", "automatic IDictionary.set_Item callvirt")
		}
		if h.Steps.DictionarySetItem == nil {
			return false, linkDesktopStateObjectPending("actual automatic IDictionary.set_Item0A00002C provider")
		}
		if err := h.Steps.DictionarySetItem(table, key, info); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}
