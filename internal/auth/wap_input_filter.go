package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

type WAPInputFilterSteps struct {
	Class      func() (any, error)
	ClassAdmin func(any) (legacy.Text, error)
	Manager    func(allow, admin legacy.Text) (bool, error)
	Site       func() (any, error)
	SiteNumber func(any, string) (int64, error)
	SiteText   func(any, string) (legacy.Text, error)
	Config     func(legacy.Text) (legacy.Text, error)
	Regex      func(value, pattern legacy.Text) (legacy.Text, error)
}

// Only ordinary exceptions in the original manager try/catch are swallowed.
// Adapter gaps are not evidence of a denied manager and must remain pending.
func wapFilterPending(err error) bool {
	return errors.Is(err, ErrWAPRequestValuePending) || errors.Is(err, ErrWAPLoadInputPending) ||
		errors.Is(err, ErrWAPLoadBodyPending) || errors.Is(err, ErrWAPMessagePending) ||
		errors.Is(err, legacy.ErrWAPFilterPatternPending)
}

func FilterWAPRequest(value legacy.Text, p WAPInputFilterSteps) (legacy.Text, error) {
	manager, err := func() (bool, error) {
		if p.Class == nil {
			return false, wapRequestValuePending("ToHtm classVo")
		}
		class, err := p.Class()
		if err != nil {
			return false, err
		}
		if wapNullModelReference(class) {
			return false, legacy.ErrCLRNullString
		}
		if p.ClassAdmin == nil {
			return false, wapRequestValuePending("classVo.adminusername")
		}
		admin, err := p.ClassAdmin(class)
		if err != nil {
			return false, err
		}
		if p.Manager == nil {
			return false, wapRequestValuePending("CheckManagerLvl(04)")
		}
		return p.Manager(legacy.TextFromString("04"), admin)
	}()
	if err != nil {
		if wapFilterPending(err) {
			return nil, err
		}
		manager = false
	}
	if len(value) == 0 {
		return value, nil
	}
	site := func() (any, error) {
		if p.Site == nil {
			return nil, wapRequestValuePending("ToHtm siteVo")
		}
		return p.Site()
	}
	firstSite, err := site()
	if err != nil {
		return nil, err
	}
	if !wapNullModelReference(firstSite) && !manager {
		for _, list := range []int64{1, 2, 3} {
			current, err := site()
			if err != nil {
				return nil, err
			}
			if wapNullModelReference(current) {
				return nil, legacy.ErrCLRNullString
			}
			if p.SiteNumber == nil {
				return nil, wapRequestValuePending("siteVo.sitelist")
			}
			number, err := p.SiteNumber(current, "sitelist")
			if err != nil {
				return nil, err
			}
			if number != list {
				continue
			}
			switch list {
			case 1:
				value = value.Replace("[url", "[***").Replace("[anchor", "[***")
			case 2:
				value = value.Replace("[img", "[***")
			case 3:
				value = value.Replace("[", "*").Replace("]", "*")
			}
			break
		}
	}
	value, err = legacy.WAPFilterEscapes(value)
	if err != nil {
		return nil, err
	}
	config := func(name string) (legacy.Text, error) {
		if p.Config == nil {
			return nil, wapRequestValuePending("ToHtm GetAppString(" + name + ")")
		}
		return p.Config(legacy.TextFromString(name))
	}
	in, err := config("KL_In")
	if err != nil {
		return nil, err
	}
	all, err := config("KL_Filter_All")
	if err != nil {
		return nil, err
	}
	patterns := concatWAPGateText(in, legacy.TextFromString("|"), all)
	if !manager {
		current, err := site()
		if err != nil {
			return nil, err
		}
		if !wapNullModelReference(current) {
			current, err = site()
			if err != nil {
				return nil, err
			}
			if wapNullModelReference(current) {
				return nil, legacy.ErrCLRNullString
			}
			if p.SiteText == nil {
				return nil, wapRequestValuePending("siteVo.CharFilter")
			}
			filter, err := p.SiteText(current, "CharFilter")
			if err != nil {
				return nil, err
			}
			patterns = concatWAPGateText(patterns, legacy.TextFromString("|"), filter)
		}
	}
	patterns = patterns.Replace("[", "").Replace("]", "").Replace("*", "").Replace("+", "").Replace(".", "\\.")
	for _, pattern := range splitUnits(patterns, '|') {
		if len(pattern) == 0 {
			continue
		}
		regex := p.Regex
		if regex == nil {
			regex = legacy.WAPFilterPattern
		}
		next, err := regex(value, pattern)
		if err != nil {
			if wapFilterPending(err) {
				return nil, err
			}
			continue
		}
		value = next
	}
	if !manager {
		value = value.Replace("[sid]", "[sid2]").Replace("[sid1]", "[sid2]")
	}
	return value, nil
}

// Read from the actual full constructor/DAL/cache objects on every reached
// access. A missing or incompatible model is never replaced with a guest.
func WAPInputFilterFromState(s *WAPLoadBodyState, p WAPInputFilterSteps) WAPInputFilterSteps {
	p.Class = func() (any, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.Class, nil
	}
	p.ClassAdmin = func(class any) (legacy.Text, error) {
		model, ok := class.(*WAPClassModel)
		if !ok {
			return nil, wapRequestValuePending("full class model filter adapter")
		}
		if model == nil {
			return nil, legacy.ErrCLRNullString
		}
		return model.Admin, nil
	}
	p.Site = func() (any, error) {
		if s == nil {
			return nil, legacy.ErrCLRNullString
		}
		return s.Site, nil
	}
	model := WAPUserModelAccessors()
	p.SiteNumber, p.SiteText = model.UserNumber, model.UserText
	return p
}
