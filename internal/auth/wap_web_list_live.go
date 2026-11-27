package auth

import "kelin-go/internal/legacy"

// ShowWAPLiveWEBList is PageWap.ShowWEB_list. The argument stays captured;
// page/model reads stay live across Config, BLL, CSS and culture callbacks.
// This leaf neither charges, prepares WML, inserts refresh nor renders ToWML.
func ShowWAPLiveWEBList(s *WAPLoadBodyState, column legacy.Text, p WAPLiveIndexWebSteps) (legacy.Text, error) {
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
	// After lookup the original checks only "3"; every other live value
	// takes the 4_x branch, even if a callback changed the version to null.
	suffix := "3_2"
	if !textEqual(s.Ver, "3") {
		suffix = "4_2"
	}
	if textEqual(column, "0") {
		if suffix == "3_2" {
			suffix = "3_3"
		} else {
			suffix = "4_3"
		}
	}
	read := p.TemplateText
	if read == nil {
		read = wapLiveWEBListTemplateText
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
	config, err := read(model, "config"+suffix)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, legacy.ErrCLRNullString
	}
	output := replaceWAPWEBHead(config, concatWAPGateText(css, legacy.TextFromString("</head>")))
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

func wapLiveWEBListTemplateText(model *WAPWebTemplateModel, name string) (legacy.Text, error) {
	if model == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "html3_2":
		return model.HTML3List, nil
	case "config3_2":
		return model.Config3List, nil
	case "html3_3":
		return model.HTML3View, nil
	case "config3_3":
		return model.Config3View, nil
	case "html4_2":
		return model.HTML4List, nil
	case "config4_2":
		return model.Config4List, nil
	case "html4_3":
		return model.HTML4View, nil
	case "config4_3":
		return model.Config4View, nil
	default:
		return nil, ErrWAPWebTemplatePending
	}
}
