package httpapp

import "kelin-go/internal/render"

// ListControl.TrackViewState06003B36: nonvirtual WebControl tracking, followed
// by virtual Items and nonvirtual collection tracking. Items may create and
// track a collection itself; the final collection track is still mandatory.
func trackLinkDesktopOriginalListControlState(b *linkDesktopDropDownStateBinding) error {
	if b == nil || b.Owner == nil {
		return linkDesktopStateObjectPending("ListControl tracking same-owner receiver")
	}
	current, err := b.Owner.control(b.Runtime)
	if err != nil {
		return err
	}
	if current != b || b.Web == nil || b.Web.Runtime != b.Runtime {
		return linkDesktopStateObjectPending("ListControl tracking actual WebControl binding")
	}
	if err := b.Web.track(); err != nil {
		return err
	}
	items, err := b.Owner.items(b.Runtime)
	if err != nil {
		return err
	}
	p := linkDesktopListCollectionLifeSteps()
	p.Collection = items
	return render.TrackLinkDesktopListItemCollectionViewState(p)
}
