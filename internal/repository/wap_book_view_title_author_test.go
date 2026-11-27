package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookViewTitleAuthorBindingSavedOwners(t *testing.T) {
	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, "detail request")
	userDB, userOpen := bookViewBindingDB(t, "author provider")
	adDB, adOpen := bookViewBindingDB(t, "advertisement provider")
	providers := map[string]*WAPBLLConnection{
		"author": {Users: Users{DB: userDB, Timeout: time.Second}},
		"ad":     {CommandDB: adDB},
		"later":  {},
	}
	resolves := 0
	r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		return providers[name.String()], nil
	}}
	p := r.BindBookViewTitleAuthor(ctx, auth.WAPBookViewTitleAuthorSteps{})
	if resolves != 0 {
		t.Fatal("binding eagerly constructed BLLs")
	}
	user, err := p.NewUser(legacy.TextFromString("author"))
	if err != nil {
		t.Fatal(err)
	}
	ad, err := p.NewAd(legacy.TextFromString("ad"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.NewUser(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	if _, err := p.NewAd(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	if resolves != 4 || userOpen.opens+adOpen.opens != 0 {
		t.Fatal("constructors did I/O or lost provider resolution")
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("query resolved the latest provider")
		return nil, nil
	}
	if result, err := p.UserInfo(user, legacy.TextFromString("bad id"), nil); result != nil || !errors.Is(err, userOpen.err) {
		t.Fatal("author query lost saved provider/open-before-conversion order", result, err)
	}
	if result, err := p.AdModel(ad, nil); result != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("advertisement null SQL lost original pre-open failure", result, err)
	}
	if result, err := p.AdModel(ad, legacy.TextFromString(" and systype='bbs' and siteid=1000")); result != nil || !errors.Is(err, adOpen.err) {
		t.Fatal("advertisement query lost saved provider", result, err)
	}
	if userOpen.opens != 1 || adOpen.opens != 1 || userOpen.ctx.Value(key{}) != "detail request" || adOpen.ctx.Value(key{}) != "detail request" {
		t.Fatal("operations lost saved request/providers")
	}
}

func TestBookViewTitleAuthorBindingPreservesOverrides(t *testing.T) {
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("override resolved production provider")
		return nil, nil
	}}
	var p auth.WAPBookViewTitleAuthorSteps
	v := reflect.ValueOf(&p).Elem()
	for i := 0; i < v.NumField(); i++ {
		kind := v.Field(i).Type()
		v.Field(i).Set(reflect.MakeFunc(kind, func([]reflect.Value) []reflect.Value {
			out := make([]reflect.Value, kind.NumOut())
			for j := range out {
				out[j] = reflect.Zero(kind.Out(j))
			}
			return out
		}))
	}
	b := reflect.ValueOf(r.BindBookViewTitleAuthor(context.Background(), p))
	for i := 0; i < v.NumField(); i++ {
		if b.Field(i).Pointer() != v.Field(i).Pointer() {
			t.Fatal("non-nil callback replaced", v.Type().Field(i).Name)
		}
	}
}
