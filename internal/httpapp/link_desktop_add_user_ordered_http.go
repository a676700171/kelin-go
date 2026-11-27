package httpapp

import (
	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
)

type linkDesktopAddUserOrderedHTTPConstructorSteps struct {
	PageConstructor func() (*linkDesktopControlRuntime, error)
	SubscribeLoad   func(*linkDesktopControlRuntime) error
	Prepare         func(*auth.LinkDesktopAddUserPageState, *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error)
}

// The real core Page constructor and base Load subscription run at the existing
// BasePage constructor slots, not after that constructor has returned. Generated
// ASPX constructor-tail work still precedes Session acquisition. The callbacks
// must not parse the form, run lifecycle methods or render a response here.
func (f *LegacySiteRuntime) newLinkDesktopAddUserOrderedHTTP(c *gin.Context, steps linkDesktopAddUserOrderedHTTPConstructorSteps) (*basePageHTTP, *linkDesktopAddUserOrderedConstruction, func(), error) {
	if steps.PageConstructor == nil || steps.SubscribeLoad == nil || steps.Prepare == nil {
		return nil, nil, nil, linkDesktopStateObjectPending("original compiled addUser Page constructor providers")
	}
	var ordered *linkDesktopAddUserOrderedConstruction
	var core *linkDesktopControlRuntime
	p, _, unlock, err := f.newDerivedBasePageHTTP(c, func(base auth.BasePageInitSteps) (*auth.BasePageState, error) {
		pageConstructor, subscribeLoad := base.PageConstructor, base.SubscribeLoad
		base.PageConstructor = func() error {
			if pageConstructor == nil {
				return auth.ErrBasePagePending
			}
			if err := pageConstructor(); err != nil {
				return err
			}
			var err error
			core, err = steps.PageConstructor()
			if err != nil {
				return err
			}
			if core == nil || core.Owner == nil || core.Life == nil || core.Life.Loading == nil || core.Owner.Nodes[core.Life.Loading] != core {
				return linkDesktopStateObjectPending("original core Page constructor registration")
			}
			return nil
		}
		base.SubscribeLoad = func() error {
			if err := steps.SubscribeLoad(core); err != nil {
				return err
			}
			if subscribeLoad == nil {
				return auth.ErrBasePagePending
			}
			return subscribeLoad()
		}
		state, err := auth.NewLinkDesktopAddUserPageState(f.linkDesktopAddUser, auth.LinkDesktopAddUserPageConstructorSteps{
			Config: f.WAPSettings.GetAppString, Base: base,
		})
		if err != nil {
			return nil, err
		}
		ordered, err = steps.Prepare(state, core)
		if err != nil {
			return nil, err
		}
		if ordered == nil || ordered.State != state || ordered.Page != core {
			return nil, linkDesktopStateObjectPending("original constructor returned a foreign derived Page")
		}
		if err := ordered.constructorTail(); err != nil {
			return nil, err
		}
		return state.BasePageState, nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return p, ordered, unlock, nil
}
