package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

// This pointer is allocated/registered by the explicit Page constructor
// provider in SAME OrderedTemplateFields. No transport copy or lazy default.
type linkDesktopAddUserPageIntrinsicsFields struct {
	Runtime      *linkDesktopControlRuntime
	Context      any
	Request      any
	Response     any
	Application  any
	Cache        any
	ClientTarget legacy.Text
	claim        *linkDesktopAddUserPageIntrinsicsHost
}

type linkDesktopAddUserPageIntrinsicsSteps struct {
	ContextRequest             func(context any) (any, error)
	ContextResponse            func(context any) (any, error)
	ContextApplication         func(context any) (any, error)
	ContextCache               func(context any) (any, error)
	ContextApplicationInstance func(context any) (any, error)
	ContextSyncContext         func(context any) (any, error)
	DisableSyncContext         func(syncContext any) error
	IsNullOrEmpty              func(legacy.Text) (bool, error)
	SetClientTarget            func(request any, target legacy.Text) error
	RequestBrowser             func(request any) (any, error)
	PreferredRenderingMime     func(browser any) (legacy.Text, error)
	SetResponseContentType     func(response any, mime legacy.Text) error
	PreferredResponseEncoding  func(browser any) (legacy.Text, error)
	PreferredRequestEncoding   func(browser any) (legacy.Text, error)
	GetEncoding                func(name legacy.Text) (any, error)
	SetResponseEncoding        func(response, encoding any) error
	SetRequestEncoding         func(request, encoding any) error
	HookUpAutomaticHandlers    func(page *linkDesktopControlRuntime) error
}

type linkDesktopAddUserPageIntrinsicsHost struct {
	Association *linkDesktopAddUserRequestAssociation
	Canonical   *linkDesktopAddUserSharedFieldHost
	Provider    *linkDesktopAddUserOrderedProvider
	Page        *linkDesktopControlRuntime
	Template    *linkDesktopAddUserOrderedTemplateFields
	Fields      *linkDesktopAddUserPageIntrinsicsFields
	Steps       linkDesktopAddUserPageIntrinsicsSteps
}

// Called inside the constructor provider only, with an already allocated
// holder. Parent promotion must add PageIntrinsics to OrderedTemplateFields.
func registerLinkDesktopAddUserPageIntrinsics(canonical *linkDesktopAddUserSharedFieldHost, page *linkDesktopControlRuntime, fields *linkDesktopAddUserPageIntrinsicsFields) error {
	if canonical == nil || canonical.Provider == nil || fields == nil || fields.Runtime != page || fields.claim != nil {
		return linkDesktopStateObjectPending("constructor-owned Page intrinsic field registration")
	}
	if _, err := canonical.control(page); err != nil {
		return err
	}
	template := canonical.Provider.Templates[page]
	if template == nil || template.PageIntrinsics != nil {
		return linkDesktopStateObjectPending("Page constructor missing/duplicate intrinsic template field registration")
	}
	template.PageIntrinsics = fields
	return nil
}

func newLinkDesktopAddUserPageIntrinsicsHost(a *linkDesktopAddUserRequestAssociation, canonical *linkDesktopAddUserSharedFieldHost, steps linkDesktopAddUserPageIntrinsicsSteps) (*linkDesktopAddUserPageIntrinsicsHost, error) {
	if err := a.requireAssociated(); err != nil {
		return nil, err
	}
	if canonical == nil || canonical.Provider == nil || canonical.Provider.Owner != a.owner {
		return nil, linkDesktopStateObjectPending("Page intrinsic same constructor association/canonical owner")
	}
	if _, err := canonical.control(a.core); err != nil {
		return nil, err
	}
	template := canonical.Provider.Templates[a.core]
	if template == nil || template.PageIntrinsics == nil || template.PageIntrinsics.Runtime != a.core || template.PageIntrinsics.claim != nil {
		return nil, linkDesktopStateObjectPending("Page constructor intrinsic fields missing/foreign/already claimed")
	}
	h := &linkDesktopAddUserPageIntrinsicsHost{Association: a, Canonical: canonical, Provider: canonical.Provider,
		Page: a.core, Template: template, Fields: template.PageIntrinsics, Steps: steps}
	h.Fields.claim = h
	return h, nil
}

func (h *linkDesktopAddUserPageIntrinsicsHost) sameFields(page *linkDesktopControlRuntime) (*linkDesktopAddUserPageIntrinsicsFields, error) {
	if h == nil || h.Canonical == nil || h.Provider == nil || h.Association == nil || h.Page == nil || page != h.Page {
		return nil, linkDesktopStateObjectPending("Page intrinsic live same-page field/association host")
	}
	if err := h.Association.requireAssociated(); err != nil {
		return nil, err
	}
	if h.Association.core != page || h.Provider.Owner != h.Association.owner || h.Canonical.Provider != h.Provider || h.Provider.Templates[page] != h.Template || h.Template == nil || h.Template.PageIntrinsics != h.Fields || h.Fields == nil || h.Fields.Runtime != page || h.Fields.claim != h {
		return nil, linkDesktopStateObjectPending("Page constructor intrinsic field claim/registry replaced")
	}
	if _, err := h.Canonical.control(page); err != nil {
		return nil, err
	}
	return h.Fields, nil
}

func (h *linkDesktopAddUserPageIntrinsicsHost) nullOrEmpty(value legacy.Text) (bool, error) {
	if h.Steps.IsNullOrEmpty == nil {
		return false, linkDesktopStateObjectPending("actual Page intrinsic String.IsNullOrEmpty0A00007D provider")
	}
	return h.Steps.IsNullOrEmpty(slices.Clone(value))
}

// Saved wrapper31AD supplies false. It does not run compiled FrameworkInitialize
// or Main; its final HookUp belongs BEFORE those callers' later initialization.
func (h *linkDesktopAddUserPageIntrinsicsHost) setIntrinsics(page *linkDesktopControlRuntime, context any) error {
	return h.setIntrinsicsWithFlag(page, context, false)
}

// Qualified31AE: all stores and external effects commit in IL order. Capture
// RHS receiver inputs at the actual stack position; never rollback on failure.
func (h *linkDesktopAddUserPageIntrinsicsHost) setIntrinsicsWithFlag(page *linkDesktopControlRuntime, context any, arg2 bool) error {
	f, err := h.sameFields(page)
	if err != nil {
		return err
	}
	f.Context = context
	getters := [...]struct {
		name string
		get  func(any) (any, error)
		to   *any
	}{
		{"HttpContext.get_Request060003E0", h.Steps.ContextRequest, &f.Request},
		{"HttpContext.get_Response060003E1", h.Steps.ContextResponse, &f.Response},
		{"HttpContext.get_Application060003D7", h.Steps.ContextApplication, &f.Application},
		{"HttpContext.get_Cache06000401", h.Steps.ContextCache, &f.Cache},
	}
	for _, getter := range getters {
		if linkDesktopControlStateNull(context) {
			return linkDesktopStateFailure("NullReferenceException", getter.name+" callvirt")
		}
		if getter.get == nil {
			return linkDesktopStateObjectPending("actual Page intrinsic " + getter.name + " provider")
		}
		value, err := getter.get(context)
		if err != nil {
			return err
		}
		*getter.to = value
	}
	if !arg2 && !linkDesktopControlStateNull(f.Context) {
		currentContext := f.Context
		if h.Steps.ContextApplicationInstance == nil {
			return linkDesktopStateObjectPending("actual Page intrinsic HttpContext.ApplicationInstance060003D5 provider")
		}
		application, err := h.Steps.ContextApplicationInstance(currentContext)
		if err != nil {
			return err
		}
		if !linkDesktopControlStateNull(application) {
			currentContext = f.Context
			if linkDesktopControlStateNull(currentContext) {
				return linkDesktopStateFailure("NullReferenceException", "Page intrinsic HttpContext.SyncContext callvirt")
			}
			if h.Steps.ContextSyncContext == nil {
				return linkDesktopStateObjectPending("actual Page intrinsic HttpContext.SyncContext06000453 provider")
			}
			syncContext, err := h.Steps.ContextSyncContext(currentContext)
			if err != nil {
				return err
			}
			if linkDesktopControlStateNull(syncContext) {
				return linkDesktopStateFailure("NullReferenceException", "Page intrinsic SyncContext.Disable callvirt")
			}
			if h.Steps.DisableSyncContext == nil {
				return linkDesktopStateObjectPending("actual Page intrinsic SyncContext.Disable06000021 provider")
			}
			if err := h.Steps.DisableSyncContext(syncContext); err != nil {
				return err
			}
		}
	}
	empty, err := h.nullOrEmpty(f.ClientTarget)
	if err != nil {
		return err
	}
	if !empty {
		request, target := f.Request, slices.Clone(f.ClientTarget)
		if linkDesktopControlStateNull(request) {
			return linkDesktopStateFailure("NullReferenceException", "Page intrinsic Request.ClientTarget callvirt")
		}
		if h.Steps.SetClientTarget == nil {
			return linkDesktopStateObjectPending("actual Page intrinsic Request.ClientTarget06000551 provider")
		}
		if err := h.Steps.SetClientTarget(request, target); err != nil {
			return err
		}
	}
	request := f.Request
	if linkDesktopControlStateNull(request) {
		return linkDesktopStateFailure("NullReferenceException", "Page intrinsic Request.Browser callvirt")
	}
	if h.Steps.RequestBrowser == nil {
		return linkDesktopStateObjectPending("actual Page intrinsic Request.Browser06000591 provider")
	}
	browser, err := h.Steps.RequestBrowser(request)
	if err != nil {
		return err
	}
	response := f.Response
	if linkDesktopControlStateNull(browser) {
		return linkDesktopStateFailure("NullReferenceException", "Page intrinsic Browser.PreferredRenderingMime callvirt")
	}
	if h.Steps.PreferredRenderingMime == nil {
		return linkDesktopStateObjectPending("actual Page intrinsic Browser.PreferredRenderingMime060002DC provider")
	}
	mime, err := h.Steps.PreferredRenderingMime(browser)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(response) {
		return linkDesktopStateFailure("NullReferenceException", "Page intrinsic Response.ContentType callvirt")
	}
	if h.Steps.SetResponseContentType == nil {
		return linkDesktopStateObjectPending("actual Page intrinsic Response.ContentType0600061B provider")
	}
	if err := h.Steps.SetResponseContentType(response, slices.Clone(mime)); err != nil {
		return err
	}
	if !linkDesktopControlStateNull(browser) {
		if h.Steps.PreferredResponseEncoding == nil {
			return linkDesktopStateObjectPending("actual Page intrinsic Browser.PreferredResponseEncoding060002DB provider")
		}
		responseName, err := h.Steps.PreferredResponseEncoding(browser)
		if err != nil {
			return err
		}
		// CLR strings cannot be changed through a later getter's shared buffer.
		responseName = slices.Clone(responseName)
		if h.Steps.PreferredRequestEncoding == nil {
			return linkDesktopStateObjectPending("actual Page intrinsic Browser.PreferredRequestEncoding060002DA provider")
		}
		requestName, err := h.Steps.PreferredRequestEncoding(browser)
		if err != nil {
			return err
		}
		requestName = slices.Clone(requestName)
		for _, encoding := range [...]struct {
			name     legacy.Text
			response bool
		}{
			{responseName, true}, {requestName, false},
		} {
			empty, err := h.nullOrEmpty(encoding.name)
			if err != nil {
				return err
			}
			if empty {
				continue
			}
			var receiver any
			if encoding.response {
				receiver = f.Response
			} else {
				receiver = f.Request
			}
			if h.Steps.GetEncoding == nil {
				return linkDesktopStateObjectPending("actual Page intrinsic Encoding.GetEncoding0A000216 provider")
			}
			value, err := h.Steps.GetEncoding(slices.Clone(encoding.name))
			if err != nil {
				return err
			}
			if linkDesktopControlStateNull(receiver) {
				return linkDesktopStateFailure("NullReferenceException", "Page intrinsic ContentEncoding callvirt")
			}
			setter := h.Steps.SetRequestEncoding
			if encoding.response {
				setter = h.Steps.SetResponseEncoding
			}
			if setter == nil {
				return linkDesktopStateObjectPending("actual Page intrinsic request/response ContentEncoding setter provider")
			}
			if err := setter(receiver, value); err != nil {
				return err
			}
		}
	}
	if h.Steps.HookUpAutomaticHandlers == nil {
		return linkDesktopStateObjectPending("actual NONVIRTUAL HookUpAutomaticHandlers06003093 provider")
	}
	return h.Steps.HookUpAutomaticHandlers(page)
}
