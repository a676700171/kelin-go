package auth

import "kelin-go/internal/legacy"

type WAPIndexSite struct {
	Name, Position, Image, UpTip, DownTip, RowRemark legacy.Text
	SiteList                                         int64
}

type WAPIndexPageState struct {
	Version, SiteID, ClassID, UserID, SID, Nickname, HTTPStart legacy.Text
	Class                                                      *WAPIndexClass
	Site                                                       *WAPIndexSite
	Children                                                   []*WAPIndexClass
	Body                                                       *legacy.Text
	Output                                                     legacy.Text
}

type WAPIndexCache struct {
	Get func(key legacy.Text) ([]*WAPIndexClass, error)
	Add func(key legacy.Text, children []*WAPIndexClass) error
}

type WAPIndexPageSteps struct {
	OpenCache  func() (legacy.Text, error)
	Cache      func() (*WAPIndexCache, error)
	Children   func(site, column int64) ([]*WAPIndexClass, error)
	Template   func() (legacy.Text, error)
	Lower      func(legacy.Text) (legacy.Text, error)
	StartsWith WAPCultureStartsWith
	Query      func() (legacy.Text, error)
	Charge     func(key, query, back legacy.Text) error
	Path       func(legacy.Text) error
	Lang       func(legacy.Text) (legacy.Text, error)
	Top        func(title legacy.Text) (legacy.Text, error)
	Down       func() (legacy.Text, error)
	Convert    func(legacy.Text) (legacy.Text, error)
	Visit      func(legacy.Text) error
}

// The isolated fixture facade and full-model Page_Load use the same core.
func LoadWAPIndex(s *WAPIndexPageState, p WAPIndexPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return loadWAPIndex(&wapIndexFrame[*WAPIndexClass, []*WAPIndexClass]{
		Version: &s.Version, SiteID: &s.SiteID, ClassID: &s.ClassID, UserID: &s.UserID,
		SID: &s.SID, Nickname: &s.Nickname, HTTPStart: &s.HTTPStart,
		Class: func() *WAPIndexClass { return s.Class }, Site: func() any { return s.Site },
		Children: &s.Children, Body: &s.Body, Output: &s.Output,
		NullList:  func(rows []*WAPIndexClass) bool { return rows == nil },
		ListCount: func(rows []*WAPIndexClass) int { return len(rows) },
		ListItem:  func(rows []*WAPIndexClass, i int) *WAPIndexClass { return rows[i] },
	}, wapIndexSteps[*WAPIndexClass, []*WAPIndexClass]{
		OpenCache: p.OpenCache, Children: p.Children,
		Cache: func() (*wapIndexCache[*WAPIndexClass, []*WAPIndexClass], error) {
			if p.Cache == nil {
				return nil, wapIndexPending("cache owner")
			}
			cache, err := p.Cache()
			if err != nil || cache == nil {
				return nil, err
			}
			result := &wapIndexCache[*WAPIndexClass, []*WAPIndexClass]{Add: cache.Add}
			if cache.Get != nil {
				result.Get = func(key legacy.Text, out *[]*WAPIndexClass) error {
					rows, err := cache.Get(key)
					if err == nil {
						*out = rows
					}
					return err
				}
			}
			return result, nil
		},
		SiteText: func(model any, name string) (legacy.Text, error) {
			site := model.(*WAPIndexSite)
			if site == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "sitename":
				return site.Name, nil
			case "siteposition":
				return site.Position, nil
			case "siteimg":
				return site.Image, nil
			case "siteuptip":
				return site.UpTip, nil
			case "sitedowntip":
				return site.DownTip, nil
			case "siterowremark":
				return site.RowRemark, nil
			}
			return nil, wapIndexPending("site " + name)
		},
		SiteNumber: func(model any, name string) (int64, error) {
			site := model.(*WAPIndexSite)
			if site == nil {
				return 0, legacy.ErrCLRNullString
			}
			if name != "sitelistflag" {
				return 0, wapIndexPending("site " + name)
			}
			return site.SiteList, nil
		},
		ClassText: func(model *WAPIndexClass, name string) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			switch name {
			case "classname":
				return model.Name, nil
			case "position":
				return model.Position, nil
			case "siteimg":
				return model.Image, nil
			case "introduce":
				return model.UpTip, nil
			case "sitedowntip":
				return model.DownTip, nil
			case "siterowremark":
				return model.RowRemark, nil
			case "typePath":
				return model.TypePath, nil
			}
			return nil, wapIndexPending("class " + name)
		},
		ClassNumber: func(model *WAPIndexClass, name string) (int64, error) {
			if model == nil {
				return 0, legacy.ErrCLRNullString
			}
			switch name {
			case "classid":
				return model.ID, nil
			case "childid":
				return model.ParentID, nil
			case "sitelist":
				return model.SiteList, nil
			case "ishidden":
				return model.Hidden, nil
			}
			return 0, wapIndexPending("class " + name)
		},
		SetClassText: func(model *WAPIndexClass, name string, value legacy.Text) error {
			if model == nil {
				return legacy.ErrCLRNullString
			}
			switch name {
			case "classname":
				model.Name = value
			case "position":
				model.Position = value
			case "siteimg":
				model.Image = value
			case "introduce":
				model.UpTip = value
			case "sitedowntip":
				model.DownTip = value
			case "siterowremark":
				model.RowRemark = value
			default:
				return wapIndexPending("set " + name)
			}
			return nil
		},
		SetClassNumber: func(model *WAPIndexClass, name string, value int64) error {
			if model == nil {
				return legacy.ErrCLRNullString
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
		Template: p.Template, Lower: p.Lower, StartsWith: p.StartsWith,
		Query: p.Query, Charge: p.Charge, Path: p.Path, Lang: p.Lang,
		Top: p.Top, Down: p.Down, Convert: p.Convert, Visit: p.Visit,
	})
}

func replaceWAPIndexView(template, body legacy.Text) legacy.Text {
	return replaceWAPTextUnits(template, legacy.TextFromString("[view]"), body)
}
