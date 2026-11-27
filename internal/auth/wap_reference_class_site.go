package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPReferenceClassSitePending = errors.New("reference GetClassToSiteid dependency is pending")

type WAPReferenceClassSiteSteps struct {
	Lower                    func(legacy.Text) (legacy.Text, error)
	IndexOf                  WAPCultureIndexOf
	IsNumeric                func(legacy.Text) (bool, error)
	DomainPath, UsernameSite func(legacy.Text) (legacy.Text, error)
	ClassSite                func(int64) (legacy.Text, error)
}

func referenceClassSitePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPReferenceClassSitePending, name)
}

// WapTool's two-argument overload. HTTP_HOST is not normalized or stripped of
// its port: only the two literal loopback spellings bypass the database.
func GetWAPReferenceClassToSiteID(class int64, domain legacy.Text, p WAPReferenceClassSiteSteps) (legacy.Text, error) {
	x := legacy.TextFromString
	if domain == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.Lower == nil {
		return nil, referenceClassSitePending("String.ToLower")
	}
	lower, err := p.Lower(domain)
	if err != nil {
		return nil, err
	}
	if textEqual(lower, "localhost") {
		return x("1000"), nil
	}
	lower, err = p.Lower(domain)
	if err != nil {
		return nil, err
	}
	if textEqual(lower, "127.0.0.1") {
		return x("1000"), nil
	}
	if class != 0 {
		if p.ClassSite == nil {
			return nil, referenceClassSitePending("class userid SELECT")
		}
		return p.ClassSite(class)
	}
	if p.DomainPath == nil {
		return nil, referenceClassSitePending("domain realpath SELECT")
	}
	value, err := p.DomainPath(domain)
	if err != nil {
		return nil, err
	}
	if !textEqual(value, "") {
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return nil, referenceClassSitePending("String.IndexOf")
		}
		index, err := p.IndexOf(value, x("siteid="))
		if err != nil {
			return nil, err
		}
		if index > 0 {
			parts := splitUnits(value, '=')
			if len(parts) < 2 {
				return nil, &WAPPaginationIndexError{}
			}
			value = parts[1]
			if p.IsNumeric == nil {
				return nil, referenceClassSitePending("IsNumeric")
			}
			ok, err := p.IsNumeric(value)
			if err != nil {
				return nil, err
			}
			if ok {
				return value, nil
			}
			return x("0"), nil
		}
	}
	if p.UsernameSite == nil {
		return nil, referenceClassSitePending("username siteid SELECT")
	}
	value, err = p.UsernameSite(splitUnits(domain, '.')[0])
	if err != nil {
		return nil, err
	}
	if p.IsNumeric == nil {
		return nil, referenceClassSitePending("IsNumeric")
	}
	ok, err := p.IsNumeric(value)
	if err != nil {
		return nil, err
	}
	if ok {
		return value, nil
	}
	return x("0"), nil
}
