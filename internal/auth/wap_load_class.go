package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLoadClassSteps struct {
	Lookup   func(site, column legacy.Text) (*WAPClassModel, error)
	Request  func() (*WAPLoadInputRequest, error)
	IndexOf  WAPCultureIndexOf
	ShowTip  func(message, url legacy.Text) error
	Site     WAPBodyUserSteps
	NewClass func() (*WAPClassModel, error)
	// Optional setter failure/argument observation, never a replacement for
	// the original property assignment or full model identity.
	ObserveSet func(model *WAPClassModel, property string, value any) error
}

var ErrWAPLoadClassPending = errors.New("PageWap full-model class dependency is pending")

func wapLoadClassPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoadClassPending, name)
}

// State201 to the original licensing entry. Preserve a null failed lookup and
// a returning tip; neither is authorization or a completed page lifecycle.
func LoadWAPClass(s *WAPLoadBodyState, p WAPLoadClassSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	s.SID = concatWAPGateText(s.SID1, s.SID2)
	observe := func(receiver *WAPClassModel, property string, value any) error {
		if receiver == nil {
			return legacy.ErrCLRNullString
		}
		if p.ObserveSet != nil {
			return p.ObserveSet(receiver, property, value)
		}
		return nil
	}
	setNumber := func(property string, source func() (int64, error)) error {
		receiver := s.Class
		value, err := source()
		if err != nil {
			return err
		}
		if err := observe(receiver, property, value); err != nil {
			return err
		}
		switch property {
		case "classid":
			receiver.ClassID = value
		case "childid":
			receiver.ParentID = value
		case "ismodel":
			receiver.IsModel = value
		case "sitelist":
			receiver.SiteList = value
		default:
			panic("unknown original Load class number setter")
		}
		return nil
	}
	setText := func(property string, source func() (legacy.Text, error)) error {
		// As in CLR callvirt, evaluate the argument after loading the setter
		// receiver. Each later setter reloads the then-current page class.
		receiver := s.Class
		value, err := source()
		if err != nil {
			return err
		}
		if err := observe(receiver, property, value); err != nil {
			return err
		}
		switch property {
		case "needMoney":
			receiver.NeedMoney = value
		case "password":
			receiver.Password = value
		case "allowUser":
			receiver.AllowUser = value
		case "adminusername":
			receiver.Admin = value
		case "classname":
			receiver.Name = value
		case "position":
			receiver.Position = value
		case "siteimg":
			receiver.SiteImg = value
		case "introduce":
			receiver.Introduce = value
		case "sitedowntip":
			receiver.DownTip = value
		case "siterowremark":
			receiver.RowRemark = value
		default:
			panic("unknown original Load class text setter")
		}
		return nil
	}
	clear := func() error {
		for _, property := range []string{"classid", "childid", "ismodel"} {
			if err := setNumber(property, func() (int64, error) { return 0, nil }); err != nil {
				return err
			}
		}
		for _, property := range []string{"needMoney", "password", "allowUser", "adminusername"} {
			if err := setText(property, func() (legacy.Text, error) { return legacy.Text{}, nil }); err != nil {
				return err
			}
		}
		return nil
	}
	if textEqual(s.ClassID, "0") {
		if err := clear(); err != nil {
			return err
		}
		for _, field := range []struct{ source, target string }{
			{"sitename", "classname"}, {"siteposition", "position"}, {"siteimg", "siteimg"},
			{"siteuptip", "introduce"}, {"sitedowntip", "sitedowntip"}, {"siterowremark", "siterowremark"},
		} {
			if err := setText(field.target, func() (legacy.Text, error) {
				if wapNullModelReference(s.Site) {
					return nil, legacy.ErrCLRNullString
				}
				if p.Site.UserText == nil {
					return nil, wapLoadClassPending("get " + field.source)
				}
				return p.Site.UserText(s.Site, field.source)
			}); err != nil {
				return err
			}
		}
		return setNumber("sitelist", func() (int64, error) {
			if wapNullModelReference(s.Site) {
				return 0, legacy.ErrCLRNullString
			}
			if p.Site.UserNumber == nil {
				return 0, wapLoadClassPending("get sitelistflag")
			}
			return p.Site.UserNumber(s.Site, "sitelistflag")
		})
	}
	if p.Lookup == nil {
		return wapLoadClassPending("getClassInfo")
	}
	model, err := p.Lookup(s.SiteID, s.ClassID)
	if err != nil {
		return err
	}
	s.Class = model
	if model != nil {
		return nil
	}
	if p.Request == nil {
		return wapLoadClassPending("Request")
	}
	r, err := p.Request()
	if err != nil {
		return err
	}
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.ServerVariables == nil {
		return wapLoadClassPending("Request.ServerVariables")
	}
	variables, err := r.ServerVariables()
	if err != nil {
		return err
	}
	if variables == nil {
		return legacy.ErrCLRNullString
	}
	if variables.Get == nil {
		return wapLoadClassPending("ServerVariables.Get(Path_Info)")
	}
	path, err := variables.Get(legacy.TextFromString("Path_Info"))
	if err != nil {
		return err
	}
	if path == nil {
		return legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return wapLoadClassPending("path.IndexOf")
	}
	rizhi, err := p.IndexOf(path, legacy.TextFromString("rizhi"))
	if err != nil {
		return err
	}
	if rizhi < 0 {
		album, err := p.IndexOf(path, legacy.TextFromString("album"))
		if err != nil {
			return err
		}
		if album < 0 {
			if p.ShowTip == nil {
				return wapLoadClassPending("missing class tip")
			}
			return p.ShowTip(legacy.TextFromString("\u65e0\u6548\u680f\u76ee\uff01\u53ef\u80fd\u680f\u76ee\u5df2\u5220\u9664\uff0c\u5982\u679c\u4f60\u662f\u7ba1\u7406\u5458\uff0c\u4f60\u9700\u8981\u7528IE\u767b\u5f55WEB\u540e\u53f0\u7ba1\u7406(\u5982\u5220\u9664\uff0c\u4fee\u6539\u7b49)\uff01"), legacy.Text{})
		}
	}
	if p.NewClass != nil {
		model, err = p.NewClass()
		if err != nil {
			return err
		}
	} else {
		model = NewWAPClassModel()
	}
	s.Class = model
	s.ClassID = legacy.TextFromString("0")
	return clear()
}

func LoadWAPInputBodyClass(s *WAPLoadBodyState, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps, class WAPLoadClassSteps) error {
	if err := LoadWAPInputBody(s, input, defaults, body); err != nil {
		return err
	}
	class.Request = input.Source.Request
	class.ShowTip = body.ShowTip
	class.Site = body.User
	return LoadWAPClass(s, class)
}
