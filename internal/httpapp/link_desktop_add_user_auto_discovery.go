package httpapp

import "kelin-go/internal/legacy"

type linkDesktopAddUserAutoDiscoverySteps struct {
	FullTrust                  func() (bool, error)
	IsPage                     func(*linkDesktopControlRuntime) (bool, error)
	FromMethod                 func(receiver *linkDesktopControlRuntime, name, dictionary any) (bool, error)
	AssertReflectionPermission func(receiver *linkDesktopControlRuntime, body func() error) error
}

type linkDesktopAddUserAutoDiscoveryHost struct {
	Fields  *linkDesktopAddUserSharedFieldHost
	Statics *linkDesktopAddUserAutoStaticProxyHost
	Steps   linkDesktopAddUserAutoDiscoverySteps
}

func (h *linkDesktopAddUserAutoDiscoveryHost) receiver(r *linkDesktopControlRuntime) error {
	if h == nil || h.Fields == nil || h.Statics == nil {
		return linkDesktopStateObjectPending("automatic discovery canonical Control/static owner")
	}
	_, err := h.Fields.control(r)
	return err
}

func (h *linkDesktopAddUserAutoDiscoveryHost) fromMethod(r *linkDesktopControlRuntime, dictionary any, token uint32, name string) (bool, error) {
	if h.Statics.Steps.StringLiteral == nil {
		return false, linkDesktopStateObjectPending("actual automatic-discovery event-name ldstr")
	}
	value, err := h.Statics.Steps.StringLiteral(token, legacy.TextFromString(name))
	if err != nil {
		return false, err
	}
	if h.Steps.FromMethod == nil {
		return false, linkDesktopStateObjectPending("actual GetDelegateInformationFromMethod06003097 provider")
	}
	return h.Steps.FromMethod(r, value, dictionary)
}

// NoAssert06003096 retains the original dictionary argument. Found results are
// discarded except for the two preferred transaction names' alias gates.
func (h *linkDesktopAddUserAutoDiscoveryHost) withNoAssert(r *linkDesktopControlRuntime, dictionary any) error {
	if err := h.receiver(r); err != nil {
		return err
	}
	if h.Steps.IsPage == nil {
		return linkDesktopStateObjectPending("actual automatic-discovery isinst Page provider")
	}
	page, err := h.Steps.IsPage(r)
	if err != nil {
		return err
	}
	if page {
		pageEvents := [...]struct {
			token uint32
			name  string
		}{
			{0x70038F21, "Page_PreInit"},
			{0x70038F87, "Page_PreLoad"},
			{0x70038FA1, "Page_LoadComplete"},
			{0x70038FC5, "Page_PreRenderComplete"},
			{0x70038F4F, "Page_InitComplete"},
			{0x7003902D, "Page_SaveStateComplete"},
		}
		for _, event := range pageEvents {
			if _, err := h.fromMethod(r, dictionary, event.token, event.name); err != nil {
				return err
			}
		}
	}
	commonEvents := [...]struct {
		token uint32
		name  string
	}{
		{0x70038F3B, "Page_Init"},
		{0x70038F73, "Page_Load"},
		{0x70038FF3, "Page_DataBind"},
		{0x7003900F, "Page_PreRender"},
		{0x7003905B, "Page_Unload"},
		{0x70039073, "Page_Error"},
	}
	for _, event := range commonEvents {
		if _, err := h.fromMethod(r, dictionary, event.token, event.name); err != nil {
			return err
		}
	}
	found, err := h.fromMethod(r, dictionary, 0x70039089, "Page_AbortTransaction")
	if err != nil {
		return err
	}
	if !found {
		if _, err := h.fromMethod(r, dictionary, 0x700390B5, "OnTransactionAbort"); err != nil {
			return err
		}
	}
	found, err = h.fromMethod(r, dictionary, 0x700390DB, "Page_CommitTransaction")
	if err != nil {
		return err
	}
	if !found {
		if _, err := h.fromMethod(r, dictionary, 0x70039109, "OnTransactionCommit"); err != nil {
			return err
		}
	}
	return nil
}

// The Assert declaration is a separate platform boundary, not erased because
// WithAssert06003095's eight-byte body forwards to NoAssert.
func (h *linkDesktopAddUserAutoDiscoveryHost) withAssert(r *linkDesktopControlRuntime, dictionary any) error {
	if err := h.receiver(r); err != nil {
		return err
	}
	if h.Steps.AssertReflectionPermission == nil {
		return linkDesktopStateObjectPending("actual ReflectionPermission Assert0E000661 provider")
	}
	entered, repeated := false, false
	var bodyError error
	err := h.Steps.AssertReflectionPermission(r, func() error {
		if entered {
			repeated = true
			return linkDesktopStateObjectPending("ReflectionPermission provider repeated discovery body")
		}
		entered = true
		bodyError = h.withNoAssert(r, dictionary)
		return bodyError
	})
	if err != nil {
		return err
	}
	if repeated {
		return linkDesktopStateObjectPending("ReflectionPermission provider repeated discovery body")
	}
	if !entered {
		return linkDesktopStateObjectPending("ReflectionPermission provider did not invoke discovery body")
	}
	return bodyError
}

// GetDelegateInformation06003094 reads FullTrust at the original branch, not
// from a request flag, and invokes exactly its selected permission path.
func (h *linkDesktopAddUserAutoDiscoveryHost) getDelegateInformation(r *linkDesktopControlRuntime, dictionary any) error {
	if err := h.receiver(r); err != nil {
		return err
	}
	if h.Steps.FullTrust == nil {
		return linkDesktopStateObjectPending("actual TemplateControl FullTrust provider")
	}
	full, err := h.Steps.FullTrust()
	if err != nil {
		return err
	}
	if full {
		return h.withNoAssert(r, dictionary)
	}
	return h.withAssert(r, dictionary)
}
