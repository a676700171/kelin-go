package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPLiveIndexWebSteps struct {
	OpenWeb      func() (legacy.Text, error)
	Template     WAPWebTemplateSteps
	TemplateText func(*WAPWebTemplateModel, string) (legacy.Text, error)
	ClassText    func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber  func(*WAPClassModel, string) (int64, error)
	Lower        func(legacy.Text) (legacy.Text, error)
	Query        func() (legacy.Text, error)
	Charge       func(key, query, back legacy.Text) error
	Path         func(legacy.Text) error
}

// The derived template method reads the base frame's actual fields/models.
func ShowWAPLiveWEBIndex(s *WAPLoadBodyState, p WAPLiveIndexWebSteps) (legacy.Text, error) {
	if s == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	classText, classNumber, templateText := p.ClassText, p.ClassNumber, p.TemplateText
	if classText == nil {
		classText = wapIndexClassText
	}
	if classNumber == nil {
		classNumber = wapIndexClassNumber
	}
	if templateText == nil {
		templateText = wapIndexTemplateText
	}
	return showWAPIndexWeb(&wapIndexWebFrame[*WAPClassModel]{
		Open: p.OpenWeb, Version: &s.Ver, SiteID: &s.SiteID, ClassID: &s.ClassID, CSS: &s.CS,
		Class:        func() *WAPClassModel { return s.Class },
		NullChildren: func() bool { return s.Children == nil },
	}, wapIndexWebSteps[*WAPClassModel]{
		Template: p.Template, TemplateText: templateText,
		ClassText: classText, ClassNumber: classNumber,
		Lower: p.Lower, Query: p.Query, Charge: p.Charge, Path: p.Path,
	})
}

type wapIndexWebFrame[C any] struct {
	Open                          func() (legacy.Text, error)
	Version, SiteID, ClassID, CSS *legacy.Text
	Class                         func() C
	NullChildren                  func() bool
}

type wapIndexWebSteps[C any] struct {
	Template     WAPWebTemplateSteps
	TemplateText func(*WAPWebTemplateModel, string) (legacy.Text, error)
	ClassText    func(C, string) (legacy.Text, error)
	ClassNumber  func(C, string) (int64, error)
	Lower        func(legacy.Text) (legacy.Text, error)
	Query        func() (legacy.Text, error)
	Charge       func(legacy.Text, legacy.Text, legacy.Text) error
	Path         func(legacy.Text) error
}

func showWAPIndexWeb[C any](s *wapIndexWebFrame[C], p wapIndexWebSteps[C]) (legacy.Text, error) {
	if s.Open == nil {
		return nil, wapIndexPending("KL_Open_Web")
	}
	open, err := s.Open()
	if err != nil {
		return nil, err
	}
	if !textEqual(open, "1") || (!textEqual(*s.Version, "3") && !textEqual(*s.Version, "4")) {
		return legacy.Text{}, nil
	}
	t := p.Template
	if t.Config == nil {
		return nil, wapIndexPending("web config")
	}
	instance, err := t.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	lookup, err := newWAPTemplateLookup(t, instance)
	if err != nil {
		return nil, err
	}
	root := textEqual(*s.ClassID, "0")
	if !root {
		// List nullness selects the branch once, before the two Lower calls.
		nullChildren := s.NullChildren()
		if textEqual(*s.ClassID, "0") {
			return legacy.Text{}, nil
		}
		lower := func() (legacy.Text, error) {
			path, err := p.ClassText(s.Class(), "typePath")
			if err != nil {
				return nil, err
			}
			if path == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.Lower == nil {
				return nil, wapIndexPending("web ToLower")
			}
			return p.Lower(path)
		}
		path, err := lower()
		if err != nil {
			return nil, err
		}
		defaultModule := textEqual(path, "null/index.asp")
		if !defaultModule {
			path, err = lower()
			if err != nil {
				return nil, err
			}
			defaultModule = textEqual(path, "null/index.aspx")
		}
		if !defaultModule {
			if nullChildren {
				path, err = p.ClassText(s.Class(), "typePath")
				if err != nil {
					return nil, err
				}
				if p.Path == nil {
					return nil, wapIndexPending("web getPath")
				}
				if err = p.Path(path); err != nil {
					return nil, err
				}
			}
			return legacy.Text{}, nil
		}
		key := concatWAPGateText(legacy.TextFromString("CLASS"), *s.ClassID)
		if p.Query == nil {
			return nil, wapIndexPending("web query")
		}
		query, err := p.Query()
		if err != nil {
			return nil, err
		}
		// SiteID is evaluated before the parent getter, but after Query.
		backSite := *s.SiteID
		parent, err := p.ClassNumber(s.Class(), "childid")
		if err != nil {
			return nil, err
		}
		back := concatWAPGateText(legacy.TextFromString("wapindex.aspx?siteid="), backSite,
			legacy.TextFromString("&amp;classid="+strconv.FormatInt(parent, 10)))
		if p.Charge == nil {
			return nil, wapIndexPending("web charge")
		}
		if err = p.Charge(key, query, back); err != nil {
			return nil, err
		}
	}
	site, err := parseWAPWebTemplateID(*s.SiteID)
	if err != nil {
		return nil, err
	}
	column := int64(0)
	if !root {
		column, err = p.ClassNumber(s.Class(), "classid")
		if err != nil {
			return nil, err
		}
	}
	if lookup == nil {
		return nil, wapIndexPending("web lookup")
	}
	model, err := lookup(site, column)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return legacy.Text{}, nil
	}
	// Keep the post-Lookup version branch, not snapshots of HTML/config.
	suffix := "3_2"
	if !textEqual(*s.Version, "3") {
		suffix = "4_2"
	}
	html, err := p.TemplateText(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	if textEqual(html, "") {
		return legacy.Text{}, nil
	}
	html, err = p.TemplateText(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	if textEqual(html, "<P>&nbsp;</P>") {
		return legacy.Text{}, nil
	}
	if t.CSS == nil {
		return nil, wapIndexPending("web CSS")
	}
	css, err := t.CSS(*s.SiteID, *s.CSS)
	if err != nil {
		return nil, err
	}
	config, err := p.TemplateText(model, "config"+suffix)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, legacy.ErrCLRNullString
	}
	output := replaceWAPWEBHead(config, concatWAPGateText(css, legacy.TextFromString("</head>")))
	html, err = p.TemplateText(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	output = concatWAPGateText(output, html)
	if len(output) == 0 {
		return output, nil
	}
	if t.IndexOf == nil {
		return nil, wapIndexPending("web IndexOf")
	}
	index, err := t.IndexOf(output, legacy.TextFromString("</body>"))
	if err != nil {
		return nil, err
	}
	if index < 0 {
		output = concatWAPGateText(output, legacy.TextFromString("</body></html>"))
	}
	return output, nil
}

func wapIndexTemplateText(m *WAPWebTemplateModel, name string) (legacy.Text, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "html3_2":
		return m.HTML3List, nil
	case "config3_2":
		return m.Config3List, nil
	case "html4_2":
		return m.HTML4List, nil
	case "config4_2":
		return m.Config4List, nil
	}
	return nil, wapIndexPending("web model " + name)
}
