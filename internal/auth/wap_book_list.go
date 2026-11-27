package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

// List and model references belong to the derived page; base Load and every
// forum action retain the same complete PageWap frame.
type WAPBBSList struct {
	Rows          []*WAPBBSModel
	referenceData map[*WAPBBSModel]*WAPReferenceBookListData
}

type WAPBookListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, LinkTOP, Condition legacy.Text
	SType, STypeName, ERROR, STypeLink, Type, Key     legacy.Text
	DownLink                                          legacy.Text
	List, ListTop                                     *WAPBBSList
	HTML                                              *legacy.Text
	Ad                                                *WAPAdShowModel
	KK, Index, Total, PageSize, CurrentPage           int64
}

var ErrWAPBookListPending = errors.New("original Book_List dependency is pending")

func wapBookListPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookListPending, name)
}

func wapBookListUnfinished(err error, classify func(error) bool) bool {
	for _, pending := range []error{ErrWAPBookListPending, ErrWAPLoadBodyPending, ErrWAPRequestValuePending, ErrWAPCounterMapperPending, ErrWAPAdShowDatasetPending, ErrWAPCheckFunctionPending, ErrWAPSmallTypeNamePending} {
		if errors.Is(err, pending) {
			return true
		}
	}
	return classify != nil && classify(err)
}

func NewWAPBookListState(instance func() (legacy.Text, error)) (*WAPBookListState, error) {
	s, err := newWAPBookListState(instance, nil)
	if err != nil {
		return nil, err
	}
	return s, nil
}

type wapBookListConstructorHooks struct {
	BeforeConfig func(*WAPBookListState) error
	Store        func(*WAPBookListState, string, any) error
	Base         func(*WAPBookListState) (*WAPLoadBodyState, error)
}

// Private hooks preserve original constructor-store boundaries for replay.
// Production initializes the real shared base frame with nil hooks.
func newWAPBookListState(instance func() (legacy.Text, error), hooks *wapBookListConstructorHooks) (*WAPBookListState, error) {
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	if hooks != nil && hooks.BeforeConfig != nil {
		if err := hooks.BeforeConfig(s); err != nil {
			return s, err
		}
	}
	if instance == nil {
		return s, wapBookListPending("GetAppString(InstanceName)")
	}
	a, err := instance()
	if err != nil {
		return s, err
	}
	store := func(name string, value any, assign func()) error {
		assign()
		if hooks != nil && hooks.Store != nil {
			return hooks.Store(s, name, value)
		}
		return nil
	}
	if err := store("a", a, func() { s.InstanceName = a }); err != nil {
		return s, err
	}
	empty := legacy.TextFromString("")
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"linkTOP", &s.LinkTOP},
		{"condition", &s.Condition}, {"stype", &s.SType}, {"stypename", &s.STypeName},
		{"ERROR", &s.ERROR}, {"stypelink", &s.STypeLink}, {"type", &s.Type}, {"key", &s.Key},
	} {
		if err := store(field.name, empty, func() { *field.out = empty }); err != nil {
			return s, err
		}
	}
	for _, field := range []struct {
		name string
		out  **WAPBBSList
	}{{"listVo", &s.List}, {"listVoTop", &s.ListTop}} {
		if err := store(field.name, (*WAPBBSList)(nil), func() { *field.out = nil }); err != nil {
			return s, err
		}
	}
	html := make(legacy.Text, 0, 16)
	if err := store("strhtml", &html, func() { s.HTML = &html }); err != nil {
		return s, err
	}
	ad := NewWAPAdShowModel()
	if err := store("adVo", ad, func() { s.Ad = ad }); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name  string
		out   *int64
		value int64
	}{
		{"kk", &s.KK, 1}, {"index", &s.Index, 0}, {"total", &s.Total, 0},
		{"pageSize", &s.PageSize, 10}, {"CurrentPage", &s.CurrentPage, 1},
	} {
		if err := store(field.name, field.value, func() { *field.out = field.value }); err != nil {
			return s, err
		}
	}
	if err := store("downLink", empty, func() { s.DownLink = empty }); err != nil {
		return s, err
	}
	if hooks != nil && hooks.Base != nil {
		base, err := hooks.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

// Observe is a replay boundary, not an alternative implementation. The event
// is appended before the operation and completed on that same reference.
type WAPBookListEvent struct {
	Stage, Name string
	Args        []any
	Value       any
	Completed   bool
}

type WAPBookListNewSteps struct {
	Model            WAPBodyUserSteps
	ClassText        func(*WAPClassModel, string) (legacy.Text, error)
	ClassNumber      func(*WAPClassModel, string) (int64, error)
	ObserveSet       func(*WAPClassModel, string, any) error
	RequestValue     func(legacy.Text) (legacy.Text, error)
	NewBBS           func(legacy.Text) (any, error)
	Count            func(any, legacy.Text) (int32, error)
	GetList          func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error)
	CheckCurrentPage func(int64, int64, int64) (int64, error)
	LinkTOP, Link    func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	NewAd            func(legacy.Text) (any, error)
	AdModel          func(any, legacy.Text) (*WAPAdShowModel, error)
	Query            func() (legacy.Text, error)
	Visit            func(legacy.Text) error
	ExceptionString  func(error) (legacy.Text, error)
	IsPending        func(error) bool
	Observe          func(*WAPBookListEvent) error
}

type wapBookListFailure struct{ err error }

func wapBookListMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookListFailure{err})
	}
	return v
}

func wapBookListOp[T any](p WAPBookListNewSteps, stage, name string, args []any, action func() (T, error)) T {
	e := &WAPBookListEvent{Stage: stage, Name: name, Args: args}
	if p.Observe != nil {
		wapBookListMust(true, p.Observe(e))
	}
	v := wapBookListMust(action())
	e.Value, e.Completed = v, true
	return v
}

func wapBookListRead[T any](p WAPBookListNewSteps, name string, field *T) T {
	return wapBookListOp(p, "field-get", name, nil, func() (T, error) { return *field, nil })
}

func wapBookListSet[T any](p WAPBookListNewSteps, name string, field *T, value T) {
	wapBookListOp(p, "field-set", name, []any{value}, func() (T, error) { *field = value; return value, nil })
}

func wapBookListClassText(s *WAPBookListState, p WAPBookListNewSteps, name string) legacy.Text {
	model := wapBookListRead(p, "classVo", &s.Class)
	return wapBookListGetClassText(model, p, name)
}

func wapBookListGetClassText(model *WAPClassModel, p WAPBookListNewSteps, name string) legacy.Text {
	if model == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	return wapBookListOp(p, "model-get", name, []any{model}, func() (legacy.Text, error) {
		get := p.ClassText
		if get == nil {
			get = func(model *WAPClassModel, property string) (legacy.Text, error) {
				if property == "smallimg" {
					return model.SmallImg, nil
				}
				return wapIndexClassText(model, property)
			}
		}
		return get(model, name)
	})
}

func wapBookListSetClass(s *WAPBookListState, p WAPBookListNewSteps, name string, value any) {
	wapBookListSetClassModel(wapBookListRead(p, "classVo", &s.Class), p, name, value)
}

func wapBookListSetClassModel(model *WAPClassModel, p WAPBookListNewSteps, name string, value any) {
	if model == nil {
		panic(wapBookListFailure{legacy.ErrCLRNullString})
	}
	wapBookListOp(p, "model-set", name, []any{model, value}, func() (any, error) {
		if p.ObserveSet != nil {
			if err := p.ObserveSet(model, name, value); err != nil {
				return nil, err
			}
		}
		switch name {
		case "classid":
			model.ClassID = value.(int64)
		case "classname":
			model.Name = value.(legacy.Text)
		case "position":
			model.Position = value.(legacy.Text)
		case "siteimg":
			model.SiteImg = value.(legacy.Text)
		case "introduce":
			model.Introduce = value.(legacy.Text)
		case "sitedowntip":
			model.DownTip = value.(legacy.Text)
		default:
			return nil, wapBookListPending("class setter " + name)
		}
		return value, nil
	})
}

func wapBookListInt32(p WAPBookListNewSteps, v int64) int64 {
	return wapBookListOp(p, "convert-int32", "", []any{v}, func() (int64, error) {
		if v < -2147483648 || v > 2147483647 {
			return 0, legacy.ErrCLROverflow
		}
		return int64(int32(v)), nil
	})
}

func wapBookListRequest(p WAPBookListNewSteps, name string) legacy.Text {
	return wapBookListOp(p, "request", name, nil, func() (legacy.Text, error) {
		if p.RequestValue == nil {
			return nil, wapBookListPending("GetRequestValue")
		}
		return p.RequestValue(legacy.TextFromString(name))
	})
}

const wapBookListNewFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"

// Root/non-root preparations are outside the original catch. Only failures
// within the original try become ERROR; list/ad/earlier fields stay assigned.
// This does not render or register an incomplete forum HTTP route.
func ShowWAPBookListNew(s *WAPBookListState, p WAPBookListNewSteps) (err error) {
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
	t, read := legacy.TextFromString, func(name string, field *legacy.Text) legacy.Text {
		return wapBookListRead(p, name, field)
	}
	if textEqual(read("classid", &s.ClassID), "0") {
		wapBookListSet(p, "condition", &s.Condition, concatWAPGateText(t(" ischeck=0 and userid="), read("siteid", &s.SiteID)))
		wapBookListSetClass(s, p, "classid", int64(0))
		wapBookListSetClass(s, p, "position", t("left"))
		wapBookListSetClass(s, p, "classname", t("\u6240\u6709\u6700\u65b0\u8d34\u5b50"))
		wapBookListSetClass(s, p, "siteimg", t("NetImages/no.gif"))
		wapBookListSetClass(s, p, "introduce", t(""))
	} else {
		model := wapBookListRead(p, "classVo", &s.Class)
		name := concatWAPGateText(wapBookListClassText(s, p, "classname"), t(".\u6700\u65b0\u8d34\u5b50"))
		wapBookListSetClassModel(model, p, "classname", name)
		condition := concatWAPGateText(t(" userid="), read("siteid", &s.SiteID),
			t(" and   book_classid in (select classid from [class] where childid="), read("classid", &s.ClassID),
			t(" union select '"), read("classid", &s.ClassID), t("') "))
		wapBookListSet(p, "condition", &s.Condition, condition)
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				f, ok := caught.(wapBookListFailure)
				if !ok {
					panic(caught)
				}
				if wapBookListUnfinished(f.err, p.IsPending) {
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
				n, e := legacy.ParseCLRInt64ZhCN(v)
				if e != nil {
					return 0, e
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
		link := concatWAPGateText(read("http_start", &s.HTTPStart), t("bbs/book_list.aspx?action=new&amp;siteid="), read("siteid", &s.SiteID),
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
		where, fields, order := read("condition", &s.Condition), t(wapBookListNewFields), t("id")
		total = wapBookListRead(p, "total", &s.Total)
		if wapNullModelReference(bbs) {
			panic(wapBookListFailure{legacy.ErrCLRNullString})
		}
		list := wapBookListOp(p, "bbs-list", "", []any{bbs, size, page, where, fields, order, total, int32(1)}, func() (*WAPBBSList, error) {
			if p.GetList == nil {
				return nil, wapBookListPending("GetListVo")
			}
			return p.GetList(bbs, size, page, where, fields, order, total, 1)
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
		visit := concatWAPGateText(t("\u6b63\u5728\u6d4f\u89c8\u6700\u65b0:<a href=\""), http, query, t("&amp;sid=[sid]\">"), name, t("</a>"))
		wapBookListOp(p, "visit", "", []any{visit}, func() (bool, error) {
			if p.Visit == nil {
				return false, wapBookListPending("VisiteCount")
			}
			return true, p.Visit(visit)
		})
	}()
	return nil
}
