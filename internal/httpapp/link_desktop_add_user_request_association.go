package httpapp

import (
	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Established by construction flow, not flags supplied by a submit caller. This
// association owns the actual acquired request lease; it does not prove Load,
// a native delegate invocation or the Page lifecycle has run.
type linkDesktopAddUserRequestAssociation struct {
	runtime    *LegacySiteRuntime
	transport  *basePageHTTP
	ordered    *linkDesktopAddUserOrderedConstruction
	state      *auth.LinkDesktopAddUserPageState
	base       *auth.BasePageState
	core       *linkDesktopControlRuntime
	owner      *linkDesktopControlRuntimeOwner
	life       *linkDesktopControlLifecycle
	lifeOwner  *linkDesktopControlLifecycleOwner
	loading    *linkDesktopControlTreeLoading
	treeOwner  *linkDesktopControlTreeOwner
	node       *linkDesktopControlTree
	control    *linkDesktopControlState
	statics    *auth.LinkDesktopAddUserStatics
	connection *repository.WAPBLLConnection
	http       *WAPHomepageHTTP
	session    *ASPNETSession
	release    func()
	closed     bool
}

// Wrap the original ordered constructor, observing its actual Prepare tuple.
// It still performs constructorTail BEFORE acquiring session and runs no Load,
// form parser, business handler or new direct POST -> Save branch.
func (f *LegacySiteRuntime) newLinkDesktopAddUserAssociatedHTTP(c *gin.Context, steps linkDesktopAddUserOrderedHTTPConstructorSteps) (*linkDesktopAddUserRequestAssociation, error) {
	if f == nil || steps.Prepare == nil {
		return nil, linkDesktopStateObjectPending("actual addUser request constructor association")
	}
	prepare := steps.Prepare
	var state *auth.LinkDesktopAddUserPageState
	var base *auth.BasePageState
	var core *linkDesktopControlRuntime
	var prepared *linkDesktopAddUserOrderedConstruction
	steps.Prepare = func(s *auth.LinkDesktopAddUserPageState, r *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
		state, core = s, r
		if s != nil {
			base = s.BasePageState
		}
		value, err := prepare(s, r)
		if err == nil {
			prepared = value
		}
		return value, err
	}
	transport, ordered, release, err := f.newLinkDesktopAddUserOrderedHTTP(c, steps)
	if err != nil {
		return nil, err
	}
	if release == nil {
		return nil, linkDesktopStateObjectPending("actual addUser acquired session lease")
	}
	if transport == nil || ordered == nil || ordered != prepared || ordered.State != state || ordered.Page != core || state == nil || state.BasePageState == nil || core == nil || core.Life == nil || core.Life.Loading == nil || core.Life.Loading.Node == nil || core.Life.Loading.Node.Control == nil {
		release()
		return nil, linkDesktopStateObjectPending("actual addUser returned constructor tuple differs")
	}
	a := &linkDesktopAddUserRequestAssociation{
		runtime: f, transport: transport, ordered: ordered, state: state, base: base,
		core: core, life: core.Life, loading: core.Life.Loading, control: core.Life.Loading.Node.Control,
		owner: core.Owner, lifeOwner: core.Life.Owner, treeOwner: core.Life.Loading.Owner, node: core.Life.Loading.Node,
		statics: state.Statics, connection: transport.owner,
		http: transport.http, session: transport.session, release: release,
	}
	if err := a.requireAssociated(); err != nil {
		a.close()
		return nil, err
	}
	return a, nil
}

func (a *linkDesktopAddUserRequestAssociation) requireAssociated() error {
	if a == nil || a.closed || a.release == nil || a.runtime == nil || a.transport == nil || a.ordered == nil || a.state == nil || a.base == nil || a.core == nil || a.owner == nil || a.life == nil || a.lifeOwner == nil || a.loading == nil || a.treeOwner == nil || a.node == nil || a.control == nil || a.statics == nil || a.connection == nil || a.http == nil || a.session == nil {
		return linkDesktopStateObjectPending("live actual addUser request association")
	}
	if a.state.BasePageState != a.base || a.base == &a.transport.state || a.state.Statics != a.statics || a.runtime.linkDesktopAddUser != a.statics || a.ordered.State != a.state || a.ordered.Page != a.core || a.transport.owner != a.connection || a.transport.http != a.http || a.transport.session != a.session || !a.transport.loadHandler {
		return linkDesktopStateObjectPending("addUser original derived backing/HTTP/session association replaced")
	}
	if a.core.Owner != a.owner || a.core.Life != a.life || a.life.Owner != a.lifeOwner || a.life.Loading != a.loading || a.loading.Owner != a.treeOwner || a.loading.Node != a.node || a.node.Control != a.control || a.owner.Nodes[a.loading] != a.core || a.owner.Lifecycle != a.lifeOwner || a.lifeOwner.Nodes[a.loading] != a.life || a.lifeOwner.TreeOwner != a.treeOwner || a.treeOwner.Nodes[a.node] != a.loading {
		return linkDesktopStateObjectPending("addUser original core/lifecycle/control owner association replaced")
	}
	return nil
}

// Invalidate first, then release exactly the constructor's lease. Preserve a
// release panic rather than swallowing it or trying a second unlock.
func (a *linkDesktopAddUserRequestAssociation) close() {
	if a == nil || a.closed {
		return
	}
	a.closed = true
	release := a.release
	a.runtime, a.transport, a.ordered, a.state, a.base = nil, nil, nil, nil, nil
	a.core, a.life, a.loading, a.control = nil, nil, nil, nil
	a.owner, a.lifeOwner, a.treeOwner, a.node = nil, nil, nil, nil
	a.statics, a.connection = nil, nil
	a.http, a.session, a.release = nil, nil, nil
	if release != nil {
		release()
	}
}
