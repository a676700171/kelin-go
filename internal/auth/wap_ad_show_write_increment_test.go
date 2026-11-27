package auth

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type adShowWriteIncrementFixture struct {
	model    *WAPAdShowModel
	steps    WAPAdShowWriteSteps
	events   []string
	params   []*WAPAdShowWriteParameter
	fail     map[string]error
	scalar   any
	nonquery int32
}

func newAdShowWriteIncrementFixture() *adShowWriteIncrementFixture {
	x := legacy.TextFromString
	f := &adShowWriteIncrementFixture{model: &WAPAdShowModel{ID: 71, SiteID: 1000, SysType: x("link"), SecondShowTop: x("T2"), SecondShowDown: x("D2"), ThreeShowTop: x("T3"), ThreeShowDown: x("D3"), HangBiaoShi: 4, MakerID: 22}, fail: map[string]error{}, scalar: int64(19)}
	event := func(stage string) error { f.events = append(f.events, stage); return f.fail[stage] }
	connection, command := &struct{ name string }{"connection"}, &struct{ name string }{"command"}
	f.steps = WAPAdShowWriteSteps{
		NewParameter: func(name legacy.Text, typ int32) (*WAPAdShowWriteParameter, error) {
			if err := event("new:" + name.String()); err != nil {
				return nil, err
			}
			p := &WAPAdShowWriteParameter{Name: name, Type: typ}
			f.params = append(f.params, p)
			return p, nil
		},
		GetValue: func(model *WAPAdShowModel, name string) (any, error) {
			if err := event("get:" + name); err != nil {
				return nil, err
			}
			return adShowWriteValue(model, name)
		},
		NewConnection: func() (any, error) { return connection, event("connection-new") },
		Open: func(owner any) error {
			if owner != connection {
				panic("wrong connection")
			}
			return event("open")
		},
		NewCommand: func() (any, error) { return command, event("command-new") },
		Prepare: func(owner, lease any, source legacy.Text, timeout int32) error {
			if owner != command || lease != connection || timeout != 120 || source.String() != WAPAdShowAddSourceSQL && source.String() != WAPAdShowUpdateSourceSQL {
				panic("wrong Prepare operands")
			}
			return event("prepare")
		},
		Attach: func(owner any, p *WAPAdShowWriteParameter) error {
			if owner != command {
				panic("wrong command")
			}
			return event("attach:" + p.Name.String())
		},
		ExecuteScalar:     func(any) (any, error) { return f.scalar, event("scalar") },
		ExecuteNonQuery:   func(any) (int32, error) { return f.nonquery, event("nonquery") },
		Clear:             func(any) error { return event("clear") },
		DisposeCommand:    func(any) error { return event("command-dispose") },
		DisposeConnection: func(any) error { return event("connection-dispose") },
		ConvertInt32: func(value any) (int32, error) {
			if err := event("convert"); err != nil {
				return 0, err
			}
			return ConvertWAPAdShowIdentityInt32(value)
		},
	}
	return f
}

// New injected boundary tests only, never SQL/native exception qualification.
func TestWAPAdShowWriteIncrement(t *testing.T) {
	t.Run("add-eight-declarations-before-getters", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		id, err := AddWAPAdShowModel(f.model, f.steps)
		want := []string{"@siteid", "@systype", "@secondShowTop", "@secondShowDown", "@threeShowTop", "@threeShowDown", "@HangBiaoShi", "@makerID"}
		if err != nil || id != 19 || len(f.params) != 8 || f.model.ID != 71 {
			t.Fatal(id, err, f.params, f.model)
		}
		for i, name := range want {
			if f.params[i].Name.String() != name || f.events[i] != "new:"+name {
				t.Fatal(i, f.events, f.params)
			}
			property := strings.TrimPrefix(name, "@")
			if property == "makerID" {
				property = "makerid"
			}
			if f.events[i+8] != "get:"+property {
				t.Fatal(i, f.events)
			}
		}
		if !slices.Equal(f.events[len(f.events)-5:], []string{"scalar", "clear", "command-dispose", "connection-dispose", "convert"}) {
			t.Fatal(f.events)
		}
	})
	t.Run("update-nine-declarations-and-ignored-negative-result", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.nonquery = -1
		if err := UpdateWAPAdShowModel(f.model, f.steps); err != nil || len(f.params) != 9 || f.params[0].Name.String() != "@id" || f.params[8].Name.String() != "@makerid" || slices.Contains(f.events, "scalar") || slices.Contains(f.events, "convert") {
			t.Fatal(err, f.events)
		}
		want := []int32{0, 0, 12, 12, 12, 12, 12, 8, 0}
		for i, p := range f.params {
			if p.Type != want[i] {
				t.Fatal(i, p)
			}
		}
	})
	t.Run("nil-model-still-constructs-eight-parameters", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		if _, err := AddWAPAdShowModel(nil, f.steps); !errors.Is(err, legacy.ErrCLRNullString) || len(f.params) != 8 || slices.Contains(f.events, "connection-new") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("typed-null-text-normalized-per-attach-after-prepare", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.steps.GetValue = func(model *WAPAdShowModel, name string) (any, error) {
			if name == "secondShowTop" {
				return legacy.Text(nil), nil
			}
			return adShowWriteValue(model, name)
		}
		f.steps.Prepare = func(any, any, legacy.Text, int32) error {
			if value, ok := f.params[2].Value.(legacy.Text); !ok || value != nil {
				t.Fatal("null prepared before Prepare", f.params[2])
			}
			return nil
		}
		f.steps.Attach = func(_ any, p *WAPAdShowWriteParameter) error {
			if p.Name.String() == "@secondShowTop" {
				if _, ok := p.Value.(*WAPCountDBNull); !ok {
					t.Fatal(p)
				}
			}
			return nil
		}
		if _, err := AddWAPAdShowModel(f.model, f.steps); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("null-scalar-is-one-without-convert", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.scalar = nil
		if id, err := AddWAPAdShowModel(f.model, f.steps); err != nil || id != 1 || slices.Contains(f.events, "convert") || f.events[len(f.events)-1] != "connection-dispose" {
			t.Fatal(id, err, f.events)
		}
	})
	t.Run("overflow-after-both-disposes", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.scalar = int64(math.MaxInt32) + 1
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, legacy.ErrCLROverflow) || !slices.Equal(f.events[len(f.events)-3:], []string{"command-dispose", "connection-dispose", "convert"}) {
			t.Fatal(err, f.events)
		}
	})
	t.Run("dbnull-conversion-after-both-disposes", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.scalar = &WAPCountDBNull{}
		var cast *WAPAdShowIdentityDBNullError
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.As(err, &cast) || cast.CLRType() != "System.InvalidCastException" || f.events[len(f.events)-1] != "convert" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("getter-failure-before-open-or-provider", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.model.HangBiaoShi = math.MaxInt64
		probe := errors.New("last getter failed")
		f.fail["get:makerid"] = probe
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, probe) || slices.Contains(f.events, "open") {
			t.Fatal(err, f.events)
		}
	})
	for _, stage := range []string{"connection-new", "open", "command-new", "prepare", "attach:@threeShowTop", "scalar", "clear"} {
		t.Run("failure-"+stage, func(t *testing.T) {
			f := newAdShowWriteIncrementFixture()
			probe := errors.New(stage)
			f.fail[stage] = probe
			if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, probe) || slices.Contains(f.events, "convert") {
				t.Fatal(err, f.events)
			}
			wantConn := stage != "connection-new"
			wantCmd := stage != "connection-new" && stage != "open" && stage != "command-new"
			if slices.Contains(f.events, "connection-dispose") != wantConn || slices.Contains(f.events, "command-dispose") != wantCmd {
				t.Fatal(stage, f.events)
			}
			if stage != "clear" && slices.Contains(f.events, "clear") {
				t.Fatal(stage, f.events)
			}
		})
	}
	t.Run("command-dispose-overwrites-execute-error", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		body, close := errors.New("execute"), errors.New("command dispose")
		f.fail["scalar"], f.fail["command-dispose"] = body, close
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, close) || errors.Is(err, body) || slices.Contains(f.events, "convert") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("connection-dispose-overwrites-command-and-execute", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		body, inner, outer := errors.New("execute"), errors.New("inner"), errors.New("outer")
		f.fail["scalar"], f.fail["command-dispose"], f.fail["connection-dispose"] = body, inner, outer
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, outer) || errors.Is(err, inner) || errors.Is(err, body) || slices.Contains(f.events, "convert") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("successful-execute-but-dispose-error-forbids-convert", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		probe := errors.New("dispose")
		f.fail["connection-dispose"] = probe
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, probe) || !slices.Contains(f.events, "clear") || slices.Contains(f.events, "convert") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("zero-row-update-is-success-without-scalar", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.nonquery = 0
		if err := UpdateWAPAdShowModel(f.model, f.steps); err != nil || slices.Contains(f.events, "scalar") || slices.Contains(f.events, "convert") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("unsupported-scalar-is-pending-not-truncated", func(t *testing.T) {
		f := newAdShowWriteIncrementFixture()
		f.scalar = 1.2
		if _, err := AddWAPAdShowModel(f.model, f.steps); !errors.Is(err, ErrWAPAdShowWritePending) {
			t.Fatal(err)
		}
	})
}
