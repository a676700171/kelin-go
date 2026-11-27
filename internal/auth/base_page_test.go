package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type basePageCoreOracleOperation struct {
	Name   string        `json:"name"`
	Values []legacy.Text `json:"values"`
}

type basePageOracleFixture struct {
	Website string `json:"website_sha256"`
	Classes string `json:"class_sha256"`
	UBB     string `json:"ubb_sha256"`
	Audit   []struct {
		Name         string
		Instructions int
		IL           []string          `json:"original_il"`
		Handlers     []json.RawMessage `json:"handlers"`
	}
	Bootstrap struct {
		Events     []string
		Operations []basePageCoreOracleOperation
		State      map[string]any
		Statics    map[string]any
	}
	Init []struct {
		Failure    string
		Connection legacy.Text
		Exception  *string
		Events     []string
		Operations []basePageCoreOracleOperation
		State      map[string]any
	} `json:"init_cases"`
	Statics []struct {
		Failure   string
		InOpen    legacy.Text `json:"in_open"`
		OpenWeb   legacy.Text `json:"open_web"`
		CloseTip  legacy.Text `json:"close_tip"`
		Exception *string
		Events    []string
		State     map[string]any
	} `json:"static_cases"`
	Load []struct {
		Input struct {
			First, Second, Host, Registration legacy.Text
			InOpen                            legacy.Text `json:"in_open"`
			CloseTip                          legacy.Text `json:"close_tip"`
			ShowAll                           legacy.Text `json:"show_all"`
			InitialSite                       legacy.Text `json:"initial_site"`
			Failure, Secondary                string
			WMLNull                           bool `json:"wml_null"`
			EndThrows                         bool `json:"end_throws"`
			ResponseNull                      bool `json:"response_null"`
			RequestNull                       bool `json:"request_null"`
			VariablesNull                     bool `json:"variables_null"`
		}
		Exception   *string
		Events      []string
		Operations  []basePageCoreOracleOperation
		State       map[string]any
		SessionSite legacy.Text `json:"session_site"`
	} `json:"load_cases"`
	Arrays []struct {
		Input, Result legacy.Text
		Delimiter     uint16
		Index         int
	} `json:"array_cases"`
	Errors []struct {
		Input, Result legacy.Text
		ShowAll       legacy.Text `json:"show_all"`
		Events        []string
	} `json:"error_cases"`
}

func readBasePageOracle(t *testing.T) basePageOracleFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_base_page.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "86167DA7631FB819A159D56D3703DA87972A9AB001764BCA01911560D1BC55C0" {
		t.Fatal("original BasePage fixture missing or changed", err)
	}
	var fixture basePageOracleFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Classes != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.UBB != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || len(fixture.Audit) != 5 || len(fixture.Load) != 141 || len(fixture.Init) != 15 || len(fixture.Statics) != 12 || len(fixture.Arrays) != 50 || len(fixture.Errors) != 15 {
		t.Fatal("original BasePage proof scope changed")
	}
	for n, count := range []int{32, 19, 228} {
		if fixture.Audit[n].Instructions != count || len(fixture.Audit[n].IL) != count || len(fixture.Audit[n].Handlers) != map[int]int{0: 0, 1: 0, 2: 1}[n] {
			t.Fatal("original complete initializer/Load IL audit changed")
		}
	}
	return fixture
}

func basePageCanonical(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func basePageWMLSnapshot(wml *WAPWMLContext) any {
	if wml == nil {
		return nil
	}
	out := map[string]any{}
	v, typ := reflect.ValueOf(wml).Elem(), reflect.TypeOf(*wml)
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Tag.Get("legacy")
		value := v.Field(i).Interface()
		if v.Field(i).Kind() == reflect.Int64 {
			value = strconv.FormatInt(v.Field(i).Int(), 10)
		}
		out[name] = value
	}
	return out
}

func basePageStateSnapshot(s *BasePageState) map[string]any {
	return map[string]any{"KL_ISREG": s.Registration, "KL_VERSION": s.Version, "KL_SITEID": s.SiteID, "_ConnStr": s.Connection, "http_start": s.HTTPStart, "wmlVo": basePageWMLSnapshot(s.WML)}
}

func basePageStaticsSnapshot(s *BasePageStaticValues) map[string]any {
	return map[string]any{"ah": s.RegistrationCache, "ai": s.FunctionCache, "KL_In_Open": s.InOpen, "KL_Open_Web": s.OpenWeb, "KL_CloseWeb_Tip": s.CloseTip}
}

func basePageFixtureException(err, injected, end error) *string {
	if err == nil {
		return nil
	}
	name := "unmapped:" + err.Error()
	if errors.Is(err, injected) {
		name = "LegacyBasePageOracle+ProbeException"
	} else if errors.Is(err, end) {
		name = "LegacyBasePageOracle+ProbeEndException"
	} else if errors.Is(err, legacy.ErrCLRNullString) {
		name = "System.NullReferenceException"
	}
	return &name
}

func TestBasePageOriginalStaticAndInstanceInitialization(t *testing.T) {
	fixture := readBasePageOracle(t)
	t.Run("bootstrap", func(t *testing.T) {
		events, operations := []string{}, []basePageCoreOracleOperation{}
		statics, state := &BasePageStaticValues{}, &BasePageState{}
		config := func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			switch name.String() {
			case "KL_In_Open", "KL_Open_Web":
				return legacy.TextFromString("1"), nil
			case "KL_CloseWeb_Tip":
				return legacy.Text{}, nil
			case "InstanceName":
				return legacy.TextFromString("probe-instance"), nil
			}
			t.Fatal("unknown bootstrap setting", name.String())
			return nil, nil
		}
		if err := InitBasePageStatics(statics, config); err != nil {
			t.Fatal(err)
		}
		err := InitBasePage(state, BasePageInitSteps{
			Config: config,
			Connection: func(instance legacy.Text) (legacy.Text, error) {
				events = append(events, "connection")
				operations = append(operations, basePageCoreOracleOperation{Name: "connection", Values: []legacy.Text{instance}})
				return legacy.TextFromString("probe-connection"), nil
			},
			NewWML: func() (*WAPWMLContext, error) {
				events = append(events, "new-wml")
				return &WAPWMLContext{}, nil
			},
			PageConstructor: func() error { return nil },
			SubscribeLoad: func() error {
				events = append(events, "subscribe-load")
				return nil
			},
		})
		c := fixture.Bootstrap
		if err != nil || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(basePageCanonical(t, basePageStateSnapshot(state)), c.State) || !reflect.DeepEqual(basePageCanonical(t, basePageStaticsSnapshot(statics)), c.Statics) {
			t.Fatal("original combined bootstrap trace/state differs", err)
		}
	})
	for n, c := range fixture.Statics {
		t.Run(fmt.Sprintf("static/%d", n), func(t *testing.T) {
			events := []string{}
			injected := errors.New("probe")
			state := &BasePageStaticValues{}
			err := InitBasePageStatics(state, func(name legacy.Text) (legacy.Text, error) {
				event := "config:" + name.String()
				events = append(events, event)
				if event == c.Failure {
					return nil, injected
				}
				switch name.String() {
				case "KL_In_Open":
					return c.InOpen, nil
				case "KL_Open_Web":
					return c.OpenWeb, nil
				case "KL_CloseWeb_Tip":
					return c.CloseTip, nil
				}
				t.Fatal("unknown static setting")
				return nil, nil
			})
			if !reflect.DeepEqual(basePageFixtureException(err, injected, nil), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(basePageCanonical(t, basePageStaticsSnapshot(state)), c.State) {
				t.Fatal("original static initialization trace/state differs", err, events, c.Events)
			}
		})
	}
	for n, c := range fixture.Init {
		t.Run(fmt.Sprintf("instance/%d", n), func(t *testing.T) {
			events, operations := []string{}, []basePageCoreOracleOperation{}
			injected := errors.New("probe")
			event := func(name string) error {
				events = append(events, name)
				if name == c.Failure {
					return injected
				}
				return nil
			}
			state := &BasePageState{}
			err := InitBasePage(state, BasePageInitSteps{
				Config: func(name legacy.Text) (legacy.Text, error) {
					return legacy.TextFromString("probe-instance"), event("config:" + name.String())
				},
				Connection: func(instance legacy.Text) (legacy.Text, error) {
					if err := event("connection"); err != nil {
						return nil, err
					}
					operations = append(operations, basePageCoreOracleOperation{Name: "connection", Values: []legacy.Text{instance}})
					return c.Connection, nil
				},
				NewWML: func() (*WAPWMLContext, error) {
					if err := event("new-wml"); err != nil {
						return nil, err
					}
					return &WAPWMLContext{}, nil
				},
				PageConstructor: func() error { return nil },
				SubscribeLoad:   func() error { return event("subscribe-load") },
			})
			if !reflect.DeepEqual(basePageFixtureException(err, injected, nil), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(basePageCanonical(t, basePageStateSnapshot(state)), c.State) {
				t.Fatalf("original instance initialization differs: err=%v events=%v want=%v state=%v want=%v", err, events, c.Events, basePageStateSnapshot(state), c.State)
			}
		})
	}
}

func TestBasePageOriginalLoadCompleteIL(t *testing.T) {
	fixture := readBasePageOracle(t)
	for n, c := range fixture.Load {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			events, operations := []string{}, []basePageCoreOracleOperation{}
			injected, end := errors.New("probe"), errors.New("End")
			event := func(name string) error {
				events = append(events, name)
				if name == c.Input.Failure || name == c.Input.Secondary {
					return injected
				}
				return nil
			}
			op := func(name string, values ...legacy.Text) {
				operations = append(operations, basePageCoreOracleOperation{Name: name, Values: values})
			}
			state := &BasePageState{Registration: legacy.TextFromString("0"), Version: legacy.Text{}, SiteID: legacy.Text{}, Connection: legacy.TextFromString("probe-connection"), HTTPStart: legacy.Text{}, WML: &WAPWMLContext{}}
			if c.Input.WMLNull {
				state.WML = nil
			}
			site, functions, responses := c.Input.InitialSite, 0, 0
			p := BasePageLoadSteps{
				Statics:          &BasePageStaticValues{InOpen: c.Input.InOpen, CloseTip: c.Input.CloseTip},
				RegistrationInfo: func() (legacy.Text, error) { return c.Input.Registration, event("registration") },
				FunctionInfo: func() (legacy.Text, error) {
					functions++
					value := c.Input.First
					if functions != 1 {
						value = c.Input.Second
					}
					return value, event("function:" + strconv.Itoa(functions))
				},
				ExceptionText: func(error) (legacy.Text, error) {
					return append(legacy.TextFromString("probe&\r\nsecond\nthird"), 0xd800), event("exception-text")
				},
				ErrorToString: func(value legacy.Text) (legacy.Text, error) {
					return BasePageErrorToString(value, func(name legacy.Text) (legacy.Text, error) { return c.Input.ShowAll, event("config:" + name.String()) })
				},
				ShowMessage: func(value legacy.Text) error {
					if err := event("message"); err != nil {
						return err
					}
					op("message", value)
					return nil
				},
				SetSiteID: func(value legacy.Text) error {
					if err := event("site:set"); err != nil {
						return err
					}
					site = value
					op("site:set", value)
					return nil
				},
				ReadSiteID: func() (legacy.Text, error) { return site, event("site:get") },
				CheckSQL:   func() error { return event("check-sql") },
				HTTPHost: func() (legacy.Text, error) {
					if err := event("request"); err != nil {
						return nil, err
					}
					if c.Input.RequestNull {
						return nil, legacy.ErrCLRNullString
					}
					if err := event("variables"); err != nil {
						return nil, err
					}
					if c.Input.VariablesNull {
						return nil, legacy.ErrCLRNullString
					}
					return c.Input.Host, event("variable:HTTP_HOST")
				},
				SetWML: func(owner *WAPWMLContext, property string, value legacy.Text) error {
					if err := event("wml:" + property); err != nil {
						return err
					}
					op("wml:"+property, value)
					v, typ := reflect.ValueOf(owner).Elem(), reflect.TypeOf(*owner)
					for i := 0; i < typ.NumField(); i++ {
						if typ.Field(i).Tag.Get("legacy") == property {
							v.Field(i).Set(reflect.ValueOf(value))
							return nil
						}
					}
					t.Fatal("unknown wml property", property)
					return nil
				},
				Response: func() (*BasePageResponse, error) {
					responses++
					if err := event("response:" + strconv.Itoa(responses)); err != nil {
						return nil, err
					}
					if c.Input.ResponseNull {
						return nil, nil
					}
					return &BasePageResponse{
						ContentType: func(value legacy.Text) error {
							if err := event("content-type"); err != nil {
								return err
							}
							op("content-type", value)
							return nil
						},
						Write: func(value legacy.Text) error {
							if err := event("write"); err != nil {
								return err
							}
							op("write", value)
							return nil
						},
						End: func() error {
							if err := event("end"); err != nil {
								return err
							}
							if c.Input.EndThrows {
								return end
							}
							return nil
						},
					}, nil
				},
			}
			err := LoadBasePage(state, p)
			if !reflect.DeepEqual(basePageFixtureException(err, injected, end), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(operations, c.Operations) || !reflect.DeepEqual(site, c.SessionSite) || !reflect.DeepEqual(basePageCanonical(t, basePageStateSnapshot(state)), c.State) {
				t.Fatalf("complete original Load differs: err=%v events=%v want=%v ops=%v want=%v state=%v want=%v", err, events, c.Events, operations, c.Operations, basePageStateSnapshot(state), c.State)
			}
		})
	}
}

func TestBasePageOriginalNativeArrayAndErrorLeaves(t *testing.T) {
	fixture := readBasePageOracle(t)
	for n, c := range fixture.Arrays {
		if got := BasePageArrayPart(c.Input, c.Delimiter, c.Index); !reflect.DeepEqual(got, c.Result) {
			t.Fatal("original getArryString differs", n, got, c.Result)
		}
	}
	for n, c := range fixture.Errors {
		events := []string{}
		got, err := BasePageErrorToString(c.Input, func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return c.ShowAll, nil
		})
		if err != nil || !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(events, c.Events) {
			t.Fatal("original ErrorToString differs", n, got, c.Result, err)
		}
	}
}

func TestBasePageMissingDependenciesCannotInventApprovedLoad(t *testing.T) {
	state := &BasePageState{}
	if err := InitBasePage(state, BasePageInitSteps{}); !errors.Is(err, ErrBasePagePending) || state.Registration.String() != "0" {
		t.Fatal("missing original initialization was replaced", err)
	}
	called := false
	p := BasePageLoadSteps{
		Statics: &BasePageStaticValues{CloseTip: legacy.Text{}},
		ExceptionText: func(error) (legacy.Text, error) {
			called = true
			return legacy.TextFromString("not-original"), nil
		},
	}
	if err := LoadBasePage(state, p); !errors.Is(err, ErrBasePagePending) || called {
		t.Fatal("missing approval adapter was displayed as a successful CLR error page", err)
	}
	if err := LoadBasePage(nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil BasePage was replaced", err)
	}
}
