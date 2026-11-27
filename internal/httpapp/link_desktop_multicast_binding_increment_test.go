package httpapp

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/auth"
)

// Receiver/type/lifecycle callbacks here are SYNTHETIC, not native EventHandler
// construction/equality/Invoke or actual Page Load/HTTP/save acceptance.
func TestLinkDesktopMulticastBodyFirstEntryFactoryRouting(t *testing.T) {
	receiver, value := &struct{ ID int }{1}, &struct{ ID int }{2}
	trace := []string{}
	body := linkDesktopMulticastBodySteps{
		InternalEqualTypes: func(a, b any) (bool, error) {
			trace = append(trace, "types")
			if a != receiver || b != value {
				t.Fatal("entry native arguments changed")
			}
			return true, nil
		},
		IsMulticast: func(v any) (any, error) {
			trace = append(trace, "is-multicast")
			if v != value {
				t.Fatal("effective Remove body received a changed value")
			}
			return nil, nil
		},
	}
	steps := linkDesktopEventHandlerDelegateEntrySteps(body, func(v any) error {
		trace = append(trace, "dispatch")
		if v != receiver {
			t.Fatal("virtual dispatch changed the retained receiver")
		}
		return nil
	})
	if got, err := linkDesktopDelegateCombine(receiver, nil, steps); err != nil || got != receiver || !slices.Equal(trace, []string{"dispatch"}) {
		t.Fatal("effective Combine right-null branch invented an entry type precheck")
	}
	trace = nil
	if got, err := linkDesktopDelegateRemove(receiver, value, steps); err != nil || got != receiver || !slices.Equal(trace, []string{"types", "dispatch", "is-multicast"}) {
		t.Fatal("entry-to-effective Remove route reordered native/virtual/body operations")
	}
	trace = nil
	if got, err := linkDesktopDelegateCombine(nil, value, linkDesktopEventHandlerDelegateEntrySteps(body, nil)); err != nil || got != value || len(trace) != 0 {
		t.Fatal("left-null entry reached a missing effective type provider")
	}
	if _, err := linkDesktopDelegateCombine(receiver, nil, linkDesktopEventHandlerDelegateEntrySteps(body, nil)); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("missing native receiver type binding guessed an EventHandler")
	}
}

func TestLinkDesktopAddUserEventTargetFirstGateAndRelease(t *testing.T) {
	tree := &linkDesktopControlTreeOwner{}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree}
	owner := &linkDesktopControlRuntimeOwner{Lifecycle: life}
	provider, err := newLinkDesktopAddUserOrderedProvider(owner, linkDesktopAddUserOrderedProviderSteps{})
	if err != nil {
		t.Fatal(err)
	}
	core, err := provider.allocate(linkDesktopAddUserOrderedHtmlForm)
	if err != nil {
		t.Fatal(err)
	}
	state := &auth.LinkDesktopAddUserPageState{BasePageState: &auth.BasePageState{}}
	binding, err := newLinkDesktopAddUserEventTargetBinding(core.Runtime, state)
	if err != nil || binding.core != core.Runtime || binding.state != state {
		t.Fatal("fixed target/derived backing changed")
	}
	if err := binding.clickSave(core.Runtime, nil, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("unattached save reached business logic")
	}
	if err := binding.clickBack(core.Runtime, nil, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("unattached back reached Response/static reads")
	}
	if err := binding.attach(nil, nil, state.BasePageState, nil, nil, linkDesktopAddUserSaveControls{}, nil); !errors.Is(err, errLinkDesktopStateObjectPending) || binding.attached {
		t.Fatal("missing association became attached")
	}
	// Explicit synthetic context tests only the invocation gate; it is not an
	// attach() result or an assertion that original Load completed.
	transport := &basePageHTTP{}
	gateFailure := errors.New("synthetic original lifecycle gate failure")
	gateCalls := 0
	binding.base, binding.transport = state.BasePageState, transport
	binding.http, binding.session = &WAPHomepageHTTP{}, &ASPNETSession{}
	transport.http, transport.session = binding.http, binding.session
	binding.style = &linkDesktopAddUserOrderedStyleHost{PageRuntime: core.Runtime, Page: &linkDesktopPageDispatch{}, SaveReceiver: &linkDesktopAddUserStyleTreeHost{}}
	binding.bridge = &linkDesktopAddUserControlBridge{Page: binding.style.Page}
	binding.style.SaveReceiver.Bridge = binding.bridge
	binding.requireInvocation = func(c *linkDesktopControlRuntime, s *auth.LinkDesktopAddUserPageState, p *basePageHTTP) error {
		gateCalls++
		if c != core.Runtime || s != state || p != transport {
			t.Fatal("invocation gate received another target/state/session context")
		}
		return gateFailure
	}
	binding.attached = true
	if err := binding.clickSave(core.Runtime, nil, nil); err != gateFailure {
		t.Fatal("save skipped or replaced the mandatory gate failure")
	}
	if err := binding.clickBack(core.Runtime, nil, nil); err != gateFailure || gateCalls != 2 {
		t.Fatal("back skipped the mandatory gate")
	}
	state.BasePageState = &auth.BasePageState{}
	if err := binding.clickSave(core.Runtime, nil, nil); !errors.Is(err, errLinkDesktopStateObjectPending) || gateCalls != 2 {
		t.Fatal("changed derived backing reached gate/business logic")
	}
	binding.close()
	if !binding.closed || binding.core != nil || binding.state != nil || binding.transport != nil || binding.http != nil || binding.session != nil || binding.bridge != nil || binding.base != nil || binding.requireInvocation != nil {
		t.Fatal("request release retained its invocation context")
	}
	if err := binding.clickBack(core.Runtime, nil, nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("released request remained callable")
	}
}
