package httpapp

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopPageValidatorNativeFlow struct {
	Mode      int      `json:"mode"`
	Error     []string `json:"error"`
	Trace     []string `json:"trace"`
	Selected  []any    `json:"selected"`
	Value     any      `json:"value"`
	Validated bool     `json:"validated"`
	Allocated bool     `json:"allocated"`
	Count     int32    `json:"count"`
}

type linkDesktopPageValidatorNative struct {
	Complete    bool                                 `json:"complete"`
	Runtime     string                               `json:"runtime"`
	Phase       string                               `json:"phase"`
	Requests    int                                  `json:"page_requests"`
	KeysRead    bool                                 `json:"deployment_keys_read"`
	Previous    bool                                 `json:"previous_main_executed"`
	Flows       []linkDesktopPageValidatorNativeFlow `json:"flows"`
	Collections []struct {
		Mode     int      `json:"mode"`
		Error    []string `json:"error"`
		Selected []any    `json:"selected"`
		Item     any      `json:"item"`
		Count    int32    `json:"count"`
	} `json:"collections"`
	Inputs []struct {
		Mode       int      `json:"mode"`
		Error      []string `json:"error"`
		Trace      []string `json:"trace"`
		Validated  bool     `json:"validated"`
		Auto       bool     `json:"auto"`
		Registered bool     `json:"registered"`
	} `json:"inputs"`
}

func linkDesktopPageValidatorNativeRead(t *testing.T) *linkDesktopPageValidatorNative {
	t.Helper()
	directory := os.Getenv("KELIN_TEST_LINK_PAGE_VALIDATOR_NATIVE_DIR")
	if directory == "" {
		t.Fatal("Requires independent new CLR2 Page-validator matrix")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var n linkDesktopPageValidatorNative
	if err := json.Unmarshal(raw, &n); err != nil || !n.Complete || !strings.HasPrefix(n.Runtime, "2.") || n.Phase != "complete" || n.Requests != 0 || n.KeysRead || n.Previous || len(n.Flows) != 24 || len(n.Collections) != 6 || len(n.Inputs) != 3 {
		t.Fatal("New Page-validator matrix incomplete", err)
	}
	return &n
}

type linkDesktopPageValidatorTestFixture struct {
	X     *linkDesktopDispatchTestPage
	Owner *linkDesktopPageValidatorOwner
	State *linkDesktopPageValidatorState
	Trace []string
	Names map[*linkDesktopPageValidator]string
}

func linkDesktopPageValidatorTestNew(t *testing.T) *linkDesktopPageValidatorTestFixture {
	t.Helper()
	x := linkDesktopDispatchTestPageNew(t, linkDesktopDispatchTestNative(t))
	// Replace only this new fixture's former Page.Validate callback. The sealed
	// bootstrap and previous native/PASS scopes are neither edited nor executed.
	x.Page.Validate = nil
	o, err := newLinkDesktopPageValidatorOwner(x.Page.Owner)
	if err != nil {
		t.Fatal(err)
	}
	o.ObjectEquals = func(a, b any) (bool, error) { return a == b, nil }
	s, err := o.bindPage(x.Page)
	if err != nil {
		t.Fatal(err)
	}
	return &linkDesktopPageValidatorTestFixture{X: x, Owner: o, State: s, Trace: []string{}, Names: make(map[*linkDesktopPageValidator]string)}
}

func (f *linkDesktopPageValidatorTestFixture) plain(name string) *linkDesktopPageValidator {
	v := &linkDesktopPageValidator{Kind: linkDesktopValidatorNonBase, IsValid: func() (bool, error) { return true, nil }}
	v.Validate = func() error { f.Trace = append(f.Trace, "validate:"+name); return nil }
	f.Names[v] = name
	return v
}

func (f *linkDesktopPageValidatorTestFixture) base(t *testing.T, name string, group legacy.Text) *linkDesktopPageValidator {
	t.Helper()
	v := f.plain(name)
	v.Kind = linkDesktopValidatorBase
	u := linkDesktopCollectionTestNode(t, f.X.Page.Owner.Events.Persisters.ControlState.Services.Unload, "pv-"+name)
	v.Runtime = u.Runtime
	bag, err := u.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if group != nil {
		value = slices.Clone(group)
	}
	if _, err := bag.add(legacy.TextFromString("ValidationGroup"), value); err != nil {
		t.Fatal(err)
	}
	return v
}

func (f *linkDesktopPageValidatorTestFixture) names(t *testing.T, c *linkDesktopValidatorCollection) []any {
	t.Helper()
	result := []any{}
	count, err := c.count()
	if err != nil {
		t.Fatal(err)
	}
	for index := int32(0); index < count; index++ {
		v, err := c.item(index)
		if err != nil {
			t.Fatal(err)
		}
		var name any
		if v != nil {
			name = f.Names[v]
		}
		result = append(result, name)
	}
	return result
}

func linkDesktopPageValidatorTestFlow(t *testing.T, mode int) linkDesktopPageValidatorNativeFlow {
	t.Helper()
	f := linkDesktopPageValidatorTestNew(t)
	s, p := f.State, f.X.Page
	a, b, c := f.plain("a"), f.plain("b"), f.plain("c")
	add := func(v *linkDesktopPageValidator) {
		t.Helper()
		if err := s.validators().add(v); err != nil {
			t.Fatal(err)
		}
	}
	group := legacy.TextFromString("pv-group-20261114")
	units := append(legacy.Text{0xD800}, legacy.TextFromString("pv-20261114")...)
	units = append(units, 0xDC00)
	if mode >= 4 && mode <= 8 {
		add(a)
		add(f.base(t, "empty", legacy.Text{}))
		add(f.base(t, "group", group))
		add(f.base(t, "units", units))
		add(nil)
		n := f.base(t, "null-virtual", legacy.Text{})
		n.ValidationGroup = func() (legacy.Text, error) { return nil, nil }
		add(n)
	}
	if mode == 9 {
		add(a)
	}
	if mode == 9 || mode == 23 {
		p.Validate = func() error { f.Trace = append(f.Trace, "virtual-noarg-pv-20261114"); return nil }
	}
	if mode >= 10 && mode <= 16 && mode != 13 {
		add(a)
		add(b)
	}
	if mode == 10 {
		a.Validate = func() error { f.Trace = append(f.Trace, "validate:a"); add(c); return nil }
	}
	if mode == 11 {
		add(c)
		a.Validate = func() error { f.Trace = append(f.Trace, "validate:a"); return s.validators().remove(a) }
	}
	if mode == 12 {
		a.Validate = func() error {
			f.Trace = append(f.Trace, "validate:a")
			a.IsValid = func() (bool, error) { return false, nil }
			return linkDesktopStateFailure("InvalidOperationException", "pv-fail-20261114")
		}
	}
	if mode == 13 {
		first := f.base(t, "a", group)
		first.Validate = func() error { f.Trace = append(f.Trace, "validate:a"); add(f.base(t, "c", group)); return nil }
		add(first)
		add(f.base(t, "b", group))
	}
	if mode >= 14 && mode <= 16 {
		s.Validated = true
		a.IsValid = func() (bool, error) {
			f.Trace = append(f.Trace, "valid:a")
			if mode == 14 {
				add(c)
			}
			if mode == 15 {
				if err := s.validators().remove(b); err != nil {
					return false, err
				}
			}
			return mode != 16, nil
		}
		b.IsValid = func() (bool, error) {
			f.Trace = append(f.Trace, "valid:b")
			if mode == 16 {
				return false, linkDesktopStateFailure("InvalidOperationException", "short-circuit missed")
			}
			return true, nil
		}
	}
	if mode == 17 || mode == 18 || mode == 19 {
		first := f.base(t, "a", group)
		add(first)
		if mode == 17 {
			first.ValidationGroup = func() (legacy.Text, error) {
				f.Trace = append(f.Trace, "group:a")
				return nil, linkDesktopStateFailure("InvalidOperationException", "pv-group-fail-20261114")
			}
		}
		if mode == 18 {
			first.ValidationGroup = func() (legacy.Text, error) {
				f.Trace = append(f.Trace, "group:a")
				add(f.base(t, "b", group))
				return group, nil
			}
		}
		if mode == 19 {
			bag, err := first.Runtime.Life.Loading.Node.Control.viewState()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := bag.add(legacy.TextFromString("ValidationGroup"), int32(42)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if mode == 20 || mode == 21 || mode == 22 {
		add(nil)
	}
	if mode == 21 {
		s.Validated = true
	}
	if mode == 22 {
		add(f.base(t, "group", group))
	}
	if mode == 23 {
		_ = s.validators()
	}
	row := linkDesktopPageValidatorNativeFlow{Mode: mode, Selected: []any{}, Count: -1}
	var err error
	switch mode {
	case 0, 14, 15, 16, 21:
		var valid bool
		valid, err = s.isValid()
		if err == nil {
			row.Value = valid
		}
	case 1, 10, 11, 12, 20:
		err = p.Validate()
	case 2, 13, 17, 19:
		err = s.validateGroup(group)
	case 9, 22, 23:
		err = s.validateGroup(nil)
	default:
		var selected *linkDesktopValidatorCollection
		var requested legacy.Text
		switch mode {
		case 5, 18:
			requested = group
		case 6:
			requested = legacy.TextFromString("PV-GROUP-20261114")
		case 7:
			requested = units
		case 8:
			requested = legacy.Text{}
		}
		selected, err = s.getValidators(requested)
		if err == nil {
			row.Selected = f.names(t, selected)
		}
		if mode == 3 && err == nil {
			first, e := s.getValidators(nil)
			if e != nil {
				t.Fatal(e)
			}
			second, e := s.getValidators(nil)
			if e != nil {
				t.Fatal(e)
			}
			row.Value = first != second
		}
	}
	for current := err; current != nil; current = errors.Unwrap(current) {
		failure, ok := current.(*linkDesktopPageFrameworkFailure)
		if !ok {
			t.Fatal("Unqualified validator error", current)
		}
		row.Error = append(row.Error, failure.Type)
	}
	row.Trace, row.Validated, row.Allocated = f.Trace, s.Validated, s.Validators != nil
	if s.Validators != nil {
		row.Count, err = s.Validators.count()
		if err != nil {
			t.Fatal(err)
		}
	}
	return row
}

func linkDesktopPageValidatorTestModes(t *testing.T, modes ...int) {
	t.Helper()
	n := linkDesktopPageValidatorNativeRead(t)
	for _, mode := range modes {
		want := n.Flows[mode]
		if want.Mode != mode {
			t.Fatal("Native selection differs", mode)
		}
		got := linkDesktopPageValidatorTestFlow(t, mode)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Page-validator mode %d\ngot  %#v\nwant %#v", mode, got, want)
		}
	}
}

func TestLinkDesktopPageValidatorBindingIncrementBasics(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 0, 1, 2, 3)
}
func TestLinkDesktopPageValidatorBindingIncrementGroups(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 4, 5, 6, 7, 8, 19)
}
func TestLinkDesktopPageValidatorBindingIncrementVirtual(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 9, 23)
}
func TestLinkDesktopPageValidatorBindingIncrementLive(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 10, 11, 13, 18)
}
func TestLinkDesktopPageValidatorBindingIncrementFailures(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 12, 17, 20, 22)
}
func TestLinkDesktopPageValidatorBindingIncrementIsValid(t *testing.T) {
	linkDesktopPageValidatorTestModes(t, 14, 15, 16, 21)
}

func TestLinkDesktopPageValidatorBindingIncrementCollection(t *testing.T) {
	n := linkDesktopPageValidatorNativeRead(t)
	for _, row := range n.Collections {
		f := linkDesktopPageValidatorTestNew(t)
		a, b := f.plain("a"), f.plain("b")
		c := newLinkDesktopValidatorCollection(f.Owner.ObjectEquals)
		for _, v := range []*linkDesktopPageValidator{a, nil, a, b} {
			if err := c.add(v); err != nil {
				t.Fatal(err)
			}
		}
		var item any
		var err error
		switch row.Mode {
		case 0:
			err = c.remove(a)
		case 1:
			err = c.remove(nil)
			if err == nil {
				v, e := c.item(0)
				err = e
				if v != nil {
					item = f.Names[v]
				}
			}
		case 2:
			_, err = c.item(-1)
		case 3:
			count, e := c.count()
			if e != nil {
				t.Fatal(e)
			}
			_, err = c.item(count)
		case 4:
			c.Data.Items[0] = int32(42)
			_, err = c.item(0)
		case 5:
			other := f.plain("other")
			c.ObjectEquals = func(current, target any) (bool, error) { return current == a && target == other, nil }
			err = c.remove(other)
		default:
			t.Fatal("Unexpected collection mode", row.Mode)
		}
		linkDesktopDispatchTestError(t, err, row.Error)
		selected := []any{}
		if row.Mode != 4 {
			selected = f.names(t, c)
		}
		count, err := c.count()
		if err != nil || count != row.Count || !reflect.DeepEqual(selected, row.Selected) || item != row.Item {
			t.Fatal("Original collection null/duplicate/index/cast/remove differs", row.Mode, selected, item, count, err)
		}
	}
}

func TestLinkDesktopPageValidatorBindingIncrementTextBox(t *testing.T) {
	n := linkDesktopPageValidatorNativeRead(t)
	for _, row := range n.Inputs {
		f := linkDesktopPageValidatorTestNew(t)
		inputs, err := newLinkDesktopTextBoxStateOwner(f.X.Page.Owner)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Owner.bindTextBoxes(inputs); err != nil {
			t.Fatal(err)
		}
		u := linkDesktopCollectionTestNode(t, f.X.Page.Owner.Events.Persisters.ControlState.Services.Unload, "pv_textbox_20261114")
		if err := f.X.Collection.add(u.Runtime.Life.Loading.Node); err != nil {
			t.Fatal(err)
		}
		input, err := inputs.bindTextBox(u.Runtime)
		if err != nil {
			t.Fatal(err)
		}
		bag, err := input.Runtime.Life.Loading.Node.Control.viewState()
		if err != nil {
			t.Fatal(err)
		}
		for key, value := range map[string]any{"AutoPostBack": true, "CausesValidation": true, "ValidationGroup": legacy.TextFromString("pv-box-20261114")} {
			if _, err := bag.add(legacy.TextFromString(key), value); err != nil {
				t.Fatal(err)
			}
		}
		selected := f.base(t, "selected", legacy.TextFromString("pv-box-20261114"))
		selected.IsValid = func() (bool, error) { return false, nil }
		if row.Mode == 1 {
			selected.Validate = func() error {
				f.Trace = append(f.Trace, "validate:selected")
				return linkDesktopStateFailure("InvalidOperationException", "pv-box-fail-20261114")
			}
		}
		if err := f.State.validators().add(selected); err != nil {
			t.Fatal(err)
		}
		if err := f.State.validators().add(f.base(t, "other", legacy.TextFromString("pv-other-20261114"))); err != nil {
			t.Fatal(err)
		}
		if row.Mode == 2 {
			f.X.Page.registerRequiresRaiseEvent(&linkDesktopDispatchEventHandler{})
		}
		inputs.eventList(input.Runtime).Handlers[linkDesktopTextChangedEventKey] = []linkDesktopInputEventHandler{func(sender *linkDesktopControlRuntime, args any) error {
			if sender != input.Runtime || args != linkDesktopInputEventArgsEmpty {
				t.Fatal("Changed identity separated")
			}
			f.Trace = append(f.Trace, "changed")
			return nil
		}}
		err = f.X.Page.Owner.Controls[input.Runtime].Data.Changed()
		linkDesktopDispatchTestError(t, err, row.Error)
		if !slices.Equal(f.Trace, row.Trace) || f.State.Validated != row.Validated || (f.X.Page.AutoPostBack == input.Runtime) != row.Auto || f.X.Page.isPostBackEventControlRegistered() != row.Registered {
			t.Fatal("Actual TextBox/base Page validation chain differs", row.Mode, f.Trace, err)
		}
	}
}

func TestLinkDesktopPageValidatorBindingIncrementOwner(t *testing.T) {
	f := linkDesktopPageValidatorTestNew(t)
	if _, err := f.Owner.bindPage(f.X.Page); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Existing Page slot overwritten")
	}
	for _, o := range []*linkDesktopPageValidatorOwner{nil, {Pages: make(map[*linkDesktopPageDispatch]*linkDesktopPageValidatorState)}} {
		if _, err := o.bindPage(f.X.Page); !errors.Is(err, errLinkDesktopStateObjectPending) {
			t.Fatal("Missing owner silently accepted")
		}
	}
	inputs, err := newLinkDesktopTextBoxStateOwner(f.X.Page.Owner)
	if err != nil {
		t.Fatal(err)
	}
	inputs.ValidatePage = func(*linkDesktopPageDispatch, legacy.Text) error { return nil }
	if err := f.Owner.bindTextBoxes(inputs); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Existing validator slot overwritten")
	}
	v := f.plain("unresolved")
	v.Kind = linkDesktopValidatorTypeUnknown
	if err := f.State.validators().add(v); err != nil {
		t.Fatal(err)
	}
	if _, err := f.State.getValidators(nil); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unknown type guessed as non-BaseValidator")
	}
	v.Kind, v.Validate, v.IsValid = linkDesktopValidatorNonBase, nil, nil
	if err := f.X.Page.Validate(); !errors.Is(err, errLinkDesktopStateObjectPending) || !f.State.Validated {
		t.Fatal("Missing Validate slot defaulted or precommit lost")
	}
	if _, err := f.State.isValid(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing IsValid slot defaulted to valid")
	}
	c := newLinkDesktopValidatorCollection(nil)
	if err := c.add(v); err != nil {
		t.Fatal(err)
	}
	if err := c.remove(v); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing Object.Equals provider guessed")
	}
	if count, _ := c.count(); count != 1 {
		t.Fatal("Failed comparer changed collection")
	}
	v.Kind, v.Runtime, v.ValidationGroup = linkDesktopValidatorBase, nil, nil
	if _, err := v.group(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing BaseValidator Control guessed as empty group")
	}
}
