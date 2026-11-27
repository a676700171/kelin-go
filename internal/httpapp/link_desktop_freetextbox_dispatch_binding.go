package httpapp

// Select the original final FreeTextBox interface bodies for this actual
// Control. Text, ID, postdata and saved state never use a parallel control.
func bindLinkDesktopFreeTextBoxDispatch(owner *linkDesktopPageDispatchOwner, control *linkDesktopControlRuntime) (*linkDesktopFreeTextBoxStateBinding, error) {
	if owner == nil || owner.Runtime == nil || owner.Controls == nil || control == nil || control.Owner != owner.Runtime || control.Life == nil || control.Life.Loading == nil || owner.Runtime.Nodes[control.Life.Loading] != control || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || owner.Controls[control] != nil {
		return nil, linkDesktopStateObjectPending("FreeTextBox dispatch actual Control/type binding")
	}
	binding := newLinkDesktopFreeTextBoxStateBinding(control.Life.Loading.Node.Control)
	binding.ID = control.Life.Loading.id
	if err := owner.bindControl(control, &linkDesktopDispatchHandlers{Data: &linkDesktopDispatchDataHandler{
		Load: binding.loadPostData,
		// Original token060000C1 is final virtual IL2A; it raises no event.
		Changed: func() error { return nil },
	}}); err != nil {
		return nil, err
	}
	return binding, nil
}
