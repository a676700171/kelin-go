package auth

import "kelin-go/internal/legacy"

// WAPIndexClass keeps null strings and UTF-16 units until the response boundary.
// It is the homepage's projection, not a replacement for the stored class model.
type WAPIndexClass struct {
	ID, ParentID, SiteList, Hidden                             int64
	Name, Position, Image, UpTip, DownTip, RowRemark, TypePath legacy.Text
}

type WAPIndexWebState struct {
	Open, Version, SiteID, ClassID, CSS legacy.Text
	Class                               *WAPIndexClass
	Children                            []*WAPIndexClass
}

type WAPIndexWebSteps struct {
	Template WAPWebTemplateSteps
	Lower    func(legacy.Text) (legacy.Text, error)
	Query    func() (legacy.Text, error)
	Charge   func(key, query, back legacy.Text) error
	Path     func(legacy.Text) error
}

// ShowWAPWEBIndex is WapIndex.ShowWEB_index, not PageWap.ShowWEB_list/view.
// Navigation and charging remain explicit edges; this does not load a page.
func ShowWAPWEBIndex(s WAPIndexWebState, p WAPIndexWebSteps) (legacy.Text, error) {
	return showWAPIndexWeb(&wapIndexWebFrame[*WAPIndexClass]{
		Open:    func() (legacy.Text, error) { return s.Open, nil },
		Version: &s.Version, SiteID: &s.SiteID, ClassID: &s.ClassID, CSS: &s.CSS,
		Class:        func() *WAPIndexClass { return s.Class },
		NullChildren: func() bool { return s.Children == nil },
	}, wapIndexWebSteps[*WAPIndexClass]{
		Template: p.Template, TemplateText: wapIndexTemplateText,
		ClassText: func(c *WAPIndexClass, name string) (legacy.Text, error) {
			if c == nil {
				return nil, legacy.ErrCLRNullString
			}
			return c.TypePath, nil
		},
		ClassNumber: func(c *WAPIndexClass, name string) (int64, error) {
			if c == nil {
				return 0, legacy.ErrCLRNullString
			}
			if name == "childid" {
				return c.ParentID, nil
			}
			return c.ID, nil
		},
		Lower: p.Lower, Query: p.Query, Charge: p.Charge, Path: p.Path,
	})
}
