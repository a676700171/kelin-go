package auth

import (
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/legacy"
)

type WAPLinkListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition, ERROR, DownLink legacy.Text
	Models                                                             []*WAPLinkModel
	HTML                                                               *legacy.Text
	Ad                                                                 *WAPAdShowModel
	KK, Index, Total, PageSize, CurrentPage                            int64
}

func NewWAPLinkListState(instance legacy.Text) *WAPLinkListState {
	x := legacy.TextFromString
	html := legacy.Text{}
	return &WAPLinkListState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		Action: x(""), LinkURL: x(""), LinkTOP: x(""), Condition: x(""), ERROR: x(""), DownLink: x(""),
		HTML: &html, Ad: NewWAPAdShowModel(), KK: 1, PageSize: 10, CurrentPage: 1}
}

type WAPLinkListPageEvent struct {
	Stage string
	Args  []any
	Value any
}

type WAPLinkListPageSteps struct {
	RequestValue    func(legacy.Text) (legacy.Text, error)
	ArrayPart       func(legacy.Text, uint16, int) (legacy.Text, error)
	Trim            func(legacy.Text) (legacy.Text, error)
	SiteNumber      func(any, string) (int64, error)
	NewLink         func(legacy.Text) (any, error)
	Count           func(any, legacy.Text) (int32, error)
	ListVo          func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPLinkModel, error)
	NewAd           func(legacy.Text) (any, error)
	AdModel         func(any, legacy.Text) (*WAPAdShowModel, error)
	ParseInt64      func(legacy.Text) (int64, error)
	ParseInt32      func(legacy.Text) (int32, error)
	ConvertInt32    func(int64) (int32, error)
	Int64Text       func(int64) (legacy.Text, error)
	CheckFunction   func(legacy.Text, int64) error
	CheckCurrent    func(int64, int64, int64) (int64, error)
	PageTOP         func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	PageLink        func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	UrlEncode       func(legacy.Text) (legacy.Text, error)
	IsNumeric       func(legacy.Text) (bool, error)
	ExceptionString func(error) (legacy.Text, error)
	ErrorToString   func(legacy.Text) (legacy.Text, error)
	IsPending       func(error) bool
	IsTerminal      func(error) bool
	Observe         func(*WAPLinkListPageEvent) error
	AfterStore      func(*WAPLinkListState, string, any) error
}

func ParseWAPLinkListInt32(v legacy.Text) (int32, error) {
	n, err := legacy.ParseCLRInt64ZhCN(v)
	if err != nil {
		return 0, err
	}
	return ConvertWAPLinkListInt32(n)
}

func ConvertWAPLinkListInt32(v int64) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(v), nil
}

// getArryString catches only its own Split/index failures.
func WAPLinkListArrayPart(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
	if v == nil || index < 0 {
		return legacy.Text{}, nil
	}
	parts := wapPaginationSplit(v, delimiter)
	if index >= len(parts) {
		return legacy.Text{}, nil
	}
	return parts[index], nil
}

// Only ASCII edge whitespace is qualified here. Unicode whitespace at an
// edge needs a captured Framework Trim profile, never Go's unicode.IsSpace.
func TrimWAPLinkListText(v legacy.Text) (legacy.Text, error) {
	if v == nil {
		return nil, legacy.ErrCLRNullString
	}
	space := func(c uint16) bool { return c == 32 || c >= 9 && c <= 13 }
	start, end := 0, len(v)
	for start < end && space(v[start]) {
		start++
	}
	for end > start && space(v[end-1]) {
		end--
	}
	uncertain := func(c uint16) bool {
		return c == 0x85 || c == 0xa0 || c == 0x1680 || c == 0x180e || c >= 0x2000 && c <= 0x200b || c == 0x2028 || c == 0x2029 || c == 0x202f || c == 0x205f || c == 0x3000 || c == 0xfeff
	}
	if start < end && (uncertain(v[start]) || uncertain(v[end-1])) {
		return nil, fmt.Errorf("%w: List Unicode edge Trim profile", ErrWAPLinkPending)
	}
	return v[start:end], nil
}

func wapLinkPageOp[T any](p WAPLinkListPageSteps, stage string, args []any, action func() (T, error)) T {
	if p.Observe != nil {
		wapBookActionMust(true, p.Observe(&WAPLinkListPageEvent{Stage: stage, Args: args}))
	}
	return wapBookActionMust(action())
}

func wapLinkPageStore(s *WAPLinkListState, p WAPLinkListPageSteps, name string, value any, assign func()) {
	assign()
	if p.AfterStore != nil {
		wapBookActionMust(true, p.AfterStore(s, name, value))
	}
}

func LoadWAPLinkList(s *WAPLinkListState, base WAPHomepageSteps, p WAPLinkListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkListPage(s, p)
}

func wapLinkPageRequest(p WAPLinkListPageSteps, name string) legacy.Text {
	return wapLinkPageOp(p, "request", []any{name}, func() (legacy.Text, error) {
		wapLinkNeed(p.RequestValue != nil, "List GetRequestValue("+name+")")
		return p.RequestValue(legacy.TextFromString(name))
	})
}

// Page_Load has no local catch. Unknown actions keep their original field.
func LoadWAPLinkListPage(s *WAPLinkListState, p WAPLinkListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	action := wapLinkPageRequest(p, "action")
	wapLinkPageStore(s, p, "action", action, func() { s.Action = action })
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	part := func(index int) legacy.Text {
		return wapLinkPageOp(p, "array-part", []any{s.Class.SmallImg, index}, func() (legacy.Text, error) {
			wapLinkNeed(p.ArrayPart != nil, "List getArryString")
			return p.ArrayPart(s.Class.SmallImg, '|', index)
		})
	}
	down := part(6)
	down = wapLinkPageOp(p, "trim-down", []any{down}, func() (legacy.Text, error) {
		wapLinkNeed(p.Trim != nil, "List downLink.Trim")
		return p.Trim(down)
	})
	wapLinkPageStore(s, p, "downLink", down, func() { s.DownLink = down })
	if textEqual(wapLinkPageRequest(p, "go"), "first") {
		action = part(4)
		wapLinkPageStore(s, p, "action", action, func() { s.Action = action })
	}
	if textEqual(s.ClassID, "0") {
		x := legacy.TextFromString("")
		wapLinkPageStore(s, p, "class.introduce", x, func() { s.Class.Introduce = x })
		wapLinkPageStore(s, p, "class.sitedowntip", x, func() { s.Class.DownTip = x })
	}
	mode := "class"
	for _, name := range []string{"new", "hot", "class", "smalltype", "search", "back", "good", "checking"} {
		if textEqual(action, name) {
			mode = name
			break
		}
	}
	return ShowWAPLinkListAction(s, mode, p)
}

func ShowWAPLinkListAction(s *WAPLinkListState, mode string, p WAPLinkListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	setCondition := func(v legacy.Text) { wapLinkPageStore(s, p, "condition", v, func() { s.Condition = v }) }
	visible := func() legacy.Text { return cat(x(" ishidden=0 and userid="), s.SiteID) }
	base := func() legacy.Text {
		if mode == "checking" {
			return cat(x(" userid="), s.SiteID)
		}
		return visible()
	}
	child := func() legacy.Text {
		return cat(x(" and   book_classid in (select classid from [class] where childid="), s.ClassID, x(" union select '"), s.ClassID, x("') "))
	}
	var key, kind legacy.Text
	if mode == "class" {
		setCondition(cat(visible(), x(" and book_classid="), s.ClassID))
	} else {
		if mode == "search" {
			key = wapLinkPageRequest(p, "key")
			kind = wapLinkPageRequest(p, "type")
			if key == nil {
				return legacy.ErrCLRNullString
			}
			key = key.Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
		}
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		suffix, title := "", ""
		switch mode {
		case "new":
			suffix, title = ".\u6700\u65b0\u5185\u5bb9", "\u6240\u6709\u6700\u65b0\u5185\u5bb9"
		case "hot":
			suffix, title = ".\u6700\u70ed\u5185\u5bb9", "\u6240\u6709\u6700\u70ed\u5185\u5bb9"
		case "smalltype":
			suffix, title = ".\u652f\u6301\u7387\u6392\u884c", "\u6240\u6709\u6392\u884c"
		case "back":
			suffix, title = ".\u94fe\u5165\u6392\u884c", "\u6240\u6709\u94fe\u5165\u6392\u884c"
		case "good":
			suffix, title = ".\u63a8\u8350", "\u6240\u6709\u63a8\u8350"
		case "checking":
			suffix, title = ".\u5ba1\u6838\u4e2d", "\u6240\u6709\u5ba1\u6838\u4e2d"
		case "search":
			suffix, title = ":", "\u67e5\u8be2\u5185\u5bb9:"
		default:
			return fmt.Errorf("%w: List action producer %s", ErrWAPLinkPending, mode)
		}
		if !textEqual(s.ClassID, "0") {
			name := cat(s.Class.Name, x(suffix))
			if mode == "search" {
				name = cat(name, key)
			}
			wapLinkPageStore(s, p, "class.classname", name, func() { s.Class.Name = name })
			setCondition(cat(base(), child()))
		} else {
			setCondition(base())
			wapLinkPageStore(s, p, "class.classid", int64(0), func() { s.Class.ClassID = 0 })
			wapLinkPageStore(s, p, "class.position", x("left"), func() { s.Class.Position = x("left") })
			name := x(title)
			if mode == "search" {
				name = cat(name, key)
			}
			wapLinkPageStore(s, p, "class.classname", name, func() { s.Class.Name = name })
			wapLinkPageStore(s, p, "class.siteimg", x("NetImages/no.gif"), func() { s.Class.SiteImg = x("NetImages/no.gif") })
		}
		if mode == "good" {
			setCondition(cat(s.Condition, x(" and book_good=1 ")))
		}
		if mode == "checking" {
			setCondition(cat(s.Condition, x(" and ishidden=1 ")))
		}
		if mode == "search" {
			trimmed := wapLinkPageOp(p, "trim-key", []any{key}, func() (legacy.Text, error) {
				wapLinkNeed(p.Trim != nil, "List key.Trim")
				return p.Trim(key)
			})
			if !textEqual(trimmed, "") {
				switch {
				case textEqual(kind, "title"):
					setCondition(cat(s.Condition, x(" and book_title like '%"), key, x("%' ")))
				case textEqual(kind, "author"):
					setCondition(cat(s.Condition, x(" and book_author like '%"), key, x("%' ")))
				case textEqual(kind, "days"):
					numeric := wapLinkPageOp(p, "is-numeric", []any{key}, func() (bool, error) {
						wapLinkNeed(p.IsNumeric != nil, "List IsNumeric")
						return p.IsNumeric(key)
					})
					if !numeric {
						key = x("0")
					}
					setCondition(cat(s.Condition, x(" and  (DATEDIFF(dd, book_date, GETDATE()) < "), key, x(") ")))
				}
			}
		}
	}
	return runWAPLinkListQuery(s, mode, kind, key, p)
}

// Only pageSize through adVo is inside each original show* catch.
func runWAPLinkListQuery(s *WAPLinkListState, mode string, kind, key legacy.Text, p WAPLinkListPageSteps) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(wapBookActionFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
		if err == nil || errors.Is(err, ErrWAPLinkPending) || (p.IsPending != nil && p.IsPending(err)) || (p.IsTerminal != nil && p.IsTerminal(err)) {
			return
		}
		if p.ExceptionString == nil || p.ErrorToString == nil {
			err = fmt.Errorf("%w: List Exception.ToString/ErrorToString: %w", ErrWAPLinkPending, err)
			return
		}
		raw, e := p.ExceptionString(err)
		if e != nil {
			err = e
			return
		}
		text, e := p.ErrorToString(raw)
		if e != nil {
			err = e
			return
		}
		s.ERROR, err = text, nil
		if p.AfterStore != nil {
			err = p.AfterStore(s, "ERROR", text)
		}
	}()
	x, cat := legacy.TextFromString, concatWAPGateText
	convert := func(v int64) int64 {
		return int64(wapLinkPageOp(p, "convert-int32", []any{v}, func() (int32, error) {
			wapLinkNeed(p.ConvertInt32 != nil, "List Convert.ToInt32")
			return p.ConvertInt32(v)
		}))
	}
	var size int64
	if mode == "class" {
		if s.Class == nil {
			return legacy.ErrCLRNullString
		}
		if s.Class.IsModel >= 1 {
			size = s.Class.IsModel
		} else {
			size = wapLinkPageOp(p, "site-page-size", nil, func() (int64, error) {
				if wapNullModelReference(s.Site) {
					return 0, legacy.ErrCLRNullString
				}
				wapLinkNeed(p.SiteNumber != nil, "List site page size")
				return p.SiteNumber(s.Site, "MaxPerPage_Default")
			})
		}
	} else {
		size = wapLinkPageOp(p, "site-page-size", nil, func() (int64, error) {
			if wapNullModelReference(s.Site) {
				return 0, legacy.ErrCLRNullString
			}
			wapLinkNeed(p.SiteNumber != nil, "List site page size")
			return p.SiteNumber(s.Site, "MaxPerPage_Default")
		})
		size = convert(size)
	}
	wapLinkPageStore(s, p, "pageSize", size, func() { s.PageSize = size })
	owner := wapLinkPageOp(p, "new-link", []any{s.InstanceName}, func() (any, error) {
		wapLinkNeed(p.NewLink != nil, "List new link BLL")
		return p.NewLink(s.InstanceName)
	})
	var total int64
	if !textEqual(wapLinkPageRequest(p, "getTotal"), "") {
		raw := wapLinkPageRequest(p, "getTotal")
		total = wapLinkPageOp(p, "parse-total", []any{raw}, func() (int64, error) { wapLinkNeed(p.ParseInt64 != nil, "List long.Parse"); return p.ParseInt64(raw) })
	} else {
		total = int64(wapLinkPageOp(p, "count", []any{owner, s.Condition}, func() (int32, error) {
			if wapNullModelReference(owner) {
				return 0, legacy.ErrCLRNullString
			}
			wapLinkNeed(p.Count != nil, "List GetListCount")
			return p.Count(owner, s.Condition)
		}))
	}
	wapLinkPageStore(s, p, "total", total, func() { s.Total = total })
	if !textEqual(wapLinkPageRequest(p, "page"), "") {
		raw := wapLinkPageRequest(p, "page")
		page := wapLinkPageOp(p, "parse-page", []any{raw, mode}, func() (int64, error) {
			if mode == "hot" || mode == "search" {
				wapLinkNeed(p.ParseInt32 != nil, "List int.Parse(page)")
				v, e := p.ParseInt32(raw)
				return int64(v), e
			}
			wapLinkNeed(p.ParseInt64 != nil, "List long.Parse(page)")
			return p.ParseInt64(raw)
		})
		wapLinkPageStore(s, p, "CurrentPage", page, func() { s.CurrentPage = page })
	}
	if mode == "class" {
		wapLinkPageOp(p, "check-function", []any{x("lin"), s.CurrentPage}, func() (bool, error) {
			wapLinkNeed(p.CheckFunction != nil, "List CheckFunction(lin)")
			return true, p.CheckFunction(x("lin"), s.CurrentPage)
		})
	}
	clampTotal := s.Total
	if mode == "class" || mode == "hot" || mode == "search" {
		clampTotal = convert(clampTotal)
	}
	page := wapLinkPageOp(p, "check-current", []any{clampTotal, s.PageSize, s.CurrentPage}, func() (int64, error) {
		wapLinkNeed(p.CheckCurrent != nil, "List CheckCurrpage")
		return p.CheckCurrent(clampTotal, s.PageSize, s.CurrentPage)
	})
	wapLinkPageStore(s, p, "CurrentPage", page, func() { s.CurrentPage = page })
	index := s.PageSize * (s.CurrentPage - 1)
	wapLinkPageStore(s, p, "index", index, func() { s.Index = index })
	urlAction, order := mode, "id"
	switch mode {
	case "class":
		order = "book_top desc,last_time"
	case "hot":
		order = "book_click"
	case "smalltype":
		order = "smalltype"
	case "back":
		urlAction, order = "new", "book_re"
	case "good", "checking":
		urlAction = "new"
	}
	url := cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?action="+urlAction+"&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID)
	if mode == "search" {
		encoded := wapLinkPageOp(p, "url-encode", []any{key}, func() (legacy.Text, error) {
			wapLinkNeed(p.UrlEncode != nil, "List HttpUtility.UrlEncode")
			return p.UrlEncode(key)
		})
		url = cat(url, x("&amp;type="), kind, x("&amp;key="), encoded)
	}
	number := wapLinkPageOp(p, "total-text", []any{s.Total}, func() (legacy.Text, error) {
		wapLinkNeed(p.Int64Text != nil, "List Int64.ToString")
		return p.Int64Text(s.Total)
	})
	url = cat(url, x("&amp;getTotal="), number, x("&amp;sid="), s.SID)
	wapLinkPageStore(s, p, "linkURL", url, func() { s.LinkURL = url })
	top := wapLinkPageOp(p, "page-top", []any{url}, func() (legacy.Text, error) {
		wapLinkNeed(p.PageTOP != nil, "List GetPageLinkShowTOP")
		return p.PageTOP(s.Ver, s.Lang, s.Total, s.PageSize, s.CurrentPage, s.LinkURL)
	})
	wapLinkPageStore(s, p, "linkTOP", top, func() { s.LinkTOP = top })
	pagerTotal := s.Total
	if mode != "class" {
		pagerTotal = convert(pagerTotal)
	}
	links := wapLinkPageOp(p, "page-link", []any{pagerTotal, url}, func() (legacy.Text, error) {
		wapLinkNeed(p.PageLink != nil, "List GetPageLink")
		return p.PageLink(s.Ver, s.Lang, pagerTotal, s.PageSize, s.CurrentPage, s.LinkURL)
	})
	wapLinkPageStore(s, p, "linkURL", links, func() { s.LinkURL = links })
	models := wapLinkPageOp(p, "list-vo", []any{owner, s.PageSize, s.CurrentPage, s.Condition, order, s.Total}, func() ([]*WAPLinkModel, error) {
		if wapNullModelReference(owner) {
			return nil, legacy.ErrCLRNullString
		}
		wapLinkNeed(p.ListVo != nil, "List GetListVo")
		return p.ListVo(owner, s.PageSize, s.CurrentPage, s.Condition, x("*"), x(order), s.Total, 1)
	})
	wapLinkPageStore(s, p, "listVo", models, func() { s.Models = models })
	adOwner := wapLinkPageOp(p, "new-ad", []any{s.InstanceName}, func() (any, error) { wapLinkNeed(p.NewAd != nil, "List new ad BLL"); return p.NewAd(s.InstanceName) })
	adWhere := cat(x(" and systype='link' and siteid="), s.SiteID)
	ad := wapLinkPageOp(p, "ad-model", []any{adOwner, adWhere}, func() (*WAPAdShowModel, error) {
		if wapNullModelReference(adOwner) {
			return nil, legacy.ErrCLRNullString
		}
		wapLinkNeed(p.AdModel != nil, "List ad GetModelBySQL")
		return p.AdModel(adOwner, adWhere)
	})
	wapLinkPageStore(s, p, "adVo", ad, func() { s.Ad = ad })
	return nil
}
