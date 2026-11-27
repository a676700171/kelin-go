package auth

import "kelin-go/internal/legacy"

// ShowWAPLiveWEBView is the base PageWap.ShowWEB_view, not ShowWEB_index.
// Its argument is captured by the caller, while page fields stay live across
// configuration, BLL, CSS and culture callbacks. It does not prepare wmlVo.
func ShowWAPLiveWEBView(s *WAPLoadBodyState, column legacy.Text, p WAPLiveIndexWebSteps) (legacy.Text, error) {
	if s == nil || s.SIDReadState == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.OpenWeb == nil {
		return nil, ErrWAPWebTemplatePending
	}
	open, err := p.OpenWeb()
	if err != nil {
		return nil, err
	}
	if !textEqual(open, "1") || !textEqual(s.Ver, "3") && !textEqual(s.Ver, "4") {
		return legacy.Text{}, nil
	}
	t := p.Template
	if t.Config == nil {
		return nil, ErrWAPWebTemplatePending
	}
	instance, err := t.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	lookup, err := newWAPTemplateLookup(t, instance)
	if err != nil {
		return nil, err
	}
	parse := func(value legacy.Text) (int64, error) {
		if value == nil {
			return 0, ErrWAPWebTemplateArgumentNull
		}
		return legacy.ParseCLRInt64ZhCN(value)
	}
	site, err := parse(s.SiteID)
	if err != nil {
		return nil, err
	}
	class, err := parse(column)
	if err != nil {
		return nil, err
	}
	model, err := lookup(site, class)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return legacy.Text{}, nil
	}
	suffix := "3_3"
	if !textEqual(s.Ver, "3") {
		suffix = "4_3"
	}
	read := p.TemplateText
	if read == nil {
		read = wapLiveWEBViewTemplateText
	}
	html, err := read(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	if textEqual(html, "") {
		return legacy.Text{}, nil
	}
	html, err = read(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	if textEqual(html, "<P>&nbsp;</P>") {
		return legacy.Text{}, nil
	}
	if t.CSS == nil {
		return nil, ErrWAPWebTemplatePending
	}
	css, err := t.CSS(s.SiteID, s.CS)
	if err != nil {
		return nil, err
	}
	if s.WML == nil {
		return nil, ErrWAPWebTemplateNull
	}
	refresh := legacy.Text{}
	if s.WML.Timer != nil && !textEqual(s.WML.Timer, "") {
		url := s.WML.URL
		if url == nil {
			return nil, legacy.ErrCLRNullString
		}
		if t.StartsWith == nil {
			return nil, ErrWAPWebTemplatePending
		}
		absolute, err := t.StartsWith(url, legacy.TextFromString("http://"))
		if err != nil {
			return nil, err
		}
		// StartsWith consumes the saved URL receiver, but the relative branch
		// and timer concat dereference the page's current wmlVo afterwards.
		if s.WML == nil {
			return nil, ErrWAPWebTemplateNull
		}
		if !absolute {
			url = concatWAPGateText(s.WML.HTTPStart, s.WML.URL, legacy.TextFromString("&amp;sid="), s.WML.SID)
		}
		refresh = concatWAPGateText(legacy.TextFromString(`<meta http-equiv="refresh" content="`), s.WML.Timer,
			legacy.TextFromString(";url="), url, legacy.TextFromString("\" />\n"))
	}
	config, err := read(model, "config"+suffix)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, legacy.ErrCLRNullString
	}
	output := replaceWAPWEBHead(config, concatWAPGateText(css, refresh, legacy.TextFromString("</head>")))
	html, err = read(model, "html"+suffix)
	if err != nil {
		return nil, err
	}
	output = concatWAPGateText(output, html)
	if len(output) != 0 {
		if t.IndexOf == nil {
			return nil, ErrWAPWebTemplatePending
		}
		index, err := t.IndexOf(output, legacy.TextFromString("</body>"))
		if err != nil {
			return nil, err
		}
		if index < 0 {
			output = concatWAPGateText(output, legacy.TextFromString("</body></html>"))
		}
	}
	return output, nil
}

func wapLiveWEBViewTemplateText(m *WAPWebTemplateModel, name string) (legacy.Text, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "html3_3":
		return m.HTML3View, nil
	case "config3_3":
		return m.Config3View, nil
	case "html4_3":
		return m.HTML4View, nil
	case "config4_3":
		return m.Config4View, nil
	}
	return nil, ErrWAPWebTemplatePending
}
