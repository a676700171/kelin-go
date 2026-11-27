package httpapp

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// All objects, tables, strings, static/ldftn/CalliHelper and delegate providers
// here are SYNTHETIC. These tests do not qualify CLR/native/full-Page execution.
type autoStaticProxyIncrementMarker struct{ ID int }
type autoStaticProxyIncrementTable struct {
	ID      int
	Entries map[string]any
}
type autoStaticProxyIncrementLiteral struct {
	Token uint32
	Text  legacy.Text
}
type autoStaticProxyIncrementHandler struct {
	ID      int
	Target  *linkDesktopAddUserCalliProxy
	Pointer uintptr
	Invoke  func(sender, args any) error
}
type autoStaticProxyIncrementSpec struct {
	Name    string
	Literal uint32
	Field   uint32
}

func autoStaticProxyIncrementSpecs() []autoStaticProxyIncrementSpec {
	return []autoStaticProxyIncrementSpec{
		{"Page_PreInit", 0x70038F21, 0x04002264},
		{"Page_Init", 0x70038F3B, 0x0400219A},
		{"Page_InitComplete", 0x70038F4F, 0x04002265},
		{"Page_Load", 0x70038F73, 0x0400219B},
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
}

func autoStaticProxyIncrementFixture(t *testing.T) (*linkDesktopAddUserAutoStaticProxyHost, *autoStaticProxyIncrementTable, []*autoStaticProxyIncrementMarker, map[uint32]any, *[]string) {
	t.Helper()
	h := &linkDesktopAddUserAutoStaticProxyHost{Fields: &linkDesktopAddUserTemplateStaticFields{}}
	objects := []*autoStaticProxyIncrementMarker{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}, {ID: 5}}
	cache := &autoStaticProxyIncrementTable{ID: 20}
	dictionary := &autoStaticProxyIncrementTable{ID: 21, Entries: map[string]any{}}
	specs := autoStaticProxyIncrementSpecs()
	external := map[uint32]any{}
	for i, spec := range specs[:11] {
		external[spec.Field] = &autoStaticProxyIncrementMarker{ID: 100 + i}
	}
	var trace []string
	objectsRead, literalsRead := 0, 0
	h.Steps.NewObject = func() (any, error) {
		if objectsRead >= len(objects) {
			t.Fatal("extra Object construction")
		}
		trace = append(trace, "object"+strconv.Itoa(objectsRead+1))
		if objectsRead == 0 && h.Fields.LockObject != nil || objectsRead == 1 && (h.Fields.LockObject != objects[0] || h.Fields.EventListCache != cache) || objectsRead == 2 && h.Fields.EmptyEventSingleton != objects[1] || objectsRead == 3 && h.Fields.EventCommitTransaction != objects[2] || objectsRead == 4 && h.Fields.EventAbortTransaction != objects[3] {
			t.Fatal("earlier static stores did not precede the next construction")
		}
		value := objects[objectsRead]
		objectsRead++
		return value, nil
	}
	h.Steps.NewHashtable = func() (any, error) {
		trace = append(trace, "cache")
		if objectsRead != 1 || h.Fields.LockObject != objects[0] || h.Fields.EventListCache != nil {
			t.Fatal("Hashtable default ctor/store order changed")
		}
		return cache, nil
	}
	h.Steps.NewHashtableCapacity = func(capacity int32) (any, error) {
		trace = append(trace, "capacity16")
		if capacity != 16 || objectsRead != 5 || h.Fields.EventError != objects[4] || h.Fields.EventObjects != nil {
			t.Fatal("Hashtable capacity ctor/store order changed")
		}
		return dictionary, nil
	}
	h.Steps.StringLiteral = func(token uint32, text legacy.Text) (any, error) {
		if literalsRead >= len(specs) || token != specs[literalsRead].Literal || text.String() != specs[literalsRead].Name {
			t.Fatal("exact event-name literal/token/order changed")
		}
		trace = append(trace, "literal:"+text.String())
		literalsRead++
		return &autoStaticProxyIncrementLiteral{Token: token, Text: slices.Clone(text)}, nil
	}
	h.Steps.ReadExternalStatic = func(token uint32) (any, error) {
		value, ok := external[token]
		if !ok {
			t.Fatal("own Template event or unrelated field sent to external provider")
		}
		for _, spec := range specs[:11] {
			if spec.Field == token {
				trace = append(trace, "external:"+spec.Name)
				break
			}
		}
		return value, nil
	}
	h.Steps.DictionaryAdd = func(value, key, event any) error {
		table := value.(*autoStaticProxyIncrementTable)
		literal := key.(*autoStaticProxyIncrementLiteral)
		name := literal.Text.String()
		trace = append(trace, "add:"+name)
		if _, exists := table.Entries[name]; exists {
			t.Fatal("Add was replaced with overwrite or duplicate event names")
		}
		table.Entries[name] = event
		return nil
	}
	return h, dictionary, objects, external, &trace
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementExactStaticSequence(t *testing.T) {
	h, dictionary, objects, external, trace := autoStaticProxyIncrementFixture(t)
	if err := h.templateStaticConstructor(); err != nil {
		t.Fatal(err)
	}
	want := []string{"object1", "cache", "object2", "object3", "object4", "object5", "capacity16"}
	for i, spec := range autoStaticProxyIncrementSpecs() {
		want = append(want, "literal:"+spec.Name)
		if i < 11 {
			want = append(want, "external:"+spec.Name)
		}
		want = append(want, "add:"+spec.Name)
	}
	if !slices.Equal(*trace, want) || len(dictionary.Entries) != 16 || h.Fields.LockObject != objects[0] || h.Fields.EmptyEventSingleton != objects[1] || h.Fields.EventCommitTransaction != objects[2] || h.Fields.EventAbortTransaction != objects[3] || h.Fields.EventError != objects[4] {
		t.Fatalf("exact cctor allocation/Add/store sequence differs: %v", *trace)
	}
	for _, spec := range autoStaticProxyIncrementSpecs()[:11] {
		if dictionary.Entries[spec.Name] != external[spec.Field] {
			t.Fatal("external event identity copied or replaced", spec.Name)
		}
	}
	if dictionary.Entries["Page_Error"] != objects[4] || dictionary.Entries["Page_AbortTransaction"] != objects[3] || dictionary.Entries["OnTransactionAbort"] != objects[3] || dictionary.Entries["Page_CommitTransaction"] != objects[2] || dictionary.Entries["OnTransactionCommit"] != objects[2] {
		t.Fatal("transaction aliases did not share the actual own static field values")
	}
	core := &linkDesktopAddUserCoreLoadHost{Steps: linkDesktopAddUserCoreLoadSteps{EventLoad: h.controlEventLoad}}
	key, err := core.eventLoad()
	if err != nil || key != dictionary.Entries["Page_Load"] || key != external[0x0400219B] {
		t.Fatal("core Load and automatic Page_Load import different static identities", err)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementRetainedDictionaryAndFreshStaticReads(t *testing.T) {
	h, dictionary, objects, _, _ := autoStaticProxyIncrementFixture(t)
	held := any(dictionary)
	baseLiteral, baseExternal, baseAdd := h.Steps.StringLiteral, h.Steps.ReadExternalStatic, h.Steps.DictionaryAdd
	sequence, additions := 30, 0
	newTable := func() *autoStaticProxyIncrementTable {
		sequence++
		return &autoStaticProxyIncrementTable{ID: sequence, Entries: map[string]any{}}
	}
	h.Steps.StringLiteral = func(token uint32, text legacy.Text) (any, error) {
		value, err := baseLiteral(token, text)
		h.Fields.EventObjects = newTable()
		return value, err
	}
	h.Steps.ReadExternalStatic = func(token uint32) (any, error) {
		value, err := baseExternal(token)
		h.Fields.EventObjects = newTable()
		return value, err
	}
	abortAfter, commitAfter := &autoStaticProxyIncrementMarker{ID: 90}, &autoStaticProxyIncrementMarker{ID: 91}
	h.Steps.DictionaryAdd = func(table, key, value any) error {
		if table != held {
			t.Fatal("dictionary receiver reloaded after literal/external static evaluation")
		}
		name := key.(*autoStaticProxyIncrementLiteral).Text.String()
		if name == "Page_AbortTransaction" && value != objects[3] || name == "OnTransactionAbort" && value != abortAfter || name == "Page_CommitTransaction" && value != objects[2] || name == "OnTransactionCommit" && value != commitAfter {
			t.Fatal("own transaction field was cached instead of freshly read", name)
		}
		if err := baseAdd(table, key, value); err != nil {
			return err
		}
		if name == "Page_AbortTransaction" {
			h.Fields.EventAbortTransaction = abortAfter
		}
		if name == "Page_CommitTransaction" {
			h.Fields.EventCommitTransaction = commitAfter
		}
		h.Fields.EventObjects = newTable()
		held = h.Fields.EventObjects
		additions++
		return nil
	}
	if err := h.templateStaticConstructor(); err != nil || additions != 16 || len(dictionary.Entries) != 1 || h.Fields.EventObjects != held {
		t.Fatalf("fresh static/captured dictionary flow differs: additions=%d err=%v", additions, err)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementStaticFailureKeepsPartialState(t *testing.T) {
	h, _, objects, _, _ := autoStaticProxyIncrementFixture(t)
	boom := errors.New("SYNTHETIC Object construction failure")
	newObject := h.Steps.NewObject
	calls := 0
	h.Steps.NewObject = func() (any, error) {
		calls++
		if calls == 3 {
			return nil, boom
		}
		return newObject()
	}
	if err := h.templateStaticConstructor(); err != boom || calls != 3 || h.Fields.LockObject != objects[0] || h.Fields.EventListCache == nil || h.Fields.EmptyEventSingleton != objects[1] || h.Fields.EventCommitTransaction != nil || h.Fields.EventAbortTransaction != nil || h.Fields.EventError != nil || h.Fields.EventObjects != nil {
		t.Fatal("failed construction committed later stores or rolled back earlier stores", err)
	}

	capacityHost, _, capacityObjects, _, _ := autoStaticProxyIncrementFixture(t)
	capacityHost.Steps.NewHashtableCapacity = func(int32) (any, error) { return nil, boom }
	if err := capacityHost.templateStaticConstructor(); err != boom || capacityHost.Fields.EventError != capacityObjects[4] || capacityHost.Fields.EventListCache == nil || capacityHost.Fields.EventObjects != nil {
		t.Fatal("capacity constructor failure rewound preceding static stores", err)
	}

	addHost, addTable, addObjects, _, trace := autoStaticProxyIncrementFixture(t)
	baseAdd := addHost.Steps.DictionaryAdd
	addHost.Steps.DictionaryAdd = func(table, key, value any) error {
		if err := baseAdd(table, key, value); err != nil {
			return err
		}
		if key.(*autoStaticProxyIncrementLiteral).Text.String() == "Page_Load" {
			addHost.Fields.EventAbortTransaction = addObjects[0]
			return boom
		}
		return nil
	}
	if err := addHost.templateStaticConstructor(); err != boom || len(addTable.Entries) != 4 || addHost.Fields.EventAbortTransaction != addObjects[0] || (*trace)[len(*trace)-1] != "add:Page_Load" {
		t.Fatal("failing Add effects were rolled back or later event names ran", err)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementStaticPendingAndNilCallOrder(t *testing.T) {
	h := &linkDesktopAddUserAutoStaticProxyHost{Fields: &linkDesktopAddUserTemplateStaticFields{}}
	if err := h.templateStaticConstructor(); err == nil || !strings.Contains(err.Error(), "Object newobj") || h.Fields.LockObject != nil {
		t.Fatal("missing native Object provider silently manufactured a value", err)
	}
	h.Steps.NewObject = func() (any, error) { return &autoStaticProxyIncrementMarker{ID: 1}, nil }
	if err := h.templateStaticConstructor(); err == nil || !strings.Contains(err.Error(), "Hashtable newobj") || h.Fields.LockObject == nil || h.Fields.EventListCache != nil {
		t.Fatal("missing Hashtable provider rolled back preceding store", err)
	}

	nilHost, _, _, _, trace := autoStaticProxyIncrementFixture(t)
	nilHost.Steps.NewHashtableCapacity = func(int32) (any, error) { return (*autoStaticProxyIncrementTable)(nil), nil }
	nilHost.Steps.DictionaryAdd = func(any, any, any) error { t.Fatal("null dictionary callvirt reached provider"); return nil }
	if err := nilHost.templateStaticConstructor(); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || (*trace)[len(*trace)-2] != "literal:Page_PreInit" || (*trace)[len(*trace)-1] != "external:Page_PreInit" {
		t.Fatal("null dictionary failed before evaluating key/event operands", err)
	}

	missingHost, _, _, _, missingTrace := autoStaticProxyIncrementFixture(t)
	missingHost.Steps.DictionaryAdd = nil
	if err := missingHost.templateStaticConstructor(); err == nil || !strings.Contains(err.Error(), "IDictionary.Add") || missingHost.Fields.EventObjects == nil || (*missingTrace)[len(*missingTrace)-1] != "external:Page_PreInit" {
		t.Fatal("missing virtual Add silently assigned or ran before operands", err)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementProxyConstructorAndFreshHandlers(t *testing.T) {
	h := &linkDesktopAddUserAutoStaticProxyHost{}
	target := &autoStaticProxyIncrementMarker{ID: 200}
	var allocated *linkDesktopAddUserCalliProxy
	var trace []string
	h.Steps.AllocateProxy = func() (*linkDesktopAddUserCalliProxy, error) {
		trace = append(trace, "allocate")
		allocated = &linkDesktopAddUserCalliProxy{}
		return allocated, nil
	}
	h.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error {
		trace = append(trace, "base")
		if proxy != allocated || proxy.Argless || proxy.Target != nil || proxy.FunctionPointer != 0 {
			t.Fatal("proxy fields stored before Object.ctor")
		}
		return nil
	}
	proxy, err := h.newProxy(target, 0xBEEF, true)
	if err != nil || proxy != allocated || proxy.Target != target || proxy.FunctionPointer != 0xBEEF || !proxy.Argless || !slices.Equal(trace, []string{"allocate", "base"}) {
		t.Fatal("proxy constructor target/pointer/argless/store order differs", err)
	}
	pointers, handlers := 0, 0
	h.Steps.CallbackFunctionPointer = func() (uintptr, error) {
		trace = append(trace, "ldftn")
		pointers++
		proxy.Target = nil
		return 0xCBAC, nil
	}
	h.Steps.NewEventHandler = func(actual *linkDesktopAddUserCalliProxy, pointer uintptr) (any, error) {
		trace = append(trace, "handler")
		handlers++
		if actual != proxy || pointer != 0xCBAC || pointer == proxy.FunctionPointer {
			t.Fatal("delegate targets Page_Load/stored target instead of proxy.Callback")
		}
		return &autoStaticProxyIncrementHandler{ID: handlers, Target: actual, Pointer: pointer}, nil
	}
	first, err := h.proxyHandler(proxy)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.proxyHandler(proxy)
	if err != nil || first == second || pointers != 2 || handlers != 2 || !slices.Equal(trace, []string{"allocate", "base", "ldftn", "handler", "ldftn", "handler"}) {
		t.Fatal("get_Handler cached the handler/pointer or changed construction order", err)
	}
	var typedNull *autoStaticProxyIncrementMarker
	nullTarget, err := h.newProxy(typedNull, 0, false)
	if err != nil || nullTarget.Target != typedNull || nullTarget.FunctionPointer != 0 || nullTarget.Argless {
		t.Fatal("proxy constructor invented target/null/pointer validation", err)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementProxyErrorsAndNilReceiverOrder(t *testing.T) {
	boom := errors.New("SYNTHETIC proxy provider failure")
	h := &linkDesktopAddUserAutoStaticProxyHost{}
	if proxy, err := h.newProxy(nil, 0, true); proxy != nil || err == nil || !strings.Contains(err.Error(), "allocation") {
		t.Fatal("missing allocation provider became a Go default", err)
	}
	h.Steps.AllocateProxy = func() (*linkDesktopAddUserCalliProxy, error) { return nil, boom }
	h.Steps.ObjectConstructor = func(*linkDesktopAddUserCalliProxy) error { t.Fatal("base after failed allocation"); return nil }
	if proxy, err := h.newProxy(nil, 0, true); proxy != nil || err != boom {
		t.Fatal("allocation failure changed", err)
	}
	allocated := &linkDesktopAddUserCalliProxy{}
	partial := &autoStaticProxyIncrementMarker{ID: 210}
	h.Steps.AllocateProxy = func() (*linkDesktopAddUserCalliProxy, error) { return allocated, nil }
	h.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error { proxy.Target = partial; return boom }
	if proxy, err := h.newProxy(nil, 9, true); proxy != nil || err != boom || allocated.Target != partial || allocated.Argless || allocated.FunctionPointer != 0 {
		t.Fatal("failed base call exposed a completed newobj or rolled back earlier effect", err)
	}
	baseCalls := 0
	h.Steps.ObjectConstructor = func(proxy *linkDesktopAddUserCalliProxy) error {
		baseCalls++
		if proxy != nil {
			t.Fatal("wrong null receiver")
		}
		return boom
	}
	if err := h.proxyConstructor(nil, nil, 0, true); err != boom || baseCalls != 1 {
		t.Fatal("null proxy failed before the source base-call position", err)
	}
	h.Steps.ObjectConstructor = func(*linkDesktopAddUserCalliProxy) error { baseCalls++; return nil }
	if err := h.proxyConstructor(nil, nil, 0, true); err == nil || !strings.Contains(err.Error(), "_argless stfld") || baseCalls != 2 {
		t.Fatal("null proxy did not fail at first instance store", err)
	}
	var trace []string
	h.Steps.CallbackFunctionPointer = func() (uintptr, error) { trace = append(trace, "ldftn"); return 8, nil }
	h.Steps.NewEventHandler = func(proxy *linkDesktopAddUserCalliProxy, pointer uintptr) (any, error) {
		trace = append(trace, "new")
		if proxy != nil || pointer != 8 {
			t.Fatal("nil target/pointer changed before native delegate ctor")
		}
		return nil, boom
	}
	if value, err := h.proxyHandler(nil); value != nil || err != boom || !slices.Equal(trace, []string{"ldftn", "new"}) {
		t.Fatal("nil getter receiver was rejected before source ldftn/newobj", err)
	}
	h.Steps.CallbackFunctionPointer = func() (uintptr, error) { return 0, boom }
	h.Steps.NewEventHandler = func(*linkDesktopAddUserCalliProxy, uintptr) (any, error) {
		t.Fatal("newobj after failed ldftn")
		return nil, nil
	}
	if value, err := h.proxyHandler(allocated); value != nil || err != boom {
		t.Fatal("ldftn failure changed", err)
	}
}

func autoStaticProxyIncrementPanic(call func()) (caught any) {
	defer func() { caught = recover() }()
	call()
	return nil
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementCallbackBranchesAndErrors(t *testing.T) {
	h := &linkDesktopAddUserAutoStaticProxyHost{}
	target := &autoStaticProxyIncrementMarker{ID: 220}
	sender, args := &autoStaticProxyIncrementMarker{ID: 221}, &autoStaticProxyIncrementMarker{ID: 222}
	proxy := &linkDesktopAddUserCalliProxy{Argless: true, Target: target, FunctionPointer: ^uintptr(0)}
	boom := errors.New("SYNTHETIC CalliHelper error")
	arglessCalls, eventCalls := 0, 0
	h.Steps.ArglessFunctionCaller = func(pointer uintptr, actual any) error {
		arglessCalls++
		proxy.Argless, proxy.FunctionPointer, proxy.Target = false, 0, nil
		if pointer != ^uintptr(0) || actual != target {
			t.Fatal("argless helper input pointer/target changed")
		}
		return boom
	}
	h.Steps.EventArgFunctionCaller = func(uintptr, any, any, any) error { t.Fatal("both Callback branches ran"); return nil }
	if err := h.proxyCallback(proxy, sender, args); err != boom || arglessCalls != 1 || eventCalls != 0 {
		t.Fatal("argless helper exception changed or late flag mutation selected another branch", err)
	}
	var typedNull *autoStaticProxyIncrementMarker
	proxy.Target = typedNull
	h.Steps.EventArgFunctionCaller = func(pointer uintptr, actual, gotSender, gotArgs any) error {
		eventCalls++
		proxy.Target, proxy.FunctionPointer = target, 15
		if pointer != 0 || actual != typedNull || gotSender != sender || gotArgs != args {
			t.Fatal("event helper input pointer/target/sender/args changed")
		}
		return boom
	}
	h.Steps.ArglessFunctionCaller = func(uintptr, any) error { t.Fatal("false branch called argless helper"); return nil }
	if err := h.proxyCallback(proxy, sender, args); err != boom || eventCalls != 1 {
		t.Fatal("event helper error changed or target/pointer zero was rejected", err)
	}
	h.Steps.EventArgFunctionCaller = func(uintptr, any, any, any) error { panic(boom) }
	if caught := autoStaticProxyIncrementPanic(func() { _ = h.proxyCallback(proxy, sender, args) }); caught != boom {
		t.Fatal("Callback swallowed or rewrote helper panic", caught)
	}
}

func TestLinkDesktopAddUserAutoStaticProxyIncrementCallbackPendingAndDelegateInvoke(t *testing.T) {
	h := &linkDesktopAddUserAutoStaticProxyHost{}
	if err := h.proxyCallback(nil, nil, nil); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || !strings.Contains(err.Error(), "_argless ldfld") {
		t.Fatal("null Callback receiver failed at provider instead of first field read", err)
	}
	proxy := &linkDesktopAddUserCalliProxy{}
	h.Steps.ArglessFunctionCaller = func(uintptr, any) error { t.Fatal("false branch used alternate provider"); return nil }
	if err := h.proxyCallback(proxy, nil, nil); err == nil || !strings.Contains(err.Error(), "EventArgFunctionCaller") {
		t.Fatal("missing event helper was manufactured or substituted", err)
	}
	proxy.Argless = true
	h.Steps.ArglessFunctionCaller = nil
	h.Steps.EventArgFunctionCaller = func(uintptr, any, any, any) error { t.Fatal("true branch used alternate provider"); return nil }
	if err := h.proxyCallback(proxy, nil, nil); err == nil || !strings.Contains(err.Error(), "ArglessFunctionCaller") {
		t.Fatal("missing argless helper was manufactured or substituted", err)
	}

	auto, staticTable, _, external, _ := autoStaticProxyIncrementFixture(t)
	core, control, loadKey := linkDesktopCoreLoadIncrementFixture(t)
	external[0x0400219B] = loadKey
	if err := auto.templateStaticConstructor(); err != nil || staticTable.Entries["Page_Load"] != loadKey {
		t.Fatal("same external Control.EventLoad identity was not imported", err)
	}
	core.Steps.EventLoad = auto.controlEventLoad
	auto.Steps.AllocateProxy = func() (*linkDesktopAddUserCalliProxy, error) { return &linkDesktopAddUserCalliProxy{}, nil }
	auto.Steps.ObjectConstructor = func(*linkDesktopAddUserCalliProxy) error { return nil }
	pageProxy, err := auto.newProxy(control, 0xFACE, false)
	if err != nil {
		t.Fatal(err)
	}
	auto.Steps.CallbackFunctionPointer = func() (uintptr, error) { return 0xCBAC, nil }
	auto.Steps.NewEventHandler = func(target *linkDesktopAddUserCalliProxy, pointer uintptr) (any, error) {
		if target != pageProxy || pointer != 0xCBAC {
			t.Fatal("handler ctor was bypassed for a direct Page_Load target")
		}
		return &autoStaticProxyIncrementHandler{ID: 1, Target: target, Pointer: pointer, Invoke: func(sender, args any) error {
			return auto.proxyCallback(target, sender, args)
		}}, nil
	}
	args := &autoStaticProxyIncrementMarker{ID: 230}
	helpers := 0
	auto.Steps.EventArgFunctionCaller = func(pointer uintptr, target, sender, value any) error {
		helpers++
		if pointer != 0xFACE || target != control || sender != control || value != args {
			t.Fatal("core Invoke -> proxy Callback -> helper changed same receiver/arguments")
		}
		return nil
	}
	handler, err := auto.proxyHandler(pageProxy)
	if err != nil {
		t.Fatal(err)
	}
	core.Steps.IsEventHandler = func(value any) (any, error) {
		if typed, ok := value.(*autoStaticProxyIncrementHandler); ok && typed != nil {
			return typed, nil
		}
		return nil, nil
	}
	core.Steps.InvokeEventHandler = func(value any, sender *linkDesktopControlRuntime, args any) error {
		return value.(*autoStaticProxyIncrementHandler).Invoke(sender, args)
	}
	if err := core.addLoad(control, handler); err != nil {
		t.Fatal(err)
	}
	if err := core.onLoad(control, args); err != nil || helpers != 1 || core.Fields.Controls[control].Occasional.Events == nil || pageProxy.Target != control {
		t.Fatal("canonical core event table did not invoke the newly constructed proxy handler", err)
	}
}
