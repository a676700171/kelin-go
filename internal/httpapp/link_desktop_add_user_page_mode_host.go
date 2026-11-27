package httpapp

// Read the original Page fields on every property call. The reader belongs to
// the page transport host; this binder does not create a second Page state or
// infer postback from the HTTP method.
func bindLinkDesktopAddUserPagePostBack(h *linkDesktopAddUserPageControlHost, read func(*linkDesktopPageDispatch) (linkDesktopPagePostBackState, error)) error {
	if h == nil || read == nil {
		return linkDesktopStateObjectPending("addUser actual Page postback field reader")
	}
	b, err := h.actualDropdown()
	if err != nil {
		return err
	}
	if h.Page.Event == nil || h.Page.Owner.Pages[h.Page.Event] != h.Page || b.Owner.IsPostBack != nil {
		return linkDesktopStateObjectPending("addUser Page postback fields already owned or mismatched")
	}
	b.Owner.IsPostBack = func(page *linkDesktopPageDispatch) (bool, error) {
		if page != h.Page || page.Owner != b.Owner.Dispatch || page.Owner.Pages[page.Event] != page {
			return false, linkDesktopStateObjectPending("addUser IsPostBack called for another Page")
		}
		fields, err := read(page)
		if err != nil {
			return false, err
		}
		return linkDesktopPageIsPostBack(fields)
	}
	return nil
}
