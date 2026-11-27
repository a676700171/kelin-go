package httpapp

import (
	"runtime"
	"sync"
	"weak"

	"kelin-go/internal/legacy"
)

// The field table is from System.Web 020003BE/020003BD. Embedded views address
// members of these same objects; they are not copies of Loading/Runtime fields.
type linkDesktopAddUserOccasionalFields struct {
	linkDesktopAddUserConcreteCollectionFields
	SkinID            legacy.Text
	Events            any
	ControlsViewState any
	NamedControlsID   int32
	NamedControls     any
	RareFields        *linkDesktopAddUserRareFields
	UniqueIDPrefix    legacy.Text
	SpacerImageURL    legacy.Text
}

type linkDesktopAddUserRareFields struct {
	linkDesktopAddUserConcreteRenderRareFields
	Site                            any
	ControlBuilder                  any
	DataBindings                    any
	OwnerControl                    *linkDesktopControlRuntime
	ExpressionBindings              any
	Required                        linkDesktopControlRequiredState
	ControlDesignerAccessorUserData any
	DesignModeState                 any
}

type linkDesktopAddUserSharedControlFields struct {
	Runtime    *linkDesktopControlRuntime
	Occasional *linkDesktopAddUserOccasionalFields
}

type linkDesktopAddUserSharedFieldSteps struct {
	NewOccasional func() (*linkDesktopAddUserOccasionalFields, error)
	NewRare       func() (*linkDesktopAddUserRareFields, error)
	// The EventHandlerList constructor/type binding is separate evidence. A
	// missing binding does not manufacture an empty table or allocate rare.
	NewEvents func() (any, error)
}

type linkDesktopAddUserSharedFieldHost struct {
	Provider *linkDesktopAddUserOrderedProvider
	Steps    linkDesktopAddUserSharedFieldSteps
	Controls map[*linkDesktopControlRuntime]*linkDesktopAddUserSharedControlFields
}

var linkDesktopAddUserSharedHosts = struct {
	sync.Mutex
	Values map[weak.Pointer[linkDesktopAddUserOrderedProvider]]weak.Pointer[linkDesktopAddUserSharedFieldHost]
}{Values: make(map[weak.Pointer[linkDesktopAddUserOrderedProvider]]weak.Pointer[linkDesktopAddUserSharedFieldHost])}

type linkDesktopAddUserSharedHostClaim struct {
	Provider weak.Pointer[linkDesktopAddUserOrderedProvider]
	Host     weak.Pointer[linkDesktopAddUserSharedFieldHost]
}

func newLinkDesktopAddUserSharedFieldHost(p *linkDesktopAddUserOrderedProvider, steps linkDesktopAddUserSharedFieldSteps) (*linkDesktopAddUserSharedFieldHost, error) {
	if p == nil || p.Owner == nil {
		return nil, linkDesktopStateObjectPending("shared field actual constructor owner")
	}
	// Weak keys/values prevent the ownership registry from retaining completed
	// request providers. A live provider must not acquire a second field host.
	key := weak.Make(p)
	linkDesktopAddUserSharedHosts.Lock()
	defer linkDesktopAddUserSharedHosts.Unlock()
	if linkDesktopAddUserSharedHosts.Values[key].Value() != nil {
		return nil, linkDesktopStateObjectPending("shared field provider already has a live host")
	}
	h := &linkDesktopAddUserSharedFieldHost{Provider: p, Steps: steps, Controls: make(map[*linkDesktopControlRuntime]*linkDesktopAddUserSharedControlFields)}
	value := weak.Make(h)
	linkDesktopAddUserSharedHosts.Values[key] = value
	runtime.AddCleanup(h, func(claim linkDesktopAddUserSharedHostClaim) {
		linkDesktopAddUserSharedHosts.Lock()
		defer linkDesktopAddUserSharedHosts.Unlock()
		if linkDesktopAddUserSharedHosts.Values[claim.Provider] == claim.Host {
			delete(linkDesktopAddUserSharedHosts.Values, claim.Provider)
		}
	}, linkDesktopAddUserSharedHostClaim{Provider: key, Host: value})
	return h, nil
}

// Register the zeroed Control allocation before any occasional-field user.
// Existing split field state is NOT imported as a supposed original holder.
func (h *linkDesktopAddUserSharedFieldHost) bindControl(r *linkDesktopControlRuntime) error {
	if h == nil || h.Provider == nil || h.Controls == nil {
		return linkDesktopStateObjectPending("shared field host owner")
	}
	if err := h.registered(r); err != nil {
		return err
	}
	if h.Controls[r] != nil || r.Rare != nil || r.Life.Loading.Occasional || r.Life.Loading.Node.Children != nil {
		return linkDesktopStateObjectPending("shared field registration must precede legacy split-field writes")
	}
	h.Controls[r] = &linkDesktopAddUserSharedControlFields{Runtime: r}
	return nil
}

func (h *linkDesktopAddUserSharedFieldHost) control(r *linkDesktopControlRuntime) (*linkDesktopAddUserSharedControlFields, error) {
	if err := h.registered(r); err != nil {
		return nil, err
	}
	fields := h.Controls[r]
	if fields == nil || fields.Runtime != r {
		return nil, linkDesktopStateObjectPending("same Control shared field registration")
	}
	return fields, nil
}

func (h *linkDesktopAddUserSharedFieldHost) registered(r *linkDesktopControlRuntime) error {
	if r == nil {
		return linkDesktopStateFailure("NullReferenceException", "Control shared fields receiver")
	}
	if h == nil || h.Provider == nil {
		return linkDesktopStateObjectPending("shared field host owner")
	}
	if _, err := linkDesktopAddUserConcreteControl(h.Provider, r); err != nil {
		return err
	}
	b := r.Life.Loading
	if r.Life.Owner != r.Owner.Lifecycle || r.Owner.Lifecycle == nil || r.Owner.Lifecycle.Nodes[b] != r.Life || b.Owner != r.Owner.Lifecycle.TreeOwner || b.Owner == nil || b.Owner.Nodes[b.Node] != b {
		return linkDesktopStateObjectPending("shared field same lifecycle/tree registries")
	}
	return nil
}

// 06002EF8 and reused 06002EF6 call Object.ctor(ret) only. No field initializer
// or child/event collection is reached by either constructor.
func newLinkDesktopAddUserOccasionalFields() *linkDesktopAddUserOccasionalFields {
	return &linkDesktopAddUserOccasionalFields{}
}

func newLinkDesktopAddUserRareFields() *linkDesktopAddUserRareFields {
	return &linkDesktopAddUserRareFields{}
}

// EnsureOccasionalFields 06002E69 stores newobj only after constructor success.
func (h *linkDesktopAddUserSharedFieldHost) ensure(r *linkDesktopControlRuntime) error {
	control, err := h.control(r)
	if err != nil || control.Occasional != nil {
		return err
	}
	var fields *linkDesktopAddUserOccasionalFields
	if h.Steps.NewOccasional != nil {
		fields, err = h.Steps.NewOccasional()
	} else {
		fields = newLinkDesktopAddUserOccasionalFields()
	}
	if err != nil {
		return err
	}
	if fields == nil {
		return linkDesktopStateObjectPending("OccasionalFields newobj returned null")
	}
	control.Occasional = fields
	return nil
}

// get_RareFields 06002E68 and HasEvents 06002E5D do not Ensure or allocate.
func (h *linkDesktopAddUserSharedFieldHost) rare(r *linkDesktopControlRuntime) (*linkDesktopAddUserRareFields, error) {
	control, err := h.control(r)
	if err != nil || control.Occasional == nil {
		return nil, err
	}
	return control.Occasional.RareFields, nil
}

func (h *linkDesktopAddUserSharedFieldHost) hasEvents(r *linkDesktopControlRuntime) (bool, error) {
	control, err := h.control(r)
	if err != nil || control.Occasional == nil {
		return false, err
	}
	return !linkDesktopControlStateNull(control.Occasional.Events), nil
}

// get_RareFieldsEnsured 06002E67 completes newobj BEFORE loading the current
// occasional receiver for stfld. It returns its local rare, not a final reread.
func (h *linkDesktopAddUserSharedFieldHost) rareEnsured(r *linkDesktopControlRuntime) (*linkDesktopAddUserRareFields, error) {
	if err := h.ensure(r); err != nil {
		return nil, err
	}
	control, err := h.control(r)
	if err != nil {
		return nil, err
	}
	fields := control.Occasional
	if fields == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.RareFields load")
	}
	rare := fields.RareFields
	if rare == nil {
		if h.Steps.NewRare != nil {
			rare, err = h.Steps.NewRare()
		} else {
			rare = newLinkDesktopAddUserRareFields()
		}
		if err != nil {
			return nil, err
		}
		if rare == nil {
			return nil, linkDesktopStateObjectPending("ControlRareFields newobj returned null")
		}
		fields = control.Occasional
		if fields == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.RareFields store")
		}
		fields.RareFields = rare
	}
	return rare, nil
}

// get_Events 06002E5C captures the store receiver BEFORE newobj and returns
// through the CURRENT occasional pointer. It never invokes rareEnsured.
func (h *linkDesktopAddUserSharedFieldHost) events(r *linkDesktopControlRuntime) (any, error) {
	if err := h.ensure(r); err != nil {
		return nil, err
	}
	control, err := h.control(r)
	if err != nil {
		return nil, err
	}
	fields := control.Occasional
	if fields == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Events load")
	}
	if linkDesktopControlStateNull(fields.Events) {
		captured := control.Occasional
		if h.Steps.NewEvents == nil {
			return nil, linkDesktopStateObjectPending("actual EventHandlerList constructor/type")
		}
		events, err := h.Steps.NewEvents()
		if err != nil {
			return nil, err
		}
		if captured == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Events store")
		}
		if linkDesktopControlStateNull(events) {
			return nil, linkDesktopStateObjectPending("EventHandlerList newobj returned null")
		}
		captured.Events = events
	}
	fields = control.Occasional
	if fields == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Events return")
	}
	return fields.Events, nil
}

// Both concrete helper views point INTO the canonical shared holder. This
// deliberately does not synchronize Node.Children/Runtime.Rare or old Events
// maps: replacing those legacy split users is a separate integration boundary.
func (h *linkDesktopAddUserSharedFieldHost) collectionSteps(create func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error)) linkDesktopAddUserConcreteCollectionBodySteps {
	return linkDesktopAddUserConcreteCollectionBodySteps{
		ReadOccasionalFields: func(r *linkDesktopControlRuntime) (*linkDesktopAddUserConcreteCollectionFields, error) {
			control, err := h.control(r)
			if err != nil || control.Occasional == nil {
				return nil, err
			}
			return &control.Occasional.linkDesktopAddUserConcreteCollectionFields, nil
		},
		EnsureOccasionalFields: h.ensure,
		CreateCollection:       create,
		StoreControls: func(fields *linkDesktopAddUserConcreteCollectionFields, collection *linkDesktopControlCollectionState) error {
			if fields == nil {
				return linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Controls store")
			}
			fields.Controls = collection
			return nil
		},
	}
}

func (h *linkDesktopAddUserSharedFieldHost) renderSteps(get func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error)) linkDesktopAddUserConcreteRenderMethodSteps {
	return linkDesktopAddUserConcreteRenderMethodSteps{
		RareFieldsEnsured: func(r *linkDesktopControlRuntime) (*linkDesktopAddUserConcreteRenderRareFields, error) {
			rare, err := h.rareEnsured(r)
			if err != nil {
				return nil, err
			}
			return &rare.linkDesktopAddUserConcreteRenderRareFields, nil
		},
		GetControls: get,
		SetReadOnly: linkDesktopAddUserConcreteSetCollectionReadOnly,
	}
}
