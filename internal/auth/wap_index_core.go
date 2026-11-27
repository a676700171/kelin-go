package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPIndexPending = errors.New("WAP homepage dependency is pending")
	ErrWAPIndexRange   = errors.New("original homepage list index out of range")
)

func wapIndexPending(name string) error { return fmt.Errorf("%w: %s", ErrWAPIndexPending, name) }

// These slots refer to page fields; neither model values nor list contents are
// projected/copied between base Load and Page_Load.
type wapIndexFrame[M comparable, L any] struct {
	Version, SiteID, ClassID, UserID, SID, Nickname, HTTPStart *legacy.Text
	Class                                                      func() M
	Site                                                       func() any
	Children                                                   *L
	Body                                                       **legacy.Text
	Output                                                     *legacy.Text
	NullList                                                   func(L) bool
	ListCount                                                  func(L) int
	ListItem                                                   func(L, int) M
}

type wapIndexCache[M comparable, L any] struct {
	Get func(legacy.Text, *L) error
	Add func(legacy.Text, L) error
}

type wapIndexSteps[M comparable, L any] struct {
	OpenCache       func() (legacy.Text, error)
	Cache           func() (*wapIndexCache[M, L], error)
	Children        func(int64, int64) (L, error)
	SiteText        func(any, string) (legacy.Text, error)
	SiteNumber      func(any, string) (int64, error)
	ClassText       func(M, string) (legacy.Text, error)
	ClassNumber     func(M, string) (int64, error)
	SetClassText    func(M, string, legacy.Text) error
	SetClassNumber  func(M, string, int64) error
	Template        func() (legacy.Text, error)
	Lower           func(legacy.Text) (legacy.Text, error)
	StartsWith      WAPCultureStartsWith
	Query           func() (legacy.Text, error)
	Charge          func(legacy.Text, legacy.Text, legacy.Text) error
	Path            func(legacy.Text) error
	Lang            func(legacy.Text) (legacy.Text, error)
	Top             func(legacy.Text) (legacy.Text, error)
	Down            func() (legacy.Text, error)
	Convert         func(legacy.Text) (legacy.Text, error)
	Visit           func(legacy.Text) error
	ReferenceOutput func() (bool, error)
	ReferenceCenter func() (bool, error)
}

func loadWAPIndex[M comparable, L any](s *wapIndexFrame[M, L], p wapIndexSteps[M, L]) error {
	text := legacy.TextFromString
	getText := func(model M, name string) (legacy.Text, error) {
		var zero M
		if model == zero {
			return nil, legacy.ErrCLRNullString
		}
		if p.ClassText == nil {
			return nil, wapIndexPending("class " + name)
		}
		return p.ClassText(model, name)
	}
	getNumber := func(model M, name string) (int64, error) {
		var zero M
		if model == zero {
			return 0, legacy.ErrCLRNullString
		}
		if p.ClassNumber == nil {
			return 0, wapIndexPending("class " + name)
		}
		return p.ClassNumber(model, name)
	}
	classText := func(name string) (legacy.Text, error) { return getText(s.Class(), name) }
	classNumber := func(name string) (int64, error) { return getNumber(s.Class(), name) }
	siteText := func(name string) (legacy.Text, error) {
		model := s.Site()
		if wapNullModelReference(model) {
			return nil, legacy.ErrCLRNullString
		}
		if p.SiteText == nil {
			return nil, wapIndexPending("site " + name)
		}
		return p.SiteText(model, name)
	}
	if textEqual(*s.ClassID, "0") {
		if err := p.SetClassNumber(s.Class(), "childid", 0); err != nil {
			return err
		}
		for _, names := range [][2]string{{"classname", "sitename"}, {"position", "siteposition"}, {"siteimg", "siteimg"}, {"introduce", "siteuptip"}, {"sitedowntip", "sitedowntip"}, {"siterowremark", "siterowremark"}} {
			// Setter receiver is retained BEFORE the site's argument getter.
			model := s.Class()
			value, err := siteText(names[1])
			if err != nil {
				return err
			}
			if err := p.SetClassText(model, names[0], value); err != nil {
				return err
			}
		}
		model, site := s.Class(), s.Site()
		if wapNullModelReference(site) {
			return legacy.ErrCLRNullString
		}
		if p.SiteNumber == nil {
			return wapIndexPending("site sitelistflag")
		}
		number, err := p.SiteNumber(site, "sitelistflag")
		if err != nil {
			return err
		}
		if err := p.SetClassNumber(model, "sitelist", number); err != nil {
			return err
		}
	}
	if p.OpenCache == nil {
		return wapIndexPending("cache setting")
	}
	open, err := p.OpenCache()
	if err != nil {
		return err
	}
	fetch := func() error {
		site, err := parseWAPWebTemplateID(*s.SiteID)
		if err != nil {
			return err
		}
		column, err := parseWAPWebTemplateID(*s.ClassID)
		if err != nil {
			return err
		}
		if p.Children == nil {
			return wapIndexPending("child lookup")
		}
		rows, err := p.Children(site, column)
		if err == nil {
			*s.Children = rows
		}
		return err
	}
	if !textEqual(open, "1") {
		if err := fetch(); err != nil {
			return err
		}
	} else {
		if p.Cache == nil {
			return wapIndexPending("cache owner")
		}
		cache, err := p.Cache()
		if err != nil {
			return err
		}
		if cache == nil {
			return legacy.ErrCLRNullString
		}
		if cache.Get == nil {
			return wapIndexPending("cache lookup")
		}
		if err := cache.Get(concatWAPGateText(*s.SiteID, *s.ClassID), s.Children); err != nil {
			return err
		}
		if s.NullList(*s.Children) {
			if err := fetch(); err != nil {
				return err
			}
			// Only the original Add region swallows runtime exceptions. Missing
			// migration dependencies do not become a successful cache operation.
			cache, err = p.Cache()
			if errors.Is(err, ErrWAPIndexPending) {
				return err
			}
			if err == nil && cache != nil {
				if cache.Add == nil {
					return wapIndexPending("cache Add")
				}
				err = cache.Add(concatWAPGateText(*s.SiteID, *s.ClassID), *s.Children)
				if errors.Is(err, ErrWAPIndexPending) {
					return err
				}
			}
		}
	}
	// The reference JSON branch ends before center/default rendering and Visit.
	if p.ReferenceOutput != nil {
		handled, err := p.ReferenceOutput()
		if err != nil || handled {
			return err
		}
	}
	visit := func() error {
		prefix := concatWAPGateText(text("\u6b63\u5728\u6d4f\u89c8:<a href=\""), *s.HTTPStart)
		if p.Query == nil {
			return wapIndexPending("visit query")
		}
		query, err := p.Query()
		if err != nil {
			return err
		}
		prefix = concatWAPGateText(prefix, query, text("&amp;sid=[sid]\">"))
		title, err := classText("classname")
		if err != nil {
			return err
		}
		if p.Visit == nil {
			return wapIndexPending("visit")
		}
		return p.Visit(concatWAPGateText(prefix, title, text("</a>")))
	}
	// Reference center layouts run after the real child lookup/cache, not in
	// an HTTP shortcut. The old Visit boundary is shared by both branches.
	if p.ReferenceCenter != nil {
		handled, err := p.ReferenceCenter()
		if err != nil {
			return err
		}
		if handled {
			return visit()
		}
	}
	if p.Template == nil {
		return wapIndexPending("ShowWEB_index")
	}
	template, err := p.Template()
	if err != nil {
		return err
	}
	appendCall := func(argument func() (legacy.Text, error)) error {
		builder := *s.Body
		value, err := argument()
		if err != nil {
			return err
		}
		if builder == nil {
			return legacy.ErrCLRNullString
		}
		*builder = append(*builder, value...)
		return nil
	}
	appendLiteral := func(value string) error {
		return appendCall(func() (legacy.Text, error) { return text(value), nil })
	}
	appendClass := func(name string, before, after string) error {
		return appendCall(func() (legacy.Text, error) {
			value, err := classText(name)
			if err != nil {
				return nil, err
			}
			return concatWAPGateText(text(before), value, text(after)), nil
		})
	}
	if textEqual(*s.Version, "1") {
		if err := appendClass("position", "<p align=\"", "\">"); err != nil {
			return err
		}
	}
	image, err := classText("siteimg")
	if err != nil {
		return err
	}
	logo := !textEqual(image, "UploadFiles/no.gif")
	if logo {
		image, err = classText("siteimg")
		if err != nil {
			return err
		}
		logo = !textEqual(image, "NetImages/no.gif")
	}
	if logo {
		if err := appendCall(func() (legacy.Text, error) {
			prefix := concatWAPGateText(text("[div=logo]<img src=\""), *s.HTTPStart)
			image, err := classText("siteimg")
			if err != nil {
				return nil, err
			}
			return concatWAPGateText(prefix, image, text("\" alt=\"LOGO\"/>[/div]")), nil
		}); err != nil {
			return err
		}
	}
	list, err := classNumber("sitelist")
	if err != nil {
		return err
	}
	if list == 1 {
		if err := appendLiteral("[div=welcome]"); err != nil {
			return err
		}
		back := concatWAPGateText(text("wapindex.aspx?siteid="), *s.SiteID, text("&amp;classid="), *s.ClassID)
		if textEqual(*s.ClassID, "0") {
			back = concatWAPGateText(text("myfile.aspx?siteid="), *s.SiteID)
		}
		if err := appendCall(func() (legacy.Text, error) {
			return concatWAPGateText(text("[hello]<a href=\""), *s.HTTPStart, text("myfile.aspx?siteid="), *s.SiteID, text("&amp;classid="), *s.ClassID, text("&amp;sid="), *s.SID, text("\">"), *s.Nickname, text("</a>")), nil
		}); err != nil {
			return err
		}
		if textEqual(*s.UserID, "0") {
			if p.Lang == nil {
				return wapIndexPending("GetLang")
			}
			if err := appendCall(func() (legacy.Text, error) {
				parts := concatWAPGateText(text("<br/><a href=\""), *s.HTTPStart, text("waplogin.aspx?siteid="), *s.SiteID, text("&amp;classid="), *s.ClassID, text("&amp;backurl="+legacy.URLEncode(back)+"&amp;sid="), *s.SID, text("\">"))
				for i, label := range []string{"\u767b\u5f55|\u767b\u9304|Login", "\u6ce8\u518c|\u6ce8\u518a|register", "\u76ae\u80a4|\u76ae\u819a|Skin", "\u8bed\u8a00|\u8a9e\u8a00|Language", "\u673a\u578b|\u6a5f\u578b|MobileAgent"} {
					localized, err := p.Lang(text(label))
					if err != nil {
						return nil, err
					}
					parts = concatWAPGateText(parts, localized, text("</a>"))
					if i == 0 {
						parts = concatWAPGateText(parts, text("|<a href=\""), *s.HTTPStart, text("wapreg.aspx?siteid="), *s.SiteID, text("&amp;classid="), *s.ClassID, text("&amp;sid="), *s.SID, text("\">"))
					} else if i < 4 {
						path := []string{"skin.html", "lang.html", "mobileua.html"}[i-1]
						parts = concatWAPGateText(parts, text("|<a href=\""), *s.HTTPStart, text("wapstyle/"+path+"?siteid="), *s.SiteID, text("&amp;sid="), *s.SID)
						styleBack := concatWAPGateText(text("wapindex.aspx?siteid="), *s.SiteID, text("&amp;classid="), *s.ClassID)
						parts = concatWAPGateText(parts, text("&amp;backurl="+legacy.URLEncode(styleBack)+"\">"))
					}
				}
				return parts, nil
			}); err != nil {
				return err
			}
		}
		if err := appendLiteral("[/div]"); err != nil {
			return err
		}
	}
	if textEqual(*s.Version, "1") {
		intro, err := classText("introduce")
		if err != nil {
			return err
		}
		if !textEqual(intro, "") {
			intro, err = classText("introduce")
			if err != nil {
				return err
			}
			if intro == nil {
				return legacy.ErrCLRNullString
			}
			if p.StartsWith == nil {
				return wapIndexPending("culture prefix")
			}
			starts, err := p.StartsWith(intro, text("[div"))
			if err != nil {
				return err
			}
			if !starts {
				if err := appendLiteral("<br/>"); err != nil {
					return err
				}
			}
		}
	}
	if err := appendClass("introduce", "", ""); err != nil {
		return err
	}
	rowAt := func(index int) (M, error) {
		var zero M
		rows := *s.Children
		if s.NullList(rows) {
			return zero, legacy.ErrCLRNullString
		}
		if index < 0 || index >= s.ListCount(rows) {
			return zero, ErrWAPIndexRange
		}
		return s.ListItem(rows, index), nil
	}
	for i := 0; !s.NullList(*s.Children) && i < s.ListCount(*s.Children); i++ {
		if i == 0 && textEqual(*s.Version, "1") {
			if err := appendLiteral("<br/>"); err != nil {
				return err
			}
		}
		if err := appendCall(func() (legacy.Text, error) {
			row, err := rowAt(i)
			if err != nil {
				return nil, err
			}
			return getText(row, "siterowremark")
		}); err != nil {
			return err
		}
		row, err := rowAt(i)
		if err != nil {
			return err
		}
		hidden, err := getNumber(row, "ishidden")
		if err != nil {
			return err
		}
		if hidden == 0 {
			if err := appendCall(func() (legacy.Text, error) {
				prefix := concatWAPGateText(text("<a href=\""), *s.HTTPStart, text("wapindex.aspx?siteid="), *s.SiteID, text("&amp;classid="))
				row, err := rowAt(i)
				if err != nil {
					return nil, err
				}
				id, err := getNumber(row, "classid")
				if err != nil {
					return nil, err
				}
				prefix = concatWAPGateText(prefix, text(strconv.FormatInt(id, 10)+"&amp;sid="), *s.SID, text("&amp;path="))
				row, err = rowAt(i)
				if err != nil {
					return nil, err
				}
				path, err := getText(row, "typePath")
				if err != nil {
					return nil, err
				}
				prefix = concatWAPGateText(prefix, path, text("\">"))
				row, err = rowAt(i)
				if err != nil {
					return nil, err
				}
				name, err := getText(row, "classname")
				if err != nil {
					return nil, err
				}
				return concatWAPGateText(prefix, name, text("</a>")), nil
			}); err != nil {
				return err
			}
		}
	}
	if s.NullList(*s.Children) && !textEqual(*s.ClassID, "0") {
		lowerPath := func() (legacy.Text, error) {
			path, err := classText("typePath")
			if err != nil {
				return nil, err
			}
			if path == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.Lower == nil {
				return nil, wapIndexPending("culture lowercase")
			}
			return p.Lower(path)
		}
		path, err := lowerPath()
		if err != nil {
			return err
		}
		defaultModule := textEqual(path, "null/index.asp")
		if !defaultModule {
			path, err = lowerPath()
			if err != nil {
				return err
			}
			defaultModule = textEqual(path, "null/index.aspx")
		}
		if !defaultModule {
			path, err := classText("typePath")
			if err != nil {
				return err
			}
			if p.Path == nil {
				return wapIndexPending("getPath")
			}
			return p.Path(path)
		}
		key := concatWAPGateText(text("CLASS"), *s.ClassID)
		if p.Query == nil {
			return wapIndexPending("query")
		}
		query, err := p.Query()
		if err != nil {
			return err
		}
		back := concatWAPGateText(text("wapindex.aspx?siteid="), *s.SiteID, text("&amp;classid="))
		parent, err := classNumber("childid")
		if err != nil {
			return err
		}
		if p.Charge == nil {
			return wapIndexPending("charging")
		}
		if err := p.Charge(key, query, concatWAPGateText(back, text(strconv.FormatInt(parent, 10)))); err != nil {
			return err
		}
	}
	if textEqual(*s.Version, "1") {
		if err := appendLiteral("<br/>"); err != nil {
			return err
		}
	}
	if err := appendClass("sitedowntip", "", ""); err != nil {
		return err
	}
	if textEqual(*s.Version, "1") {
		if err := appendLiteral("</p>"); err != nil {
			return err
		}
	}
	readBody := func() (legacy.Text, error) {
		builder := *s.Body
		if builder == nil {
			return nil, legacy.ErrCLRNullString
		}
		value := make(legacy.Text, len(*builder))
		copy(value, *builder)
		return value, nil
	}
	if textEqual(template, "") {
		title, err := classText("classname")
		if err != nil {
			return err
		}
		if p.Top == nil {
			return wapIndexPending("showTop")
		}
		top, err := p.Top(title)
		if err != nil {
			return err
		}
		if top == nil {
			return legacy.ErrCLRNullString
		}
		*s.Output = top
		previous := *s.Output
		body, err := readBody()
		if err != nil {
			return err
		}
		if p.Convert == nil {
			return wapIndexPending("ToWML")
		}
		body, err = p.Convert(body)
		if err != nil {
			return err
		}
		*s.Output = concatWAPGateText(previous, body)
		previous = *s.Output
		if p.Down == nil {
			return wapIndexPending("showDown")
		}
		down, err := p.Down()
		if err != nil {
			return err
		}
		*s.Output = concatWAPGateText(previous, down)
	} else {
		body, err := readBody()
		if err != nil {
			return err
		}
		if template == nil {
			return legacy.ErrCLRNullString
		}
		if p.Convert == nil {
			return wapIndexPending("ToWML")
		}
		rendered, err := p.Convert(replaceWAPIndexView(template, body))
		if err != nil {
			return err
		}
		*s.Output = rendered
	}
	return visit()
}
