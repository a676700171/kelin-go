package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPCheckFunctionPending = errors.New("original PageWap.CheckFunction dependency is pending")

// This is PageWap's private function-list cache, not BasePage's version cache
// and not isHasFunction's pipe-delimited, case-sensitive membership rule.
type WAPFunctionRuntime struct {
	Cache       legacy.Text
	GetFunction func() (legacy.Text, error)
	Decrypt     func(legacy.Text) (legacy.Text, error)
	Lower       func(legacy.Text) (legacy.Text, error)
}

func GetWAPFunctionText(r *WAPFunctionRuntime) (legacy.Text, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: function cache owner", ErrWAPCheckFunctionPending)
	}
	if textEqual(r.Cache, "") {
		if r.GetFunction == nil || r.Decrypt == nil || r.Lower == nil {
			return nil, fmt.Errorf("%w: GetFunction/DesDecrypt/ToLower", ErrWAPCheckFunctionPending)
		}
		value, err := r.GetFunction()
		if err != nil {
			return nil, err
		}
		value, err = r.Decrypt(value)
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, legacy.ErrCLRNullString
		}
		value, err = r.Lower(value)
		if err != nil {
			return nil, err
		}
		r.Cache = value
	}
	return r.Cache, nil
}

type WAPCheckFunctionSteps struct {
	Function     func() (legacy.Text, error)
	IndexOf      WAPCultureIndexOf
	Registration func() (legacy.Text, error)
	GetLang      func(legacy.Text) (legacy.Text, error)
	ClassNumber  func(*WAPClassModel, string) (int64, error)
	ShowTip      func(legacy.Text, legacy.Text) error
	TrialMessage legacy.Text
}

func CheckWAPFunction(s *WAPLoadBodyState, fun legacy.Text, page int64, p WAPCheckFunctionSteps) error {
	pending := func(name string) error { return fmt.Errorf("%w: %s", ErrWAPCheckFunctionPending, name) }
	if p.Function == nil {
		return pending("PageWap.a")
	}
	functions, err := p.Function()
	if err != nil {
		return err
	}
	if functions == nil {
		return legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return pending("function IndexOf")
	}
	index, err := p.IndexOf(functions, fun)
	if err != nil {
		return err
	}
	show := func(message legacy.Text, back func() (legacy.Text, error)) error {
		if p.GetLang == nil {
			return pending("GetLang")
		}
		message, err := p.GetLang(message)
		if err != nil {
			return err
		}
		url, err := back()
		if err != nil {
			return err
		}
		if p.ShowTip == nil {
			return pending("ShowTipInfo")
		}
		return p.ShowTip(message, url)
	}
	if index < 0 {
		return show(legacy.TextFromString("\u4f60\u65e0\u8d2d\u4e70\u6b64\u529f\u80fd\uff01|\u7121\u6b64\u529f\u80fd|No such function"), func() (legacy.Text, error) {
			if s == nil || s.SIDReadState == nil {
				return nil, legacy.ErrCLRNullString
			}
			// C# captures siteid before invoking classVo.childid's getter.
			site, model := s.SiteID, s.Class
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			child := model.ParentID
			if p.ClassNumber != nil {
				var err error
				child, err = p.ClassNumber(model, "childid")
				if err != nil {
					return nil, err
				}
			}
			return concatWAPGateText(legacy.TextFromString("wapindex.aspx?siteid="), site, legacy.TextFromString("&amp;classid="+strconv.FormatInt(child, 10))), nil
		})
	}
	if page > 2 {
		if p.Registration == nil {
			return pending("KL_ISREG")
		}
		reg, err := p.Registration()
		if err != nil {
			return err
		}
		if textEqual(reg, "0") {
			message := p.TrialMessage
			if message == nil {
				message = legacy.TextFromString("\u8bf7\u767b\u5f55\u67ef\u6797\u5b98\u65b9\u7f51\u7ad9\u8d2d\u4e70\u67ef\u6797WAP\u5efa\u7ad9\u7cfb\u7edf:<a href=\"http://kelink.com\">kelink.com</a>|<a href=\"http://kelink.com\">kelink.com</a>|<a href=\"http://kelink.com\">kelink.com</a>")
			}
			return show(message, func() (legacy.Text, error) { return legacy.Text{}, nil })
		}
	}
	return nil
}
