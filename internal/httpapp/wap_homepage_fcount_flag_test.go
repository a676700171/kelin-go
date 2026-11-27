package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type homepageFcountFlagOwner struct {
	query func(context.Context, int32, legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error)
}

func (o *homepageFcountFlagOwner) QueryFcountSubMoneyFlag(ctx context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
	return o.query(ctx, command, source)
}

func (*homepageFcountFlagOwner) QueryCodeWEB(context.Context, legacy.Text) (*auth.WAPTitleDataset, error) {
	panic("Fcount flag must not query CodeWEB")
}

func TestWAPHomepageFcountFlagSavedLeafBinding(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	ctx := context.WithValue(context.Background(), struct{}{}, "flag-request-context")
	reads := 0
	stop := errors.New("original flag ExecuteDataset failed")
	var providerError error
	owner := &homepageFcountFlagOwner{query: func(gotCtx context.Context, command int32, source legacy.Text) (*auth.WAPFcountSubMoneyFlagDataset, error) {
		reads++
		if gotCtx != ctx || command != 1 || source.String() != "select SubMoneyFlag from fcount where fip='::1' and fuserid=1000 and userid=7" {
			t.Fatal("homepage flag owner/context/parsed SQL changed", command, source)
		}
		if providerError != nil {
			return nil, providerError
		}
		return auth.NewWAPFcountSubMoneyFlagDataset([]*auth.WAPFcountSubMoneyFlagRow{{Cells: map[string]any{"SubMoneyFlag": &auth.WAPCountString{Value: text("CPASS7,")}}}}), nil
	}}
	if err := f.WAPCache.SetConnectionHandle(owner); err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.SetInstanceName(text("must-not-re-resolve")); err != nil {
		t.Fatal(err)
	}
	f.WAPCache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) {
		t.Fatal("homepage flag re-resolved mutable InstanceName")
		return nil, nil
	}
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	view := f.homepageViewSteps(ctx, p)
	if reads != 0 || view.Visit != nil || view.UpdateSQL == nil || view.ShowPassword != nil {
		t.Fatal("assembly executed flag query, omitted the saved update binder or enabled missing visitor/password output")
	}
	got, err := view.Flag(text(" +001000 "), text("007"), text("::1"))
	if err != nil || got.String() != "CPASS7," || reads != 1 {
		t.Fatal("bound original flag leaf failed", got, err, reads)
	}
	providerError = stop
	if _, err := view.Flag(text("1000"), text("7"), text("::1")); !errors.Is(err, stop) || reads != 2 {
		t.Fatal("provider failure became an empty flag", err, reads)
	}
	if _, err := view.Flag(nil, text("bad"), text("::1")); reads != 2 {
		t.Fatal("parse failure opened connection", err)
	} else {
		var null *auth.WAPFcountSubMoneyFlagNullArgumentError
		if !errors.As(err, &null) {
			t.Fatal("null parse semantics changed", err)
		}
	}
	if !wapHomepageMessagePending(auth.ErrWAPFcountSubMoneyFlagPending) {
		t.Fatal("migration pending was mistaken for a CLR runtime diagnostic")
	}
}

func TestWAPHomepageFcountExplicitFormatting(t *testing.T) {
	f := runtimeWAPRender(t)
	text := legacy.TextFromString
	events := []string{}
	stop := errors.New("format-user")
	f.WAPFcountFlagFormat = WAPFcountFlagFormatting{
		ParseInt64: func(value legacy.Text) (int64, error) {
			events = append(events, "parse:"+value.String())
			return auth.ParseWAPFcountSubMoneyFlagInt64ZhCN(value)
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			if value == 7 {
				events = append(events, "format-site")
				return text("NEG7"), nil
			}
			events = append(events, "format-user")
			return nil, stop
		},
	}
	f.WAPCache = nil
	if _, err := f.homepageFcountFlag(context.Background(), text("7"), text("8"), nil); !errors.Is(err, stop) {
		t.Fatal("explicit formatter/failure replaced by default culture or owner access", err)
	}
	if len(events) != 4 || events[0] != "parse:7" || events[1] != "parse:8" || events[2] != "format-site" || events[3] != "format-user" {
		t.Fatal("parse-both before format-both ordering changed", events)
	}
}
