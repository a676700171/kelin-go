package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceFriendListFixture(t *testing.T, values map[string]string) (*WAPReferenceFriendListState, WAPReferenceFriendListPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPReferenceFriendListState(x("saved-instance"), x("10"))
	s.SiteID, s.UserID, s.ClassID, s.Ver, s.Lang, s.HTTPStart = x("1000"), x("23"), x("0"), x("2"), x("0"), x("http://local/")
	log := []string{}
	request := func(name legacy.Text) (legacy.Text, error) {
		log = append(log, name.String())
		return x(values[name.String()]), nil
	}
	identity := func(v legacy.Text) (legacy.Text, error) { return v, nil }
	p := WAPReferenceFriendListPageSteps{RequestValue: request, RawRequestValue: request, ToHtm: identity, URLDecode: identity, URLtoWAP: identity,
		StartsWith: func(v, prefix legacy.Text) (bool, error) { return strings.HasPrefix(v.String(), prefix.String()), nil },
		IndexOf:    func(v, value legacy.Text) (int, error) { return strings.Index(v.String(), value.String()), nil },
		IsLogin:    func(user, back legacy.Text) error { log = append(log, "login"); return nil },
		SiteNumber: func(any, string) (int64, error) { log = append(log, "size"); return 10, nil },
		NewFriends: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved-instance" {
				t.Fatal(instance)
			}
			log = append(log, "new")
			return &struct{}{}, nil
		},
		Count: func(_ any, where legacy.Text, incoming bool) (int64, error) {
			log = append(log, "count")
			return 22, nil
		},
		PageLinkTOP: func(_, _ legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			log = append(log, "top")
			return x("TOP"), nil
		},
		PageLink: func(_, _ legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			log = append(log, "pager")
			return x("PAGER"), nil
		},
		List: func(_ any, q WAPReferenceUserInfoListQuery, incoming bool) ([]*WAPReferenceFriendListItem, error) {
			log = append(log, "list")
			if q.Fields.String() != "*" || q.Order.String() != "id" || q.Direction != 1 {
				t.Fatal(q)
			}
			return nil, nil
		},
	}
	return s, p, &log
}

func TestWAPReferenceFriendListRawFormFirstAndEmptyFallback(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{nil, x(""), x(" "), x("form")} {
		queries := 0
		got, err := WAPReferenceFriendRawValue(x("backurl"), func(legacy.Text) (legacy.Text, error) { return value, nil }, func(legacy.Text) (legacy.Text, error) { queries++; return x("query"), nil })
		want := value.String()
		n := 0
		if len(value) == 0 {
			want = "query"
			n = 1
		}
		if err != nil || got.String() != want || queries != n {
			t.Fatal(value, got, err, queries)
		}
	}
	got, err := WAPReferenceFriendRawValue(x("key"), func(legacy.Text) (legacy.Text, error) { return nil, nil }, func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestWAPReferenceFriendListTypesAndSourceLimits(t *testing.T) {
	for _, raw := range []string{"", "0", "00", "+0", "-0", " 04 ", "1", "2", "5", "3", "6", "-1", "2147483648", "1.0", "1e0", "junk"} {
		for _, incoming := range []bool{false, true} {
			n, e := strconv.ParseInt(strings.TrimSpace(raw), 10, 32)
			valid := e == nil && (n == 0 || n == 1 || n == 2 || n == 5 || incoming && n == 4)
			got, ok := NormalizeWAPReferenceFriendType(legacy.TextFromString(raw), incoming)
			want := "0"
			if valid {
				want = strconv.FormatInt(n, 10)
			}
			if got.String() != want || ok != valid {
				t.Fatal(raw, incoming, got, ok)
			}
		}
	}
}

func TestWAPReferenceFriendListLifecycleOrderAndDefault(t *testing.T) {
	s, p, log := referenceFriendListFixture(t, map[string]string{"action": " ClAsS ", "friendtype": "04", "key": " +0029 "})
	p.Count = func(_ any, where legacy.Text, incoming bool) (int64, error) {
		*log = append(*log, "count")
		if !incoming || where.String() != "select count(id) as n from wap_friends_VIEW where  siteid= 1000 and frienduserid=23 and  userid = 29 " {
			t.Fatal(where, incoming)
		}
		return 22, nil
	}
	p.List = func(_ any, q WAPReferenceUserInfoListQuery, incoming bool) ([]*WAPReferenceFriendListItem, error) {
		*log = append(*log, "list")
		if !incoming || q.Page != 1 || q.Total != 22 || q.Size != 10 || q.Where.String() != s.Condition.String() {
			t.Fatal(q)
		}
		return nil, nil
	}
	if err := LoadWAPReferenceFriendListPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.Action.String() != "class" || s.FriendType.String() != "4" || s.Key.String() != "+0029" || s.BackURL.String() != "myfile.aspx?siteid=1000" || s.LinkTOP.String() != "TOP" || s.LinkURL.String() != "PAGER" {
		t.Fatal(s)
	}
	want := []string{"action", "backurl", "friendtype", "login", "key", "size", "new", "getTotal", "count", "page", "top", "pager", "list"}
	if !slices.Equal(*log, want) {
		t.Fatal(*log)
	}
}

func TestWAPReferenceFriendListQueryVariants(t *testing.T) {
	for _, kind := range []string{"0", "1", "2", "4", "5"} {
		for _, key := range []string{"", " +0009 ", "0", "-1", "junk", "9223372036854775808"} {
			s, p, _ := referenceFriendListFixture(t, map[string]string{"friendtype": kind, "key": key})
			if err := LoadWAPReferenceFriendListPage(s, p); err != nil {
				t.Fatal(err)
			}
			want := " siteid= 1000 and  userid=23 and friendtype=" + kind
			if kind == "4" {
				want = " siteid= 1000 and frienduserid=23"
			}
			if key == " +0009 " {
				if kind == "4" {
					want += " and  userid = 9 "
				} else {
					want += " and  frienduserid = 9 "
				}
			}
			if s.Condition.String() != want {
				t.Fatal(kind, key, s.Condition.String(), want)
			}
			if key != "" && key != " +0009 " {
				if s.ERROR.String() != "Invalid parameter." || s.Key.String() != "" {
					t.Fatal(s)
				}
			}
		}
	}
}

func TestWAPReferenceFriendListBackURLTransformAndSourceSafety(t *testing.T) {
	for _, url := range []string{"", "  ", "/bbs/a", " https://example.invalid/x ", "JavaScript:alert(1)", "vbscript:x", "data:x", "//x", "a\rb", "a\nb"} {
		s, p, _ := referenceFriendListFixture(t, map[string]string{"backurl": url})
		var order []string
		for i, dest := range []*func(legacy.Text) (legacy.Text, error){&p.ToHtm, &p.URLDecode, &p.URLtoWAP} {
			i := i
			*dest = func(v legacy.Text) (legacy.Text, error) { order = append(order, strconv.Itoa(i)); return v, nil }
		}
		if err := LoadWAPReferenceFriendListPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := "myfile.aspx?siteid=1000"
		if url == "/bbs/a" || strings.HasPrefix(url, " https:") {
			want = url
		}
		if s.BackURL.String() != want || !slices.Equal(order, []string{"0", "1", "2"}) {
			t.Fatal(url, s.BackURL, order)
		}
	}
}

func TestWAPReferenceFriendListPagingClampTrustedTotalAndLinks(t *testing.T) {
	for _, size := range []int64{-1, 0, 1, 10, 20, 21, 2147483648} {
		for _, total := range []string{"-2", "0", "1", "21", "2000", "2001", "bad", "9223372036854775808"} {
			for _, page := range []string{"0", "1", "2", "101", "bad"} {
				s, p, _ := referenceFriendListFixture(t, map[string]string{"friendtype": "0", "getTotal": total, "page": page, "key": " +0009 "})
				p.SiteNumber = func(any, string) (int64, error) { return size, nil }
				countCalls := 0
				p.Count = func(any, legacy.Text, bool) (int64, error) { countCalls++; return 41, nil }
				var nav legacy.Text
				p.PageLinkTOP = func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
					nav = slices.Clone(url)
					return legacy.TextFromString("top"), nil
				}
				p.PageLink = func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
					if !slices.Equal(url, nav) {
						t.Fatal("TOP overwrote URL")
					}
					return url, nil
				}
				if err := LoadWAPReferenceFriendListPage(s, p); err != nil {
					t.Fatal(err)
				}
				wantSize := size
				if size <= 0 || size > 20 {
					wantSize = 20
				}
				wantTotal, e := strconv.ParseInt(total, 10, 64)
				wantCalls := 0
				if e != nil {
					wantTotal = 41
					wantCalls = 1
				}
				wantTotal = min(int64(2000), max(int64(0), wantTotal))
				wantPage, e := strconv.ParseInt(page, 10, 64)
				if e != nil || wantPage <= 0 {
					wantPage = 1
				}
				wantPage = min(int64(100), wantPage)
				wantPage, _ = WAPCheckCurrentPage(wantTotal, wantSize, wantPage)
				if s.PageSize != wantSize || s.Total != wantTotal || s.CurrentPage != wantPage || s.Index != wantSize*(wantPage-1) || countCalls != wantCalls {
					t.Fatal(size, total, page, s, countCalls)
				}
				if !strings.Contains(nav.String(), "&amp;key=%2b0009") || strings.Contains(nav.String(), "&amp;sid=") {
					t.Fatal(nav)
				}
			}
		}
	}
}

func TestWAPReferenceFriendListCatchBoundaryAndAddDispatch(t *testing.T) {
	sentinel := errors.New("database fault")
	for _, stage := range []string{"login", "key", "size", "count", "list", "pending", "add"} {
		s, p, _ := referenceFriendListFixture(t, nil)
		switch stage {
		case "login":
			p.IsLogin = func(legacy.Text, legacy.Text) error { return sentinel }
		case "key":
			old := p.RawRequestValue
			p.RawRequestValue = func(v legacy.Text) (legacy.Text, error) {
				if v.String() == "key" {
					return nil, sentinel
				}
				return old(v)
			}
		case "size":
			p.SiteNumber = func(any, string) (int64, error) { return 0, sentinel }
		case "count":
			p.Count = func(any, legacy.Text, bool) (int64, error) { return 0, sentinel }
		case "list":
			p.List = func(any, WAPReferenceUserInfoListQuery, bool) ([]*WAPReferenceFriendListItem, error) {
				return nil, sentinel
			}
		case "pending":
			p.List = nil
		case "add":
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(" ADDFRIEND "), nil }
			p.Add = func(got *WAPReferenceFriendListState) error {
				if got != s {
					t.Fatal("state")
				}
				return sentinel
			}
		}
		err := LoadWAPReferenceFriendListPage(s, p)
		if stage == "pending" {
			if !errors.Is(err, ErrWAPReferenceFriendListPending) {
				t.Fatal(err)
			}
			continue
		}
		if stage == "login" || stage == "key" || stage == "add" {
			if err != sentinel || s.ERROR.String() != "" {
				t.Fatal(stage, err, s.ERROR)
			}
		} else if err != nil || s.ERROR.String() != "Operation failed." {
			t.Fatal(stage, err, s.ERROR)
		}
	}
	s, p, _ := referenceFriendListFixture(t, map[string]string{"action": "addfriend"})
	if !errors.Is(LoadWAPReferenceFriendListPage(s, p), ErrWAPReferenceFriendListPending) {
		t.Fatal("unbound add silently succeeded")
	}
}

func TestWAPReferenceFriendListTOPBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []string{"1", "2", "3"} {
		for _, page := range []int64{0, 1, 2, 3} {
			got, err := WAPReferenceFriendPageLinkTOP(x(ver), x("0"), 20, 10, page, x("list?x=1"))
			clamped, _ := WAPCheckCurrentPage(20, 10, page)
			if err != nil || !strings.Contains(got.String(), "&amp;page="+strconv.FormatInt(clamped+1, 10)) || !strings.Contains(got.String(), "&amp;page="+strconv.FormatInt(clamped-1, 10)) {
				t.Fatal(got, err)
			}
		}
		got, err := WAPReferenceFriendPageLinkTOP(x(ver), nil, 0, 20, 0, nil)
		if err != nil || !reflect.DeepEqual(got, x("")) {
			t.Fatal(got, err)
		}
	}
}

func TestWAPReferenceFriendListFinalTypeRereadAndPagerNarrowing(t *testing.T) {
	x := legacy.TextFromString
	s, p, _ := referenceFriendListFixture(t, map[string]string{"friendtype": "0", "getTotal": "1"})
	p.PageLink = func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
		s.FriendType = x("4")
		return url, nil
	}
	called := false
	p.List = func(_ any, q WAPReferenceUserInfoListQuery, incoming bool) ([]*WAPReferenceFriendListItem, error) {
		called = true
		if !incoming || q.Where.String() != " siteid= 1000 and  userid=23 and friendtype=0" {
			t.Fatal("branch reread must not rebuild old condition", incoming, q)
		}
		return nil, nil
	}
	if err := LoadWAPReferenceFriendListPage(s, p); err != nil || !called {
		t.Fatal(err, called)
	}
	for _, total := range []int64{-2147483649, 2147483648} {
		s, p, _ := referenceFriendListFixture(t, map[string]string{"getTotal": "1"})
		p.PageLinkTOP = func(_, _ legacy.Text, _, _, _ int64, _ legacy.Text) (legacy.Text, error) {
			s.Total = total
			return x("TOP"), nil
		}
		p.PageLink = func(_, _ legacy.Text, _, _, _ int64, _ legacy.Text) (legacy.Text, error) {
			t.Fatal("PageLink reached after Convert.ToInt32 overflow")
			return nil, nil
		}
		p.List = func(any, WAPReferenceUserInfoListQuery, bool) ([]*WAPReferenceFriendListItem, error) {
			t.Fatal("List reached after overflow")
			return nil, nil
		}
		if err := LoadWAPReferenceFriendListPage(s, p); err != nil || s.ERROR.String() != "Operation failed." || s.LinkTOP.String() != "TOP" {
			t.Fatal(err, s.ERROR, s.LinkTOP)
		}
	}
}
