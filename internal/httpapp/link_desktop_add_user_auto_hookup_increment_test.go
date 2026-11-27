package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type autoHookupIncrementMarker struct{ Value int }
type autoHookupIncrementInfo struct {
	Method  any
	Argless bool
}
type autoHookupIncrementDictionary struct {
	Names []any
	Items map[any]any
}
type autoHookupIncrementEnumerator struct {
	Names []any
	Index int
}
type autoHookupIncrementDelegate struct {
	Method any
	Target any
}
type autoHookupIncrementHandler struct{ Proxy *linkDesktopAddUserCalliProxy }
type autoHookupIncrementAddition struct{ Table, Key, Handler any }
type autoHookupIncrementFixtureState struct {
	Host      *linkDesktopAddUserAutoHookupHost
	Page      *linkDesktopControlRuntime
	Fields    *linkDesktopAddUserSharedFieldHost
	Statics   *linkDesktopAddUserAutoStaticProxyHost
	Discovery *linkDesktopAddUserAutoDiscoveryHost
	Cache     *autoHookupIncrementDictionary
	Events    *autoHookupIncrementDictionary
	Keys      *autoHookupIncrementDictionary
	Methods   *autoHookupIncrementDictionary
	Type      *autoHookupIncrementMarker
	Method    *autoHookupIncrementMarker
	Key       *autoHookupIncrementMarker
	Info      *autoHookupIncrementInfo
	Enum      *autoHookupIncrementEnumerator
	Proxy     *linkDesktopAddUserCalliProxy
	Handler   *autoHookupIncrementHandler
	Added     []autoHookupIncrementAddition
	Trace     []string
}

// All runtime-Type, monitor, reflection, dictionary, cast, native-pointer and
// delegate providers are SYNTHETIC. No actual Page_Load binding/invocation occurs.
func autoHookupIncrementFixture(t *testing.T) *autoHookupIncrementFixtureState {
	t.Helper()
	_, fields, page := linkDesktopSharedFieldsFirstFixture(t)
	f := &autoHookupIncrementFixtureState{Page: page, Fields: fields,
		Type: &autoHookupIncrementMarker{Value: 1}, Method: &autoHookupIncrementMarker{Value: 2}, Key: &autoHookupIncrementMarker{Value: 3},
		Events: &autoHookupIncrementDictionary{Items: make(map[any]any)},
		Keys:   &autoHookupIncrementDictionary{Items: make(map[any]any)},
		Enum:   &autoHookupIncrementEnumerator{Index: -1},
	}
	f.Info = &autoHookupIncrementInfo{Method: f.Method}
	f.Methods = &autoHookupIncrementDictionary{Names: []any{"Page_Load"}, Items: map[any]any{"Page_Load": f.Info}}
	f.Cache = &autoHookupIncrementDictionary{Items: map[any]any{f.Type: f.Methods}}
	f.Keys.Items["Page_Load"] = f.Key
	fields.Controls[page].Occasional = &linkDesktopAddUserOccasionalFields{Events: f.Events}
	f.Statics = &linkDesktopAddUserAutoStaticProxyHost{Fields: &linkDesktopAddUserTemplateStaticFields{
		LockObject: &autoHookupIncrementMarker{Value: 4}, EmptyEventSingleton: &autoHookupIncrementMarker{Value: 5},
		EventListCache: f.Cache, EventObjects: f.Keys,
	}}
	f.Discovery = &linkDesktopAddUserAutoDiscoveryHost{Fields: fields, Statics: f.Statics}
	f.Discovery.Steps.FullTrust = func() (bool, error) { f.Trace = append(f.Trace, "trust"); return true, nil }
	f.Discovery.Steps.IsPage = func(r *linkDesktopControlRuntime) (bool, error) {
		if r != page {
			t.Fatal("discovery receiver changed")
		}
		f.Trace = append(f.Trace, "is-page")
		return false, nil
	}
	f.Discovery.Steps.FromMethod = func(r *linkDesktopControlRuntime, name, dictionary any) (bool, error) {
		if r != page || dictionary == nil {
			t.Fatal("discovery receiver/dictionary changed")
		}
		f.Trace = append(f.Trace, "discover:"+name.(string))
		return false, nil
	}
	f.Statics.Steps.StringLiteral = func(_ uint32, name legacy.Text) (any, error) { return name.String(), nil }
	steps := linkDesktopAddUserAutoHookupSteps{
		SupportAutoEvents: func(r *linkDesktopControlRuntime) (bool, error) {
			if r != page {
				t.Fatal("SupportAutoEvents receiver changed")
			}
			f.Trace = append(f.Trace, "support")
			return true, nil
		},
		GetType: func(r *linkDesktopControlRuntime) (any, error) {
			if r != page {
				t.Fatal("GetType receiver changed")
			}
			f.Trace = append(f.Trace, "type")
			return f.Type, nil
		},
		HashtableItem: func(table, key any) (any, error) {
			f.Trace = append(f.Trace, "cache.get")
			return table.(*autoHookupIncrementDictionary).Items[key], nil
		},
		HashtableSetItem: func(table, key, value any) error {
			f.Trace = append(f.Trace, "cache.set")
			table.(*autoHookupIncrementDictionary).Items[key] = value
			return nil
		},
		MonitorEnter: func(any) error { f.Trace = append(f.Trace, "enter"); return nil },
		MonitorExit:  func(any) error { f.Trace = append(f.Trace, "exit"); return nil },
		NewListDictionary: func() (any, error) {
			f.Trace = append(f.Trace, "new-dictionary")
			return &autoHookupIncrementDictionary{Items: make(map[any]any)}, nil
		},
		CollectionCount: func(dictionary any) (int32, error) {
			f.Trace = append(f.Trace, "count")
			return int32(len(dictionary.(*autoHookupIncrementDictionary).Items)), nil
		},
		ReferenceEqual: func(left, right any) (bool, error) { f.Trace = append(f.Trace, "reference"); return left == right, nil },
		CastClass: func(token uint32, value any) (any, error) {
			if linkDesktopControlStateNull(value) {
				return nil, nil
			}
			switch token {
			case linkDesktopAddUserAutoHookupDictionaryType:
				f.Trace = append(f.Trace, "cast.dictionary")
				if _, ok := value.(*autoHookupIncrementDictionary); ok {
					return value, nil
				}
			case linkDesktopAddUserAutoHookupStringType:
				f.Trace = append(f.Trace, "cast.name")
				if _, ok := value.(string); ok {
					return value, nil
				}
			case linkDesktopAddUserAutoHookupInfoType:
				f.Trace = append(f.Trace, "cast.info")
				if _, ok := value.(*autoHookupIncrementInfo); ok {
					return value, nil
				}
			default:
				t.Fatal("unqualified cast token", token)
			}
			return nil, linkDesktopStateFailure("InvalidCastException", "SYNTHETIC HookUp castclass")
		},
		DictionaryKeys: func(dictionary any) (any, error) { f.Trace = append(f.Trace, "keys"); return dictionary, nil },
		GetEnumerator: func(keys any) (any, error) {
			f.Trace = append(f.Trace, "enumerator")
			f.Enum.Names = keys.(*autoHookupIncrementDictionary).Names
			f.Enum.Index = -1
			return f.Enum, nil
		},
		MoveNext: func(value any) (bool, error) {
			f.Trace = append(f.Trace, "move")
			e := value.(*autoHookupIncrementEnumerator)
			e.Index++
			return e.Index < len(e.Names), nil
		},
		Current: func(value any) (any, error) {
			f.Trace = append(f.Trace, "current")
			e := value.(*autoHookupIncrementEnumerator)
			return e.Names[e.Index], nil
		},
		DictionaryItem: func(dictionary, name any) (any, error) {
			if dictionary == f.Methods {
				f.Trace = append(f.Trace, "info.item")
			} else {
				f.Trace = append(f.Trace, "key.item")
			}
			return dictionary.(*autoHookupIncrementDictionary).Items[name], nil
		},
		InfoMethod: func(info any) (any, error) {
			f.Trace = append(f.Trace, "info.method")
			return info.(*autoHookupIncrementInfo).Method, nil
		},
		InfoArgless: func(info any) (bool, error) {
			f.Trace = append(f.Trace, "info.argless")
			return info.(*autoHookupIncrementInfo).Argless, nil
		},
		EventItem: func(table, key any) (any, error) {
			f.Trace = append(f.Trace, "event.get")
			return table.(*autoHookupIncrementDictionary).Items[key], nil
		},
		EventAdd: func(table, key, handler any) error {
			f.Trace = append(f.Trace, "event.add")
			table.(*autoHookupIncrementDictionary).Items[key] = handler
			f.Added = append(f.Added, autoHookupIncrementAddition{table, key, handler})
			return nil
		},
		InvocationList: func(existing any) ([]any, error) {
			f.Trace = append(f.Trace, "invocations")
			return []any{existing}, nil
		},
		DelegateMethod: func(value any) (any, error) {
			f.Trace = append(f.Trace, "delegate.method")
			return value.(*autoHookupIncrementDelegate).Method, nil
		},
		MethodEquals: func(left, right any) (bool, error) { f.Trace = append(f.Trace, "equals"); return left == right, nil },
		MethodHandle: func(method any) (any, error) { f.Trace = append(f.Trace, "handle"); return method, nil },
		FunctionPointer: func(handle any) (uintptr, error) {
			if handle != f.Method {
				t.Fatal("MethodHandle local changed")
			}
			f.Trace = append(f.Trace, "pointer")
			return 0x1234, nil
		},
		IsDisposable: func(value any) (any, error) {
			if value != f.Enum {
				t.Fatal("finally enumerator local changed")
			}
			f.Trace = append(f.Trace, "is-disposable")
			return value, nil
		},
		Dispose: func(value any) error {
			if value != f.Enum {
				t.Fatal("Dispose receiver changed")
			}
			f.Trace = append(f.Trace, "dispose")
			return nil
		},
	}
	f.Statics.Steps.AllocateProxy = func() (*linkDesktopAddUserCalliProxy, error) {
		f.Trace = append(f.Trace, "allocate")
		f.Proxy = &linkDesktopAddUserCalliProxy{}
		return f.Proxy, nil
	}
	f.Statics.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error {
		if proxy != f.Proxy {
			t.Fatal("proxy allocation changed")
		}
		f.Trace = append(f.Trace, "object.ctor")
		return nil
	}
	f.Statics.Steps.CallbackFunctionPointer = func() (uintptr, error) { f.Trace = append(f.Trace, "callback.pointer"); return 0x5678, nil }
	f.Statics.Steps.NewEventHandler = func(proxy *linkDesktopAddUserCalliProxy, pointer uintptr) (any, error) {
		if proxy != f.Proxy || pointer != 0x5678 {
			t.Fatal("Callback ldftn or proxy receiver changed")
		}
		f.Trace = append(f.Trace, "handler.ctor")
		f.Handler = &autoHookupIncrementHandler{Proxy: proxy}
		return f.Handler, nil
	}
	var err error
	f.Host, err = newLinkDesktopAddUserAutoHookupHost(page, fields, f.Statics, f.Discovery, steps)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func autoHookupIncrementTrace(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("trace=%v want=%v", got, want)
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementDisabledAndFixedOwner(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	f.Host.Steps.SupportAutoEvents = func(r *linkDesktopControlRuntime) (bool, error) {
		if r != f.Page {
			t.Fatal("receiver changed")
		}
		f.Trace = append(f.Trace, "support")
		return false, nil
	}
	f.Statics.Fields = nil
	f.Host.Discovery = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	autoHookupIncrementTrace(t, f.Trace, []string{"support"})
	f.Trace = nil
	_, _, foreign := linkDesktopSharedFieldsFirstFixture(t)
	if err := f.Host.hookUpAutomaticHandlers(foreign); err == nil || len(f.Trace) != 0 {
		t.Fatal("foreign Page reached native SupportAutoEvents")
	}
	f.Host.Page = foreign
	if err := f.Host.hookUpAutomaticHandlers(foreign); err == nil || len(f.Trace) != 0 {
		t.Fatal("replacing the public Page bypassed constructor-issued target")
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementColdEmptyActualDiscoveryBridge(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	f.Fields.Controls[f.Page].Occasional = nil
	f.Discovery.Steps.FullTrust = func() (bool, error) { f.Trace = append(f.Trace, "trust"); return false, nil }
	f.Discovery.Steps.IsPage = func(r *linkDesktopControlRuntime) (bool, error) {
		if r != f.Page {
			t.Fatal("Page discovery receiver changed")
		}
		f.Trace = append(f.Trace, "is-page")
		return true, nil
	}
	f.Discovery.Steps.AssertReflectionPermission = func(r *linkDesktopControlRuntime, body func() error) error {
		if r != f.Page {
			t.Fatal("reflection Assert receiver changed")
		}
		f.Trace = append(f.Trace, "assert.enter")
		err := body()
		f.Trace = append(f.Trace, "assert.exit")
		return err
	}
	tables := []*autoHookupIncrementDictionary{f.Cache,
		{Items: make(map[any]any)}, {Items: make(map[any]any)}, {Items: make(map[any]any)}}
	clear(f.Cache.Items)
	types := []*autoHookupIncrementMarker{{Value: 10}, {Value: 11}, {Value: 12}}
	typeReads := 0
	f.Host.Steps.GetType = func(r *linkDesktopControlRuntime) (any, error) {
		if r != f.Page || typeReads >= 3 {
			t.Fatal("GetType receiver/count changed")
		}
		typ := types[typeReads]
		typeReads++
		f.Statics.Fields.EventListCache = tables[typeReads]
		f.Trace = append(f.Trace, "type")
		return typ, nil
	}
	cacheReads := 0
	f.Host.Steps.HashtableItem = func(table, typ any) (any, error) {
		if table != tables[cacheReads] || typ != types[cacheReads] {
			t.Fatal("cache receiver was reread after GetType")
		}
		cacheReads++
		f.Trace = append(f.Trace, "cache.get")
		return nil, nil
	}
	f.Host.Steps.HashtableSetItem = func(table, typ, value any) error {
		if table != tables[2] || typ != types[2] || value != f.Statics.Fields.EmptyEventSingleton {
			t.Fatal("cache publication receiver/type/local changed")
		}
		f.Trace = append(f.Trace, "cache.set")
		table.(*autoHookupIncrementDictionary).Items[typ] = value
		return nil
	}
	lock := f.Statics.Fields.LockObject
	f.Host.Steps.MonitorEnter = func(value any) error {
		if value != lock {
			t.Fatal("Enter receiver changed")
		}
		f.Statics.Fields.LockObject = &autoHookupIncrementMarker{Value: 99}
		f.Trace = append(f.Trace, "enter")
		return nil
	}
	f.Host.Steps.MonitorExit = func(value any) error {
		if value != lock {
			t.Fatal("Exit did not retain captured lock")
		}
		f.Trace = append(f.Trace, "exit")
		return nil
	}
	fromMethod := &linkDesktopAddUserAutoFromMethodHost{Fields: f.Fields}
	names := []string{}
	binds := 0
	fromMethod.Steps.TypeFromHandle = func(token uint32) (any, error) { return token, nil }
	fromMethod.Steps.CreateDelegate = func(typ any, r *linkDesktopControlRuntime, name any, ignoreCase, throw bool) (any, error) {
		if r != f.Page || !ignoreCase || throw {
			t.Fatal("real3097 argument/flags changed")
		}
		if binds%2 == 0 {
			if typ != linkDesktopAddUserAutoEventHandlerType {
				t.Fatal("EventHandler was not first")
			}
			names = append(names, name.(string))
		} else if typ != linkDesktopAddUserAutoVoidMethodType {
			t.Fatal("VoidMethod fallback changed")
		}
		binds++
		return nil, nil
	}
	fromMethod.Steps.CastClass = func(_ uint32, value any) (any, error) {
		if value != nil {
			t.Fatal("unexpected synthetic delegate")
		}
		return nil, nil
	}
	f.Discovery.Steps.FromMethod = fromMethod.getDelegateInformationFromMethod
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	wantNames := []string{"Page_PreInit", "Page_PreLoad", "Page_LoadComplete", "Page_PreRenderComplete", "Page_InitComplete", "Page_SaveStateComplete", "Page_Init", "Page_Load", "Page_DataBind", "Page_PreRender", "Page_Unload", "Page_Error", "Page_AbortTransaction", "OnTransactionAbort", "Page_CommitTransaction", "OnTransactionCommit"}
	if binds != 32 || !slices.Equal(names, wantNames) || typeReads != 3 || cacheReads != 2 || tables[2].Items[types[2]] != f.Statics.Fields.EmptyEventSingleton || len(tables[3].Items) != 0 {
		t.Fatalf("names=%v binds=%d type=%d cache=%d", names, binds, typeReads, cacheReads)
	}
	autoHookupIncrementTrace(t, f.Trace, []string{"support", "type", "cache.get", "enter", "type", "cache.get", "new-dictionary", "trust", "assert.enter", "is-page", "assert.exit", "count", "type", "cache.set", "exit", "reference"})
	if f.Fields.Controls[f.Page].Occasional != nil || f.Proxy != nil {
		t.Fatal("empty discovery allocated Events or native proxy")
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementRecheckAndMonitorFinally(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	reads := 0
	f.Host.Steps.HashtableItem = func(any, any) (any, error) {
		reads++
		f.Trace = append(f.Trace, "cache.get")
		if reads == 1 {
			return nil, nil
		}
		return f.Statics.Fields.EmptyEventSingleton, nil
	}
	f.Host.Steps.NewListDictionary = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	autoHookupIncrementTrace(t, f.Trace, []string{"support", "type", "cache.get", "enter", "type", "cache.get", "exit", "reference"})

	enterFault := errors.New("SYNTHETIC enter fault")
	f = autoHookupIncrementFixture(t)
	clear(f.Cache.Items)
	f.Host.Steps.MonitorEnter = func(any) error { f.Trace = append(f.Trace, "enter"); return enterFault }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != enterFault || slices.Contains(f.Trace, "exit") {
		t.Fatalf("trace=%v err=%v", f.Trace, err)
	}

	exitFault := errors.New("SYNTHETIC exit fault")
	f = autoHookupIncrementFixture(t)
	clear(f.Cache.Items)
	f.Host.Steps.MonitorExit = func(any) error { f.Trace = append(f.Trace, "exit"); return exitFault }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != exitFault || f.Cache.Items[f.Type] != f.Statics.Fields.EmptyEventSingleton || slices.Contains(f.Trace, "reference") {
		t.Fatalf("publication was rolled back or finally ignored: trace=%v err=%v", f.Trace, err)
	}

	bodyFault := errors.New("SYNTHETIC protected cache fault")
	f = autoHookupIncrementFixture(t)
	reads = 0
	f.Host.Steps.HashtableItem = func(any, any) (any, error) {
		reads++
		if reads == 1 {
			return nil, nil
		}
		return nil, bodyFault
	}
	f.Host.Steps.MonitorExit = func(any) error { return exitFault }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != exitFault || errors.Is(err, bodyFault) {
		t.Fatal("Monitor finally did not replace earlier error", err)
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementFreshCanonicalEventsAfterProxy(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	newEvents := &autoHookupIncrementDictionary{Items: make(map[any]any)}
	newKey := &autoHookupIncrementMarker{Value: 88}
	newKeys := &autoHookupIncrementDictionary{Items: map[any]any{"Page_Load": newKey}}
	f.Host.Steps.FunctionPointer = func(handle any) (uintptr, error) {
		if handle != f.Method {
			t.Fatal("method handle changed")
		}
		f.Info.Argless = true
		f.Trace = append(f.Trace, "pointer")
		return 0, nil
	}
	f.Statics.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error {
		if proxy != f.Proxy {
			t.Fatal("proxy constructor receiver changed")
		}
		f.Trace = append(f.Trace, "object.ctor")
		f.Fields.Controls[f.Page].Occasional = &linkDesktopAddUserOccasionalFields{Events: newEvents}
		f.Statics.Fields.EventObjects = newKeys
		return nil
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	want := []string{"support", "type", "cache.get", "reference", "cast.dictionary", "keys", "enumerator", "move", "current", "cast.name", "info.item", "cast.info", "info.method", "key.item", "event.get", "handle", "pointer", "info.argless", "allocate", "object.ctor", "callback.pointer", "handler.ctor", "key.item", "event.add", "move", "is-disposable", "dispose"}
	autoHookupIncrementTrace(t, f.Trace, want)
	if len(f.Added) != 1 || f.Added[0].Table != newEvents || f.Added[0].Key != newKey || f.Added[0].Handler != f.Handler || len(f.Events.Items) != 0 || f.Proxy.Target != f.Page || f.Proxy.FunctionPointer != 0 || !f.Proxy.Argless {
		t.Fatal("fresh canonical table/key, zero pointer or late argless read changed")
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementMethodOnlyDuplicateShortCircuit(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	left := &autoHookupIncrementMarker{Value: 11}
	first := &autoHookupIncrementDelegate{Method: left, Target: f.Page}
	match := &autoHookupIncrementDelegate{Method: f.Method, Target: &autoHookupIncrementMarker{Value: 55}}
	never := &autoHookupIncrementDelegate{Method: &autoHookupIncrementMarker{Value: 44}}
	f.Events.Items[f.Key] = first
	f.Host.Steps.InvocationList = func(existing any) ([]any, error) {
		if existing != first {
			t.Fatal("existing delegate local changed")
		}
		f.Trace = append(f.Trace, "invocations")
		return []any{first, match, never}, nil
	}
	seen := []any{}
	f.Host.Steps.DelegateMethod = func(value any) (any, error) {
		seen = append(seen, value)
		f.Trace = append(f.Trace, "delegate.method")
		return value.(*autoHookupIncrementDelegate).Method, nil
	}
	f.Host.Steps.MethodEquals = func(lhs, rhs any) (bool, error) {
		if rhs != f.Method {
			t.Fatal("discovered MethodInfo RHS changed")
		}
		f.Trace = append(f.Trace, "equals")
		return lhs == rhs, nil
	}
	f.Host.Steps.MethodHandle = nil
	f.Host.Steps.FunctionPointer = nil
	f.Host.Steps.EventAdd = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []any{first, match}) || f.Proxy != nil || len(f.Added) != 0 || slices.Contains(f.Trace, "handle") {
		t.Fatalf("method-only duplicate check changed: seen=%v trace=%v", seen, f.Trace)
	}
	if !slices.Equal(f.Trace[len(f.Trace)-3:], []string{"move", "is-disposable", "dispose"}) {
		t.Fatal("duplicate branch skipped loop continuation/finally", f.Trace)
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementEnumeratorAcquisitionAndFinally(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	acquireFault := errors.New("SYNTHETIC enumeration acquisition fault")
	f.Host.Steps.GetEnumerator = func(any) (any, error) { f.Trace = append(f.Trace, "enumerator"); return nil, acquireFault }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != acquireFault || slices.Contains(f.Trace, "is-disposable") {
		t.Fatal("acquisition failure incorrectly entered finally", f.Trace, err)
	}

	f = autoHookupIncrementFixture(t)
	f.Host.Steps.GetEnumerator = func(any) (any, error) { return nil, nil }
	f.Host.Steps.IsDisposable = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "IEnumerator.MoveNext") || slices.Contains(f.Trace, "dispose") {
		t.Fatal("null enumerator isinst/MoveNext changed", f.Trace, err)
	}

	f = autoHookupIncrementFixture(t)
	f.Host.Steps.Current = func(any) (any, error) { f.Trace = append(f.Trace, "current"); return &autoHookupIncrementMarker{}, nil }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "InvalidCastException") || len(f.Added) != 0 {
		t.Fatal("Current castclass failure changed", f.Trace, err)
	}
	if !slices.Equal(f.Trace[len(f.Trace)-2:], []string{"is-disposable", "dispose"}) {
		t.Fatal("loop cast failure skipped finally", f.Trace)
	}

	f = autoHookupIncrementFixture(t)
	f.Methods.Names = nil
	f.Host.Steps.IsDisposable = func(any) (any, error) { f.Trace = append(f.Trace, "is-disposable"); return nil, nil }
	f.Host.Steps.Dispose = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil || slices.Contains(f.Trace, "dispose") {
		t.Fatal("non-IDisposable enumerator incorrectly used castclass/Dispose", f.Trace, err)
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementPartialSubscriptionAndDisposeReplacement(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	f.Methods.Names = []any{"Page_Load", "Page_Init"}
	f.Methods.Items["Page_Init"] = nil
	disposeFault := errors.New("SYNTHETIC dispose fault")
	f.Host.Steps.Dispose = func(value any) error {
		if value != f.Enum {
			t.Fatal("finally receiver changed")
		}
		f.Trace = append(f.Trace, "dispose")
		return disposeFault
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != disposeFault {
		t.Fatal("Dispose did not replace second Info null failure", err)
	}
	if len(f.Added) != 1 || f.Events.Items[f.Key] != f.Handler || f.Proxy == nil || f.Enum.Index != 1 {
		t.Fatal("successful first subscription was rolled back or traversal continued", f.Trace)
	}
	if !slices.Equal(f.Trace[len(f.Trace)-2:], []string{"is-disposable", "dispose"}) {
		t.Fatal("partial-effect failure skipped cleanup", f.Trace)
	}
}

func TestLinkDesktopAddUserAutoHookupIncrementPendingAndLateNullBoundaries(t *testing.T) {
	f := autoHookupIncrementFixture(t)
	foreignCalls := 0
	foreignHost := &linkDesktopAddUserAutoStaticProxyHost{
		Fields: f.Statics.Fields,
		Steps: linkDesktopAddUserAutoStaticProxySteps{
			CallbackFunctionPointer: func() (uintptr, error) { foreignCalls++; return 0x5678, nil },
			NewEventHandler: func(proxy *linkDesktopAddUserCalliProxy, pointer uintptr) (any, error) {
				foreignCalls++
				return &autoHookupIncrementHandler{Proxy: proxy}, nil
			},
		},
	}
	originalConstructor := f.Statics.Steps.ObjectConstructor
	f.Statics.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error {
		if err := originalConstructor(proxy); err != nil {
			return err
		}
		f.Host.Statics = foreignHost
		return nil
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); !errors.Is(err, errLinkDesktopStateObjectPending) || foreignCalls != 0 || f.Handler != nil || len(f.Added) != 0 || f.Proxy == nil || f.Proxy.Target != f.Page || f.Proxy.FunctionPointer != 0x1234 || !slices.Equal(f.Trace[len(f.Trace)-2:], []string{"is-disposable", "dispose"}) {
		t.Fatal("replaced proxy host ran foreign handler providers or lost constructor/finally effects", err, foreignCalls, f.Trace)
	}

	f = autoHookupIncrementFixture(t)
	f.Host.Steps.SupportAutoEvents = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || len(f.Trace) != 0 {
		t.Fatal("missing SupportAutoEvents silently defaulted true", err)
	}

	f = autoHookupIncrementFixture(t)
	f.Host.Steps.CastClass = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "castclass provider") || slices.Contains(f.Trace, "enumerator") {
		t.Fatal("missing cast provider was fabricated", f.Trace, err)
	}

	f = autoHookupIncrementFixture(t)
	f.Statics.Fields.EventListCache = nil
	f.Host.Steps.GetType = func(*linkDesktopControlRuntime) (any, error) {
		f.Trace = append(f.Trace, "type")
		f.Statics.Fields.EventListCache = f.Cache
		return f.Type, nil
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "Hashtable.get_Item") || slices.Contains(f.Trace, "cache.get") {
		t.Fatal("GetType side effect rescued the already captured null Hashtable", f.Trace, err)
	}
	autoHookupIncrementTrace(t, f.Trace, []string{"support", "type"})

	f = autoHookupIncrementFixture(t)
	old := &linkDesktopAddUserOccasionalFields{}
	f.Fields.Controls[f.Page].Occasional = old
	f.Fields.Steps.NewEvents = func() (any, error) {
		f.Trace = append(f.Trace, "new-events")
		f.Fields.Controls[f.Page].Occasional = &linkDesktopAddUserOccasionalFields{}
		return f.Events, nil
	}
	keyFault := errors.New("SYNTHETIC event-key RHS fault")
	f.Host.Steps.InfoMethod = func(any) (any, error) { f.Trace = append(f.Trace, "info.method"); return nil, nil }
	item := f.Host.Steps.DictionaryItem
	f.Host.Steps.DictionaryItem = func(dictionary, name any) (any, error) {
		if dictionary == f.Keys {
			f.Trace = append(f.Trace, "key.item")
			return nil, keyFault
		}
		return item(dictionary, name)
	}
	f.Host.Steps.EventItem = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != keyFault || old.Events != f.Events || f.Fields.Controls[f.Page].Occasional.Events != nil || slices.Contains(f.Trace, "handle") {
		t.Fatal("canonical Events partial store or late EventItem/MethodHandle null boundary changed", f.Trace, err)
	}

	f = autoHookupIncrementFixture(t)
	f.Events.Items[f.Key] = &autoHookupIncrementDelegate{Method: f.Method}
	f.Host.Steps.InvocationList = func(any) ([]any, error) { return nil, nil }
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "Delegate[].Length") || f.Proxy != nil {
		t.Fatal("null invocation array was replaced with empty", f.Trace, err)
	}

	f = autoHookupIncrementFixture(t)
	f.Host.Steps.FunctionPointer = nil
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "GetFunctionPointer provider") || f.Proxy != nil || len(f.Added) != 0 {
		t.Fatal("missing native pointer became a Page_Load callback", f.Trace, err)
	}
	if !slices.Equal(f.Trace[len(f.Trace)-2:], []string{"is-disposable", "dispose"}) {
		t.Fatal(fmt.Sprint("pending native provider skipped finally: ", f.Trace))
	}

	f = autoHookupIncrementFixture(t)
	list := newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{ReferenceEqual: func(left, right any) (bool, error) { return left == right, nil }})
	f.Fields.Controls[f.Page].Occasional.Events = list
	f.Host.Steps.EventItem, f.Host.Steps.EventAdd = nil, nil
	if err := bindLinkDesktopAddUserAutoHookupEventTable(f.Host); err != nil {
		t.Fatal(err)
	}
	if err := bindLinkDesktopAddUserAutoHookupEventTable(f.Host); err == nil {
		t.Fatal("repeated binding replaced canonical table slots")
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err != nil {
		t.Fatal(err)
	}
	if list.Head == nil || list.Head.Key != f.Key || list.Head.Handler != f.Handler || list.Head.Next != nil || f.Fields.Controls[f.Page].Occasional.Events != list || f.Fields.Steps.NewEvents != nil {
		t.Fatal("linked original table was replaced by a shadow table/constructor")
	}

	f = autoHookupIncrementFixture(t)
	existing := &autoHookupIncrementDelegate{Method: &autoHookupIncrementMarker{Value: 77}, Target: f.Page}
	list = newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{ReferenceEqual: func(left, right any) (bool, error) { return left == right, nil }})
	list.Head = newLinkDesktopEventHandlerEntry(f.Key, existing, nil)
	f.Fields.Controls[f.Page].Occasional.Events = list
	f.Host.Steps.EventItem, f.Host.Steps.EventAdd = nil, nil
	if err := bindLinkDesktopAddUserAutoHookupEventTable(f.Host); err != nil {
		t.Fatal(err)
	}
	if err := f.Host.hookUpAutomaticHandlers(f.Page); err == nil || !strings.Contains(err.Error(), "Delegate.Combine") || list.Head.Handler != existing || f.Proxy == nil {
		t.Fatal("missing actual Combine was fabricated or earlier proxy effects rolled back", err)
	}
}
