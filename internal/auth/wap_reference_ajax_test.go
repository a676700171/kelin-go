package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceAjaxConstructorAndUnknownType(t *testing.T) {
	x := legacy.TextFromString
	s, err := NewWAPReferenceAjaxState(func(name legacy.Text) (legacy.Text, error) {
		if name.String() != "InstanceName" {
			t.Fatal(name)
		}
		return x("saved"), nil
	})
	if err != nil || s.Book == nil || s.InstanceName.String() != "saved" {
		t.Fatal(s, err)
	}
	for _, value := range []legacy.Text{nil, x(""), x("GOOD"), x("face ")} {
		var calls []string
		err := LoadWAPReferenceAjax(s, WAPReferenceAjaxSteps{Query: func(name legacy.Text) (legacy.Text, error) { calls = append(calls, name.String()); return value, nil }})
		if err != nil || !reflect.DeepEqual(calls, []string{"type", "id"}) {
			t.Fatal(err, calls)
		}
	}
}

func TestWAPReferenceAjaxGoodBadSavedOwnerAndPreUpdateResult(t *testing.T) {
	x := legacy.TextFromString
	for _, kind := range []string{"good", "bad"} {
		for _, missing := range []bool{false, true} {
			s := &WAPReferenceAjaxState{InstanceName: x("saved"), Book: NewWAPBBSModel()}
			owner := new(int)
			var events []string
			p := WAPReferenceAjaxSteps{
				Query: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, "query:"+name.String())
					if name.String() == "type" {
						return x(kind), nil
					}
					return x(" +568 "), nil
				},
				NewBBS: func(instance legacy.Text) (any, error) {
					events = append(events, "new")
					if instance.String() != "saved" {
						t.Fatal(instance)
					}
					return owner, nil
				},
				BookModel: func(saved any, id int64) (*WAPBBSModel, error) {
					events = append(events, "model")
					if saved != owner || id != 568 {
						t.Fatal(saved, id)
					}
					if missing {
						return nil, nil
					}
					return &WAPBBSModel{UserID: 1000, Suport: math.MaxInt64, Oppose: 4}, nil
				},
				UpdateXiNuHan: func(saved any, site, id, typ legacy.Text) error {
					events = append(events, "update")
					want := "1"
					if kind == "bad" {
						want = "2"
					}
					if saved != owner || site.String() != "1000" || id.String() != " +568 " || typ.String() != want {
						t.Fatal(site, id, typ)
					}
					s.Book.Suport, s.Book.Oppose = 0, 0
					return nil
				},
				WriteNumber: func(value int64) error {
					events = append(events, "number")
					want := int64(math.MinInt64)
					if kind == "bad" {
						want = 5
					}
					if value != want {
						t.Fatal(value, want)
					}
					return nil
				},
				Write: func(value legacy.Text) error {
					events = append(events, "empty")
					if value == nil || len(value) != 0 {
						t.Fatal(value)
					}
					return nil
				},
			}
			if err := LoadWAPReferenceAjax(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"query:type", "query:id", "new", "model"}
			if missing {
				want = append(want, "empty")
			} else {
				want = append(want, "update", "number")
			}
			if !reflect.DeepEqual(events, want) {
				t.Fatal(events, want)
			}
		}
	}
}

func TestWAPReferenceAjaxFaceConstructorParseOrderAndSingleWrite(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	owner := new(int)
	model := NewWAPClassModel()
	p := WAPReferenceAjaxSteps{
		Query: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "query:"+name.String())
			return x(map[string]string{"type": "face", "id": "unused", "classid": "873", "siteid": "1000"}[name.String()]), nil
		},
		NewClass: func(legacy.Text) (any, error) { events = append(events, "new"); return owner, nil },
		ParseInt64: func(value legacy.Text) (int64, error) {
			events = append(events, "parse:"+value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		ClassModel: func(saved any, site, class int64) (*WAPClassModel, error) {
			events = append(events, "model")
			if saved != owner || site != 1000 || class != 873 {
				t.Fatal(saved, site, class)
			}
			return model, nil
		},
		Face: func(current *WAPClassModel) (legacy.Text, error) {
			events = append(events, "face")
			if current != model {
				t.Fatal("model replaced")
			}
			return x("<fragment>"), nil
		},
		Write: func(body legacy.Text) error {
			events = append(events, "write")
			if body.String() != "<fragment>" {
				t.Fatal(body)
			}
			return nil
		},
	}
	if err := LoadWAPReferenceAjax(&WAPReferenceAjaxState{}, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"query:type", "query:id", "query:classid", "query:siteid", "new", "parse:1000", "parse:873", "model", "face", "write"}
	if !reflect.DeepEqual(events, want) {
		t.Fatal(events, want)
	}
	stop := errors.New("face failed")
	p.Face = func(*WAPClassModel) (legacy.Text, error) { return x("partial"), stop }
	p.Write = func(legacy.Text) error { t.Fatal("partial builder written"); return nil }
	if err := LoadWAPReferenceAjax(&WAPReferenceAjaxState{}, p); err != stop {
		t.Fatal(err)
	}
}

func TestWAPReferenceAjaxFailuresStopBeforeMutationOrWrite(t *testing.T) {
	x := legacy.TextFromString
	for _, stage := range []string{"constructor", "parse", "model", "update"} {
		stop := errors.New(stage)
		p := WAPReferenceAjaxSteps{Query: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "type" {
				return x("good"), nil
			}
			return x("568"), nil
		},
			NewBBS: func(legacy.Text) (any, error) {
				if stage == "constructor" {
					return nil, stop
				}
				return new(int), nil
			},
			ParseInt64: func(legacy.Text) (int64, error) {
				if stage == "parse" {
					return 0, stop
				}
				return 568, nil
			},
			BookModel: func(any, int64) (*WAPBBSModel, error) {
				if stage == "model" {
					return nil, stop
				}
				return NewWAPBBSModel(), nil
			},
			UpdateXiNuHan: func(any, legacy.Text, legacy.Text, legacy.Text) error {
				if stage != "update" {
					t.Fatal("update after earlier failure")
				}
				return stop
			},
			WriteNumber: func(int64) error { t.Fatal("success after error"); return nil },
		}
		before := NewWAPBBSModel()
		state := &WAPReferenceAjaxState{Book: before}
		if err := LoadWAPReferenceAjax(state, p); err != stop {
			t.Fatal(stage, err)
		}
		if stage != "update" && state.Book != before {
			t.Fatal("failed model RHS replaced existing Book", stage)
		}
	}
}
