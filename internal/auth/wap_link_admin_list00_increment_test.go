package auth

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Finite injected dependencies only, not native wrappers, persistence or HTTP.
func wapLinkList00Fixture(t *testing.T, events *[]string) (*WAPLinkAdminList00State, WAPLinkAdminList00PageSteps, map[string]legacy.Text) {
	x := legacy.TextFromString
	s := NewWAPLinkAdminList00State(x("page-instance"))
	s.SiteID, s.ClassID, s.UserID, s.SID, s.HTTPStart = x("1000"), x("8"), x("19"), x("SID"), x("/base/")
	s.Ver, s.Lang = x("2"), x("0")
	s.User = &WAPUserModel{ManagerLevel: x("00")}
	s.Site = &WAPUserModel{MaxPerPageDefault: 10}
	s.Class = &WAPClassModel{ClassID: 8, Name: x("old"), Total: 21}
	s.BLL = new(int)
	owner := new(int)
	v := map[string]legacy.Text{"action": x("class"), "key": x(""), "ischeck": x(""), "tositeid": x(""), "getTotal": x(""), "page": x("2"), "id": x("73"), "state": x("1")}
	log := func(e string) { *events = append(*events, e) }
	p := WAPLinkAdminList00PageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) { log("read:" + k.String()); return v[k.String()], nil },
		UserText: func(m any, k string) (legacy.Text, error) {
			log("user:" + k)
			return WAPUserModelAccessors().UserText(m, k)
		},
		Query: func() (legacy.Text, error) { log("query"); return x("back"), nil },
		SuperAdmin: func(id, lvl, back legacy.Text) error {
			log("super")
			if id.String() != "19" || lvl.String() != "00" || back.String() != "back" {
				t.Fatal("super arguments")
			}
			return nil
		},
		ClassText:   func(m *WAPClassModel, k string) (legacy.Text, error) { log("class:" + k); return m.Name, nil },
		ClassNumber: func(m *WAPClassModel, k string) (int64, error) { log("classnumber:" + k); return m.Total, nil },
		SetClassText: func(m *WAPClassModel, k string, v legacy.Text) error {
			log("set:" + k)
			switch k {
			case "classname":
				m.Name = v
			case "position":
				m.Position = v
			case "siteimg":
				m.SiteImg = v
			default:
				t.Fatal(k)
			}
			return nil
		},
		SetClassNumber: func(m *WAPClassModel, k string, v int64) error {
			log("set:" + k)
			if k != "classid" {
				t.Fatal(k)
			}
			m.ClassID = v
			return nil
		},
		SiteNumber: func(m any, k string) (int64, error) {
			log("site:" + k)
			return WAPUserModelAccessors().UserNumber(m, k)
		},
		ConvertInt32: func(n int64) (int32, error) { log("convert"); return ConvertWAPLinkListInt32(n) },
		Trim:         func(v legacy.Text) (legacy.Text, error) { log("trim:" + v.String()); return TrimWAPLinkListText(v) },
		NewLink: func(a legacy.Text) (any, error) {
			log("newlink")
			if a.String() != "page-instance" {
				t.Fatal("instance")
			}
			return owner, nil
		},
		GetListCount: func(m any, c legacy.Text) (int32, error) {
			log("count")
			if m != owner || !slices.Equal(c, s.Condition) {
				t.Fatal("count receiver")
			}
			return 21, nil
		},
		ListVo: func(m any, size, page int64, c, f, o legacy.Text, total int64, kind int32) ([]*WAPLinkModel, error) {
			log("list")
			if m != owner || size != s.PageSize || page != s.CurrentPage || !slices.Equal(c, s.Condition) || f.String() != "*" || o.String() != "id" || total != s.Total || kind != 1 {
				t.Fatal("ListVo arguments")
			}
			return []*WAPLinkModel{}, nil
		},
		MainBLL: func(s *WAPLinkAdminList00State) (any, error) { log("main"); return s.BLL, nil },
		UpdateSQL: func(m any, sql legacy.Text) (int64, error) {
			log("update:" + sql.String())
			if m != s.BLL {
				t.Fatal("MainBLL owner")
			}
			return 0, nil
		},
		ParseInt64: func(v legacy.Text) (int64, error) { log("parse:" + v.String()); return legacy.ParseCLRInt64ZhCN(v) },
		Int64Text: func(n int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(n, 10))
			return x(strconv.FormatInt(n, 10)), nil
		},
		CheckFunction: func(f legacy.Text, n int64) error {
			log("function:" + f.String() + ":" + strconv.FormatInt(n, 10))
			return nil
		},
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			log("checkpage")
			return WAPCheckCurrentPage(total, size, page)
		},
		URLEncode: func(v legacy.Text) (legacy.Text, error) {
			log("encode:" + v.String())
			return x(legacy.URLEncode(v)), nil
		},
		LinkTOP: func(v, l legacy.Text, total, size, page int64, u legacy.Text) (legacy.Text, error) {
			log("top")
			return x("TOP"), nil
		},
		Link: func(v, l legacy.Text, total, size, page int64, u legacy.Text) (legacy.Text, error) {
			log("link")
			return x("PAGE:" + u.String()), nil
		},
		SetTotal: func(site, class legacy.Text, total int64) error {
			log("settotal:" + site.String() + ":" + class.String())
			if total != s.Total {
				t.Fatal("SetTotal")
			}
			return nil
		},
		ExceptionString: func(e error) (legacy.Text, error) { log("exception"); return x("EX:" + e.Error()), nil },
		ErrorToString:   func(v legacy.Text) (legacy.Text, error) { log("sanitize"); return x("SAFE:" + v.String()), nil },
	}
	return s, p, v
}

func TestWAPLinkSuperAdminIncrement(t *testing.T) {
	x := legacy.TextFromString
	fixture := func(events *[]string) WAPLinkSuperAdminSteps {
		log := func(v string) { *events = append(*events, v) }
		return WAPLinkSuperAdminSteps{
			IsLogin:  func(id, back legacy.Text) error { log("login:" + id.String() + ":" + back.String()); return nil },
			URLtoWAP: func(v legacy.Text) (legacy.Text, error) { log("url"); return x("encoded"), nil },
			GetLang: func(v legacy.Text) (legacy.Text, error) {
				log("lang")
				if v.String() != "\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!" {
					t.Fatal("resource")
				}
				return x("denied"), nil
			},
			ShowTip:      func(m, b legacy.Text) error { log("tip:" + m.String() + ":" + b.String()); return nil },
			NeedPassword: func() error { log("password"); return nil },
		}
	}
	t.Run("exact00-login-then-password", func(t *testing.T) {
		var e []string
		p := fixture(&e)
		if err := CheckWAPLinkSuperAdmin(x("19"), x("00"), x("back"), p); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(e, []string{"login:19:back", "password"}) {
			t.Fatal(e)
		}
	})
	for _, tc := range []struct {
		name string
		lvl  legacy.Text
	}{{"empty", x("")}, {"single-zero", x("0")}, {"padded", x(" 00 ")}, {"ordinary03", x("03")}, {"null", nil}} {
		t.Run("reject-"+tc.name, func(t *testing.T) {
			var e []string
			p := fixture(&e)
			if err := CheckWAPLinkSuperAdmin(x("19"), tc.lvl, x("back"), p); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(e, []string{"login:19:back", "url", "lang", "tip:denied:encoded", "password"}) {
				t.Fatal(e)
			}
		})
	}
	for _, stage := range []string{"login", "url", "lang", "tip", "password"} {
		t.Run("terminal-"+stage, func(t *testing.T) {
			var e []string
			p := fixture(&e)
			stop := errors.New("terminal")
			switch stage {
			case "login":
				p.IsLogin = func(legacy.Text, legacy.Text) error { return stop }
			case "url":
				p.URLtoWAP = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "lang":
				p.GetLang = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "tip":
				p.ShowTip = func(legacy.Text, legacy.Text) error { return stop }
			case "password":
				p.NeedPassword = func() error { return stop }
			}
			if err := CheckWAPLinkSuperAdmin(x("19"), x("03"), x("back"), p); !errors.Is(err, stop) {
				t.Fatal(err)
			}
			if slices.Contains(e, "password") {
				t.Fatal(e)
			}
		})
	}
}

func TestWAPLinkAdminList00PageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("constructor-defaults", func(t *testing.T) {
		s := NewWAPLinkAdminList00State(x("a"))
		if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.HTML == nil || s.HTML.Text == nil || s.List != nil || s.KK != 1 || s.Index != 0 || s.Total != 0 || s.PageSize != 10 || s.CurrentPage != 1 {
			t.Fatal("defaults")
		}
		for _, v := range []legacy.Text{s.Action, s.LinkURL, s.LinkTOP, s.Condition, s.ERROR, s.Key, s.IsCheck, s.ToSiteID} {
			if v == nil || len(v) != 0 {
				t.Fatal("null vs empty")
			}
		}
	})
	t.Run("ordered-global-condition-and-url", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["key"], v["ischeck"], v["tositeid"] = x(" A B "), x(" 7 OR 1=1 "), x("+2000")
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"read:action", "user:managerlvl", "query", "super", "read:key", "read:ischeck", "read:tositeid", "parse:+2000", "number:2000", "class:classname", "set:classname", "parse:8", "number:8", "trim: A B ", "trim: 7 OR 1=1 ", "site:MaxPerPage_Default", "convert", "newlink", "read:getTotal", "count", "read:page", "read:page", "parse:2", "function:lin:2", "checkpage", "encode: A B ", "number:21", "top", "link", "list"}
		if !slices.Equal(e, want) || s.Condition.String() != " 1=1  and userid=2000  and   book_classid=8  and book_title like '% A B %'  and ishidden= 7 OR 1=1 " || s.LinkURL.String() != "PAGE:/base/link/admin_userlistWAP00.aspx?action=class&amp;siteid=1000&amp;classid=8&amp;ischeck= 7 OR 1=1 &amp;tositeid=+2000&amp;key=+A+B+&amp;getTotal=21&amp;sid=SID" || s.Index != 10 {
			t.Fatalf("%v / %q / %q", e, s.Condition.String(), s.LinkURL.String())
		}
	})
	for _, action := range []string{"class", "godel", "gotop", "gogood", "CLASS", "", "other"} {
		t.Run("dispatch-show-"+action, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			v["action"] = x(action)
			if err := LoadWAPLinkAdminList00Page(s, p); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(e, "list") || slices.Contains(e, "main") {
				t.Fatal(e)
			}
		})
	}
	t.Run("null-action-falls-through", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["action"] = nil
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil || !slices.Contains(e, "list") {
			t.Fatal(err, e)
		}
	})
	for _, tc := range []struct{ name, input, want string }{{"empty", "", " 1=1 "}, {"zero", "0", " 1=1 "}, {"double-zero", "00", " 1=1  and userid=0"}, {"signed-zero", "+0", " 1=1  and userid=0"}, {"padded-zero", " 0 ", " 1=1  and userid=0"}} {
		t.Run("site-"+tc.name, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			s.ClassID = x("0")
			v["tositeid"] = x(tc.input)
			if err := ShowWAPLinkAdminList00(s, p); err != nil {
				t.Fatal(err)
			}
			if s.Condition.String() != tc.want || s.Class.Total != 21 || s.Class.ClassID != 0 || s.Class.Position.String() != "left" || s.Class.Name.String() != "\u7ba1\u7406 \u6240\u6709\u94fe\u63a5\u5185\u5bb9:" || s.Class.SiteImg.String() != "NetImages/no.gif" {
				t.Fatal(e, s.Condition.String())
			}
			if tc.input == "" || tc.input == "0" {
				if s.ToSiteID.String() != "0" {
					t.Fatal("normalize")
				}
			} else if s.ToSiteID.String() != tc.input {
				t.Fatal("nonexact normalization")
			}
		})
	}
	t.Run("class00-keeps-model-id-and-explicit-zero-predicate", func(t *testing.T) {
		var e []string
		s, p, _ := wapLinkList00Fixture(t, &e)
		s.ClassID = x("00")
		if err := ShowWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Class.ClassID != 8 || s.Condition.String() != " 1=1   and   book_classid=0 " {
			t.Fatal(e, s.Condition.String())
		}
	})
	t.Run("userid-and-model-captured-before-query", func(t *testing.T) {
		var e []string
		s, p, _ := wapLinkList00Fixture(t, &e)
		old := p.UserText
		p.UserText = func(m any, k string) (legacy.Text, error) { s.UserID = x("changed"); return old(m, k) }
		p.Query = func() (legacy.Text, error) { s.User = nil; return x("back"), nil }
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("action-captured-after-super-return", func(t *testing.T) {
		var e []string
		s, p, _ := wapLinkList00Fixture(t, &e)
		p.SuperAdmin = func(legacy.Text, legacy.Text, legacy.Text) error { s.Action = x("gocheckall"); return nil }
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil || !slices.Contains(e, "update:update wap_link set ishidden=1 where ishidden <>1") {
			t.Fatal(err, e)
		}
	})
	for _, typed := range []bool{false, true} {
		t.Run("null-user-before-query-"+strconv.FormatBool(typed), func(t *testing.T) {
			var e []string
			s, p, _ := wapLinkList00Fixture(t, &e)
			s.User = nil
			if typed {
				s.User = (*WAPUserModel)(nil)
			}
			if err := LoadWAPLinkAdminList00Page(s, p); !errors.Is(err, legacy.ErrCLRNullString) || !slices.Equal(e, []string{"read:action"}) {
				t.Fatal(err, e)
			}
		})
	}
	for _, stage := range []string{"action", "user", "query", "super"} {
		t.Run("uncaught-page-"+stage, func(t *testing.T) {
			var e []string
			s, p, _ := wapLinkList00Fixture(t, &e)
			stop := errors.New(stage)
			switch stage {
			case "action":
				p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "user":
				p.UserText = func(any, string) (legacy.Text, error) { return nil, stop }
			case "query":
				p.Query = func() (legacy.Text, error) { return nil, stop }
			case "super":
				p.SuperAdmin = func(legacy.Text, legacy.Text, legacy.Text) error { return stop }
			}
			if err := LoadWAPLinkAdminList00Page(s, p); !errors.Is(err, stop) || s.ERROR.String() != "" || slices.Contains(e, "exception") {
				t.Fatal(err, e)
			}
		})
	}
	t.Run("double-total-and-page-reads", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["getTotal"] = x("21")
		reads := map[string]int{}
		old := p.RequestValue
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			reads[k.String()]++
			if k.String() == "getTotal" && reads[k.String()] == 2 {
				return x("31"), nil
			}
			if k.String() == "page" && reads[k.String()] == 2 {
				return x("3"), nil
			}
			return old(k)
		}
		if err := ShowWAPLinkAdminList00(s, p); err != nil || s.Total != 31 || s.CurrentPage != 3 || slices.Contains(e, "count") {
			t.Fatal(err, e, s.Total, s.CurrentPage)
		}
	})
	t.Run("unclamped-function-before-checkpage", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["page"] = x("99")
		if err := ShowWAPLinkAdminList00(s, p); err != nil || !slices.Contains(e, "function:lin:99") || s.CurrentPage != 3 || s.Index != 20 {
			t.Fatal(err, e)
		}
	})
	t.Run("settotal-inherited-site-not-filter-site", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["page"], v["tositeid"] = x("1"), x("2000")
		s.Class.Total = 0
		if err := ShowWAPLinkAdminList00(s, p); err != nil || !slices.Contains(e, "settotal:1000:8") {
			t.Fatal(err, e)
		}
	})
	t.Run("class-total-getter-before-current-total-comparison", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["page"] = x("1")
		p.ClassNumber = func(*WAPClassModel, string) (int64, error) { s.Total = 99; return 99, nil }
		if err := ShowWAPLinkAdminList00(s, p); err != nil || slices.Contains(e, "settotal:1000:8") {
			t.Fatal(err, e)
		}
	})
	t.Run("url-prefix-before-encoder-suffix-after", func(t *testing.T) {
		var e []string
		s, p, _ := wapLinkList00Fixture(t, &e)
		p.URLEncode = func(legacy.Text) (legacy.Text, error) {
			s.HTTPStart = x("/later/")
			s.SiteID = x("later-site")
			s.IsCheck = x("later-check")
			s.Total = 88
			s.SID = x("later-sid")
			return x("ENC"), nil
		}
		old := p.Int64Text
		p.Int64Text = func(n int64) (legacy.Text, error) {
			if n == 88 {
				s.SID = x("format-sid")
			}
			return old(n)
		}
		if err := ShowWAPLinkAdminList00(s, p); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s.LinkURL.String(), "/base/link/") || !strings.Contains(s.LinkURL.String(), "siteid=1000") || !strings.Contains(s.LinkURL.String(), "getTotal=88&amp;sid=later-sid") {
			t.Fatal(s.LinkURL.String())
		}
	})
	for _, stage := range []string{"site", "class", "key-null", "status-null"} {
		t.Run("prefix-uncaught-"+stage, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			switch stage {
			case "site":
				v["tositeid"] = x("bad")
			case "class":
				s.ClassID = x("bad")
			case "key-null":
				v["key"] = nil
			case "status-null":
				v["ischeck"] = nil
			}
			if err := ShowWAPLinkAdminList00(s, p); err == nil || slices.Contains(e, "exception") || slices.Contains(e, "newlink") {
				t.Fatal(err, e)
			}
			if stage == "class" && s.Class.Name.String() != "\u7ba1\u7406 old:" {
				t.Fatal("mutation lost")
			}
		})
	}
	for _, kind := range []string{"ordinary", "link-pending", "total-pending", "custom-pending", "terminal"} {
		t.Run("query-catch-"+kind, func(t *testing.T) {
			var e []string
			s, p, _ := wapLinkList00Fixture(t, &e)
			stop := errors.New(kind)
			switch kind {
			case "link-pending":
				stop = ErrWAPLinkPending
			case "total-pending":
				stop = ErrWAPClassTotalPending
			case "custom-pending":
				p.IsPending = func(e error) bool { return e == stop }
			case "terminal":
				p.IsTerminal = func(e error) bool { return e == stop }
			}
			p.ListVo = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPLinkModel, error) {
				return nil, stop
			}
			err := ShowWAPLinkAdminList00(s, p)
			if kind == "ordinary" {
				if err != nil || s.ERROR.String() != "SAFE:EX:ordinary" {
					t.Fatal(err, s.ERROR.String())
				}
			} else if !errors.Is(err, stop) || s.ERROR.String() != "" || slices.Contains(e, "exception") {
				t.Fatal(err, e)
			}
		})
	}
	t.Run("typed-null-site-is-caught-before-accessor", func(t *testing.T) {
		var e []string
		s, p, _ := wapLinkList00Fixture(t, &e)
		s.Site = (*WAPUserModel)(nil)
		if err := ShowWAPLinkAdminList00(s, p); err != nil || !slices.Contains(e, "exception") || slices.Contains(e, "site:MaxPerPage_Default") {
			t.Fatal(err, e)
		}
	})
	t.Run("settotal-pending-stops-before-list", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["page"] = x("1")
		s.Class.Total = 0
		p.SetTotal = func(legacy.Text, legacy.Text, int64) error { return ErrWAPClassTotalPending }
		if err := ShowWAPLinkAdminList00(s, p); !errors.Is(err, ErrWAPClassTotalPending) || slices.Contains(e, "list") || slices.Contains(e, "exception") {
			t.Fatal(err, e)
		}
	})
	for _, action := range []string{"gocheck", "gocheckall"} {
		t.Run("write-global-"+action, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			v["action"], v["state"] = x(action), x("-7")
			if err := LoadWAPLinkAdminList00Page(s, p); err != nil {
				t.Fatal(err)
			}
			sql := "update:update wap_link set ishidden=-7 where id=73"
			if action == "gocheckall" {
				sql = "update:update wap_link set ishidden=-7 where ishidden <>-7"
			}
			if !slices.Contains(e, sql) || !slices.Contains(e, "list") || action == "gocheckall" && slices.Contains(e, "read:id") {
				t.Fatal(e)
			}
		})
	}
	t.Run("write-both-parses-before-formatters", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["action"] = x("gocheckall")
		calls := 0
		p.ParseInt64 = func(v legacy.Text) (int64, error) {
			calls++
			if calls <= 2 {
				return int64(calls), nil
			}
			return legacy.ParseCLRInt64ZhCN(v)
		}
		old := p.Int64Text
		p.Int64Text = func(n int64) (legacy.Text, error) {
			if calls < 2 {
				t.Fatal("formatter before second parse")
			}
			return old(n)
		}
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil || !slices.Contains(e, "update:update wap_link set ishidden=1 where ishidden <>2") {
			t.Fatal(err, e)
		}
	})
	t.Run("main-owner-before-parse-and-null-after-rhs", func(t *testing.T) {
		var e []string
		s, p, v := wapLinkList00Fixture(t, &e)
		v["action"] = x("gocheck")
		p.MainBLL = func(*WAPLinkAdminList00State) (any, error) { e = append(e, "main"); return (*int)(nil), nil }
		if err := LoadWAPLinkAdminList00Page(s, p); err != nil {
			t.Fatal(err)
		}
		for _, event := range []string{"main", "parse:1", "parse:73", "number:1", "number:73", "exception", "sanitize", "read:key", "list"} {
			if !slices.Contains(e, event) {
				t.Fatal(e)
			}
		}
		if slices.Index(e, "main") > slices.Index(e, "parse:1") {
			t.Fatal(e)
		}
	})
	for _, stage := range []string{"id", "state"} {
		t.Run("write-request-outside-catch-"+stage, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			v["action"] = x("gocheck")
			stop := errors.New(stage)
			old := p.RequestValue
			p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == stage {
					return nil, stop
				}
				return old(k)
			}
			if err := LoadWAPLinkAdminList00Page(s, p); !errors.Is(err, stop) || slices.Contains(e, "exception") || slices.Contains(e, "read:key") {
				t.Fatal(err, e)
			}
		})
	}
	for _, kind := range []string{"ordinary", "pending", "terminal"} {
		t.Run("write-catch-"+kind, func(t *testing.T) {
			var e []string
			s, p, v := wapLinkList00Fixture(t, &e)
			v["action"] = x("gocheck")
			stop := errors.New(kind)
			if kind == "pending" {
				stop = ErrWAPLinkPending
			}
			if kind == "terminal" {
				p.IsTerminal = func(e error) bool { return e == stop }
			}
			p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, stop }
			err := LoadWAPLinkAdminList00Page(s, p)
			if kind == "ordinary" {
				if err != nil || s.ERROR.String() != "SAFE:EX:ordinary" || !slices.Contains(e, "list") {
					t.Fatal(err, e)
				}
			} else if !errors.Is(err, stop) || slices.Contains(e, "read:key") || slices.Contains(e, "exception") {
				t.Fatal(err, e)
			}
		})
	}
	for _, stage := range []string{"exception", "sanitize", "missing-exception"} {
		t.Run("catch-failure-"+stage, func(t *testing.T) {
			var e []string
			s, p, _ := wapLinkList00Fixture(t, &e)
			stop := errors.New("catch")
			p.NewLink = func(legacy.Text) (any, error) { return nil, errors.New("inner") }
			switch stage {
			case "exception":
				p.ExceptionString = func(error) (legacy.Text, error) { return nil, stop }
			case "sanitize":
				p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, stop }
			case "missing-exception":
				p.ExceptionString = nil
			}
			err := ShowWAPLinkAdminList00(s, p)
			if stage == "missing-exception" {
				if !errors.Is(err, ErrWAPLinkPending) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, stop) {
				t.Fatal(err)
			}
			if s.ERROR.String() != "" {
				t.Fatal("partial ERROR")
			}
		})
	}
}
