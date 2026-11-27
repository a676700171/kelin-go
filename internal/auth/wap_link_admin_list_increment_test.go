package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Prepared dependency fixtures only; these do not qualify native exceptions,
// SQL persistence, same-Session HTTP or the inherited lifecycle.
func wapLinkAdminListIncrementFixture(t *testing.T, events *[]string) (*WAPLinkAdminListState, WAPLinkAdminListPageSteps, map[string]legacy.Text) {
	x := legacy.TextFromString
	s := NewWAPLinkAdminListState(x("page-instance"))
	s.SiteID, s.ClassID, s.SID, s.HTTPStart = x("1000"), x("8"), x("sid-raw"), x("/base/")
	s.Ver, s.Lang = x("2"), x("0")
	s.Class = &WAPClassModel{Admin: x("class-admin"), Name: x("old-class"), ClassID: 8, Total: 21}
	s.BLL = new(int)
	owner := new(int)
	values := map[string]legacy.Text{"action": x("class"), "key": x(""), "toishidden": x(""),
		"getTotal": x(""), "page": x("2"), "id": x("73"), "state": x("1")}
	log := func(value string) { *events = append(*events, value) }
	p := WAPLinkAdminListPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			log("read:" + key.String())
			return values[key.String()], nil
		},
		Query: func() (legacy.Text, error) { log("query"); return x("back"), nil },
		Manager: func(allow, admin, back legacy.Text) error {
			log("manager:" + allow.String())
			if allow.String() != "03" || admin.String() != "class-admin" || back.String() != "back" {
				t.Fatal("complete allow03 manager arguments differ")
			}
			return nil
		},
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			log("class:" + name)
			if name == "adminusername" {
				return model.Admin, nil
			}
			return model.Name, nil
		},
		ClassNumber: func(model *WAPClassModel, name string) (int64, error) {
			log("classnumber:" + name)
			if name != "total" {
				t.Fatal("unexpected class number")
			}
			return model.Total, nil
		},
		SetClassText: func(model *WAPClassModel, name string, value legacy.Text) error {
			log("setclass:" + name)
			switch name {
			case "classname":
				model.Name = value
			case "position":
				model.Position = value
			case "siteimg":
				model.SiteImg = value
			default:
				t.Fatal("unexpected class setter")
			}
			return nil
		},
		SetClassNumber: func(model *WAPClassModel, name string, value int64) error {
			log("setclass:" + name)
			if name != "classid" {
				t.Fatal("unexpected class number setter")
			}
			model.ClassID = value
			return nil
		},
		SiteNumber:   func(model any, name string) (int64, error) { log("site:" + name); return 10, nil },
		ConvertInt32: func(value int64) (int32, error) { log("convert"); return ConvertWAPLinkListInt32(value) },
		Trim: func(value legacy.Text) (legacy.Text, error) {
			log("trim:" + value.String())
			return TrimWAPLinkListText(value)
		},
		NewLink: func(instance legacy.Text) (any, error) {
			log("newlink")
			if instance.String() != "page-instance" {
				t.Fatal("page BLL instance differs")
			}
			return owner, nil
		},
		GetListCount: func(receiver any, condition legacy.Text) (int32, error) {
			log("count")
			if receiver != owner || !slices.Equal(condition, s.Condition) {
				t.Fatal("wrong Count receiver/condition")
			}
			return 21, nil
		},
		ListVo: func(receiver any, size, page int64, condition, fields, order legacy.Text, total int64, orderType int32) ([]*WAPLinkModel, error) {
			log("list")
			if receiver != owner || size != s.PageSize || page != s.CurrentPage || total != s.Total ||
				!slices.Equal(condition, s.Condition) || fields.String() != "*" || order.String() != "id" || orderType != 1 {
				t.Fatal("original ListVo seven arguments differ")
			}
			return []*WAPLinkModel{}, nil
		},
		ParseInt64: func(value legacy.Text) (int64, error) {
			log("parse:" + value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			log("number:" + strconv.FormatInt(value, 10))
			return x(strconv.FormatInt(value, 10)), nil
		},
		CheckFunction: func(function legacy.Text, page int64) error {
			log("function:" + function.String() + ":" + strconv.FormatInt(page, 10))
			if function.String() != "lin" {
				t.Fatal("BBS or other gate substituted")
			}
			return nil
		},
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			log("checkpage")
			return WAPCheckCurrentPage(total, size, page)
		},
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			log("encode:" + value.String())
			return x(legacy.URLEncode(value)), nil
		},
		LinkTOP: func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			log("top")
			if !slices.Equal(url, s.LinkURL) {
				t.Fatal("top baseURL differs")
			}
			return x("TOP"), nil
		},
		Link: func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			log("link")
			return x("PAGE:" + url.String()), nil
		},
		SetTotal: func(site, class legacy.Text, total int64) error {
			log("settotal")
			if !slices.Equal(site, s.SiteID) || !slices.Equal(class, s.ClassID) || total != s.Total {
				t.Fatal("WapTool.setTotal arguments differ")
			}
			return nil
		},
		MainBLL: func(state *WAPLinkAdminListState) (any, error) { log("main"); return state.BLL, nil },
		UpdateSQL: func(receiver any, sql legacy.Text) error {
			log("update:" + sql.String())
			if receiver != s.BLL {
				t.Fatal("wrong MainBLL owner")
			}
			return nil
		},
		ExceptionString: func(err error) (legacy.Text, error) {
			log("exception:" + err.Error())
			return x("EX:" + err.Error()), nil
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) { log("sanitize"); return x("SAFE:" + value.String()), nil },
	}
	return s, p, values
}

func TestWAPLinkAdminListPageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("constructor-defaults", func(t *testing.T) {
		s := NewWAPLinkAdminListState(x("instance"))
		if s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.HTML == nil || s.HTML.Text == nil || len(s.HTML.Text) != 0 || s.List != nil ||
			s.KK != 1 || s.Index != 0 || s.Total != 0 || s.PageSize != 10 || s.CurrentPage != 1 {
			t.Fatal("native field defaults differ")
		}
		for _, value := range []legacy.Text{s.Action, s.LinkURL, s.LinkTOP, s.Condition, s.ERROR, s.Key, s.ToIsHidden} {
			if value == nil || len(value) != 0 {
				t.Fatal("empty strings changed to null")
			}
		}
	})
	t.Run("godel-is-manager03-then-no-op", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("godel")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(events, []string{"read:action", "class:adminusername", "query", "manager:03"}) || s.List != nil || s.Class.Name.String() != "old-class" {
			t.Fatalf("godel mutated page or entered showclass: %v", events)
		}
	})
	t.Run("ordered-showclass-raw-condition-and-url", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["key"], v["toishidden"] = x(" A B "), x(" 0 ")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"read:action", "class:adminusername", "query", "manager:03", "read:key", "read:toishidden", "class:classname", "setclass:classname",
			"trim: A B ", "trim: 0 ", "site:MaxPerPage_Default", "convert", "newlink", "read:getTotal", "count", "read:page", "read:page", "parse:2",
			"function:lin:2", "checkpage", "encode: A B ", "number:21", "top", "link", "list"}
		condition := " userid=1000 and   book_classid=8  and book_title like '% A B %'  and ishidden= 0 "
		url := "PAGE:/base/link/admin_userlistWAP.aspx?action=class&amp;siteid=1000&amp;classid=8&amp;key=+A+B+&amp;toishidden= 0 &amp;getTotal=21&amp;sid=sid-raw"
		if !slices.Equal(events, want) || s.Condition.String() != condition || s.LinkURL.String() != url || s.LinkTOP.String() != "TOP" ||
			s.Class.Name.String() != "\u7ba1\u7406 old-class: A B " || s.Index != 10 || s.List == nil {
			t.Fatalf("events/condition/url/index/list = %v/%q/%q/%d/%v", events, s.Condition.String(), s.LinkURL.String(), s.Index, s.List)
		}
	})
	t.Run("site-only-class-zero-and-no-default-hidden", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		s.ClassID = x("0")
		v["page"] = x("")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Condition.String() != " userid=1000" || s.Class.ClassID != 0 || s.ClassID.String() != "0" || s.Class.Position.String() != "left" ||
			s.Class.SiteImg.String() != "NetImages/no.gif" || s.Class.Name.String() != "\u7ba1\u7406 \u6240\u6709\u53cb\u94fe\u5185\u5bb9:" {
			t.Fatal("site-only branch, class mutations or no-hidden condition differ")
		}
		want := []string{"read:key", "read:toishidden", "setclass:classid", "setclass:position", "setclass:classname", "setclass:siteimg", "trim:", "trim:"}
		if !slices.Equal(events[4:12], want) {
			t.Fatalf("pretry mutations %v", events)
		}
	})
	t.Run("class-zero-comparison-is-exact-string", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		s.ClassID = x("00")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Class.ClassID != 8 || s.Condition.String() != " userid=1000 and   book_classid=00 " {
			t.Fatal("numeric class zero normalization")
		}
	})
	t.Run("gettotal-and-page-repeat-read-before-parse", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		old := p.RequestValue
		reads := map[string]int{}
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "getTotal" || key.String() == "page" {
				events = append(events, "read:"+key.String())
				reads[key.String()]++
				if reads[key.String()] == 1 {
					return x("not-parsed-first"), nil
				}
				if key.String() == "getTotal" {
					return x("31"), nil
				}
				return x("99"), nil
			}
			return old(key)
		}
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if reads["getTotal"] != 2 || reads["page"] != 2 || s.Total != 31 || s.CurrentPage != 4 || s.Index != 30 ||
			!slices.Contains(events, "function:lin:99") || slices.Contains(events, "count") || slices.Contains(events, "parse:not-parsed-first") {
			t.Fatalf("repeat/control-before-clamp differs: %v", events)
		}
	})
	t.Run("zero-total-keeps-page-zero-and-negative-index", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["getTotal"], v["page"] = x("0"), x("")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.CurrentPage != 0 || s.Index != -10 || slices.Contains(events, "settotal") || slices.Contains(events, "classnumber:total") || s.List == nil {
			t.Fatalf("zero-total branch differs %v", events)
		}
	})
	t.Run("settotal-before-list-without-local-total-mutation", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		s.Class.Total = 9
		v["page"] = x("")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Class.Total != 9 || !slices.Equal(events[len(events)-3:], []string{"classnumber:total", "settotal", "list"}) {
			t.Fatalf("setTotal sequence %v", events)
		}
	})
	t.Run("setter-captures-receiver-before-classname-getter", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		original := s.Class
		replacement := &WAPClassModel{Name: x("replacement"), Total: 21}
		old := p.ClassText
		p.ClassText = func(model *WAPClassModel, name string) (legacy.Text, error) {
			value, err := old(model, name)
			if name == "classname" {
				s.Class = replacement
			}
			return value, err
		}
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Class != replacement || replacement.Name.String() != "replacement" || original.Name.String() != "\u7ba1\u7406 old-class:" {
			t.Fatal("setter followed replaced Class")
		}
	})
	t.Run("pretry-null-hidden-retains-class-and-condition", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["key"] = x("raw")
		v["toishidden"] = nil
		s.ERROR = x("old-error")
		err := LoadWAPLinkAdminListPage(s, p)
		if !errors.Is(err, legacy.ErrCLRNullString) || s.ERROR.String() != "old-error" || !strings.Contains(s.Condition.String(), "'%raw%'") ||
			s.Class.Name.String() != "\u7ba1\u7406 old-class:raw" || slices.Contains(events, "newlink") {
			t.Fatalf("pretry failure swallowed: %v/%v", err, events)
		}
	})
	t.Run("single-and-sitewide-actions-have-original-sql", func(t *testing.T) {
		for _, item := range []struct{ action, sql string }{
			{"gocheck", "update wap_link set ishidden=1 where userid=1000 and id=73"},
			{"gotop", "update wap_link set book_top=1 where userid=1000 and id=73"},
			{"gogood", "update wap_link set book_good=1 where userid=1000 and id=73"},
			{"gocheckall", "update wap_link set ishidden=1 where userid=1000 and ishidden <>1"},
		} {
			t.Run(item.action, func(t *testing.T) {
				var events []string
				s, p, v := wapLinkAdminListIncrementFixture(t, &events)
				v["action"] = x(item.action)
				if err := LoadWAPLinkAdminListPage(s, p); err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(events, "update:"+item.sql) || !slices.Contains(events, "read:key") || slices.Contains(events, "manager:01") {
					t.Fatalf("action sequence %v", events)
				}
				parse := []string{"main", "parse:1", "parse:73", "number:1", "number:73", "update:" + item.sql}
				start := 6
				if item.action == "gocheckall" {
					start = 5
					parse = []string{"main", "parse:1", "parse:1", "number:1", "number:1", "update:" + item.sql}
				}
				if !slices.Equal(events[start:start+len(parse)], parse) {
					t.Fatalf("Parse/ObjectConcat/Update order %v", events)
				}
			})
		}
	})
	t.Run("mutation-boxed-format-after-parses-and-saved-site-owner", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gotop")
		owner := s.BLL
		replacement := new(int)
		old := p.ParseInt64
		p.ParseInt64 = func(value legacy.Text) (int64, error) {
			if value.String() == "1" {
				s.SiteID = x("state-site")
				s.BLL = replacement
			}
			if value.String() == "73" {
				s.SiteID = x("id-site")
			}
			return old(value)
		}
		p.UpdateSQL = func(receiver any, sql legacy.Text) error {
			events = append(events, "update:"+sql.String())
			if receiver != owner || sql.String() != "update wap_link set book_top=1 where userid=state-site and id=73" {
				t.Fatal("receiver/site reevaluated after Parse")
			}
			return nil
		}
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if slices.Index(events, "number:1") < slices.Index(events, "parse:73") {
			t.Fatal("format ran before all Object[] operands")
		}
	})
	t.Run("sitewide-reads-state-once-parses-twice", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gocheckall")
		n := 0
		p.ParseInt64 = func(value legacy.Text) (int64, error) {
			if value.String() == "1" {
				n++
				s.SiteID = x(fmt.Sprintf("site%d", n))
				return int64(n), nil
			}
			return legacy.ParseCLRInt64ZhCN(value)
		}
		p.UpdateSQL = func(receiver any, sql legacy.Text) error {
			if sql.String() != "update wap_link set ishidden=1 where userid=site1 and ishidden <>2" {
				t.Fatal(sql.String())
			}
			return nil
		}
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		reads := 0
		for _, event := range events {
			if event == "read:state" {
				reads++
			}
		}
		if reads != 1 || n != 2 || slices.Contains(events, "read:id") {
			t.Fatal("sitewide introduced id/read cache")
		}
	})
	t.Run("mutation-read-errors-are-outside-catch", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gocheck")
		failure := errors.New("read-state")
		old := p.RequestValue
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "state" {
				return nil, failure
			}
			return old(key)
		}
		if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, failure) || slices.Contains(events, "main") || slices.Contains(events, "read:key") || s.ERROR.String() != "" {
			t.Fatalf("read failure caught: %v/%v", err, events)
		}
	})
	t.Run("ordinary-action-catch-sanitized-then-showcatch-replaces", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gocheck")
		p.UpdateSQL = func(any, legacy.Text) error { return errors.New("write-fail") }
		p.NewLink = func(legacy.Text) (any, error) { return nil, errors.New("show-fail") }
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.ERROR.String() != "EX:show-fail" || !slices.Contains(events, "sanitize") || slices.Index(events, "sanitize") > slices.Index(events, "read:key") {
			t.Fatalf("catch/showclass order %v/%q", events, s.ERROR.String())
		}
	})
	t.Run("error-formatter-failure-does-not-assign-or-show", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gogood")
		s.ERROR = x("retained")
		failure := errors.New("formatter")
		p.UpdateSQL = func(any, legacy.Text) error { return errors.New("write-fail") }
		p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, failure }
		if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || slices.Contains(events, "read:key") {
			t.Fatalf("formatter failed nonatomically: %v/%v", err, events)
		}
	})
	t.Run("pending-and-terminal-are-never-caught", func(t *testing.T) {
		for _, stage := range []string{"show", "mutation"} {
			t.Run(stage, func(t *testing.T) {
				for _, kind := range []string{"link", "base", "terminal"} {
					t.Run(kind, func(t *testing.T) {
						var events []string
						s, p, v := wapLinkAdminListIncrementFixture(t, &events)
						s.ERROR = x("retained")
						failure := error(fmt.Errorf("%w: nested", ErrWAPLinkPending))
						if kind == "base" {
							failure = fmt.Errorf("%w: nested", ErrWAPLoadBodyPending)
						}
						if kind == "terminal" {
							failure = errors.New("terminal")
							p.IsTerminal = func(err error) bool { return errors.Is(err, failure) }
						}
						if stage == "mutation" {
							v["action"] = x("gocheck")
							p.UpdateSQL = func(any, legacy.Text) error { return failure }
						} else {
							p.NewLink = func(legacy.Text) (any, error) { return nil, failure }
						}
						if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || slices.Contains(events, "sanitize") {
							t.Fatalf("pending/terminal caught %v/%v", err, events)
						}
						for _, event := range events {
							if strings.HasPrefix(event, "exception:") {
								t.Fatal("unqualified native exception string invented")
							}
						}
					})
				}
			})
		}
	})
	t.Run("failed-settotal-retains-earlier-link-and-old-list", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["page"] = x("")
		s.Class.Total = 1
		old := &WAPLinkModel{ID: 88}
		s.List = []*WAPLinkModel{old}
		p.SetTotal = func(legacy.Text, legacy.Text, int64) error { return errors.New("settotal-fail") }
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.List[0] != old || s.ERROR.String() != "EX:settotal-fail" || s.LinkTOP.String() != "TOP" || !strings.HasPrefix(s.LinkURL.String(), "PAGE:") || slices.Contains(events, "list") {
			t.Fatal("caught query failure rolled back or committed List")
		}
	})
	t.Run("failed-rhs-does-not-overwrite-total", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		s.Total = 99
		v["getTotal"] = x("invalid")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Total != 99 || !strings.HasPrefix(s.ERROR.String(), "EX:") || slices.Contains(events, "function:lin:2") {
			t.Fatal("failed Total RHS committed zero")
		}
	})
	t.Run("case-sensitive-action-does-not-toggle", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("GOCHECK")
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(events, "main") || slices.Contains(events, "read:id") || !slices.Contains(events, "list") {
			t.Fatal("case folding introduced action mutation")
		}
	})
	t.Run("admin-is-read-before-query-can-replace-class", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("godel")
		p.Query = func() (legacy.Text, error) { s.Class = &WAPClassModel{Admin: x("replacement")}; return x("back"), nil }
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("unicode-edge-trim-stays-pending-before-query", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		p.Trim = nil
		v["key"] = x("\u3000key")
		if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, ErrWAPLinkPending) || slices.Contains(events, "newlink") || s.ERROR.String() != "" {
			t.Fatalf("Unicode Trim silently broadened: %v", err)
		}
	})
	t.Run("default-class-and-numeric-adapters", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		s.ClassID = x("0")
		v["page"], v["getTotal"] = x(""), x("21")
		p.ClassText, p.ClassNumber, p.SetClassText, p.SetClassNumber = nil, nil, nil, nil
		p.ParseInt64, p.Int64Text, p.ConvertInt32, p.Trim, p.URLEncode = nil, nil, nil, nil, nil
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Class.ClassID != 0 || s.Class.Position.String() != "left" || s.Class.SiteImg.String() != "NetImages/no.gif" ||
			s.Class.Name.String() != "\u7ba1\u7406 \u6240\u6709\u53cb\u94fe\u5185\u5bb9:" || s.Total != 21 || s.CurrentPage != 1 || s.List == nil {
			t.Fatal("default adapters substituted public/BBS semantics")
		}
	})
	t.Run("typed-null-main-receiver-is-checked-after-sql-rhs", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["action"] = x("gotop")
		s.BLL = (*int)(nil)
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(events, "parse:73") || !slices.Contains(events, "number:73") || !slices.Contains(events, "sanitize") ||
			!slices.Contains(events, "list") || !strings.HasPrefix(s.ERROR.String(), "SAFE:EX:") {
			t.Fatalf("null callvirt receiver checked too early: %v", events)
		}
		for _, event := range events {
			if strings.HasPrefix(event, "update:") {
				t.Fatal("null receiver reached UpdateSQL")
			}
		}
	})
	t.Run("maxperpage-overflow-is-caught-without-page-size-store", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		s.PageSize = 77
		p.SiteNumber = func(any, string) (int64, error) { return 1 << 31, nil }
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.PageSize != 77 || !strings.HasPrefix(s.ERROR.String(), "EX:") || slices.Contains(events, "newlink") {
			t.Fatal("Convert.ToInt32 failure committed page size or constructed BLL")
		}
	})
	t.Run("base-url-snapshots-operands-around-encode-and-format", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		p.URLEncode = func(legacy.Text) (legacy.Text, error) {
			s.SiteID, s.ClassID, s.ToIsHidden, s.SID = x("new-site"), x("new-class"), x("raw-hidden"), x("new-sid")
			return x("encoded-key"), nil
		}
		p.Int64Text = func(value int64) (legacy.Text, error) {
			s.ToIsHidden, s.SID, s.HTTPStart = x("late-hidden"), x("late-sid"), x("/late/")
			return x(strconv.FormatInt(value, 10)), nil
		}
		if err := LoadWAPLinkAdminListPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := "PAGE:/base/link/admin_userlistWAP.aspx?action=class&amp;siteid=1000&amp;classid=8&amp;key=encoded-key&amp;toishidden=raw-hidden&amp;getTotal=21&amp;sid=new-sid"
		if s.LinkURL.String() != want {
			t.Fatalf("URL operands read out of CLR order: %q", s.LinkURL.String())
		}
	})
	t.Run("showcatch-exception-string-failure-retains-error", func(t *testing.T) {
		var events []string
		s, p, _ := wapLinkAdminListIncrementFixture(t, &events)
		s.ERROR = x("retained")
		failure := errors.New("exception-string")
		p.NewLink = func(legacy.Text) (any, error) { return nil, errors.New("show-fail") }
		p.ExceptionString = func(error) (legacy.Text, error) { return nil, failure }
		if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" {
			t.Fatal("failed catch RHS overwrote ERROR")
		}
	})
	t.Run("class-total-storage-pending-does-not-become-native-error", func(t *testing.T) {
		var events []string
		s, p, v := wapLinkAdminListIncrementFixture(t, &events)
		v["page"] = x("")
		s.Class.Total = 1
		s.ERROR = x("retained")
		failure := fmt.Errorf("%w: storage acceptance", ErrWAPClassTotalPending)
		p.SetTotal = func(legacy.Text, legacy.Text, int64) error { return failure }
		if err := LoadWAPLinkAdminListPage(s, p); !errors.Is(err, failure) || s.ERROR.String() != "retained" || slices.Contains(events, "list") {
			t.Fatal("missing class-total capability was formatted as an ordinary exception")
		}
		for _, event := range events {
			if strings.HasPrefix(event, "exception:") {
				t.Fatal("pending was presented as native ERROR")
			}
		}
	})
}
