package auth

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"kelin-go/internal/legacy"
)

type WAPWebTemplateModel struct {
	SiteID      int64       `legacy:"siteid"`
	ClassID     int64       `legacy:"classid"`
	HTML3List   legacy.Text `legacy:"html3_2"`
	Config3List legacy.Text `legacy:"config3_2"`
	HTML3View   legacy.Text `legacy:"html3_3"`
	Config3View legacy.Text `legacy:"config3_3"`
	HTML4List   legacy.Text `legacy:"html4_2"`
	Config4List legacy.Text `legacy:"config4_2"`
	HTML4View   legacy.Text `legacy:"html4_3"`
	Config4View legacy.Text `legacy:"config4_3"`
	MakerID     int64       `legacy:"MakerID"`
	Added       time.Time   `legacy:"addtime"`
	HangBiaoShi int64       `legacy:"hangbiaoshi"`
}

func NewWAPWebTemplateModel() *WAPWebTemplateModel {
	return &WAPWebTemplateModel{Added: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
}

type WAPWebTemplateWML struct {
	Timer, URL, HTTPStart, SID legacy.Text
}

type WAPWebTemplateState struct {
	Open, Version, SiteID, ClassID, CSS legacy.Text
	WML                                 *WAPWebTemplateWML
}

type WAPCultureStartsWith func(source, value legacy.Text) (bool, error)

type WAPWebTemplateBLL interface {
	GetModel(site, column int64) (*WAPWebTemplateModel, error)
}

type WAPWebTemplateSteps struct {
	Config     func(name legacy.Text) (legacy.Text, error)
	NewBLL     func(instance legacy.Text) (WAPWebTemplateBLL, error)
	Factory    func(instance legacy.Text) error
	Lookup     func(site, column int64) (*WAPWebTemplateModel, error)
	CSS        func(site, css legacy.Text) (legacy.Text, error)
	IndexOf    WAPCultureIndexOf
	StartsWith WAPCultureStartsWith
}

var (
	ErrWAPWebTemplateNull         = errors.New("original web template dereferenced a null WML context")
	ErrWAPWebTemplateArgumentNull = errors.New("original web template Int64.Parse argument was null")
	ErrWAPWebTemplatePending      = errors.New("WAP web template dependency is missing")
)

// ShowWAPWEBList is the original ShowWEB_list used by ShowTipInfo. It does not
// perform ToWML, write a response, or substitute the caller's [view] token.
func ShowWAPWEBList(s WAPWebTemplateState, p WAPWebTemplateSteps) (legacy.Text, error) {
	return showWAPWEBTemplate(s, p, false)
}

// ShowWAPWEBView uses *_3 even for non-root columns. Only this entry inserts
// refresh from the WML context; it must not be used as the list/tip entry.
func ShowWAPWEBView(s WAPWebTemplateState, p WAPWebTemplateSteps) (legacy.Text, error) {
	return showWAPWEBTemplate(s, p, true)
}

func showWAPWEBTemplate(s WAPWebTemplateState, p WAPWebTemplateSteps, view bool) (legacy.Text, error) {
	if !textEqual(s.Open, "1") || (!textEqual(s.Version, "3") && !textEqual(s.Version, "4")) {
		return legacy.Text{}, nil
	}
	if p.Config == nil || (p.NewBLL == nil && (p.Factory == nil || p.Lookup == nil)) {
		return nil, fmt.Errorf("%w: lookup", ErrWAPWebTemplatePending)
	}
	instance, err := p.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	lookup, err := newWAPTemplateLookup(p, instance)
	if err != nil {
		return nil, err
	}
	site, err := parseWAPWebTemplateID(s.SiteID)
	if err != nil {
		return nil, err
	}
	column, err := parseWAPWebTemplateID(s.ClassID)
	if err != nil {
		return nil, err
	}
	model, err := lookup(site, column)
	if err != nil {
		return nil, err
	}
	if model == nil {
		return legacy.Text{}, nil
	}
	root := view || textEqual(s.ClassID, "0")
	html, config := model.HTML3List, model.Config3List
	if root {
		html, config = model.HTML3View, model.Config3View
	}
	if textEqual(s.Version, "4") {
		html, config = model.HTML4List, model.Config4List
		if root {
			html, config = model.HTML4View, model.Config4View
		}
	}
	// A constructor-null HTML string passes the original equality tests.
	if textEqual(html, "") || textEqual(html, "<P>&nbsp;</P>") {
		return legacy.Text{}, nil
	}
	if p.CSS == nil {
		return nil, fmt.Errorf("%w: CSS", ErrWAPWebTemplatePending)
	}
	css, err := p.CSS(s.SiteID, s.CSS)
	if err != nil {
		return nil, err
	}
	refresh := legacy.Text{}
	if view {
		if s.WML == nil {
			return nil, ErrWAPWebTemplateNull
		}
		w := s.WML
		if w.Timer != nil && !textEqual(w.Timer, "") {
			if w.URL == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.StartsWith == nil {
				return nil, fmt.Errorf("%w: culture prefix", ErrWAPWebTemplatePending)
			}
			absolute, err := p.StartsWith(w.URL, legacy.TextFromString("http://"))
			if err != nil {
				return nil, err
			}
			url := w.URL
			if !absolute {
				url = concatWAPGateText(w.HTTPStart, w.URL, legacy.TextFromString("&amp;sid="), w.SID)
			}
			refresh = concatWAPGateText(legacy.TextFromString("<meta http-equiv=\"refresh\" content=\""), w.Timer,
				legacy.TextFromString(";url="), url, legacy.TextFromString("\" />\n"))
		}
	}
	if config == nil {
		return nil, legacy.ErrCLRNullString
	}
	injection := concatWAPGateText(css, refresh, legacy.TextFromString("</head>"))
	output := concatWAPGateText(replaceWAPWEBHead(config, injection), html)
	if len(output) == 0 {
		return output, nil
	}
	if p.IndexOf == nil {
		return nil, fmt.Errorf("%w: culture search", ErrWAPWebTemplatePending)
	}
	index, err := p.IndexOf(output, legacy.TextFromString("</body>"))
	if err != nil {
		return nil, err
	}
	if index < 0 {
		output = concatWAPGateText(output, legacy.TextFromString("</body></html>"))
	}
	return output, nil
}

// The constructor result belongs to this invocation, including recursive calls.
// Legacy split boundaries remain available for the frozen section oracles.
func newWAPTemplateLookup(p WAPWebTemplateSteps, instance legacy.Text) (func(int64, int64) (*WAPWebTemplateModel, error), error) {
	if p.NewBLL != nil {
		b, err := p.NewBLL(instance)
		if err != nil {
			return nil, err
		}
		return func(site, column int64) (*WAPWebTemplateModel, error) {
			if b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetModel(site, column)
		}, nil
	}
	if p.Factory == nil {
		return nil, wapIndexPending("web factory")
	}
	if err := p.Factory(instance); err != nil {
		return nil, err
	}
	return p.Lookup, nil
}

func parseWAPWebTemplateID(value legacy.Text) (int64, error) {
	if value == nil {
		return 0, ErrWAPWebTemplateArgumentNull
	}
	return legacy.ParseInt64(value.String())
}

// Keep replacement in UTF-16; converting injection to a Go string would lose
// lone surrogates that the original StringBuilder/String.Replace preserve.
func replaceWAPWEBHead(config, injection legacy.Text) legacy.Text {
	return replaceWAPTextUnits(config, legacy.TextFromString("</head>"), injection)
}

func replaceWAPTextUnits(config, find, injection legacy.Text) legacy.Text {
	out := legacy.Text{}
	for i := 0; i < len(config); {
		if i+len(find) <= len(config) && slices.Equal(config[i:i+len(find)], find) {
			out = append(out, injection...)
			i += len(find)
		} else {
			out = append(out, config[i])
			i++
		}
	}
	return out
}
