package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPNavigationPending     = errors.New("original navigation dependency is missing")
	ErrWAPClassInfoArgumentNull = errors.New("original getClassInfo Int64.Parse argument was null")
)

// NewDAL includes the original named connection-string resolution. It runs
// before either parse, and is not interchangeable with a current Users owner.
type WAPClassInfoSteps struct {
	InstanceName func() (legacy.Text, error)
	NewDAL       func(legacy.Text) (any, error)
	GetModel     func(any, int64, int64) (*WAPClassModel, error)
	ObserveParse func(string, int64) error
}

func GetWAPClassInfo(site, column legacy.Text, p WAPClassInfoSteps) (*WAPClassModel, error) {
	if p.InstanceName == nil {
		return nil, fmt.Errorf("%w: _InstanceName", ErrWAPNavigationPending)
	}
	instance, err := p.InstanceName()
	if err != nil {
		return nil, err
	}
	if p.NewDAL == nil {
		return nil, fmt.Errorf("%w: class_DAL(string)", ErrWAPNavigationPending)
	}
	dal, err := p.NewDAL(instance)
	if err != nil {
		return nil, err
	}
	parse := func(value legacy.Text, name string) (int64, error) {
		if value == nil {
			return 0, ErrWAPClassInfoArgumentNull
		}
		n, err := legacy.ParseInt64(value.String())
		if err == nil && p.ObserveParse != nil {
			err = p.ObserveParse(name, n)
		}
		return n, err
	}
	siteID, err := parse(site, "site")
	if err != nil {
		return nil, err
	}
	classID, err := parse(column, "class")
	if err != nil {
		return nil, err
	}
	if p.GetModel == nil {
		return nil, fmt.Errorf("%w: class_DAL.GetModel", ErrWAPNavigationPending)
	}
	return p.GetModel(dal, siteID, classID)
}

// GetWAPLang keeps UTF-16 segments, including trailing empty segments and lone
// surrogates. Both original catches retry Split; null still fails at the end.
func GetWAPLang(title, lang legacy.Text) (legacy.Text, error) {
	if title == nil {
		return nil, legacy.ErrCLRNullString
	}
	parts := make([]legacy.Text, 0, 3)
	start := 0
	for i, unit := range title {
		if unit == '|' {
			parts = append(parts, title[start:i])
			start = i + 1
		}
	}
	parts = append(parts, title[start:])
	index, err := legacy.ParseInt64(lang.String())
	if lang != nil && err == nil && index >= -2147483648 && index <= 2147483647 && index >= 0 && index < int64(len(parts)) {
		return append(legacy.Text{}, parts[int(index)]...), nil
	}
	if len(parts) > 2 {
		return append(legacy.Text{}, parts[2]...), nil
	}
	return append(legacy.Text{}, parts[0]...), nil
}

type WAPNavigationSteps struct {
	Lookup func(legacy.Text, legacy.Text) (*WAPClassModel, error)
	// Runs after the actual getter; mutations affect subsequent reads only.
	ObserveRead func(owner any, property string, value any) error
}

// GetWAPNavigation is the bounded original leaf, not a database binding or a
// permission gate. It reads at most four ancestors, even for cyclic parents.
func GetWAPNavigation(w *WAPWMLContext, p WAPNavigationSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapUBBFailure)
			if !ok {
				panic(caught)
			}
			result, err = nil, failure.err
		}
	}()
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	text := legacy.TextFromString
	observe := func(owner any, name string, value any) {
		if p.ObserveRead != nil {
			wapUBBMust(struct{}{}, p.ObserveRead(owner, name, value))
		}
	}
	read := func(name string) legacy.Text {
		var value legacy.Text
		switch name {
		case "ver":
			value = w.Ver
		case "classid":
			value = w.ClassID
		case "siteid":
			value = w.SiteID
		case "http_start":
			value = w.HTTPStart
		case "sid":
			value = w.SID
		case "lang":
			value = w.Lang
		default:
			panic("unexpected navigation WML property")
		}
		observe(w, name, value)
		return value
	}
	classText := func(c *WAPClassModel, name string) legacy.Text {
		if c == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
		var value legacy.Text
		if name == "classname" {
			value = c.Name
		} else if name == "typePath" {
			value = c.TypePath
		} else {
			panic("unexpected navigation class text")
		}
		observe(c, name, value)
		return value
	}
	classLong := func(c *WAPClassModel, name string) int64 {
		if c == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
		var value int64
		if name == "classid" {
			value = c.ClassID
		} else if name == "childid" {
			value = c.ParentID
		} else {
			panic("unexpected navigation class integer")
		}
		observe(c, name, value)
		return value
	}
	lookup := func(site, column legacy.Text) *WAPClassModel {
		if p.Lookup == nil {
			panic(wapUBBFailure{fmt.Errorf("%w: getClassInfo", ErrWAPNavigationPending)})
		}
		return wapUBBMust(p.Lookup(site, column))
	}
	page := "wapindex"
	if textEqual(read("ver"), "0") {
		page = "admin/wapindexedit"
	}
	if textEqual(read("classid"), "") || textEqual(read("classid"), "0") {
		return text(""), nil
	}
	current := lookup(read("siteid"), read("classid"))
	output := text("")
	link := func(c *WAPClassModel, isCurrent bool) legacy.Text {
		http := read("http_start")
		site := read("siteid")
		id := classLong(c, "classid")
		sid := read("sid")
		path := classText(current, "typePath")
		name := classText(c, "classname")
		end := text("</a>")
		if isCurrent {
			end = concatWAPGateText(text("</a>&gt;&gt;"), wapUBBMust(GetWAPLang(text("\u5f53\u524d|\u5f53\u524d|local"), read("lang"))))
		}
		return concatWAPGateText(text("&gt;&gt;<a href=\""), http, text(page+".aspx?siteid="), site,
			text("&amp;classid="), text(strconv.FormatInt(id, 10)), text("&amp;sid="), sid,
			text("&amp;path="), path, text("\">"), name, end)
	}
	if current != nil {
		output = link(current, true)
		parentOf := func(c *WAPClassModel) *WAPClassModel {
			site := read("siteid")
			id := classLong(c, "childid")
			return lookup(site, text(strconv.FormatInt(id, 10)))
		}
		parent := parentOf(current)
		for level := 0; level < 4 && parent != nil; level++ {
			output = concatWAPGateText(link(parent, false), output)
			if level < 3 {
				parent = parentOf(parent)
			}
		}
	}
	http, site, sid := read("http_start"), read("siteid"), read("sid")
	label := wapUBBMust(GetWAPLang(text("\u9996\u9875|\u9996\u9875|Index"), read("lang")))
	home := concatWAPGateText(text("<a href=\""), http, text(page+".aspx?siteid="), site,
		text("&amp;classid=0&amp;sid="), sid, text("\">"), label, text("</a>"))
	return concatWAPGateText(home, output, text("<br/>")), nil
}
