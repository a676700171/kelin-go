package httpapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bookClassSmallTypeOwner struct {
	t     *testing.T
	ctx   context.Context
	calls int
}

func (o *bookClassSmallTypeOwner) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	o.t.Fatal("wrong code WEB query")
	return nil, nil
}
func (o *bookClassSmallTypeOwner) QueryWAPSmallTypeName(ctx context.Context, command int32, sql legacy.Text) (*auth.WAPCountDataset, error) {
	o.calls++
	if ctx != o.ctx || command != 1 || sql.String() != "select subclassname from wap2_smalltype where siteid=2000 and id=7" {
		o.t.Fatal("saved smalltype provider/context/input changed", command, sql)
	}
	return auth.NewWAPCountDataset([]*auth.WAPCountRow{{Cells: map[string]any{"subclassname": &auth.WAPCountString{Value: legacy.TextFromString("original-name")}}}}), nil
}

func TestBookListClassBindingIsLazyAndUsesSavedRuntimeOwner(t *testing.T) {
	ctx := context.WithValue(context.Background(), struct{}{}, "request")
	owner := &bookClassSmallTypeOwner{t: t, ctx: ctx}
	config, connections, clocks := 0, 0, 0
	cache := &auth.WAPCacheRuntime{
		Config: func(name legacy.Text) (legacy.Text, error) {
			config++
			if name.String() == "InstanceName" {
				return legacy.TextFromString("saved-instance"), nil
			}
			return legacy.TextFromString("1"), nil
		},
		Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
			connections++
			if name.String() != "saved-instance" {
				t.Fatal("wrong initial provider")
			}
			return owner, nil
		},
		Clock: func() (time.Time, error) { clocks++; return time.Date(2020, 1, 2, 3, 4, 5, 0, legacy.Shanghai()), nil },
	}
	s := &auth.WAPBookListState{WAPLoadBodyState: auth.NewWAPHomepageState()}
	stop := errors.New("Response.End")
	base := auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{ShowTip: func(message, back legacy.Text) error {
		if message.String() != "tip" || back.String() != "back" {
			t.Fatal("tip arguments changed")
		}
		return stop
	}}}
	p := (LegacyFlow{WAPCache: cache}).bindBookListClass(ctx, s, nil, base, auth.WAPBookListClassSteps{})
	if config != 0 || connections != 0 || clocks != 0 || owner.calls != 0 {
		t.Fatal("binder executed a dependency")
	}
	if p.CheckFunction == nil {
		t.Fatal("self-owned forum function gate was not bound")
	}
	if config != 0 || connections != 0 {
		t.Fatal("default gate consulted retired vendor source")
	}
	if value, err := p.OpenCache(); err != nil || value.String() != "1" {
		t.Fatal("cache enabled binding", value, err)
	}
	if err := cache.SetInstanceName(legacy.TextFromString("late-instance")); err != nil {
		t.Fatal(err)
	}
	if value, err := p.SmallTypeName(legacy.TextFromString("2000"), legacy.TextFromString("7")); err != nil || value.String() != "original-name" || connections != 1 || owner.calls != 1 {
		t.Fatal("smalltype lost saved owner", value, err, connections, owner.calls)
	}
	if value, err := p.Numeric(legacy.TextFromString(" +7 ")); err != nil || !value {
		t.Fatal("original numeric not bound", value, err)
	}
	if value, err := p.ArrayPart(legacy.TextFromString("a|b"), '|', 1); err != nil || value.String() != "b" {
		t.Fatal("original array leaf not bound", value, err)
	}
	if total, err := p.TotalCache(); err != nil || total.Owner != cache.Temp.Load() {
		t.Fatal("total cache replaced runtime dictionary", total, err)
	}
	if rows, err := p.BBSCache(); err != nil || rows.Owner != cache.BBS.Load() {
		t.Fatal("BBS cache replaced runtime dictionary", rows, err)
	}
	if err := p.ShowTip(legacy.TextFromString("tip"), legacy.TextFromString("back")); err != stop {
		t.Fatal("nonlocal tip altered", err)
	}
	if clocks != 2 || connections != 1 {
		t.Fatal("bound helpers repeated initialization", clocks, connections)
	}
}

func TestBookListClassBindingOverridesAndPagePendingClassifier(t *testing.T) {
	stop := errors.New("explicit class adapter")
	p := auth.WAPBookListClassSteps{
		Common:        auth.WAPBookListNewSteps{IsPending: func(err error) bool { return err == stop }},
		ShowTip:       func(legacy.Text, legacy.Text) error { return stop },
		Numeric:       func(legacy.Text) (bool, error) { return false, stop },
		SmallTypeName: func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, stop },
		ArrayPart:     func(legacy.Text, uint16, int) (legacy.Text, error) { return nil, stop },
		CheckFunction: func(legacy.Text, int64) error { return stop },
		OpenCache:     func() (legacy.Text, error) { return nil, stop },
		TotalCache:    func() (*auth.WAPBookListTotalCache, error) { return nil, stop },
		BBSCache:      func() (*auth.WAPBookListCache, error) { return nil, stop },
		GetTop:        func(any, legacy.Text) (*auth.WAPBBSList, error) { return nil, stop },
	}
	f := LegacyFlow{}
	p = f.bindBookListClass(context.Background(), nil, nil, auth.WAPHomepageSteps{}, p)
	if !p.Common.IsPending(stop) || !p.Common.IsPending(auth.ErrWAPCheckFunctionPending) || !p.Common.IsPending(auth.ErrWAPSmallTypeNamePending) {
		t.Fatal("pending classifier lost explicit/feature/helper pending")
	}
	if err := p.ShowTip(nil, nil); err != stop {
		t.Fatal("tip override replaced")
	}
	if _, err := p.Numeric(nil); err != stop {
		t.Fatal("numeric override replaced")
	}
	if _, err := p.SmallTypeName(nil, nil); err != stop {
		t.Fatal("smalltype override replaced")
	}
	if _, err := p.ArrayPart(nil, 0, 0); err != stop {
		t.Fatal("array override replaced")
	}
	if err := p.CheckFunction(nil, 0); err != stop {
		t.Fatal("gate override replaced")
	}
	if _, err := p.OpenCache(); err != stop {
		t.Fatal("open cache override replaced")
	}
	if _, err := p.TotalCache(); err != stop {
		t.Fatal("total cache override replaced")
	}
	if _, err := p.BBSCache(); err != stop {
		t.Fatal("BBS cache override replaced")
	}
	if _, err := p.GetTop(nil, nil); err != stop {
		t.Fatal("top override replaced")
	}
	page := f.bindBookListPage(context.Background(), nil, nil, auth.WAPHomepageSteps{}, auth.WAPBookListPageSteps{Class: func(*auth.WAPBookListState) error { return stop }, ClassSteps: p})
	if !page.New.IsPending(auth.ErrWAPCheckFunctionPending) || !page.New.IsPending(auth.ErrWAPSmallTypeNamePending) {
		t.Fatal("dispatcher Common replacement lost pending domain")
	}
	if err := page.Class(nil); err != stop {
		t.Fatal("explicit legacy class override replaced")
	}
}
