package httpapp

import "kelin-go/internal/legacy"

// Only the saved InitRecursive body is implemented here. Concrete virtual
// targets, statics and naming/theme helpers must be supplied independently.
type linkDesktopAddUserSharedInitSteps struct {
	ResolveAdapterVirtual        func(*linkDesktopControlRuntime) (*linkDesktopControlTreeAdapter, error)
	SetCollectionReadOnly        func(*linkDesktopControlCollectionState, legacy.Text) (legacy.Text, error)
	CollectionCountVirtual       func(*linkDesktopControlCollectionState) (int32, error)
	CollectionItemVirtual        func(*linkDesktopControlCollectionState, int32) (*linkDesktopControlRuntime, error)
	UpdateNamingContainerVirtual func(*linkDesktopControlRuntime, *linkDesktopControlRuntime) error
	GenerateAutomaticIDVirtual   func(*linkDesktopControlRuntime) error
	GetPageVirtual               func(*linkDesktopControlRuntime) (any, error)
	ChildInitVirtual             func(*linkDesktopControlRuntime, *linkDesktopControlRuntime) error
	DesignMode                   func(*linkDesktopControlRuntime) (bool, error)
	ContainsThemeVirtual         func(any) (bool, error)
	EnableThemingVirtual         func(*linkDesktopControlRuntime) (bool, error)
	ApplySkin                    func(*linkDesktopControlRuntime, any) error
	EventArgsEmpty               func() (any, error)
	OnInitVirtual                func(*linkDesktopControlRuntime, any) error
	AdapterOnInitVirtual         func(*linkDesktopControlTreeAdapter, any) error
	TrackViewStateVirtual        func(*linkDesktopControlRuntime) error
}

func (h *linkDesktopAddUserSharedFieldHost) initCollection(r *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
	f, err := h.control(r)
	if err != nil {
		return nil, err
	}
	if f.Occasional == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "InitRecursive OccasionalFields.Controls ldfld")
	}
	return f.Occasional.Controls, nil
}

func linkDesktopAddUserSharedInitReadOnly(c *linkDesktopControlCollectionState, value legacy.Text, s linkDesktopAddUserSharedInitSteps) (legacy.Text, error) {
	if c == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "InitRecursive SetCollectionReadOnly callvirt")
	}
	if s.SetCollectionReadOnly == nil {
		return nil, linkDesktopStateObjectPending("actual InitRecursive SetCollectionReadOnly virtual slot")
	}
	return s.SetCollectionReadOnly(c, value)
}

func linkDesktopAddUserSharedInitPage(r *linkDesktopControlRuntime, s linkDesktopAddUserSharedInitSteps) (any, error) {
	if s.GetPageVirtual == nil {
		return nil, linkDesktopStateObjectPending("actual InitRecursive Control.get_Page virtual slot")
	}
	return s.GetPageVirtual(r)
}

func (h *linkDesktopAddUserSharedFieldHost) initTheme(r *linkDesktopControlRuntime, s linkDesktopAddUserSharedInitSteps) error {
	page, err := linkDesktopAddUserSharedInitPage(r, s)
	if err != nil || linkDesktopControlStateNull(page) {
		return err
	}
	if s.DesignMode == nil {
		return linkDesktopStateObjectPending("actual InitRecursive Control.DesignMode")
	}
	design, err := s.DesignMode(r)
	if err != nil || design {
		return err
	}
	page, err = linkDesktopAddUserSharedInitPage(r, s)
	if err != nil {
		return err
	}
	if linkDesktopControlStateNull(page) {
		return linkDesktopStateFailure("NullReferenceException", "InitRecursive Page.ContainsTheme callvirt")
	}
	if s.ContainsThemeVirtual == nil {
		return linkDesktopStateObjectPending("actual InitRecursive Page.ContainsTheme virtual slot")
	}
	theme, err := s.ContainsThemeVirtual(page)
	if err != nil || !theme {
		return err
	}
	if s.EnableThemingVirtual == nil {
		return linkDesktopStateObjectPending("actual InitRecursive Control.EnableTheming virtual slot")
	}
	enabled, err := s.EnableThemingVirtual(r)
	if err != nil || !enabled {
		return err
	}
	page, err = linkDesktopAddUserSharedInitPage(r, s)
	if err != nil {
		return err
	}
	if s.ApplySkin == nil {
		return linkDesktopStateObjectPending("actual InitRecursive Control.ApplySkin")
	}
	return s.ApplySkin(r, page)
}

// Control.InitRecursive06002EA4: no finally restores a failed traversal.
// Count/naming/child are locals; collection and Page receivers are reread.
func (h *linkDesktopAddUserSharedFieldHost) initRecursive(r, naming *linkDesktopControlRuntime, s linkDesktopAddUserSharedInitSteps) error {
	if _, err := h.control(r); err != nil {
		return err
	}
	if s.ResolveAdapterVirtual == nil {
		return linkDesktopStateObjectPending("actual InitRecursive Control.ResolveAdapter virtual slot")
	}
	if _, err := s.ResolveAdapterVirtual(r); err != nil {
		return err
	}
	f, err := h.control(r)
	if err != nil {
		return err
	}
	if f.Occasional != nil {
		c, err := h.initCollection(r)
		if err != nil {
			return err
		}
		if c != nil {
			if r.Life.Loading.Node.Control.Flags&128 != 0 {
				naming = r
			}
			c, err = h.initCollection(r)
			if err != nil {
				return err
			}
			previous, err := linkDesktopAddUserSharedInitReadOnly(c, legacy.TextFromString("Parent_collections_readonly"), s)
			if err != nil {
				return err
			}
			c, err = h.initCollection(r)
			if err != nil {
				return err
			}
			if c == nil {
				return linkDesktopStateFailure("NullReferenceException", "InitRecursive Count callvirt")
			}
			if s.CollectionCountVirtual == nil {
				return linkDesktopStateObjectPending("actual InitRecursive ControlCollection.Count virtual slot")
			}
			count, err := s.CollectionCountVirtual(c)
			if err != nil {
				return err
			}
			for i := int32(0); i < count; i++ {
				c, err = h.initCollection(r)
				if err != nil {
					return err
				}
				if c == nil {
					return linkDesktopStateFailure("NullReferenceException", "InitRecursive Item callvirt")
				}
				if s.CollectionItemVirtual == nil {
					return linkDesktopStateObjectPending("actual InitRecursive ControlCollection.Item virtual slot")
				}
				child, err := s.CollectionItemVirtual(c, i)
				if err != nil {
					return err
				}
				if child == nil {
					return linkDesktopStateFailure("NullReferenceException", "InitRecursive child UpdateNamingContainer callvirt")
				}
				if s.UpdateNamingContainerVirtual == nil {
					return linkDesktopStateObjectPending("actual InitRecursive UpdateNamingContainer virtual slot")
				}
				if err := s.UpdateNamingContainerVirtual(child, naming); err != nil {
					return err
				}
				if _, err := h.control(child); err != nil {
					return err
				}
				if child.Life.Loading.RawID == nil && naming != nil && child.Life.Loading.Node.Control.Flags&64 == 0 {
					if s.GenerateAutomaticIDVirtual == nil {
						return linkDesktopStateObjectPending("actual InitRecursive GenerateAutomaticID virtual slot")
					}
					if err := s.GenerateAutomaticIDVirtual(child); err != nil {
						return err
					}
				}
				page, err := linkDesktopAddUserSharedInitPage(r, s)
				if err != nil {
					return err
				}
				child.Life.PageField = page
				if s.ChildInitVirtual == nil {
					return linkDesktopStateObjectPending("actual child InitRecursive virtual slot")
				}
				if err := s.ChildInitVirtual(child, naming); err != nil {
					return err
				}
			}
			c, err = h.initCollection(r)
			if err != nil {
				return err
			}
			if _, err := linkDesktopAddUserSharedInitReadOnly(c, previous, s); err != nil {
				return err
			}
		}
	}
	if r.Life.Loading.Node.Control.State < 3 {
		r.Life.Loading.Node.Control.State = 2
		if err := h.initTheme(r, s); err != nil {
			return err
		}
		adapter := r.Life.Loading.Node.Adapter
		var selected *linkDesktopControlTreeAdapter
		if adapter != nil {
			selected = r.Life.Loading.Node.Adapter
		}
		if s.EventArgsEmpty == nil {
			return linkDesktopStateObjectPending("actual EventArgs.Empty static at InitRecursive")
		}
		args, err := s.EventArgsEmpty()
		if err != nil {
			return err
		}
		if adapter != nil {
			if selected == nil {
				return linkDesktopStateFailure("NullReferenceException", "InitRecursive adapter OnInit callvirt")
			}
			if s.AdapterOnInitVirtual == nil {
				return linkDesktopStateObjectPending("actual ControlAdapter.OnInit virtual slot")
			}
			if err := s.AdapterOnInitVirtual(selected, args); err != nil {
				return err
			}
		} else {
			if s.OnInitVirtual == nil {
				return linkDesktopStateObjectPending("actual Control.OnInit virtual slot")
			}
			if err := s.OnInitVirtual(r, args); err != nil {
				return err
			}
		}
		r.Life.Loading.Node.Control.State = 3
	}
	if s.TrackViewStateVirtual == nil {
		return linkDesktopStateObjectPending("actual Control.TrackViewState virtual slot")
	}
	return s.TrackViewStateVirtual(r)
}
