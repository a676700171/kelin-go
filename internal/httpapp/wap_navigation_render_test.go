package httpapp

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The main thread pins the actual first original generation, never a guess.
const wapNavigationRenderFixtureSHA256 = "E3854419EC7B063ED915C8EC8EE708D76563D183AF41F6AB8271441DAB2BC3AA"

type wapNavigationRenderEvent struct {
	Stage string            `json:"stage"`
	Owner int               `json:"owner"`
	Args  []json.RawMessage `json:"args"`
}
type wapNavigationRenderModel struct {
	ID      int         `json:"id"`
	ClassID string      `json:"classid"`
	Parent  string      `json:"childid"`
	Name    legacy.Text `json:"classname"`
	Path    legacy.Text `json:"typePath"`
}
type wapNavigationRenderCase struct {
	wapCodeRenderCase
	Column          legacy.Text
	Depth, Mutation int
	FailAt          int `json:"fail_at"`
	Before, After   map[string]json.RawMessage
	ModelsBefore    []wapNavigationRenderModel `json:"models_before"`
	ModelsAfter     []wapNavigationRenderModel `json:"models_after"`
	Events          []wapNavigationRenderEvent
	InstanceAfter   legacy.Text `json:"instance_after"`
}
type wapNavigationRenderError struct {
	Kind  string
	Cause error
}

func (e *wapNavigationRenderError) Error() string   { return e.Cause.Error() }
func (e *wapNavigationRenderError) Unwrap() error   { return e.Cause }
func (e *wapNavigationRenderError) CLRType() string { return e.Kind }

func TestWAPNavigationOriginalCompleteRenderer(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_wap_navigation_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapNavigationRenderFixtureSHA256 {
		t.Fatal("original navigation renderer fixture missing or changed", err)
	}
	var fixture struct {
		Assembly    string `json:"assembly_sha256"`
		WML         string `json:"ubb_sha256"`
		Navigation  int    `json:"navigation_instructions"`
		Language    int    `json:"language_instructions"`
		Lookup      int    `json:"lookup_instructions"`
		Constructor int    `json:"constructor_instructions"`
		Cases       []wapNavigationRenderCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.WML != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || fixture.Navigation != 651 || fixture.Language != 60 || fixture.Lookup != 19 || fixture.Constructor != 20 || len(fixture.Cases) < 1800 {
		t.Fatal("incomplete original navigation renderer matrix")
	}
	f := runtimeWAPRender(t)
	for n, c := range fixture.Cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) { observeNavigationRender(t, f, c) })
	}
}

func observeNavigationRender(t *testing.T, f LegacyFlow, c wapNavigationRenderCase) {
	t.Helper()
	text := legacy.TextFromString
	if err := f.WAPCache.SetInstanceName(text("initial-instance")); err != nil {
		t.Fatal(err)
	}
	models := make([]*auth.WAPClassModel, len(c.ModelsBefore))
	for n, m := range c.ModelsBefore {
		id, err := strconv.ParseInt(m.ClassID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		parent, err := strconv.ParseInt(m.Parent, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		models[n] = &auth.WAPClassModel{ClassID: id, ParentID: parent, Name: m.Name, TypePath: m.Path}
	}
	refs := map[any]string{}
	var w *auth.WAPWMLContext
	init := func(value *auth.WAPWMLContext) {
		w = value
		w.ClassID = c.Column
		switch c.Profile {
		case 3:
			w.Site = nil
		case 4:
			w.Class = nil
		case 5:
			w.User = nil
		}
		for _, pair := range []struct {
			value any
			name  string
		}{{w.Site, "owner"}, {w.User, "owner"}, {w.Class, "class"}} {
			if pair.value != nil {
				refs[pair.value] = pair.name
			}
		}
		if !reflect.DeepEqual(snapshotWAPVSRender(t, w, refs), c.Before) {
			t.Fatal("complete original navigation WML before-state differs")
		}
	}
	owner := func(value any) int {
		if value == w {
			return 0
		}
		for n, m := range models {
			if value == m {
				return n + 1
			}
		}
		return -1
	}
	events := []wapNavigationRenderEvent{}
	failure := &wapNavigationRenderError{Kind: "System.InvalidOperationException", Cause: errors.New("controlled navigation renderer failure")}
	record := func(stage string, id int, args ...any) error {
		e := wapNavigationRenderEvent{Stage: stage, Owner: id, Args: make([]json.RawMessage, len(args))}
		for n, value := range args {
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			e.Args[n] = raw
		}
		events = append(events, e)
		if len(events) == c.FailAt {
			return failure
		}
		return nil
	}
	mutated, lookups := false, 0
	type savedDAL struct{ instance, connection legacy.Text }
	configure := func(p *auth.WAPRenderSteps) {
		p.Extend.Nav = func(input *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPNavigation(input, auth.WAPNavigationSteps{
				ObserveRead: func(reference any, name string, value any) error {
					arg := value
					if number, ok := value.(int64); ok {
						arg = strconv.FormatInt(number, 10)
					}
					if err := record("get:"+name, owner(reference), arg); err != nil {
						return err
					}
					if !mutated && c.Mutation == 2 && name == "typePath" {
						mutated = true
						models[0].TypePath = text("changed<&[siteid]")
						w.SID = text("changed<&")
					}
					if !mutated && c.Mutation == 3 && name == "lang" {
						mutated = true
						w.Lang = text("2")
						w.SiteID = text("-9")
					}
					return nil
				},
				Lookup: func(site, column legacy.Text) (*auth.WAPClassModel, error) {
					if err := record("lookup", -1, site, column); err != nil {
						return nil, err
					}
					m, err := auth.GetWAPClassInfo(site, column, auth.WAPClassInfoSteps{
						InstanceName: func() (legacy.Text, error) {
							value, err := f.WAPCache.InstanceName()
							if err != nil {
								return nil, err
							}
							return value, record("instance", -1, value)
						},
						NewDAL: func(instance legacy.Text) (any, error) {
							if err := record("resolve", -1, instance); err != nil {
								return nil, err
							}
							if !mutated && c.Mutation == 1 {
								mutated = true
								if err := f.WAPCache.SetInstanceName(text("changed-instance")); err != nil {
									return nil, err
								}
							}
							return &savedDAL{instance, append(text("connection:"), instance...)}, nil
						},
						ObserveParse: func(name string, value int64) error { return record("parse:"+name, -1, strconv.FormatInt(value, 10)) },
						GetModel: func(reference any, siteID, classID int64) (*auth.WAPClassModel, error) {
							dal := reference.(*savedDAL)
							if err := record("model", -1, dal.instance, dal.connection, strconv.FormatInt(siteID, 10), strconv.FormatInt(classID, 10)); err != nil {
								return nil, err
							}
							index := lookups
							lookups++
							if index < c.Depth {
								return models[index], nil
							}
							return nil, nil
						},
					})
					if err != nil {
						return nil, err
					}
					return m, record("lookup-return", owner(m))
				},
			})
		}
	}
	observed, after := observeWMLRenderCase(t, f, c.wapCodeRenderCase, init, configure)
	if observed.Err != nil {
		kind := ""
		switch {
		case errors.Is(observed.Err, auth.ErrWAPClassInfoArgumentNull), errors.Is(observed.Err, auth.ErrWAPCultureValueNull):
			kind = "System.ArgumentNullException"
		case errors.Is(observed.Err, legacy.ErrCLRFormat):
			kind = "System.FormatException"
		case errors.Is(observed.Err, legacy.ErrCLROverflow):
			kind = "System.OverflowException"
		}
		if kind != "" {
			observed.Err = &wapNavigationRenderError{Kind: kind, Cause: observed.Err}
		}
	}
	checkRenderCase(t, c.wapCodeRenderCase, observed)
	if !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(snapshotWAPVSRender(t, after, refs), c.After) {
		actual, _ := json.Marshal(events)
		want, _ := json.Marshal(c.Events)
		t.Fatalf("navigation trace/WML differs: %s want %s", actual, want)
	}
	instance, err := f.WAPCache.InstanceName()
	if err != nil || !reflect.DeepEqual(instance, c.InstanceAfter) {
		t.Fatal("saved/current instance timing differs", err)
	}
	for n, m := range models {
		got := wapNavigationRenderModel{n + 1, strconv.FormatInt(m.ClassID, 10), strconv.FormatInt(m.ParentID, 10), m.Name, m.TypePath}
		if !reflect.DeepEqual(got, c.ModelsAfter[n]) {
			t.Fatal("navigation model after-state differs", n)
		}
	}
}
