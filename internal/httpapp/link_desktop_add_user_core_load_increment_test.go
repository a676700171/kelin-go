package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// ALL static/native/type/virtual/constructor/HTTP and SQLmock fixtures below
// are SYNTHETIC. Tests cover NEW canonical Load body/composition, not a serving
// Page, automatic reflection hookup, native Invoke or a current business event.
type linkDesktopCoreLoadSyntheticHandler struct {
	ID int
	Fn func(*linkDesktopControlRuntime, any) error
}

func linkDesktopCoreLoadIncrementFixture(t *testing.T) (*linkDesktopAddUserCoreLoadHost, *linkDesktopControlRuntime, *linkDesktopInputEventKey) {
	t.Helper()
	_, fields, r := linkDesktopSharedFieldsFirstFixture(t)
	h, err := newLinkDesktopAddUserCoreLoadHost(fields, linkDesktopAddUserCoreLoadSteps{})
	if err != nil {
		t.Fatal(err)
	}
	key := &linkDesktopInputEventKey{marker: 91}
	h.Steps.EventLoad = func() (any, error) { return key, nil }
	h.Steps.IsEventHandler = func(value any) (any, error) {
		if d, ok := value.(*linkDesktopCoreLoadSyntheticHandler); ok && d != nil {
			return d, nil
		}
		return nil, nil
	}
	h.Steps.InvokeEventHandler = func(value any, sender *linkDesktopControlRuntime, args any) error {
		return value.(*linkDesktopCoreLoadSyntheticHandler).Fn(sender, args)
	}
	if err := bindLinkDesktopAddUserCoreLoadEventTable(h, linkDesktopEventHandlerListSteps{}); err != nil {
		t.Fatal(err)
	}
	return h, r, key
}

func TestAddUserCoreLoadIncrementNoEventsNoAllocation(t *testing.T) {
	h, r, _ := linkDesktopCoreLoadIncrementFixture(t)
	h.Fields.Steps.NewEvents = func() (any, error) { t.Fatal("OnLoad allocated Events"); return nil, nil }
	h.Steps = linkDesktopAddUserCoreLoadSteps{}
	if err := h.onLoad(r, nil); err != nil || h.Fields.Controls[r].Occasional != nil {
		t.Fatal("empty OnLoad needed lazy providers or allocated fields", err)
	}
	fields := newLinkDesktopAddUserOccasionalFields()
	h.Fields.Controls[r].Occasional = fields
	if err := h.onLoad(r, struct{}{}); err != nil || fields.Events != nil || fields.RareFields != nil || fields.Controls != nil || r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		t.Fatal("null Events OnLoad changed canonical or split state", err)
	}
}

func TestAddUserCoreLoadIncrementAccessorCapturedOrder(t *testing.T) {
	h, r, key := linkDesktopCoreLoadIncrementFixture(t)
	trace := []string{}
	table := newLinkDesktopEventHandlerList(linkDesktopEventHandlerListSteps{ReferenceEqual: linkDesktopInputEventKeyReferenceEqual})
	h.Fields.Steps.NewEvents = func() (any, error) { trace = append(trace, "new"); return table, nil }
	replacement := newLinkDesktopAddUserOccasionalFields()
	h.Steps.EventLoad = func() (any, error) {
		trace = append(trace, "key")
		h.Fields.Controls[r].Occasional = replacement
		return key, nil
	}
	d := &linkDesktopCoreLoadSyntheticHandler{ID: 1}
	if err := h.addLoad(r, d); err != nil || table.Head == nil || table.Head.Handler != d || !slices.Equal(trace, []string{"new", "key"}) || replacement.Events != nil {
		t.Fatal("accessor did not retain get_Events table before static", err, trace)
	}
	entry := table.Head
	replacement.Events = table
	boom := errors.New("SYNTHETIC Remove failure")
	table.Steps.Remove = func(source, value any) (any, error) {
		if source != d || value != nil {
			t.Fatal("accessor invented a null-handler gate")
		}
		table.Head = nil
		return nil, boom
	}
	if err := h.removeLoad(r, nil); err != boom || entry.Handler != d || table.Head != nil {
		t.Fatal("Remove lost exact failure/earlier effects", err)
	}
	staticBoom := errors.New("SYNTHETIC static failure")
	h.Steps.EventLoad = func() (any, error) { return nil, staticBoom }
	if err := h.addLoad(r, d); err != staticBoom || replacement.Events != table {
		t.Fatal("static failure rewound earlier get_Events", err)
	}
	h.Fields.Controls[r].Occasional = nil
	h.Fields.Steps.NewEvents = func() (any, error) { return nil, boom }
	h.Steps.EventLoad = func() (any, error) { t.Fatal("failed newobj reached static"); return nil, nil }
	if err := h.removeLoad(r, d); err != boom || h.Fields.Controls[r].Occasional == nil || h.Fields.Controls[r].Occasional.Events != nil {
		t.Fatal("failed get_Events changed ordering or rolled back Ensure", err)
	}
}

func TestAddUserCoreLoadIncrementOnLoadTableSnapshot(t *testing.T) {
	h, r, key := linkDesktopCoreLoadIncrementFixture(t)
	d := &linkDesktopCoreLoadSyntheticHandler{ID: 1}
	args := &struct{ ID int }{3}
	if err := h.addLoad(r, d); err != nil {
		t.Fatal(err)
	}
	table := h.Fields.Controls[r].Occasional.Events
	trace := []string{}
	h.Fields.Steps.NewEvents = func() (any, error) { t.Fatal("OnLoad called allocating Events"); return nil, nil }
	h.Steps.EventLoad = func() (any, error) {
		trace = append(trace, "key")
		h.Fields.Controls[r].Occasional = nil
		return key, nil
	}
	h.Steps.EventItem = func(actual, actualKey any) (any, error) {
		trace = append(trace, "item")
		if actual != table || actualKey != key {
			t.Fatal("OnLoad redirected its captured table/key")
		}
		return linkDesktopEventHandlerListItem(actual, actualKey)
	}
	d.Fn = func(sender *linkDesktopControlRuntime, value any) error {
		trace = append(trace, "invoke")
		if sender != r || value != args {
			t.Fatal("OnLoad changed sender/args")
		}
		return nil
	}
	if err := h.onLoad(r, args); err != nil || !slices.Equal(trace, []string{"key", "item", "invoke"}) || h.Fields.Controls[r].Occasional != nil {
		t.Fatal("OnLoad reread fields after static side effect", err, trace)
	}
}

func TestAddUserCoreLoadIncrementIsInstDelegateSnapshot(t *testing.T) {
	h, r, key := linkDesktopCoreLoadIncrementFixture(t)
	if err := h.addLoad(r, &struct{ ID int }{1}); err != nil {
		t.Fatal(err)
	}
	h.Steps.InvokeEventHandler = func(any, *linkDesktopControlRuntime, any) error { t.Fatal("isinst wrong type invoked"); return nil }
	if err := h.onLoad(r, nil); err != nil {
		t.Fatal("isinst became castclass", err)
	}
	table := h.Fields.Controls[r].Occasional.Events.(*linkDesktopEventHandlerList)
	table.Head.Handler = nil
	if err := h.onLoad(r, nil); err != nil {
		t.Fatal("isinst null became an error", err)
	}
	d, later := &linkDesktopCoreLoadSyntheticHandler{ID: 2}, &linkDesktopCoreLoadSyntheticHandler{ID: 3}
	table.Head.Handler = d
	h.Steps.IsEventHandler = func(value any) (any, error) {
		if value != d {
			t.Fatal("Item delegate snapshot differs")
		}
		table.Head.Handler = later
		return d, nil
	}
	calls := 0
	h.Steps.InvokeEventHandler = func(value any, sender *linkDesktopControlRuntime, args any) error {
		calls++
		if value != d || sender != r || args != key {
			t.Fatal("Invoke reread the replaced delegate")
		}
		return nil
	}
	if err := h.onLoad(r, key); err != nil || calls != 1 || table.Head.Handler != later {
		t.Fatal("captured delegate invocation differs", err)
	}
}

func TestAddUserCoreLoadIncrementProviderErrorsAndPanic(t *testing.T) {
	for _, stage := range []string{"static", "item", "type", "invoke", "panic"} {
		h, r, _ := linkDesktopCoreLoadIncrementFixture(t)
		r.Life.Loading.Node.Control.State = 4
		d := &linkDesktopCoreLoadSyntheticHandler{ID: 1}
		if err := h.addLoad(r, d); err != nil {
			t.Fatal(err)
		}
		boom := errors.New("SYNTHETIC " + stage)
		called := 0
		switch stage {
		case "static":
			h.Steps.EventLoad = func() (any, error) { called++; return nil, boom }
		case "item":
			h.Steps.EventItem = func(any, any) (any, error) { called++; return nil, boom }
		case "type":
			h.Steps.IsEventHandler = func(any) (any, error) { called++; return nil, boom }
		case "invoke":
			h.Steps.InvokeEventHandler = func(any, *linkDesktopControlRuntime, any) error { called++; return boom }
		case "panic":
			h.Steps.InvokeEventHandler = func(any, *linkDesktopControlRuntime, any) error { called++; panic(boom) }
		}
		load := func() error {
			return h.Fields.loadRecursive(r, linkDesktopAddUserSharedLoadSteps{EventArgsEmpty: func() (any, error) { return nil, nil }, OnLoadVirtual: h.onLoad})
		}
		if stage == "panic" {
			func() {
				defer func() {
					if recover() != boom {
						t.Fatal("exact panic was swallowed/changed")
					}
				}()
				_ = load()
				t.Fatal("panic provider returned normally")
			}()
		} else if err := load(); err != boom {
			t.Fatal("exact provider error changed", stage, err)
		}
		if called != 1 || r.Life.Loading.Node.Control.State != 4 || h.Fields.Controls[r].Occasional.Events == nil {
			t.Fatal("failed dispatch retried, advanced state or rewound fields", stage)
		}
	}
	for _, stage := range []string{"static", "item", "type", "invoke"} {
		h, r, _ := linkDesktopCoreLoadIncrementFixture(t)
		if err := h.addLoad(r, &linkDesktopCoreLoadSyntheticHandler{ID: 1}); err != nil {
			t.Fatal(err)
		}
		switch stage {
		case "static":
			h.Steps.EventLoad = nil
		case "item":
			h.Steps.EventItem = nil
		case "type":
			h.Steps.IsEventHandler = nil
		case "invoke":
			h.Steps.InvokeEventHandler = nil
		}
		if err := h.onLoad(r, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
			t.Fatal("missing reached provider became success", stage, err)
		}
	}
}

func TestAddUserCoreLoadIncrementStaticReferenceIdentity(t *testing.T) {
	h, r, key := linkDesktopCoreLoadIncrementFixture(t)
	d := &linkDesktopCoreLoadSyntheticHandler{ID: 1}
	if err := h.addLoad(r, d); err != nil {
		t.Fatal(err)
	}
	clone := &linkDesktopInputEventKey{marker: key.marker}
	h.Steps.EventLoad = func() (any, error) { return clone, nil }
	h.Steps.InvokeEventHandler = func(any, *linkDesktopControlRuntime, any) error {
		t.Fatal("same marker became same static object")
		return nil
	}
	if err := h.onLoad(r, nil); err != nil {
		t.Fatal(err)
	}
	other, rr, _ := linkDesktopCoreLoadIncrementFixture(t)
	other.Steps.EventLoad = func() (any, error) { return key, nil }
	if err := other.addLoad(rr, d); err != nil {
		t.Fatal(err)
	}
	if other.Fields.Controls[rr].Occasional.Events.(*linkDesktopEventHandlerList).Head.Key != key {
		t.Fatal("second request manufactured a different static identity")
	}
	h.Steps.EventLoad = func() (any, error) { return "EventLoad", nil }
	if err := h.onLoad(r, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("string/value identity was guessed", err)
	}
}

func TestAddUserCoreLoadIncrementAdapterConcreteVirtual(t *testing.T) {
	h, r, key := linkDesktopCoreLoadIncrementFixture(t)
	adapter := &linkDesktopControlTreeAdapter{}
	trace := []string{}
	h.Steps.AdapterControl = func(a *linkDesktopControlTreeAdapter) (*linkDesktopControlRuntime, error) {
		trace = append(trace, "get")
		if a != adapter {
			t.Fatal("adapter getter receiver changed")
		}
		return r, nil
	}
	h.Steps.OnLoadVirtual = func(actual *linkDesktopControlRuntime, args any) error {
		trace = append(trace, "override")
		if actual != r || args != key {
			t.Fatal("adapter lost concrete receiver/args")
		}
		return nil // SYNTHETIC override deliberately does not call base OnLoad.
	}
	h.Steps.EventLoad = func() (any, error) { t.Fatal("adapter forced override through base"); return nil, nil }
	if err := h.adapterOnLoad(adapter, key); err != nil || !slices.Equal(trace, []string{"get", "override"}) {
		t.Fatal(err, trace)
	}
	boom := errors.New("SYNTHETIC getter failure")
	h.Steps.AdapterControl = func(*linkDesktopControlTreeAdapter) (*linkDesktopControlRuntime, error) { return nil, boom }
	if err := h.adapterOnLoad(adapter, key); err != boom {
		t.Fatal("getter error changed", err)
	}
	h.Steps.AdapterControl = func(*linkDesktopControlTreeAdapter) (*linkDesktopControlRuntime, error) { return nil, nil }
	if err := h.adapterOnLoad(adapter, key); err == nil {
		t.Fatal("null getter result reached virtual call")
	}
	if err := h.adapterOnLoad(nil, key); err == nil {
		t.Fatal("null adapter accepted")
	}
}

func linkDesktopCoreLoadAssociatedIncrementFixture(t *testing.T) (*linkDesktopRequestAssociationIncrementFixture, *linkDesktopAddUserRequestAssociation, *linkDesktopAddUserBaseLoadTarget, *linkDesktopAddUserCoreLoadHost) {
	t.Helper()
	x := linkDesktopNewRequestAssociationIncrementFixture(t)
	h, r, _ := linkDesktopCoreLoadIncrementFixture(t)
	x.core = r
	r.Life.Loading.Node.Control.State = 4
	var target *linkDesktopAddUserBaseLoadTarget
	x.steps.PageConstructor = func() (*linkDesktopControlRuntime, error) { return r, nil }
	x.steps.SubscribeLoad = func(actual *linkDesktopControlRuntime) error {
		if actual != r || x.sessionCalls != 0 {
			t.Fatal("subscription moved after constructor/session")
		}
		var err error
		target, err = newLinkDesktopAddUserBaseLoadTarget(actual)
		if err != nil {
			return err
		}
		d := &linkDesktopCoreLoadSyntheticHandler{ID: 1, Fn: func(sender *linkDesktopControlRuntime, args any) error { return target.invoke(r, sender, args) }}
		return h.addLoad(actual, d)
	}
	x.steps.Prepare = func(state *auth.LinkDesktopAddUserPageState, actual *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
		if actual != r || target == nil || target.association != nil || x.sessionCalls != 0 {
			t.Fatal("Prepare recreated or prematurely bound target")
		}
		x.derived = state
		return newLinkDesktopAddUserOrderedConstruction(state, actual, linkDesktopAddUserOrderedConstructionSteps{
			SetTextProperty: func(receiver *linkDesktopControlRuntime, method string, value legacy.Text) error {
				if receiver != r || method != "TemplateControl.set_AppRelativeVirtualPath" || value.String() != "~/link/addUser.aspx" {
					t.Fatal("constructor tail changed")
				}
				return nil
			},
			Initialized: func() (bool, error) { return true, nil },
		})
	}
	a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
	if err != nil {
		t.Fatal(err)
	}
	if target == nil || target.started || target.completed {
		t.Fatal("subscription executed Base Load")
	}
	if err := target.bind(a); err != nil {
		a.close()
		t.Fatal(err)
	}
	t.Cleanup(func() { target.close(); a.close() })
	return x, a, target, h
}

func TestAddUserCoreLoadIncrementConstructorDispatchBase(t *testing.T) {
	x, a, target, h := linkDesktopCoreLoadAssociatedIncrementFixture(t)
	entry := linkDesktopRequestAssociationIncrementEntry(t, a)
	if err := h.Fields.loadRecursive(a.core, linkDesktopAddUserSharedLoadSteps{EventArgsEmpty: func() (any, error) { return nil, nil }, OnLoadVirtual: h.onLoad}); err != nil {
		t.Fatal(err)
	}
	if !target.completed || target.failed || a.base != x.derived.BasePageState || a.base == &a.transport.state || a.base.SiteID.String() != "1000" || a.base.HTTPStart.String() != "http://127.0.0.1:8080/" || a.core.Life.Loading.Node.Control.State != 5 {
		t.Fatal("canonical event did not invoke retained derived Base Load")
	}
	if x.http.context.Request.Form != nil || x.http.context.Request.PostForm != nil || a.http.ended || x.recorder.Body.Len() != 0 {
		t.Fatal("Base Load became current submit/render")
	}
	business, err := newLinkDesktopAddUserEventTargetBinding(a.core, a.state)
	if err != nil {
		t.Fatal(err)
	}
	defer business.close()
	if err := business.clickBack(a.core, a.core, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Base completed alone authorized business event", err)
	}
	linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
	x.checkSQL()
}

func TestAddUserCoreLoadIncrementOwnershipAndFreshBinding(t *testing.T) {
	if _, err := newLinkDesktopAddUserCoreLoadHost(nil, linkDesktopAddUserCoreLoadSteps{}); err == nil {
		t.Fatal("nil field host accepted")
	}
	h, r, _ := linkDesktopCoreLoadIncrementFixture(t)
	if err := bindLinkDesktopAddUserCoreLoadEventTable(h, linkDesktopEventHandlerListSteps{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("table binding overwritten", err)
	}
	if err := h.onLoad(nil, nil); err == nil {
		t.Fatal("null Control accepted")
	}
	if err := h.addLoad(&linkDesktopControlRuntime{}, nil); err == nil {
		t.Fatal("foreign Control accepted")
	}
	other, rr, _ := linkDesktopCoreLoadIncrementFixture(t)
	if err := h.onLoad(rr, nil); err == nil || other.Fields.Controls[rr].Occasional != nil || h.Fields.Controls[r].Occasional != nil {
		t.Fatal("foreign host allocated or imported state", err)
	}
	var absent *linkDesktopAddUserCoreLoadHost
	if err := absent.addLoad(r, nil); err == nil {
		t.Fatal("nil execution host accepted")
	}
}

func TestAddUserCoreLoadIncrementTerminalDispatchKeepsLease(t *testing.T) {
	for _, mode := range []string{"end", "pending", "closed"} {
		x, a, target, h := linkDesktopCoreLoadAssociatedIncrementFixture(t)
		entry := linkDesktopRequestAssociationIncrementEntry(t, a)
		switch mode {
		case "end":
			x.runtime.statics.CloseTip = legacy.TextFromString("SYNTHETIC terminal")
		case "pending":
			x.runtime.statics.InOpen = legacy.TextFromString("0")
		case "closed":
			target.close()
		}
		err := h.Fields.loadRecursive(a.core, linkDesktopAddUserSharedLoadSteps{EventArgsEmpty: func() (any, error) { return nil, nil }, OnLoadVirtual: h.onLoad})
		if err == nil || target.completed || a.core.Life.Loading.Node.Control.State != 4 {
			t.Fatal("failed target advanced Load", mode, err)
		}
		if mode == "end" && (err != ErrWAPHomepageResponseEnded || !a.http.ended || !target.failed) {
			t.Fatal("End became normal success", err)
		}
		if mode == "pending" && (err != auth.ErrBasePagePending || a.http.ended || !target.failed) {
			t.Fatal("pending SQL branch was bypassed", err)
		}
		if retry := h.onLoad(a.core, nil); retry == nil || target.completed {
			t.Fatal("closed/failed target retried as success", mode, retry)
		}
		linkDesktopBaseLoadTargetIncrementLeaseHeld(t, entry)
		x.checkSQL()
	}
}
