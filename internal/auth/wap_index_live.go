package auth

import "kelin-go/internal/legacy"

// A List is a reference object: cached aliases see Count and item mutations.
type WAPClassList struct{ Rows []*WAPClassModel }

func WAPClassListFromRows(rows []*WAPClassModel) *WAPClassList {
	if rows == nil {
		return nil
	}
	return &WAPClassList{Rows: rows}
}

// Get retains the original Dictionary.TryGetValue out-field boundary.
type WAPLiveIndexCache struct {
	Get func(key legacy.Text, out **WAPClassList) error
	Add func(key legacy.Text, rows *WAPClassList) error
}

type WAPLiveIndexSteps struct {
	OpenCache       func() (legacy.Text, error)
	Cache           func() (*WAPLiveIndexCache, error)
	Children        func(site, column int64) (*WAPClassList, error)
	Model           WAPBodyUserSteps
	ClassText       func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber     func(*WAPClassModel, string) (int64, error)
	ObserveSet      func(*WAPClassModel, string, any) error
	Template        func() (legacy.Text, error)
	WebTemplate     *WAPLiveIndexWebSteps
	Lower           func(legacy.Text) (legacy.Text, error)
	StartsWith      WAPCultureStartsWith
	Query           func() (legacy.Text, error)
	Charge          func(key, query, back legacy.Text) error
	Path            func(legacy.Text) error
	Lang            func(legacy.Text) (legacy.Text, error)
	Top             func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Down            func(*WAPWMLContext) (legacy.Text, error)
	Convert         func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Visit           func(legacy.Text) error
	ReferenceOutput func() (bool, error)
	ReferenceCenter func() (bool, error)
}

// Constructors initialize the original list/builder/models before this entry.
// A terminal base-Load result never invokes the derived homepage Page_Load.
func LoadWAPHomepage(s *WAPLoadBodyState, bootstrap WAPBootstrapSteps, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps, class WAPLoadClassSteps, completion WAPLoadCompletionSteps, page WAPLiveIndexSteps) error {
	continued, err := loadWAPLifecycle(s, bootstrap, input, defaults, body, class, completion)
	if err != nil || !continued {
		return err
	}
	page.Model, page.Lang, page.ObserveSet = body.User, body.User.GetLang, class.ObserveSet
	return LoadWAPLiveIndex(s, page)
}

// Page_Load uses the same frame, models, list, builder and WML as base Load.
// It still requires real template/permission/charge/visit/render adapters.
func LoadWAPLiveIndex(s *WAPLoadBodyState, p WAPLiveIndexSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	classText := p.ClassText
	if classText == nil {
		classText = wapIndexClassText
	}
	classNumber := p.ClassNumber
	if classNumber == nil {
		classNumber = wapIndexClassNumber
	}
	template := p.Template
	if p.WebTemplate != nil {
		web := *p.WebTemplate
		if web.ClassText == nil {
			web.ClassText = classText
		}
		if web.ClassNumber == nil {
			web.ClassNumber = classNumber
		}
		if web.Lower == nil {
			web.Lower = p.Lower
		}
		if web.Query == nil {
			web.Query = p.Query
		}
		if web.Charge == nil {
			web.Charge = p.Charge
		}
		if web.Path == nil {
			web.Path = p.Path
		}
		template = func() (legacy.Text, error) { return ShowWAPLiveWEBIndex(s, web) }
	}
	return loadWAPIndex(&wapIndexFrame[*WAPClassModel, *WAPClassList]{
		Version: &s.Ver, SiteID: &s.SiteID, ClassID: &s.ClassID, UserID: &s.UserID,
		SID: &s.SID, Nickname: &s.Nickname, HTTPStart: &s.HTTPStart,
		Class: func() *WAPClassModel { return s.Class }, Site: func() any { return s.Site },
		Children: &s.Children, Body: &s.Body, Output: &s.Output,
		NullList:  func(rows *WAPClassList) bool { return rows == nil },
		ListCount: func(rows *WAPClassList) int { return len(rows.Rows) },
		ListItem:  func(rows *WAPClassList, i int) *WAPClassModel { return rows.Rows[i] },
	}, wapIndexSteps[*WAPClassModel, *WAPClassList]{
		OpenCache: p.OpenCache, Children: p.Children,
		ReferenceOutput: p.ReferenceOutput,
		ReferenceCenter: p.ReferenceCenter,
		Cache: func() (*wapIndexCache[*WAPClassModel, *WAPClassList], error) {
			if p.Cache == nil {
				return nil, wapIndexPending("cache owner")
			}
			cache, err := p.Cache()
			if err != nil || cache == nil {
				return nil, err
			}
			return &wapIndexCache[*WAPClassModel, *WAPClassList]{Get: cache.Get, Add: cache.Add}, nil
		},
		SiteText: p.Model.UserText, SiteNumber: p.Model.UserNumber,
		ClassText: classText, ClassNumber: classNumber,
		SetClassText: func(model *WAPClassModel, name string, value legacy.Text) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if p.ObserveSet != nil {
				if err := p.ObserveSet(model, name, value); err != nil {
					return err
				}
			}
			switch name {
			case "classname":
				model.Name = value
			case "position":
				model.Position = value
			case "siteimg":
				model.SiteImg = value
			case "introduce":
				model.Introduce = value
			case "sitedowntip":
				model.DownTip = value
			case "siterowremark":
				model.RowRemark = value
			default:
				return wapIndexPending("set " + name)
			}
			return nil
		},
		SetClassNumber: func(model *WAPClassModel, name string, value int64) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			if p.ObserveSet != nil {
				if err := p.ObserveSet(model, name, value); err != nil {
					return err
				}
			}
			switch name {
			case "childid":
				model.ParentID = value
			case "sitelist":
				model.SiteList = value
			default:
				return wapIndexPending("set " + name)
			}
			return nil
		},
		Template: template, Lower: p.Lower, StartsWith: p.StartsWith,
		Query: p.Query, Charge: p.Charge, Path: p.Path, Lang: p.Lang,
		Top: func(title legacy.Text) (legacy.Text, error) {
			if p.Top == nil {
				return nil, wapIndexPending("showTop")
			}
			return p.Top(title, s.WML)
		},
		Down: func() (legacy.Text, error) {
			if p.Down == nil {
				return nil, wapIndexPending("showDown")
			}
			return p.Down(s.WML)
		},
		Convert: func(value legacy.Text) (legacy.Text, error) {
			if p.Convert == nil {
				return nil, wapIndexPending("ToWML")
			}
			return p.Convert(value, s.WML)
		}, Visit: p.Visit,
	})
}

func wapIndexClassText(model *WAPClassModel, name string) (legacy.Text, error) {
	if model == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "classname":
		return model.Name, nil
	case "position":
		return model.Position, nil
	case "siteimg":
		return model.SiteImg, nil
	case "introduce":
		return model.Introduce, nil
	case "sitedowntip":
		return model.DownTip, nil
	case "siterowremark":
		return model.RowRemark, nil
	case "typePath":
		return model.TypePath, nil
	}
	return nil, wapIndexPending("class " + name)
}

func wapIndexClassNumber(model *WAPClassModel, name string) (int64, error) {
	if model == nil {
		return 0, legacy.ErrCLRNullString
	}
	switch name {
	case "classid":
		return model.ClassID, nil
	case "childid":
		return model.ParentID, nil
	case "sitelist":
		return model.SiteList, nil
	case "ishidden":
		return model.IsHidden, nil
	}
	return 0, wapIndexPending("class " + name)
}
