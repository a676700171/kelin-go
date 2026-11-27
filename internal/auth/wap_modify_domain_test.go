package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type domainPageFixture struct {
	s      *WAPModifyDomainState
	p      WAPModifyDomainPageSteps
	values map[string]legacy.Text
	events []string
	count  int32
	root   *WAPAdminDomainModel
	loaded *WAPAdminDomainModel
	cache  string
	sql    legacy.Text
}

func newDomainPageFixture(t *testing.T) *domainPageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPModifyDomainState(func(legacy.Text) (legacy.Text, error) { return x("saved-domain"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.UserID, s.SiteID = x("007"), x(" +001000 ")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	f := &domainPageFixture{s: s, values: map[string]legacy.Text{"action": x("gomod"), "domain": x(" \u2000WWW.EXAMPLE.TEST\u2000 ")}, root: &WAPAdminDomainModel{Domain: x("root.test"), IsUseDNS: 1}, loaded: &WAPAdminDomainModel{Domain: x("stored.test")}, cache: "cached-default"}
	owner := &struct{}{}
	f.p = WAPModifyDomainPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+k.String())
			return f.values[k.String()], nil
		},
		IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if id.String() != "007" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
				t.Fatal(id, level, admin, back)
			}
			return nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-bll")
			if instance.String() != "saved-domain" {
				t.Fatal(instance)
			}
			return owner, nil
		},
		ServerVariable: func(k legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "host:"+k.String())
			if k.String() != "LOCAL_ADDR" {
				t.Fatal(k)
			}
			return x("127.0.0.1"), nil
		},
		KLVersion: func() (legacy.Text, error) { f.events = append(f.events, "version"); return x("3"), nil },
		GetModelWhere: func(receiver any, where legacy.Text) (*WAPAdminDomainModel, error) {
			f.events = append(f.events, "reload")
			if receiver != owner || where.String() != " id<>1 and  siteid=1000" {
				t.Fatal(receiver, where)
			}
			return f.loaded, nil
		},
		ResetDefaultDomain: func() error { f.events = append(f.events, "reset-cache"); f.cache = ""; return nil },
		GetModelID: func(receiver any, id int64) (*WAPAdminDomainModel, error) {
			f.events = append(f.events, "root")
			if receiver != owner || id != 1 {
				t.Fatal(receiver, id)
			}
			return f.root, nil
		},
		IsExistString: func(domain, root legacy.Text) (bool, error) {
			f.events = append(f.events, "exists-string")
			if root.String() != "root.test" {
				t.Fatal(root)
			}
			return false, nil
		},
		IndexOf: func(source, key legacy.Text) (int, error) {
			f.events = append(f.events, "index")
			return strings.Index(source.String(), key.String()), nil
		},
		IsExistBinDomain: func(site, domain legacy.Text) (bool, error) {
			f.events = append(f.events, "static-binary")
			if site.String() != " +001000 " {
				t.Fatal(site)
			}
			return false, nil
		},
		GetListCount: func(receiver any, where legacy.Text) (int32, error) {
			f.events = append(f.events, "count")
			if receiver != owner || where.String() != " id<>1 and siteid= +001000 " {
				t.Fatal(receiver, where)
			}
			return f.count, nil
		},
		UpdateSQL: func(sql legacy.Text) error { f.events = append(f.events, "main-write"); f.sql = sql; return nil },
		ExceptionText: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("full-native"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error-format")
			return append(x("formatted:"), v...), nil
		},
	}
	return f
}

func TestWAPModifyDomainConstructorAndLifecycleNull(t *testing.T) {
	var events []string
	base := newWAPBaseState()
	s, err := newWAPModifyDomainState(&wapModifyDomainConstructorHooks{
		Config: func(k legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+k.String())
			return legacy.TextFromString("saved"), nil
		},
		Store: func(s *WAPModifyDomainState, key string, v legacy.Text) error {
			events = append(events, key)
			if s.WAPLoadBodyState != nil || v == nil {
				t.Fatal(key, s)
			}
			return nil
		},
		Bool: func(s *WAPModifyDomainState, key string, v bool) error {
			events = append(events, key)
			if key != "pd" || v || s.PD || s.UnusedFlag || s.WAPLoadBodyState != nil {
				t.Fatal(s)
			}
			return nil
		},
		Base: func(*WAPModifyDomainState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			return base, nil
		},
	})
	if err != nil || s.WAPLoadBodyState != base || !reflect.DeepEqual(events, []string{"config:InstanceName", "a", "INFO", "ERROR", "action", "domain", "c", "hostIP", "pd", "base"}) {
		t.Fatal(err, events)
	}
	failure := errors.New("config failed")
	s, err = NewWAPModifyDomainState(func(legacy.Text) (legacy.Text, error) { return nil, failure })
	if err != failure || s.INFO != nil || s.WAPLoadBodyState != nil {
		t.Fatal(err, s)
	}
	if err := LoadWAPModifyDomain(nil, WAPHomepageSteps{}, WAPModifyDomainPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPModifyDomainAdmissionOrderingAndNoEarlyCatch(t *testing.T) {
	f := newDomainPageFixture(t)
	failure := errors.New("original manager/password ended")
	f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error {
		f.events = append(f.events, "manager")
		return failure
	}
	if err := LoadWAPModifyDomainPage(f.s, f.p); err != failure || !reflect.DeepEqual(f.events, []string{"request:action", "manager"}) || f.cache != "cached-default" {
		t.Fatal(err, f.events)
	}
}

func TestWAPModifyDomainReadVariantsAndLiveVersion(t *testing.T) {
	for _, version := range []string{"2", "3", "1", "", "03"} {
		for _, action := range []legacy.Text{nil, {}, legacy.TextFromString("GOMOD"), legacy.TextFromString("gomod ")} {
			f := newDomainPageFixture(t)
			f.values["action"] = action
			calls := 0
			f.p.KLVersion = func() (legacy.Text, error) { calls++; return legacy.TextFromString(version), nil }
			f.loaded = nil
			if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || f.s.PD != (version != "2" && version != "3") || f.s.Domain == nil || len(f.s.Domain) != 0 || f.cache != "cached-default" || f.sql != nil {
				t.Fatal(version, err, f.s)
			}
			wantCalls := 2
			if version == "2" {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatal(version, calls)
			}
		}
	}
	f := newDomainPageFixture(t)
	f.s.PD = true
	f.p.KLVersion = func() (legacy.Text, error) { return legacy.TextFromString("2"), nil }
	if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || !f.s.PD || f.sql == nil || f.s.INFO.String() != "ADDOK" {
		t.Fatal("display PD incorrectly blocked mutation/reset", err, f.s)
	}
}

func TestWAPModifyDomainAddUpdateDeleteRawSQLAndReload(t *testing.T) {
	for _, kind := range []string{"add", "update", "delete", "negative-count"} {
		f := newDomainPageFixture(t)
		if kind == "update" {
			f.count = 3
		}
		if kind == "negative-count" {
			f.count = -7
		}
		if kind == "delete" {
			f.values["domain"] = legacy.TextFromString(" \t\r\n ")
		}
		if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || f.s.Domain.String() != "stored.test" || f.cache != "" || f.s.HostIP.String() != "127.0.0.1" {
			t.Fatal(kind, err, f.s)
		}
		want := "insert into [domainname] (domain,realpath,title,siteimg,siteid) values ('www.example.test','http://www.example.test/wapindex.aspx?siteid= +001000 ','007',getdate(), +001000 )"
		info := "ADDOK"
		if kind == "update" {
			want = "Update [domainname] set domain='www.example.test',realpath='http://www.example.test/wapindex.aspx?siteid= +001000 ',title='007' where id<>1 and siteid= +001000 "
			info = "UPOK"
		}
		if kind == "delete" {
			want = "delete from  [domainname]  where id<>1 and  siteid= +001000 "
			info = "UPOK"
		}
		if f.sql.String() != want || f.s.SQL.String() != want || f.s.INFO.String() != info || f.s.ERROR.String() != "" {
			t.Fatal(kind, f.sql, f.s)
		}
		if strings.Count(strings.Join(f.events, ","), "main-write") != 1 || f.events[len(f.events)-1] != "reload" || kind == "delete" && strings.Contains(strings.Join(f.events, ","), "count") {
			t.Fatal(kind, f.events)
		}
	}
	f := newDomainPageFixture(t)
	f.values["domain"] = legacy.TextFromString("X'\\\x00.TEST")
	f.loaded = nil
	if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || f.s.Domain.String() != "x'\\\x00.test" || !strings.Contains(f.sql.String(), "'x'\\\x00.test'") {
		t.Fatal("raw SQL/domain was sanitized or canonicalized", err, f.sql)
	}
}

func TestWAPModifyDomainValidationShortCircuit(t *testing.T) {
	for _, stage := range []string{"helper", "index", "binary", "closed"} {
		f := newDomainPageFixture(t)
		switch stage {
		case "helper":
			f.p.IsExistString = func(legacy.Text, legacy.Text) (bool, error) { return true, nil }
			f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { t.Fatal("index after helper duplicate"); return 0, nil }
		case "index":
			f.p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, nil }
			f.p.IsExistBinDomain = func(legacy.Text, legacy.Text) (bool, error) {
				t.Fatal("binary after root duplicate")
				return false, nil
			}
		case "binary":
			f.p.IsExistBinDomain = func(legacy.Text, legacy.Text) (bool, error) { return true, nil }
			f.p.ModelNumber = func(*WAPAdminDomainModel, string) (int64, error) {
				t.Fatal("DNS after binary duplicate")
				return 0, nil
			}
		case "closed":
			f.root.IsUseDNS = 2
		}
		if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || f.s.Domain.String() != "stored.test" || f.cache != "" || f.sql != nil {
			t.Fatal(stage, err, f.s)
		}
		want := "HASEXIST"
		if stage == "closed" {
			want = "CLOSE"
		}
		if f.s.INFO.String() != want || f.events[len(f.events)-1] != "reload" {
			t.Fatal(stage, f.s.INFO, f.events)
		}
	}
}

func TestWAPModifyDomainCatchPreservesCacheCommitAndReload(t *testing.T) {
	for _, stage := range []string{"cache", "domain-null", "root", "count", "write"} {
		f := newDomainPageFixture(t)
		failure := errors.New(stage)
		switch stage {
		case "cache":
			f.p.ResetDefaultDomain = func() error { f.cache = ""; return failure }
		case "domain-null":
			f.values["domain"] = nil
		case "root":
			f.p.GetModelID = func(any, int64) (*WAPAdminDomainModel, error) { return nil, failure }
		case "count":
			f.p.GetListCount = func(any, legacy.Text) (int32, error) { return 0, failure }
		case "write":
			write := f.p.UpdateSQL
			f.p.UpdateSQL = func(sql legacy.Text) error { _ = write(sql); return failure }
		}
		if err := LoadWAPModifyDomainPage(f.s, f.p); err != nil || f.cache != "" || f.s.Domain.String() != "stored.test" || f.s.INFO.String() != "" || f.s.ERROR.String() != "formatted:full-native" || f.events[len(f.events)-1] != "reload" || (f.sql != nil) != (stage == "write") {
			t.Fatal(stage, err, f.s, f.events)
		}
	}
}

func TestWAPModifyDomainOutsideCatchAndPendingNotNativeSuccess(t *testing.T) {
	f := newDomainPageFixture(t)
	failure := errors.New("post-write lookup failed")
	f.p.GetModelWhere = func(any, legacy.Text) (*WAPAdminDomainModel, error) { return nil, failure }
	if err := LoadWAPModifyDomainPage(f.s, f.p); err != failure || f.s.INFO.String() != "ADDOK" || f.s.ERROR.String() != "" || f.sql == nil || f.cache != "" {
		t.Fatal(err, f.s)
	}
	f = newDomainPageFixture(t)
	f.p.UpdateSQL = nil
	if err := LoadWAPModifyDomainPage(f.s, f.p); !errors.Is(err, ErrWAPModifyDomainPending) || f.s.INFO.String() != "" || f.s.ERROR.String() != "" || f.s.Domain.String() != "www.example.test" {
		t.Fatal("pending became a successful native catch/reload", err, f.s)
	}
}

func TestWAPDomainIsExistStringOriginalTwoEntriesAndLeadingPipe(t *testing.T) {
	index := func(a, b legacy.Text) (int, error) {
		if a == nil || b == nil {
			return 0, legacy.ErrCLRNullString
		}
		return strings.Index(a.String(), b.String()), nil
	}
	for _, v := range []struct {
		search, key string
		want        bool
	}{{"target", "first|second|target", false}, {"second", "first|second|target", true}, {"target", "|target", false}, {"x|target", "|target", true}, {"nothing", "first||target", true}, {"nothing", "first|", true}, {"x", "", true}} {
		got, err := WAPDomainIsExistString(legacy.TextFromString(v.search), legacy.TextFromString(v.key), index)
		if err != nil || got != v.want {
			t.Fatal(v, got, err)
		}
	}
	if _, err := WAPDomainIsExistString(nil, nil, index); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := WAPDomainIsExistString(legacy.Text{}, legacy.Text{}, nil); !errors.Is(err, ErrWAPModifyDomainPending) {
		t.Fatal(err)
	}
	calls := 0
	if _, err := WAPDomainIsExistString(legacy.Text{}, legacy.TextFromString("no-delimiter"), func(legacy.Text, legacy.Text) (int, error) {
		calls++
		if calls == 1 {
			return 2, nil
		}
		return -1, nil
	}); !errors.Is(err, ErrWAPDomainStringSplitIndex) {
		t.Fatal("split indexed beyond original array without error", err)
	}
}
