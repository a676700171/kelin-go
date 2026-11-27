package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type styleWriteOpenProbe struct {
	events *[]string
	name   string
	err    error
}

func (p *styleWriteOpenProbe) Driver() driver.Driver { return p }
func (p *styleWriteOpenProbe) Open(string) (driver.Conn, error) {
	return nil, errors.New("style unit test forbids legacy driver.Open")
}
func (p *styleWriteOpenProbe) Connect(context.Context) (driver.Conn, error) {
	*p.events = append(*p.events, p.name)
	return nil, p.err
}

func styleWriteProbePool(t *testing.T, events *[]string, name string, failure error) *sql.DB {
	t.Helper()
	db := sql.OpenDB(&styleWriteOpenProbe{events: events, name: name, err: failure})
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestWapIndexEditStyleWriteFreshConfigurationAndRawInstance(t *testing.T) {
	instances := []legacy.Text{nil, {}, {'x', 0xd800, '\'', 0, 0xdc00}, legacy.TextFromString("later")}
	var events []string
	configurationReads, resolves := 0, 0
	runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		events = append(events, "resolve")
		if !reflect.DeepEqual(instance, instances[resolves]) {
			t.Fatal("fresh config raw UTF16/null/empty was normalized or cached", instance, instances[resolves])
		}
		resolves++
		return nil, nil
	}}
	configuration := func(key legacy.Text) (legacy.Text, error) {
		events = append(events, "config")
		if !reflect.DeepEqual(key, legacy.TextFromString("InstanceName")) {
			t.Fatal("WapTool setter requested a different original app-setting key", key)
		}
		value := instances[configurationReads]
		configurationReads++
		return value, nil
	}
	for _, site := range []int64{1000, 0, -1, 1000} {
		if err := runtime.SetWapIndexEditDefaultStyle(context.Background(), configuration, 7, site); !errors.Is(err, auth.ErrWapIndexEditStylePending) {
			t.Fatal("null resolved owner became a successful setter or fallback", err)
		}
	}
	if configurationReads != 4 || resolves != 4 || !reflect.DeepEqual(events, []string{"config", "resolve", "config", "resolve", "config", "resolve", "config", "resolve"}) {
		t.Fatal("each tool invocation must read Config and construct a fresh DAL", configurationReads, resolves, events)
	}
}

func TestWapIndexEditStyleWriteFailureSequence(t *testing.T) {
	configFailure, providerFailure, openFailure := errors.New("config probe"), errors.New("provider probe"), errors.New("open probe")
	for _, scenario := range []struct {
		name                  string
		configErr, resolveErr error
		want                  error
		events                []string
	}{
		{"config", configFailure, nil, configFailure, []string{"config"}},
		{"provider", nil, providerFailure, providerFailure, []string{"config", "resolve"}},
		{"open", nil, nil, openFailure, []string{"config", "resolve", "open"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var events []string
			pool := styleWriteProbePool(t, &events, "open", openFailure)
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				events = append(events, "resolve")
				if !reflect.DeepEqual(instance, legacy.Text{0xd800, 0}) {
					t.Fatal("constructor raw InstanceName changed", instance)
				}
				return &WAPBLLConnection{CommandDB: pool}, scenario.resolveErr
			}}
			err := runtime.SetWapIndexEditDefaultStyle(context.Background(), func(key legacy.Text) (legacy.Text, error) {
				events = append(events, "config")
				return legacy.Text{0xd800, 0}, scenario.configErr
			}, 7, 1000)
			if !errors.Is(err, scenario.want) || !reflect.DeepEqual(events, scenario.events) {
				t.Fatal("config/constructor/provider/Open failure precedence changed", err, events, scenario.events)
			}
		})
	}
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{}, providerFailure }}
	if dal, err := runtime.NewWapIndexEditStyleDAL(nil); dal != nil || !errors.Is(err, providerFailure) {
		t.Fatal("failed provider returned a partially constructed owner", dal, err)
	}
}

func TestWapIndexEditStyleWriteSavedProviderCopyAndIdentity(t *testing.T) {
	var events []string
	failureA, failureB := errors.New("saved open A"), errors.New("saved open B")
	poolA := styleWriteProbePool(t, &events, "open:A", failureA)
	poolB := styleWriteProbePool(t, &events, "open:B", failureB)
	identity := legacy.Text{'A', 0xd800, '\'', 0, 0xdc00}
	originalIdentity := append(legacy.Text{}, identity...)
	provider := &WAPBLLConnection{Users: Users{DB: poolA, Timeout: time.Second}, CommandDB: poolA, Identity: identity, userVisitWriteFoundRows: true}
	resolves := 0
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return provider, nil }}
	a, err := runtime.NewWapIndexEditStyleDAL(legacy.TextFromString("A"))
	if err != nil || a == nil || !a.resolved {
		t.Fatal("initial independent DAL construction failed", a, err)
	}
	identity[0] = 'X'
	provider.Users, provider.CommandDB, provider.Identity, provider.userVisitWriteFoundRows = Users{DB: poolB, Timeout: 2 * time.Second}, poolB, legacy.Text{0xdc00, 'B'}, false
	b, err := runtime.NewWapIndexEditStyleDAL(legacy.TextFromString("B"))
	if err != nil || b == nil || b == a || !b.resolved || resolves != 2 {
		t.Fatal("fresh constructor reused an earlier DAL", a, b, resolves, err)
	}
	provider.Identity[1] = 'X'
	if a.connection.CommandDB != poolA || a.connection.Users.DB != poolA || a.connection.Users.Timeout != time.Second || !a.connection.userVisitWriteFoundRows || !reflect.DeepEqual(a.connection.Identity, originalIdentity) ||
		b.connection.CommandDB != poolB || b.connection.Users.DB != poolB || b.connection.Users.Timeout != 2*time.Second || b.connection.userVisitWriteFoundRows || !reflect.DeepEqual(b.connection.Identity, legacy.Text{0xdc00, 'B'}) {
		t.Fatal("provider container/Identity raw UTF16 was aliased or retargeted", a.connection, b.connection)
	}
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("saved execution re-resolved the current provider")
		return nil, nil
	}
	for _, scenario := range []struct {
		dal  *WapIndexEditStyleDAL
		want error
	}{{a, failureA}, {b, failureB}} {
		if _, err := scenario.dal.connection.ExecuteWapIndexEditStyle(context.Background(), auth.WapIndexEditStyleCommand{}); !errors.Is(err, scenario.want) {
			t.Fatal("saved DAL did not open its saved CommandDB before parsing", err)
		}
	}
	if !reflect.DeepEqual(events, []string{"open:A", "open:B"}) {
		t.Fatal("later provider mutation changed actual saved pool selection", events)
	}
	for _, value := range []legacy.Text{nil, {}} {
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{Identity: value}, nil }
		dal, err := runtime.NewWapIndexEditStyleDAL(nil)
		if err != nil || !reflect.DeepEqual(dal.connection.Identity, value) {
			t.Fatal("Identity null and empty were conflated", dal, err)
		}
	}
}

func TestWapIndexEditStyleWriteIndependentClassStatics(t *testing.T) {
	runtime := &WAPBLLRuntime{}
	user, template, counter := legacy.Text{'u', 0xd800}, legacy.Text{'t', 0xdc00}, legacy.TextFromString("counter")
	runtime.last.Store(&user)
	runtime.templateLast.Store(&template)
	runtime.counterLast.Store(&counter)
	preview := NewSitePreviewStyleBLLRuntime(func(legacy.Text) (*SitePreviewStyleConnection, error) { return &SitePreviewStyleConnection{}, nil })
	previewName := legacy.Text{'s', 0xd800, 0}
	if _, err := preview.New(previewName); err != nil {
		t.Fatal(err)
	}
	previewName[0] = 'X'
	providerFailure := errors.New("independent provider failure")
	for _, failure := range []error{nil, providerFailure} {
		runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return nil, failure }
		_, _ = runtime.NewWapIndexEditStyleDAL(legacy.TextFromString("fresh"))
		_ = runtime.SetWapIndexEditDefaultStyle(context.Background(), func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("fresh"), nil }, 7, 1000)
		preview.mu.Lock()
		savedPreviewName := append(legacy.Text{}, preview.name...)
		preview.mu.Unlock()
		if runtime.last.Load() != &user || runtime.templateLast.Load() != &template || runtime.counterLast.Load() != &counter ||
			!reflect.DeepEqual(runtime.LastInstance(), legacy.Text{'u', 0xd800}) || !reflect.DeepEqual(runtime.LastTemplateInstance(), legacy.Text{'t', 0xdc00}) || !reflect.DeepEqual(runtime.LastCounterInstance(), legacy.TextFromString("counter")) || !reflect.DeepEqual(savedPreviewName, legacy.Text{'s', 0xd800, 0}) {
			t.Fatal("fresh WapTool style DAL polluted independent BLL class statics")
		}
	}
}

func TestWapIndexEditStyleWriteMissingDependenciesNeverFallback(t *testing.T) {
	var runtime *WAPBLLRuntime
	for _, value := range []*WAPBLLRuntime{nil, {}, {Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return nil, nil }}} {
		dal, err := value.NewWapIndexEditStyleDAL(nil)
		if value == nil || value.Resolve == nil {
			if dal != nil || !errors.Is(err, auth.ErrWapIndexEditStylePending) {
				t.Fatal("missing constructor runtime/provider became success", dal, err)
			}
		} else if err != nil || dal == nil || dal.resolved {
			t.Fatal("null resolved owner must preserve original constructor success", dal, err)
		}
		configCalls := 0
		err = value.SetWapIndexEditDefaultStyle(context.Background(), func(legacy.Text) (legacy.Text, error) { configCalls++; return nil, nil }, 0, 0)
		if !errors.Is(err, auth.ErrWapIndexEditStylePending) || configCalls != 1 {
			t.Fatal("Config must precede nil-runtime/null-owner setter pending", err, configCalls)
		}
	}
	configurationFailure := errors.New("nil-runtime config failure")
	if err := runtime.SetWapIndexEditDefaultStyle(context.Background(), func(legacy.Text) (legacy.Text, error) { return nil, configurationFailure }, 7, 1000); !errors.Is(err, configurationFailure) {
		t.Fatal("nil runtime preempted the original Config failure", err)
	}
	resolves := 0
	runtime = &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return nil, nil }}
	if err := runtime.SetWapIndexEditDefaultStyle(context.Background(), nil, 7, 1000); !errors.Is(err, auth.ErrWapIndexEditStylePending) || resolves != 0 {
		t.Fatal("nil Config fell back or constructed a DAL", resolves, err)
	}
	var events []string
	users := styleWriteProbePool(t, &events, "forbidden Users.DB", errors.New("fallback probe"))
	runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{Users: Users{DB: users}}, nil }
	if err := runtime.SetWapIndexEditDefaultStyle(context.Background(), func(legacy.Text) (legacy.Text, error) { return nil, nil }, 7, 1000); !errors.Is(err, auth.ErrWapIndexEditStylePending) || len(events) != 0 {
		t.Fatal("missing CommandDB borrowed Users.DB", events, err)
	}
	if _, err := (*WAPBLLConnection)(nil).ExecuteWapIndexEditStyle(context.Background(), auth.WapIndexEditStyleCommand{}); !errors.Is(err, auth.ErrWapIndexEditStylePending) {
		t.Fatal("null connection receiver did not remain pending", err)
	}
}

func TestWapIndexEditStyleWriteClosedPoolsOpenBeforePlanAndGuard(t *testing.T) {
	cfg := config.MySQL{Host: "127.0.0.1", Port: 1, Database: "style_unit_no_connection", Username: "unit", PasswordEnv: "KELIN_STYLE_WRITE_UNIT_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin"}
	t.Setenv(cfg.PasswordEnv, "controlled-not-a-credential")
	for _, matched := range []bool{false, true} {
		var pool *sql.DB
		var err error
		if matched {
			pool, err = database.OpenLegacyCommandPool(cfg)
		} else {
			pool, err = database.Open(cfg)
		}
		if err != nil || database.LegacyCommandUsesMatchedRows(pool) != matched {
			t.Fatal("lazy native connector provenance changed", matched, err)
		}
		// Close the lazy pool before any Connect/Ping: this test makes no
		// network/database request and creates no synthetic matched-row marker.
		if err := pool.Close(); err != nil {
			t.Fatal(err)
		}
		owner := &WAPBLLConnection{CommandDB: pool}
		for _, command := range []auth.WapIndexEditStyleCommand{{}, {CommandType: 4, SQL: legacy.Text{0xd800}}} {
			if _, err := owner.ExecuteWapIndexEditStyle(context.Background(), command); err == nil || err.Error() != "sql: database is closed" {
				t.Fatal("matched proof/invalid plan/guard preempted original Open failure", matched, err)
			}
		}
		var events []string
		runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { events = append(events, "resolve"); return owner, nil }}
		err = runtime.SetWapIndexEditDefaultStyle(context.Background(), func(legacy.Text) (legacy.Text, error) { events = append(events, "config"); return nil, nil }, 7, 1000)
		if err == nil || err.Error() != "sql: database is closed" || !reflect.DeepEqual(events, []string{"config", "resolve"}) {
			t.Fatal("setter swallowed first Open failure or changed fresh constructor order", matched, events, err)
		}
	}
}
