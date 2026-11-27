package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookListPageSteps struct {
	Presentation             *WAPBookListPresentationLifecycle
	New                      WAPBookListNewSteps
	ClassSteps               WAPBookListClassSteps
	SearchSteps              WAPBookListSearchSteps
	Lower                    func(legacy.Text) (legacy.Text, error)
	IsManager                func(legacy.Text, legacy.Text) (bool, error)
	ShowTip                  func(legacy.Text, legacy.Text) error
	NewAction                func(*WAPBookListState) error
	Hot, Class, Good, Search func(*WAPBookListState) error
	Re                       func(*WAPBookListState) error
	ClassNumber              func(*WAPClassModel, string) (int64, error)
	ArrayPart                func(legacy.Text, uint16, int) (legacy.Text, error)
}

// No copied class/site/user frame and no invocation of WapIndex.Page_Load.
// A terminal base-Load response stops before Book_List.Page_Load as before.
func LoadWAPBookList(s *WAPBookListState, base WAPHomepageSteps, page WAPBookListPageSteps) error {
	return LoadWAPBookListSelected(s, base, page, nil)
}

// Resolve the effective base-page version before choosing display-only
// dependencies. The original base lifecycle still runs exactly once.
func LoadWAPBookListSelected(s *WAPBookListState, base WAPHomepageSteps, page WAPBookListPageSteps, selectPage func(*WAPBookListState, WAPBookListPageSteps) (WAPBookListPageSteps, error)) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	if selectPage != nil {
		page, err = selectPage(s, page)
		if err != nil {
			return err
		}
	}
	page.New.Model, page.New.ObserveSet = base.Body.User, base.Class.ObserveSet
	return LoadWAPBookListPage(s, page)
}

// This is the complete original dispatcher, not an authorization bypass.
// The two-argument IsCheckManagerLvl requires its own live adapter. A tip
// returning nil continues the original method; Response.End must return its
// transport terminal error. Missing action implementations remain pending.
func LoadWAPBookListPage(s *WAPBookListState, p WAPBookListPageSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookListFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if err := runWAPBookListPresentation(s, p.Presentation, "begin"); err != nil {
		return err
	}
	t, q := legacy.TextFromString, p.New
	array := p.ArrayPart
	if array == nil {
		array = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			return BasePageArrayPart(v, delimiter, index), nil
		}
	}
	tip := func(message, url legacy.Text) {
		if p.ShowTip == nil {
			panic(wapBookListFailure{wapBookListPending("ShowTipInfo")})
		}
		wapBookListMust(true, p.ShowTip(message, url))
	}
	if !textEqual(wapBookListRead(q, "classid", &s.ClassID), "0") {
		path := wapBookListClassText(s, q, "typePath")
		if path == nil {
			return legacy.ErrCLRNullString
		}
		lower := p.Lower
		if lower == nil {
			lower = legacy.CLRLowerZhCN
		}
		path = wapBookListMust(lower(path))
		if !textEqual(path, "bbs/index.aspx") {
			tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t(""))
		}
	}
	rowAction := wapBookListRequest(q, "action")
	wapBookListSet(q, "action", &s.Action, rowAction)
	if textEqual(wapBookListRead(q, "classid", &s.ClassID), "0") {
		wapBookListSetClass(s, q, "introduce", t(""))
		wapBookListSetClass(s, q, "sitedowntip", t(""))
	}
	if p.IsManager == nil {
		return wapBookListPending("IsCheckManagerLvl(string,string)")
	}
	manager := wapBookListMust(p.IsManager(t("|00|01|"), t("")))
	if !manager {
		setting := wapBookListClassText(s, q, "smallimg")
		if textEqual(wapBookListMust(array(setting, '|', 0)), "1") {
			model := wapBookListRead(q, "classVo", &s.Class)
			if model == nil {
				return legacy.ErrCLRNullString
			}
			get := p.ClassNumber
			if get == nil {
				get = wapIndexClassNumber
			}
			parent := wapBookListMust(get(model, "childid"))
			url := concatWAPGateText(t("wapindex.aspx?siteid="), s.SiteID, t("&amp;classid="), t(strconv.FormatInt(parent, 10)))
			tip(t("\u6b64\u680f\u76ee\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002"), url)
		}
	}
	if err := runWAPBookListPresentation(s, p.Presentation, "before-action"); err != nil {
		return err
	}
	action := wapBookListRead(q, "action", &s.Action)
	var run func(*WAPBookListState) error
	switch {
	case textEqual(action, "new"):
		run = p.NewAction
		if run == nil {
			run = func(s *WAPBookListState) error { return ShowWAPBookListNew(s, q) }
		}
	case textEqual(action, "hot"):
		run = p.Hot
		if run == nil {
			run = func(s *WAPBookListState) error { return ShowWAPBookListHot(s, q) }
		}
	case textEqual(action, "re") && p.Re != nil:
		run = p.Re
	case textEqual(action, "good"):
		run = p.Good
		if run == nil {
			run = func(s *WAPBookListState) error { return ShowWAPBookListGood(s, q) }
		}
	case textEqual(action, "search"):
		run = p.Search
		if run == nil {
			steps := p.SearchSteps
			steps.Common = q
			run = func(s *WAPBookListState) error { return ShowWAPBookListSearch(s, steps) }
		}
	default:
		run = p.Class
		if run == nil {
			steps := p.ClassSteps
			steps.Common = q
			run = func(s *WAPBookListState) error { return ShowWAPBookListClass(s, steps) }
		}
	}
	if run == nil {
		return wapBookListPending("forum action implementation")
	}
	if err := run(s); err != nil {
		return err
	}
	setting := wapBookListClassText(s, q, "smallimg")
	footer := wapBookListMust(array(setting, '|', 19))
	if footer == nil {
		return legacy.ErrCLRNullString
	}
	footer = footer.Trim()
	footer = replaceWAPMessageText(footer, "[stype]", wapBookListRead(q, "stype", &s.SType))
	wapBookListSet(q, "downLink", &s.DownLink, footer)
	return runWAPBookListPresentation(s, p.Presentation, "after-page")
}
