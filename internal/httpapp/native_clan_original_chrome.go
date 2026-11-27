package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeClanOriginalGlobals = errors.New("native Clan original normal-page global assembly is unconfirmed")

// These are the actual selected mode and untrimmed settings, preserved where
// the existing native selector already reads them. They are not parsed header
// output, account sex/age, or assumed defaults.
type NativeClanOriginalChrome struct {
	ModeTop, ModeDown, ConfigTop, ConfigDown legacy.Text
	// The original page's live static owner after reached initialization.
	// Raw AppSettings alone cannot prove post-licensing PageTop/PageDown.
	PageStatics *auth.WAPPageStaticValues
	// NormalTop/Down require the complete reached PageWap initialization,
	// including its licensing/static and shared Random branches. Nil is not
	// an empty confirmed source and must never be filled from generic chrome.
	NormalTop, NormalDown legacy.Text
}

func (c *NativeClanOriginalChrome) bind(w *auth.WAPWMLContext, terminal bool) error {
	if c == nil || w == nil || c.ModeTop == nil || c.ModeDown == nil || c.ConfigTop == nil || c.ConfigDown == nil {
		return ErrNativeClanOriginalGlobals
	}
	site, ok := w.Site.(*auth.WAPUserModel)
	if !ok || site == nil {
		return ErrNativeClanOriginalGlobals
	}
	copy := *site
	copy.Sex, copy.Age = 0, 0
	if len(c.ModeTop) != 0 {
		copy.Sex = 1
	}
	if len(c.ModeDown) != 0 {
		copy.Age = 1
	}
	w.Site = &copy
	if !terminal {
		if c.NormalTop == nil || c.NormalDown == nil {
			return ErrNativeClanOriginalGlobals
		}
		w.GlobalTop, w.GlobalDown = slices.Clone(c.NormalTop), slices.Clone(c.NormalDown)
		return nil
	}
	if c.PageStatics == nil || c.PageStatics.PageTop == nil || c.PageStatics.PageDown == nil {
		return ErrNativeClanOriginalGlobals
	}
	// Latest ShowTipInfo resets globals to page static text, then overrides
	// each independently with its selected page mode. No version slots/ads.
	w.GlobalTop, w.GlobalDown = slices.Clone(c.PageStatics.PageTop), slices.Clone(c.PageStatics.PageDown)
	if len(c.ModeTop) != 0 {
		w.GlobalTop = slices.Clone(c.ModeTop)
	}
	if len(c.ModeDown) != 0 {
		w.GlobalDown = slices.Clone(c.ModeDown)
	}
	return nil
}
