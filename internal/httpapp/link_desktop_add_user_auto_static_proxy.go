package httpapp

import "kelin-go/internal/legacy"

// This holder belongs to one qualified TemplateControl type/load context, not
// one request. CLR type-init/cache/monitor policy is deliberately external.
type linkDesktopAddUserTemplateStaticFields struct {
	LockObject             any
	EventListCache         any
	EmptyEventSingleton    any
	EventObjects           any
	EventCommitTransaction any
	EventAbortTransaction  any
	EventError             any
}

type linkDesktopAddUserCalliProxy struct {
	Argless         bool
	Target          any
	FunctionPointer uintptr
}

// No native allocation, string interning, external static, ldftn or delegate
// constructor is replaced with a convenient Go default.
type linkDesktopAddUserAutoStaticProxySteps struct {
	NewObject               func() (any, error)
	NewHashtable            func() (any, error)
	NewHashtableCapacity    func(int32) (any, error)
	StringLiteral           func(uint32, legacy.Text) (any, error)
	ReadExternalStatic      func(uint32) (any, error)
	DictionaryAdd           func(dictionary, key, value any) error
	AllocateProxy           func() (*linkDesktopAddUserCalliProxy, error)
	ObjectConstructor       func(*linkDesktopAddUserCalliProxy) error
	CallbackFunctionPointer func() (uintptr, error)
	NewEventHandler         func(*linkDesktopAddUserCalliProxy, uintptr) (any, error)
	ArglessFunctionCaller   func(functionPointer uintptr, target any) error
	EventArgFunctionCaller  func(functionPointer uintptr, target, sender, args any) error
}

type linkDesktopAddUserAutoStaticProxyHost struct {
	Fields *linkDesktopAddUserTemplateStaticFields
	Steps  linkDesktopAddUserAutoStaticProxySteps
}

const linkDesktopAddUserControlEventLoadField uint32 = 0x0400219B

func (h *linkDesktopAddUserAutoStaticProxyHost) readExternalStatic(token uint32) (any, error) {
	if h == nil || h.Steps.ReadExternalStatic == nil {
		return nil, linkDesktopStateObjectPending("actual Page/Control event static provider")
	}
	return h.Steps.ReadExternalStatic(token)
}

// Core Load can bind this SAME provider; there is no shadow Page_Load key.
func (h *linkDesktopAddUserAutoStaticProxyHost) controlEventLoad() (any, error) {
	return h.readExternalStatic(linkDesktopAddUserControlEventLoadField)
}

func (h *linkDesktopAddUserAutoStaticProxyHost) newStaticObject() (any, error) {
	if h == nil || h.Steps.NewObject == nil {
		return nil, linkDesktopStateObjectPending("TemplateControl cctor Object newobj")
	}
	return h.Steps.NewObject()
}

// TemplateControl.cctor06003071 only: each construction/store and dictionary
// Add commits in order. A failing operation does not trigger local rollback.
func (h *linkDesktopAddUserAutoStaticProxyHost) templateStaticConstructor() error {
	if h == nil || h.Fields == nil {
		return linkDesktopStateObjectPending("actual TemplateControl static field holder")
	}
	f := h.Fields
	value, err := h.newStaticObject()
	if err != nil {
		return err
	}
	f.LockObject = value
	if h.Steps.NewHashtable == nil {
		return linkDesktopStateObjectPending("TemplateControl cctor Hashtable newobj")
	}
	value, err = h.Steps.NewHashtable()
	if err != nil {
		return err
	}
	f.EventListCache = value
	value, err = h.newStaticObject()
	if err != nil {
		return err
	}
	f.EmptyEventSingleton = value
	value, err = h.newStaticObject()
	if err != nil {
		return err
	}
	f.EventCommitTransaction = value
	value, err = h.newStaticObject()
	if err != nil {
		return err
	}
	f.EventAbortTransaction = value
	value, err = h.newStaticObject()
	if err != nil {
		return err
	}
	f.EventError = value
	if h.Steps.NewHashtableCapacity == nil {
		return linkDesktopStateObjectPending("TemplateControl cctor Hashtable(Int32) newobj")
	}
	value, err = h.Steps.NewHashtableCapacity(16)
	if err != nil {
		return err
	}
	f.EventObjects = value
	entries := [...]struct {
		name    string
		literal uint32
		field   uint32
	}{
		{"Page_PreInit", 0x70038F21, 0x04002264},
		{"Page_Init", 0x70038F3B, 0x0400219A},
		{"Page_InitComplete", 0x70038F4F, 0x04002265},
		{"Page_Load", 0x70038F73, linkDesktopAddUserControlEventLoadField},
		{"Page_PreLoad", 0x70038F87, 0x04002262},
		{"Page_LoadComplete", 0x70038FA1, 0x04002263},
		{"Page_PreRenderComplete", 0x70038FC5, 0x04002261},
		{"Page_DataBind", 0x70038FF3, 0x04002199},
		{"Page_PreRender", 0x7003900F, 0x0400219D},
		{"Page_SaveStateComplete", 0x7003902D, 0x04002266},
		{"Page_Unload", 0x7003905B, 0x0400219C},
		{"Page_Error", 0x70039073, 0x04002239},
		{"Page_AbortTransaction", 0x70039089, 0x04002238},
		{"OnTransactionAbort", 0x700390B5, 0x04002238},
		{"Page_CommitTransaction", 0x700390DB, 0x04002237},
		{"OnTransactionCommit", 0x70039109, 0x04002237},
	}
	for _, entry := range entries {
		dictionary := f.EventObjects
		if h.Steps.StringLiteral == nil {
			return linkDesktopStateObjectPending("actual TemplateControl event-name ldstr provider")
		}
		key, err := h.Steps.StringLiteral(entry.literal, legacy.TextFromString(entry.name))
		if err != nil {
			return err
		}
		var event any
		switch entry.field {
		case 0x04002239:
			event = f.EventError
		case 0x04002238:
			event = f.EventAbortTransaction
		case 0x04002237:
			event = f.EventCommitTransaction
		default:
			event, err = h.readExternalStatic(entry.field)
			if err != nil {
				return err
			}
		}
		if linkDesktopControlStateNull(dictionary) {
			return linkDesktopStateFailure("NullReferenceException", "TemplateControl eventObjects IDictionary.Add callvirt")
		}
		if h.Steps.DictionaryAdd == nil {
			return linkDesktopStateObjectPending("actual TemplateControl IDictionary.Add virtual provider")
		}
		if err := h.Steps.DictionaryAdd(dictionary, key, event); err != nil {
			return err
		}
	}
	return nil
}

// Proxy ctor06005AFB has no target or pointer gate. The first instance store
// follows the Object.ctor call even for a synthetic null receiver.
func (h *linkDesktopAddUserAutoStaticProxyHost) proxyConstructor(proxy *linkDesktopAddUserCalliProxy, target any, functionPointer uintptr, argless bool) error {
	if h == nil || h.Steps.ObjectConstructor == nil {
		return linkDesktopStateObjectPending("actual Calli proxy Object.ctor provider")
	}
	if err := h.Steps.ObjectConstructor(proxy); err != nil {
		return err
	}
	if proxy == nil {
		return linkDesktopStateFailure("NullReferenceException", "Calli proxy _argless stfld")
	}
	proxy.Argless = argless
	proxy.Target = target
	proxy.FunctionPointer = functionPointer
	return nil
}

func (h *linkDesktopAddUserAutoStaticProxyHost) newProxy(target any, functionPointer uintptr, argless bool) (*linkDesktopAddUserCalliProxy, error) {
	if h == nil || h.Steps.AllocateProxy == nil {
		return nil, linkDesktopStateObjectPending("actual Calli proxy allocation provider")
	}
	proxy, err := h.Steps.AllocateProxy()
	if err != nil {
		return nil, err
	}
	if err := h.proxyConstructor(proxy, target, functionPointer, argless); err != nil {
		return nil, err
	}
	return proxy, nil
}

// get_Handler06005AFD loads Callback's pointer, not the stored target pointer,
// and invokes the EventHandler constructor afresh on every call.
func (h *linkDesktopAddUserAutoStaticProxyHost) proxyHandler(proxy *linkDesktopAddUserCalliProxy) (any, error) {
	target := proxy
	if h == nil || h.Steps.CallbackFunctionPointer == nil {
		return nil, linkDesktopStateObjectPending("actual ldftn Calli proxy Callback06005AFC provider")
	}
	pointer, err := h.Steps.CallbackFunctionPointer()
	if err != nil {
		return nil, err
	}
	if h.Steps.NewEventHandler == nil {
		return nil, linkDesktopStateObjectPending("actual proxy EventHandler newobj provider")
	}
	return h.Steps.NewEventHandler(target, pointer)
}

// Callback06005AFC calls external CalliHelper methods; it contains no calli.
// Their real resolution/ABI/invocation remains a separate provider boundary.
func (h *linkDesktopAddUserAutoStaticProxyHost) proxyCallback(proxy *linkDesktopAddUserCalliProxy, sender, args any) error {
	if proxy == nil {
		return linkDesktopStateFailure("NullReferenceException", "Calli proxy Callback _argless ldfld")
	}
	if proxy.Argless {
		functionPointer := proxy.FunctionPointer
		target := proxy.Target
		if h == nil || h.Steps.ArglessFunctionCaller == nil {
			return linkDesktopStateObjectPending("actual CalliHelper.ArglessFunctionCaller0A000A6B provider")
		}
		return h.Steps.ArglessFunctionCaller(functionPointer, target)
	}
	functionPointer := proxy.FunctionPointer
	target := proxy.Target
	if h == nil || h.Steps.EventArgFunctionCaller == nil {
		return linkDesktopStateObjectPending("actual CalliHelper.EventArgFunctionCaller0A000A6C provider")
	}
	return h.Steps.EventArgFunctionCaller(functionPointer, target, sender, args)
}
