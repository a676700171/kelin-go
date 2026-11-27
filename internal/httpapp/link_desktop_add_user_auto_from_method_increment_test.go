package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type autoFromMethodIncrementType struct{ Token uint32 }
type autoFromMethodIncrementMethod struct{ Marker int }
type autoFromMethodIncrementDelegate struct {
	Token  uint32
	Method *autoFromMethodIncrementMethod
}
type autoFromMethodIncrementInfo struct {
	Method  any
	Argless bool
}
type autoFromMethodIncrementTable struct{ Items map[any]any }
type autoFromMethodIncrementFixtureState struct {
	Host     *linkDesktopAddUserAutoFromMethodHost
	Receiver *linkDesktopControlRuntime
	Name     any
	Table    *autoFromMethodIncrementTable
	Trace    []string
	Event    any
	Void     any
}

// Every Type/delegate/cast/MethodInfo/Info-ctor/dictionary operation below is
// SYNTHETIC. The fixture neither binds nor invokes a real Page_Load method.
func autoFromMethodIncrementFixture(t *testing.T) *autoFromMethodIncrementFixtureState {
	t.Helper()
	_, fields, receiver := linkDesktopSharedFieldsFirstFixture(t)
	f := &autoFromMethodIncrementFixtureState{
		Receiver: receiver,
		Name:     &autoFromMethodIncrementMethod{Marker: 11},
		Table:    &autoFromMethodIncrementTable{Items: make(map[any]any)},
		Event:    &autoFromMethodIncrementDelegate{Token: linkDesktopAddUserAutoEventHandlerType, Method: &autoFromMethodIncrementMethod{Marker: 21}},
		Void:     &autoFromMethodIncrementDelegate{Token: linkDesktopAddUserAutoVoidMethodType, Method: &autoFromMethodIncrementMethod{Marker: 31}},
	}
	f.Host = &linkDesktopAddUserAutoFromMethodHost{Fields: fields}
	f.Host.Steps.TypeFromHandle = func(token uint32) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("type:%08X", token))
		if token != linkDesktopAddUserAutoEventHandlerType && token != linkDesktopAddUserAutoVoidMethodType {
			t.Fatal("wrong original delegate type token", token)
		}
		return &autoFromMethodIncrementType{Token: token}, nil
	}
	f.Host.Steps.CreateDelegate = func(typ any, actual *linkDesktopControlRuntime, name any, ignoreCase, throwOnBindFailure bool) (any, error) {
		token := typ.(*autoFromMethodIncrementType).Token
		f.Trace = append(f.Trace, fmt.Sprintf("bind:%08X", token))
		if actual != f.Receiver || name != f.Name || !ignoreCase || throwOnBindFailure {
			t.Fatal("CreateDelegate argument identity/true-false flags changed")
		}
		if token == linkDesktopAddUserAutoEventHandlerType {
			return f.Event, nil
		}
		return f.Void, nil
	}
	f.Host.Steps.CastClass = func(token uint32, value any) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("cast:%08X", token))
		if linkDesktopControlStateNull(value) {
			return nil, nil
		}
		delegate, ok := value.(*autoFromMethodIncrementDelegate)
		if !ok || delegate.Token != token {
			return nil, linkDesktopStateFailure("InvalidCastException", "SYNTHETIC exact delegate castclass")
		}
		return delegate, nil
	}
	f.Host.Steps.DelegateMethod = func(value any) (any, error) {
		f.Trace = append(f.Trace, "method")
		return value.(*autoFromMethodIncrementDelegate).Method, nil
	}
	f.Host.Steps.NewEventMethodInfo = func(method any, argless bool) (any, error) {
		f.Trace = append(f.Trace, fmt.Sprintf("info:%t", argless))
		return &autoFromMethodIncrementInfo{Method: method, Argless: argless}, nil
	}
	f.Host.Steps.DictionarySetItem = func(dictionary, name, info any) error {
		f.Trace = append(f.Trace, "set")
		if dictionary != f.Table || name != f.Name {
			t.Fatal("original dictionary/name argument replaced")
		}
		f.Table.Items[name] = info
		return nil
	}
	return f
}

func TestLinkDesktopAddUserAutoFromMethodIncrementEventHandlerAndDiscoveryBridge(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	h, r := autoDiscoveryIncrementFixture(t)
	h.Fields = f.Host.Fields
	r = f.Receiver
	staticTable := &autoFromMethodIncrementTable{Items: make(map[any]any)}
	h.Statics.Fields.EventObjects = staticTable
	h.Statics.Steps.StringLiteral = func(token uint32, text legacy.Text) (any, error) {
		if token != 0x70038F73 || text.String() != "Page_Load" {
			t.Fatal("discovery Load literal changed")
		}
		return f.Name, nil
	}
	h.Steps.FromMethod = f.Host.getDelegateInformationFromMethod
	found, err := h.fromMethod(r, f.Table, 0x70038F73, "Page_Load")
	want := []string{"type:01000067", "bind:01000067", "cast:01000067", "method", "info:false", "set"}
	if err != nil || !found || !slices.Equal(f.Trace, want) || len(f.Table.Items) != 1 {
		t.Fatalf("found=%v trace=%v err=%v", found, f.Trace, err)
	}
	info := f.Table.Items[f.Name].(*autoFromMethodIncrementInfo)
	if info.Argless || info.Method != f.Event.(*autoFromMethodIncrementDelegate).Method {
		t.Fatal("EventHandler MethodInfo or argless=false changed")
	}
	if f.Host.Fields.Controls[r].Runtime != r || h.Statics.Fields.EventObjects != staticTable || len(staticTable.Items) != 0 {
		t.Fatal("canonical receiver or dictionary ownership changed")
	}
}

func TestLinkDesktopAddUserAutoFromMethodIncrementArglessFallback(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	f.Event = nil
	found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table)
	want := []string{"type:01000067", "bind:01000067", "cast:01000067", "type:02000753", "bind:02000753", "cast:02000753", "method", "info:true", "set"}
	if err != nil || !found || !slices.Equal(f.Trace, want) {
		t.Fatalf("found=%v trace=%v err=%v", found, f.Trace, err)
	}
	info := f.Table.Items[f.Name].(*autoFromMethodIncrementInfo)
	if !info.Argless || info.Method != f.Void.(*autoFromMethodIncrementDelegate).Method {
		t.Fatal("VoidMethod fallback MethodInfo/argless=true changed")
	}
}

func TestLinkDesktopAddUserAutoFromMethodIncrementMissingPreservesArguments(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	var typedNil *autoFromMethodIncrementDelegate
	f.Event, f.Void, f.Name = typedNil, nil, nil
	f.Host.Steps.DelegateMethod = nil
	f.Host.Steps.NewEventMethodInfo = nil
	f.Host.Steps.DictionarySetItem = nil
	found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, nil, nil)
	want := []string{"type:01000067", "bind:01000067", "cast:01000067", "type:02000753", "bind:02000753", "cast:02000753"}
	if err != nil || found || !slices.Equal(f.Trace, want) || len(f.Table.Items) != 0 {
		t.Fatalf("missing found=%v trace=%v err=%v", found, f.Trace, err)
	}
	foreign := &linkDesktopControlRuntime{}
	f.Trace = nil
	if found, err = f.Host.getDelegateInformationFromMethod(foreign, nil, f.Table); err == nil || found || len(f.Trace) != 0 {
		t.Fatal("unregistered shadow receiver accepted", found, err, f.Trace)
	}
}

func TestLinkDesktopAddUserAutoFromMethodIncrementBindingAndCastFailures(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	boom := errors.New("SYNTHETIC native bind failure")
	f.Host.Steps.CreateDelegate = func(typ any, actual *linkDesktopControlRuntime, name any, ignoreCase, throwOnBindFailure bool) (any, error) {
		f.Trace = append(f.Trace, "bind-error")
		if actual != f.Receiver || name != f.Name || typ.(*autoFromMethodIncrementType).Token != linkDesktopAddUserAutoEventHandlerType || !ignoreCase || throwOnBindFailure {
			t.Fatal("bind failure arguments changed")
		}
		return nil, boom
	}
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); err != boom || found || !slices.Equal(f.Trace, []string{"type:01000067", "bind-error"}) {
		t.Fatal("bind failure incorrectly fell back", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Event = &autoFromMethodIncrementMethod{Marker: 99}
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); err == nil || found || !strings.Contains(err.Error(), "InvalidCastException") || !slices.Equal(f.Trace, []string{"type:01000067", "bind:01000067", "cast:01000067"}) {
		t.Fatal("castclass failure became isinst/fallback", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Event = nil
	f.Void = &autoFromMethodIncrementMethod{Marker: 98}
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); err == nil || found || len(f.Trace) != 6 || len(f.Table.Items) != 0 {
		t.Fatal("VoidMethod castclass failure consumed", found, err, f.Trace)
	}
}

func TestLinkDesktopAddUserAutoFromMethodIncrementNullReceiverAndLateDictionary(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	f.Receiver = nil
	f.Host.Steps.CreateDelegate = func(_ any, actual *linkDesktopControlRuntime, name any, ignoreCase, throwOnBindFailure bool) (any, error) {
		f.Trace = append(f.Trace, "bind-null")
		if actual != nil || name != f.Name || !ignoreCase || throwOnBindFailure {
			t.Fatal("nil receiver or bind arguments rewritten")
		}
		return nil, linkDesktopStateFailure("ArgumentNullException", "SYNTHETIC CreateDelegate target")
	}
	if found, err := f.Host.getDelegateInformationFromMethod(nil, f.Name, f.Table); found || err == nil || !slices.Equal(f.Trace, []string{"type:01000067", "bind-null"}) {
		t.Fatal("nil this preempted Type/GetTypeFromHandle", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.DictionarySetItem = nil
	var table *autoFromMethodIncrementTable
	found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, table)
	want := []string{"type:01000067", "bind:01000067", "cast:01000067", "method", "info:false"}
	if found || err == nil || !strings.Contains(err.Error(), "NullReferenceException") || !slices.Equal(f.Trace, want) {
		t.Fatal("dictionary null checked before get_Method/newobj or pending setter", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.NewEventMethodInfo = nil
	if found, err = f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, nil); found || err == nil || !strings.Contains(err.Error(), "ctor060030B2") || len(f.Trace) != 4 {
		t.Fatal("dictionary null erased pending argument ctor", found, err, f.Trace)
	}
}

func TestLinkDesktopAddUserAutoFromMethodIncrementFailuresPendingAndPartialEffects(t *testing.T) {
	f := autoFromMethodIncrementFixture(t)
	boom := errors.New("SYNTHETIC late constructor failure")
	methodEffects := 0
	f.Host.Steps.DelegateMethod = func(value any) (any, error) {
		f.Trace = append(f.Trace, "method")
		methodEffects++
		return value.(*autoFromMethodIncrementDelegate).Method, nil
	}
	f.Host.Steps.NewEventMethodInfo = func(any, bool) (any, error) {
		f.Trace = append(f.Trace, "info-error")
		return nil, boom
	}
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, nil); err != boom || found || methodEffects != 1 || len(f.Trace) != 5 {
		t.Fatal("earlier get_Method effect rolled back or null dictionary preempted ctor", found, err, methodEffects, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	setterBoom := errors.New("SYNTHETIC setter failure after mutation")
	var retainedDictionary, retainedKey any
	originalTable, originalName := f.Table, f.Name
	f.Host.Steps.DelegateMethod = func(value any) (any, error) {
		f.Trace = append(f.Trace, "method")
		f.Table = &autoFromMethodIncrementTable{Items: make(map[any]any)}
		f.Name = &autoFromMethodIncrementMethod{Marker: 42}
		return value.(*autoFromMethodIncrementDelegate).Method, nil
	}
	f.Host.Steps.DictionarySetItem = func(dictionary, name, info any) error {
		f.Trace = append(f.Trace, "set-error")
		retainedDictionary, retainedKey = dictionary, name
		dictionary.(*autoFromMethodIncrementTable).Items[name] = info
		return setterBoom
	}
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, originalName, originalTable); err != setterBoom || found || retainedDictionary != originalTable || retainedKey != originalName || len(originalTable.Items) != 1 || len(f.Table.Items) != 0 {
		t.Fatal("retained args/partial setter mutation changed", found, err)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.TypeFromHandle = nil
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); found || err == nil || len(f.Trace) != 0 {
		t.Fatal("missing type provider manufactured default", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.CreateDelegate = nil
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); found || err == nil || len(f.Trace) != 1 {
		t.Fatal("pending bind position changed", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.CastClass = nil
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); found || err == nil || len(f.Trace) != 2 {
		t.Fatal("pending cast position changed", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.DelegateMethod = nil
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); found || err == nil || len(f.Trace) != 3 {
		t.Fatal("pending Method position changed", found, err, f.Trace)
	}
	f = autoFromMethodIncrementFixture(t)
	f.Host.Steps.DictionarySetItem = nil
	if found, err := f.Host.getDelegateInformationFromMethod(f.Receiver, f.Name, f.Table); found || err == nil || len(f.Trace) != 5 || len(f.Table.Items) != 0 {
		t.Fatal("pending setter position changed", found, err, f.Trace)
	}
}
