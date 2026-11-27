package httpapp

type linkDesktopAddUserAutoHookupSteps struct {
	SupportAutoEvents func(*linkDesktopControlRuntime) (bool, error)
	GetType           func(*linkDesktopControlRuntime) (any, error)
	HashtableItem     func(table, key any) (any, error)
	HashtableSetItem  func(table, key, value any) error
	MonitorEnter      func(any) error
	MonitorExit       func(any) error
	NewListDictionary func() (any, error)
	CollectionCount   func(any) (int32, error)
	ReferenceEqual    func(left, right any) (bool, error)
	CastClass         func(token uint32, value any) (any, error)
	DictionaryKeys    func(any) (any, error)
	GetEnumerator     func(any) (any, error)
	MoveNext          func(any) (bool, error)
	Current           func(any) (any, error)
	DictionaryItem    func(dictionary, key any) (any, error)
	InfoMethod        func(any) (any, error)
	InfoArgless       func(any) (bool, error)
	EventItem         func(table, key any) (any, error)
	EventAdd          func(table, key, handler any) error
	InvocationList    func(any) ([]any, error)
	DelegateMethod    func(any) (any, error)
	MethodEquals      func(left, right any) (bool, error)
	MethodHandle      func(any) (any, error)
	FunctionPointer   func(any) (uintptr, error)
	IsDisposable      func(any) (any, error)
	Dispose           func(any) error
}

const (
	linkDesktopAddUserAutoHookupDictionaryType uint32 = 0x01000045
	linkDesktopAddUserAutoHookupStringType     uint32 = 0x0100014E
	linkDesktopAddUserAutoHookupInfoType       uint32 = 0x020003EC
)

// The static holder is the existing qualified type/load-context holder. No
// constructor, cctor, cache, lock, reflection engine or delegate is invented.
type linkDesktopAddUserAutoHookupHost struct {
	Page      *linkDesktopControlRuntime
	Fields    *linkDesktopAddUserSharedFieldHost
	Statics   *linkDesktopAddUserAutoStaticProxyHost
	Discovery *linkDesktopAddUserAutoDiscoveryHost
	Steps     linkDesktopAddUserAutoHookupSteps

	page      *linkDesktopControlRuntime
	canonical *linkDesktopAddUserSharedFieldHost
	statics   *linkDesktopAddUserAutoStaticProxyHost
	template  *linkDesktopAddUserTemplateStaticFields
	discovery *linkDesktopAddUserAutoDiscoveryHost
}

func newLinkDesktopAddUserAutoHookupHost(page *linkDesktopControlRuntime, fields *linkDesktopAddUserSharedFieldHost, statics *linkDesktopAddUserAutoStaticProxyHost, discovery *linkDesktopAddUserAutoDiscoveryHost, steps linkDesktopAddUserAutoHookupSteps) (*linkDesktopAddUserAutoHookupHost, error) {
	if fields == nil || statics == nil || statics.Fields == nil || discovery == nil || discovery.Fields != fields || discovery.Statics != statics {
		return nil, linkDesktopStateObjectPending("automatic HookUp same canonical discovery/static hosts")
	}
	if _, err := fields.control(page); err != nil {
		return nil, err
	}
	return &linkDesktopAddUserAutoHookupHost{Page: page, Fields: fields, Statics: statics, Discovery: discovery, Steps: steps,
		page: page, canonical: fields, statics: statics, template: statics.Fields, discovery: discovery}, nil
}

func (h *linkDesktopAddUserAutoHookupHost) receiver(page *linkDesktopControlRuntime) error {
	if h == nil || h.Fields == nil || h.Fields != h.canonical || h.Page != h.page || page != h.page {
		return linkDesktopStateObjectPending("automatic HookUp original canonical receiver")
	}
	_, err := h.Fields.control(page)
	return err
}

// Bind the existing linked EventHandlerList bodies, without constructing a
// shadow table, changing canonical NewEvents, or supplying delegate Combine.
func bindLinkDesktopAddUserAutoHookupEventTable(h *linkDesktopAddUserAutoHookupHost) error {
	if h == nil || h.Steps.EventItem != nil || h.Steps.EventAdd != nil {
		return linkDesktopStateObjectPending("fresh automatic HookUp canonical EventHandlerList slots")
	}
	if err := h.receiver(h.Page); err != nil {
		return err
	}
	h.Steps.EventItem = linkDesktopEventHandlerListItem
	h.Steps.EventAdd = func(value, key, handler any) error {
		list, err := linkDesktopEventHandlerListReceiver(value)
		if err != nil {
			return err
		}
		return list.addHandler(key, handler)
	}
	return nil
}

func (h *linkDesktopAddUserAutoHookupHost) staticFields() (*linkDesktopAddUserTemplateStaticFields, error) {
	if h == nil || h.Statics == nil || h.Statics != h.statics || h.Statics.Fields == nil || h.Statics.Fields != h.template {
		return nil, linkDesktopStateObjectPending("automatic HookUp original type/load-context static holder")
	}
	return h.Statics.Fields, nil
}

func (h *linkDesktopAddUserAutoHookupHost) runtimeType(page *linkDesktopControlRuntime) (any, error) {
	if h.Steps.GetType == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp Object.GetType provider")
	}
	return h.Steps.GetType(page)
}

// The Hashtable receiver is on the IL stack before GetType can mutate statics.
func (h *linkDesktopAddUserAutoHookupHost) cacheItem(page *linkDesktopControlRuntime) (any, error) {
	f, err := h.staticFields()
	if err != nil {
		return nil, err
	}
	table := f.EventListCache
	typ, err := h.runtimeType(page)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(table) {
		return nil, linkDesktopStateFailure("NullReferenceException", "HookUp Hashtable.get_Item callvirt")
	}
	if h.Steps.HashtableItem == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp Hashtable.get_Item provider")
	}
	return h.Steps.HashtableItem(table, typ)
}

func (h *linkDesktopAddUserAutoHookupHost) cacheMiss(page *linkDesktopControlRuntime) (cached any, err error) {
	f, err := h.staticFields()
	if err != nil {
		return nil, err
	}
	lock := f.LockObject
	if h.Steps.MonitorEnter == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp Monitor.Enter provider")
	}
	if err := h.Steps.MonitorEnter(lock); err != nil {
		return nil, err
	}
	// Enter is outside the try. Exit receives the captured lock, and a finally
	// failure replaces the earlier returned CLR-style exception, not joins it.
	defer func() {
		if h.Steps.MonitorExit == nil {
			err = linkDesktopStateObjectPending("actual automatic HookUp Monitor.Exit provider")
		} else if exitErr := h.Steps.MonitorExit(lock); exitErr != nil {
			err = exitErr
		}
	}()
	cached, err = h.cacheItem(page)
	if err != nil || !linkDesktopControlStateNull(cached) {
		return cached, err
	}
	if h.Steps.NewListDictionary == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp ListDictionary.ctor provider")
	}
	dictionary, err := h.Steps.NewListDictionary()
	if err != nil {
		return nil, err
	}
	if h.Discovery == nil || h.Discovery != h.discovery || h.Discovery.Fields != h.canonical || h.Discovery.Statics != h.statics {
		return nil, linkDesktopStateObjectPending("automatic HookUp original GetDelegateInformation host")
	}
	if err := h.Discovery.getDelegateInformation(page, dictionary); err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(dictionary) {
		return nil, linkDesktopStateFailure("NullReferenceException", "HookUp ICollection.Count callvirt")
	}
	if h.Steps.CollectionCount == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp ICollection.Count provider")
	}
	count, err := h.Steps.CollectionCount(dictionary)
	if err != nil {
		return nil, err
	}
	cached = dictionary
	if count == 0 {
		f, err = h.staticFields()
		if err != nil {
			return nil, err
		}
		cached = f.EmptyEventSingleton
	}
	f, err = h.staticFields()
	if err != nil {
		return nil, err
	}
	table := f.EventListCache
	typ, err := h.runtimeType(page)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(table) {
		return nil, linkDesktopStateFailure("NullReferenceException", "HookUp Hashtable.set_Item callvirt")
	}
	if h.Steps.HashtableSetItem == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp Hashtable.set_Item provider")
	}
	return cached, h.Steps.HashtableSetItem(table, typ, cached)
}

func (h *linkDesktopAddUserAutoHookupHost) cast(token uint32, value any) (any, error) {
	if h.Steps.CastClass == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp castclass provider")
	}
	return h.Steps.CastClass(token, value)
}

func (h *linkDesktopAddUserAutoHookupHost) dictionaryItem(dictionary, key any) (any, error) {
	if linkDesktopControlStateNull(dictionary) {
		return nil, linkDesktopStateFailure("NullReferenceException", "HookUp IDictionary.get_Item callvirt")
	}
	if h.Steps.DictionaryItem == nil {
		return nil, linkDesktopStateObjectPending("actual automatic HookUp IDictionary.get_Item provider")
	}
	return h.Steps.DictionaryItem(dictionary, key)
}

func (h *linkDesktopAddUserAutoHookupHost) eventTableKey(page *linkDesktopControlRuntime, name any) (table, key any, err error) {
	if err = h.receiver(page); err != nil {
		return nil, nil, err
	}
	table, err = h.Fields.events(page)
	if err != nil {
		return nil, nil, err
	}
	f, err := h.staticFields()
	if err != nil {
		return nil, nil, err
	}
	key, err = h.dictionaryItem(f.EventObjects, name)
	return table, key, err
}

func (h *linkDesktopAddUserAutoHookupHost) methodAlreadyAttached(existing, method any) (bool, error) {
	if linkDesktopControlStateNull(existing) {
		return false, nil
	}
	if h.Steps.InvocationList == nil {
		return false, linkDesktopStateObjectPending("actual automatic HookUp Delegate.GetInvocationList provider")
	}
	list, err := h.Steps.InvocationList(existing)
	if err != nil {
		return false, err
	}
	if list == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "HookUp Delegate[].Length")
	}
	for i := int32(0); i < int32(len(list)); i++ {
		delegate := list[i]
		if linkDesktopControlStateNull(delegate) {
			return false, linkDesktopStateFailure("NullReferenceException", "HookUp Delegate.get_Method callvirt")
		}
		if h.Steps.DelegateMethod == nil {
			return false, linkDesktopStateObjectPending("actual automatic HookUp Delegate.get_Method provider")
		}
		left, err := h.Steps.DelegateMethod(delegate)
		if err != nil {
			return false, err
		}
		if linkDesktopControlStateNull(left) {
			return false, linkDesktopStateFailure("NullReferenceException", "HookUp MethodInfo.Equals callvirt")
		}
		if h.Steps.MethodEquals == nil {
			return false, linkDesktopStateObjectPending("actual automatic HookUp MethodInfo.Equals virtual provider")
		}
		match, err := h.Steps.MethodEquals(left, method)
		if err != nil || match {
			return match, err
		}
	}
	return false, nil
}

func (h *linkDesktopAddUserAutoHookupHost) attachOne(page *linkDesktopControlRuntime, dictionary, name any) error {
	value, err := h.dictionaryItem(dictionary, name)
	if err != nil {
		return err
	}
	info, err := h.cast(linkDesktopAddUserAutoHookupInfoType, value)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(info) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp EventMethodInfo.get_MethodInfo callvirt")
	}
	if h.Steps.InfoMethod == nil {
		return linkDesktopStateObjectPending("actual EventMethodInfo.get_MethodInfo060030B4 provider")
	}
	method, err := h.Steps.InfoMethod(info)
	if err != nil {
		return err
	}
	table, key, err := h.eventTableKey(page, name)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(table) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp EventHandlerList.get_Item callvirt")
	}
	if h.Steps.EventItem == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp EventHandlerList.get_Item provider")
	}
	existing, err := h.Steps.EventItem(table, key)
	if err != nil {
		return err
	}
	match, err := h.methodAlreadyAttached(existing, method)
	if err != nil || match {
		return err
	}
	if linkDesktopControlStateNull(method) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp MethodBase.MethodHandle callvirt")
	}
	if h.Steps.MethodHandle == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp MethodBase.MethodHandle provider")
	}
	handle, err := h.Steps.MethodHandle(method)
	if err != nil {
		return err
	}
	if h.Steps.FunctionPointer == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp RuntimeMethodHandle.GetFunctionPointer provider")
	}
	pointer, err := h.Steps.FunctionPointer(handle)
	if err != nil {
		return err
	}
	if h.Steps.InfoArgless == nil {
		return linkDesktopStateObjectPending("actual EventMethodInfo.get_IsArgless060030B3 provider")
	}
	argless, err := h.Steps.InfoArgless(info)
	if err != nil {
		return err
	}
	if h.Statics == nil || h.Statics != h.statics {
		return linkDesktopStateObjectPending("automatic HookUp original proxy host")
	}
	proxyHost := h.Statics
	proxy, err := proxyHost.newProxy(page, pointer, argless)
	if err != nil {
		return err
	}
	if h.Statics != proxyHost {
		return linkDesktopStateObjectPending("automatic HookUp original proxy host replaced during construction")
	}
	handler, err := proxyHost.proxyHandler(proxy)
	if err != nil {
		return err
	}
	// Both canonical Events and static eventObjects/key are read again only
	// after proxy construction and its EventHandler constructor have completed.
	table, key, err = h.eventTableKey(page, name)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(table) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp EventHandlerList.AddHandler callvirt")
	}
	if h.Steps.EventAdd == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp EventHandlerList.AddHandler provider")
	}
	return h.Steps.EventAdd(table, key, handler)
}

func (h *linkDesktopAddUserAutoHookupHost) disposeEnumerator(enumerator any) error {
	// isinst(null) is intrinsically null; it neither dispatches nor disposes.
	if linkDesktopControlStateNull(enumerator) {
		return nil
	}
	if h.Steps.IsDisposable == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp isinst IDisposable provider")
	}
	disposable, err := h.Steps.IsDisposable(enumerator)
	if err != nil || linkDesktopControlStateNull(disposable) {
		return err
	}
	if h.Steps.Dispose == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp IDisposable.Dispose provider")
	}
	return h.Steps.Dispose(disposable)
}

func (h *linkDesktopAddUserAutoHookupHost) enumerate(page *linkDesktopControlRuntime, dictionary, enumerator any) (err error) {
	defer func() {
		if disposeErr := h.disposeEnumerator(enumerator); disposeErr != nil {
			err = disposeErr
		}
	}()
	for {
		if linkDesktopControlStateNull(enumerator) {
			return linkDesktopStateFailure("NullReferenceException", "HookUp IEnumerator.MoveNext callvirt")
		}
		if h.Steps.MoveNext == nil {
			return linkDesktopStateObjectPending("actual automatic HookUp IEnumerator.MoveNext provider")
		}
		more, err := h.Steps.MoveNext(enumerator)
		if err != nil || !more {
			return err
		}
		if h.Steps.Current == nil {
			return linkDesktopStateObjectPending("actual automatic HookUp IEnumerator.Current provider")
		}
		value, err := h.Steps.Current(enumerator)
		if err != nil {
			return err
		}
		name, err := h.cast(linkDesktopAddUserAutoHookupStringType, value)
		if err != nil {
			return err
		}
		if err := h.attachOne(page, dictionary, name); err != nil {
			return err
		}
	}
}

// TemplateControl.HookUpAutomaticHandlers06003093; the entry wrapper invokes
// this nonvirtually at SetIntrinsics31AE IL222, before FrameworkInitialize.
func (h *linkDesktopAddUserAutoHookupHost) hookUpAutomaticHandlers(page *linkDesktopControlRuntime) error {
	if err := h.receiver(page); err != nil {
		return err
	}
	if h.Steps.SupportAutoEvents == nil {
		return linkDesktopStateObjectPending("actual virtual SupportAutoEvents06003082 provider")
	}
	supported, err := h.Steps.SupportAutoEvents(page)
	if err != nil || !supported {
		return err
	}
	cached, err := h.cacheItem(page)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(cached) {
		cached, err = h.cacheMiss(page)
		if err != nil {
			return err
		}
	}
	f, err := h.staticFields()
	if err != nil {
		return err
	}
	if h.Steps.ReferenceEqual == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp empty singleton reference identity provider")
	}
	empty, err := h.Steps.ReferenceEqual(cached, f.EmptyEventSingleton)
	if err != nil || empty {
		return err
	}
	dictionary, err := h.cast(linkDesktopAddUserAutoHookupDictionaryType, cached)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(dictionary) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp IDictionary.Keys callvirt")
	}
	if h.Steps.DictionaryKeys == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp IDictionary.Keys provider")
	}
	keys, err := h.Steps.DictionaryKeys(dictionary)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(keys) {
		return linkDesktopStateFailure("NullReferenceException", "HookUp IEnumerable.GetEnumerator callvirt")
	}
	if h.Steps.GetEnumerator == nil {
		return linkDesktopStateObjectPending("actual automatic HookUp IEnumerable.GetEnumerator provider")
	}
	enumerator, err := h.Steps.GetEnumerator(keys)
	if err != nil {
		return err
	}
	return h.enumerate(page, dictionary, enumerator)
}
