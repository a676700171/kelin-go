package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

func ShowWAPBookListHot(s *WAPBookListState, p WAPBookListNewSteps) error {
	return showWAPBookListHotGood(s, p, false)
}

func ShowWAPBookListGood(s *WAPBookListState, p WAPBookListNewSteps) error {
	return showWAPBookListHotGood(s, p, true)
}

func wapBookListNumber(s *WAPBookListState, p WAPBookListNewSteps, name string) int64 {
	model := wapBookListRead(p, "classVo", &s.Class)
	if model == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookListOp(p, "model-get", name, []any{model}, func() (int64, error) {
		if p.ClassNumber != nil {
			return p.ClassNumber(model, name)
		}
		if name == "ismodel" {
			return model.IsModel, nil
		}
		return wapIndexClassNumber(model, name)
	})
}

// Hot and good share only their original pagination/list/ad/visit interval.
// Neither adds class-action caches, topics, pinned rows or function checks.
func showWAPBookListHotGood(s *WAPBookListState, p WAPBookListNewSteps, good bool) (err error) {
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
	t := legacy.TextFromString
	read := func(name string, field *legacy.Text) legacy.Text { return wapBookListRead(p, name, field) }
	action, title, suffix, rootWhere, branchWhere, order, visitPrefix := "hot", "\u6240\u6709\u6700\u70ed\u5185\u5bb9", ".\u6700\u70ed\u5185\u5bb9",
		" ischeck=0 and userid=", "  ischeck=0 and userid=", "book_click", "\u6b63\u5728\u6d4f\u89c8\u70ed\u95e8:<a href=\""
	if good {
		action, title, suffix, rootWhere, branchWhere, order, visitPrefix = "good", "\u6240\u6709\u7cbe\u534e\u8d34\u5b50", ".\u6700\u65b0\u7cbe\u534e\u8d34\u5b50",
			" ischeck=0 and book_good=1 and userid=", "  ischeck=0 and book_good=1 and userid=", "id", "\u6b63\u5728\u6d4f\u89c8\u7cbe\u534e:<a href=\""
	}
	if textEqual(read("classid", &s.ClassID), "0") {
		where := concatWAPGateText(t(rootWhere), read("siteid", &s.SiteID))
		wapBookListSet(p, "condition", &s.Condition, where)
		wapBookListSetClass(s, p, "classid", int64(0))
		wapBookListSetClass(s, p, "position", t("left"))
		wapBookListSetClass(s, p, "classname", t(title))
		wapBookListSetClass(s, p, "siteimg", t("NetImages/no.gif"))
		wapBookListSetClass(s, p, "introduce", t(""))
	} else {
		model := wapBookListRead(p, "classVo", &s.Class)
		name := concatWAPGateText(wapBookListClassText(s, p, "classname"), t(suffix))
		wapBookListSetClassModel(model, p, "classname", name)
		where := concatWAPGateText(t(branchWhere), read("siteid", &s.SiteID),
			t(" and   book_classid in (select classid from [class] where childid="), read("classid", &s.ClassID),
			t(" union select '"), read("classid", &s.ClassID), t("') "))
		wapBookListSet(p, "condition", &s.Condition, where)
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookListFailure)
				if !ok || wapBookListUnfinished(f.err, p.IsPending) {
					panic(caught)
				}
				value := wapBookListOp(p, "exception-text", "", []any{f.err}, func() (legacy.Text, error) {
					if p.ExceptionString == nil {
						return nil, wapBookListPending("Exception.ToString")
					}
					return p.ExceptionString(f.err)
				})
				wapBookListSet(p, "ERROR", &s.ERROR, value)
			}
		}()
		var max int64
		if good && wapBookListNumber(s, p, "ismodel") >= 1 {
			max = wapBookListNumber(s, p, "ismodel")
		} else {
			site := wapBookListRead(p, "siteVo", &s.Site)
			if wapNullModelReference(site) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			max = wapBookListOp(p, "model-get", "MaxPerPage_Default", []any{site}, func() (int64, error) {
				if p.Model.UserNumber == nil {
					return 0, wapBookListPending("site getter")
				}
				return p.Model.UserNumber(site, "MaxPerPage_Default")
			})
		}
		wapBookListSet(p, "pageSize", &s.PageSize, wapBookListInt32(p, max))
		instance := read("a", &s.InstanceName)
		bbs := wapBookListOp(p, "bbs-new", "", []any{instance}, func() (any, error) {
			if p.NewBBS == nil {
				return nil, wapBookListPending("wap_bbs_BLL constructor")
			}
			return p.NewBBS(instance)
		})
		if !textEqual(wapBookListRequest(p, "getTotal"), "") {
			v := wapBookListRequest(p, "getTotal")
			n := wapBookListOp(p, "parse-int64", "", []any{v}, func() (int64, error) { return legacy.ParseCLRInt64ZhCN(v) })
			wapBookListSet(p, "total", &s.Total, n)
		} else {
			where := read("condition", &s.Condition)
			if wapNullModelReference(bbs) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			n := wapBookListOp(p, "bbs-count", "", []any{bbs, where}, func() (int32, error) {
				if p.Count == nil {
					return 0, wapBookListPending("GetListCount")
				}
				return p.Count(bbs, where)
			})
			wapBookListSet(p, "total", &s.Total, int64(n))
		}
		if !textEqual(wapBookListRequest(p, "page"), "") {
			v := wapBookListRequest(p, "page")
			n := wapBookListOp(p, "parse-int32", "", []any{v}, func() (int64, error) {
				n, err := legacy.ParseCLRInt64ZhCN(v)
				if err != nil {
					return 0, err
				}
				if n < -2147483648 || n > 2147483647 {
					return 0, legacy.ErrCLROverflow
				}
				return n, nil
			})
			wapBookListSet(p, "CurrentPage", &s.CurrentPage, n)
		}
		total := wapBookListInt32(p, wapBookListRead(p, "total", &s.Total))
		size, page := wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		page = wapBookListOp(p, "check-page", "", []any{total, size, page}, func() (int64, error) {
			if p.CheckCurrentPage == nil {
				return 0, wapBookListPending("CheckCurrpage")
			}
			return p.CheckCurrentPage(total, size, page)
		})
		wapBookListSet(p, "CurrentPage", &s.CurrentPage, page)
		size, page = wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		wapBookListSet(p, "index", &s.Index, size*(page-1))
		link := concatWAPGateText(read("http_start", &s.HTTPStart), t("bbs/book_list.aspx?action="+action+"&amp;siteid="), read("siteid", &s.SiteID),
			t("&amp;classid="), read("classid", &s.ClassID), t("&amp;getTotal="),
			t(strconv.FormatInt(wapBookListRead(p, "total", &s.Total), 10)), t("&amp;sid="), read("sid", &s.SID))
		wapBookListSet(p, "linkURL", &s.LinkURL, link)
		pageLink := func(stage string, callback func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)) legacy.Text {
			ver, lang := read("ver", &s.Ver), read("lang", &s.Lang)
			total := wapBookListInt32(p, wapBookListRead(p, "total", &s.Total))
			size, page := wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
			link := read("linkURL", &s.LinkURL)
			return wapBookListOp(p, stage, "", []any{ver, lang, total, size, page, link}, func() (legacy.Text, error) {
				if callback == nil {
					return nil, wapBookListPending(stage)
				}
				return callback(ver, lang, total, size, page, link)
			})
		}
		wapBookListSet(p, "linkTOP", &s.LinkTOP, pageLink("page-top", p.LinkTOP))
		wapBookListSet(p, "linkURL", &s.LinkURL, pageLink("page-link", p.Link))
		size, page = wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		where, fields := read("condition", &s.Condition), t(wapBookListNewFields)
		total = wapBookListRead(p, "total", &s.Total)
		if wapNullModelReference(bbs) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		list := wapBookListOp(p, "bbs-list", "", []any{bbs, size, page, where, fields, t(order), total, int32(1)}, func() (*WAPBBSList, error) {
			if p.GetList == nil {
				return nil, wapBookListPending("GetListVo")
			}
			return p.GetList(bbs, size, page, where, fields, t(order), total, 1)
		})
		wapBookListSet(p, "listVo", &s.List, list)
		instance = read("a", &s.InstanceName)
		ad := wapBookListOp(p, "ad-new", "", []any{instance}, func() (any, error) {
			if p.NewAd == nil {
				return nil, wapBookListPending("sys_ad_show_BLL constructor")
			}
			return p.NewAd(instance)
		})
		where = concatWAPGateText(t(" and systype='bbs' and siteid="), read("siteid", &s.SiteID))
		if wapNullModelReference(ad) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		model := wapBookListOp(p, "ad-query", "", []any{ad, where}, func() (*WAPAdShowModel, error) {
			if p.AdModel == nil {
				return nil, wapBookListPending("GetModelBySQL")
			}
			return p.AdModel(ad, where)
		})
		wapBookListSet(p, "adVo", &s.Ad, model)
		http := read("http_start", &s.HTTPStart)
		query := wapBookListOp(p, "query", "", nil, func() (legacy.Text, error) {
			if p.Query == nil {
				return nil, wapBookListPending("GetUrlQueryString")
			}
			return p.Query()
		})
		name := wapBookListClassText(s, p, "classname")
		visit := concatWAPGateText(t(visitPrefix), http, query, t("&amp;sid=[sid]\">"), name, t("</a>"))
		wapBookListOp(p, "visit", "", []any{visit}, func() (bool, error) {
			if p.Visit == nil {
				return false, wapBookListPending("VisiteCount")
			}
			return true, p.Visit(visit)
		})
	}()
	return nil
}
