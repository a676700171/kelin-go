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

type linkDesktopTextBoxNativeState struct {
	RawType   *string                     `json:"raw_type"`
	RawText   *linkDesktopEventNativeText `json:"raw_text"`
	Text      *linkDesktopEventNativeText `json:"text"`
	TextError []string                    `json:"text_error"`
	Dirty     bool                        `json:"text_dirty"`
}

type linkDesktopTextBoxNative struct {
	Complete bool   `json:"complete"`
	Runtime  string `json:"runtime"`
	Phase    string `json:"phase"`
	Requests int    `json:"page_requests"`
	KeysRead bool   `json:"deployment_keys_read"`
	Types    []struct {
		Name      string `json:"type"`
		Supported bool   `json:"supported"`
	} `json:"types"`
	Loads []struct {
		Mode      int                           `json:"mode"`
		Changed   bool                          `json:"changed"`
		Error     []string                      `json:"error"`
		State     linkDesktopTextBoxNativeState `json:"state"`
		HasScript bool                          `json:"client_script_allocated"`
	} `json:"loads"`
	Changes []struct {
		Mode         int      `json:"mode"`
		Error        []string `json:"error"`
		Trace        []string `json:"trace"`
		Auto         bool     `json:"auto_is_control"`
		Registered   bool     `json:"registered"`
		EventsBefore bool     `json:"events_before"`
		EventsAfter  bool     `json:"events_after"`
	} `json:"changes"`
}

func linkDesktopTextBoxStateNative(t *testing.T) *linkDesktopTextBoxNative {
	t.Helper()
	directory := os.Getenv("KELIN_TEST_LINK_TEXTBOX_STATE_NATIVE_DIR")
	if directory == "" {
		t.Fatal("Requires new complete CLR2 TextBox matrix,not old native replay")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var native linkDesktopTextBoxNative
	if err := json.Unmarshal(raw, &native); err != nil || !native.Complete || !strings.HasPrefix(native.Runtime, "2.") || native.Phase != "complete" || native.Requests != 0 || native.KeysRead || len(native.Types) != 4 || len(native.Loads) != 16 || len(native.Changes) != 5 {
		t.Fatal("New native TextBox scope incomplete", err)
	}
	return &native
}

func linkDesktopTextBoxStateTestOwner(t *testing.T, id string, attached bool) (*linkDesktopDispatchTestPage, *linkDesktopTextBoxStateOwner, *linkDesktopTextBoxStateBinding) {
	t.Helper()
	x := linkDesktopDispatchTestPageNew(t, linkDesktopDispatchTestNative(t))
	o, err := newLinkDesktopTextBoxStateOwner(x.Page.Owner)
	if err != nil {
		t.Fatal(err)
	}
	o.SupportCache = &linkDesktopEventSupportCache{Values: make(map[*linkDesktopEventSupportType]any)}
	u := linkDesktopCollectionTestNode(t, x.Page.Owner.Events.Persisters.ControlState.Services.Unload, id)
	if attached {
		if err := x.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
	}
	binding, err := o.bindTextBox(u.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	return x, o, binding
}

func linkDesktopTextBoxStateText(text legacy.Text) *linkDesktopEventNativeText {
	if text == nil {
		return nil
	}
	return &linkDesktopEventNativeText{UTF16: append([]uint16{}, text...)}
}

func linkDesktopTextBoxStateSnapshot(t *testing.T, b *linkDesktopTextBoxStateBinding) linkDesktopTextBoxNativeState {
	t.Helper()
	bag, err := b.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bag.get(legacy.TextFromString("Text"))
	if err != nil {
		t.Fatal(err)
	}
	state := linkDesktopTextBoxNativeState{}
	switch value := raw.(type) {
	case nil:
	case legacy.Text:
		name := "System.String"
		state.RawType, state.RawText = &name, linkDesktopTextBoxStateText(value)
	case int32:
		name := "System.Int32"
		state.RawType = &name
	default:
		t.Fatal("Unqualified raw state type", value)
	}
	text, err := b.text()
	state.Text = linkDesktopTextBoxStateText(text)
	if err != nil {
		framework, ok := err.(*linkDesktopPageFrameworkFailure)
		if !ok {
			t.Fatal(err)
		}
		state.TextError = []string{framework.Type}
	}
	index, err := bag.find(legacy.TextFromString("Text"))
	if err != nil {
		t.Fatal(err)
	}
	if index >= 0 {
		state.Dirty = bag.Entries[index].Item.Dirty
	}
	return state
}

func TestLinkDesktopTextBoxStateBindingIncrementNativeTypes(t *testing.T) {
	native := linkDesktopTextBoxStateNative(t)
	for i, row := range native.Types {
		typ := linkDesktopTextBoxEventSupportType
		if i != 0 {
			typ = &linkDesktopEventSupportType{GetCustomAttributes: func(inherit bool) ([]any, error) {
				if inherit {
					t.Fatal("Native reflection uses inherit=false")
				}
				if i == 3 {
					return []any{&linkDesktopEventSupportAttribute{}}, nil
				}
				return []any{}, nil
			}}
		}
		cache := &linkDesktopEventSupportCache{Values: make(map[*linkDesktopEventSupportType]any)}
		supported, err := cache.supports(typ)
		if err != nil || supported != row.Supported {
			t.Fatal("Original exact type/noninherited support differs", row.Name, supported, err)
		}
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementNativeLoad(t *testing.T) {
	for _, row := range linkDesktopTextBoxStateNative(t).Loads {
		mode := row.Mode
		x, _, b := linkDesktopTextBoxStateTestOwner(t, "textbox_state_new_20261114", mode != 10)
		x.Page.Event.Enabled = mode == 8 || mode == 9
		previous := legacy.TextFromString("textbox-before-20261114")
		if mode == 14 {
			previous = nil
		}
		if err := b.setText(previous); err != nil {
			t.Fatal(err)
		}
		bag, err := b.Runtime.Life.Loading.Node.Control.viewState()
		if err != nil {
			t.Fatal(err)
		}
		if mode == 4 || mode == 12 || mode == 15 {
			_, _ = bag.add(legacy.TextFromString("ReadOnly"), true)
		}
		if mode == 5 || mode == 15 {
			_, _ = bag.add(legacy.TextFromString("Text"), int32(42))
		}
		if mode == 6 {
			_, _ = bag.add(legacy.TextFromString("ReadOnly"), int32(42))
		}
		b.Runtime.Life.Loading.Node.Control.track()
		posted := legacy.TextFromString("textbox-after-20261114")
		switch mode {
		case 1:
			posted = previous
		case 2, 14:
			posted = nil
		case 3:
			posted = legacy.Text{}
		case 11:
			posted = append(legacy.Text{0xd800}, legacy.TextFromString("textbox-20261114")...)
			posted = append(posted, 0xdc00)
		case 13:
			posted = legacy.TextFromString("TEXTBOX-BEFORE-20261114")
		}
		collection := &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
			if key.String() != "textbox_state_new_20261114" {
				t.Fatal("Full postdata key replaced by another ID", key)
			}
			return slices.Clone(posted), nil
		}}
		if mode == 8 || mode == 9 {
			script, err := x.Page.Event.clientScript()
			if err != nil {
				t.Fatal(err)
			}
			script.FieldLoaded, script.ValidatedEventTable = true, make(map[int32]struct{})
			if mode == 9 {
				key, err := linkDesktopEventHashKey(legacy.TextFromString("textbox_state_new_20261114"), legacy.Text{})
				if err != nil {
					t.Fatal(err)
				}
				script.ValidatedEventTable[key] = struct{}{}
			}
		}
		if mode == 7 || mode == 12 {
			collection = nil
		}
		changed, err := x.Page.Owner.Controls[b.Runtime].Data.Load(legacy.TextFromString("textbox_state_new_20261114"), collection)
		linkDesktopDispatchTestError(t, err, row.Error)
		state := linkDesktopTextBoxStateSnapshot(t, b)
		if changed != row.Changed || !reflect.DeepEqual(state, row.State) || (x.Page.Event.ClientScript != nil) != row.HasScript {
			t.Fatal("Actual CLR2 TextBox LoadPostData/shared-StateBag state differs", mode, changed, row.Changed, state, row.State)
		}
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementNativeChanged(t *testing.T) {
	for _, row := range linkDesktopTextBoxStateNative(t).Changes {
		x, o, b := linkDesktopTextBoxStateTestOwner(t, "textbox_changed_new_20261114", true)
		bag, _ := b.Runtime.Life.Loading.Node.Control.viewState()
		_, _ = bag.add(legacy.TextFromString("AutoPostBack"), row.Mode != 0)
		_, _ = bag.add(legacy.TextFromString("CausesValidation"), row.Mode == 4)
		_, _ = bag.add(legacy.TextFromString("ValidationGroup"), legacy.TextFromString("textbox-group-20261114"))
		if row.Mode == 2 {
			x.Page.registerRequiresRaiseEvent(&linkDesktopDispatchEventHandler{})
		}
		trace := []string{}
		o.ValidatePage = func(page *linkDesktopPageDispatch, group legacy.Text) error {
			if page != x.Page {
				t.Fatal("Validator called on another Page")
			}
			trace = append(trace, "validate:"+group.String())
			return linkDesktopStateFailure("InvalidOperationException", "textbox-new-validator-20261114")
		}
		list := o.eventList(b.Runtime)
		list.Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{
			func(sender *linkDesktopControlRuntime, args any) error {
				if sender != b.Runtime || args != linkDesktopInputEventArgsEmpty {
					t.Fatal("Real sender/EventArgs.Empty identity separated")
				}
				trace = append(trace, "first")
				if row.Mode == 3 {
					return linkDesktopStateFailure("InvalidOperationException", "textbox-new-changed-20261114")
				}
				return nil
			},
			func(*linkDesktopControlRuntime, any) error { trace = append(trace, "second"); return nil },
		}
		before := o.Events[b.Runtime] != nil
		err := x.Page.Owner.Controls[b.Runtime].Data.Changed()
		linkDesktopDispatchTestError(t, err, row.Error)
		if !slices.Equal(trace, row.Trace) || (x.Page.AutoPostBack == b.Runtime) != row.Auto || x.Page.isPostBackEventControlRegistered() != row.Registered || before != row.EventsBefore || (o.Events[b.Runtime] != nil) != row.EventsAfter {
			t.Fatal("Actual CLR2 changed event/autopostback/partial-commit differs", row.Mode, trace, row.Trace, x.Page.AutoPostBack)
		}
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementSharedPagePost(t *testing.T) {
	x, o, title := linkDesktopTextBoxStateTestOwner(t, "tb_title", true)
	u := linkDesktopCollectionTestNode(t, x.Page.Owner.Events.Persisters.ControlState.Services.Unload, "tb_pub")
	if err := x.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
		t.Fatal(err)
	}
	pub, err := o.bindTextBox(u.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	request := linkDesktopDispatchTestCollection(&x.Trace)
	_ = request.Collection.Add(legacy.TextFromString("tb_title"), legacy.TextFromString("textbox-page-title-20261114"))
	_ = request.Collection.Add(legacy.TextFromString("tb_pub"), legacy.TextFromString("textbox-page-url-20261114"))
	x.Page.Request = request.Collection
	x.Page.IsSystemPostField = nil
	if err := bindLinkDesktopDispatchSystemFields(x.Page); err != nil {
		t.Fatal(err)
	}
	script, _ := x.Page.Event.clientScript()
	script.FieldLoaded, script.ValidatedEventTable = true, make(map[int32]struct{})
	for _, binding := range []*linkDesktopTextBoxStateBinding{title, pub} {
		key, _ := linkDesktopEventHashKey(binding.Runtime.Life.Loading.RawID, legacy.Text{})
		script.ValidatedEventTable[key] = struct{}{}
		binding.Runtime.Life.Loading.Node.Control.track()
	}
	if err := x.Page.processPostData(request.Collection, true); err != nil {
		t.Fatal(err)
	}
	if err := x.Page.processPostData(x.Page.Leftover, false); err != nil {
		t.Fatal(err)
	}
	if err := x.Page.raiseChangedEvents(); err != nil {
		t.Fatal(err)
	}
	for i, binding := range []*linkDesktopTextBoxStateBinding{title, pub} {
		value, err := binding.text()
		want, _ := request.Collection.Values.Get(binding.Runtime.Life.Loading.RawID)
		if err != nil || !slices.Equal(value, want) || x.Page.Changed.Values.Items[i] != binding.Runtime || o.Events[binding.Runtime] == nil {
			t.Fatal("Page/find/interface changed the actual TextBox state or identity", i, err)
		}
		bag := binding.Runtime.Life.Loading.Node.Control.Bag
		if bag.save() == nil {
			t.Fatal("POST did not dirty the real shared StateBag")
		}
	}
	shared, _ := x.Page.Event.requestValues()
	if shared != request.Collection.Values || len(x.Page.Changed.Values.Items) != 2 || x.Page.RegisteredEvent != nil || x.Page.AutoPostBack != nil {
		t.Fatal("Input/Page/event fields separated or invented a submit event")
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementCache(t *testing.T) {
	cache := &linkDesktopEventSupportCache{Values: make(map[*linkDesktopEventSupportType]any)}
	calls := 0
	typ := &linkDesktopEventSupportType{GetCustomAttributes: func(inherit bool) ([]any, error) {
		calls++
		if inherit {
			t.Fatal("Inheritance enabled")
		}
		return nil, nil
	}}
	for i := 0; i < 2; i++ {
		if supported, err := cache.supports(typ); err != nil || supported {
			t.Fatal(supported, err)
		}
	}
	if calls != 1 || cache.Values[typ] != false {
		t.Fatal("Boxed false was not cached as a nonnull value")
	}
	cache.Values[typ] = int32(0)
	linkDesktopCollectionTestFailure(t, func() error { _, err := cache.supports(typ); return err }(), "InvalidCastException")
	linkDesktopCollectionTestFailure(t, func() error { _, err := cache.supports(nil); return err }(), "ArgumentNullException")
	first := linkDesktopStateFailure("InvalidOperationException", "type reflection fixture failure")
	failed := &linkDesktopEventSupportType{GetCustomAttributes: func(bool) ([]any, error) { return nil, first }}
	if _, err := cache.supports(failed); err != first || cache.Values[failed] != nil {
		t.Fatal("Reflection failure committed a support value")
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementPageOrder(t *testing.T) {
	x, o, b := linkDesktopTextBoxStateTestOwner(t, "textbox-order-new", true)
	page := x.Page.root().Life.Loading
	trace := []string{}
	reads := 0
	b.Runtime.Life.GetPage = func() (any, error) {
		reads++
		trace = append(trace, "page")
		if reads == 1 {
			return &linkDesktopControlTreeLoading{}, nil
		}
		return page, nil
	}
	typ := &linkDesktopEventSupportType{GetCustomAttributes: func(inherit bool) ([]any, error) { trace = append(trace, "attributes:false"); return []any{1}, nil }}
	b.RuntimeType = func() (*linkDesktopEventSupportType, error) { trace = append(trace, "type"); return typ, nil }
	x.Page.Event.Enabled = false
	if err := linkDesktopControlValidateInputEvent(o.Dispatch, b.Runtime, o.SupportCache, b.RuntimeType, legacy.TextFromString("textbox-order-new"), legacy.Text{}); err != nil || !slices.Equal(trace, []string{"page", "type", "attributes:false", "page"}) || x.Page.Event.ClientScript == nil {
		t.Fatal("First Page wrongly resolved/preflighted or second virtual read lost", trace, err)
	}
	b.Runtime.Life.GetPage = func() (any, error) { return nil, nil }
	b.RuntimeType = func() (*linkDesktopEventSupportType, error) { t.Fatal("Null Page must skip GetType"); return nil, nil }
	if err := linkDesktopControlValidateInputEvent(o.Dispatch, b.Runtime, o.SupportCache, b.RuntimeType, nil, nil); err != nil {
		t.Fatal(err)
	}
	reads = 0
	b.Runtime.Life.GetPage = func() (any, error) {
		reads++
		if reads == 1 {
			return page, nil
		}
		return nil, nil
	}
	b.RuntimeType = func() (*linkDesktopEventSupportType, error) { return typ, nil }
	linkDesktopCollectionTestFailure(t, linkDesktopControlValidateInputEvent(o.Dispatch, b.Runtime, o.SupportCache, b.RuntimeType, nil, nil), "NullReferenceException")
}

func TestLinkDesktopTextBoxStateBindingIncrementEvents(t *testing.T) {
	x, o, b := linkDesktopTextBoxStateTestOwner(t, "textbox-events-new", true)
	if o.Events[b.Runtime] != nil {
		t.Fatal("EventHandlerList eagerly allocated")
	}
	if err := x.Page.Owner.Controls[b.Runtime].Data.Changed(); err != nil || o.Events[b.Runtime] == nil || !b.Runtime.Life.Loading.Occasional || b.Runtime.Rare == nil {
		t.Fatal("Original no-handler event path did not allocate actual occasional event state", err)
	}
	list := o.Events[b.Runtime]
	trace := []string{}
	last := func(*linkDesktopControlRuntime, any) error { trace = append(trace, "last"); return nil }
	list.Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{
		func(*linkDesktopControlRuntime, any) error {
			trace = append(trace, "first")
			list.Handlers[linkDesktopTextChangedEventKey] = append(list.Handlers[linkDesktopTextChangedEventKey], last)
			return nil
		},
		func(*linkDesktopControlRuntime, any) error { trace = append(trace, "second"); return nil },
	}
	if err := x.Page.Owner.Controls[b.Runtime].Data.Changed(); err != nil || !slices.Equal(trace, []string{"first", "second"}) {
		t.Fatal("Delegate changes altered captured current invocation list", trace, err)
	}
	trace = nil
	if err := x.Page.Owner.Controls[b.Runtime].Data.Changed(); err != nil || !slices.Equal(trace, []string{"first", "second", "last"}) {
		t.Fatal("Next raise did not see updated delegate list", trace, err)
	}
}

func TestLinkDesktopTextBoxStateBindingIncrementOwner(t *testing.T) {
	x, o, b := linkDesktopTextBoxStateTestOwner(t, "textbox-owner-new", true)
	handler := x.Page.Owner.Controls[b.Runtime]
	if _, err := o.bindTextBox(b.Runtime); !errors.Is(err, errLinkDesktopStateObjectPending) || x.Page.Owner.Controls[b.Runtime] != handler {
		t.Fatal("Original interface bindings overwritten")
	}
	foreign := linkDesktopRuntimeTestNode(t, linkDesktopRuntimeTestOwner(), "textbox-foreign-new")
	if _, err := o.bindTextBox(foreign); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Foreign runtime Control accepted")
	}
	if _, err := linkDesktopInputDispatchPage(o.Dispatch, &linkDesktopControlTreeLoading{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unknown Page silently replaced by owner Page")
	}
}
