package httpapp

import (
	"errors"

	"kelin-go/internal/legacy"
)

// The string formatter is a separate boundary from the unauthenticated wire
// codec. No default codec, MAC bypass, or HTTP activation is installed here.
type linkDesktopPersisterFormatter struct {
	Serialize   func(any) (legacy.Text, error)
	Deserialize func(legacy.Text) (any, error)
}

type linkDesktopPagePersisterOwner struct {
	ControlState *linkDesktopControlStateLoadOwner
	Pages        map[*linkDesktopControlStateLoadPage]*linkDesktopPagePersisterPage
	Adapters     map[*linkDesktopControlTreeAdapter]*linkDesktopPagePersisterAdapter
}

type linkDesktopPagePersisterAdapter struct {
	Page              *linkDesktopPagePersisterPage
	Services          *linkDesktopPageServiceAdapter
	BasePageAdapter   bool
	GetStatePersister func() (*linkDesktopPageStatePersister, error)
}

type linkDesktopPagePersisterPage struct {
	Owner               *linkDesktopPagePersisterOwner
	ControlState        *linkDesktopControlStateLoadPage
	Adapter             *linkDesktopPagePersisterAdapter
	Persister           *linkDesktopPageStatePersister
	ClientState         legacy.Text
	RequestValues       func() (any, error)
	RequestViewState    func() (legacy.Text, error)
	CreateFormatter     func() (*linkDesktopPersisterFormatter, error)
	ThrowViewStateError func(error, legacy.Text) error
}

type linkDesktopPageStatePersister struct {
	Page         *linkDesktopPagePersisterPage
	ViewState    any
	ControlState any
	Formatter    *linkDesktopPersisterFormatter
	Load         func() error
	Save         func() error
}

// Match only the immediate InnerException's CLR type, including derived
// ViewStateException types; errors.As would incorrectly search deeper causes.
type linkDesktopPersisterViewStateException interface {
	error
	isLinkDesktopViewStateException()
}

func newLinkDesktopPagePersisterOwner(controlState *linkDesktopControlStateLoadOwner) (*linkDesktopPagePersisterOwner, error) {
	if controlState == nil {
		return nil, linkDesktopStateObjectPending("Page persister ControlState owner missing")
	}
	return &linkDesktopPagePersisterOwner{ControlState: controlState, Pages: make(map[*linkDesktopControlStateLoadPage]*linkDesktopPagePersisterPage), Adapters: make(map[*linkDesktopControlTreeAdapter]*linkDesktopPagePersisterAdapter)}, nil
}

func (o *linkDesktopPagePersisterOwner) bindPage(page *linkDesktopControlStateLoadPage) (*linkDesktopPagePersisterPage, error) {
	if page == nil || page.Owner != o.ControlState || o.Pages[page] != nil {
		return nil, linkDesktopStateObjectPending("Page persister owner mismatch/duplicate")
	}
	services := page.Page
	if services.PersisterControlState != nil || services.PageAdapter != nil {
		return nil, linkDesktopStateObjectPending("Page persister service callbacks already owned")
	}
	p := &linkDesktopPagePersisterPage{Owner: o, ControlState: page}
	o.Pages[page] = p
	services.PersisterControlState = func() (any, error) {
		state, err := p.statePersister()
		if err != nil {
			return nil, err
		}
		return state.ControlState, nil
	}
	services.PageAdapter = func() (*linkDesktopPageServiceAdapter, error) {
		adapter, err := p.pageAdapter()
		if err != nil || adapter == nil {
			return nil, err
		}
		if adapter.Services == nil {
			return nil, linkDesktopStateObjectPending("PageAdapter shared service binding missing")
		}
		return adapter.Services, nil
	}
	return p, nil
}

// A nil PageAdapter explicitly declares a known non-PageAdapter runtime type.
// An unregistered backing adapter has unknown type and remains pending.
func (o *linkDesktopPagePersisterOwner) bindAdapter(backing *linkDesktopControlTreeAdapter, adapter *linkDesktopPagePersisterAdapter) error {
	if backing == nil {
		return linkDesktopStateObjectPending("PageAdapter backing identity missing")
	}
	if _, exists := o.Adapters[backing]; exists {
		return linkDesktopStateObjectPending("PageAdapter backing identity already owned")
	}
	if adapter != nil && (adapter.Page == nil || adapter.Page.Owner != o) {
		return linkDesktopStateObjectPending("PageAdapter Page owner mismatch")
	}
	o.Adapters[backing] = adapter
	return nil
}

func (p *linkDesktopPagePersisterPage) pageAdapter() (*linkDesktopPagePersisterAdapter, error) {
	if p.Adapter == nil {
		control := p.ControlState.Page.Control
		if control.ResolveAdapter == nil {
			return nil, linkDesktopStateObjectPending("Page.ResolveAdapter virtual dispatch")
		}
		// Page discards the virtual return; Control.get_Adapter does not.
		if _, err := control.ResolveAdapter(); err != nil {
			return nil, err
		}
		backing := control.Runtime.Life.Loading.Node.Adapter
		if backing == nil {
			return nil, nil
		}
		adapter, known := p.Owner.Adapters[backing]
		if !known {
			return nil, linkDesktopStateObjectPending("PageAdapter backing runtime type")
		}
		if adapter == nil {
			return nil, linkDesktopStateFailure("InvalidCastException", "Page.get_PageAdapter")
		}
		p.Adapter = adapter
	}
	return p.Adapter, nil
}

func (p *linkDesktopPagePersisterPage) statePersister() (*linkDesktopPageStatePersister, error) {
	if p.Persister == nil {
		adapter, err := p.pageAdapter()
		if err != nil {
			return nil, err
		}
		if adapter != nil {
			var persister *linkDesktopPageStatePersister
			if adapter.GetStatePersister != nil {
				persister, err = adapter.GetStatePersister()
			} else if adapter.BasePageAdapter {
				persister, err = newLinkDesktopHiddenFieldPersister(adapter.Page)
			} else {
				err = linkDesktopStateObjectPending("derived PageAdapter.GetStatePersister")
			}
			if err != nil {
				return nil, err
			}
			p.Persister = persister
		}
		// Re-read the cache after adapter dispatch: it can return null or have
		// side effects, and its return assignment precedes the fallback.
		if p.Persister == nil {
			persister, err := newLinkDesktopHiddenFieldPersister(p)
			if err != nil {
				return nil, err
			}
			p.Persister = persister
		}
	}
	return p.Persister, nil
}

func newLinkDesktopHiddenFieldPersister(page *linkDesktopPagePersisterPage) (*linkDesktopPageStatePersister, error) {
	if page == nil {
		return nil, linkDesktopStateFailure("ArgumentNullException", "PageStatePersister page")
	}
	p := &linkDesktopPageStatePersister{Page: page}
	p.Load, p.Save = p.hiddenLoad, p.hiddenSave
	return p, nil
}

func (p *linkDesktopPageStatePersister) stateFormatter() (*linkDesktopPersisterFormatter, error) {
	if p.Formatter == nil {
		if p.Page.CreateFormatter == nil {
			return nil, linkDesktopStateObjectPending("Page.CreateStateFormatter with real MAC/encryption")
		}
		formatter, err := p.Page.CreateFormatter()
		if err != nil {
			return nil, err
		}
		p.Formatter = formatter
	}
	return p.Formatter, nil
}

func (p *linkDesktopPageStatePersister) hiddenLoad() error {
	if p.Page.RequestValues == nil {
		return linkDesktopStateObjectPending("Page.RequestValueCollection")
	}
	values, err := p.Page.RequestValues()
	if err != nil || linkDesktopControlStateNull(values) {
		return err
	}
	var text legacy.Text
	err = func() error {
		if p.Page.RequestViewState == nil {
			return linkDesktopStateObjectPending("Page.RequestViewStateString")
		}
		loadedText, failure := p.Page.RequestViewState()
		if failure != nil {
			return failure
		}
		text = loadedText
		if len(text) == 0 {
			return nil
		}
		formatter, failure := p.stateFormatter()
		if failure != nil {
			return failure
		}
		if formatter == nil {
			return linkDesktopStateFailure("NullReferenceException", "IStateFormatter.Deserialize")
		}
		if formatter.Deserialize == nil {
			return linkDesktopStateObjectPending("authenticated IStateFormatter.Deserialize")
		}
		value, failure := formatter.Deserialize(text)
		if failure != nil {
			return failure
		}
		if linkDesktopControlStateNull(value) {
			return linkDesktopStateFailure("NullReferenceException", "HiddenFieldPageStatePersister Pair.First")
		}
		pair, ok := value.(*linkDesktopStatePair)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "HiddenFieldPageStatePersister Pair")
		}
		p.ViewState = pair.First
		p.ControlState = pair.Second
		return nil
	}()
	if err == nil {
		return nil
	}
	if errors.Is(err, errLinkDesktopStateObjectPending) {
		return err
	}
	if _, rethrow := errors.Unwrap(err).(linkDesktopPersisterViewStateException); rethrow {
		return err
	}
	if p.Page.ThrowViewStateError == nil {
		return linkDesktopStateObjectPending("ViewStateException.ThrowViewStateError")
	}
	// If the declared throw helper returns normally, Load also returns normally.
	return p.Page.ThrowViewStateError(err, text)
}

func (p *linkDesktopPageStatePersister) hiddenSave() error {
	if linkDesktopControlStateNull(p.ViewState) && linkDesktopControlStateNull(p.ControlState) {
		return nil
	}
	page := p.Page
	formatter, err := p.stateFormatter()
	if err != nil {
		return err
	}
	pair := &linkDesktopStatePair{First: p.ViewState, Second: p.ControlState}
	if formatter == nil {
		return linkDesktopStateFailure("NullReferenceException", "IStateFormatter.Serialize")
	}
	if formatter.Serialize == nil {
		return linkDesktopStateObjectPending("authenticated IStateFormatter.Serialize")
	}
	text, err := formatter.Serialize(pair)
	if err != nil {
		return err
	}
	page.ClientState = text
	return nil
}
