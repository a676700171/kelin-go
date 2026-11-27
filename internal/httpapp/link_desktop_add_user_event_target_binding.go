package httpapp

import "kelin-go/internal/auth"

// This request-local binding is a business-method selection seam, not a CLR
// method pointer, EventHandler constructor or delegate equality implementation.
// Create it for the fixed core target before generated subscriptions. Attach
// the real HTTP/Bridge context later; neither operation executes Load or Click.
type linkDesktopAddUserEventTargetBinding struct {
	core  *linkDesktopControlRuntime
	state *auth.LinkDesktopAddUserPageState
	base  *auth.BasePageState

	transport *basePageHTTP
	http      *WAPHomepageHTTP
	session   *ASPNETSession
	style     *linkDesktopAddUserOrderedStyleHost
	bridge    *linkDesktopAddUserControlBridge
	steps     auth.LinkDesktopAddUserSaveSteps
	// Mandatory: the real lifecycle assembly must verify that this SAME core,
	// derived BasePageState and transport completed the original BasePage Load
	// and reached the current event invocation. loadHandler is not that proof.
	requireInvocation func(*linkDesktopControlRuntime, *auth.LinkDesktopAddUserPageState, *basePageHTTP) error
	attached          bool
	closed            bool
}

func newLinkDesktopAddUserEventTargetBinding(core *linkDesktopControlRuntime, state *auth.LinkDesktopAddUserPageState) (*linkDesktopAddUserEventTargetBinding, error) {
	if core == nil || core.Owner == nil || core.Life == nil || core.Life.Loading == nil || core.Owner.Nodes[core.Life.Loading] != core || state == nil || state.BasePageState == nil {
		return nil, linkDesktopStateObjectPending("addUser business event fixed core/derived state")
	}
	return &linkDesktopAddUserEventTargetBinding{core: core, state: state}, nil
}

// baseState is the original derived constructor's returned backing, NOT
// &transport.state. Saving it cannot prove constructor/HTTP association; the
// required invocation gate must establish that association in the real runner.
// controls supplies only existing MessageBox/ExceptionMessage leaves. The
// original storage/model/session/date/Response steps are retained, and the
// genuine Bridge replaces only title/URL/category/editor property leaves.
func (b *linkDesktopAddUserEventTargetBinding) attach(f *LegacySiteRuntime, transport *basePageHTTP, baseState *auth.BasePageState, style *linkDesktopAddUserOrderedStyleHost, bridge *linkDesktopAddUserControlBridge, controls linkDesktopAddUserSaveControls, requireInvocation func(*linkDesktopControlRuntime, *auth.LinkDesktopAddUserPageState, *basePageHTTP) error) error {
	if b == nil || b.closed || b.attached || b.core == nil || b.state == nil || b.state.BasePageState == nil || baseState != b.state.BasePageState || f == nil || b.state.Statics != f.linkDesktopAddUser || transport == nil || transport.http == nil || transport.session == nil || !transport.loadHandler || requireInvocation == nil {
		return linkDesktopStateObjectPending("addUser business event original HTTP/session/lifecycle association")
	}
	if style == nil || style.PageRuntime != b.core || style.Page == nil || style.Page.Owner == nil || style.Page.Owner.Runtime != b.core.Owner || style.SaveReceiver == nil || bridge == nil || bridge.Page != style.Page || style.SaveReceiver.Bridge != bridge || style.SaveReceiver.Save == nil || style.SaveReceiver.Back == nil || style.SaveReceiver.Save == style.SaveReceiver.Back {
		return linkDesktopStateObjectPending("addUser business event genuine attached same-Page Bridge")
	}
	if err := b.requireAttached(style, bridge); err != nil {
		return err
	}
	steps := bridge.saveSteps(f.linkDesktopAddUserSaveSteps(transport, controls))
	b.transport, b.http, b.session = transport, transport.http, transport.session
	b.base = baseState
	b.style, b.bridge, b.steps = style, bridge, steps
	b.requireInvocation, b.attached = requireInvocation, true
	return nil
}

func (b *linkDesktopAddUserEventTargetBinding) requireAttached(style *linkDesktopAddUserOrderedStyleHost, bridge *linkDesktopAddUserControlBridge) error {
	if bridge.TextBoxes != style.TextBoxes || bridge.Dropdowns != style.Dropdowns || style.Buttons == nil || style.SaveReceiver.Save.Owner != style.Buttons || style.SaveReceiver.Back.Owner != style.Buttons || style.SaveReceiver.Dropdown == nil || style.SaveReceiver.Dropdown.Runtime != bridge.Category {
		return linkDesktopStateObjectPending("addUser business event exact typed Bridge/button bindings")
	}
	for _, control := range []*linkDesktopControlRuntime{bridge.Title, bridge.URL, bridge.Category, bridge.Editor, style.SaveReceiver.Save.Runtime, style.SaveReceiver.Back.Runtime} {
		if err := style.requireAttached(control); err != nil {
			return err
		}
	}
	return nil
}

func (b *linkDesktopAddUserEventTargetBinding) invocationSteps(target *linkDesktopControlRuntime) (auth.LinkDesktopAddUserSaveSteps, error) {
	if b == nil || b.closed || !b.attached || target == nil || target != b.core || b.state == nil || b.base == nil || b.state.BasePageState != b.base || b.transport == nil || b.transport.http != b.http || b.transport.session != b.session || b.http == nil || b.session == nil || b.requireInvocation == nil {
		return auth.LinkDesktopAddUserSaveSteps{}, linkDesktopStateObjectPending("addUser business event actual fixed-target invocation context")
	}
	if b.style == nil || b.style.PageRuntime != b.core || b.style.SaveReceiver == nil || b.style.SaveReceiver.Bridge != b.bridge || b.bridge == nil || b.bridge.Page != b.style.Page {
		return auth.LinkDesktopAddUserSaveSteps{}, linkDesktopStateObjectPending("addUser business event attached context replaced")
	}
	if err := b.requireInvocation(b.core, b.state, b.transport); err != nil {
		return auth.LinkDesktopAddUserSaveSteps{}, err
	}
	return b.steps, nil
}

// These two original bodies ignore sender/args. Their fixed target is still
// validated separately; changing the sender into a target is not permitted.
func (b *linkDesktopAddUserEventTargetBinding) clickSave(target, _ *linkDesktopControlRuntime, _ any) error {
	steps, err := b.invocationSteps(target)
	if err != nil {
		return err
	}
	// Reuse a() catch, bt_ok_Click catch and MessageBox outside both catches.
	return auth.ClickLinkDesktopAddUserSave(&b.state.LinkDesktopAddUserSaveState, steps)
}

func (b *linkDesktopAddUserEventTargetBinding) clickBack(target, _ *linkDesktopControlRuntime, _ any) error {
	steps, err := b.invocationSteps(target)
	if err != nil {
		return err
	}
	// Response is acquired before a fresh classid read by the original body;
	// storage's Response adapter retains the current page-relative Redirect.
	return auth.ClickLinkDesktopAddUserBack(&b.state.LinkDesktopAddUserSaveState, steps)
}

// Call when this request's invocation context is released. No global registry
// retains the core, transport/session or Bridge after request completion.
func (b *linkDesktopAddUserEventTargetBinding) close() {
	if b == nil {
		return
	}
	b.closed = true
	b.core, b.state, b.transport, b.http, b.session = nil, nil, nil, nil, nil
	b.base = nil
	b.style, b.bridge = nil, nil
	b.steps = auth.LinkDesktopAddUserSaveSteps{}
	b.requireInvocation = nil
}
