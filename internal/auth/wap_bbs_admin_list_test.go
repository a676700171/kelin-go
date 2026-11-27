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

func bbsAdminListFixture(t *testing.T, requests map[string][]legacy.Text) (*WAPBBSAdminListState, WAPBBSAdminListPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return x("saved-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("18"), x("raw&sid"), x("/"), x("1"), x("0")
	s.Class = &WAPClassModel{ClassID: 18, Name: x("forum"), Admin: x("admin&raw"), Total: 7}
	s.User = &WAPUserModel{ManagerLevel: x("00")}
	s.BLL = &struct{ Name string }{"main"}
	owner := &struct{ Name string }{"saved-bbs"}
	rows := &WAPBBSList{Rows: []*WAPBBSModel{{ID: 42}}}
	events, reads := []string{}, map[string]int{}
	p := WAPBBSAdminListPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			name := key.String()
			events = append(events, "request:"+name)
			values, index := requests[name], reads[name]
			reads[name]++
			if len(values) == 0 {
				return legacy.Text{}, nil
			}
			if index >= len(values) {
				index = len(values) - 1
			}
			return values[index], nil
		},
		Query: func() (legacy.Text, error) {
			events = append(events, "query")
			return x("raw?gocheckall=x&gocheck=y"), nil
		},
		CheckManager: func(allow, admin, back legacy.Text) error {
			events = append(events, "manager:"+allow.String())
			if allow.String() == "03" && admin.String() != "admin&raw" {
				t.Fatal("class manager lost", admin)
			}
			if back.String() != "raw?gocheckall=x&gocheck=y" {
				t.Fatal("raw query changed")
			}
			return nil
		},
		SiteNumber: func(_ any, field string) (int64, error) {
			events = append(events, "site:"+field)
			if field == "isCheckSite" {
				return 0, nil
			}
			return 10, nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			events = append(events, "new")
			if instance.String() != "saved-instance" {
				t.Fatal("instance changed")
			}
			return owner, nil
		},
		GetListCount: func(saved any, _ legacy.Text) (int32, error) {
			events = append(events, "count")
			if saved != owner {
				t.Fatal("count lost saved receiver")
			}
			return 21, nil
		},
		CheckFunction: func(fun legacy.Text, _ int64) error {
			events = append(events, "function")
			if fun.String() != "bbs" {
				t.Fatal(fun)
			}
			return nil
		},
		LinkTOP: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			events = append(events, "top")
			return x("TOP:" + url.String()), nil
		},
		Link: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			events = append(events, "link")
			return x("LINK:" + url.String()), nil
		},
		SetTotal: func(site, class legacy.Text, total int64) error {
			events = append(events, "setTotal")
			if site.String() != "1000" || class.String() != s.ClassID.String() || total != s.Total {
				t.Fatal("setTotal args")
			}
			return nil
		},
		GetListVo: func(saved any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPBBSList, error) {
			events = append(events, "list")
			if saved != owner || size != s.PageSize || page != s.CurrentPage || !reflect.DeepEqual(where, s.Condition) || fields.String() != "*" || order.String() != "id" || total != s.Total || direction != 1 {
				t.Fatal("saved list arguments changed")
			}
			return rows, nil
		},
		UpdateSQL:     func(_ any, sql legacy.Text) error { events = append(events, "sql:"+sql.String()); return nil },
		ExceptionText: func(error) (legacy.Text, error) { events = append(events, "exception"); return x("RAW<&>"), nil },
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			events = append(events, "sanitize")
			return x("SAFE:" + value.String()), nil
		},
	}
	return s, p, &events
}

func TestWAPBBSAdminListConstructorOrderIndependentStateAndFailures(t *testing.T) {
	want := []string{"config", "a", "action", "linkURL", "linkTOP", "condition", "ERROR", "key", "listVo", "builder", "strhtml", "kk", "index", "total", "pageSize", "CurrentPage", "base"}
	stop := errors.New("constructor stop")
	for _, fail := range append([]string{""}, want...) {
		t.Run("after-"+fail, func(t *testing.T) {
			events := []string{}
			event := func(name string) error {
				events = append(events, name)
				if name == fail {
					return stop
				}
				return nil
			}
			h := &wapBBSAdminListConstructorHooks{
				Config: func(key legacy.Text) (legacy.Text, error) {
					if key.String() != "InstanceName" {
						t.Fatal(key)
					}
					return legacy.TextFromString("saved"), event("config")
				},
				Store: func(_ *WAPBBSAdminListState, name string, _ any) error { return event(name) },
				NewBuilder: func(*WAPBBSAdminListState) (*legacy.Text, error) {
					value := legacy.Text{}
					return &value, event("builder")
				},
				Base: func(s *WAPBBSAdminListState) (*WAPLoadBodyState, error) {
					if s.KK != 1 || s.PageSize != 10 || s.CurrentPage != 1 || s.HTML == nil || s.List != nil {
						t.Fatal("derived order")
					}
					return newWAPBaseState(), event("base")
				},
			}
			_, err := newWAPBBSAdminListState(h)
			prefix := want
			if fail != "" {
				prefix = want[:slices.Index(want, fail)+1]
			}
			if !slices.Equal(events, prefix) || (fail == "" && err != nil) || (fail != "" && !errors.Is(err, stop)) {
				t.Fatal(events, err)
			}
		})
	}
	a, _ := NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	b, _ := NewWAPBBSAdminListState(func(legacy.Text) (legacy.Text, error) { return nil, nil })
	if a.HTML == b.HTML || a.WAPLoadBodyState == b.WAPLoadBodyState || a.Class == b.Class || a.Action == nil || *a.HTML == nil {
		t.Fatal("constructor shared or null defaults")
	}
	if _, err := NewWAPBBSAdminListState(nil); !errors.Is(err, ErrWAPBBSAdminListPending) {
		t.Fatal(err)
	}
}

func TestWAPBBSAdminListShowClassOrderRootRawAndSavedReceiver(t *testing.T) {
	x := legacy.TextFromString
	for _, class := range []string{"0", "18", "00"} {
		t.Run(class, func(t *testing.T) {
			s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"key": {x("  a'_%  ")}})
			s.ClassID = x(class)
			if err := LoadWAPBBSAdminListPage(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"request:action", "query", "manager:03", "request:key", "site:MaxPerPage_Default", "new", "request:getTotal", "count", "request:page", "function", "top", "link", "setTotal", "list"}
			where := " userid=1000 and   book_classid=" + class + " "
			name := "\u7ba1\u7406 forum:  a'_%  "
			if class == "0" {
				where = " userid=1000"
				name = "\u7ba1\u7406 \u6240\u6709\u8bba\u575b\u5185\u5bb9:  a'_%  "
				if s.Class.ClassID != 0 || s.Class.Position.String() != "left" || s.Class.SiteImg.String() != "NetImages/no.gif" {
					t.Fatal(s.Class)
				}
			}
			where += " and book_title like '%  a'_%  %' "
			url := "LINK:/bbs/admin_userlistWAP.aspx?action=class&amp;siteid=1000&amp;classid=" + class + "&amp;key=++a%27_%25++&amp;getTotal=21&amp;sid=raw&sid"
			if !slices.Equal(*events, want) || s.Class.Name.String() != name || s.Condition.String() != where || s.LinkURL.String() != url || s.Class.Total != 7 || s.List == nil || s.List.Rows[0].ID != 42 {
				t.Fatal(*events, s.Condition.String(), s.LinkURL.String(), s.Class)
			}
		})
	}
	t.Run("setter-receiver-before-getter", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, nil)
		original := s.Class
		next := &WAPClassModel{Total: 21}
		p.ClassText = func(model *WAPClassModel, field string) (legacy.Text, error) {
			if model != original || field != "classname" {
				t.Fatal("getter receiver")
			}
			s.Class = next
			return x("old"), nil
		}
		if err := ShowWAPBBSAdminList(s, p); err != nil || original.Name.String() != "\u7ba1\u7406 old:" || next.Name != nil {
			t.Fatal(err, original, next)
		}
	})
	t.Run("manager-reads-current-action", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, nil)
		p.ClassText = func(_ *WAPClassModel, field string) (legacy.Text, error) {
			*events = append(*events, "admin")
			return x(field), nil
		}
		p.CheckManager = func(_, admin, _ legacy.Text) error {
			if admin.String() != "adminusername" {
				t.Fatal(admin)
			}
			s.Action = x("godel")
			return nil
		}
		if err := LoadWAPBBSAdminListPage(s, p); err != nil || !slices.Equal(*events, []string{"request:action", "admin", "query"}) || s.List != nil {
			t.Fatal(err, *events)
		}
	})
	for _, action := range []legacy.Text{nil, x("class"), x("CLASS"), x("unknown")} {
		s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {action}})
		if err := LoadWAPBBSAdminListPage(s, p); err != nil || s.List == nil {
			t.Fatal("default action", action, err)
		}
	}
}

func TestWAPBBSAdminListRepeatedRequestsPagingAndSetTotal(t *testing.T) {
	x := legacy.TextFromString
	t.Run("repeated-raw-values", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"getTotal": {nil, x("+0031")}, "page": {x("ignored"), x("+0003")}})
		if err := ShowWAPBBSAdminList(s, p); err != nil || s.Total != 31 || s.CurrentPage != 3 || s.Index != 20 || slices.Contains(*events, "count") || slices.Contains(*events, "setTotal") || strings.Count(strings.Join(*events, ","), "request:getTotal") != 2 || strings.Count(strings.Join(*events, ","), "request:page") != 2 {
			t.Fatal(err, *events, s)
		}
	})
	t.Run("equal-total-no-write", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, nil)
		s.Class.Total = 21
		p.SetTotal = nil
		if err := ShowWAPBBSAdminList(s, p); err != nil || slices.Contains(*events, "setTotal") || s.List == nil {
			t.Fatal(err, *events)
		}
	})
	t.Run("link-mutates-current-page", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"page": {x("2")}})
		p.Link = func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			s.CurrentPage = 1
			return url, nil
		}
		if err := ShowWAPBBSAdminList(s, p); err != nil || !slices.Contains(*events, "setTotal") || s.Index != 10 {
			t.Fatal(err, *events)
		}
	})
	t.Run("total-getter-live-comparison", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, nil)
		p.ClassNumber = func(_ *WAPClassModel, name string) (int64, error) {
			if name != "total" {
				t.Fatal(name)
			}
			s.Total = 8
			return 8, nil
		}
		if err := ShowWAPBBSAdminList(s, p); err != nil || slices.Contains(*events, "setTotal") || s.Total != 8 {
			t.Fatal(err, *events)
		}
	})
	t.Run("arithmetic-wrap", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, nil)
		p.CheckCurrentPage = func(int64, int64, int64) (int64, error) { return math.MinInt64, nil }
		if err := ShowWAPBBSAdminList(s, p); err != nil || s.Index != -10 {
			t.Fatal(err, s.Index)
		}
	})
	t.Run("link-expression-order", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"page": {x("2")}})
		p.URLEncode = func(legacy.Text) (legacy.Text, error) {
			s.HTTPStart, s.SiteID, s.ClassID, s.Total = x("late"), x("late"), x("late"), 41
			return x("encoded"), nil
		}
		p.Int64Text = func(v int64) (legacy.Text, error) {
			if v != 41 {
				t.Fatal("total read early")
			}
			s.SID = x("late-sid")
			return x("41"), nil
		}
		if err := ShowWAPBBSAdminList(s, p); err != nil || s.LinkURL.String() != "LINK:/bbs/admin_userlistWAP.aspx?action=class&amp;siteid=1000&amp;classid=18&amp;key=encoded&amp;getTotal=41&amp;sid=raw&sid" || s.SID.String() != "late-sid" {
			t.Fatal(err, s.LinkURL)
		}
	})
}

func TestWAPBBSAdminListManagementSQLAndGateOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ action, sql string }{
		{"gotop", "update wap_bbs set book_top=2 where userid=1000 and id=9"},
		{"gogood", "update wap_bbs set book_good=2 where userid=1000 and id=9"},
		{"gocheck", "update wap_bbs set ischeck=2  where id=9 and userid=1000"},
		{"gocheckall", "update wap_bbs set ischeck=2  where ischeck <>2 and userid=1000"},
	} {
		t.Run(tc.action, func(t *testing.T) {
			s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x(tc.action)}, "id": {x(" +0009 ")}, "state": {x("+002")}})
			owner, parses := s.BLL, []string{}
			p.MainBLL = func(cur *WAPBBSAdminListState) (any, error) {
				if cur != s {
					t.Fatal("wrong state")
				}
				*events = append(*events, "main")
				return cur.BLL, nil
			}
			p.ParseInt64 = func(value legacy.Text) (int64, error) {
				parses = append(parses, value.String())
				s.BLL = nil
				return legacy.ParseCLRInt64ZhCN(value)
			}
			p.UpdateSQL = func(saved any, sql legacy.Text) error {
				*events = append(*events, "write")
				if saved != owner || sql.String() != tc.sql {
					t.Fatal(saved, sql.String())
				}
				return nil
			}
			if err := LoadWAPBBSAdminListPage(s, p); err != nil || s.List == nil || slices.Contains(*events, "site:isCheckSite") || slices.Index(*events, "main") > slices.Index(*events, "write") {
				t.Fatal(err, *events)
			}
			wantParses := []string{"+002", " +0009 "}
			if tc.action == "gocheckall" {
				wantParses[1] = "+002"
			}
			if !slices.Equal(parses, wantParses) {
				t.Fatal(parses)
			}
			if strings.HasPrefix(tc.action, "gocheck") && !slices.Contains(*events, "manager:01") {
				t.Fatal(*events)
			}
		})
	}
	for _, action := range []string{"gocheck", "gocheckall"} {
		t.Run(action+"-blocked-tip-return", func(t *testing.T) {
			s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x(action)}})
			s.User = &WAPUserModel{ManagerLevel: x("01")}
			p.SiteNumber = func(_ any, field string) (int64, error) {
				if field != "isCheckSite" {
					t.Fatal("showclass reached")
				}
				*events = append(*events, "site:check")
				return 1, nil
			}
			p.ShowTip = func(message, back legacy.Text) error {
				*events = append(*events, "tip")
				if message.String() != "\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbe\u7f6e\u60a8\u7f51\u7ad9\u5185\u5bb9\u9700\u8981\u5ba1\u6838\uff0c\u8bf7\u8054\u7cfb\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\uff01" || back.String() != strings.ReplaceAll("raw?gocheckall=x&gocheck=y", action, "class") {
					t.Fatal(message, back)
				}
				return nil
			}
			if err := LoadWAPBBSAdminListPage(s, p); err != nil || s.List != nil || !slices.Equal(*events, []string{"request:action", "query", "manager:03", "query", "manager:01", "site:check", "query", "tip"}) {
				t.Fatal(err, *events)
			}
		})
	}
	t.Run("parse-order-and-live-site", func(t *testing.T) {
		for _, action := range []string{"gotop", "gocheck", "gocheckall"} {
			s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x(action)}, "id": {x("9")}, "state": {x("2")}})
			calls := 0
			p.ParseInt64 = func(value legacy.Text) (int64, error) {
				calls++
				if calls == 1 {
					s.SiteID = x("2000")
				} else {
					s.SiteID = x("3000")
				}
				return legacy.ParseCLRInt64ZhCN(value)
			}
			p.UpdateSQL = func(_ any, sql legacy.Text) error {
				site := "3000"
				if action == "gotop" {
					site = "2000"
				}
				if !strings.Contains(sql.String(), "userid="+site) {
					t.Fatal(action, sql)
				}
				return ErrWAPBBSAdminListPending
			}
			if err := LoadWAPBBSAdminListPage(s, p); !errors.Is(err, ErrWAPBBSAdminListPending) {
				t.Fatal(err)
			}
		}
	})
}

func TestWAPBBSAdminListCatchBoundariesAndCutoffs(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("stop")
	t.Run("null-key-outside-catch", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"key": {nil}})
		if err := ShowWAPBBSAdminList(s, p); !errors.Is(err, legacy.ErrCLRNullString) || slices.Contains(*events, "exception") || s.Class.Name.String() != "\u7ba1\u7406 forum:" {
			t.Fatal(err, *events)
		}
	})
	t.Run("whitespace-key-no-filter", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"key": {x("\u3000 \t")}})
		if err := ShowWAPBBSAdminList(s, p); err != nil || strings.Contains(s.Condition.String(), "like") || s.Key.String() != "\u3000 \t" {
			t.Fatal(err, s.Condition)
		}
	})
	t.Run("overflow-before-new", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, nil)
		p.SiteNumber = func(any, string) (int64, error) { return math.MaxInt32 + 1, nil }
		if err := ShowWAPBBSAdminList(s, p); err != nil || s.PageSize != 10 || s.ERROR.String() != "RAW<&>" || slices.Contains(*events, "new") || slices.Contains(*events, "sanitize") {
			t.Fatal(err, *events)
		}
	})
	for _, phase := range []string{"new", "count", "page", "function", "top", "link", "setTotal", "list"} {
		t.Run("showclass-failure-"+phase, func(t *testing.T) {
			s, p, events := bbsAdminListFixture(t, nil)
			switch phase {
			case "new":
				p.NewBLL = func(legacy.Text) (any, error) { return nil, stop }
			case "count":
				p.GetListCount = func(any, legacy.Text) (int32, error) { return 0, stop }
			case "page":
				prior := p.RequestValue
				p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "page" {
						return nil, stop
					}
					return prior(key)
				}
			case "function":
				p.CheckFunction = func(legacy.Text, int64) error { return stop }
			case "top":
				p.LinkTOP = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
					return nil, stop
				}
			case "link":
				p.Link = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
					return nil, stop
				}
			case "setTotal":
				p.SetTotal = func(legacy.Text, legacy.Text, int64) error { return stop }
			case "list":
				p.GetListVo = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
					return nil, stop
				}
			}
			if err := ShowWAPBBSAdminList(s, p); err != nil || s.ERROR.String() != "RAW<&>" || s.List != nil || slices.Contains(*events, "sanitize") {
				t.Fatal(err, *events)
			}
		})
	}
	t.Run("write-sanitized-then-showclass", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x("gotop")}, "id": {x("9")}, "state": {x("2")}})
		p.UpdateSQL = func(any, legacy.Text) error { return stop }
		if err := LoadWAPBBSAdminListPage(s, p); err != nil || s.ERROR.String() != "SAFE:RAW<&>" || s.List == nil || slices.Index(*events, "sanitize") > slices.Index(*events, "request:key") {
			t.Fatal(err, *events)
		}
	})
	t.Run("showclass-error-overwrites-sanitized", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x("gotop")}, "id": {x("bad")}})
		p.NewBLL = func(legacy.Text) (any, error) { return nil, stop }
		if err := LoadWAPBBSAdminListPage(s, p); err != nil || s.ERROR.String() != "RAW<&>" {
			t.Fatal(err, s.ERROR)
		}
	})
	for _, pending := range []error{ErrWAPBBSAdminListPending, stop} {
		t.Run("pending-no-render-"+pending.Error(), func(t *testing.T) {
			s, p, events := bbsAdminListFixture(t, nil)
			p.SetTotal = func(legacy.Text, legacy.Text, int64) error { return pending }
			p.IsPending = func(err error) bool { return errors.Is(err, stop) }
			if err := ShowWAPBBSAdminList(s, p); !errors.Is(err, pending) || s.List != nil || slices.Contains(*events, "exception") {
				t.Fatal(err, *events)
			}
		})
	}
	t.Run("missing-setTotal-is-pending", func(t *testing.T) {
		s, p, _ := bbsAdminListFixture(t, nil)
		p.SetTotal = nil
		if err := ShowWAPBBSAdminList(s, p); !errors.Is(err, ErrWAPBBSAdminListPending) || s.List != nil || s.Class.Total != 7 {
			t.Fatal(err, s)
		}
	})
	t.Run("pretry-request-failure", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x("gotop")}})
		prior := p.RequestValue
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "id" {
				return nil, stop
			}
			return prior(key)
		}
		if err := LoadWAPBBSAdminListPage(s, p); !errors.Is(err, stop) || slices.Contains(*events, "exception") || slices.Contains(*events, "request:key") {
			t.Fatal(err, *events)
		}
	})
	for _, invalid := range []*WAPBBSAdminListState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBBSAdminListPage(invalid, WAPBBSAdminListPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}

func TestWAPBBSAdminListLifecyclePrecedesDerivedManager(t *testing.T) {
	s, p, _ := bbsAdminListFixture(t, nil)
	events := []string{}
	base := WAPHomepageSteps{
		Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
			events = append(events, "tip")
			return legacy.TextFromString("closed"), nil
		}},
		Body: WAPLoadBodySteps{Response: func() (*WAPPageResponse, error) {
			events = append(events, "response")
			return &WAPPageResponse{
				Set:   func(WAPResponseProperty) error { events = append(events, "set"); return nil },
				Write: func(legacy.Text) error { events = append(events, "write"); return nil },
				End:   func() error { events = append(events, "end"); return nil },
			}, nil
		}},
	}
	p.RequestValue = func(legacy.Text) (legacy.Text, error) {
		t.Fatal("closed lifecycle reached derived request")
		return nil, nil
	}
	if err := LoadWAPBBSAdminList(s, base, p); err != nil || !slices.Equal(events, []string{"tip", "response", "set", "response", "tip", "write", "response", "end"}) || s.List != nil || s.Action.String() != "" {
		t.Fatal(err, events)
	}
	if err := LoadWAPBBSAdminList(s, WAPHomepageSteps{}, p); !errors.Is(err, ErrWAPBootstrapPending) {
		t.Fatal(err)
	}
	if err := LoadWAPBBSAdminList(nil, base, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPBBSAdminListNullReceiverEvaluationOrder(t *testing.T) {
	x := legacy.TextFromString
	t.Run("class-null-before-query", func(t *testing.T) {
		s, p, events := bbsAdminListFixture(t, nil)
		s.Class = nil
		p.ClassText = func(*WAPClassModel, string) (legacy.Text, error) { t.Fatal("null getter invoked"); return nil, nil }
		if err := LoadWAPBBSAdminListPage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(*events, []string{"request:action"}) {
			t.Fatal(err, *events)
		}
	})
	t.Run("main-null-after-parse-arguments", func(t *testing.T) {
		for _, id := range []string{"bad", "9"} {
			s, p, events := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x("gotop")}, "state": {x("2")}, "id": {x(id)}})
			var typedNil *struct{}
			s.BLL = typedNil
			var caught error
			p.ExceptionText = func(err error) (legacy.Text, error) { caught = err; return x("exception"), nil }
			p.UpdateSQL = func(any, legacy.Text) error { t.Fatal("null UpdateSQL invoked"); return nil }
			if err := LoadWAPBBSAdminListPage(s, p); err != nil || !slices.Contains(*events, "request:key") {
				t.Fatal(err, *events)
			}
			want := legacy.ErrCLRNullString
			if id == "bad" {
				want = legacy.ErrCLRFormat
			}
			if !errors.Is(caught, want) {
				t.Fatal("null call preempted SQL argument", id, caught)
			}
		}
	})
	t.Run("null-saved-list-does-not-call-adapter", func(t *testing.T) {
		for _, suppliedTotal := range []string{"", "21"} {
			s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"getTotal": {x(suppliedTotal)}})
			p.NewBLL = func(legacy.Text) (any, error) { return nil, nil }
			p.GetListCount = func(any, legacy.Text) (int32, error) { t.Fatal("null Count invoked"); return 0, nil }
			p.GetListVo = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
				t.Fatal("null List invoked")
				return nil, nil
			}
			if err := ShowWAPBBSAdminList(s, p); err != nil || s.ERROR.String() != "RAW<&>" || s.List != nil {
				t.Fatal(err, s.ERROR)
			}
		}
	})
	t.Run("boxed-concat-formats-after-all-operands", func(t *testing.T) {
		for _, action := range []string{"gotop", "gogood", "gocheck", "gocheckall"} {
			s, p, _ := bbsAdminListFixture(t, map[string][]legacy.Text{"action": {x(action)}, "state": {x("2")}, "id": {x("9")}})
			order := []string{}
			p.ParseInt64 = func(value legacy.Text) (int64, error) {
				order = append(order, "parse:"+value.String())
				return legacy.ParseCLRInt64ZhCN(value)
			}
			p.Int64Text = func(value int64) (legacy.Text, error) {
				order = append(order, "format")
				s.SiteID = x("late")
				return legacy.FormatCLRMembershipInt64ZhCN(value)
			}
			p.UpdateSQL = func(_ any, sql legacy.Text) error {
				if !strings.Contains(sql.String(), "userid=1000") || strings.Contains(sql.String(), "late") {
					t.Fatal("Concat boxed formatting replaced an already evaluated operand", action, sql)
				}
				return ErrWAPBBSAdminListPending
			}
			second := "9"
			if action == "gocheckall" {
				second = "2"
			}
			if err := LoadWAPBBSAdminListPage(s, p); !errors.Is(err, ErrWAPBBSAdminListPending) || !slices.Equal(order, []string{"parse:2", "parse:" + second, "format", "format"}) {
				t.Fatal(action, err, order)
			}
		}
	})
}
