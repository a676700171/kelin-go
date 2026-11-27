package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type adShowOriginalError struct {
	Exception *string  `json:"exception"`
	Chain     []string `json:"chain"`
}

type adShowOriginalProperty struct {
	Name      string      `json:"name"`
	ValueType *string     `json:"value_type"`
	Number    *string     `json:"number"`
	Text      legacy.Text `json:"text"`
}

type adShowOriginalConstructor struct {
	Name              legacy.Text         `json:"name"`
	ProviderMode      string              `json:"provider_mode"`
	Result            bool                `json:"result"`
	Error             adShowOriginalError `json:"error"`
	Events            []map[string]any    `json:"events"`
	StaticInstance    legacy.Text         `json:"static_instance"`
	DALInstance       legacy.Text         `json:"dal_instance"`
	SavedProvider     legacy.Text         `json:"saved_provider"`
	SameNameReference bool                `json:"same_name_reference"`
}

type adShowOriginalLookup struct {
	Where                  legacy.Text                `json:"where"`
	Mode                   string                     `json:"mode"`
	Error                  adShowOriginalError        `json:"error"`
	Events                 []map[string]any           `json:"events"`
	ModelsCreated          int                        `json:"models_created"`
	AllocatedModels        [][]adShowOriginalProperty `json:"allocated_models"`
	ReturnedModel          []adShowOriginalProperty   `json:"returned_model"`
	ReturnedAllocatedModel bool                       `json:"returned_allocated_model"`
}

type adShowOriginalSequence struct {
	FailedSecondConstructor bool                 `json:"failed_second_constructor"`
	SecondResult            bool                 `json:"second_result"`
	SecondError             adShowOriginalError  `json:"second_error"`
	ConstructionEvents      []map[string]any     `json:"construction_events"`
	FirstLookup             adShowOriginalLookup `json:"first_lookup"`
	IndependentDAL          bool                 `json:"independent_dal"`
}

type adShowOriginalFixture struct {
	Version           int                         `json:"version"`
	SourceSHA256      string                      `json:"source_sha256"`
	Constructors      []adShowOriginalConstructor `json:"constructors"`
	Lookups           []adShowOriginalLookup      `json:"lookups"`
	ProviderSequences []adShowOriginalSequence    `json:"provider_sequences"`
}

type adShowOriginalBoundaryError struct{}

func (*adShowOriginalBoundaryError) Error() string   { return "synthetic advertising boundary failure" }
func (*adShowOriginalBoundaryError) CLRType() string { return "System.InvalidOperationException" }

func adShowOriginalClone(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	copyValue := make(legacy.Text, len(value))
	copy(copyValue, value)
	return copyValue
}

func adShowOriginalSameReference(a, b legacy.Text) bool {
	return (a == nil) == (b == nil) && len(a) == len(b) && reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

func adShowOriginalErrorSnapshot(err error) adShowOriginalError {
	result := adShowOriginalError{Chain: []string{}}
	for current := err; current != nil; current = errors.Unwrap(current) {
		var name string
		// Check each actual layer, not errors.As, which can skip an outer layer.
		if current == legacy.ErrCLRNullString {
			name = "System.NullReferenceException"
		} else if clr, ok := current.(interface{ CLRType() string }); ok {
			name = clr.CLRType()
		} else {
			name = fmt.Sprintf("unmapped:%T", current)
		}
		if result.Exception == nil {
			result.Exception = &name
		}
		result.Chain = append(result.Chain, name)
	}
	return result
}

func adShowOriginalModelSnapshot(model *auth.WAPAdShowModel) []adShowOriginalProperty {
	if model == nil {
		return nil
	}
	number := func(name string, value int64) adShowOriginalProperty {
		kind, text := "System.Int64", strconv.FormatInt(value, 10)
		return adShowOriginalProperty{Name: name, ValueType: &kind, Number: &text}
	}
	text := func(name string, value legacy.Text) adShowOriginalProperty {
		property := adShowOriginalProperty{Name: name, Text: adShowOriginalClone(value)}
		if value != nil {
			kind := "System.String"
			property.ValueType = &kind
		}
		return property
	}
	return []adShowOriginalProperty{
		number("HangBiaoShi", model.HangBiaoShi),
		number("id", model.ID),
		number("makerid", model.MakerID),
		text("secondShowDown", model.SecondShowDown),
		text("secondShowTop", model.SecondShowTop),
		number("siteid", model.SiteID),
		text("systype", model.SysType),
		text("threeShowDown", model.ThreeShowDown),
		text("threeShowTop", model.ThreeShowTop),
	}
}

func adShowOriginalAssertJSON(t *testing.T, got, want any) {
	t.Helper()
	normalize := func(value any) (any, []byte) {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded, data
	}
	g, gotJSON := normalize(got)
	w, wantJSON := normalize(want)
	if !reflect.DeepEqual(g, w) {
		t.Errorf("original retained-IL mismatch\ngot:  %s\nwant: %s", gotJSON, wantJSON)
	}
}

func adShowOriginalCtorHooks(t *testing.T, runtime *WAPBLLRuntime, events *[]map[string]any) *wapAdShowCtorHooks {
	t.Helper()
	return &wapAdShowCtorHooks{Observe: func(stage string, bll *WAPAdShowBLL, dal *wapAdShowDAL) {
		var instance, provider legacy.Text
		if dal != nil {
			instance = adShowOriginalClone(dal.instance)
			if dal.connection != nil {
				provider = adShowOriginalClone(dal.connection.Identity)
			} else if stage == "dal-instance" {
				// Original DAL initializes its string provider field to "" before resolution.
				provider = legacy.Text{}
			}
		}
		if stage == "bll-save-dal" && (bll == nil || bll.dal != dal) {
			t.Error("BLL did not save the exact observed DAL")
		}
		if stage != "bll-save-dal" && bll != nil && bll.dal != nil {
			t.Error("BLL saved its DAL before the original store boundary")
		}
		*events = append(*events, map[string]any{
			"stage": stage, "static_instance": adShowOriginalClone(runtime.LastAdShowInstance()),
			"dal_instance": instance, "saved_provider": provider, "dal_object_present": dal != nil,
		})
	}}
}

func adShowOriginalProvider(t *testing.T, runtime *WAPBLLRuntime, mode string, events *[]map[string]any) func(legacy.Text) (*WAPBLLConnection, error) {
	t.Helper()
	return func(name legacy.Text) (*WAPBLLConnection, error) {
		*events = append(*events, map[string]any{
			"stage": "provider", "name": adShowOriginalClone(name), "mode": mode,
			"static_instance": adShowOriginalClone(runtime.LastAdShowInstance()),
		})
		if !adShowOriginalSameReference(runtime.LastAdShowInstance(), name) {
			t.Error("provider ran before the exact input name was stored statically")
		}
		switch mode {
		case "value":
			identity := append(legacy.TextFromString("profile:"), name...)
			return &WAPBLLConnection{Identity: identity}, nil
		case "null":
			return &WAPBLLConnection{Identity: nil}, nil
		case "throw":
			return nil, &adShowOriginalBoundaryError{}
		default:
			t.Fatalf("unknown provider fixture mode %q", mode)
			return nil, nil
		}
	}
}

func adShowOriginalDataset(t *testing.T, mode string) (*auth.WAPAdShowDataset, error) {
	t.Helper()
	switch mode {
	case "empty":
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{}), nil
	case "null":
		return nil, nil
	case "no-table":
		return &auth.WAPCounterDataset{Tables: &auth.WAPCounterTables{}}, nil
	case "throw":
		return nil, &adShowOriginalBoundaryError{}
	case "row", "dbnull-row":
		cells := map[string]any{
			"id": &auth.WAPCountInt64{Value: 77}, "siteid": &auth.WAPCountInt64{Value: 1000},
			"systype":        &auth.WAPCountString{Value: legacy.TextFromString("bbs")},
			"secondShowTop":  &auth.WAPCountString{Value: legacy.TextFromString("top")},
			"secondShowDown": &auth.WAPCountString{Value: legacy.TextFromString("down")},
			"threeShowTop":   &auth.WAPCountString{Value: legacy.TextFromString("three-top")},
			"threeShowDown":  &auth.WAPCountString{Value: legacy.TextFromString("three-down")},
			"HangBiaoShi":    &auth.WAPCounterInt32{Value: 9},
		}
		if mode == "dbnull-row" {
			for name := range cells {
				cells[name] = &auth.WAPCountDBNull{}
			}
		}
		return auth.NewWAPCounterDataset([]*auth.WAPCounterRow{{Cells: cells}}), nil
	default:
		t.Fatalf("unknown dataset fixture mode %q", mode)
		return nil, nil
	}
}

func adShowOriginalRunLookup(t *testing.T, runtime *WAPBLLRuntime, bll *WAPAdShowBLL, where legacy.Text, mode string) adShowOriginalLookup {
	t.Helper()
	result := adShowOriginalLookup{Where: adShowOriginalClone(where), Mode: mode, Events: []map[string]any{}, AllocatedModels: [][]adShowOriginalProperty{}}
	models := []*auth.WAPAdShowModel{}
	savedConnection := bll.dal.connection
	hooks := &wapAdShowLookupHooks{
		Observe: func(stage string, value legacy.Text, model *auth.WAPAdShowModel) {
			if stage == "new-model" {
				if model == nil {
					t.Fatal("new-model observer received nil")
				}
				result.Events = append(result.Events, map[string]any{
					"stage": stage, "model_index": len(models), "defaults": adShowOriginalModelSnapshot(model),
				})
				models = append(models, model)
				return
			}
			result.Events = append(result.Events, map[string]any{"stage": stage, "value": adShowOriginalClone(value)})
		},
		Query: func(_ context.Context, connection *WAPBLLConnection, source legacy.Text) (*auth.WAPAdShowDataset, error) {
			if connection != savedConnection {
				t.Error("lookup replaced the DAL's saved provider")
			}
			var provider legacy.Text
			if connection != nil {
				provider = adShowOriginalClone(connection.Identity)
			}
			result.Events = append(result.Events, map[string]any{
				"stage": "query-boundary", "provider": provider, "command_type": 1,
				"sql": adShowOriginalClone(source), "model_count": len(models),
				"static_instance": adShowOriginalClone(runtime.LastAdShowInstance()), "mode": mode,
			})
			return adShowOriginalDataset(t, mode)
		},
	}
	returned, err := bll.getModelBySQL(where, hooks)
	result.Error = adShowOriginalErrorSnapshot(err)
	result.ModelsCreated = len(models)
	for _, model := range models {
		result.AllocatedModels = append(result.AllocatedModels, adShowOriginalModelSnapshot(model))
		if returned != nil && returned == model {
			result.ReturnedAllocatedModel = true
		}
	}
	result.ReturnedModel = adShowOriginalModelSnapshot(returned)
	return result
}

func TestWAPAdShowBLLOriginalRetainedIL(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_ad_show_bll.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture adShowOriginalFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.SourceSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Constructors) != 15 || len(fixture.Lookups) != 42 || len(fixture.ProviderSequences) != 2 {
		t.Fatal("unexpected original advertising fixture identity or coverage")
	}
	runtime := &WAPBLLRuntime{}
	seenBLL, seenDAL := map[*WAPAdShowBLL]bool{}, map[*wapAdShowDAL]bool{}
	for index, want := range fixture.Constructors {
		t.Run(fmt.Sprintf("constructor-%02d-%s", index, want.ProviderMode), func(t *testing.T) {
			name := adShowOriginalClone(want.Name)
			events := []map[string]any{}
			runtime.Resolve = adShowOriginalProvider(t, runtime, want.ProviderMode, &events)
			bll, err := runtime.newAdShowBLL(context.Background(), name, adShowOriginalCtorHooks(t, runtime, &events))
			got := adShowOriginalConstructor{
				Name: adShowOriginalClone(name), ProviderMode: want.ProviderMode, Result: bll != nil,
				Error: adShowOriginalErrorSnapshot(err), Events: events, StaticInstance: adShowOriginalClone(runtime.LastAdShowInstance()),
			}
			if bll != nil {
				if bll.dal == nil {
					t.Fatal("successful constructor returned no DAL")
				}
				if seenBLL[bll] || seenDAL[bll.dal] {
					t.Error("successful constructors shared a BLL or DAL object")
				}
				seenBLL[bll], seenDAL[bll.dal] = true, true
				got.DALInstance = adShowOriginalClone(bll.dal.instance)
				if bll.dal.connection != nil {
					got.SavedProvider = adShowOriginalClone(bll.dal.connection.Identity)
				}
				got.SameNameReference = adShowOriginalSameReference(name, bll.dal.instance)
			}
			adShowOriginalAssertJSON(t, got, want)
		})
	}
	if len(seenBLL) != 10 || len(seenDAL) != 10 {
		t.Errorf("successful constructor object coverage = %d BLL / %d DAL, want 10 each", len(seenBLL), len(seenDAL))
	}
	for index, want := range fixture.Lookups {
		t.Run(fmt.Sprintf("lookup-%02d-%s", index, want.Mode), func(t *testing.T) {
			runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
				return &WAPBLLConnection{Identity: append(legacy.TextFromString("profile:"), name...)}, nil
			}}
			bll, err := runtime.NewAdShowBLL(context.Background(), legacy.TextFromString("saved-A"))
			if err != nil {
				t.Fatal(err)
			}
			adShowOriginalAssertJSON(t, adShowOriginalRunLookup(t, runtime, bll, adShowOriginalClone(want.Where), want.Mode), want)
		})
	}
	for index, want := range fixture.ProviderSequences {
		t.Run(fmt.Sprintf("provider-sequence-%d", index), func(t *testing.T) {
			runtime := &WAPBLLRuntime{}
			events := []map[string]any{}
			hooks := adShowOriginalCtorHooks(t, runtime, &events)
			runtime.Resolve = adShowOriginalProvider(t, runtime, "value", &events)
			first, err := runtime.newAdShowBLL(context.Background(), legacy.TextFromString("first"), hooks)
			if err != nil || first == nil {
				t.Fatalf("first constructor: %v", err)
			}
			mode := "value"
			if want.FailedSecondConstructor {
				mode = "throw"
			}
			runtime.Resolve = adShowOriginalProvider(t, runtime, mode, &events)
			second, err := runtime.newAdShowBLL(context.Background(), legacy.TextFromString("second"), hooks)
			got := adShowOriginalSequence{
				FailedSecondConstructor: want.FailedSecondConstructor, SecondResult: second != nil,
				SecondError: adShowOriginalErrorSnapshot(err), ConstructionEvents: events,
				FirstLookup:    adShowOriginalRunLookup(t, runtime, first, adShowOriginalClone(want.FirstLookup.Where), want.FirstLookup.Mode),
				IndependentDAL: second == nil || first.dal != second.dal,
			}
			adShowOriginalAssertJSON(t, got, want)
		})
	}
}
