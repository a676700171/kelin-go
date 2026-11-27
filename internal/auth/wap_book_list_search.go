package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookListSearchSteps struct {
	Common    WAPBookListNewSteps
	Config    func(legacy.Text) (legacy.Text, error)
	Numeric   func(legacy.Text) (bool, error)
	URLEncode func(legacy.Text) (legacy.Text, error)
}

// Preparation is outside the original catch. In particular, content is an
// empty branch in the original, not a request to add full-content searching.
func ShowWAPBookListSearch(s *WAPBookListState, p WAPBookListSearchSteps) (err error) {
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
	q, t := p.Common, legacy.TextFromString
	read := func(name string, field *legacy.Text) legacy.Text { return wapBookListRead(q, name, field) }
	key := wapBookListRequest(q, "key")
	wapBookListSet(q, "key", &s.Key, key)
	typ := wapBookListRequest(q, "type")
	wapBookListSet(q, "type", &s.Type, typ)
	for _, replacement := range [][2]string{{"[", "[[]"}, {"%", "[%]"}, {"_", "[_]"}} {
		value := read("key", &s.Key)
		if value == nil {
			return legacy.ErrCLRNullString
		}
		old, next := replacement[0], replacement[1]
		value = wapBookListOp(q, "replace", "", []any{value, t(old), t(next)}, func() (legacy.Text, error) {
			return value.Replace(old, next), nil
		})
		wapBookListSet(q, "key", &s.Key, value)
	}
	if textEqual(read("classid", &s.ClassID), "0") {
		where := concatWAPGateText(t(" ischeck=0 and userid="), read("siteid", &s.SiteID))
		wapBookListSet(q, "condition", &s.Condition, where)
		wapBookListSetClass(s, q, "classid", int64(0))
		wapBookListSetClass(s, q, "position", t("left"))
		model := wapBookListRead(q, "classVo", &s.Class)
		name := concatWAPGateText(t("\u67e5\u8be2\u5185\u5bb9:"), read("key", &s.Key))
		wapBookListSetClassModel(model, q, "classname", name)
		wapBookListSetClass(s, q, "siteimg", t("NetImages/no.gif"))
		wapBookListSetClass(s, q, "introduce", t(""))
	} else {
		model := wapBookListRead(q, "classVo", &s.Class)
		name := wapBookListClassText(s, q, "classname")
		name = concatWAPGateText(name, t(":"), read("key", &s.Key))
		wapBookListSetClassModel(model, q, "classname", name)
		where := concatWAPGateText(t("  ischeck=0 and userid="), read("siteid", &s.SiteID),
			t(" and   book_classid in (select classid from [class] where childid="), read("classid", &s.ClassID),
			t(" union select '"), read("classid", &s.ClassID), t("') "))
		wapBookListSet(q, "condition", &s.Condition, where)
	}
	key = read("key", &s.Key)
	if key == nil {
		return legacy.ErrCLRNullString
	}
	trimmed := wapBookListOp(q, "trim", "", []any{key}, func() (legacy.Text, error) { return key.Trim(), nil })
	if !textEqual(trimmed, "") {
		if textEqual(read("type", &s.Type), "title") {
			full := wapBookListOp(q, "config", "KL_FULLSEARCH_bbs", nil, func() (legacy.Text, error) {
				if p.Config == nil {
					return nil, wapBookListPending("GetAppString(KL_FULLSEARCH_bbs)")
				}
				return p.Config(t("KL_FULLSEARCH_bbs"))
			})
			var where legacy.Text
			if textEqual(full, "1") {
				where = concatWAPGateText(read("condition", &s.Condition), t("and CONTAINS(book_title,'\""), read("key", &s.Key), t("\"') "))
			} else {
				where = concatWAPGateText(read("condition", &s.Condition), t(" and book_title like '%"), read("key", &s.Key), t("%' "))
			}
			wapBookListSet(q, "condition", &s.Condition, where)
		} else if textEqual(read("type", &s.Type), "content") {
			// Preserve the original empty content branch.
		} else if textEqual(read("type", &s.Type), "author") {
			where := concatWAPGateText(read("condition", &s.Condition), t(" and book_author like '%"), read("key", &s.Key), t("%' "))
			wapBookListSet(q, "condition", &s.Condition, where)
		} else if textEqual(read("type", &s.Type), "days") {
			value := read("key", &s.Key)
			numeric := wapBookListOp(q, "numeric", "", []any{value}, func() (bool, error) {
				if p.Numeric == nil {
					return false, wapBookListPending("WapTool.IsNumeric")
				}
				return p.Numeric(value)
			})
			if !numeric {
				wapBookListSet(q, "key", &s.Key, t("0"))
			}
			where := concatWAPGateText(read("condition", &s.Condition), t(" and  (DATEDIFF(dd, book_date, GETDATE()) < "), read("key", &s.Key), t(") "))
			wapBookListSet(q, "condition", &s.Condition, where)
		} else if textEqual(read("type", &s.Type), "pub") {
			value := read("key", &s.Key)
			numeric := wapBookListOp(q, "numeric", "", []any{value}, func() (bool, error) {
				if p.Numeric == nil {
					return false, wapBookListPending("WapTool.IsNumeric")
				}
				return p.Numeric(value)
			})
			var where legacy.Text
			if numeric {
				where = concatWAPGateText(read("condition", &s.Condition), t(" and book_pub='"), read("key", &s.Key), t("'"))
			} else {
				where = concatWAPGateText(read("condition", &s.Condition), t(" and 1=2 "))
			}
			wapBookListSet(q, "condition", &s.Condition, where)
		}
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookListFailure)
				if !ok || wapBookListUnfinished(f.err, q.IsPending) {
					panic(caught)
				}
				value := wapBookListOp(q, "exception-text", "", []any{f.err}, func() (legacy.Text, error) {
					if q.ExceptionString == nil {
						return nil, wapBookListPending("Exception.ToString")
					}
					return q.ExceptionString(f.err)
				})
				wapBookListSet(q, "ERROR", &s.ERROR, value)
			}
		}()
		site := wapBookListRead(q, "siteVo", &s.Site)
		if wapNullModelReference(site) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		max := wapBookListOp(q, "model-get", "MaxPerPage_Default", []any{site}, func() (int64, error) {
			if q.Model.UserNumber == nil {
				return 0, wapBookListPending("site getter")
			}
			return q.Model.UserNumber(site, "MaxPerPage_Default")
		})
		wapBookListSet(q, "pageSize", &s.PageSize, wapBookListInt32(q, max))
		instance := read("a", &s.InstanceName)
		bbs := wapBookListOp(q, "bbs-new", "", []any{instance}, func() (any, error) {
			if q.NewBBS == nil {
				return nil, wapBookListPending("wap_bbs_BLL constructor")
			}
			return q.NewBBS(instance)
		})
		if !textEqual(wapBookListRequest(q, "getTotal"), "") {
			v := wapBookListRequest(q, "getTotal")
			n := wapBookListOp(q, "parse-int64", "", []any{v}, func() (int64, error) { return legacy.ParseCLRInt64ZhCN(v) })
			wapBookListSet(q, "total", &s.Total, n)
		} else {
			where := read("condition", &s.Condition)
			if wapNullModelReference(bbs) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			n := wapBookListOp(q, "bbs-count", "", []any{bbs, where}, func() (int32, error) {
				if q.Count == nil {
					return 0, wapBookListPending("GetListCount")
				}
				return q.Count(bbs, where)
			})
			wapBookListSet(q, "total", &s.Total, int64(n))
		}
		if !textEqual(wapBookListRequest(q, "page"), "") {
			v := wapBookListRequest(q, "page")
			n := wapBookListOp(q, "parse-int32", "", []any{v}, func() (int64, error) {
				n, err := legacy.ParseCLRInt64ZhCN(v)
				if err != nil {
					return 0, err
				}
				if n < -2147483648 || n > 2147483647 {
					return 0, legacy.ErrCLROverflow
				}
				return n, nil
			})
			wapBookListSet(q, "CurrentPage", &s.CurrentPage, n)
		}
		total := wapBookListInt32(q, wapBookListRead(q, "total", &s.Total))
		size, page := wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		page = wapBookListOp(q, "check-page", "", []any{total, size, page}, func() (int64, error) {
			if q.CheckCurrentPage == nil {
				return 0, wapBookListPending("CheckCurrpage")
			}
			return q.CheckCurrentPage(total, size, page)
		})
		wapBookListSet(q, "CurrentPage", &s.CurrentPage, page)
		size, page = wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		wapBookListSet(q, "index", &s.Index, size*(page-1))
		prefix := concatWAPGateText(read("http_start", &s.HTTPStart), t("bbs/book_list.aspx?action=search&amp;siteid="), read("siteid", &s.SiteID),
			t("&amp;classid="), read("classid", &s.ClassID), t("&amp;type="), read("type", &s.Type), t("&amp;key="))
		value := read("key", &s.Key)
		encoded := wapBookListOp(q, "url-encode", "", []any{value}, func() (legacy.Text, error) {
			if p.URLEncode != nil {
				return p.URLEncode(value)
			}
			if value == nil {
				return nil, nil
			}
			return t(legacy.URLEncode(value)), nil
		})
		link := concatWAPGateText(prefix, encoded, t("&amp;getTotal="), t(strconv.FormatInt(wapBookListRead(q, "total", &s.Total), 10)), t("&amp;sid="), read("sid", &s.SID))
		wapBookListSet(q, "linkURL", &s.LinkURL, link)
		pageLink := func(stage string, callback func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)) legacy.Text {
			ver, lang := read("ver", &s.Ver), read("lang", &s.Lang)
			total := wapBookListInt32(q, wapBookListRead(q, "total", &s.Total))
			size, page := wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
			link := read("linkURL", &s.LinkURL)
			return wapBookListOp(q, stage, "", []any{ver, lang, total, size, page, link}, func() (legacy.Text, error) {
				if callback == nil {
					return nil, wapBookListPending(stage)
				}
				return callback(ver, lang, total, size, page, link)
			})
		}
		wapBookListSet(q, "linkTOP", &s.LinkTOP, pageLink("page-top", q.LinkTOP))
		wapBookListSet(q, "linkURL", &s.LinkURL, pageLink("page-link", q.Link))
		size, page = wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		where, fields, order := read("condition", &s.Condition), t(wapBookListNewFields), t("id")
		total = wapBookListRead(q, "total", &s.Total)
		if wapNullModelReference(bbs) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		list := wapBookListOp(q, "bbs-list", "", []any{bbs, size, page, where, fields, order, total, int32(1)}, func() (*WAPBBSList, error) {
			if q.GetList == nil {
				return nil, wapBookListPending("GetListVo")
			}
			return q.GetList(bbs, size, page, where, fields, order, total, 1)
		})
		wapBookListSet(q, "listVo", &s.List, list)
		instance = read("a", &s.InstanceName)
		ad := wapBookListOp(q, "ad-new", "", []any{instance}, func() (any, error) {
			if q.NewAd == nil {
				return nil, wapBookListPending("sys_ad_show_BLL constructor")
			}
			return q.NewAd(instance)
		})
		where = concatWAPGateText(t(" and systype='bbs' and siteid="), read("siteid", &s.SiteID))
		if wapNullModelReference(ad) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		model := wapBookListOp(q, "ad-query", "", []any{ad, where}, func() (*WAPAdShowModel, error) {
			if q.AdModel == nil {
				return nil, wapBookListPending("GetModelBySQL")
			}
			return q.AdModel(ad, where)
		})
		wapBookListSet(q, "adVo", &s.Ad, model)
		visit := concatWAPGateText(t("\u6b63\u5728\u8bba\u575b\u67e5\u8be2\u5173\u952e\u5b57:"), read("key", &s.Key))
		wapBookListOp(q, "visit", "", []any{visit}, func() (bool, error) {
			if q.Visit == nil {
				return false, wapBookListPending("VisiteCount")
			}
			return true, q.Visit(visit)
		})
	}()
	return nil
}
