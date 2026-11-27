package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookViewPageSteps struct {
	AfterType, BeforeCharge func(*WAPBookViewState) error
	SetListPage             func(*WAPBookViewState, legacy.Text, WAPBookViewPageSteps) error
	Pagination              func(*WAPBookViewState, WAPBookViewPageSteps) error
	Model                   WAPBodyUserSteps
	ClassText               func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber             func(*WAPClassModel, string) (int64, error)
	RequestValue            func(legacy.Text) (legacy.Text, error)
	SiteDefault             func(legacy.Text, int32) (legacy.Text, error)
	ArrayPart               func(legacy.Text, uint16, int) (legacy.Text, error)
	IsNumeric               func(legacy.Text) (bool, error)
	Lower                   func(legacy.Text) (legacy.Text, error)
	ShowTip                 func(legacy.Text, legacy.Text) error
	Query                   func() (legacy.Text, error)
	CheckViewSubMoney       func(legacy.Text, legacy.Text, legacy.Text) error
	CheckFunction           func(legacy.Text, int64) error
	Business                WAPBookViewBodySteps
	Body                    func(*WAPBookViewState) error
	Observe                 func(*WAPBookViewEvent) error
}

func LoadWAPBookView(s *WAPBookViewState, base WAPHomepageSteps, page WAPBookViewPageSteps) error {
	return LoadWAPBookViewSelected(s, base, page, nil)
}

// The base lifecycle resolves the effective version once. A template profile
// can then choose derived-page dependencies without loading that base again.
func LoadWAPBookViewSelected(s *WAPBookViewState, base WAPHomepageSteps, page WAPBookViewPageSteps, selectPage func(*WAPBookViewState, WAPBookViewPageSteps) (WAPBookViewPageSteps, error)) error {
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
	page.Model = base.Body.User
	return LoadWAPBookViewPage(s, page)
}

// Preparation is outside Book_View's business try/catch. A returning tip
// continues; a real Response.End transport error stops on that same frame.
func LoadWAPBookViewPage(s *WAPBookViewState, p WAPBookViewPageSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	t := legacy.TextFromString
	classText := func(name string) legacy.Text {
		model := wapBookViewRead(p, "classVo", &s.Class)
		if model == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		return wapBookViewOp(p, "model-get", name, []any{model}, func() (legacy.Text, error) {
			if p.ClassText != nil {
				return p.ClassText(model, name)
			}
			if name == "smallimg" {
				return model.SmallImg, nil
			}
			return wapIndexClassText(model, name)
		})
	}
	array := func(value legacy.Text, index int) legacy.Text {
		return wapBookViewOp(p, "array-part", "", []any{value, uint16('|'), index}, func() (legacy.Text, error) {
			if p.ArrayPart != nil {
				return p.ArrayPart(value, '|', index)
			}
			return BasePageArrayPart(value, '|', index), nil
		})
	}
	numeric := func(value legacy.Text) bool {
		return wapBookViewOp(p, "is-numeric", "", []any{value}, func() (bool, error) {
			if p.IsNumeric != nil {
				return p.IsNumeric(value)
			}
			return legacy.CLRIsNumericZhCN(value)
		})
	}
	request := func(name string) legacy.Text {
		return wapBookViewOp(p, "request", name, nil, func() (legacy.Text, error) {
			if p.RequestValue == nil {
				return nil, wapBookViewPending("GetRequestValue")
			}
			return p.RequestValue(t(name))
		})
	}
	tip := func(message, url legacy.Text) {
		wapBookViewOp(p, "tip", "", []any{message, url}, func() (bool, error) {
			if p.ShowTip == nil {
				return false, wapBookViewPending("ShowTipInfo")
			}
			return true, p.ShowTip(message, url)
		})
	}
	if !textEqual(wapBookViewRead(p, "classid", &s.ClassID), "0") {
		path := classText("typePath")
		if path == nil {
			return legacy.ErrCLRNullString
		}
		path = wapBookViewOp(p, "lower", "", []any{path}, func() (legacy.Text, error) {
			if p.Lower != nil {
				return p.Lower(path)
			}
			return legacy.CLRLowerZhCN(path)
		})
		if !textEqual(path, "bbs/index.aspx") {
			tip(t("\u62b1\u6b49\uff0c\u5f53\u524d\u8bbf\u95ee\u7684\u680f\u76eeID\u5bf9\u5e94\u975e\u8bba\u575b\u6a21\u5757\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5904\u7406\u3002"), t(""))
		}
	}
	for _, f := range []struct {
		request, name string
		out           *legacy.Text
	}{{"id", "id", &s.ID}, {"lpage", "lpage", &s.LPage}, {"view", "view", &s.View}, {"viewleave", "viewLeave", &s.ViewLeave}, {"stype", "stype", &s.SType}} {
		value := request(f.request)
		if f.name == "lpage" && p.SetListPage != nil {
			if err := p.SetListPage(s, value, p); err != nil {
				return err
			}
		} else {
			wapBookViewSet(p, f.name, f.out, value)
		}
	}
	site := wapBookViewRead(p, "siteVo", &s.Site)
	if wapNullModelReference(site) {
		return legacy.ErrCLRNullString
	}
	version := wapBookViewOp(p, "model-get", "Version", []any{site}, func() (legacy.Text, error) {
		if p.Model.UserText == nil {
			return nil, wapBookViewPending("site getter Version")
		}
		return p.Model.UserText(site, "Version")
	})
	pageType := wapBookViewOp(p, "site-default", "", []any{version, int32(27)}, func() (legacy.Text, error) {
		if p.SiteDefault != nil {
			return p.SiteDefault(version, 27)
		}
		return legacy.WAPSiteDefault(version, 27), nil
	})
	wapBookViewSet(p, "type", &s.Type, pageType)
	if p.AfterType != nil {
		if err := p.AfterType(s); err != nil {
			return err
		}
	}
	down := array(classText("smallimg"), 20)
	if down == nil {
		return legacy.ErrCLRNullString
	}
	down = wapBookViewOp(p, "trim", "", []any{down}, func() (legacy.Text, error) { return down.Trim(), nil })
	stype := wapBookViewRead(p, "stype", &s.SType)
	down = wapBookViewOp(p, "replace", "", []any{down, t("[stype]"), stype}, func() (legacy.Text, error) {
		return replaceWAPMessageText(down, "[stype]", stype), nil
	})
	wapBookViewSet(p, "downLink", &s.DownLink, down)
	wapBookViewSet(p, "threePageType", &s.ThreePageType, array(classText("smallimg"), 23))
	if !numeric(wapBookViewRead(p, "threePageType", &s.ThreePageType)) {
		wapBookViewSet(p, "threePageType", &s.ThreePageType, t("1"))
	}
	if numeric(wapBookViewRead(p, "stype", &s.SType)) {
		wapBookViewSet(p, "stypelink", &s.STypeLink, concatWAPGateText(t("&amp;stype="), wapBookViewRead(p, "stype", &s.SType)))
	}
	listURL := func() legacy.Text {
		return concatWAPGateText(t("bbs/book_list.aspx?siteid="), wapBookViewRead(p, "siteid", &s.SiteID), t("&amp;classid="),
			wapBookViewRead(p, "classid", &s.ClassID), wapBookViewRead(p, "stypelink", &s.STypeLink))
	}
	if !numeric(wapBookViewRead(p, "id", &s.ID)) {
		tip(t("\u8d34\u5b50ID\u53c2\u6570\u9519\u8bef\uff01"), listURL())
	}
	if textEqual(array(classText("smallimg"), 0), "1") {
		siteID := wapBookViewRead(p, "siteid", &s.SiteID)
		model := wapBookViewRead(p, "classVo", &s.Class)
		if model == nil {
			return legacy.ErrCLRNullString
		}
		parent := wapBookViewOp(p, "model-get", "childid", []any{model}, func() (int64, error) {
			if p.ClassNumber != nil {
				return p.ClassNumber(model, "childid")
			}
			return wapIndexClassNumber(model, "childid")
		})
		url := concatWAPGateText(t("wapindex.aspx?siteid="), siteID, t("&amp;classid="), t(strconv.FormatInt(parent, 10)))
		tip(t("\u6b64\u680f\u76ee\u5df2\u5173\u95ed\uff01\u3010\u7248\u52a1\u3011\u2192\u3010\u66f4\u591a\u680f\u76ee\u5c5e\u6027\u3011\u4e2d\u8bbe\u7f6e\u3002"), url)
	}
	if p.BeforeCharge != nil {
		if err := p.BeforeCharge(s); err != nil {
			return err
		}
	}
	key := concatWAPGateText(t("BBS"), wapBookViewRead(p, "id", &s.ID))
	query := wapBookViewOp(p, "query", "", nil, func() (legacy.Text, error) {
		if p.Query == nil {
			return nil, wapBookViewPending("GetUrlQueryString")
		}
		return p.Query()
	})
	back := listURL()
	wapBookViewOp(p, "check-view-submoney", "", []any{key, query, back}, func() (bool, error) {
		if p.CheckViewSubMoney == nil {
			return false, wapBookViewPending("CheckUserViewSubMoney")
		}
		return true, p.CheckViewSubMoney(key, query, back)
	})
	if p.Pagination != nil {
		if err := p.Pagination(s, p); err != nil {
			return err
		}
	} else {
		contentSize := func(name string, model any) int64 {
			if wapNullModelReference(model) {
				panic(wapBookViewFailure{legacy.ErrCLRNullString})
			}
			max := wapBookViewOp(p, "model-get", "MaxPerPage_Content", []any{model}, func() (int64, error) {
				if p.Model.UserNumber == nil {
					return 0, wapBookViewPending(name + " getter MaxPerPage_Content")
				}
				return p.Model.UserNumber(model, "MaxPerPage_Content")
			})
			return wapBookViewOp(p, "convert-int32", "", []any{max}, func() (int64, error) {
				if max < -2147483648 || max > 2147483647 {
					return 0, legacy.ErrCLROverflow
				}
				return max, nil
			})
		}
		wapBookViewSet(p, "pageSize", &s.PageSize, contentSize("user", wapBookViewRead(p, "userVo", &s.User)))
		if wapBookViewRead(p, "pageSize", &s.PageSize) < 100 {
			wapBookViewSet(p, "pageSize", &s.PageSize, contentSize("site", wapBookViewRead(p, "siteVo", &s.Site)))
		}
		if wapBookViewRead(p, "pageSize", &s.PageSize) < 100 {
			wapBookViewSet(p, "pageSize", &s.PageSize, 100)
		}
		if !textEqual(request("vpage"), "") {
			value := request("vpage")
			page := wapBookViewOp(p, "parse-int32", "", []any{value}, func() (int64, error) {
				n, err := legacy.ParseCLRInt64ZhCN(value)
				if err != nil {
					return 0, err
				}
				if n < -2147483648 || n > 2147483647 {
					return 0, legacy.ErrCLROverflow
				}
				return n, nil
			})
			wapBookViewSet(p, "CurrentPage", &s.CurrentPage, page)
			if wapBookViewRead(p, "CurrentPage", &s.CurrentPage) < 1 {
				wapBookViewSet(p, "CurrentPage", &s.CurrentPage, 1)
			}
		}
	}
	page := wapBookViewRead(p, "CurrentPage", &s.CurrentPage)
	wapBookViewOp(p, "check-function", "", []any{t("bbs"), page}, func() (bool, error) {
		if p.CheckFunction == nil {
			return false, wapBookViewPending("CheckFunction")
		}
		return true, p.CheckFunction(t("bbs"), page)
	})
	if p.Body != nil {
		return p.Body(s)
	}
	business := p.Business
	if business.RequestValue == nil {
		business.RequestValue = p.RequestValue
	}
	if business.ShowTip == nil {
		business.ShowTip = p.ShowTip
	}
	if business.Observe == nil {
		business.Observe = p.Observe
	}
	return LoadWAPBookViewBodyGate(s, business)
}
