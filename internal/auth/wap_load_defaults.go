package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// Deployment fields are original page configuration inputs, not a call to the
// retired vendor licensing service. HTTP integration must use our own policy.
type WAPLoadDefaultsSteps struct {
	DeploymentVersion, DeploymentSiteID legacy.Text
	LatestLayoutOnly                    bool
	LatestLayoutVersion                 legacy.Text
	LatestLayoutSelector                func(version, ua, fallback legacy.Text) (legacy.Text, error)
	LookupSite                          func(bll any, siteID legacy.Text) (any, error)
	Model                               WAPBodyUserSteps
	MoneyName                           func(name, lang legacy.Text) (legacy.Text, error)
	AutoVersion                         func(ua legacy.Text) (legacy.Text, error)
}

var ErrWAPLoadDefaultsPending = errors.New("PageWap full-model defaults dependency is pending")

func wapLoadDefaultsPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoadDefaultsPending, name)
}

// Original state116-to-state39 interval, operating on the same full-model frame
// as LoadWAPBody. WAPSiteDefaults remains an isolated field-view facade only.
func LoadWAPDefaults(s *WAPLoadBodyState, p WAPLoadDefaultsSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	getText := func(model any, property string) (legacy.Text, error) {
		if wapNullModelReference(model) {
			return nil, legacy.ErrCLRNullString
		}
		if p.Model.UserText == nil {
			return nil, wapLoadDefaultsPending("get " + property)
		}
		return p.Model.UserText(model, property)
	}
	if textEqual(p.DeploymentVersion, "2") || textEqual(p.DeploymentVersion, "3") {
		s.SiteID = p.DeploymentSiteID
	}
	if !textEqual(s.SiteID, "0") {
		if wapNullModelReference(s.BLL) {
			return legacy.ErrCLRNullString
		}
		if p.LookupSite == nil {
			return wapLoadDefaultsPending("getSiteInfo")
		}
		site, err := p.LookupSite(s.BLL, s.SiteID)
		if err != nil {
			return err
		}
		if wapNullModelReference(site) {
			site = nil
		}
		s.Site = site
		if site != nil {
			version, err := getText(s.Site, "Version")
			if err != nil {
				return err
			}
			version = append(legacy.Text{}, version...)
			for range 43 {
				version = append(version, '|')
			}
			s.VersionValues = splitUnits(version, '|')
			if textEqual(s.Ver, "") {
				s.Ver = s.VersionValues[0]
			}
			if textEqual(s.Lang, "") {
				s.Lang = s.VersionValues[1]
			}
			if textEqual(s.Lang, "") {
				s.Lang = legacy.TextFromString("0")
			}
			if textEqual(s.Width, "") {
				s.Width = s.VersionValues[2]
			}
			if _, numeric := legacy.ParseNumeric(s.Width.String()); !numeric {
				s.Width = legacy.TextFromString("0")
			}
			if textEqual(s.VersionValues[17], "1") {
				s.HTTPStart = legacy.TextFromString("/")
			}
			// IL_1adb loads the setter receiver before the money getter/helper.
			// Later MaxPerPage reads and writes load the then-current site anew.
			receiver := s.Site
			name, err := getText(s.Site, "sitemoneyname")
			if err != nil {
				return err
			}
			if p.MoneyName == nil {
				return wapLoadDefaultsPending("GetSiteMoneyName")
			}
			money, err := p.MoneyName(name, s.Lang)
			if err != nil {
				return err
			}
			if wapNullModelReference(receiver) {
				return legacy.ErrCLRNullString
			}
			if p.Model.SetText == nil {
				return wapLoadDefaultsPending("set sitemoneyname")
			}
			if err := p.Model.SetText(receiver, "sitemoneyname", money); err != nil {
				return err
			}
			if wapNullModelReference(s.Site) {
				return legacy.ErrCLRNullString
			}
			if p.Model.UserNumber == nil {
				return wapLoadDefaultsPending("get MaxPerPage_Default")
			}
			maximum, err := p.Model.UserNumber(s.Site, "MaxPerPage_Default")
			if err != nil {
				return err
			}
			if maximum < 1 {
				if wapNullModelReference(s.Site) {
					return legacy.ErrCLRNullString
				}
				if p.Model.SetNumber == nil {
					return wapLoadDefaultsPending("set MaxPerPage_Default")
				}
				if err := p.Model.SetNumber(s.Site, "MaxPerPage_Default", 1); err != nil {
					return err
				}
			}
		}
	}
	// User-selected display policy only. The original member/permission gates
	// still execute next, and the existing SID builder retains the auth token.
	if p.LatestLayoutOnly {
		version := legacy.TextFromString("5")
		if textEqual(p.LatestLayoutVersion, "2") {
			version = legacy.TextFromString("2")
		}
		if p.LatestLayoutSelector != nil {
			var err error
			version, err = p.LatestLayoutSelector(s.Ver, s.UA, version)
			if err != nil {
				return err
			}
		}
		s.Ver = version
		return nil
	}
	if textEqual(s.Ver, "") || textEqual(s.Ver, "0") {
		if p.AutoVersion == nil {
			return wapLoadDefaultsPending("GetVersionAuto")
		}
		version, err := p.AutoVersion(s.UA)
		if err != nil {
			return err
		}
		s.Ver = version
	}
	return nil
}

// Stops before the final SID/class gate. This composition must not be used as
// an HTTP authenticator or a substitute for the still-pending whole lifecycle.
func LoadWAPDefaultsBody(s *WAPLoadBodyState, hostPrefix legacy.Text, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps) error {
	if err := LoadWAPDefaults(s, defaults); err != nil {
		return err
	}
	return LoadWAPBody(s, hostPrefix, body)
}
