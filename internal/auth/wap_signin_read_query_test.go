package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type signinReadTestConnection struct {
	query func(context.Context, int32, legacy.Text, []*WAPSigninListParameter) (*WAPCounterDataset, error)
}

func (c *signinReadTestConnection) QueryWAPSigninRead(ctx context.Context, typ int32, sql legacy.Text, params []*WAPSigninListParameter) (*WAPCounterDataset, error) {
	return c.query(ctx, typ, sql, params)
}

func signinReadTestData(user bool) *WAPCounterDataset {
	cells := map[string]any{"LastSigninTime": struct{}{}}
	if user {
		cells["nickname"] = legacy.TextFromString("raw&/<x>")
		cells["password"] = legacy.TextFromString("password-value")
		cells["moneyname"] = legacy.TextFromString("money-value")
	} else {
		cells["Total"] = &WAPCountInt64{Value: 37}
	}
	return NewWAPCounterDataset([]*WAPCounterRow{{Cells: cells}, {Cells: map[string]any{}}})
}

func signinReadTestCall(dal *WAPSigninReadDAL, ctx context.Context, id int64, user bool, options WAPSigninReadQueryOptions) (any, error) {
	if user {
		model, err := dal.Duser(ctx, id, options)
		if model == nil {
			return nil, err
		}
		return model, err
	}
	model, err := dal.TotalSignins2(ctx, id, options)
	if model == nil {
		return nil, err
	}
	return model, err
}

func TestWAPSigninReadQuery(t *testing.T) {
	cases := []struct {
		name, failureStage, failureName, mapperStage, mapperName string
		user                                                     bool
		empty, nilData, noTables, queryFail, parseFail           bool
	}{
		{name: "Duser-success", user: true},
		{name: "Total2-success"},
		{name: "Duser-empty", user: true, empty: true},
		{name: "Total2-empty", empty: true},
		{name: "Total2-null-dataset", nilData: true},
		{name: "Total2-no-tables", noTables: true},
		{name: "Duser-null-dataset", user: true, nilData: true},
		{name: "Duser-third-field-failure", user: true, mapperStage: "cell", mapperName: "moneyname"},
		{name: "Total2-parse-failure", parseFail: true},
		{name: "Duser-query-failure", user: true, queryFail: true},
		{name: "Total2-query-failure", queryFail: true},
		{name: "Duser-append-failure", user: true, failureStage: "append", failureName: "where"},
		{name: "Total2-append-failure", failureStage: "append", failureName: "select"},
		{name: "Duser-model-failure", user: true, failureStage: "new-model", failureName: "Duser"},
		{name: "Total2-model-failure", failureStage: "new-model", failureName: "TotalSignins2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.WithValue(context.Background(), struct{}{}, tc.name)
			id := int64(math.MinInt64)
			if tc.user {
				id = math.MaxInt64
			}
			failure := errors.New("injected read boundary failure")
			data := signinReadTestData(tc.user)
			if tc.empty {
				data = NewWAPCounterDataset(nil)
			} else if tc.nilData {
				data = nil
			} else if tc.noTables {
				data = &WAPCounterDataset{Tables: &WAPCounterTables{}}
			}
			var events []*WAPSigninReadQueryEvent
			var mapperEvents []*WAPBBSListDatasetEvent
			var captured any
			var querySQL legacy.Text
			var queryParameter *WAPSigninListParameter
			queries := 0
			options := WAPSigninReadQueryOptions{Dataset: WAPSigninSparseDatasetOptions{Formatting: WAPCounterFormattingZhCN()}}
			options.Observe = func(e *WAPSigninReadQueryEvent) error {
				if e.Completed {
					t.Fatal("observer after completion")
				}
				events = append(events, e)
				if e.Stage == tc.failureStage && e.Name == tc.failureName {
					return failure
				}
				return nil
			}
			options.UserCreated = func(m *WAPSigninUserModel) { captured = m }
			options.TotalCreated = func(m *WAPSigninTotalModel) { captured = m }
			options.Dataset.Observe = func(e *WAPBBSListDatasetEvent) error {
				mapperEvents = append(mapperEvents, e)
				if e.Stage == tc.mapperStage && e.Name == tc.mapperName {
					return failure
				}
				if e.Name == "LastSigninTime" {
					t.Fatal("Total2 read unused poison date")
				}
				return nil
			}
			if tc.parseFail {
				options.Dataset.Formatting.ParseInt64 = func(legacy.Text) (int64, error) { return 0, failure }
			}
			conn := &signinReadTestConnection{query: func(gotCtx context.Context, typ int32, sql legacy.Text, params []*WAPSigninListParameter) (*WAPCounterDataset, error) {
				queries++
				if gotCtx != ctx || typ != 1 || len(params) != 1 || params[0] == nil || params[0].Type != 0 ||
					!reflect.DeepEqual(params[0].Name, legacy.TextFromString("@userid")) {
					t.Fatal("ctx, Text1 or BigInt0/noSize parameter differs")
				}
				box, ok := params[0].Value.(*WAPCountInt64)
				if !ok || box.Value != id {
					t.Fatal("Int64 input box differs")
				}
				querySQL = append(legacy.Text{}, sql...)
				queryParameter = &WAPSigninListParameter{Name: append(legacy.Text{}, params[0].Name...), Type: params[0].Type, Value: &WAPCountInt64{Value: box.Value}}
				var zero any = &WAPSigninTotalModel{}
				if tc.user {
					zero = &WAPSigninUserModel{}
				}
				if !reflect.DeepEqual(captured, zero) {
					t.Fatalf("model not constructed with zero defaults before query: %#v", captured)
				}
				if tc.queryFail {
					return nil, failure
				}
				return data, nil
			}}
			got, err := signinReadTestCall(&WAPSigninReadDAL{Connection: conn}, ctx, id, tc.user, options)
			wantFailure := tc.failureStage != "" || tc.mapperStage != "" || tc.queryFail || tc.parseFail
			if tc.user && tc.nilData {
				if !errors.Is(err, legacy.ErrCLRNullString) || got != nil {
					t.Fatalf("Duser null dataset: %v %#v", err, got)
				}
			} else if wantFailure {
				if !errors.Is(err, failure) || got != nil {
					t.Fatalf("failure not preserved: %v %#v", err, got)
				}
			} else if err != nil {
				t.Fatal(err)
			} else if tc.empty || tc.nilData || tc.noTables {
				if got != nil {
					t.Fatalf("no row returned model: %#v", got)
				}
			} else {
				var want any = &WAPSigninTotalModel{IDNum: 37}
				if tc.user {
					want = &WAPSigninUserModel{Nickname: legacy.TextFromString("raw&/<x>"), Password: legacy.TextFromString("password-value"), MoneyName: legacy.TextFromString("money-value")}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("sparse output differs: %#v", got)
				}
			}
			wantStages := []string{"new-builder", "append/select", "append/where", "new-parameters", "new-parameter/@userid", "set-value/@userid", "new-model/TotalSignins2", "builder-to-string", "execute-dataset"}
			if tc.user {
				wantStages[6] = "new-model/Duser"
			}
			if tc.failureStage != "" {
				stop := tc.failureStage + "/" + tc.failureName
				for i, s := range wantStages {
					if s == stop {
						wantStages = wantStages[:i+1]
						break
					}
				}
			}
			var gotStages []string
			for i, event := range events {
				stage := event.Stage
				if event.Name != "" {
					stage += "/" + event.Name
				}
				gotStages = append(gotStages, stage)
				completed := !(i == len(events)-1 && (tc.failureStage != "" || tc.queryFail))
				if event.Completed != completed {
					t.Fatalf("completion at %s: %v", stage, event.Completed)
				}
			}
			if !reflect.DeepEqual(gotStages, wantStages) {
				t.Fatalf("envelope order: %v want %v", gotStages, wantStages)
			}
			selectLiteral := "select Top 1 Total,LastSigninTime from wap_qiandao_total "
			if tc.user {
				selectLiteral = "select top 1 nickname,password,moneyname from [user] "
			}
			for _, event := range events {
				if event.Stage == "append" {
					want := selectLiteral
					if event.Name == "where" {
						want = " where userid=@userid "
					}
					if !reflect.DeepEqual(event.Text, legacy.TextFromString(want)) {
						t.Fatal("original Append literal differs")
					}
				}
			}
			if tc.failureStage != "" {
				if queries != 0 || captured != nil || len(mapperEvents) != 0 {
					t.Fatal("failure executed later model/query/map")
				}
			} else if queries != 1 || queryParameter == nil || !reflect.DeepEqual(querySQL, legacy.TextFromString(selectLiteral+" where userid=@userid ")) {
				t.Fatal("exact SQL/single query differs")
			}
			if tc.mapperStage != "" {
				want := &WAPSigninUserModel{Nickname: legacy.TextFromString("raw&/<x>"), Password: legacy.TextFromString("password-value")}
				if !reflect.DeepEqual(captured, want) {
					t.Fatalf("partial mutation lost: %#v", captured)
				}
			}
			if tc.parseFail && !reflect.DeepEqual(captured, &WAPSigninTotalModel{}) {
				t.Fatal("parse failure mutated model")
			}
		})
	}
	t.Run("fresh-four-calls", func(t *testing.T) {
		var params []*WAPSigninListParameter
		var models []any
		var commands []legacy.Text
		ctx := context.Background()
		options := WAPSigninReadQueryOptions{Dataset: WAPSigninSparseDatasetOptions{Formatting: WAPCounterFormattingZhCN()},
			UserCreated:  func(m *WAPSigninUserModel) { models = append(models, m) },
			TotalCreated: func(m *WAPSigninTotalModel) { models = append(models, m) }}
		conn := &signinReadTestConnection{query: func(gotCtx context.Context, typ int32, text legacy.Text, p []*WAPSigninListParameter) (*WAPCounterDataset, error) {
			if gotCtx != ctx || typ != 1 || len(p) != 1 || p[0].Value.(*WAPCountInt64).Value != 123 {
				t.Fatal("fresh query input")
			}
			params = append(params, p[0])
			commands = append(commands, append(legacy.Text{}, text...))
			return signinReadTestData(len(params)%2 == 1), nil
		}}
		dal := &WAPSigninReadDAL{Connection: conn}
		for i := 0; i < 4; i++ {
			if model, err := signinReadTestCall(dal, ctx, 123, i%2 == 0, options); err != nil || model == nil {
				t.Fatalf("fresh call %d: %v", i, err)
			}
		}
		if len(params) != 4 || len(models) != 4 || len(commands) != 4 {
			t.Fatal("merged/cached reads")
		}
		for i := range params {
			want := "select Top 1 Total,LastSigninTime from wap_qiandao_total  where userid=@userid "
			if i%2 == 0 {
				want = "select top 1 nickname,password,moneyname from [user]  where userid=@userid "
			}
			if !reflect.DeepEqual(commands[i], legacy.TextFromString(want)) {
				t.Fatal("fresh command changed")
			}
			for j := 0; j < i; j++ {
				if params[i] == params[j] || params[i].Value == params[j].Value || models[i] == models[j] {
					t.Fatal("parameter/box/model reused")
				}
			}
		}
	})
}
