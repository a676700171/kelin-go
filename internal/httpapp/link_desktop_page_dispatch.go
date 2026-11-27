package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopDispatchDataHandler struct {
	Load    func(legacy.Text, *linkDesktopPageValueCollection) (bool, error)
	Changed func() error
}

type linkDesktopDispatchEventHandler struct{ Raise func(legacy.Text) error }

type linkDesktopDispatchHandlers struct {
	Data  *linkDesktopDispatchDataHandler
	Event *linkDesktopDispatchEventHandler
}

type linkDesktopDispatchEnumerator struct {
	MoveNext func() (bool, error)
	Current  func() (any, error)
	Dispose  func() error
}

type linkDesktopDispatchCollection struct {
	Values *linkDesktopPageValueCollection
	Keys   func() (*linkDesktopDispatchEnumerator, error)
	Add    func(legacy.Text, legacy.Text) error
}

// The list wraps the actual restored ArrayList, not a copied state list. Its
// version is runtime-only; callback changes and partial commits remain live.
type linkDesktopDispatchList struct {
	Values  *linkDesktopStateList
	Version int32
}

func newLinkDesktopDispatchList() *linkDesktopDispatchList {
	return &linkDesktopDispatchList{Values: &linkDesktopStateList{}}
}

func (l *linkDesktopDispatchList) add(value any) error {
	if l == nil {
		return linkDesktopStateFailure("NullReferenceException", "ArrayList.Add")
	}
	if l.Values == nil {
		return linkDesktopStateObjectPending("dispatch actual ArrayList binding")
	}
	l.Values.Items = append(l.Values.Items, value)
	l.Version++
	return nil
}

func (l *linkDesktopDispatchList) removeID(id legacy.Text) {
	for i, value := range l.Values.Items {
		var text legacy.Text
		if value != nil {
			var ok bool
			text, ok = value.(legacy.Text)
			if !ok {
				continue
			}
		}
		if (text == nil) == (id == nil) && slices.Equal(text, id) {
			l.Values.Items = slices.Delete(l.Values.Items, i, i+1)
			l.Version++
			return
		}
	}
}

func (l *linkDesktopDispatchList) enumerator() *linkDesktopDispatchEnumerator {
	version, index := l.Version, -1
	var current any
	return &linkDesktopDispatchEnumerator{
		MoveNext: func() (bool, error) {
			if version != l.Version {
				return false, linkDesktopStateFailure("InvalidOperationException", "ArrayList enumerator version")
			}
			index++
			if index >= len(l.Values.Items) {
				current = nil
				return false, nil
			}
			current = l.Values.Items[index]
			return true, nil
		},
		Current: func() (any, error) {
			if index < 0 || index >= len(l.Values.Items) {
				return nil, linkDesktopStateFailure("InvalidOperationException", "ArrayList enumerator current")
			}
			return current, nil
		},
	}
}

func linkDesktopDispatchWalk(e *linkDesktopDispatchEnumerator, call func(any) error) (err error) {
	if e == nil {
		return linkDesktopStateFailure("NullReferenceException", "IEnumerator.MoveNext")
	}
	defer func() {
		if e.Dispose != nil {
			if failure := e.Dispose(); failure != nil {
				err = failure
			}
		}
	}()
	if e.MoveNext == nil || e.Current == nil {
		return linkDesktopStateObjectPending("dispatch enumerator binding")
	}
	for {
		more, err := e.MoveNext()
		if err != nil || !more {
			return err
		}
		value, err := e.Current()
		if err != nil {
			return err
		}
		if err := call(value); err != nil {
			return err
		}
	}
}

func linkDesktopDispatchString(value any) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	text, ok := value.(legacy.Text)
	if !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "postdata key String")
	}
	return text, nil
}

type linkDesktopPageDispatchOwner struct {
	Events   *linkDesktopEventValidationOwner
	Runtime  *linkDesktopControlRuntimeOwner
	Controls map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers
	Adapters map[*linkDesktopControlTreeAdapter]*linkDesktopDispatchHandlers
	Pages    map[*linkDesktopEventValidationPage]*linkDesktopPageDispatch
}

type linkDesktopPageDispatch struct {
	Owner               *linkDesktopPageDispatchOwner
	Event               *linkDesktopEventValidationPage
	Request             *linkDesktopDispatchCollection
	Leftover            *linkDesktopDispatchCollection
	Changed             *linkDesktopDispatchList
	Requiring           *linkDesktopDispatchList
	RegisteredRequiring *linkDesktopDispatchList
	RegisteredEvent     *linkDesktopDispatchEventHandler
	AutoPostBack        *linkDesktopControlRuntime
	NewCollection       func() (*linkDesktopDispatchCollection, error)
	IsSystemPostField   func(legacy.Text) (bool, error)
	FindOverride        func(legacy.Text) (*linkDesktopControlRuntime, error)
	RaiseOverride       func(*linkDesktopDispatchEventHandler, legacy.Text) error
	Validate            func() error
}

func newLinkDesktopPageDispatchOwner(events *linkDesktopEventValidationOwner) (*linkDesktopPageDispatchOwner, error) {
	if events == nil || events.Persisters == nil || events.Persisters.ControlState == nil || events.Persisters.ControlState.Services == nil {
		return nil, linkDesktopStateObjectPending("dispatch same-Page owners missing")
	}
	runtime := events.Persisters.ControlState.Services.Runtime
	if runtime == nil {
		return nil, linkDesktopStateObjectPending("dispatch runtime owner missing")
	}
	return &linkDesktopPageDispatchOwner{Events: events, Runtime: runtime, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopDispatchHandlers), Adapters: make(map[*linkDesktopControlTreeAdapter]*linkDesktopDispatchHandlers), Pages: make(map[*linkDesktopEventValidationPage]*linkDesktopPageDispatch)}, nil
}

func (o *linkDesktopPageDispatchOwner) bindControl(r *linkDesktopControlRuntime, handlers *linkDesktopDispatchHandlers) error {
	if o == nil || r == nil || r.Owner != o.Runtime || r.Life == nil || o.Runtime.Nodes[r.Life.Loading] != r || handlers == nil || o.Controls[r] != nil {
		return linkDesktopStateObjectPending("dispatch control type/owner binding")
	}
	o.Controls[r] = handlers
	return nil
}

func (o *linkDesktopPageDispatchOwner) bindAdapter(a *linkDesktopControlTreeAdapter, handlers *linkDesktopDispatchHandlers) error {
	if o == nil || a == nil || handlers == nil || o.Adapters[a] != nil {
		return linkDesktopStateObjectPending("dispatch adapter type/identity binding")
	}
	o.Adapters[a] = handlers
	return nil
}

func (o *linkDesktopPageDispatchOwner) bindPage(event *linkDesktopEventValidationPage) (*linkDesktopPageDispatch, error) {
	if o == nil || event == nil || event.Owner != o.Events || o.Events.Pages[event.Persister] != event || o.Pages[event] != nil || event.Persister.RequestValues != nil {
		return nil, linkDesktopStateObjectPending("dispatch same-Page request field already owned")
	}
	p := &linkDesktopPageDispatch{Owner: o, Event: event}
	o.Pages[event] = p
	event.Persister.RequestValues = func() (any, error) {
		if p.Request == nil {
			return nil, nil
		}
		return p.Request.Values, nil
	}
	return p, nil
}

func (o *linkDesktopPageDispatchOwner) direct(r *linkDesktopControlRuntime) (*linkDesktopDispatchHandlers, error) {
	if r == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control._adapter")
	}
	if o.Controls[r] == nil {
		return nil, linkDesktopStateObjectPending("dispatch Control interface type")
	}
	return o.Controls[r], nil
}

func (o *linkDesktopPageDispatchOwner) adapter(r *linkDesktopControlRuntime) (*linkDesktopDispatchHandlers, error) {
	if r == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Control._adapter")
	}
	if r.Life == nil || r.Life.Loading == nil || r.Life.Loading.Node == nil || r.Owner != o.Runtime || o.Runtime.Nodes[r.Life.Loading] != r {
		return nil, linkDesktopStateObjectPending("dispatch cached adapter same-Control binding")
	}
	a := r.Life.Loading.Node.Adapter
	if a == nil {
		return nil, nil
	}
	if o.Adapters[a] == nil {
		return nil, linkDesktopStateObjectPending("dispatch cached adapter interface type")
	}
	return o.Adapters[a], nil
}

func (o *linkDesktopPageDispatchOwner) data(r *linkDesktopControlRuntime) (*linkDesktopDispatchDataHandler, error) {
	a, err := o.adapter(r)
	if err != nil {
		return nil, err
	}
	if a != nil && a.Data != nil {
		return a.Data, nil
	}
	c, err := o.direct(r)
	if err != nil {
		return nil, err
	}
	return c.Data, nil
}

func (o *linkDesktopPageDispatchOwner) event(r *linkDesktopControlRuntime) (*linkDesktopDispatchEventHandler, error) {
	a, err := o.adapter(r)
	if err != nil {
		return nil, err
	}
	if a != nil && a.Event != nil {
		return a.Event, nil
	}
	c, err := o.direct(r)
	if err != nil {
		return nil, err
	}
	return c.Event, nil
}

func (p *linkDesktopPageDispatch) root() *linkDesktopControlRuntime {
	return p.Event.Persister.ControlState.Page.Control.Runtime
}

func (p *linkDesktopPageDispatch) find(id legacy.Text) (*linkDesktopControlRuntime, error) {
	if p.FindOverride != nil {
		return p.FindOverride(id)
	}
	if find := p.Event.Persister.ControlState.FindControl; find != nil {
		return find(id)
	}
	b, err := p.root().Life.Loading.findControl(id, 0)
	if err != nil || b == nil {
		return nil, err
	}
	return p.Owner.Runtime.binding(b)
}

func (p *linkDesktopPageDispatch) descendant(r *linkDesktopControlRuntime) (bool, error) {
	for {
		if r == p.root() {
			return true, nil
		}
		if r == nil {
			return false, linkDesktopStateFailure("NullReferenceException", "Control.Parent")
		}
		parent, err := r.Life.Loading.parent()
		if err != nil || parent == nil {
			return false, err
		}
		parent, err = r.Life.Loading.parent()
		if err != nil {
			return false, err
		}
		if parent == nil {
			r = nil
		} else if r, err = p.Owner.Runtime.binding(parent); err != nil {
			return false, err
		}
	}
}

func (p *linkDesktopPageDispatch) registerRequiresPostBack(r *linkDesktopControlRuntime) error {
	c, err := p.Owner.direct(r)
	if err != nil {
		return err
	}
	if c.Data == nil {
		a, err := p.Owner.adapter(r)
		if err != nil {
			return err
		}
		if a == nil || a.Data == nil {
			return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "Ctrl_not_data_handler"}
		}
	}
	if p.RegisteredRequiring == nil {
		p.RegisteredRequiring = newLinkDesktopDispatchList()
	}
	list := p.RegisteredRequiring
	id, err := r.uniqueIDValue()
	if err != nil {
		return err
	}
	return list.add(id)
}

func (p *linkDesktopPageDispatch) requestValues() *linkDesktopPageValueCollection {
	if p.Request == nil {
		return nil
	}
	return p.Request.Values
}

func (p *linkDesktopPageDispatch) registerRequiresRaiseEvent(handler *linkDesktopDispatchEventHandler) {
	p.RegisteredEvent = handler
}

func (p *linkDesktopPageDispatch) isPostBackEventControlRegistered() bool {
	return p.RegisteredEvent != nil
}

func (p *linkDesktopPageDispatch) load(handler *linkDesktopDispatchDataHandler, key legacy.Text) (bool, error) {
	if handler.Load == nil {
		return false, linkDesktopStateObjectPending("IPostBackDataHandler.LoadPostData")
	}
	return handler.Load(key, p.requestValues())
}

func (p *linkDesktopPageDispatch) processPostData(postData *linkDesktopDispatchCollection, beforeLoad bool) error {
	if p.Changed == nil {
		p.Changed = newLinkDesktopDispatchList()
	}
	if postData != nil {
		if postData.Keys == nil {
			return linkDesktopStateObjectPending("NameValueCollection.GetEnumerator")
		}
		e, err := postData.Keys()
		if err != nil {
			return err
		}
		err = linkDesktopDispatchWalk(e, func(value any) error {
			key, err := linkDesktopDispatchString(value)
			if err != nil || key == nil {
				return err
			}
			if p.IsSystemPostField == nil {
				return linkDesktopStateObjectPending("original Page system-post StringSet")
			}
			system, err := p.IsSystemPostField(key)
			if err != nil || system {
				return err
			}
			control, err := p.find(key)
			if err != nil {
				return err
			}
			if control == nil {
				if !beforeLoad {
					return nil
				}
				if p.Leftover == nil {
					if p.NewCollection == nil {
						return linkDesktopStateObjectPending("leftover NameValueCollection constructor")
					}
					p.Leftover, err = p.NewCollection()
					if err != nil {
						return err
					}
				}
				if p.Leftover == nil {
					return linkDesktopStateFailure("NullReferenceException", "leftover NameValueCollection.Add")
				}
				if p.Leftover.Add == nil {
					return linkDesktopStateObjectPending("leftover NameValueCollection.Add")
				}
				return p.Leftover.Add(key, nil)
			}
			handler, err := p.Owner.data(control)
			if err != nil {
				return err
			}
			if handler == nil {
				event, err := p.Owner.event(control)
				if err != nil || event == nil {
					return err
				}
				event, err = p.Owner.event(control)
				if err == nil {
					p.RegisteredEvent = event
				}
				return err
			}
			changed, err := p.load(handler, key)
			if err != nil {
				return err
			}
			if changed {
				if err := p.Changed.add(control); err != nil {
					return err
				}
			}
			if p.Requiring != nil {
				p.Requiring.removeID(key)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if p.Requiring == nil {
		return nil
	}
	var remaining *linkDesktopDispatchList
	err := linkDesktopDispatchWalk(p.Requiring.enumerator(), func(value any) error {
		key, err := linkDesktopDispatchString(value)
		if err != nil {
			return err
		}
		control, err := p.find(key)
		if err != nil {
			return err
		}
		if control == nil {
			if beforeLoad {
				if remaining == nil {
					remaining = newLinkDesktopDispatchList()
				}
				return remaining.add(key)
			}
			return nil
		}
		handler, err := p.Owner.data(control)
		if err != nil {
			return err
		}
		if handler == nil {
			return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "requires-postback control not data handler"}
		}
		changed, err := p.load(handler, key)
		if err != nil {
			return err
		}
		if changed {
			return p.Changed.add(control)
		}
		return nil
	})
	if err == nil {
		p.Requiring = remaining
	}
	return err
}

func (p *linkDesktopPageDispatch) raiseChangedEvents() error {
	if p.Changed == nil {
		return nil
	}
	for i := 0; ; i++ {
		if p.Changed == nil {
			return linkDesktopStateFailure("NullReferenceException", "changed ArrayList.Count")
		}
		if i >= len(p.Changed.Values.Items) {
			return nil
		}
		value := p.Changed.Values.Items[i]
		if value == nil {
			continue
		}
		control, ok := value.(*linkDesktopControlRuntime)
		if !ok {
			return linkDesktopStateFailure("InvalidCastException", "changed consumer Control")
		}
		if control == nil {
			continue
		}
		handler, err := p.Owner.data(control)
		if err != nil {
			return err
		}
		descendant, err := p.descendant(control)
		if err != nil {
			return err
		}
		if !descendant {
			continue
		}
		gate, err := p.Owner.data(control)
		if err != nil {
			return err
		}
		if gate == nil {
			continue
		}
		if handler == nil {
			return linkDesktopStateFailure("NullReferenceException", "IPostBackDataHandler.RaisePostDataChangedEvent")
		}
		if handler.Changed == nil {
			return linkDesktopStateObjectPending("IPostBackDataHandler.RaisePostDataChangedEvent")
		}
		if err := handler.Changed(); err != nil {
			return err
		}
	}
}

func (p *linkDesktopPageDispatch) raiseEvent(handler *linkDesktopDispatchEventHandler, argument legacy.Text) error {
	if p.RaiseOverride != nil {
		return p.RaiseOverride(handler, argument)
	}
	if handler == nil {
		return linkDesktopStateFailure("NullReferenceException", "IPostBackEventHandler.RaisePostBackEvent")
	}
	if handler.Raise == nil {
		return linkDesktopStateObjectPending("IPostBackEventHandler.RaisePostBackEvent")
	}
	return handler.Raise(argument)
}

func (p *linkDesktopPageDispatch) raisePostBackEvent(postData *linkDesktopPageValueCollection) error {
	if p.RegisteredEvent != nil {
		return p.raiseEvent(p.RegisteredEvent, nil)
	}
	target, err := linkDesktopEventRequestGet(postData, legacy.TextFromString("__EVENTTARGET"))
	if err != nil {
		return err
	}
	if len(target) == 0 {
		if p.AutoPostBack != nil {
			return nil
		}
		if p.Validate == nil {
			return linkDesktopStateObjectPending("Page.Validate")
		}
		return p.Validate()
	}
	control, err := p.find(target)
	if err != nil || control == nil {
		return err
	}
	handler, err := p.Owner.event(control)
	if err != nil || handler == nil {
		return err
	}
	argument, err := linkDesktopEventRequestGet(postData, legacy.TextFromString("__EVENTARGUMENT"))
	if err != nil {
		return err
	}
	handler, err = p.Owner.event(control)
	if err != nil {
		return err
	}
	return p.raiseEvent(handler, argument)
}
