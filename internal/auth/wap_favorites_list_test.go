package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func favoritesListFixture(t *testing.T) (*WAPFavoritesListState, WAPFavoritesListPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPFavoritesListState(x("saved-instance"))
	s.SiteID, s.UserID, s.ClassID, s.SID = x("1000"), x("42"), x("9"), x("original-sid")
	s.HTTPStart, s.Ver, s.Lang = x("http://local/"), x("2"), x("cn")
	s.Site = &struct{ name string }{"site"}
	s.FavoriteTypeID = x("0")
	trace := []string{}
	details, subjects := &struct{ name string }{"details"}, &struct{ name string }{"subjects"}
	p := WAPFavoritesListPageSteps{WAPMyFavoritesPageSteps: WAPMyFavoritesPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			trace = append(trace, "request:"+name.String())
			return x(""), nil
		},
		QueryValue: func(legacy.Text) (legacy.Text, error) { trace = append(trace, "query"); return nil, nil },
		FormValue:  func(legacy.Text) (legacy.Text, error) { trace = append(trace, "form"); return x(""), nil },
		URLDecode:  func(v legacy.Text) (legacy.Text, error) { trace = append(trace, "decode:"+v.String()); return v, nil },
		URLtoWAP:   func(v legacy.Text) (legacy.Text, error) { trace = append(trace, "towap:"+v.String()); return v, nil },
		IsLogin: func(user, back legacy.Text) error {
			trace = append(trace, "login:"+user.String()+":"+back.String())
			return nil
		},
		NewDetails: func(instance legacy.Text) (any, error) {
			trace = append(trace, "new-details:"+instance.String())
			return details, nil
		},
		NewSubjects: func(instance legacy.Text) (any, error) {
			trace = append(trace, "new-subjects:"+instance.String())
			return subjects, nil
		},
		DetailList: func(owner any, q WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) {
			trace = append(trace, "details")
			want := WAPFavoritesListQuery{PageSize: s.PageSize, PageIndex: s.CurrentPage,
				TotalCount: s.Total, OrderType: 1, Where: s.Condition, Fields: x("*"), OrderField: x("id")}
			if owner != details || !reflect.DeepEqual(q, want) {
				t.Fatalf("saved owner or original detail query differs: %#v", q)
			}
			return []*WAPFavoriteDetail{{ID: 71}}, nil
		},
		ExceptionText: func(err error) (legacy.Text, error) {
			trace = append(trace, "exception:"+err.Error())
			return x("raw source exception"), nil
		},
		ErrorToString: func(legacy.Text) (legacy.Text, error) {
			t.Fatal("FavList must not call ErrorToString")
			return nil, nil
		},
	}}
	p.SiteNumber = func(owner any, field string) (int64, error) {
		trace = append(trace, "size")
		if owner != s.Site || field != "MaxPerPage_Default" {
			t.Fatal("wrong site property")
		}
		return 10, nil
	}
	p.Count = func(owner any, condition legacy.Text) (int32, error) {
		trace = append(trace, "count")
		if owner != details || !reflect.DeepEqual(condition, s.Condition) {
			t.Fatal("count lost its saved receiver or original condition")
		}
		return 23, nil
	}
	p.CheckCurrentPage = func(total, size, current int64) (int64, error) {
		trace = append(trace, fmt.Sprintf("check:%d:%d:%d", total, size, current))
		return current, nil
	}
	p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		trace = append(trace, "encode:"+v.String())
		return x("encoded{" + v.String() + "}"), nil
	}
	p.PageLinkTOP = func(ver, lang legacy.Text, total, size, page int64, link legacy.Text) (legacy.Text, error) {
		trace = append(trace, "top")
		if ver.String() != "2" || lang.String() != "cn" || total != s.Total || size != s.PageSize || page != s.CurrentPage || !reflect.DeepEqual(link, s.LinkURL) {
			t.Fatal("original top pager arguments differ")
		}
		return x("top-pager"), nil
	}
	p.PageLink = func(ver, lang legacy.Text, total, size, page int64, link legacy.Text) (legacy.Text, error) {
		trace = append(trace, "pager")
		if ver.String() != "2" || lang.String() != "cn" || total != s.Total || size != s.PageSize || page != s.CurrentPage || !reflect.DeepEqual(link, s.LinkURL) {
			t.Fatal("original lower pager arguments differ")
		}
		return x("lower-pager"), nil
	}
	p.Subject = func(owner any, id int64) (*WAPFavoriteSubject, error) {
		trace = append(trace, fmt.Sprintf("subject:%d", id))
		if owner != subjects {
			t.Fatal("subject lookup lost the saved receiver")
		}
		return &WAPFavoriteSubject{ID: id}, nil
	}
	return s, p, &trace
}

func TestWAPFavoritesListOriginalLoadAndPager(t *testing.T) {
	s, p, trace := favoritesListFixture(t)
	wantURL := "http://local/bbs/favlist.aspx?action=class&amp;siteid=1000&amp;classid=9&amp;favtypeid=0&amp;key=encoded{}&amp;backurl=encoded{myfile.aspx?siteid=1000}&amp;getTotal=23&amp;sid=original-sid"
	top := p.PageLinkTOP
	p.PageLinkTOP = func(ver, lang legacy.Text, total, size, page int64, link legacy.Text) (legacy.Text, error) {
		if link.String() != wantURL {
			t.Fatalf("source URL was modernized or reordered: %q", link.String())
		}
		return top(ver, lang, total, size, page, link)
	}
	if err := LoadWAPFavoritesListPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "query", "form", "decode:myfile.aspx?siteid=1000", "towap:myfile.aspx?siteid=1000",
		"request:favtypeid", "login:42:myfile.aspx?siteid=1000", "request:key", "size", "new-details:saved-instance",
		"request:getTotal", "count", "request:page", "check:23:10:1", "encode:", "encode:myfile.aspx?siteid=1000", "top", "pager", "details"}
	if !reflect.DeepEqual(*trace, want) || s.Total != 23 || s.Index != 0 || s.List[0].ID != 71 || s.Book != nil || s.LinkURL.String() != "lower-pager" || s.LinkTOP.String() != "top-pager" {
		t.Fatalf("original load order/state differs: %v", *trace)
	}
}

func TestWAPFavoritesListSuppliedValuesAreReadTwice(t *testing.T) {
	s, p, trace := favoritesListFixture(t)
	x := legacy.TextFromString
	reads := map[string]int{}
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		key := name.String()
		reads[key]++
		*trace = append(*trace, "request:"+key)
		switch key {
		case "getTotal":
			return x([]string{"not parsed", " +42 "}[reads[key]-1]), nil
		case "page":
			return x([]string{"not parsed", "3"}[reads[key]-1]), nil
		}
		return x(""), nil
	}
	p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("supplied total must bypass count"); return 0, nil }
	p.CheckCurrentPage = func(total, size, page int64) (int64, error) {
		if total != 42 || size != 10 || page != 3 {
			t.Fatalf("did not parse second getter values: %d/%d/%d", total, size, page)
		}
		return 2, nil
	}
	if err := ShowWAPFavoritesList(s, p); err != nil || s.Total != 42 || s.CurrentPage != 2 || s.Index != 10 || reads["getTotal"] != 2 || reads["page"] != 2 {
		t.Fatalf("getter/count/paging semantics differ: %v, %v", err, reads)
	}
}

func TestWAPFavoritesListFiltersKeepRawKeyAndCategoryLookupOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ category, key, suffix string }{
		{"0", " \t\r\n", ""},
		{"7", "  raw_%'  ", " and favtypeid = 7 and title like '%  raw_%'  %'"},
		{"00", "", " and favtypeid = 00"},
	} {
		t.Run(tc.category, func(t *testing.T) {
			s, p, trace := favoritesListFixture(t)
			s.FavoriteTypeID = x(tc.category)
			original := p.RequestValue
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "key" {
					return x(tc.key), nil
				}
				return original(name)
			}
			if err := ShowWAPFavoritesList(s, p); err != nil || s.Condition.String() != " siteid = 1000 and userid=42"+tc.suffix {
				t.Fatalf("filter changed: %v, %q", err, s.Condition.String())
			}
			if tc.category == "0" {
				if s.Book != nil {
					t.Fatal("category zero queried a model")
				}
			} else if s.Book == nil || len(*trace) < 3 || !reflect.DeepEqual((*trace)[len(*trace)-3:], []string{"details", "new-subjects:saved-instance", "subject:" + fmt.Sprint(s.Book.ID)}) {
				t.Fatalf("subject lookup moved before detail list: %v", *trace)
			}
		})
	}
}

func TestWAPFavoritesListNullKeyIsOutsideCatch(t *testing.T) {
	s, p, trace := favoritesListFixture(t)
	s.FavoriteTypeID = nil
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	if err := ShowWAPFavoritesList(s, p); !errors.Is(err, legacy.ErrCLRNullString) || len(*trace) != 0 || s.ERROR.String() != "" || s.Condition.String() != " siteid = 1000 and userid=42 and favtypeid = " {
		t.Fatalf("null key incorrectly caught or null category normalized: %v, %v", err, *trace)
	}
}

func TestWAPFavoritesListLateInvalidCategoryPreservesDetails(t *testing.T) {
	for _, category := range []legacy.Text{nil, legacy.TextFromString(""), legacy.TextFromString("bad"), legacy.TextFromString("9223372036854775808")} {
		t.Run(fmt.Sprintf("%#v", category), func(t *testing.T) {
			s, p, trace := favoritesListFixture(t)
			s.FavoriteTypeID = category
			p.Subject = func(any, int64) (*WAPFavoriteSubject, error) {
				t.Fatal("invalid category reached lookup")
				return nil, nil
			}
			if err := ShowWAPFavoritesList(s, p); err != nil || s.List == nil || s.Book != nil || s.ERROR.String() != "raw source exception" || s.LinkURL.String() != "lower-pager" {
				t.Fatalf("partial state after late category parse differs: %v, %v", err, *trace)
			}
			if (*trace)[len(*trace)-2] != "new-subjects:saved-instance" {
				t.Fatal("category parse moved before subject construction")
			}
		})
	}
}

func TestWAPFavoritesListSizeBoundariesAndNoExtraClamp(t *testing.T) {
	for _, size := range []int64{-2147483649, -2147483648, -1, 0, 2147483647, 2147483648} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			s, p, trace := favoritesListFixture(t)
			p.SiteNumber = func(any, string) (int64, error) { return size, nil }
			if err := ShowWAPFavoritesList(s, p); err != nil {
				t.Fatal(err)
			}
			if size < -2147483648 || size > 2147483647 {
				if s.PageSize != 10 || s.ERROR.String() != "raw source exception" || len(*trace) != 2 {
					t.Fatalf("conversion failed too late: %v", *trace)
				}
			} else if s.PageSize != size || s.List == nil || s.ERROR.String() != "" {
				t.Fatal("added page-size clamp or rejection")
			}
		})
	}
}

func TestWAPFavoritesListTopPrecedesTotalInt32Conversion(t *testing.T) {
	for _, total := range []string{"2147483648", "-2147483649"} {
		t.Run(total, func(t *testing.T) {
			s, p, trace := favoritesListFixture(t)
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "getTotal" {
					return legacy.TextFromString(total), nil
				}
				return legacy.TextFromString(""), nil
			}
			p.PageLink = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
				t.Fatal("overflow reached lower pager")
				return nil, nil
			}
			if err := ShowWAPFavoritesList(s, p); err != nil || s.LinkTOP.String() != "top-pager" || s.List != nil || s.ERROR.String() != "raw source exception" || !strings.Contains(s.LinkURL.String(), "&amp;getTotal="+total+"&amp;sid=original-sid") {
				t.Fatalf("TOP or partial base URL lost on overflow: %v, %v", err, *trace)
			}
		})
	}
}

func TestWAPFavoritesListParseFailureAndAssignmentBoundary(t *testing.T) {
	for _, field := range []string{"getTotal", "page"} {
		for _, value := range []legacy.Text{nil, legacy.TextFromString("bad"), legacy.TextFromString("9223372036854775808")} {
			t.Run(field+fmt.Sprintf("%#v", value), func(t *testing.T) {
				s, p, trace := favoritesListFixture(t)
				s.Total, s.CurrentPage = 77, 9
				p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
					if name.String() == field {
						return value, nil
					}
					return legacy.TextFromString(""), nil
				}
				if err := ShowWAPFavoritesList(s, p); err != nil || s.ERROR.String() != "raw source exception" || s.CurrentPage != 9 || s.List != nil || s.LinkURL.String() != "" {
					t.Fatalf("bad parse did not stop: %v, %v", err, *trace)
				}
				wantTotal := int64(77)
				if field == "page" {
					wantTotal = 23
				}
				if s.Total != wantTotal {
					t.Fatal("assignment after failed parse or preceding count was lost")
				}
			})
		}
	}
}

func TestWAPFavoritesListFailuresRetainStateAndPending(t *testing.T) {
	failure := errors.New("source failure")
	for _, stage := range []string{"details", "subject", "pending", "missing", "formatter"} {
		t.Run(stage, func(t *testing.T) {
			s, p, _ := favoritesListFixture(t)
			s.FavoriteTypeID = legacy.TextFromString("7")
			prior := &WAPFavoriteSubject{ID: 91}
			s.Book = prior
			if stage == "details" {
				p.DetailList = func(any, WAPFavoritesListQuery) ([]*WAPFavoriteDetail, error) { return nil, failure }
			} else {
				p.Subject = func(any, int64) (*WAPFavoriteSubject, error) { return nil, failure }
			}
			if stage == "pending" {
				p.IsPending = func(err error) bool { return errors.Is(err, failure) }
			}
			if stage == "missing" {
				p.Subject = nil
			}
			if stage == "formatter" {
				p.ExceptionText = func(error) (legacy.Text, error) { return nil, failure }
			}
			err := ShowWAPFavoritesList(s, p)
			switch stage {
			case "pending", "formatter":
				if !errors.Is(err, failure) || s.ERROR.String() != "" {
					t.Fatalf("error disguised: %v", err)
				}
			case "missing":
				if !errors.Is(err, ErrWAPFavoritesPending) || s.ERROR.String() != "" {
					t.Fatalf("missing adapter disguised: %v", err)
				}
			default:
				if err != nil || s.ERROR.String() != "raw source exception" {
					t.Fatalf("catch differs: %v", err)
				}
			}
			if (s.List == nil) != (stage == "details") || s.Book != prior || s.LinkURL.String() != "lower-pager" {
				t.Fatal("already assigned page/list state lost")
			}
		})
	}
}

func TestWAPFavoritesListRawBackURLLoginAndExactDispatch(t *testing.T) {
	stop := errors.New("login ended response")
	for _, action := range []string{"godel", "GODEL", "class", ""} {
		t.Run(action, func(t *testing.T) {
			s, p, _ := favoritesListFixture(t)
			p.QueryValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(" "), nil }
			p.FormValue = func(legacy.Text) (legacy.Text, error) {
				t.Fatal("whitespace query fell through to form")
				return nil, nil
			}
			request := p.RequestValue
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "action" {
					return legacy.TextFromString(action), nil
				}
				return request(name)
			}
			if err := LoadWAPFavoritesListPage(s, p); err != nil || s.BackURL.String() != " " || (s.List == nil) != (action == "godel") {
				t.Fatalf("dispatch/raw backurl changed: %v", err)
			}
		})
	}
	s, p, trace := favoritesListFixture(t)
	p.IsLogin = func(legacy.Text, legacy.Text) error {
		if s.FavoriteTypeID.String() != "0" {
			t.Fatal("login ran before favtypeid default")
		}
		return stop
	}
	if err := LoadWAPFavoritesListPage(s, p); !errors.Is(err, stop) || s.List != nil || strings.Contains(strings.Join(*trace, ","), "request:key") {
		t.Fatalf("login did not stop: %v", err)
	}
}

func TestWAPFavoritesListNullModelsAndState(t *testing.T) {
	if err := LoadWAPFavoritesList(nil, WAPHomepageSteps{}, WAPFavoritesListPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, stage := range []string{"state", "base", "sid", "site", "details", "subjects"} {
		t.Run(stage, func(t *testing.T) {
			s, p, _ := favoritesListFixture(t)
			s.FavoriteTypeID = legacy.TextFromString("7")
			switch stage {
			case "state":
				s.WAPMyFavoritesState = nil
			case "base":
				s.WAPLoadBodyState = nil
			case "sid":
				s.SIDReadState = nil
			case "site":
				s.Site = (*struct{})(nil)
			case "details":
				p.NewDetails = func(legacy.Text) (any, error) { return (*struct{})(nil), nil }
			case "subjects":
				p.NewSubjects = func(legacy.Text) (any, error) { return (*struct{})(nil), nil }
			}
			err := ShowWAPFavoritesList(s, p)
			if stage == "state" || stage == "base" || stage == "sid" {
				if !errors.Is(err, legacy.ErrCLRNullString) {
					t.Fatalf("invalid state: %v", err)
				}
			} else if err != nil || s.ERROR.String() != "raw source exception" {
				t.Fatalf("null model catch: %v", err)
			}
		})
	}
}
