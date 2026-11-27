package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkReturnFixture struct {
	s              *WAPLinkReturnState
	p              WAPLinkReturnSteps
	id, ip, flag   legacy.Text
	events, writes []string
	cookie, target string
	data           any
	count          int32
	class, small   any
}

func newLinkReturnFixture(t *testing.T) *linkReturnFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &linkReturnFixture{s: NewWAPLinkReturnState(x("link-instance")), id: x("2000_9_extra"), ip: x("127.0.0.9"), flag: x("old,"), data: "data", count: 1, class: x("42"), small: x("raw-config")}
	f.p = WAPLinkReturnSteps{
		QueryGet: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "query:"+key.String())
			return f.id, nil
		},
		ServerVariable: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "server:"+key.String())
			switch key.String() {
			case "REMOTE_ADDR":
				return f.ip, nil
			case "HTTP_X_FORWARDED_FOR":
				return x("proxy, chain"), nil
			case "HTTP_HOST":
				return x("local.test:8080"), nil
			}
			t.Fatal(key)
			return nil, nil
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric:"+value.String())
			return legacy.CLRIsNumericZhCN(value)
		},
		GetFlag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			if user.String() != "0" {
				t.Fatal(user)
			}
			f.events = append(f.events, "flag:"+site.String()+":"+user.String()+":"+ip.String())
			return f.flag, nil
		},
		// Control-flow callback, not a replacement for the production CLR engine.
		IndexOf: func(value, needle legacy.Text) (int, error) {
			f.events = append(f.events, "index:"+needle.String())
			if value == nil {
				return -1, legacy.ErrCLRNullString
			}
			return strings.Index(value.String(), needle.String()), nil
		},
		Connection: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "connection:"+instance.String())
			return "connection", nil
		},
		ExecuteQuery: func(owner any, sql legacy.Text) (int64, error) {
			if owner != "connection" {
				t.Fatal(owner)
			}
			f.events = append(f.events, "write")
			f.writes = append(f.writes, sql.String())
			return 1, nil
		},
		ExecuteDataset: func(owner any, kind int32, sql legacy.Text) (any, error) {
			if owner != "connection" || kind != 1 {
				t.Fatal(owner, kind)
			}
			f.events = append(f.events, "dataset:"+sql.String())
			return f.data, nil
		},
		Dataset: WAPLinkReturnDatasetSteps{
			Tables: func(v any) (any, error) {
				if v != f.data {
					t.Fatal(v)
				}
				f.events = append(f.events, "tables")
				return "tables", nil
			},
			Table: func(v any, i int32) (any, error) {
				if v != "tables" || i != 0 {
					t.Fatal(v, i)
				}
				f.events = append(f.events, "table:0")
				return "table", nil
			},
			Rows: func(v any) (any, error) {
				if v != "table" {
					t.Fatal(v)
				}
				f.events = append(f.events, "rows")
				return "rows", nil
			},
			Count: func(v any) (int32, error) {
				if v != "rows" {
					t.Fatal(v)
				}
				f.events = append(f.events, "count")
				return f.count, nil
			},
			Row: func(v any, i int32) (any, error) {
				if v != "rows" || i != 0 {
					t.Fatal(v, i)
				}
				f.events = append(f.events, "row:0")
				return "row", nil
			},
			Cell: func(v any, key legacy.Text) (any, error) {
				if v != "row" {
					t.Fatal(v)
				}
				f.events = append(f.events, "cell:"+key.String())
				if key.String() == "classid" {
					return f.class, nil
				}
				return f.small, nil
			},
			ToString: func(v any) (legacy.Text, error) { f.events = append(f.events, "string"); return v.(legacy.Text), nil },
		},
		SiteDefault: func(value legacy.Text, slot int64) (legacy.Text, error) {
			if value.String() != "raw-config" || slot != 5 {
				t.Fatal(value, slot)
			}
			f.events = append(f.events, "default:5")
			return x("1"), nil
		},
		ClearCookie: func(name legacy.Text) error {
			f.events = append(f.events, "cookie")
			f.cookie = name.String()
			return nil
		},
		Transfer: func(target legacy.Text) error {
			f.events = append(f.events, "transfer")
			f.target = target.String()
			return nil
		},
	}
	return f
}

func loadLinkReturnFixture(t *testing.T, f *linkReturnFixture) {
	t.Helper()
	if err := LoadWAPLinkReturn(f.s, f.p); err != nil {
		t.Fatal(err, f.s, f.events)
	}
}

func TestWAPLinkReturnIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("two-independent-writes-and-fresh-dataset-getters", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		loadLinkReturnFixture(t, f)
		want := []string{"query:id", "numeric:2000", "numeric:9", "server:REMOTE_ADDR", "flag:2000:0:127.0.0.9", "index:LINKBACK9", "connection:link-instance", "write", "connection:link-instance", "write", "connection:link-instance",
			"dataset:select classid,smallimg from [class] where classid =(select top 1 book_classid from wap_link where id=9)", "tables", "table:0", "rows", "count", "tables", "table:0", "rows", "row:0", "cell:classid", "string", "tables", "table:0", "rows", "row:0", "cell:smallimg", "string", "default:5", "server:HTTP_HOST", "cookie", "transfer"}
		writes := []string{"update wap_link set book_re=book_re+1,last_time=getdate() where id=9", "update [fcount] set SubMoneyFlag='old,LINKBACK9,' where fip='127.0.0.9' and fuserid=2000 and userid=0"}
		if !reflect.DeepEqual(f.events, want) || !reflect.DeepEqual(f.writes, writes) || f.s.ID.String() != "9" || f.s.SiteID.String() != "2000" || f.target != "/wapindex.aspx?siteid=2000&classid=42" || f.cookie != "sidlocal" {
			t.Fatal(f.s, f.events, f.writes, f.cookie, f.target)
		}
	})
	t.Run("existing-substring-skips-only-writes", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		f.flag = x("prefixLINKBACK90,not-an-exact-token")
		loadLinkReturnFixture(t, f)
		if len(f.writes) != 0 || f.target != "/wapindex.aspx?siteid=2000&classid=42" || strings.Count(strings.Join(f.events, "/"), "connection:link-instance") != 1 {
			t.Fatal(f.events, f.writes, f.target)
		}
	})
	t.Run("exact-empty-ip-only-xff-fallback", func(t *testing.T) {
		for _, ip := range []legacy.Text{nil, x(""), x(" ")} {
			f := newLinkReturnFixture(t)
			f.ip = ip
			loadLinkReturnFixture(t, f)
			hasXFF := strings.Contains(strings.Join(f.events, "/"), "server:HTTP_X_FORWARDED_FOR")
			if hasXFF != (ip != nil && len(ip) == 0) {
				t.Fatal(ip, f.events)
			}
		}
	})
	t.Run("missing-and-invalid-id-normalize-parts-independently", func(t *testing.T) {
		for _, id := range []legacy.Text{nil, x("bad_bad"), x("2000_bad"), x("bad_9")} {
			f := newLinkReturnFixture(t)
			f.id, f.data = id, nil
			loadLinkReturnFixture(t, f)
			wantSite, wantID := "0", "0"
			if id.String() == "2000_bad" {
				wantSite = "2000"
			}
			if id.String() == "bad_9" {
				wantID = "9"
			}
			if f.s.SiteID.String() != wantSite || f.s.ID.String() != wantID || f.target != "/wapindex.aspx?siteid="+wantSite || len(f.writes) != 2 {
				t.Fatal(id, f.s, f.target, f.writes)
			}
		}
	})
	t.Run("second-write-error-keeps-first-and-only-site-falls-back", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		original := f.p.ExecuteQuery
		f.p.ExecuteQuery = func(owner any, sql legacy.Text) (int64, error) {
			if len(f.writes) == 1 {
				f.events = append(f.events, "second-write-fail")
				return 0, errors.New("flag write")
			}
			return original(owner, sql)
		}
		loadLinkReturnFixture(t, f)
		if len(f.writes) != 1 || f.s.SiteID.String() != "1000" || f.s.ID.String() != "9" || f.s.LinkID.String() != "9" || f.target != "/wapindex.aspx?siteid=1000" || f.cookie != "sidlocal" || strings.Contains(strings.Join(f.events, "/"), "dataset:") {
			t.Fatal(f.s, f.writes, f.events, f.target)
		}
	})
	t.Run("dataset-null-empty-and-broken-collection-cutoffs", func(t *testing.T) {
		for _, mode := range []string{"null", "typed-null", "empty", "missing-table"} {
			f := newLinkReturnFixture(t)
			site := "2000"
			switch mode {
			case "null":
				f.data = nil
			case "typed-null":
				f.data = (*struct{})(nil)
			case "empty":
				f.count = 0
			case "missing-table":
				f.p.Dataset.Table = func(_ any, _ int32) (any, error) { return nil, errors.New("table index") }
				site = "1000"
			}
			loadLinkReturnFixture(t, f)
			if len(f.writes) != 2 || f.target != "/wapindex.aspx?siteid="+site || f.s.GoClassID.String() != "0" || strings.Contains(strings.Join(f.events, "/"), "cell:") {
				t.Fatal(mode, f.s, f.events, f.target)
			}
		}
	})
	t.Run("smallimg-null-keeps-earlier-class-assignment", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		f.small = nil
		loadLinkReturnFixture(t, f)
		if f.s.GoClassID.String() != "42" || f.s.GoFlag.String() != "0" || f.s.SiteID.String() != "1000" || f.target != "/wapindex.aspx?siteid=1000" {
			t.Fatal(f.s, f.events, f.target)
		}
	})
	t.Run("site-default-error-keeps-raw-goflag-and-class", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		f.small = x("1")
		f.p.SiteDefault = func(_ legacy.Text, _ int64) (legacy.Text, error) { return nil, errors.New("site default") }
		loadLinkReturnFixture(t, f)
		if f.s.GoFlag.String() != "1" || f.s.GoClassID.String() != "42" || f.target != "/wapindex.aspx?siteid=1000&classid=42" || len(f.writes) != 2 {
			t.Fatal(f.s, f.target)
		}
	})
	t.Run("host-null-outside-fallback-catch", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		original := f.p.ServerVariable
		f.p.ServerVariable = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "HTTP_HOST" {
				return nil, nil
			}
			return original(key)
		}
		if err := LoadWAPLinkReturn(f.s, f.p); err != legacy.ErrCLRNullString || f.s.SiteID.String() != "2000" || f.cookie != "" || f.target != "" || len(f.writes) != 2 {
			t.Fatal(err, f.s, f.target)
		}
	})
	t.Run("cookie-error-not-swallowed-or-transferred", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		failure := errors.New("cookie")
		f.p.ClearCookie = func(name legacy.Text) error { f.cookie = name.String(); return failure }
		if err := LoadWAPLinkReturn(f.s, f.p); err != failure || f.s.SiteID.String() != "2000" || f.target != "" || f.cookie != "sidlocal" {
			t.Fatal(err, f.s, f.target)
		}
	})
	t.Run("transfer-error-not-fallback-or-redirect", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		failure := errors.New("transfer")
		f.p.Transfer = func(target legacy.Text) error { f.target = target.String(); return failure }
		if err := LoadWAPLinkReturn(f.s, f.p); err != failure || f.s.SiteID.String() != "2000" || f.target != "/wapindex.aspx?siteid=2000&classid=42" || f.cookie != "sidlocal" {
			t.Fatal(err, f.s, f.target)
		}
	})
	t.Run("pending-storage-not-disguised-as-fallback", func(t *testing.T) {
		f := newLinkReturnFixture(t)
		f.p.ExecuteQuery = nil
		if err := LoadWAPLinkReturn(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || f.s.SiteID.String() != "2000" || f.cookie != "" || f.target != "" {
			t.Fatal(err, f.s, f.events)
		}
	})
}
