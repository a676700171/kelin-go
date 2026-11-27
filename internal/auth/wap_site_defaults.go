package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

// WAPSiteDefaultsData is a view of fields used by this interval, not a reduced
// database projection. The lookup adapter must preserve full legacy hydration.
type WAPSiteDefaultsData struct {
	Version, MoneyName legacy.Text
	MaxPerPage         int64
}

type WAPSiteDefaultsState struct {
	*SIDReadState
	Site          *WAPSiteDefaultsData
	VersionValues []legacy.Text
	HTTPStart, UA legacy.Text
}

type WAPSiteDefaults struct {
	LicenseVersion, LicenseSiteID legacy.Text
	LookupSite                    func(legacy.Text) (*WAPSiteDefaultsData, error)
	MoneyName                     func(legacy.Text, legacy.Text) (legacy.Text, error)
	AutoVersion                   func(legacy.Text) (legacy.Text, error)
}

// Apply restores state 116 through the entry to state 39 of PageWap.Load.
// This selects defaults only: no response, identity or site permission is issued.
func (p WAPSiteDefaults) Apply(state *WAPSiteDefaultsState) error {
	if state == nil || state.SIDReadState == nil || p.LookupSite == nil || p.MoneyName == nil || p.AutoVersion == nil {
		return errors.New("WAP site default dependencies are missing")
	}
	if textEqual(p.LicenseVersion, "2") || textEqual(p.LicenseVersion, "3") {
		state.SiteID = p.LicenseSiteID
	}
	if !textEqual(state.SiteID, "0") {
		site, err := p.LookupSite(state.SiteID)
		if err != nil {
			return err
		}
		state.Site = site
		if site != nil {
			// String.Concat treats a null Version as empty. Split retains every
			// empty entry, including the original 43 appended separators.
			version := append(legacy.Text{}, site.Version...)
			for range 43 {
				version = append(version, '|')
			}
			state.VersionValues = splitUnits(version, '|')
			if textEqual(state.Ver, "") {
				state.Ver = state.VersionValues[0]
			}
			if textEqual(state.Lang, "") {
				state.Lang = state.VersionValues[1]
			}
			if textEqual(state.Lang, "") {
				state.Lang = legacy.TextFromString("0")
			}
			if textEqual(state.Width, "") {
				state.Width = state.VersionValues[2]
			}
			if _, numeric := legacy.ParseNumeric(state.Width.String()); !numeric {
				state.Width = legacy.TextFromString("0")
			}
			if textEqual(state.VersionValues[17], "1") {
				state.HTTPStart = legacy.TextFromString("/")
			}
			money, err := p.MoneyName(site.MoneyName, state.Lang)
			if err != nil {
				return err
			}
			site.MoneyName = money
			if site.MaxPerPage < 1 {
				site.MaxPerPage = 1
			}
		}
	}
	if textEqual(state.Ver, "") || textEqual(state.Ver, "0") {
		ver, err := p.AutoVersion(state.UA)
		if err != nil {
			return err
		}
		state.Ver = ver
	}
	return nil
}

// WAPSiteMoneyName preserves the original null/empty-only fallback and GetLang
// index behavior. In particular, whitespace and existing names are not trimmed.
func WAPSiteMoneyName(name, lang legacy.Text) (legacy.Text, error) {
	if len(name) != 0 {
		return name, nil
	}
	index, err := legacy.ParseInt64(lang.String())
	if err == nil {
		switch index {
		case 0:
			return legacy.Text{0x79ef, 0x5206}, nil
		case 1:
			return legacy.Text{0x7a4d, 0x5206}, nil
		}
	}
	return legacy.TextFromString("Integral"), nil
}
