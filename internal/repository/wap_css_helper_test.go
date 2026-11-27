package repository

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type cssCreated struct{ Instance, Connection legacy.Text }
type cssQuery struct {
	Connection   legacy.Text
	SQL, Command string
	Parameters   []struct {
		Name, Type string
		Value      legacy.Text
	}
}
type cssTrace struct {
	Exception *string
	Result    legacy.Text
	Events    []string
	Created   []cssCreated
	Queries   []cssQuery
}
type cssEvidence struct {
	ClassHash string `json:"class_sha256"`
	WWWHash   string `json:"www_sha256"`
	Cold      []struct {
		Method, Failure string
		Steps           []cssTrace
	}
	Warm struct {
		Constructors []struct {
			Web, Fail      bool
			Name           legacy.Text
			NullConnection bool `json:"null_connection"`
			SameInstance   bool `json:"same_instance"`
			Exception      *string
			Events         []string
			Created        []cssCreated
		}
		Cases []struct {
			Web, Fail       bool
			Name, Site, CSS legacy.Text
			Profile         int
			StaticInstance  legacy.Text `json:"static_instance"`
			cssTrace
		}
		DistinctBuffers bool `json:"distinct_buffers"`
		First, Second   legacy.Text
	}
}

func readCSSEvidence(t *testing.T) cssEvidence {
	t.Helper()
	raw, err := os.ReadFile("../auth/testdata/csharp_wap_css.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "D9FA35DF48D0FE05560D57692BA94C1E46BFE11B7048C5AC1BCFB9B2E4A251C1" {
		t.Fatal("original CSS helper evidence missing or changed", err)
	}
	var e cssEvidence
	if err := json.Unmarshal(raw, &e); err != nil || e.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || e.WWWHash != "8C5700A731FBE72B7C82BEFD566988D209CE93DC4C5D690964B2826727E409C9" || len(e.Cold) != 12 || len(e.Warm.Constructors) != 40 || len(e.Warm.Cases) != 640 {
		t.Fatal("incomplete original CSS evidence", err)
	}
	return e
}

func cssProbeError(err, failure error) *string {
	if err == nil {
		return nil
	}
	typ := "unexpected: " + err.Error()
	var init *auth.WAPToolInitializationError
	switch {
	case errors.As(err, &init):
		typ = "System.TypeInitializationException"
	case errors.Is(err, failure):
		typ = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRNullString):
		typ = "System.NullReferenceException"
	}
	return &typ
}

func cssProbeOwner(failure string, events *[]string, stop error) *auth.WAPCacheRuntime {
	clocks := 0
	return &auth.WAPCacheRuntime{
		Config: func(key legacy.Text) (legacy.Text, error) {
			name := "config:" + key.String()
			*events = append(*events, name)
			if failure == name {
				return nil, stop
			}
			value := "0"
			switch key.String() {
			case "InstanceName":
				value = "kelinkWAP_Check"
			case "KL_OpenCacheTime":
				value = "1"
			case "KL_OrderByNew":
				value = "100"
			}
			return legacy.TextFromString(value), nil
		},
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) {
			*events = append(*events, "init-connection")
			if failure == "init-connection" {
				return nil, stop
			}
			return nil, nil
		},
		Clock: func() (time.Time, error) {
			*events = append(*events, "clock")
			clocks++
			if failure == fmt.Sprintf("clock:%d", clocks) {
				return time.Time{}, stop
			}
			return time.Date(2026, 10, 30, 10, 0, 0, 0, legacy.Shanghai()), nil
		},
	}
}

// Like the original oracle, this stops at the dataset boundary. The helper,
// constructor and query preparation are production code; raw UTF-16 dataset
// output remains controlled, NOT a SQL driver/real database proof.
type cssDatasetProbe struct {
	dal     *WAPCSSDAL
	trace   *cssTrace
	profile int
	failure error
}

func (p *cssDatasetProbe) GetSiteCSS(site, css legacy.Text) (*auth.WAPCSSBuffer, error) {
	query, args, err := prepareWAPCSS(site, css, p.dal.web)
	if err != nil {
		return nil, err
	}
	p.trace.Events = append(p.trace.Events, "query")
	q := cssQuery{Connection: p.dal.connection.Identity, SQL: query, Command: "Text"}
	for i, value := range args {
		name := "@siteid"
		if i == 1 {
			name = "@id"
		}
		q.Parameters = append(q.Parameters, struct {
			Name, Type string
			Value      legacy.Text
		}{name, "BigInt", value})
	}
	p.trace.Queries = append(p.trace.Queries, q)
	if p.profile == 3 {
		return nil, p.failure
	}
	value := legacy.Text{}
	if p.profile == 0 {
		value = append(legacy.TextFromString("body{width:[width]px}\u4e2d"), 0xd800)
	}
	return &auth.WAPCSSBuffer{Text: value}, nil
}

func cssProbeFactory(t *testing.T, web, failed bool, profile int, trace *cssTrace, failure error, objects map[*WAPCSSDAL]bool) func(legacy.Text) (auth.WAPCSSDAL, error) {
	t.Helper()
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		trace.Events = append(trace.Events, "connection")
		if failed {
			return nil, failure
		}
		return &WAPBLLConnection{Identity: legacy.TextFromString("provider:" + name.String())}, nil
	}}
	return func(name legacy.Text) (auth.WAPCSSDAL, error) {
		dal, err := runtime.NewCSSDAL(context.Background(), name, web)
		if err != nil {
			return nil, err
		}
		if objects[dal] {
			t.Fatal("CSS helper reused an existing DAL")
		}
		objects[dal] = true
		trace.Events = append(trace.Events, "created")
		trace.Created = append(trace.Created, cssCreated{dal.instance, dal.connection.Identity})
		return &cssDatasetProbe{dal, trace, profile, failure}, nil
	}
}

func assertCSSTrace(t *testing.T, got, want cssTrace) {
	t.Helper()
	for i := range got.Queries {
		got.Queries[i].SQL = normalizeUASQL(got.Queries[i].SQL)
	}
	for i := range want.Queries {
		want.Queries[i].SQL = normalizeUASQL(translatedWebDataSQL(want.Queries[i].SQL))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("original CSS helper trace differs\ngot: %#v\nwant: %#v", got, want)
	}
}

func newCSSTrace() cssTrace {
	return cssTrace{Events: []string{}, Created: []cssCreated{}, Queries: []cssQuery{}}
}

func TestWAPCSSOriginalHelperColdWarmAndStickyInitialization(t *testing.T) {
	failure := errors.New("bounded CSS failure")
	for _, c := range readCSSEvidence(t).Cold {
		t.Run(c.Method+":"+c.Failure, func(t *testing.T) {
			trace := newCSSTrace()
			owner := cssProbeOwner(c.Failure, &trace.Events, failure)
			objects := map[*WAPCSSDAL]bool{}
			for _, want := range c.Steps {
				trace = newCSSTrace()
				value, err := owner.LookupCSS(legacy.TextFromString("1000"), legacy.TextFromString("0"), cssProbeFactory(t, c.Method == "getSiteCSS_WEB", false, 0, &trace, failure, objects))
				trace.Exception = cssProbeError(err, failure)
				if value != nil {
					trace.Result = value.Text
				}
				assertCSSTrace(t, trace, want)
			}
		})
	}
}

func TestWAPCSSOriginalDALConstructorsAndHelpers(t *testing.T) {
	evidence := readCSSEvidence(t)
	failure := errors.New("bounded CSS failure")
	objects := map[*WAPCSSDAL]bool{}
	for n, c := range evidence.Warm.Constructors {
		t.Run(fmt.Sprintf("constructor-%d", n), func(t *testing.T) {
			trace := newCSSTrace()
			runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				trace.Events = append(trace.Events, "connection")
				if c.Fail {
					return nil, failure
				}
				var identity legacy.Text
				if !c.NullConnection {
					identity = legacy.TextFromString("provider:" + name.String())
				}
				return &WAPBLLConnection{Identity: identity}, nil
			}}
			dal, err := runtime.NewCSSDAL(context.Background(), c.Name, c.Web)
			if dal != nil {
				if objects[dal] || !c.SameInstance || !reflect.DeepEqual(dal.instance, c.Name) {
					t.Fatal("DAL instance value/identity differs")
				}
				objects[dal] = true
				if len(c.Name) > 0 && &c.Name[0] != &dal.instance[0] {
					t.Fatal("constructor copied the original instance")
				}
				trace.Events = append(trace.Events, "created")
				trace.Created = append(trace.Created, cssCreated{dal.instance, dal.connection.Identity})
			}
			if !reflect.DeepEqual(cssProbeError(err, failure), c.Exception) || !reflect.DeepEqual(trace.Events, c.Events) || !reflect.DeepEqual(trace.Created, c.Created) || len(runtime.LastInstance()) != 0 || len(runtime.LastTemplateInstance()) != 0 {
				t.Fatal("original CSS constructor/independent static owners differ", err)
			}
		})
	}
	trace := newCSSTrace()
	owner := cssProbeOwner("", &trace.Events, failure)
	if err := owner.Ensure(); err != nil {
		t.Fatal(err)
	}
	for n, c := range evidence.Warm.Cases {
		t.Run(fmt.Sprintf("helper-%d", n), func(t *testing.T) {
			if err := owner.SetInstanceName(c.Name); err != nil {
				t.Fatal(err)
			}
			trace = newCSSTrace()
			value, err := owner.LookupCSS(c.Site, c.CSS, cssProbeFactory(t, c.Web, c.Fail, c.Profile, &trace, failure, objects))
			trace.Exception = cssProbeError(err, failure)
			if value != nil {
				trace.Result = value.Text
			}
			assertCSSTrace(t, trace, c.cssTrace)
			instance, err := owner.InstanceName()
			if err != nil || !reflect.DeepEqual(instance, c.StaticInstance) {
				t.Fatal("helper changed/reloaded the shared InstanceName", err)
			}
		})
	}
	if !evidence.Warm.DistinctBuffers {
		t.Fatal("original CSS buffer identity evidence missing")
	}
	if err := owner.SetInstanceName(legacy.TextFromString("kelinkWAP_Check")); err != nil {
		t.Fatal(err)
	}
	lookup := func() *auth.WAPCSSBuffer {
		trace = newCSSTrace()
		buffer, err := owner.LookupCSS(legacy.TextFromString("1000"), legacy.TextFromString("0"), cssProbeFactory(t, false, false, 0, &trace, failure, objects))
		if err != nil || buffer == nil {
			t.Fatal("independent CSS buffer lookup failed", err)
		}
		return buffer
	}
	first, second := lookup(), lookup()
	prepare := auth.WAPResponsePrepare{LookupCSS: func(legacy.Text, legacy.Text) (*auth.WAPCSSBuffer, error) { return first, nil }, Now: time.Now, Set: func(auth.WAPResponseProperty) error { return nil }}
	state := auth.NewWAPHomepageState()
	state.SiteID, state.CS, state.Ver, state.Width = legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString("3"), legacy.TextFromString("0")
	if err := prepare.Prepare(state); err != nil || first == second || !slices.Equal(first.Text, evidence.Warm.First) || !slices.Equal(second.Text, evidence.Warm.Second) || state.CSS != first {
		t.Fatal("CSS StringBuilder mutation/independent ownership differs", err)
	}
}
