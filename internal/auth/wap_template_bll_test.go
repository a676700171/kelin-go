package auth

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type templateTestBLL func(int64, int64) (*WAPWebTemplateModel, error)

func (b templateTestBLL) GetModel(site, column int64) (*WAPWebTemplateModel, error) {
	return b(site, column)
}

func testLocalTemplateBLL(p WAPWebTemplateSteps) WAPWebTemplateSteps {
	factory, lookup := p.Factory, p.Lookup
	p.NewBLL = func(instance legacy.Text) (WAPWebTemplateBLL, error) {
		if err := factory(instance); err != nil {
			return nil, err
		}
		return templateTestBLL(lookup), nil
	}
	p.Factory, p.Lookup = nil, nil
	return p
}

func TestWAPTemplateBLLIsLocalAcrossRecursiveCalls(t *testing.T) {
	text := legacy.TextFromString
	outer := NewWAPHomepageState()
	outer.Ver, outer.SiteID, outer.ClassID = text("3"), text("1000"), text("7")
	outer.Class = &WAPClassModel{ClassID: 7, TypePath: text("null/index.aspx")}
	inner := NewWAPHomepageState()
	inner.Ver, inner.SiteID, inner.ClassID = text("3"), text("2000"), text("0")
	events := []string{}
	instances := 0
	p := WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }, Template: WAPWebTemplateSteps{
		Config: func(legacy.Text) (legacy.Text, error) { return text("instance"), nil },
		NewBLL: func(legacy.Text) (WAPWebTemplateBLL, error) {
			instances++
			id := strconv.Itoa(instances)
			events = append(events, "new:"+id)
			return templateTestBLL(func(site, column int64) (*WAPWebTemplateModel, error) {
				events = append(events, "lookup:"+id+":"+strconv.FormatInt(site, 10))
				return &WAPWebTemplateModel{HTML3List: text("body" + id + "</body>"), Config3List: text("")}, nil
			}), nil
		},
		Factory: func(legacy.Text) error { t.Fatal("NewBLL fell back to split factory"); return nil },
		Lookup:  func(int64, int64) (*WAPWebTemplateModel, error) { t.Fatal("NewBLL lost its receiver"); return nil, nil },
		CSS:     func(legacy.Text, legacy.Text) (legacy.Text, error) { return text(""), nil },
		IndexOf: func(legacy.Text, legacy.Text) (int, error) { return 1, nil },
	}, Lower: legacy.CLRLowerZhCN,
		Charge: func(legacy.Text, legacy.Text, legacy.Text) error { events = append(events, "charge"); return nil },
	}
	p.Query = func() (legacy.Text, error) {
		events = append(events, "query")
		got, err := ShowWAPLiveWEBIndex(inner, p)
		if err != nil || got.String() != "body2</body>" {
			t.Fatal("nested call did not use its own BLL", err)
		}
		return text("query"), nil
	}
	got, err := ShowWAPLiveWEBIndex(outer, p)
	if err != nil || got.String() != "body1</body>" || !reflect.DeepEqual(events, []string{"new:1", "query", "new:2", "lookup:2:2000", "charge", "lookup:1:1000"}) {
		t.Fatal("recursive call replaced outer template receiver", err, events)
	}
}

func TestWAPTemplateBLLDoesNotPrecheckUnreachedReceiver(t *testing.T) {
	text := legacy.TextFromString
	s := NewWAPHomepageState()
	s.Ver, s.SiteID, s.ClassID = text("3"), text("bad"), text("0")
	calls := 0
	p := WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }, Template: WAPWebTemplateSteps{
		Config: func(legacy.Text) (legacy.Text, error) { return text("instance"), nil },
		NewBLL: func(legacy.Text) (WAPWebTemplateBLL, error) { calls++; return nil, nil },
	}}
	if _, err := ShowWAPLiveWEBIndex(s, p); !errors.Is(err, legacy.ErrCLRFormat) || calls != 1 {
		t.Fatal("null template receiver was checked before Int64.Parse", err, calls)
	}
	s.SiteID = text("1000")
	if _, err := ShowWAPLiveWEBIndex(s, p); !errors.Is(err, legacy.ErrCLRNullString) || calls != 2 {
		t.Fatal("null template receiver at GetModel did not throw", err, calls)
	}
	s.Ver = text("1")
	if got, err := ShowWAPLiveWEBIndex(s, p); err != nil || got == nil || len(got) != 0 || calls != 2 {
		t.Fatal("non-web version entered template constructor", err, calls)
	}
}
