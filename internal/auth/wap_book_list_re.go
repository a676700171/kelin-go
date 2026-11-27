package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

const WAPBBSReListFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,suport,oppose,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney,book_img,MarkSixBetID,MarkSixWin"

// New layout fields belong to an explicit profile around the original page,
// not to its constructor or old list model/oracle.
type WAPBookListReState struct {
	*WAPBookListState
	ReList []*WAPBBSReModel
}

type WAPBookListReSteps struct {
	Common    WAPBookListNewSteps
	GetList   func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPBBSReModel, error)
	Rewrite   func() (legacy.Text, error)
	ArrayPart func(legacy.Text, uint16, int) (legacy.Text, error)
	PageLink  func(WAPLayoutPaginationInput) (legacy.Text, error)
}

func wapBookListReSafeNumber(p WAPBookListNewSteps, name string) int64 {
	value := wapBookListRequest(p, name)
	return wapBookListOp(p, "try-parse-int64", name, []any{value}, func() (int64, error) {
		n, err := legacy.ParseCLRInt64ZhCN(value)
		if err != nil && !errors.Is(err, legacy.ErrCLRInt64ArgumentNull) && !errors.Is(err, legacy.ErrCLRFormat) && !errors.Is(err, legacy.ErrCLROverflow) {
			return 0, err
		}
		if name == "page" {
			if err != nil || n < 1 {
				return 1, nil
			}
			return min(n, 1000), nil
		}
		if err != nil || n < 1 || n > 1000000 {
			return 0, nil
		}
		return n, nil
	})
}

// showRE from the permitted new package. The old base Load, authorization and
// RequestValue provider are supplied by the caller; this action replaces none
// of them. Missing migration dependencies still bypass the source catch.
func ShowWAPBookListRe(s *WAPBookListReState, steps WAPBookListReSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookListFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPBookListState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	p, t := steps.Common, legacy.TextFromString
	read := func(name string, value *legacy.Text) legacy.Text { return wapBookListRead(p, name, value) }
	if textEqual(read("classid", &s.ClassID), "0") {
		wapBookListSet(p, "condition", &s.Condition, concatWAPGateText(t(" ischeck=0 and userid="), read("siteid", &s.SiteID)))
		wapBookListSetClass(s.WAPBookListState, p, "classid", int64(0))
		wapBookListSetClass(s.WAPBookListState, p, "position", t("left"))
		wapBookListSetClass(s.WAPBookListState, p, "classname", t("\u6240\u6709\u56de\u590d\u6700\u706b\u5185\u5bb9"))
		wapBookListSetClass(s.WAPBookListState, p, "siteimg", t("NetImages/no.gif"))
		wapBookListSetClass(s.WAPBookListState, p, "introduce", t(""))
	} else {
		model := wapBookListRead(p, "classVo", &s.Class)
		name := concatWAPGateText(wapBookListClassText(s.WAPBookListState, p, "classname"), t(".\u56de\u590d\u6700\u706b\u5185\u5bb9"))
		wapBookListSetClassModel(model, p, "classname", name)
		where := concatWAPGateText(t("  ischeck=0 and userid="), read("siteid", &s.SiteID),
			t(" and   book_classid in (select classid from [class] where childid="), read("classid", &s.ClassID),
			t(" union select "), read("classid", &s.ClassID), t(") "))
		wapBookListSet(p, "condition", &s.Condition, where)
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookListFailure)
				if !ok || errors.Is(f.err, ErrWAPLayoutPaginationPending) || wapBookListUnfinished(f.err, p.IsPending) {
					panic(caught)
				}
				wapBookListSet(p, "ERROR", &s.ERROR, t("Operation failed."))
			}
		}()
		site := wapBookListRead(p, "siteVo", &s.Site)
		if wapNullModelReference(site) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		max := wapBookListOp(p, "model-get", "MaxPerPage_Default", []any{site}, func() (int64, error) {
			if p.Model.UserNumber == nil {
				return 0, wapBookListPending("site getter")
			}
			return p.Model.UserNumber(site, "MaxPerPage_Default")
		})
		if max < 1 {
			max = 10
		} else if max > 100 {
			max = 100
		}
		wapBookListSet(p, "pageSize", &s.PageSize, max)
		instance := read("a", &s.InstanceName)
		bbs := wapBookListOp(p, "bbs-new", "", []any{instance}, func() (any, error) {
			if p.NewBBS == nil {
				return nil, wapBookListPending("reply-list BLL constructor")
			}
			return p.NewBBS(instance)
		})
		wapBookListSet(p, "total", &s.Total, wapBookListReSafeNumber(p, "getTotal"))
		if wapBookListRead(p, "total", &s.Total) == 0 {
			where := read("condition", &s.Condition)
			if wapNullModelReference(bbs) {
				panic(wapBookListFailure{legacy.ErrCLRNullString})
			}
			total := wapBookListOp(p, "bbs-count", "", []any{bbs, where}, func() (int32, error) {
				if p.Count == nil {
					return 0, wapBookListPending("reply-list GetListCount")
				}
				return p.Count(bbs, where)
			})
			wapBookListSet(p, "total", &s.Total, int64(total))
		}
		wapBookListSet(p, "CurrentPage", &s.CurrentPage, wapBookListReSafeNumber(p, "page"))
		total, size, page := wapBookListRead(p, "total", &s.Total), wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		page = wapBookListOp(p, "check-page", "", []any{total, size, page}, func() (int64, error) {
			if p.CheckCurrentPage == nil {
				return 0, wapBookListPending("CheckCurrpage")
			}
			return p.CheckCurrentPage(total, size, page)
		})
		wapBookListSet(p, "CurrentPage", &s.CurrentPage, page)
		size, page = wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		wapBookListSet(p, "index", &s.Index, size*(page-1))
		link := concatWAPGateText(read("http_start", &s.HTTPStart), t("bbs/book_list.aspx?action=re&amp;siteid="), read("siteid", &s.SiteID),
			t("&amp;classid="), read("classid", &s.ClassID), t("&amp;getTotal="), t(strconv.FormatInt(wapBookListRead(p, "total", &s.Total), 10)))
		wapBookListSet(p, "linkURL", &s.LinkURL, link)
		rewrite := wapBookListOp(p, "rewrite", "", nil, func() (legacy.Text, error) {
			if steps.Rewrite == nil {
				return nil, wapBookListPending("ISAPI_Rewrite3_Open")
			}
			return steps.Rewrite()
		})
		var htmlURL legacy.Text
		if textEqual(rewrite, "1") {
			htmlURL = concatWAPGateText(read("http_start", &s.HTTPStart), t("bbslist-"), read("classid", &s.ClassID), t("-[lpage].html?action=re&amp;getTotal="),
				t(strconv.FormatInt(wapBookListRead(p, "total", &s.Total), 10)), read("stypelink", &s.STypeLink))
		}
		version, language := read("ver", &s.Ver), read("lang", &s.Lang)
		total = wapBookListRead(p, "total", &s.Total)
		if !textEqual(rewrite, "1") {
			total = wapBookListInt32(p, total)
		}
		size, page = wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		url := read("linkURL", &s.LinkURL)
		setting := wapBookListClassText(s.WAPBookListState, p, "smallimg")
		style := wapBookListOp(p, "array-part", "smallimg", []any{setting, uint16('|'), 40}, func() (legacy.Text, error) {
			if steps.ArrayPart != nil {
				return steps.ArrayPart(setting, '|', 40)
			}
			return BasePageArrayPart(setting, '|', 40), nil
		})
		input := WAPLayoutPaginationInput{Version: version, Language: language, Total: total, PageSize: size, CurrentPage: page, URL: url, Style: style, HTMLURL: htmlURL, Rewrite: textEqual(rewrite, "1")}
		link = wapBookListOp(p, "layout-page-link", "", []any{input}, func() (legacy.Text, error) {
			if steps.PageLink == nil {
				return nil, wapBookListPending("layout pagination")
			}
			return steps.PageLink(input)
		})
		wapBookListSet(p, "linkURL", &s.LinkURL, link)
		size, page = wapBookListRead(p, "pageSize", &s.PageSize), wapBookListRead(p, "CurrentPage", &s.CurrentPage)
		where, fields := read("condition", &s.Condition), t(WAPBBSReListFields)
		total = wapBookListRead(p, "total", &s.Total)
		if wapNullModelReference(bbs) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		list := wapBookListOp(p, "bbs-list", "", []any{bbs, size, page, where, fields, t("book_re"), total, int32(1)}, func() ([]*WAPBBSReModel, error) {
			if steps.GetList == nil {
				return nil, wapBookListPending("reply-list GetListVo")
			}
			return steps.GetList(bbs, size, page, where, fields, t("book_re"), total, 1)
		})
		wapBookListSet(p, "listVo", &s.ReList, list)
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
		name := wapBookListClassText(s.WAPBookListState, p, "classname")
		visit := concatWAPGateText(t("\u6d4f\u89c8:<a href=\""), http, query, t("\">"), name, t("</a>"))
		wapBookListOp(p, "visit", "", []any{visit}, func() (bool, error) {
			if p.Visit == nil {
				return false, wapBookListPending("VisiteCount")
			}
			return true, p.Visit(visit)
		})
	}()
	return nil
}
