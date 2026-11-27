package httpapp

// The saved renderer metadata establishes Render slot ancestry,
// not parser ancestry. No Control/HtmlTitle/HtmlHead/Form/FTB AddParsedSubObject
// body has been established by this worker. Resolve must therefore supply the
// real IParserAccessor dispatch and derived virtual bodies; there is no generic
// Add fallback here and no assumption that parsing necessarily adds a child.
type linkDesktopAddUserConcreteParserSlots struct {
	AddParsedSubObject func(parent, value *linkDesktopControlRuntime) error
	// This is the real virtual Control.get_Controls provider. It owns lazy
	// allocation/assignment/CreateControlCollection and must not call the newly
	// installed Loading.GetControls recursively. A bare tree collection is not
	// an acceptable substitute for the actual ControlCollection state object.
	GetControls func(parent *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error)
	// Actual collection runtime-type dispatch. The observed base implementation
	// is c.add; derived collections must use their real Add override instead.
	CollectionAdd func(collection *linkDesktopControlCollectionState, child *linkDesktopControlTree) error
}

type linkDesktopAddUserConcreteParserSteps struct {
	ResolveObject func(*linkDesktopAddUserOrderedObject) (linkDesktopAddUserConcreteParserSlots, error)
	// Page is constructed by the original core provider, not the object factory.
	// ResolvePage must establish that constructor and the generated Page's actual
	// inherited parser/getter/collection slots, not infer its type from its ID.
	ResolvePage func(*linkDesktopControlRuntime) (linkDesktopAddUserConcreteParserSlots, error)
	// Verify the actual returned collection class/constructor/provider identity.
	// Owner and Class labels alone cannot prove a CLR virtual slot selection.
	RequireCollection func(parent *linkDesktopControlRuntime, collection *linkDesktopControlCollectionState) error
}

type linkDesktopAddUserConcreteParserBinding struct {
	Host    *linkDesktopAddUserConcreteParser
	Runtime *linkDesktopControlRuntime
	Object  *linkDesktopAddUserOrderedObject
	Slots   linkDesktopAddUserConcreteParserSlots
}

type linkDesktopAddUserConcreteParser struct {
	Provider    *linkDesktopAddUserOrderedProvider
	Page        *linkDesktopControlRuntime
	Steps       linkDesktopAddUserConcreteParserSteps
	Bindings    map[*linkDesktopControlRuntime]*linkDesktopAddUserConcreteParserBinding
	Collections map[*linkDesktopControlTreeCollection]*linkDesktopControlCollectionState
}

func newLinkDesktopAddUserConcreteParser(provider *linkDesktopAddUserOrderedProvider, page *linkDesktopControlRuntime, steps linkDesktopAddUserConcreteParserSteps) (*linkDesktopAddUserConcreteParser, error) {
	if provider == nil || provider.Owner == nil || provider.Owner.Lifecycle == nil || provider.Owner.Lifecycle.TreeOwner == nil || page == nil {
		return nil, linkDesktopStateObjectPending("concrete parser original Page/provider owner")
	}
	h := &linkDesktopAddUserConcreteParser{
		Provider: provider, Page: page, Steps: steps,
		Bindings:    make(map[*linkDesktopControlRuntime]*linkDesktopAddUserConcreteParserBinding),
		Collections: make(map[*linkDesktopControlTreeCollection]*linkDesktopControlCollectionState),
	}
	if err := h.registered(page); err != nil {
		return nil, err
	}
	return h, nil
}

func (h *linkDesktopAddUserConcreteParser) registered(r *linkDesktopControlRuntime) error {
	if h == nil || h.Provider == nil || h.Provider.Owner == nil || h.Provider.Owner.Lifecycle == nil || h.Provider.Owner.Lifecycle.TreeOwner == nil || r == nil || r.Owner != h.Provider.Owner || r.Life == nil || r.Life.Loading == nil || r.Life.Loading.Node == nil || r.Life.Loading.Node.Control == nil {
		return linkDesktopStateObjectPending("concrete parser actual same-runtime control")
	}
	b := r.Life.Loading
	if r.Owner.Nodes[b] != r || r.Life.Owner != r.Owner.Lifecycle || r.Owner.Lifecycle.Nodes[b] != r.Life || b.Owner != r.Owner.Lifecycle.TreeOwner || b.Owner.Nodes[b.Node] != b {
		return linkDesktopStateObjectPending("concrete parser same lifecycle/tree registries")
	}
	return nil
}

// Call at the original constructor's InstallCompleted slot. No collection,
// StateBag, PageField, ID or parser/lifecycle side effect is created by binding.
func (h *linkDesktopAddUserConcreteParser) bindCompleted(object *linkDesktopAddUserOrderedObject) error {
	if object == nil || h == nil || h.Provider == nil || h.Provider.Objects[object.Runtime] != object || !object.ConstructorDone || object.AdapterInstalled || object.Kind.class() == "" || object.Runtime == h.Page {
		return linkDesktopStateObjectPending("concrete parser actual completed object constructor")
	}
	if err := h.registered(object.Runtime); err != nil {
		return err
	}
	r := object.Runtime
	if r.Life.Loading.Parent != nil || r.Life.Loading.RawID != nil || !linkDesktopControlStateNull(r.Life.PageField) {
		return linkDesktopStateObjectPending("concrete parser binding must precede markup ID/attachment")
	}
	if h.Steps.ResolveObject == nil {
		return linkDesktopStateObjectPending("actual parser/collection slots for " + object.Kind.class())
	}
	slots, err := h.Steps.ResolveObject(object)
	if err != nil {
		return err
	}
	return h.bind(object.Runtime, object, slots)
}

func (h *linkDesktopAddUserConcreteParser) bindPage() error {
	if err := h.registered(h.Page); err != nil {
		return err
	}
	if h.Steps.ResolvePage == nil {
		return linkDesktopStateObjectPending("original constructed Page parser slots")
	}
	slots, err := h.Steps.ResolvePage(h.Page)
	if err != nil {
		return err
	}
	return h.bind(h.Page, nil, slots)
}

func (h *linkDesktopAddUserConcreteParser) bind(r *linkDesktopControlRuntime, object *linkDesktopAddUserOrderedObject, slots linkDesktopAddUserConcreteParserSlots) error {
	if h.Bindings[r] != nil || r.Life.Loading.GetControls != nil {
		return linkDesktopStateObjectPending("concrete parser slots already owned")
	}
	b := &linkDesktopAddUserConcreteParserBinding{Host: h, Runtime: r, Object: object, Slots: slots}
	h.Bindings[r] = b
	if slots.GetControls != nil {
		r.Life.Loading.GetControls = func() (*linkDesktopControlTreeCollection, error) {
			c, err := b.controls()
			if err != nil {
				return nil, err
			}
			return c.Collection, nil
		}
	}
	return nil
}

func (h *linkDesktopAddUserConcreteParser) binding(r *linkDesktopControlRuntime) (*linkDesktopAddUserConcreteParserBinding, error) {
	if err := h.registered(r); err != nil {
		return nil, err
	}
	b := h.Bindings[r]
	if b == nil || b.Host != h || b.Runtime != r {
		return nil, linkDesktopStateObjectPending("concrete parser original-type binding")
	}
	if r != h.Page && (b.Object == nil || h.Provider.Objects[r] != b.Object || b.Object.Runtime != r || !b.Object.ConstructorDone) {
		return nil, linkDesktopStateObjectPending("concrete parser object constructor registry changed")
	}
	return b, nil
}

// Wire to ordered ConstructionSteps.AddParsedSubObject. The callback implements
// the actual interface->virtual method chain. Do not check/force Parent after
// it: a real derived parser can consume a literal without attaching a child.
func (h *linkDesktopAddUserConcreteParser) addParsedSubObject(parent, value *linkDesktopControlRuntime) error {
	b, err := h.binding(parent)
	if err != nil {
		return err
	}
	if err := h.registered(value); err != nil {
		return err
	}
	o := h.Provider.Objects[value]
	if o == nil || o.Runtime != value || !o.ConstructorDone {
		return linkDesktopStateObjectPending("concrete parser actual constructed child object")
	}
	if b.Slots.AddParsedSubObject == nil {
		return linkDesktopStateObjectPending("actual IParserAccessor.AddParsedSubObject/virtual override")
	}
	return b.Slots.AddParsedSubObject(parent, value)
}

func (b *linkDesktopAddUserConcreteParserBinding) controls() (*linkDesktopControlCollectionState, error) {
	actual, err := b.Host.binding(b.Runtime)
	if err != nil {
		return nil, err
	}
	if actual != b || b.Slots.GetControls == nil {
		return nil, linkDesktopStateObjectPending("actual virtual Control.get_Controls")
	}
	// Read the current receiver at this call site; do not cache the collection
	// across parser/render callbacks or rebuild it from convenient Items slices.
	c, err := b.Slots.GetControls(b.Runtime)
	if err != nil {
		return nil, err
	}
	if c == nil || c.Owner != b.Runtime || c.ReadOnlyOwner != b.Runtime.Owner.Lifecycle || c.Collection == nil || b.Runtime.Life.Loading.Node.Children != c.Collection {
		return nil, linkDesktopStateObjectPending("actual returned/stored same ControlCollection owner")
	}
	if b.Host.Steps.RequireCollection == nil {
		return nil, linkDesktopStateObjectPending("actual ControlCollection constructor/type/virtual provider")
	}
	if err := b.Host.Steps.RequireCollection(b.Runtime, c); err != nil {
		return nil, err
	}
	if previous := b.Host.Collections[c.Collection]; previous != nil && previous != c {
		return nil, linkDesktopStateObjectPending("one ControlCollection view mapped to two state objects")
	}
	b.Host.Collections[c.Collection] = c
	return c, nil
}

// The actual AddParsed body may call this only when it reaches get_Controls.Add.
// CollectionAdd chooses the real virtual slot; selecting c.add retains its
// capacity/Size/Version commits and actual AddedControl callback, even on error.
func (b *linkDesktopAddUserConcreteParserBinding) addToCurrentCollection(child *linkDesktopControlRuntime) error {
	if err := b.Host.registered(child); err != nil {
		return err
	}
	c, err := b.controls()
	if err != nil {
		return err
	}
	if b.Slots.CollectionAdd == nil {
		return linkDesktopStateObjectPending("actual returned collection virtual Add")
	}
	return b.Slots.CollectionAdd(c, child.Life.Loading.Node)
}

// Reuse in native compiled-form/HTML content callbacks. Count/Item must come
// from the live actual collection virtual slots, never len/Items or a clone.
func (h *linkDesktopAddUserConcreteParser) controlsView(r *linkDesktopControlRuntime) (any, error) {
	b, err := h.binding(r)
	if err != nil {
		return nil, err
	}
	c, err := b.controls()
	if err != nil {
		return nil, err
	}
	return c.Collection, nil
}

func (h *linkDesktopAddUserConcreteParser) collectionCount(value any) (int32, error) {
	view, ok := value.(*linkDesktopControlTreeCollection)
	if !ok || view == nil || h.Collections[view] == nil || h.Collections[view].Collection != view || view.Count == nil {
		return 0, linkDesktopStateObjectPending("actual registered ControlCollection.get_Count")
	}
	return view.Count()
}

func (h *linkDesktopAddUserConcreteParser) collectionItem(value any, index int32) (any, error) {
	view, ok := value.(*linkDesktopControlTreeCollection)
	if !ok || view == nil || h.Collections[view] == nil || h.Collections[view].Collection != view || view.Item == nil {
		return nil, linkDesktopStateObjectPending("actual registered ControlCollection.get_Item")
	}
	node, err := view.Item(index)
	if err != nil {
		return nil, err
	}
	return h.Provider.Owner.child(node)
}
