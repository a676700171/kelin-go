package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type albumBookListFixture struct {
	s             *WAPAlbumBookListState
	p             WAPAlbumBookListPageSteps
	request       map[string]legacy.Text
	log           []string
	size, count   int64
	gate, rewrite string
	query         WAPMyAlbumQuery
	pagination    WAPLayoutPaginationInput
}

func newAlbumBookListFixture(t *testing.T, reference bool) *albumBookListFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &albumBookListFixture{s: NewWAPAlbumBookListState(x("saved")), request: map[string]legacy.Text{}, size: 10, count: 21}
	f.s.SiteID, f.s.ClassID, f.s.UserID = x("1000"), x("886"), x("42")
	f.s.HTTPStart, f.s.SID, f.s.Ver, f.s.Lang = x("http://local/"), x("session"), x("2"), x("0")
	f.s.Class, f.s.Site = &WAPClassModel{Name: x("Photos"), Introduce: x("intro"), DownTip: x("down"), ClassID: 886}, struct{}{}
	f.p = WAPAlbumBookListPageSteps{ReferenceTemplate: reference,
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			f.log = append(f.log, "request:"+k.String())
			if v, ok := f.request[k.String()]; ok {
				return v, nil
			}
			return x(""), nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.log = append(f.log, "numeric:"+v.String())
			if reference {
				return WAPAlbumListReferenceIsNumeric(v)
			}
			return legacy.CLRIsNumericZhCN(v)
		},
		URLEncode: func(v legacy.Text) (legacy.Text, error) { f.log = append(f.log, "encode:"+v.String()); return v, nil },
		Query:     func() (legacy.Text, error) { f.log = append(f.log, "query"); return x("original-query"), nil },
		SiteText: func(_ any, k string) (legacy.Text, error) {
			if k != "Version" {
				t.Fatal(k)
			}
			f.log = append(f.log, "version")
			return x("version"), nil
		},
		SiteDefault: func(v legacy.Text, n int32) (legacy.Text, error) {
			if v.String() != "version" || n != 60 {
				t.Fatal(v, n)
			}
			f.log = append(f.log, "site-default")
			return x(f.gate), nil
		},
		IsLogin: func(user, query legacy.Text) error {
			if user.String() != "42" || query.String() != "original-query" {
				t.Fatal(user, query)
			}
			f.log = append(f.log, "login")
			return nil
		},
		SiteNumber: func(_ any, k string) (int64, error) {
			if k != "MaxPerPage_Default" {
				t.Fatal(k)
			}
			f.log = append(f.log, "size")
			return f.size, nil
		},
		NewClasses: func(v legacy.Text) (any, error) { f.log = append(f.log, "new-classes"); return "classes", nil },
		ClassPath: func(owner any, id int64, path legacy.Text) ([]*WAPClassModel, error) {
			if owner != "classes" || id != 1000 || path.String() != "album/index.aspx" {
				t.Fatal(owner, id, path)
			}
			f.log = append(f.log, "class-path")
			return []*WAPClassModel{{ClassID: 886}}, nil
		},
		NewPhotos: func(v legacy.Text) (any, error) {
			if v.String() != "saved" {
				t.Fatal(v)
			}
			f.log = append(f.log, "new-photos")
			return "photos", nil
		},
		Count: func(owner any, where legacy.Text) (int32, error) {
			if owner != "photos" || !slices.Equal(where, f.s.Condition) {
				t.Fatal(owner, where)
			}
			f.log = append(f.log, "count")
			return int32(f.count), nil
		},
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			f.log = append(f.log, "check")
			return WAPCheckCurrentPage(total, size, page)
		},
		PageLink: func(_, _ legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			f.log = append(f.log, "page-link")
			f.pagination = WAPLayoutPaginationInput{URL: url, Total: total, PageSize: size, CurrentPage: page}
			return url, nil
		},
		Rewrite: func() (legacy.Text, error) { f.log = append(f.log, "rewrite"); return x(f.rewrite), nil },
		LayoutPageLink: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
			f.log = append(f.log, "layout-link")
			f.pagination = in
			return in.URL, nil
		},
		List: func(owner any, q WAPMyAlbumQuery) ([]*WAPAlbumBook, error) {
			if owner != "photos" {
				t.Fatal(owner)
			}
			f.log = append(f.log, "list")
			f.query = q
			return []*WAPAlbumBook{{ID: 3}}, nil
		},
		NewAds: func(v legacy.Text) (any, error) {
			if v.String() != "saved" {
				t.Fatal(v)
			}
			f.log = append(f.log, "new-ads")
			return "ads", nil
		},
		AdModel: func(owner any, where legacy.Text) (*WAPAdShowModel, error) {
			if owner != "ads" || where.String() != " and systype='album' and siteid="+f.s.SiteID.String() {
				t.Fatal(owner, where)
			}
			f.log = append(f.log, "ad")
			return &WAPAdShowModel{ID: 8}, nil
		},
		ExceptionText: func(err error) (legacy.Text, error) { f.log = append(f.log, "exception"); return x("captured"), nil },
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.log = append(f.log, "error-to-string")
			return x("formatted:" + v.String()), nil
		},
	}
	return f
}

func TestWAPAlbumBookListConstructorAndFourActions(t *testing.T) {
	x := legacy.TextFromString
	initial := NewWAPAlbumBookListState(nil)
	if initial.List != nil || initial.ClassList == nil || len(initial.ClassList) != 0 || initial.Ad == nil || initial.HTML == nil || *initial.HTML == nil || initial.KK != 1 || initial.PageSize != 10 || initial.CurrentPage != 1 || initial.Total != 0 || initial.Index != 0 || initial.Action == nil {
		t.Fatal(initial)
	}
	for _, ref := range []bool{false, true} {
		for _, class := range []string{"0", "886"} {
			for _, action := range []string{"class", "new", "hot", "search", "UNKNOWN"} {
				t.Run(fmt.Sprintf("ref%t/class%s/%s", ref, class, action), func(t *testing.T) {
					f := newAlbumBookListFixture(t, ref)
					f.s.ClassID = x(class)
					f.request["action"] = x(action)
					if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
						t.Fatal(err)
					}
					effective := action
					if action == "UNKNOWN" {
						effective = "class"
					}
					want := "ischeck=0 and ishidden=0 and userid=1000"
					if effective == "class" {
						if class != "0" {
							want += " and book_classid=886"
						}
					} else {
						want = "ischeck=0 and ishidden=0 and  userid=1000"
						if class != "0" {
							tail := "'886'"
							if ref {
								tail = "886"
							}
							want += " and   book_classid in (select classid from [class] where childid=886 union select " + tail + ") "
						}
					}
					if f.s.Condition.String() != want || f.s.Action.String() != action || f.query.Where.String() != want || f.query.Fields.String() != "*" || f.query.OrderType != 1 || f.query.ReferenceTemplate != ref {
						t.Fatal(f.s.Condition, f.query)
					}
					order := "id"
					if effective == "hot" {
						order = "book_click"
					}
					if f.query.OrderField.String() != order {
						t.Fatal(f.query)
					}
					if f.s.List[0].ID != 3 || f.s.Ad.ID != 8 || f.s.Total != 21 || f.s.PageSize != 10 || f.s.CurrentPage != 1 {
						t.Fatal(f.s)
					}
					if strings.Contains(f.s.LinkURL.String(), "sid=session") == ref || !strings.Contains(f.s.LinkURL.String(), "action="+effective) {
						t.Fatal(f.s.LinkURL)
					}
					if ref {
						if len(f.s.ClassList) != 0 || slices.Contains(f.log, "class-path") {
							t.Fatal(f.log)
						}
					} else if len(f.s.ClassList) != 1 || !slices.Contains(f.log, "class-path") {
						t.Fatal(f.log)
					}
					if class == "0" && (f.s.Class.Introduce.String() != "" || f.s.Class.DownTip.String() != "") {
						t.Fatal(f.s.Class)
					}
					if class != "0" && f.s.Class.Introduce.String() != "intro" {
						t.Fatal(f.s.Class)
					}
					if got := f.log[len(f.log)-3:]; !reflect.DeepEqual(got, []string{"list", "new-ads", "ad"}) {
						t.Fatal(f.log)
					}
				})
			}
		}
	}
}

func TestWAPAlbumBookListClassRequestOrder(t *testing.T) {
	for _, ref := range []bool{false, true} {
		f := newAlbumBookListFixture(t, ref)
		if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		want := []string{"request:action", "new-classes", "class-path", "size", "new-photos", "request:getTotal", "count", "request:page", "check", "page-link", "list", "new-ads", "ad"}
		if ref {
			want = []string{"request:action", "numeric:1000", "numeric:886", "size", "new-photos", "request:getTotal", "numeric:", "count", "request:page", "numeric:", "check", "rewrite", "layout-link", "list", "new-ads", "ad"}
		}
		if !reflect.DeepEqual(f.log, want) {
			t.Fatal(ref, f.log)
		}
	}
}

func TestWAPAlbumBookListSearchNormalizationAndGate(t *testing.T) {
	x := legacy.TextFromString
	for _, ref := range []bool{false, true} {
		for _, kind := range []string{"title", "author", "content", "invalid", "days"} {
			t.Run(fmt.Sprintf("ref%t/%s", ref, kind), func(t *testing.T) {
				f := newAlbumBookListFixture(t, ref)
				f.gate = "1"
				f.rewrite = "1"
				f.request["action"], f.request["type"], f.request["key"] = x("search"), x(kind), x("  [a]%_'  ")
				if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				key := "  [[]a][%][_]'  "
				if ref {
					key = "[[]a][%][_]''"
				}
				if f.s.Class.Name.String() != "Photos:"+key {
					t.Fatal(f.s.Class.Name)
				}
				if kind == "title" || kind == "author" {
					if !strings.Contains(f.s.Condition.String(), " and book_"+kind+" like '%"+key+"%' ") {
						t.Fatal(f.s.Condition)
					}
				} else if kind == "days" {
					if !strings.HasSuffix(f.s.Condition.String(), " and  (DATEDIFF(dd, book_date, GETDATE()) < 0) ") {
						t.Fatal(f.s.Condition)
					}
					key = "0"
				} else if strings.Contains(f.s.Condition.String(), " like ") {
					t.Fatal(f.s.Condition)
				}
				if ref && (kind == "content" || kind == "invalid") {
					kind = ""
				}
				if !strings.Contains(f.s.LinkURL.String(), "&amp;type="+kind+"&amp;key="+key) {
					t.Fatal(f.s.LinkURL)
				}
				if ref {
					if slices.Index(f.log, "login") < 0 || slices.Index(f.log, "login") > slices.Index(f.log, "request:key") || f.pagination.HTMLURL.String() != "http://local/albumlist-886-[lpage].html?action=search&amp;getTotal=21&amp;type="+kind+"&amp;key="+key {
						t.Fatal(f.log, f.pagination)
					}
				} else if slices.Contains(f.log, "site-default") {
					t.Fatal(f.log)
				}
			})
		}
	}
	f := newAlbumBookListFixture(t, true)
	f.request["action"], f.request["type"] = x("search"), x("title")
	f.request["key"] = append(x(strings.Repeat("a", 49)), 0xd83d, 0xde00)
	if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.Class.Name[len(f.s.Class.Name)-1] != 0xd83d || len(f.s.Class.Name) != len("Photos:")+50 {
		t.Fatal(f.s.Class.Name)
	}
}

func TestWAPAlbumBookListNumericAndPaginationProfiles(t *testing.T) {
	x := legacy.TextFromString
	for _, ref := range []bool{false, true} {
		for _, tc := range []struct {
			name, total, page                   string
			size, wantTotal, wantPage, wantSize int64
			failure                             bool
		}{
			{"bounds", "1000001", "1001", 10, 1000000, 1000, 10, false},
			{"size", "21", "1", 1000, 21, 1, 100, false},
			{"badtotal", "abc", "1", 10, 21, 1, 10, false},
			{"negative", "-0", "-2", 10, 21, 1, 10, false},
			{"pageoverflow", "21", "2147483648", 10, 21, 3, 10, false},
		} {
			t.Run(fmt.Sprintf("ref%t/%s", ref, tc.name), func(t *testing.T) {
				f := newAlbumBookListFixture(t, ref)
				f.size = tc.size
				f.request["getTotal"], f.request["page"] = x(tc.total), x(tc.page)
				if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
					t.Fatal(err)
				}
				if !ref {
					switch tc.name {
					case "bounds":
						tc.wantTotal, tc.wantPage = 1000001, 1001
					case "size":
						tc.wantSize = 1000
					case "negative":
						tc.wantTotal, tc.wantPage = 0, 1
					case "badtotal", "pageoverflow":
						tc.failure = true
					}
				}
				if tc.failure {
					if f.s.ERROR.String() != "formatted:captured" || slices.Contains(f.log, "list") {
						t.Fatal(f.s.ERROR, f.log)
					}
					return
				}
				if f.s.Total != tc.wantTotal || f.s.CurrentPage != tc.wantPage || f.s.PageSize != tc.wantSize || f.s.Index != tc.wantSize*(tc.wantPage-1) {
					t.Fatal(f.s.Total, f.s.CurrentPage, f.s.PageSize, f.s.Index, f.log)
				}
				if tc.name == "bounds" && slices.Contains(f.log, "count") {
					t.Fatal(f.log)
				}
			})
		}
	}
	for _, action := range []string{"class", "new", "hot", "search"} {
		f := newAlbumBookListFixture(t, false)
		f.request["action"], f.request["getTotal"] = x(action), x("2147483648")
		if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		if (f.s.ERROR.String() != "") == (action != "new") {
			t.Fatal(action, f.s.ERROR)
		}
	}
}

func TestWAPAlbumBookListPageSizeClassOverride(t *testing.T) {
	x := legacy.TextFromString
	for _, ref := range []bool{false, true} {
		for _, action := range []string{"class", "new", "hot", "search"} {
			f := newAlbumBookListFixture(t, ref)
			f.s.Class.IsModel = 22
			f.request["action"] = x(action)
			if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := int64(10)
			if action == "class" {
				want = 22
			}
			if f.s.PageSize != want || (action == "class" && slices.Contains(f.log, "size")) {
				t.Fatal(action, f.s.PageSize, f.log)
			}
		}
	}
}

func TestWAPAlbumBookListSecondReadAndSiteNormalization(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookListFixture(t, true)
	original := f.p.RequestValue
	reads := map[string]int{}
	f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		if k.String() == "getTotal" || k.String() == "page" {
			reads[k.String()]++
			if reads[k.String()] == 1 {
				return x("12"), nil
			}
			return x("not numeric"), nil
		}
		return original(k)
	}
	if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.Total != 0 || f.s.CurrentPage != 1 || reads["getTotal"] != 2 || reads["page"] != 2 || slices.Contains(f.log, "count") {
		t.Fatal(f.s, reads)
	}
	f = newAlbumBookListFixture(t, true)
	f.s.SiteID, f.s.ClassID = x("bad"), x("bad")
	if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.SiteID.String() != "0" || f.s.ClassID.String() != "0" || f.s.Class.Name.String() != "\u6240\u6709\u76f8\u7247" || f.s.Condition.String() != "ischeck=0 and ishidden=0 and userid=0" {
		t.Fatal(f.s)
	}
}

func TestWAPAlbumBookListCatchAndRedirectBoundaries(t *testing.T) {
	x := legacy.TextFromString
	boom := errors.New("probe")
	for _, ref := range []bool{false, true} {
		for _, stage := range []string{"new-photos", "count", "list", "new-ads", "ad", "format", "pending"} {
			t.Run(fmt.Sprintf("ref%t/%s", ref, stage), func(t *testing.T) {
				f := newAlbumBookListFixture(t, ref)
				switch stage {
				case "new-photos":
					f.p.NewPhotos = func(legacy.Text) (any, error) { return nil, boom }
				case "count":
					f.p.Count = func(any, legacy.Text) (int32, error) { return 0, boom }
				case "list":
					f.p.List = func(any, WAPMyAlbumQuery) ([]*WAPAlbumBook, error) { return nil, boom }
				case "new-ads":
					f.p.NewAds = func(legacy.Text) (any, error) { return nil, boom }
				case "ad":
					f.p.AdModel = func(any, legacy.Text) (*WAPAdShowModel, error) { return nil, boom }
				case "format":
					f.p.Count = func(any, legacy.Text) (int32, error) { return 0, boom }
					f.p.ExceptionText = func(error) (legacy.Text, error) { return nil, boom }
				case "pending":
					f.p.List = nil
				}
				err := LoadWAPAlbumBookListPage(f.s, f.p)
				if stage == "format" {
					if !errors.Is(err, boom) {
						t.Fatal(err)
					}
					return
				}
				if stage == "pending" {
					if !errors.Is(err, ErrWAPAlbumBookListPending) || slices.Contains(f.log, "exception") {
						t.Fatal(err, f.log)
					}
					return
				}
				if err != nil || f.s.ERROR.String() != "formatted:captured" || !reflect.DeepEqual(f.log[len(f.log)-2:], []string{"exception", "error-to-string"}) {
					t.Fatal(err, f.log)
				}
				if stage == "new-ads" || stage == "ad" {
					if len(f.s.List) != 1 {
						t.Fatal("list mutation lost")
					}
				} else if f.s.List != nil {
					t.Fatal("list ran after error")
				}
			})
		}
	}
	f := newAlbumBookListFixture(t, true)
	f.gate = "1"
	f.request["action"] = x("search")
	f.p.IsLogin = func(legacy.Text, legacy.Text) error { return boom }
	if err := LoadWAPAlbumBookListPage(f.s, f.p); !errors.Is(err, boom) || slices.Contains(f.log, "request:key") || slices.Contains(f.log, "exception") {
		t.Fatal(err, f.log)
	}
	f = newAlbumBookListFixture(t, false)
	f.p.ClassPath = func(any, int64, legacy.Text) ([]*WAPClassModel, error) { return nil, boom }
	if err := LoadWAPAlbumBookListPage(f.s, f.p); !errors.Is(err, boom) || slices.Contains(f.log, "new-photos") || slices.Contains(f.log, "exception") {
		t.Fatal(err, f.log)
	}
}

func TestWAPAlbumBookListSearchURLAssignmentAndLateReads(t *testing.T) {
	x := legacy.TextFromString
	boom := errors.New("encode failure")
	for _, ref := range []bool{false, true} {
		f := newAlbumBookListFixture(t, ref)
		f.request["action"], f.request["type"], f.request["key"] = x("search"), x("title"), x("key")
		f.s.LinkURL = x("previous")
		f.p.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, boom }
		if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil || f.s.LinkURL.String() != "previous" || f.s.ERROR.String() != "formatted:captured" || slices.Contains(f.log, "list") {
			t.Fatal(err, f.s.LinkURL, f.log)
		}
		f = newAlbumBookListFixture(t, ref)
		f.request["action"], f.request["type"], f.request["key"] = x("search"), x("title"), x("key")
		f.rewrite = "1"
		encodes := 0
		f.p.URLEncode = func(legacy.Text) (legacy.Text, error) {
			encodes++
			if encodes == 1 {
				f.s.Total = 25
				f.s.SID = x("late-sid")
			} else {
				f.s.Ver = x("3")
				f.s.Total = 31
				f.s.PageSize = 12
				f.s.CurrentPage = 2
			}
			return x("encoded"), nil
		}
		if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.s.LinkURL.String(), "getTotal=25") {
			t.Fatal(f.s.LinkURL)
		}
		if ref {
			if encodes != 2 || f.pagination.Version.String() != "3" || f.pagination.Total != 31 || f.pagination.PageSize != 12 || f.pagination.CurrentPage != 2 || !strings.Contains(f.pagination.HTMLURL.String(), "getTotal=25") {
				t.Fatal(f.pagination, encodes)
			}
		} else if encodes != 1 || !strings.HasSuffix(f.s.LinkURL.String(), "sid=late-sid") {
			t.Fatal(f.s.LinkURL, encodes)
		}
	}
}

func TestWAPAlbumBookListLoginAndPageArgumentEvaluation(t *testing.T) {
	x := legacy.TextFromString
	f := newAlbumBookListFixture(t, true)
	f.gate = "1"
	f.request["action"] = x("search")
	f.p.Query = func() (legacy.Text, error) { f.s.UserID = x("changed"); return x("original-query"), nil }
	if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.log, "login") {
		t.Fatal(f.log)
	}
	f = newAlbumBookListFixture(t, true)
	f.s.CurrentPage = 2
	calls := 0
	old := f.p.RequestValue
	f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		if k.String() == "page" {
			calls++
			if calls == 1 {
				return x("5"), nil
			}
			f.s.CurrentPage = 9
			return x("bad"), nil
		}
		return old(k)
	}
	if err := LoadWAPAlbumBookListPage(f.s, f.p); err != nil || f.s.CurrentPage != 2 {
		t.Fatal(err, f.s.CurrentPage)
	}
}
