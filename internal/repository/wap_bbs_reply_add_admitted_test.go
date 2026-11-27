package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBBSReplyAddAdmittedSingleCapture(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	owner := &WAPBLLConnection{Identity: legacy.TextFromString("saved")}
	b := &WAPBBSReplyBLL{ctx: ctx, dal: &wapBBSReplyDAL{connection: owner}}
	model := replyTypedModel()
	model.Content = nil
	var events []*auth.WAPBBSReplyAddEvent
	var admitted []*auth.WAPBBSReplyParameter
	var admittedSQL legacy.Text
	admissions, executions := 0, 0
	id, err := b.AddAdmittedControlled(model, func(gotCtx context.Context, gotOwner *WAPBLLConnection, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) error {
		admissions++
		if gotCtx != ctx || gotOwner != owner || command != 1 || source.String() != auth.WAPBBSReplyAddCommand || len(parameters) != 13 {
			t.Fatal("admission did not receive the saved context/owner/original command")
		}
		if value, ok := parameters[5].Value.(legacy.Text); !ok || value != nil {
			t.Fatal("admission replayed null parameter preparation", parameters[5].Value)
		}
		admitted, admittedSQL = parameters, source
		return nil
	}, auth.WAPBBSReplyAddSteps{
		Connection: func() (any, error) {
			t.Fatal("caller connection replaced the saved DAL")
			return nil, nil
		},
		Observe: func(event *auth.WAPBBSReplyAddEvent) error {
			events = append(events, event)
			return nil
		},
		ExecuteScalar: func(saved any, command int32, source legacy.Text, parameters []*auth.WAPBBSReplyParameter) (any, error) {
			executions++
			if admissions != 1 || saved != owner || command != 1 || &parameters[0] != &admitted[0] || &source[0] != &admittedSQL[0] {
				t.Fatal("executor did not receive the same captured command/parameter array after admission")
			}
			for i, parameter := range parameters {
				if parameter != admitted[i] {
					t.Fatal("parameter object was reconstructed", i)
				}
			}
			return int64(37), nil
		},
	})
	if err != nil || id != 37 || admissions != 1 || executions != 1 {
		t.Fatal(id, err, admissions, executions)
	}
	wantNames := []string{"devid", "userid", "nickname", "classid", "bookid", "content", "redate", "myGetMoney", "book_top", "HangBiaoShi", "ischeck", "isdown", "reply"}
	counts := make(map[string]int)
	var order []string
	constructed := make(map[string]*auth.WAPBBSReplyParameter)
	for _, event := range events {
		key := event.Stage + ":" + event.Name
		counts[key]++
		order = append(order, key)
		if !event.Completed {
			t.Fatal("successful operation incomplete", key)
		}
		if event.Stage == "parameter-new" {
			constructed[event.Name] = event.Parameter
		}
		if event.Stage == "parameter-value" && event.Parameter != constructed[event.Name] {
			t.Fatal("Value setter used a different parameter", event.Name)
		}
	}
	for i, name := range wantNames {
		for _, key := range []string{"parameter-new:@" + name, "getter:" + name, "parameter-value:@" + name} {
			if counts[key] != 1 {
				t.Fatal("construction/getter/setter was replayed", key, counts[key])
			}
		}
		if constructed["@"+name] != admitted[i] {
			t.Fatal("admission did not borrow constructed parameters", name)
		}
	}
	for key, want := range map[string]int{"builder-new:": 1, "append:": 5, "parameter-array-new:": 1, "connection:": 1, "builder-to-string:": 1, "query:": 1, "convert-int64:": 1} {
		if counts[key] != want {
			t.Fatal("original operation count changed", key, counts[key])
		}
	}
	var ordinaryOrder []string
	_, err = b.AddControlled(model, auth.WAPBBSReplyAddSteps{
		Observe: func(event *auth.WAPBBSReplyAddEvent) error {
			ordinaryOrder = append(ordinaryOrder, event.Stage+":"+event.Name)
			return nil
		},
		ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) { return int64(37), nil },
	})
	if err != nil || !reflect.DeepEqual(order, ordinaryOrder) {
		t.Fatal("admission changed original operation order", err, order, ordinaryOrder)
	}
}

func TestWAPBBSReplyAddAdmittedRejectsBeforeExecutor(t *testing.T) {
	rejected := errors.New("profile admission rejected")
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{}}}
	admissions, executions, conversions := 0, 0, 0
	var query *auth.WAPBBSReplyAddEvent
	id, err := b.AddAdmittedControlled(replyTypedModel(), func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
		admissions++
		return rejected
	}, auth.WAPBBSReplyAddSteps{
		Observe: func(event *auth.WAPBBSReplyAddEvent) error {
			if event.Stage == "query" {
				query = event
			}
			return nil
		},
		ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) {
			executions++
			return int64(1), nil
		},
		ConvertInt64: func(any) (int64, error) {
			conversions++
			return 1, nil
		},
	})
	if id != 0 || err != rejected || admissions != 1 || executions != 0 || conversions != 0 || query == nil || query.Completed {
		t.Fatal(id, err, admissions, executions, conversions, query)
	}
}

func TestWAPBBSReplyAddAdmittedExecutorAndScalarErrorsPreserved(t *testing.T) {
	executorError := errors.New("executor failure after write")
	for _, tc := range []struct {
		name   string
		scalar any
		err    error
		want   error
	}{
		{name: "executor", err: executorError, want: executorError},
		{name: "dbnull-convert", scalar: &auth.WAPCountDBNull{}, want: auth.ErrWAPBBSReplyAddInvalidCast},
		{name: "datetime-convert", scalar: legacy.CLRDateTimeValue{}, want: auth.ErrWAPBBSReplyAddInvalidCast},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{}}}
			admissions, writes := 0, 0
			id, err := b.AddAdmittedControlled(replyTypedModel(), func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
				admissions++
				return nil
			}, auth.WAPBBSReplyAddSteps{
				ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) {
					writes++
					return tc.scalar, tc.err
				},
			})
			if id != 0 || err != tc.want || admissions != 1 || writes != 1 {
				t.Fatal("ordinary executor/committed scalar error was replaced or replayed", id, err, admissions, writes)
			}
		})
	}
}

func TestWAPBBSReplyAddAdmittedNullBoundaries(t *testing.T) {
	for _, b := range []*WAPBBSReplyBLL{nil, {}} {
		admissions, operations := 0, 0
		_, err := b.AddAdmittedControlled(replyTypedModel(), func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
			admissions++
			return nil
		}, auth.WAPBBSReplyAddSteps{Observe: func(*auth.WAPBBSReplyAddEvent) error { operations++; return nil }})
		if !errors.Is(err, legacy.ErrCLRNullString) || admissions != 0 || operations != 0 {
			t.Fatal("null BLL/DAL crossed original boundary", err, admissions, operations)
		}
	}
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{}}
	admissions, constructors, getters := 0, 0, 0
	_, err := b.AddAdmittedControlled(nil, func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
		admissions++
		return nil
	}, auth.WAPBBSReplyAddSteps{Observe: func(event *auth.WAPBBSReplyAddEvent) error {
		if event.Stage == "parameter-new" {
			constructors++
		}
		if event.Stage == "getter" {
			getters++
		}
		return nil
	}})
	if !errors.Is(err, legacy.ErrCLRNullString) || admissions != 0 || constructors != 13 || getters != 0 {
		t.Fatal("null model boundary changed", err, admissions, constructors, getters)
	}
	_, err = b.AddAdmittedControlled(replyTypedModel(), func(_ context.Context, owner *WAPBLLConnection, _ int32, _ legacy.Text, _ []*auth.WAPBBSReplyParameter) error {
		if owner != nil {
			t.Fatal("typed nil saved connection was replaced")
		}
		admissions++
		return nil
	}, auth.WAPBBSReplyAddSteps{ExecuteScalar: func(saved any, _ int32, _ legacy.Text, _ []*auth.WAPBBSReplyParameter) (any, error) {
		owner, ok := saved.(*WAPBLLConnection)
		if !ok || owner != nil {
			t.Fatal("typed nil owner changed before the original executor")
		}
		return nil, legacy.ErrCLRNullString
	}})
	if !errors.Is(err, legacy.ErrCLRNullString) || admissions != 1 {
		t.Fatal("nil saved owner executor boundary changed", err, admissions)
	}
}

func TestWAPBBSReplyAddAdmittedNilAdmissionDelegates(t *testing.T) {
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{}}}
	for _, scalar := range []any{nil, legacy.Text(nil), int64(19), &auth.WAPCountDBNull{}} {
		calls := 0
		steps := auth.WAPBBSReplyAddSteps{ExecuteScalar: func(any, int32, legacy.Text, []*auth.WAPBBSReplyParameter) (any, error) {
			calls++
			return scalar, nil
		}}
		wantID, wantErr := b.AddControlled(replyTypedModel(), steps)
		id, err := b.AddAdmittedControlled(replyTypedModel(), nil, steps)
		if id != wantID || err != wantErr || calls != 2 {
			t.Fatal("nil admission changed ordinary behavior", scalar, id, err, wantID, wantErr, calls)
		}
	}
	wantID, wantErr := b.Add(replyTypedModel())
	id, err := b.AddAdmitted(replyTypedModel(), nil)
	if id != wantID || !errors.Is(err, auth.ErrWAPBBSReplyAddPending) || err.Error() != wantErr.Error() {
		t.Fatal("nil admission changed default saved provider behavior", id, err, wantID, wantErr)
	}
}

func TestWAPBBSReplyAddAdmittedDefaultExecutor(t *testing.T) {
	b := &WAPBBSReplyBLL{ctx: context.Background(), dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{}}}
	admissions := 0
	_, wantErr := b.Add(replyTypedModel())
	_, err := b.AddAdmitted(replyTypedModel(), func(context.Context, *WAPBLLConnection, int32, legacy.Text, []*auth.WAPBBSReplyParameter) error {
		admissions++
		return nil
	})
	if admissions != 1 || !errors.Is(err, auth.ErrWAPBBSReplyAddPending) || err.Error() != wantErr.Error() {
		t.Fatal("admitted default executor changed original provider error", err, wantErr, admissions)
	}
}
