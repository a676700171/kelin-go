package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopDispatchNativeLeftover struct {
	Key    *string  `json:"key"`
	Values []string `json:"values"`
}
type linkDesktopDispatchNativeSnapshot struct {
	Changed    []string                            `json:"changed"`
	Required   []string                            `json:"required"`
	Registered []string                            `json:"registered_required"`
	Event      string                              `json:"registered_event"`
	Leftover   []linkDesktopDispatchNativeLeftover `json:"leftover"`
}
type linkDesktopDispatchNativeFlow struct {
	Mode         int                                `json:"mode"`
	FirstError   []string                           `json:"first_error"`
	First        linkDesktopDispatchNativeSnapshot  `json:"first"`
	SecondError  []string                           `json:"second_error"`
	Second       *linkDesktopDispatchNativeSnapshot `json:"second"`
	ChangedError []string                           `json:"changed_error"`
	RaiseError   []string                           `json:"raise_error"`
	Final        linkDesktopDispatchNativeSnapshot  `json:"final"`
	Trace        []string                           `json:"trace"`
}
type linkDesktopDispatchNative struct {
	Complete bool   `json:"complete"`
	Runtime  string `json:"runtime"`
	Phase    string `json:"phase"`
	Requests int    `json:"page_requests"`
	KeysRead bool   `json:"deployment_keys_read"`
	Systems  []struct {
		Key    *string  `json:"key"`
		Member bool     `json:"member"`
		Error  []string `json:"error"`
	} `json:"systems"`
	Flows         []linkDesktopDispatchNativeFlow `json:"flows"`
	Registrations []struct {
		Mode     int                               `json:"mode"`
		Error    []string                          `json:"error"`
		State    linkDesktopDispatchNativeSnapshot `json:"state"`
		Captured []string                          `json:"captured"`
		Trace    []string                          `json:"trace"`
	} `json:"registrations"`
}

func linkDesktopDispatchTestNative(t *testing.T) *linkDesktopDispatchNative {
	t.Helper()
	directory := os.Getenv("KELIN_TEST_LINK_DISPATCH_NATIVE_DIR")
	if directory == "" {
		t.Fatal("Requires new complete CLR2 dispatch oracle; no skip or old replay")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var n linkDesktopDispatchNative
	if err := json.Unmarshal(raw, &n); err != nil || !n.Complete || !strings.HasPrefix(n.Runtime, "2.") || n.Phase != "complete" || n.Requests != 0 || n.KeysRead || len(n.Systems) != 21 || len(n.Flows) != 16 || len(n.Registrations) != 5 {
		t.Fatal("New native dispatch matrix incomplete", err)
	}
	return &n
}

func linkDesktopDispatchTestError(t *testing.T, err error, expected []string) {
	t.Helper()
	var got []string
	for current := err; current != nil; current = errors.Unwrap(current) {
		framework, ok := current.(*linkDesktopPageFrameworkFailure)
		if !ok {
			t.Fatal("Unqualified dispatch error", current)
		}
		got = append(got, framework.Type)
	}
	if !slices.Equal(got, expected) {
		t.Fatal("Actual dispatch exception chain differs", got, expected)
	}
}

func linkDesktopDispatchTestName(text legacy.Text) string {
	if text == nil {
		return "<null>"
	}
	if len(text) == 0 {
		return "<empty>"
	}
	return text.String()
}

// Explicit ASCII fixture NameValueCollection provider. This qualifies shared
// request use/order/version effects,not a production Unicode collection codec.
type linkDesktopDispatchTestValues struct {
	Collection *linkDesktopDispatchCollection
	Entries    []linkDesktopDispatchNativeLeftover
	Version    int32
}

func linkDesktopDispatchTestCollection(trace *[]string) *linkDesktopDispatchTestValues {
	v := &linkDesktopDispatchTestValues{Entries: []linkDesktopDispatchNativeLeftover{}}
	v.Collection = &linkDesktopDispatchCollection{Values: &linkDesktopPageValueCollection{}}
	v.Collection.Add = func(key, value legacy.Text) error {
		var name *string
		if key != nil {
			text := key.String()
			name = &text
		}
		index := -1
		for i, entry := range v.Entries {
			if entry.Key == nil && name == nil || entry.Key != nil && name != nil && strings.EqualFold(*entry.Key, *name) {
				index = i
				break
			}
		}
		if index < 0 {
			v.Entries = append(v.Entries, linkDesktopDispatchNativeLeftover{Key: name})
			index = len(v.Entries) - 1
			v.Version++
		}
		if value != nil {
			v.Entries[index].Values = append(v.Entries[index].Values, value.String())
		}
		return nil
	}
	v.Collection.Values.Get = func(key legacy.Text) (legacy.Text, error) {
		if trace != nil {
			*trace = append(*trace, "get:"+linkDesktopDispatchTestName(key))
		}
		for _, entry := range v.Entries {
			if entry.Key == nil && key == nil || entry.Key != nil && key != nil && strings.EqualFold(*entry.Key, key.String()) {
				if len(entry.Values) == 0 {
					return nil, nil
				}
				return legacy.TextFromString(strings.Join(entry.Values, ",")), nil
			}
		}
		return nil, nil
	}
	v.Collection.Keys = func() (*linkDesktopDispatchEnumerator, error) {
		version, i := v.Version, -1
		return &linkDesktopDispatchEnumerator{MoveNext: func() (bool, error) {
			if version != v.Version {
				return false, linkDesktopStateFailure("InvalidOperationException", "new NameObjectCollection enumerator fixture")
			}
			i++
			return i < len(v.Entries), nil
		}, Current: func() (any, error) {
			if v.Entries[i].Key == nil {
				return nil, nil
			}
			return legacy.TextFromString(*v.Entries[i].Key), nil
		}}, nil
	}
	return v
}

type linkDesktopDispatchTestPage struct {
	Page       *linkDesktopPageDispatch
	Collection *linkDesktopControlCollectionState
	Trace      []string
	Labels     map[*linkDesktopDispatchEventHandler]string
	Leftover   *linkDesktopDispatchTestValues
}

func linkDesktopDispatchTestPageNew(t *testing.T, n *linkDesktopDispatchNative) *linkDesktopDispatchTestPage {
	t.Helper()
	persisters := linkDesktopPersisterTestOwner(t)
	persister := linkDesktopPersisterTestPage(t, persisters)
	events, err := newLinkDesktopEventValidationOwner(persisters)
	if err != nil {
		t.Fatal(err)
	}
	event, err := events.bindPage(persister)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := newLinkDesktopPageDispatchOwner(events)
	if err != nil {
		t.Fatal(err)
	}
	p, err := owner.bindPage(event)
	if err != nil {
		t.Fatal(err)
	}
	x := &linkDesktopDispatchTestPage{Page: p, Trace: []string{}, Labels: make(map[*linkDesktopDispatchEventHandler]string)}
	p.root().Life.Loading.Node.Control.Flags |= 128
	owner.Runtime.Lifecycle.TreeOwner.OrdinalCase = func(a, b legacy.Text) (bool, error) {
		for _, text := range []legacy.Text{a, b} {
			for _, unit := range text {
				if unit > 127 {
					return false, linkDesktopStateObjectPending("declared ASCII FindControl fixture")
				}
			}
		}
		return strings.EqualFold(a.String(), b.String()), nil
	}
	x.Collection = linkDesktopCollectionTestCollection(t, p.root())
	p.FindOverride = func(key legacy.Text) (*linkDesktopControlRuntime, error) {
		x.Trace = append(x.Trace, "find:"+linkDesktopDispatchTestName(key))
		b, err := p.root().Life.Loading.findControl(key, 0)
		if err != nil || b == nil {
			return nil, err
		}
		return owner.Runtime.binding(b)
	}
	// Original StringSet service is explicitly provided from this new native
	// fixture's observations,not installed as a production comparer substitute.
	p.IsSystemPostField = func(key legacy.Text) (bool, error) {
		for _, row := range n.Systems {
			if row.Key != nil && *row.Key == key.String() {
				if row.Error != nil {
					return false, linkDesktopStateObjectPending("system fixture error row")
				}
				return row.Member, nil
			}
		}
		return false, nil
	}
	p.NewCollection = func() (*linkDesktopDispatchCollection, error) {
		x.Leftover = linkDesktopDispatchTestCollection(nil)
		return x.Leftover.Collection, nil
	}
	p.Validate = func() error { x.Trace = append(x.Trace, "validate"); return nil }
	p.RaiseOverride = func(handler *linkDesktopDispatchEventHandler, argument legacy.Text) error {
		label := "<null>"
		if handler != nil {
			label = x.Labels[handler]
		}
		x.Trace = append(x.Trace, "page-raise:"+label+":"+linkDesktopDispatchTestName(argument))
		if handler == nil {
			return linkDesktopStateFailure("NullReferenceException", "new base event receiver")
		}
		return handler.Raise(argument)
	}
	return x
}

func (x *linkDesktopDispatchTestPage) control(t *testing.T, id string, handlers *linkDesktopDispatchHandlers) *linkDesktopControlRuntime {
	t.Helper()
	u := linkDesktopCollectionTestNode(t, x.Page.Owner.Events.Persisters.ControlState.Services.Unload, id)
	if err := x.Page.Owner.bindControl(u.Runtime, handlers); err != nil {
		t.Fatal(err)
	}
	if err := x.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	return u.Runtime
}

func (x *linkDesktopDispatchTestPage) dataHandler(t *testing.T, id string, request *linkDesktopDispatchTestValues) *linkDesktopDispatchDataHandler {
	t.Helper()
	return &linkDesktopDispatchDataHandler{Load: func(key legacy.Text, fields *linkDesktopPageValueCollection) (bool, error) {
		if fields != request.Collection.Values {
			t.Fatal("LoadPostData did not use actual same full request")
		}
		value, err := fields.Get(key)
		if err != nil {
			return false, err
		}
		x.Trace = append(x.Trace, "load:"+id+":"+linkDesktopDispatchTestName(key)+":"+linkDesktopDispatchTestName(value))
		return true, nil
	}, Changed: func() error { x.Trace = append(x.Trace, "change:"+id); return nil }}
}

func (x *linkDesktopDispatchTestPage) eventHandler(id string) *linkDesktopDispatchEventHandler {
	handler := &linkDesktopDispatchEventHandler{Raise: func(argument legacy.Text) error {
		x.Trace = append(x.Trace, "raise:"+id+":"+linkDesktopDispatchTestName(argument))
		return nil
	}}
	x.Labels[handler] = id
	return handler
}

func linkDesktopDispatchTestList(list *linkDesktopDispatchList, controls bool) []string {
	if list == nil {
		return nil
	}
	values := make([]string, 0, len(list.Values.Items))
	for _, item := range list.Values.Items {
		if controls {
			values = append(values, item.(*linkDesktopControlRuntime).Life.Loading.RawID.String())
		} else {
			values = append(values, item.(legacy.Text).String())
		}
	}
	return values
}

func (x *linkDesktopDispatchTestPage) snapshot() linkDesktopDispatchNativeSnapshot {
	p := x.Page
	n := linkDesktopDispatchNativeSnapshot{Changed: linkDesktopDispatchTestList(p.Changed, true), Required: linkDesktopDispatchTestList(p.Requiring, false), Registered: linkDesktopDispatchTestList(p.RegisteredRequiring, false), Event: "<null>"}
	if p.RegisteredEvent != nil {
		n.Event = x.Labels[p.RegisteredEvent]
	}
	if p.Leftover != nil {
		n.Leftover = x.Leftover.Entries
	}
	return n
}

func linkDesktopDispatchTestFlow(t *testing.T, n *linkDesktopDispatchNative, mode int) {
	t.Helper()
	row := n.Flows[mode]
	if row.Mode != mode {
		t.Fatal("Native dispatch selection differs")
	}
	x := linkDesktopDispatchTestPageNew(t, n)
	p := x.Page
	request := linkDesktopDispatchTestCollection(&x.Trace)
	add := func(key, value string) {
		t.Helper()
		if err := request.Collection.Add(legacy.TextFromString(key), legacy.TextFromString(value)); err != nil {
			t.Fatal(err)
		}
	}
	_ = request.Collection.Add(nil, legacy.TextFromString("ignored-new-dispatch-null-key"))
	add("__VIEWSTATE", "unused-new-dispatch-state-20261114")
	normal := mode < 8 || mode == 15
	if normal {
		add("dispatch_a", "posted_a")
		if mode != 5 {
			add("dispatch_b", "posted_b")
			add("dispatch_btn", "clicked")
			add("dispatch_late", "posted_late")
		}
	}
	if mode == 9 {
		add("__EVENTTARGET", "dispatch_btn")
		add("__EVENTARGUMENT", "dispatch-target-argument-20261114")
	}
	if mode == 11 {
		add("__EVENTTARGET", "")
	}
	if mode == 12 {
		add("__EVENTTARGET", "dispatch_missing_target")
	}
	if mode == 13 {
		add("__EVENTTARGET", "dispatch_plain")
	}
	p.Request = request.Collection
	shared, err := p.Event.requestValues()
	if err != nil || shared != request.Collection.Values {
		t.Fatal("Event validation and dispatch do not share the actual request field", err)
	}
	da, db := x.dataHandler(t, "dispatch_a", request), x.dataHandler(t, "dispatch_b", request)
	a := x.control(t, "dispatch_a", &linkDesktopDispatchHandlers{Data: da})
	b := x.control(t, "dispatch_b", &linkDesktopDispatchHandlers{Data: db})
	button := x.eventHandler("dispatch_btn")
	btn := x.control(t, "dispatch_btn", &linkDesktopDispatchHandlers{Event: button})
	x.control(t, "dispatch_plain", &linkDesktopDispatchHandlers{})
	if normal {
		p.Requiring = newLinkDesktopDispatchList()
		key := "dispatch_b"
		if mode == 2 {
			key = "dispatch_plain"
		}
		_ = p.Requiring.add(legacy.TextFromString(key))
		if mode != 2 {
			_ = p.Requiring.add(legacy.TextFromString("dispatch_ghost"))
		}
	}
	if mode == 3 {
		load := db.Load
		db.Load = func(k legacy.Text, v *linkDesktopPageValueCollection) (bool, error) {
			_, err := load(k, v)
			if err != nil {
				return false, err
			}
			return false, linkDesktopStateFailure("InvalidOperationException", "new dispatch load failure")
		}
	}
	if mode == 4 {
		load := da.Load
		da.Load = func(k legacy.Text, v *linkDesktopPageValueCollection) (bool, error) {
			changed, err := load(k, v)
			if err == nil {
				err = request.Collection.Add(legacy.TextFromString("dispatch_mutated_request"), legacy.TextFromString("new-value"))
			}
			return changed, err
		}
	}
	if mode == 5 {
		load := db.Load
		db.Load = func(k legacy.Text, v *linkDesktopPageValueCollection) (bool, error) {
			changed, err := load(k, v)
			if err == nil {
				err = p.Requiring.add(legacy.TextFromString("dispatch_mutated_required"))
			}
			return changed, err
		}
	}
	if mode == 8 {
		p.registerRequiresRaiseEvent(button)
	}
	if mode == 11 {
		p.AutoPostBack = a
	}
	if mode == 15 {
		dataAdapter, eventAdapter := &linkDesktopControlTreeAdapter{}, &linkDesktopControlTreeAdapter{}
		a.Life.Loading.Node.Adapter, btn.Life.Loading.Node.Adapter = dataAdapter, eventAdapter
		if err := p.Owner.bindAdapter(dataAdapter, &linkDesktopDispatchHandlers{Data: x.dataHandler(t, "adapter_a", request)}); err != nil {
			t.Fatal(err)
		}
		if err := p.Owner.bindAdapter(eventAdapter, &linkDesktopDispatchHandlers{Event: x.eventHandler("adapter_btn")}); err != nil {
			t.Fatal(err)
		}
	}
	postData := request.Collection
	if mode == 1 {
		postData = nil
	}
	err = p.processPostData(postData, true)
	linkDesktopDispatchTestError(t, err, row.FirstError)
	if !reflect.DeepEqual(x.snapshot(), row.First) {
		t.Fatal("Native first postdata state differs", mode, x.snapshot(), row.First)
	}
	if err == nil {
		late := x.control(t, "dispatch_late", &linkDesktopDispatchHandlers{Data: x.dataHandler(t, "dispatch_late", request)})
		err = p.processPostData(p.Leftover, false)
		linkDesktopDispatchTestError(t, err, row.SecondError)
		if row.Second == nil || !reflect.DeepEqual(x.snapshot(), *row.Second) {
			t.Fatal("Native second postdata state differs", mode, x.snapshot(), row.Second)
		}
		if err == nil {
			if mode == 6 {
				da.Changed = func() error { x.Trace = append(x.Trace, "change:dispatch_a"); return p.Changed.add(late) }
			}
			if mode == 7 {
				da.Changed = func() error {
					x.Trace = append(x.Trace, "change:dispatch_a")
					return x.Collection.remove(b.Life.Loading.Node)
				}
			}
			err = p.raiseChangedEvents()
			linkDesktopDispatchTestError(t, err, row.ChangedError)
			if err == nil {
				fields := request.Collection.Values
				if mode == 8 || mode == 14 {
					fields = nil
				}
				linkDesktopDispatchTestError(t, p.raisePostBackEvent(fields), row.RaiseError)
			}
		}
	}
	if !reflect.DeepEqual(x.snapshot(), row.Final) || !slices.Equal(x.Trace, row.Trace) {
		t.Fatal("Actual complete dispatch flow/order differs", mode, x.snapshot(), row.Final, x.Trace, row.Trace)
	}
}

func TestLinkDesktopPageDispatchIncrementPostDataCLR(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for _, mode := range []int{0, 1} {
		linkDesktopDispatchTestFlow(t, n, mode)
	}
}
func TestLinkDesktopPageDispatchIncrementRequiredFailuresCLR(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for _, mode := range []int{2, 3, 5} {
		linkDesktopDispatchTestFlow(t, n, mode)
	}
}
func TestLinkDesktopPageDispatchIncrementRequestMutationCLR(t *testing.T) {
	linkDesktopDispatchTestFlow(t, linkDesktopDispatchTestNative(t), 4)
}
func TestLinkDesktopPageDispatchIncrementChangedMutationCLR(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for _, mode := range []int{6, 7} {
		linkDesktopDispatchTestFlow(t, n, mode)
	}
}
func TestLinkDesktopPageDispatchIncrementSubmitCLR(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for mode := 8; mode < 15; mode++ {
		linkDesktopDispatchTestFlow(t, n, mode)
	}
}
func TestLinkDesktopPageDispatchIncrementCachedAdapterCLR(t *testing.T) {
	linkDesktopDispatchTestFlow(t, linkDesktopDispatchTestNative(t), 15)
}

func TestLinkDesktopPageDispatchIncrementRegistrationCLR(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	for _, row := range n.Registrations {
		x := linkDesktopDispatchTestPageNew(t, n)
		p := x.Page
		request := linkDesktopDispatchTestCollection(&x.Trace)
		c := x.control(t, "registration_data", &linkDesktopDispatchHandlers{Data: x.dataHandler(t, "registration_data", request)})
		plain := x.control(t, "registration_plain", &linkDesktopDispatchHandlers{})
		var captured *linkDesktopDispatchList
		if row.Mode == 2 {
			c.UniqueIDGetter = func() (legacy.Text, error) {
				x.Trace = append(x.Trace, "unique-id")
				return nil, linkDesktopStateFailure("InvalidOperationException", "new dispatch UniqueID failure")
			}
		}
		if row.Mode == 3 {
			c.UniqueIDGetter = func() (legacy.Text, error) {
				x.Trace = append(x.Trace, "unique-id")
				captured = p.RegisteredRequiring
				p.RegisteredRequiring = nil
				return c.uniqueID()
			}
		}
		control := c
		if row.Mode == 0 {
			control = nil
		}
		if row.Mode == 1 {
			control = plain
		}
		err := p.registerRequiresPostBack(control)
		if err == nil && row.Mode == 4 {
			err = p.registerRequiresPostBack(c)
		}
		linkDesktopDispatchTestError(t, err, row.Error)
		if !reflect.DeepEqual(x.snapshot(), row.State) || !slices.Equal(linkDesktopDispatchTestList(captured, false), row.Captured) || !slices.Equal(x.Trace, row.Trace) {
			t.Fatal("Actual registration receiver/partial-list behavior differs", row.Mode, x.snapshot(), row.State, x.Trace, row.Trace)
		}
	}
}

func TestLinkDesktopPageDispatchIncrementOwnerAndEnumerator(t *testing.T) {
	n := linkDesktopDispatchTestNative(t)
	x := linkDesktopDispatchTestPageNew(t, n)
	p := x.Page
	if _, err := p.Owner.bindPage(p.Event); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Shared request getter overwritten")
	}
	foreign := linkDesktopRuntimeTestNode(t, linkDesktopRuntimeTestOwner(), "foreign")
	if err := p.Owner.bindControl(foreign, &linkDesktopDispatchHandlers{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Foreign control accepted")
	}
	p.IsSystemPostField = nil
	request := linkDesktopDispatchTestCollection(nil)
	_ = request.Collection.Add(legacy.TextFromString("unknown-system-binding"), nil)
	if err := p.processPostData(request.Collection, true); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing system comparer substituted")
	}
	first := linkDesktopStateFailure("InvalidOperationException", "new dispatch body failure")
	last := linkDesktopStateFailure("OverflowException", "new dispatch Dispose failure")
	disposed := 0
	e := &linkDesktopDispatchEnumerator{MoveNext: func() (bool, error) { return true, nil }, Current: func() (any, error) { return legacy.TextFromString("new-dispose-key"), nil }, Dispose: func() error { disposed++; return last }}
	if err := linkDesktopDispatchWalk(e, func(any) error { return first }); err != last || disposed != 1 {
		t.Fatal("Finally failure did not replace body failure", err, disposed)
	}
}
