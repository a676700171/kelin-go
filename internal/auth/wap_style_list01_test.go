package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func styleList01Fixture(t *testing.T, action, id string) (*WAPStyleList01State, WAPStyleList01PageSteps, *[]string) {
	t.Helper()
	s, err := NewWAPStyleList01State(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("1000")
	events := []string{}
	owner := new(int)
	p := WAPStyleList01PageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "request:"+key.String())
			if key.String() == "action" {
				return legacy.TextFromString(action), nil
			}
			return legacy.TextFromString(id), nil
		},
		UserText: func(any, string) (legacy.Text, error) { return legacy.TextFromString("01"), nil },
		URLQuery: func() (legacy.Text, error) { return legacy.TextFromString("back"), nil },
		IsCheckUserManager: func(user, level, admin, back legacy.Text) error {
			events = append(events, "manager+second-password")
			if user.String() != "1000" || level.String() != "01" || len(admin) != 0 || back.String() != "back" {
				t.Fatal("manager arguments changed")
			}
			return nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			events = append(events, "bll")
			if instance.String() != "saved" {
				t.Fatal("saved instance changed")
			}
			return owner, nil
		},
		SetDefault: func(bll any, value, site int64) error {
			events = append(events, "save")
			if bll != owner || site != 1000 || value != 0 {
				t.Fatal("default must pass id=0 and the actual site to the saved BLL")
			}
			return nil
		},
		GetStyleList: func(bll any, model *WAP2StyleModel) ([]*WAP2StyleModel, error) {
			events = append(events, "read-after-save")
			if bll != owner || model.SiteID != 1000 || model.IsSystem != 0 {
				t.Fatal("site style query changed")
			}
			return []*WAP2StyleModel{{ID: 266, StyleType: 0}}, nil
		},
	}
	return s, p, &events
}

func TestWAPCSSDefaultNewSaveOrderAndReadback(t *testing.T) {
	s, p, events := styleList01Fixture(t, "setdefault", "0")
	if err := LoadWAPStyleList01Page(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "manager+second-password", "bll", "request:id", "save", "read-after-save"}
	if !reflect.DeepEqual(*events, want) || s.Info.String() != "SETOK" || len(s.Styles) != 1 || s.Styles[0].StyleType != 0 {
		t.Fatalf("order/state mismatch: %v", *events)
	}
}

func TestWAPCSSDefaultNewDeniedBeforeBLLOrWrite(t *testing.T) {
	s, p, events := styleList01Fixture(t, "setdefault", "0")
	denied := errors.New("second password not accepted")
	p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return denied }
	if err := LoadWAPStyleList01Page(s, p); !errors.Is(err, denied) || len(*events) != 1 || len(s.Info) != 0 {
		t.Fatalf("denied request performed a side effect: %v / %v", err, *events)
	}
}

func TestWAPCSSDefaultNewFailedSaveNeverReportsSuccess(t *testing.T) {
	s, p, events := styleList01Fixture(t, "setdefault", "0")
	failure := errors.New("second independent UPDATE failed")
	p.SetDefault = func(any, int64, int64) error { return failure }
	if err := LoadWAPStyleList01Page(s, p); !errors.Is(err, failure) || len(s.Info) != 0 || len(*events) != 4 {
		t.Fatalf("failed save was reported as successful: %v / %v", err, *events)
	}
}

func TestWAPCSSDefaultNewDisplayDoesNotSelectOrSave(t *testing.T) {
	s, p, events := styleList01Fixture(t, "", "")
	p.SetDefault = func(any, int64, int64) error { t.Fatal("GET saved a style"); return nil }
	if err := LoadWAPStyleList01Page(s, p); err != nil || len(s.Info) != 0 || len(*events) != 4 {
		t.Fatalf("read-only listing failed: %v / %v", err, *events)
	}
}

func TestWAPCSSDefaultNewInvalidSelectionBeforeWrite(t *testing.T) {
	s, p, events := styleList01Fixture(t, "setdefault", "not-an-id")
	if err := LoadWAPStyleList01Page(s, p); err == nil || len(s.Info) != 0 || len(*events) != 4 {
		t.Fatalf("invalid id reached write: %v / %v", err, *events)
	}
}
