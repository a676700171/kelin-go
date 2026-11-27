package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookListTotalCache struct {
	Owner any
	Get   func(legacy.Text, *legacy.Text) error
	Add   func(legacy.Text, legacy.Text) error
}

type WAPBookListCache struct {
	Owner any
	Get   func(legacy.Text, **WAPBBSList) error
	Add   func(legacy.Text, *WAPBBSList) error
}

type WAPBookListClassSteps struct {
	Common        WAPBookListNewSteps
	ClassNumber   func(*WAPClassModel, string) (int64, error)
	ShowTip       func(legacy.Text, legacy.Text) error
	Numeric       func(legacy.Text) (bool, error)
	SmallTypeName func(legacy.Text, legacy.Text) (legacy.Text, error)
	ArrayPart     func(legacy.Text, uint16, int) (legacy.Text, error)
	CheckFunction func(legacy.Text, int64) error
	OpenCache     func() (legacy.Text, error)
	TotalCache    func() (*WAPBookListTotalCache, error)
	BBSCache      func() (*WAPBookListCache, error)
	GetTop        func(any, legacy.Text) (*WAPBBSList, error)
}

const wapBookListClassFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,redate,isdown,hangbiaoshi,freeMoney"

func wapBookListAddress[T any](p WAPBookListNewSteps, name string, field *T) *T {
	wapBookListOp(p, "field-address", name, nil, func() (T, error) { return *field, nil })
	return field
}

func wapBookListClassNumber(s *WAPBookListState, p WAPBookListClassSteps, name string) int64 {
	m := wapBookListRead(p.Common, "classVo", &s.Class)
	if m == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookListOp(p.Common, "model-get", name, []any{m}, func() (int64, error) {
		if p.ClassNumber != nil {
			return p.ClassNumber(m, name)
		}
		if name == "ismodel" {
			return m.IsModel, nil
		}
		return wapIndexClassNumber(m, name)
	})
}

func wapBookListClassOpen(p WAPBookListClassSteps) legacy.Text {
	return wapBookListOp(p.Common, "cache-enabled", "", nil, func() (legacy.Text, error) {
		if p.OpenCache == nil {
			return nil, wapBookListPending("WapTool.KL_OpenCache")
		}
		return p.OpenCache()
	})
}

func wapBookListClassBBSCache(p WAPBookListClassSteps) *WAPBookListCache {
	return wapBookListOp(p.Common, "bbs-cache", "", nil, func() (*WAPBookListCache, error) {
		if p.BBSCache == nil {
			return nil, wapBookListPending("WapTool.DataBBSArray")
		}
		return p.BBSCache()
	})
}

func wapBookListClassTotalCache(p WAPBookListClassSteps) *WAPBookListTotalCache {
	return wapBookListOp(p.Common, "total-cache", "", nil, func() (*WAPBookListTotalCache, error) {
		if p.TotalCache == nil {
			return nil, wapBookListPending("WapTool.DataTempArray")
		}
		return p.TotalCache()
	})
}

func wapBookListClassGetCache(s *WAPBookListState, p WAPBookListClassSteps, top bool) {
	q := p.Common
	receiver := wapBookListClassBBSCache(p)
	prefix := "bbs"
	if top {
		prefix = "bbsTop"
	}
	key := concatWAPGateText(legacy.TextFromString(prefix), wapBookListRead(q, "siteid", &s.SiteID), wapBookListRead(q, "classid", &s.ClassID))
	out, name := &s.List, "listVo"
	if top {
		out, name = &s.ListTop, "listVoTop"
	} else {
		page := wapBookListAddress(q, "CurrentPage", &s.CurrentPage)
		key = concatWAPGateText(key, legacy.TextFromString(strconv.FormatInt(*page, 10)))
	}
	out = wapBookListAddress(q, name, out)
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookListOp(q, "cache-bbs-get", "", []any{receiver, key}, func() (*WAPBBSList, error) {
		if receiver.Get == nil {
			return nil, wapBookListPending("DataBBSArray.TryGetValue")
		}
		if err := receiver.Get(key, out); err != nil {
			return nil, err
		}
		return *out, nil
	})
}

// Only the two original list-cache Add intervals swallow business exceptions.
// A missing migration dependency is not a CLR exception to hide as success.
func wapBookListClassAddCache(s *WAPBookListState, p WAPBookListClassSteps, top bool) {
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapBookListFailure)
			if !ok || wapBookListUnfinished(failure.err, p.Common.IsPending) {
				panic(caught)
			}
		}
	}()
	q := p.Common
	receiver := wapBookListClassBBSCache(p)
	prefix := "bbs"
	if top {
		prefix = "bbsTop"
	}
	key := concatWAPGateText(legacy.TextFromString(prefix), wapBookListRead(q, "siteid", &s.SiteID), wapBookListRead(q, "classid", &s.ClassID))
	if !top {
		page := wapBookListAddress(q, "CurrentPage", &s.CurrentPage)
		key = concatWAPGateText(key, legacy.TextFromString(strconv.FormatInt(*page, 10)))
	}
	field, name := &s.List, "listVo"
	if top {
		field, name = &s.ListTop, "listVoTop"
	}
	list := wapBookListRead(q, name, field)
	if receiver == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookListOp(q, "cache-bbs-add", "", []any{receiver, key, list}, func() (bool, error) {
		if receiver.Add == nil {
			return false, wapBookListPending("DataBBSArray.Add")
		}
		return true, receiver.Add(key, list)
	})
}

func wapBookListClassTop(s *WAPBookListState, p WAPBookListClassSteps, bbs any) {
	q, t := p.Common, legacy.TextFromString
	where := concatWAPGateText(t("userid="), wapBookListRead(q, "siteid", &s.SiteID), t(" and book_classid="),
		wapBookListRead(q, "classid", &s.ClassID), t(" and ischeck=0 and book_top =1 or (userid="),
		wapBookListRead(q, "siteid", &s.SiteID), t(" and ischeck=0 and book_top=2)"))
	if wapNullModelReference(bbs) {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	list := wapBookListOp(q, "bbs-top", "", []any{bbs, where}, func() (*WAPBBSList, error) {
		if p.GetTop == nil {
			return nil, wapBookListPending("GetListVoTop")
		}
		return p.GetTop(bbs, where)
	})
	wapBookListSet(q, "listVoTop", &s.ListTop, list)
}

func wapBookListClassNormal(s *WAPBookListState, p WAPBookListClassSteps, bbs any) {
	q, t := p.Common, legacy.TextFromString
	var order legacy.Text
	direction := int32(0)
	noTopic := textEqual(wapBookListRead(q, "stype", &s.SType), "")
	if noTopic {
		order, direction = t("redate"), 1
	} else {
		setting := wapBookListClassText(s, q, "smallimg")
		value := wapBookListOp(q, "array", "", []any{setting, uint16('|'), 14}, func() (legacy.Text, error) {
			if p.ArrayPart != nil {
				return p.ArrayPart(setting, '|', 14)
			}
			return BasePageArrayPart(setting, '|', 14), nil
		})
		if textEqual(value, "1") {
			direction = 1
		}
		order = t("id")
	}
	size, page := wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
	where := wapBookListRead(q, "condition", &s.Condition)
	if noTopic {
		where = concatWAPGateText(where, t(" and book_top =0 "))
	}
	fields, total := t(wapBookListClassFields), wapBookListRead(q, "total", &s.Total)
	if wapNullModelReference(bbs) {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	list := wapBookListOp(q, "bbs-list", "", []any{bbs, size, page, where, fields, order, total, direction}, func() (*WAPBBSList, error) {
		if q.GetList == nil {
			return nil, wapBookListPending("GetListVo")
		}
		return q.GetList(bbs, size, page, where, fields, order, total, direction)
	})
	wapBookListSet(q, "listVo", &s.List, list)
}

// Preparations are outside the original catch; long page/total values do not
// inherit show's new-action Int32 casts. Cached lists retain object identity.
func ShowWAPBookListClass(s *WAPBookListState, p WAPBookListClassSteps) (err error) {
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
	if textEqual(read("classid", &s.ClassID), "0") {
		wapBookListOp(q, "tip", "", []any{t("\u65e0\u6b64\u680f\u76eeID"), t("")}, func() (bool, error) {
			if p.ShowTip == nil {
				return false, wapBookListPending("ShowTipInfo")
			}
			return true, p.ShowTip(t("\u65e0\u6b64\u680f\u76eeID"), t(""))
		})
	}
	where := concatWAPGateText(t(" userid="), read("siteid", &s.SiteID), t(" and book_classid="), read("classid", &s.ClassID), t(" and ischeck=0 "))
	wapBookListSet(q, "condition", &s.Condition, where)
	wapBookListSet(q, "stype", &s.SType, wapBookListRequest(q, "stype"))
	stype := read("stype", &s.SType)
	numeric := wapBookListOp(q, "numeric", "", []any{stype}, func() (bool, error) {
		if p.Numeric == nil {
			return false, wapBookListPending("IsNumeric")
		}
		return p.Numeric(stype)
	})
	if numeric {
		where = concatWAPGateText(read("condition", &s.Condition), t(" and topic="), read("stype", &s.SType))
		wapBookListSet(q, "condition", &s.Condition, where)
		site, topic := read("siteid", &s.SiteID), read("stype", &s.SType)
		name := wapBookListOp(q, "small-type", "", []any{site, topic}, func() (legacy.Text, error) {
			if p.SmallTypeName == nil {
				return nil, wapBookListPending("getSmallTypeName")
			}
			return p.SmallTypeName(site, topic)
		})
		wapBookListSet(q, "stypename", &s.STypeName, name)
		wapBookListSet(q, "stypelink", &s.STypeLink, concatWAPGateText(t("&amp;stype="), read("stype", &s.SType)))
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
		var size int64
		if wapBookListClassNumber(s, p, "ismodel") >= 1 {
			size = wapBookListClassNumber(s, p, "ismodel")
		} else {
			site := wapBookListRead(q, "siteVo", &s.Site)
			if wapNullModelReference(site) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			size = wapBookListOp(q, "model-get", "MaxPerPage_Default", []any{site}, func() (int64, error) {
				if q.Model.UserNumber == nil {
					return 0, wapBookListPending("site getter")
				}
				return q.Model.UserNumber(site, "MaxPerPage_Default")
			})
		}
		wapBookListSet(q, "pageSize", &s.PageSize, size)
		instance := read("a", &s.InstanceName)
		bbs := wapBookListOp(q, "bbs-new", "", []any{instance}, func() (any, error) {
			if q.NewBBS == nil {
				return nil, wapBookListPending("wap_bbs_BLL constructor")
			}
			return q.NewBBS(instance)
		})
		count := func() {
			where := read("condition", &s.Condition)
			if wapNullModelReference(bbs) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			value := wapBookListOp(q, "bbs-count", "", []any{bbs, where}, func() (int32, error) {
				if q.Count == nil {
					return 0, wapBookListPending("GetListCount")
				}
				return q.Count(bbs, where)
			})
			wapBookListSet(q, "total", &s.Total, int64(value))
		}
		parse := func(v legacy.Text) int64 {
			return wapBookListOp(q, "parse-int64", "", []any{v}, func() (int64, error) { return legacy.ParseCLRInt64ZhCN(v) })
		}
		if !textEqual(wapBookListRequest(q, "getTotal"), "") {
			wapBookListSet(q, "total", &s.Total, parse(wapBookListRequest(q, "getTotal")))
		} else if !textEqual(wapBookListClassOpen(p), "1") {
			count()
		} else {
			var value legacy.Text
			if textEqual(read("stype", &s.SType), "") {
				receiver := wapBookListClassTotalCache(p)
				key := concatWAPGateText(t("bbsTotal"), read("siteid", &s.SiteID), read("classid", &s.ClassID))
				if receiver == nil {
					panic(wapBookListFailure{legacy.ErrCLRNullString})
				}
				wapBookListOp(q, "cache-total-get", "", []any{receiver, key}, func() (legacy.Text, error) {
					if receiver.Get == nil {
						return nil, wapBookListPending("DataTempArray.TryGetValue")
					}
					if err := receiver.Get(key, &value); err != nil {
						return nil, err
					}
					return value, nil
				})
			}
			if value != nil {
				wapBookListSet(q, "total", &s.Total, parse(value))
			} else {
				count()
				if textEqual(read("stype", &s.SType), "") {
					receiver := wapBookListClassTotalCache(p)
					key := concatWAPGateText(t("bbsTotal"), read("siteid", &s.SiteID), read("classid", &s.ClassID))
					total := wapBookListAddress(q, "total", &s.Total)
					value := t(strconv.FormatInt(*total, 10))
					if receiver == nil {
						panic(wapBookListFailure{legacy.ErrCLRNullString})
					}
					wapBookListOp(q, "cache-total-add", "", []any{receiver, key, value}, func() (bool, error) {
						if receiver.Add == nil {
							return false, wapBookListPending("DataTempArray.Add")
						}
						return true, receiver.Add(key, value)
					})
				}
			}
		}
		if !textEqual(wapBookListRequest(q, "page"), "") {
			wapBookListSet(q, "CurrentPage", &s.CurrentPage, parse(wapBookListRequest(q, "page")))
		}
		page := wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		wapBookListOp(q, "func-check", "", []any{t("bbs"), page}, func() (bool, error) {
			if p.CheckFunction == nil {
				return false, wapBookListPending("CheckFunction")
			}
			return true, p.CheckFunction(t("bbs"), page)
		})
		total := wapBookListRead(q, "total", &s.Total)
		size, page = wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		page = wapBookListOp(q, "check-page", "", []any{total, size, page}, func() (int64, error) {
			if q.CheckCurrentPage == nil {
				return 0, wapBookListPending("CheckCurrpage")
			}
			return q.CheckCurrentPage(total, size, page)
		})
		wapBookListSet(q, "CurrentPage", &s.CurrentPage, page)
		size, page = wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
		wapBookListSet(q, "index", &s.Index, size*(page-1))
		link := concatWAPGateText(read("http_start", &s.HTTPStart), t("bbs/book_list.aspx?action=class&amp;siteid="), read("siteid", &s.SiteID),
			t("&amp;classid="), read("classid", &s.ClassID), t("&amp;getTotal="), t(strconv.FormatInt(wapBookListRead(q, "total", &s.Total), 10)),
			read("stypelink", &s.STypeLink), t("&amp;sid="), read("sid", &s.SID))
		wapBookListSet(q, "linkURL", &s.LinkURL, link)
		pageLink := func(stage string, fn func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)) legacy.Text {
			ver, lang := read("ver", &s.Ver), read("lang", &s.Lang)
			total := wapBookListRead(q, "total", &s.Total)
			size, page := wapBookListRead(q, "pageSize", &s.PageSize), wapBookListRead(q, "CurrentPage", &s.CurrentPage)
			link := read("linkURL", &s.LinkURL)
			return wapBookListOp(q, stage, "", []any{ver, lang, total, size, page, link}, func() (legacy.Text, error) {
				if fn == nil {
					return nil, wapBookListPending(stage)
				}
				return fn(ver, lang, total, size, page, link)
			})
		}
		wapBookListSet(q, "linkTOP", &s.LinkTOP, pageLink("page-top", q.LinkTOP))
		wapBookListSet(q, "linkURL", &s.LinkURL, pageLink("page-link", q.Link))
		if wapBookListRead(q, "CurrentPage", &s.CurrentPage) == 1 && textEqual(read("stype", &s.SType), "") {
			if !textEqual(wapBookListClassOpen(p), "1") {
				wapBookListClassTop(s, p, bbs)
			} else {
				wapBookListClassGetCache(s, p, true)
				if wapBookListRead(q, "listVoTop", &s.ListTop) == nil {
					wapBookListClassTop(s, p, bbs)
					wapBookListClassAddCache(s, p, true)
				}
			}
		}
		if !textEqual(wapBookListClassOpen(p), "1") {
			wapBookListClassNormal(s, p, bbs)
		} else {
			if wapBookListRead(q, "CurrentPage", &s.CurrentPage) < 30 && textEqual(read("stype", &s.SType), "") {
				wapBookListClassGetCache(s, p, false)
			}
			if wapBookListRead(q, "listVo", &s.List) == nil {
				wapBookListClassNormal(s, p, bbs)
				if wapBookListRead(q, "CurrentPage", &s.CurrentPage) < 30 && textEqual(read("stype", &s.SType), "") {
					wapBookListClassAddCache(s, p, false)
				}
			}
		}
		instance = read("a", &s.InstanceName)
		ad := wapBookListOp(q, "ad-new", "", []any{instance}, func() (any, error) {
			if q.NewAd == nil {
				return nil, wapBookListPending("sys_ad_show_BLL constructor")
			}
			return q.NewAd(instance)
		})
		where := concatWAPGateText(t(" and systype='bbs' and siteid="), read("siteid", &s.SiteID))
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
		http := read("http_start", &s.HTTPStart)
		query := wapBookListOp(q, "query", "", nil, func() (legacy.Text, error) {
			if q.Query == nil {
				return nil, wapBookListPending("GetUrlQueryString")
			}
			return q.Query()
		})
		name := wapBookListClassText(s, q, "classname")
		visit := concatWAPGateText(t("\u6b63\u5728\u6d4f\u89c8:<a href=\""), http, query, t("&amp;sid=[sid]\">"), name, t("</a>"))
		wapBookListOp(q, "visit", "", []any{visit}, func() (bool, error) {
			if q.Visit == nil {
				return false, wapBookListPending("VisiteCount")
			}
			return true, q.Visit(visit)
		})
	}()
	return nil
}
