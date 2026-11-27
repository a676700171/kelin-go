package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Create the target at the original constructor's SubscribeLoad slot. Binding
// the returned request later does not subscribe or execute an event. Native
// Control.OnLoad/automatic hookup and the complete Page runner remain separate.
type linkDesktopAddUserBaseLoadTarget struct {
	core        *linkDesktopControlRuntime
	association *linkDesktopAddUserRequestAssociation
	runtime     *LegacySiteRuntime
	transport   *basePageHTTP
	state       *auth.LinkDesktopAddUserPageState
	base        *auth.BasePageState
	http        *WAPHomepageHTTP
	session     *ASPNETSession
	statics     *auth.LinkDesktopAddUserStatics
	connection  *repository.WAPBLLConnection
	owner       *linkDesktopControlRuntimeOwner
	life        *linkDesktopControlLifecycle
	lifeOwner   *linkDesktopControlLifecycleOwner
	loading     *linkDesktopControlTreeLoading
	treeOwner   *linkDesktopControlTreeOwner
	node        *linkDesktopControlTree
	control     *linkDesktopControlState
	started     bool
	completed   bool
	failed      bool
	failure     error
	closed      bool
}

func newLinkDesktopAddUserBaseLoadTarget(core *linkDesktopControlRuntime) (*linkDesktopAddUserBaseLoadTarget, error) {
	if core == nil || core.Owner == nil || core.Life == nil || core.Life.Loading == nil || core.Owner.Nodes[core.Life.Loading] != core {
		return nil, linkDesktopStateObjectPending("addUser Base Load original constructor target")
	}
	return &linkDesktopAddUserBaseLoadTarget{core: core}, nil
}

func (b *linkDesktopAddUserBaseLoadTarget) bind(a *linkDesktopAddUserRequestAssociation) error {
	if b == nil || b.closed || b.started || b.association != nil || b.core == nil || a == nil {
		return linkDesktopStateObjectPending("addUser Base Load constructor-issued association binding")
	}
	if err := a.requireAssociated(); err != nil {
		return err
	}
	if a.core != b.core || a.http.ended {
		return linkDesktopStateObjectPending("addUser Base Load original live core association")
	}
	b.association = a
	b.runtime, b.transport, b.state, b.base = a.runtime, a.transport, a.state, a.base
	b.http, b.session, b.statics, b.connection = a.http, a.session, a.statics, a.connection
	b.owner, b.life, b.lifeOwner, b.loading = a.owner, a.life, a.lifeOwner, a.loading
	b.treeOwner, b.node, b.control = a.treeOwner, a.node, a.control
	return nil
}

func (b *linkDesktopAddUserBaseLoadTarget) requireBound() error {
	if b == nil || b.closed || b.association == nil {
		return linkDesktopStateObjectPending("addUser Base Load live bound descriptor")
	}
	a := b.association
	if a.core != b.core || a.runtime != b.runtime || a.transport != b.transport || a.state != b.state || a.base != b.base || a.http != b.http || a.session != b.session || a.statics != b.statics || a.connection != b.connection || a.owner != b.owner || a.life != b.life || a.lifeOwner != b.lifeOwner || a.loading != b.loading || a.treeOwner != b.treeOwner || a.node != b.node || a.control != b.control {
		return linkDesktopStateObjectPending("addUser Base Load original bound identities replaced")
	}
	return a.requireAssociated()
}

// The original BasePage Load body ignores sender/args. Its target is the Page,
// not the sender. There is no caller-provided Load callback or success setter.
func (b *linkDesktopAddUserBaseLoadTarget) invoke(target, _ *linkDesktopControlRuntime, _ any) error {
	if b == nil || b.closed || b.started || b.core == nil || target != b.core || b.association == nil {
		return linkDesktopStateObjectPending("addUser Base Load actual single target invocation")
	}
	a := b.association
	if err := b.requireBound(); err != nil {
		return err
	}
	if a.http.ended {
		return ErrWAPHomepageResponseEnded
	}
	b.started = true
	defer func() {
		if !b.completed {
			b.failed = true
		}
	}()
	// Use the genuine retained derived backing. The generic loader would select
	// &transport.state and initialize the wrong Page's fields instead.
	if err := a.runtime.loadBasePageHTTPState(a.transport, a.base); err != nil {
		b.failure = err
		return err
	}
	if b.closed || b.association != a {
		b.failure = linkDesktopStateObjectPending("addUser Base Load binding closed during execution")
		return b.failure
	}
	if err := b.requireBound(); err != nil {
		b.failure = err
		return err
	}
	if a.http.ended {
		b.failure = ErrWAPHomepageResponseEnded
		return b.failure
	}
	b.completed = true
	return nil
}

// This descriptor does not own or release the request lease. The constructor
// association remains responsible for invalidating before its exact unlock.
func (b *linkDesktopAddUserBaseLoadTarget) close() {
	if b == nil || b.closed {
		return
	}
	b.closed = true
	b.core, b.association = nil, nil
	b.runtime, b.transport, b.state, b.base = nil, nil, nil, nil
	b.http, b.session, b.statics, b.connection = nil, nil, nil, nil
	b.owner, b.life, b.lifeOwner, b.loading = nil, nil, nil, nil
	b.treeOwner, b.node, b.control = nil, nil, nil
}
