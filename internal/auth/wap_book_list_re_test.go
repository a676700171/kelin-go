package auth

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func bookListReFixture(t *testing.T) (*WAPBookListReState, WAPBookListReSteps) {
	t.Helper()
	s, common, _, _ := bookListPendingFixture(t)
	s.Ver, s.Lang, s.SID = legacy.TextFromString("2"), legacy.TextFromString("cn"), legacy.TextFromString("preserved-sid")
	common.CheckCurrentPage = WAPCheckCurrentPage
	common.LinkTOP = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
		t.Fatal("re invoked old top pagination")
		return nil, nil
	}
	common.Link = common.LinkTOP
	common.GetList = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
		t.Fatal("re invoked old list mapper")
		return nil, nil
	}
	common.ExceptionString = func(error) (legacy.Text, error) {
		t.Fatal("new fixed failure message invoked old exception formatting")
		return nil, nil
	}
	return &WAPBookListReState{WAPBookListState: s}, WAPBookListReSteps{
		Common: common,
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPBBSReModel, error) {
			return []*WAPBBSReModel{{WAPBBSModel: &WAPBBSModel{ID: 499}}}, nil
		},
		Rewrite:  func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		PageLink: func(WAPLayoutPaginationInput) (legacy.Text, error) { return legacy.TextFromString("pagination"), nil },
	}
}

func TestWAPBookListReSourceRootAndBranchFlow(t *testing.T) {
	for _, classID := range []string{"0", "879"} {
		for _, rewrite := range []string{"0", "1", " 1", "01"} {
			t.Run(classID+"/"+rewrite, func(t *testing.T) {
				s, p := bookListReFixture(t)
				oldList := s.List
				s.ClassID = legacy.TextFromString(classID)
				s.Class.Name = legacy.TextFromString("Forum")
				s.Class.SmallImg = legacy.TextFromString(strings.Repeat("|", 40) + "2|tail")
				s.STypeLink = legacy.TextFromString("&amp;stype=7")
				p.Rewrite = func() (legacy.Text, error) { return legacy.TextFromString(rewrite), nil }
				p.Common.RequestValue = func(name legacy.Text) (legacy.Text, error) {
					if name.String() == "page" {
						return legacy.TextFromString("2"), nil
					}
					return legacy.Text{}, nil
				}
				var flow []string
				p.Common.Observe = func(e *WAPBookListEvent) error {
					if slices.Contains([]string{"bbs-new", "bbs-count", "check-page", "rewrite", "layout-page-link", "bbs-list", "ad-new", "ad-query", "visit"}, e.Stage) {
						flow = append(flow, e.Stage)
					}
					if strings.HasPrefix(e.Stage, "cache-") || e.Stage == "func-check" || e.Stage == "bbs-top" {
						t.Fatal("re gained a class-only operation", e.Stage)
					}
					return nil
				}
				where, title := " ischeck=0 and userid=1000", "\u6240\u6709\u56de\u590d\u6700\u706b\u5185\u5bb9"
				if classID != "0" {
					where, title = "  ischeck=0 and userid=1000 and   book_classid in (select classid from [class] where childid=879 union select 879) ", "Forum.\u56de\u590d\u6700\u706b\u5185\u5bb9"
				}
				p.GetList = func(owner any, size, page int64, condition, fields, order legacy.Text, total int64, direction int32) ([]*WAPBBSReModel, error) {
					if owner == nil || size != 10 || page != 2 || total != 27 || direction != 1 || condition.String() != where || fields.String() != WAPBBSReListFields || order.String() != "book_re" {
						t.Fatal("new DAL arguments differ", size, page, condition, total)
					}
					return nil, nil
				}
				p.PageLink = func(input WAPLayoutPaginationInput) (legacy.Text, error) {
					wantURL := "http://site.test/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=" + classID + "&amp;getTotal=27"
					if input.Version.String() != "2" || input.Language.String() != "cn" || input.Total != 27 || input.PageSize != 10 || input.CurrentPage != 2 || input.URL.String() != wantURL || input.Style.String() != "2" || input.Rewrite != (rewrite == "1") {
						t.Fatal("new pagination arguments differ", input)
					}
					if rewrite == "1" && input.HTMLURL.String() != "http://site.test/bbslist-"+classID+"-[lpage].html?action=re&amp;getTotal=27&amp;stype=7" {
						t.Fatal(input.HTMLURL)
					}
					if rewrite != "1" && input.HTMLURL != nil {
						t.Fatal("nonliteral rewrite admitted", input)
					}
					return legacy.TextFromString("new pagination"), nil
				}
				p.Common.Visit = func(action legacy.Text) error {
					want := "\u6d4f\u89c8:<a href=\"http://site.test/bbs/book_list.aspx?action=new&siteid=1000\">" + title + "</a>"
					if action.String() != want {
						t.Fatal("source visit string or SID changed", action)
					}
					return nil
				}
				if err := ShowWAPBookListRe(s, p); err != nil || s.Condition.String() != where || s.Class.Name.String() != title || s.LinkURL.String() != "new pagination" || s.Index != 10 || s.List != oldList || !textEqual(s.ERROR, "untouched-error") {
					t.Fatal("source state or original profile changed", s, err)
				}
				if !slices.Equal(flow, []string{"bbs-new", "bbs-count", "check-page", "rewrite", "layout-page-link", "bbs-list", "ad-new", "ad-query", "visit"}) {
					t.Fatal(flow)
				}
			})
		}
	}
}

func TestWAPBookListReSourceSafeRequestNumbers(t *testing.T) {
	for _, test := range []struct {
		value       legacy.Text
		page, total int64
	}{
		{nil, 1, 0}, {legacy.Text{}, 1, 0}, {legacy.TextFromString("0"), 1, 0},
		{legacy.TextFromString("-1"), 1, 0}, {legacy.TextFromString("+1001"), 1000, 1001},
		{legacy.TextFromString("1000000"), 1000, 1000000}, {legacy.TextFromString("1000001"), 1000, 0},
		{legacy.TextFromString("9223372036854775808"), 1, 0}, {legacy.TextFromString("3 \x00\x00"), 3, 3},
		{legacy.TextFromString("3\x00 "), 1, 0}, {legacy.TextFromString("\u00a03"), 1, 0},
		{legacy.TextFromString("\uff13"), 1, 0}, {legacy.Text{0xd800, '3'}, 1, 0},
	} {
		for _, name := range []string{"page", "getTotal"} {
			calls := 0
			p := WAPBookListNewSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { calls++; return test.value, nil }}
			got := wapBookListReSafeNumber(p, name)
			want := test.page
			if name == "getTotal" {
				want = test.total
			}
			if got != want || calls != 1 {
				t.Fatal(name, test.value, got, want, calls)
			}
		}
	}
}

func TestWAPBookListReSourceSizeAndZeroPage(t *testing.T) {
	for _, size := range []int64{math.MinInt64, 0, 1, 100, 101, math.MaxInt64} {
		s, p := bookListReFixture(t)
		s.Site.(*WAPUserModel).MaxPerPageDefault = size
		p.Common.Count = func(any, legacy.Text) (int32, error) { return 0, nil }
		want := size
		if want < 1 {
			want = 10
		} else if want > 100 {
			want = 100
		}
		if err := ShowWAPBookListRe(s, p); err != nil || s.PageSize != want || s.CurrentPage != 0 || s.Index != -want {
			t.Fatal("zero total must retain original CheckCurrpage result", size, s.PageSize, s.CurrentPage, s.Index, err)
		}
	}
}

func TestWAPBookListReRetainsOriginalRequestProvider(t *testing.T) {
	for _, formPage := range []string{"", " ", "+1001"} {
		s, p := bookListReFixture(t)
		filters, numeric := 0, 0
		collection := func(form bool) func() (*WAPValueCollection, error) {
			return func() (*WAPValueCollection, error) {
				return &WAPValueCollection{Get: func(name legacy.Text) (legacy.Text, error) {
					if name.String() == "getTotal" {
						return legacy.TextFromString("1000000"), nil
					}
					if form {
						return legacy.TextFromString(formPage), nil
					}
					return legacy.TextFromString("3"), nil
				}}, nil
			}
		}
		provider := WAPRequestValueSteps{
			Request: func() (*WAPValueRequest, error) {
				return &WAPValueRequest{Form: collection(true), Query: collection(false)}, nil
			},
			Lower:   legacy.CLRLowerZhCN,
			Numeric: func(legacy.Text) (bool, error) { numeric++; return false, nil },
			ToHtm:   func(value legacy.Text) (legacy.Text, error) { filters++; return value, nil },
		}
		p.Common.RequestValue = func(name legacy.Text) (legacy.Text, error) { return ReadWAPRequestValue(name, provider) }
		p.Common.Count = func(any, legacy.Text) (int32, error) { t.Fatal("valid caller total must skip Count"); return 0, nil }
		if err := ShowWAPBookListRe(s, p); err != nil || filters != 2 || numeric != 0 || s.Total != 1000000 {
			t.Fatal("re bypassed form priority/filtering or added strong numeric validation", filters, numeric, err)
		}
		want := map[string]int64{"": 3, " ": 1, "+1001": 1000}[formPage]
		if s.CurrentPage != want || s.Index != 10*(want-1) {
			t.Fatal("empty Form must fall back, whitespace Form must win", formPage, s.CurrentPage)
		}
	}
}

func TestWAPBookListReSourceRequestFailureAndCatchBoundary(t *testing.T) {
	for _, name := range []string{"getTotal", "page", "NewBBS", "GetList", "PageLink", "Visit", "prelude"} {
		for _, pending := range []bool{false, true} {
			t.Run(name+"/"+map[bool]string{false: "ordinary", true: "pending"}[pending], func(t *testing.T) {
				s, p := bookListReFixture(t)
				failure := errors.New("controlled source failure")
				if pending {
					failure = ErrWAPRequestValuePending
				}
				switch name {
				case "getTotal", "page":
					p.Common.RequestValue = func(n legacy.Text) (legacy.Text, error) {
						if n.String() == name {
							return nil, failure
						}
						return legacy.Text{}, nil
					}
				case "NewBBS":
					p.Common.NewBBS = func(legacy.Text) (any, error) { return nil, failure }
				case "GetList":
					p.GetList = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPBBSReModel, error) {
						return nil, failure
					}
				case "PageLink":
					p.PageLink = func(WAPLayoutPaginationInput) (legacy.Text, error) { return nil, failure }
				case "Visit":
					p.Common.Visit = func(legacy.Text) error { return failure }
				case "prelude":
					p.Common.ObserveSet = func(*WAPClassModel, string, any) error { return failure }
				}
				err := ShowWAPBookListRe(s, p)
				if pending || name == "prelude" {
					if err != failure || !textEqual(s.ERROR, "untouched-error") {
						t.Fatal("unreached/source-external failure was swallowed", err, s.ERROR)
					}
				} else if err != nil || !textEqual(s.ERROR, "Operation failed.") {
					t.Fatal("source catch not retained", err, s.ERROR)
				}
				if name == "Visit" && (len(s.ReList) != 1 || s.ReList[0].ID != 499) {
					t.Fatal("later failure lost assigned list")
				}
			})
		}
	}
}

func TestWAPBookListReDispatchIsExplicitAndPreservesOuterChecks(t *testing.T) {
	s, p := bookListReFixture(t)
	p.Common.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("re"), nil }
	s.Class.SmallImg = legacy.TextFromString(strings.Repeat("|", 19) + "footer")
	var calls []string
	page := WAPBookListPageSteps{New: p.Common,
		IsManager: func(legacy.Text, legacy.Text) (bool, error) { calls = append(calls, "manager"); return true, nil },
		Class:     func(*WAPBookListState) error { calls = append(calls, "old class"); return nil },
	}
	if err := LoadWAPBookListPage(s.WAPBookListState, page); err != nil || !reflect.DeepEqual(calls, []string{"manager", "old class"}) {
		t.Fatal("unconfigured old dispatcher changed", calls, err)
	}
	calls = nil
	page.Re = func(current *WAPBookListState) error {
		if current != s.WAPBookListState {
			t.Fatal("outer frame copied")
		}
		calls = append(calls, "new re")
		return nil
	}
	if err := LoadWAPBookListPage(s.WAPBookListState, page); err != nil || !reflect.DeepEqual(calls, []string{"manager", "new re"}) || s.DownLink.String() != "footer" {
		t.Fatal("explicit action skipped outer checks/footer", calls, err)
	}
	stop := errors.New("closed column response end")
	s.Class.SmallImg = legacy.TextFromString("1")
	page.IsManager = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
	page.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
	page.Re = func(*WAPBookListState) error { t.Fatal("closed column dispatched"); return nil }
	if err := LoadWAPBookListPage(s.WAPBookListState, page); err != stop {
		t.Fatal("original permission/terminal boundary changed", err)
	}
}
