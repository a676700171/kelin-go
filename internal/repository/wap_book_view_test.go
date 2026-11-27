package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookViewBindingConnector struct {
	err   error
	opens int
	ctx   context.Context
}

func (c *bookViewBindingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c.opens++
	c.ctx = ctx
	return nil, c.err
}

func (c *bookViewBindingConnector) Driver() driver.Driver { return bookViewBindingDriver{} }

type bookViewBindingDriver struct{}

func (bookViewBindingDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("connector bypassed")
}

func bookViewBindingDB(t *testing.T, marker string) (*sql.DB, *bookViewBindingConnector) {
	t.Helper()
	c := &bookViewBindingConnector{err: errors.New(marker)}
	db := sql.OpenDB(c)
	t.Cleanup(func() { _ = db.Close() })
	return db, c
}

func TestBookViewBindingRetainsSavedForumAndUserProviders(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "saved request")
	forumDB, forumOpen := bookViewBindingDB(t, "saved first forum open")
	laterDB, laterOpen := bookViewBindingDB(t, "saved later forum open")
	userDB, userOpen := bookViewBindingDB(t, "saved first user open")
	laterUserDB, laterUserOpen := bookViewBindingDB(t, "saved later user open")
	providers := map[string]*WAPBLLConnection{
		"forum":      {CommandDB: forumDB},
		"later":      {CommandDB: laterDB},
		"user":       {CommandDB: userDB},
		"later-user": {CommandDB: laterUserDB},
	}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return providers[name.String()], nil
	}}
	p := r.BindBookViewBody(ctx, auth.WAPBookViewBodySteps{})
	if resolves != 0 || r.bbsLast.Load() != nil || r.last.Load() != nil {
		t.Fatal("binding resolved a provider or assigned constructor statics")
	}
	forum, err := p.NewBBS(legacy.TextFromString("forum"))
	if err != nil {
		t.Fatal(err)
	}
	user, err := r.NewUserBLL(legacy.TextFromString("user"))
	if err != nil {
		t.Fatal(err)
	}
	later, err := p.NewBBS(legacy.TextFromString("later"))
	if err != nil {
		t.Fatal(err)
	}
	laterUser, err := r.NewUserBLL(legacy.TextFromString("later-user"))
	if err != nil {
		t.Fatal(err)
	}
	if resolves != 4 || forumOpen.opens+laterOpen.opens+userOpen.opens+laterUserOpen.opens != 0 {
		t.Fatal("constructors opened SQL instead of only saving providers")
	}
	if forum.(*WAPBBSListBLL).dal.connection != providers["forum"] || later.(*WAPBBSListBLL).dal.connection != providers["later"] || user.dal.connection != providers["user"] {
		t.Fatal("constructor did not retain its own DAL provider")
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("bound operation used runtime's latest provider")
		return nil, nil
	}
	for _, item := range []struct {
		owner any
		open  *bookViewBindingConnector
	}{{forum, forumOpen}, {later, laterOpen}} {
		if model, err := p.GetModel(item.owner, 41); model != nil || !errors.Is(err, item.open.err) {
			t.Fatalf("GetModel did not open its captured provider: model=%v err=%v", model, err)
		}
		// Invalid text must not hide a failure opening that same saved provider.
		if err := p.UpdateXiNuHan(item.owner, legacy.TextFromString("bad site"), legacy.TextFromString("bad id"), legacy.TextFromString("0")); !errors.Is(err, item.open.err) {
			t.Fatalf("UpdateXiNuHan did not open its captured provider: %v", err)
		}
		if item.open.opens != 2 || item.open.ctx.Value(contextKey{}) != "saved request" {
			t.Fatal("forum operations lost their saved request/provider")
		}
	}
	for _, item := range []struct {
		owner *WAPUserBLL
		open  *bookViewBindingConnector
	}{{user, userOpen}, {laterUser, laterUserOpen}} {
		if err := p.UpdateSQL(item.owner, legacy.TextFromString("unmapped SQL")); !errors.Is(err, item.open.err) {
			t.Fatalf("UpdateSQL did not use the captured user DAL: %v", err)
		}
		if item.open.opens != 1 || item.open.ctx.Value(contextKey{}) != "saved request" {
			t.Fatal("UpdateSQL lost its saved user/request provider")
		}
	}
	if r.LastBBSListInstance().String() != "later" || r.LastInstance().String() != "later-user" {
		t.Fatal("bound operations overwrote constructor statics")
	}
}

func TestBookViewBindingPreservesEveryNonNilCallback(t *testing.T) {
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return nil, errors.New("override bypassed")
	}}
	var input auth.WAPBookViewBodySteps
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
	p := r.BindBookViewBody(context.Background(), input)
	bound := reflect.ValueOf(p)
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
			t.Fatalf("non-nil %s callback was replaced", bound.Type().Field(i).Name)
		}
	}
	if resolves != 0 {
		t.Fatal("custom coverage resolved production storage")
	}
}

func TestBookViewBindingPendingClassificationAndReceiverBoundaries(t *testing.T) {
	custom := errors.New("custom pending")
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("receiver/classification validation resolved a provider")
		return nil, nil
	}}
	p := r.BindBookViewBody(context.Background(), auth.WAPBookViewBodySteps{
		IsPending: func(err error) bool { return errors.Is(err, custom) },
	})
	for _, err := range []error{custom, ErrWAPBBSListStoragePending, auth.ErrWAPCounterMapperPending, auth.ErrWAPUserVisitDALPending, legacy.ErrCLRMembershipFormatPending, auth.ErrWAPBBSPreNextPending} {
		if !p.IsPending(errors.Join(errors.New("wrapped"), err)) {
			t.Fatalf("pending classification lost %v", err)
		}
	}
	if p.IsPending(nil) || p.IsPending(errors.New("ordinary")) {
		t.Fatal("ordinary errors became pending")
	}
	for _, owner := range []any{nil, (*WAPBBSListBLL)(nil), &WAPBBSListBLL{}} {
		if _, err := p.GetModel(owner, 1); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("GetModel null receiver: %T %v", owner, err)
		}
		if err := p.UpdateXiNuHan(owner, nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("UpdateXiNuHan null receiver: %T %v", owner, err)
		}
		if _, err := p.Navigation.GetPreNextTitle(owner, nil, nil, nil, nil, nil, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("navigation null receiver: %T %v", owner, err)
		}
	}
	for _, owner := range []any{nil, (*WAPUserBLL)(nil), &WAPUserBLL{}} {
		if err := p.UpdateSQL(owner, nil); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatalf("UpdateSQL null receiver: %T %v", owner, err)
		}
	}
	if _, err := p.GetModel(&WAPUserBLL{}, 1); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatalf("user owner accepted by forum model: %v", err)
	}
	if err := p.UpdateXiNuHan(&WAPUserBLL{}, nil, nil, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
		t.Fatalf("user owner accepted by forum update: %v", err)
	}
	if err := p.UpdateSQL(&WAPBBSListBLL{}, nil); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
		t.Fatalf("forum owner accepted by user UpdateSQL: %v", err)
	}
}
