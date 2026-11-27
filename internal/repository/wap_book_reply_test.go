package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookReplyBindingRetainsSavedForumProviderAndRequest(t *testing.T) {
	type requestKey struct{}
	ctx := context.WithValue(context.Background(), requestKey{}, "reply-request")
	firstDB, firstOpen := bookViewBindingDB(t, "first reply provider open")
	laterDB, laterOpen := bookViewBindingDB(t, "later reply provider open")
	providers := map[string]*WAPBLLConnection{
		"first": {CommandDB: firstDB},
		"later": {CommandDB: laterDB},
	}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return providers[instance.String()], nil
	}}
	p := r.BindBookReplyPage(ctx, auth.WAPBookReplyPageSteps{})
	if resolves != 0 || r.bbsLast.Load() != nil || r.last.Load() != nil {
		t.Fatal("reply binding eagerly resolved a provider or changed constructor statics")
	}
	first, err := p.NewBBSBLL(legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	later, err := p.NewBBSBLL(legacy.TextFromString("later"))
	if err != nil {
		t.Fatal(err)
	}
	if resolves != 2 || firstOpen.opens != 0 || laterOpen.opens != 0 {
		t.Fatal("reply constructors opened storage instead of capturing providers")
	}
	if first.(*WAPBBSListBLL).dal.connection != providers["first"] || later.(*WAPBBSListBLL).dal.connection != providers["later"] {
		t.Fatal("reply constructor lost its saved DAL")
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("GetModel used the latest resolver instead of the saved BLL")
		return nil, nil
	}
	for _, item := range []struct {
		owner any
		open  *bookViewBindingConnector
	}{{first, firstOpen}, {later, laterOpen}} {
		model, err := p.GetModel(item.owner, 41)
		if model != nil || !errors.Is(err, item.open.err) || item.open.opens != 1 || item.open.ctx.Value(requestKey{}) != "reply-request" {
			t.Fatal("reply GetModel lost captured context/provider or masked open error", model, err, item.open.opens)
		}
	}
	if r.LastBBSListInstance().String() != "later" || r.last.Load() != nil {
		t.Fatal("reply reads rewrote forum constructor statics or constructed a user BLL")
	}
}

func TestBookReplyBindingPreservesEveryOverride(t *testing.T) {
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("override bypassed")
	}}
	var input auth.WAPBookReplyPageSteps
	v := reflect.ValueOf(&input).Elem()
	calls := make([]int, v.NumField())
	for i := 0; i < v.NumField(); i++ {
		i := i
		kind := v.Field(i).Type()
		if kind.Kind() != reflect.Func {
			continue
		}
		v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
			calls[i]++
			out := make([]reflect.Value, kind.NumOut())
			for j := range out {
				out[j] = reflect.Zero(kind.Out(j))
			}
			return out
		}))
	}
	marker := errors.New("model accessor override")
	input.Model.UserText = func(any, string) (legacy.Text, error) { return nil, marker }
	bound := reflect.ValueOf(r.BindBookReplyPage(context.Background(), input))
	for i := 0; i < bound.NumField(); i++ {
		field := bound.Field(i)
		if field.Kind() != reflect.Func {
			continue
		}
		args := make([]reflect.Value, field.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(field.Type().In(j))
		}
		field.Call(args)
		if calls[i] != 1 {
			t.Fatal("non-nil reply callback replaced", bound.Type().Field(i).Name)
		}
	}
	p := bound.Interface().(auth.WAPBookReplyPageSteps)
	if _, err := p.Model.UserText(nil, "Version"); err != marker || resolves != 0 {
		t.Fatal("reply override resolved production storage or lost model accessor", err)
	}
}

func TestBookReplyBindingNullTypedNilAndWrongOwner(t *testing.T) {
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("receiver validation resolved production storage")
		return nil, nil
	}}
	p := r.BindBookReplyPage(context.Background(), auth.WAPBookReplyPageSteps{})
	for _, owner := range []any{nil, (*WAPBBSListBLL)(nil), &WAPBBSListBLL{}} {
		if model, err := p.GetModel(owner, 1); model != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("reply null receiver did not preserve CLR exception", owner, model, err)
		}
	}
	for _, owner := range []any{&WAPUserBLL{}, (*WAPUserBLL)(nil), struct{}{}, "forum"} {
		if model, err := p.GetModel(owner, 1); model != nil || !errors.Is(err, ErrWAPBBSListStoragePending) || errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("reply wrong BLL type became permission/model success or CLR null", owner, model, err)
		}
	}
	var missing *WAPBLLRuntime
	if _, err := missing.BindBookReplyPage(context.Background(), auth.WAPBookReplyPageSteps{}).NewBBSBLL(nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatal("missing runtime became an original successful constructor", err)
	}
	if r.bbsLast.Load() != nil {
		t.Fatal("receiver checks ran a forum constructor")
	}
}

func TestBookReplyBindingConstructorFailureKeepsOriginalAssignmentOrder(t *testing.T) {
	failure := errors.New("saved provider resolve failed")
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if instance.String() != "failed-instance" {
			t.Fatal("constructor instance changed", instance)
		}
		return nil, failure
	}}
	p := r.BindBookReplyPage(context.Background(), auth.WAPBookReplyPageSteps{})
	if _, err := p.NewBBSBLL(legacy.TextFromString("failed-instance")); err != failure {
		t.Fatal("constructor replaced provider error", err)
	}
	if r.LastBBSListInstance().String() != "failed-instance" || r.last.Load() != nil {
		t.Fatal("constructor failure rolled back original forum static or touched user static")
	}
}
