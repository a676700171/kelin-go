package auth

import (
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPReferenceNavigationSteps struct {
	WAPNavigationSteps
	AdminPath    func() (legacy.Text, error)
	SetAdminPath func(legacy.Text) error
	Rewrite      func() (legacy.Text, error)
	GetLang      func(legacy.Text, legacy.Text) (legacy.Text, error)
	// NativePageURL is present only on a native caller with a registered
	// homepage route. Other pages retain their source target behavior.
	NativePageURL func(siteID, classID legacy.Text) (legacy.Text, error)
}

// Reference WapTool.GetNavigation has separate WML/text and HTML breadcrumb
// branches. It preserves all five reached lookups, including cyclic parents.
func GetWAPReferenceNavigation(w *WAPWMLContext, p WAPReferenceNavigationSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapUBBFailure); ok {
				result, err = nil, failure.err
			} else {
				panic(caught)
			}
		}
	}()
	x := legacy.TextFromString
	need := func(ok bool, name string) {
		if !ok {
			panic(wapUBBFailure{fmt.Errorf("%w: reference %s", ErrWAPNavigationPending, name)})
		}
	}
	adminPath := func() legacy.Text {
		need(p.AdminPath != nil, "KL_Admin_Path")
		return wapUBBMust(p.AdminPath())
	}
	// This static normalization occurs even when the WML receiver later fails.
	if textEqual(adminPath(), "") {
		need(p.SetAdminPath != nil, "KL_Admin_Path setter")
		wapUBBMust(true, p.SetAdminPath(x("admin")))
	}
	observe := func(owner any, name string, value any) {
		if p.ObserveRead != nil {
			wapUBBMust(true, p.ObserveRead(owner, name, value))
		}
	}
	read := func(name string) legacy.Text {
		if w == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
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
		case "lang":
			value = w.Lang
		default:
			panic("unexpected reference navigation WML property")
		}
		observe(w, name, value)
		return value
	}
	classText := func(model *WAPClassModel, name string) legacy.Text {
		if model == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
		var value legacy.Text
		if name == "classname" {
			value = model.Name
		} else {
			value = model.TypePath
		}
		observe(model, name, value)
		return value
	}
	classNumber := func(model *WAPClassModel, name string) int64 {
		if model == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
		var value int64
		if name == "classid" {
			value = model.ClassID
		} else {
			value = model.ParentID
		}
		observe(model, name, value)
		return value
	}
	lookup := func(site, column legacy.Text) *WAPClassModel {
		need(p.Lookup != nil, "getClassInfo")
		return wapUBBMust(p.Lookup(site, column))
	}
	page := x("wapindex")
	if textEqual(read("ver"), "0") {
		page = concatWAPGateText(adminPath(), x("/wapindexedit"))
	}
	wml := textEqual(read("ver"), "1")
	if textEqual(read("classid"), "") || textEqual(read("classid"), "0") {
		return x(""), nil
	}
	current := lookup(read("siteid"), read("classid"))
	output := x("")
	shortLink := func() bool {
		need(p.Rewrite != nil, "ISAPI_Rewrite3_Open")
		return textEqual(wapUBBMust(p.Rewrite()), "1") && !textEqual(read("ver"), "0")
	}
	link := func(model *WAPClassModel) legacy.Text {
		short := shortLink()
		http, site := read("http_start"), read("siteid")
		id := x(strconv.FormatInt(classNumber(model, "classid"), 10))
		var href legacy.Text
		if p.NativePageURL != nil && textEqual(page, "wapindex") {
			href = wapUBBMust(p.NativePageURL(site, id))
		} else if short {
			href = concatWAPGateText(http, page, x("-"), site, x("-"), id, x(".html"))
		} else {
			href = concatWAPGateText(http, page, x(".aspx?siteid="), site, x("&amp;classid="), id,
				x("&amp;path="), classText(current, "typePath"))
		}
		return concatWAPGateText(x("<a href=\""), href, x("\">"), classText(model, "classname"), x("</a>"))
	}
	const arrow = "<font class='arrow'><span></span></font></span>"
	if current != nil {
		item := link(current)
		if wml {
			output = item
		} else {
			output = concatWAPGateText(x(arrow+"<span class='crust'>"), item)
		}
		child := current
		for level := 0; level < 4; level++ {
			// Read the site before the child getter, matching each source lookup.
			site := read("siteid")
			parent := lookup(site, x(strconv.FormatInt(classNumber(child, "childid"), 10)))
			if parent == nil {
				break
			}
			item = link(parent)
			if wml {
				output = concatWAPGateText(item, x(" \u3009"), output)
			} else {
				output = concatWAPGateText(x(arrow+"<span class='crust'>"), item, output)
			}
			child = parent
		}
		if !wml {
			output = concatWAPGateText(output, x(arrow))
		}
	}
	short := shortLink()
	http, site := read("http_start"), read("siteid")
	var href legacy.Text
	if p.NativePageURL != nil && textEqual(page, "wapindex") {
		href = wapUBBMust(p.NativePageURL(site, x("0")))
	} else if short {
		href = concatWAPGateText(http, page, x("-"), site, x("-0.html"))
	} else {
		href = concatWAPGateText(http, page, x(".aspx?siteid="), site, x("&amp;classid=0"))
	}
	need(p.GetLang != nil, "GetLang")
	label := wapUBBMust(p.GetLang(x("\u9996\u9875|\u9996\u9875|Index"), read("lang")))
	home := concatWAPGateText(x("<a href=\""), href, x("\">"), label, x("</a>"))
	if wml {
		return concatWAPGateText(home, x(" \u3009"), output, x("<br/>")), nil
	}
	// A null current row deliberately leaves the source's home span unclosed.
	return concatWAPGateText(x("<div class='breadcrumb'><span class='crust'>"), home, output, x("</div>")), nil
}
