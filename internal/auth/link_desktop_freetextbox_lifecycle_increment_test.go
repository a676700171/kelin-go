package auth

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFTBLifecycleIncrementFixture struct {
	p       LinkDesktopFreeTextBoxLifecycleSteps
	owner   *LinkDesktopFreeTextBoxStyleOwner
	trace   []string
	failure error
	failAt  string
	mode    int32
	mshtml  bool
	basic   bool
	id      legacy.Text
	base    any
	array   *LinkDesktopFreeTextBoxViewStateArray
	loaded  []any
	added   bool
}

func desktopFTBLifecycleIncrementFixtureNew() *desktopFTBLifecycleIncrementFixture {
	f := &desktopFTBLifecycleIncrementFixture{
		owner: &LinkDesktopFreeTextBoxStyleOwner{}, failure: errors.New("lifecycle increment failure"),
		id: legacy.TextFromString("editor"), basic: true,
	}
	f.p = LinkDesktopFreeTextBoxLifecycleSteps{
		Control:       "editor-control",
		FormClientID:  func() (legacy.Text, error) { return legacy.TextFromString("form"), f.step("form") },
		BaseOnInit:    func(args any) error { return f.step("base-init:" + args.(string)) },
		ID:            func() (legacy.Text, error) { return f.id, f.step("id") },
		DownlevelMode: func() (int32, error) { return f.mode, f.step("mode") },
		SetDownlevelMode: func(mode int32) error {
			if err := f.step("set-mode:" + strconv.Itoa(int(mode))); err != nil {
				return err
			}
			f.mode = mode
			return nil
		},
		IsBasicEditorCapable:  func() (bool, error) { return f.basic, f.step("basic") },
		IsMshtmlEditorCapable: func() (bool, error) { return f.mshtml, f.step("mshtml") },
		InitializeToolbars:    func() error { return f.step("initialize") },
		SetUpToolbarItems:     func() error { return f.step("setup") },
		SetButtonStyle:        func() error { return f.step("theme") },
		NewException: func(message legacy.Text) error {
			f.trace = append(f.trace, "exception:"+message.String())
			return f.failure
		},
		Page: func() (any, error) { return "page", f.step("page") },
		RegisterRequiresPostBack: func(page, control any) error {
			if page != "page" || control != "editor-control" {
				return errors.New("wrong postback identity")
			}
			return f.step("register-postback")
		},
		RegisterClientScript: func() error { return f.step("script") },
		BaseOnPreRender:      func(args any) error { return f.step("base-prerender:" + args.(string)) },
		Controls:             func() (any, error) { return "collection", f.step("controls") },
		WriteMshtmlEditor:    func() (legacy.Text, error) { return legacy.TextFromString("mshtml"), f.step("write-mshtml") },
		WriteBasicEditor:     func() (legacy.Text, error) { return legacy.TextFromString("basic"), f.step("write-basic") },
		WriteDownlevelHtml:   func() (legacy.Text, error) { return legacy.TextFromString("downlevel"), f.step("write-downlevel") },
		NewLiteralControl: func(text legacy.Text) (any, error) {
			return "literal:" + text.String(), f.step("literal:" + text.String())
		},
		AddControl: func(collection, child any) error {
			if collection != "collection" {
				return errors.New("wrong collection identity")
			}
			if err := f.step("add:" + child.(string)); err != nil {
				return err
			}
			f.added = true
			return nil
		},
		BaseSaveViewState: func() (any, error) { return f.base, f.step("base-save") },
		SaveStyleViewState: func(style *LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
			return style.Context, f.step("save:" + style.Kind)
		},
		NewObjectArray: func(length int32) (any, error) {
			if err := f.step("new-array:" + strconv.Itoa(int(length))); err != nil {
				return nil, err
			}
			f.array = &LinkDesktopFreeTextBoxViewStateArray{Values: make([]any, length)}
			return f.array, nil
		},
		SetObjectArrayElement: func(array any, index int32, value any) error {
			if err := f.step("set:" + strconv.Itoa(int(index))); err != nil {
				return err
			}
			array.(*LinkDesktopFreeTextBoxViewStateArray).Values[index] = value
			return nil
		},
		CastObjectArray: func(saved any) (any, error) {
			if err := f.step("cast"); err != nil {
				return nil, err
			}
			array, ok := saved.(*LinkDesktopFreeTextBoxViewStateArray)
			if !ok {
				return nil, f.failure
			}
			return array, nil
		},
		ObjectArrayElement: func(array any, index int32) (any, error) {
			if err := f.step("read:" + strconv.Itoa(int(index))); err != nil {
				return nil, err
			}
			values := array.(*LinkDesktopFreeTextBoxViewStateArray).Values
			if index < 0 || int(index) >= len(values) {
				return nil, f.failure
			}
			return values[index], nil
		},
		BaseLoadViewState: func(saved any) error {
			if err := f.step("base-load"); err != nil {
				return err
			}
			f.loaded = append(f.loaded, saved)
			return nil
		},
		ButtonStyle:    func() (*LinkDesktopFreeTextBoxDerivedStyle, error) { return f.owner.Button, f.step("button-get") },
		ScrollbarStyle: func() (*LinkDesktopFreeTextBoxDerivedStyle, error) { return f.owner.Scrollbar, f.step("scrollbar-get") },
		LoadStyleViewState: func(style *LinkDesktopFreeTextBoxDerivedStyle, saved any) error {
			if err := f.step("load:" + style.Kind); err != nil {
				return err
			}
			f.loaded = append(f.loaded, saved)
			return nil
		},
	}
	return f
}

func (f *desktopFTBLifecycleIncrementFixture) step(name string) error {
	f.trace = append(f.trace, name)
	if f.failAt == name {
		return f.failure
	}
	return nil
}

func (f *desktopFTBLifecycleIncrementFixture) state() *LinkDesktopFreeTextBoxViewStateArray {
	f.owner.Button = &LinkDesktopFreeTextBoxDerivedStyle{Kind: "button", Context: "button-state"}
	f.owner.Scrollbar = &LinkDesktopFreeTextBoxDerivedStyle{Kind: "scrollbar", Context: "scrollbar-state"}
	return &LinkDesktopFreeTextBoxViewStateArray{Values: []any{"base-state", "button-state", "scrollbar-state"}}
}

func TestLinkDesktopFreeTextBoxFormDirectFreshParentIncrement(t *testing.T) {
	var trace []string
	reads := 0
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			reads++
			trace = append(trace, "parent")
			return "parent" + strconv.Itoa(reads), nil
		},
		IsHtmlForm: func(control any) (bool, error) { trace = append(trace, "is:"+control.(string)); return true, nil },
		ClientID: func(control any) (legacy.Text, error) {
			trace = append(trace, "client:"+control.(string))
			return legacy.TextFromString(control.(string)), nil
		},
	}
	id, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor")
	if err != nil || id.String() != "parent2" || !reflect.DeepEqual(trace, []string{"parent", "is:parent1", "parent", "client:parent2"}) {
		t.Fatal(id, err, trace)
	}
}

func TestLinkDesktopFreeTextBoxFormNestedReturnsFormParentIncrement(t *testing.T) {
	var trace []string
	parents := map[string]any{"editor": "panel", "panel": "form", "form": "page"}
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			trace = append(trace, "parent:"+control.(string))
			return parents[control.(string)], nil
		},
		IsHtmlForm: func(control any) (bool, error) {
			trace = append(trace, "is:"+control.(string))
			return control == "form", nil
		},
		ClientID: func(control any) (legacy.Text, error) {
			trace = append(trace, "client:"+control.(string))
			return legacy.TextFromString(control.(string)), nil
		},
	}
	id, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor")
	if err != nil || id.String() != "page" || !reflect.DeepEqual(trace, []string{"parent:editor", "is:panel", "parent:editor", "parent:panel", "is:form", "parent:form", "client:page"}) {
		t.Fatal(id, err, trace)
	}
}

func TestLinkDesktopFreeTextBoxFormNestedFreshSecondParentIncrement(t *testing.T) {
	reads := 0
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			if control == "editor" {
				reads++
				return "panel" + strconv.Itoa(reads), nil
			}
			if control == "panel2" {
				return "form", nil
			}
			if control == "form" {
				return "page", nil
			}
			return nil, errors.New("stale first parent")
		},
		IsHtmlForm: func(control any) (bool, error) { return control == "form", nil },
		ClientID:   func(control any) (legacy.Text, error) { return legacy.TextFromString(control.(string)), nil },
	}
	id, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor")
	if err != nil || id.String() != "page" || reads != 2 {
		t.Fatal(id, err, reads)
	}
}

func TestLinkDesktopFreeTextBoxFormMissingFormatsOriginalExceptionIncrement(t *testing.T) {
	var trace []string
	failure := errors.New("missing form")
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent:      func(control any) (any, error) { trace = append(trace, "parent"); return nil, nil },
		IsHtmlForm:  func(control any) (bool, error) { trace = append(trace, "is-null"); return false, nil },
		ID:          func(control any) (legacy.Text, error) { trace = append(trace, "id"); return nil, nil },
		ControlType: func(control any) (any, error) { trace = append(trace, "type"); return "type-object", nil },
		TypeToString: func(value any) (legacy.Text, error) {
			if value != "type-object" {
				t.Fatal(value)
			}
			trace = append(trace, "type-string")
			return legacy.TextFromString("FreeTextBoxControls.FreeTextBox"), nil
		},
		StringFormat: func(pattern, id, typeName legacy.Text) (legacy.Text, error) {
			trace = append(trace, "format")
			if pattern.String() != "\u7c7b\u578b\u201c{1}\u201d\u7684\u63a7\u4ef6\u201c{0}\u201d\u5fc5\u987b\u653e\u5728\u5177\u6709 runat=server \u7684\u7a97\u4f53\u6807\u8bb0\u5185\u3002" || id != nil || typeName.String() != "FreeTextBoxControls.FreeTextBox" {
				t.Fatal(pattern, id, typeName)
			}
			return legacy.TextFromString("formatted"), nil
		},
		NewException: func(message legacy.Text) error { trace = append(trace, "exception:"+message.String()); return failure },
	}
	if _, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor"); err != failure || !reflect.DeepEqual(trace, []string{"parent", "is-null", "parent", "id", "type", "type-string", "format", "exception:formatted"}) {
		t.Fatal(err, trace)
	}
}

func TestLinkDesktopFreeTextBoxFormNullAfterTraversalStillIsinstIncrement(t *testing.T) {
	parents := 0
	var seen []any
	failure := errors.New("id failure")
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			parents++
			if control == "editor" {
				return "panel", nil
			}
			return nil, nil
		},
		IsHtmlForm: func(control any) (bool, error) { seen = append(seen, control); return false, nil },
		ID:         func(control any) (legacy.Text, error) { return nil, failure },
	}
	if _, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor"); err != failure || parents != 3 || !reflect.DeepEqual(seen, []any{"panel", nil}) {
		t.Fatal(err, parents, seen)
	}
}

func TestLinkDesktopFreeTextBoxFormNullFormParentReachesClientIDIncrement(t *testing.T) {
	failure := errors.New("null client receiver")
	clientCalled := false
	p := LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			if control == "editor" {
				return "panel", nil
			}
			if control == "panel" {
				return "form", nil
			}
			return nil, nil
		},
		IsHtmlForm: func(control any) (bool, error) { return control == "form", nil },
		ClientID: func(control any) (legacy.Text, error) {
			clientCalled = true
			if control != nil {
				t.Fatal(control)
			}
			return nil, failure
		},
	}
	if _, err := LinkDesktopFreeTextBoxGetFormClientID(p, "editor"); err != failure || !clientCalled {
		t.Fatal(err, clientCalled)
	}
}

func TestLinkDesktopFreeTextBoxInitFormBeforeBaseIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	if err := LinkDesktopFreeTextBoxOnInit(f.p, "args"); err != nil || !reflect.DeepEqual(f.trace, []string{"form", "base-init:args"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxInitFormFailureSkipsBaseIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.failAt = "form"
	if err := LinkDesktopFreeTextBoxOnInit(f.p, "args"); err != f.failure || !reflect.DeepEqual(f.trace, []string{"form"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxInitConcreteFormFallbackIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.FormClientID = nil
	f.p.Forms = LinkDesktopFreeTextBoxFormSteps{
		Parent: func(control any) (any, error) {
			if control != f.p.Control {
				t.Fatal(control)
			}
			return "form", f.step("parent")
		},
		IsHtmlForm: func(control any) (bool, error) { return true, f.step("is-form") },
		ClientID:   func(control any) (legacy.Text, error) { return nil, f.step("client") },
	}
	if err := LinkDesktopFreeTextBoxOnInit(f.p, "args"); err != nil || !reflect.DeepEqual(f.trace, []string{"parent", "is-form", "parent", "client", "base-init:args"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadNullOrEmptyIDThrowsIncrement(t *testing.T) {
	for _, id := range []legacy.Text{nil, {}} {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.id = id
		if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != f.failure || !reflect.DeepEqual(f.trace, []string{"id", "exception:FreeTextBox \u63a7\u4ef6\u5fc5\u987b\u6307\u5b9a ID \u5c5e\u6027\u3002"}) {
			t.Fatal(err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxLoadStringOperatorsOrderIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.Configuration.StringConcat = func(left, right legacy.Text) (legacy.Text, error) {
		if left.String() != "editor" || right == nil || len(right) != 0 {
			t.Fatal(left, right)
		}
		return legacy.TextFromString("joined"), f.step("concat")
	}
	f.p.Configuration.StringEqual = func(left, right legacy.Text) (bool, error) {
		if left.String() != "joined" || right == nil || len(right) != 0 {
			t.Fatal(left, right)
		}
		return false, f.step("equal")
	}
	if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"id", "concat", "equal", "mode", "basic", "initialize", "setup"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadWhitespaceIDAndNoThemeIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.id = legacy.TextFromString(" ")
	f.mshtml = true
	if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"id", "mode", "basic", "initialize", "setup"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadNonzeroModeShortCircuitIncrement(t *testing.T) {
	for _, mode := range []int32{1, 2, 3, -1, 99} {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.mode = mode
		f.p.IsBasicEditorCapable = nil
		if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"id", "mode", "initialize", "setup"}) {
			t.Fatal(mode, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxLoadIncapableSetsModeBeforeToolbarIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.basic = false
	if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || f.mode != 3 || !reflect.DeepEqual(f.trace, []string{"id", "mode", "basic", "set-mode:3", "initialize", "setup"}) {
		t.Fatal(err, f.mode, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadFailurePreservesPrefixIncrement(t *testing.T) {
	want := []string{"id", "mode", "basic", "set-mode:3", "initialize", "setup"}
	for index, stage := range want {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.basic = false
		f.failAt = stage
		err := LinkDesktopFreeTextBoxOnLoad(f.p)
		if err != f.failure || !reflect.DeepEqual(f.trace, want[:index+1]) || (f.mode == 3) != (index >= 4) {
			t.Fatal(stage, err, f.mode, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxLoadConfigurationFallbackIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.basic = false
	f.p.DownlevelMode = nil
	f.p.SetDownlevelMode = nil
	bag := map[string]any{}
	f.p.Configuration = LinkDesktopFreeTextBoxConfigurationSteps{
		ViewState: func() (any, error) { return bag, f.step("state") },
		StateItem: func(receiver any, key legacy.Text) (any, error) {
			if key.String() != "DownlevelMode" {
				t.Fatal(key)
			}
			return nil, f.step("state-item")
		},
		Box: func(value LinkDesktopFreeTextBoxConfigurationValue) (any, error) {
			if value.Type != "FreeTextBoxControls.DownlevelMode" || value.Int32 != 3 {
				t.Fatal(value)
			}
			return value, f.step("box")
		},
		StateSet: func(receiver any, key legacy.Text, value any) error {
			bag[key.String()] = value
			return f.step("state-set")
		},
	}
	if err := LinkDesktopFreeTextBoxOnLoad(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"id", "state", "state-item", "basic", "state", "box", "state-set", "initialize", "setup"}) || bag["DownlevelMode"] == nil {
		t.Fatal(err, f.trace, bag)
	}
}

func TestLinkDesktopFreeTextBoxPreRenderOrderIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	if err := LinkDesktopFreeTextBoxOnPreRender(f.p, "args"); err != nil || !reflect.DeepEqual(f.trace, []string{"page", "register-postback", "script", "base-prerender:args"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxPreRenderFailurePreservesRegistrationIncrement(t *testing.T) {
	want := []string{"page", "register-postback", "script", "base-prerender:args"}
	for index, stage := range want {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.failAt = stage
		if err := LinkDesktopFreeTextBoxOnPreRender(f.p, "args"); err != f.failure || !reflect.DeepEqual(f.trace, want[:index+1]) {
			t.Fatal(stage, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCreateThreeBranchesIncrement(t *testing.T) {
	for _, branch := range []struct {
		name          string
		mshtml, basic bool
		mode          int32
		prefix        []string
	}{
		{"mshtml", true, false, 99, []string{"mshtml", "theme"}},
		{"basic", false, true, 0, []string{"mshtml", "basic", "mode"}},
		{"downlevel", false, false, 0, []string{"mshtml", "basic"}},
		{"downlevel", false, true, 3, []string{"mshtml", "basic", "mode"}},
	} {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.mshtml, f.basic, f.mode = branch.mshtml, branch.basic, branch.mode
		want := append(append([]string{}, branch.prefix...), "controls", "write-"+branch.name, "literal:"+branch.name, "add:literal:"+branch.name)
		if err := LinkDesktopFreeTextBoxCreateChildControls(f.p, f.owner); err != nil || !f.added || !reflect.DeepEqual(f.trace, want) {
			t.Fatal(branch, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCreateMshtmlSkipsBasicAndModeIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.mshtml = true
	f.p.IsBasicEditorCapable = nil
	f.p.DownlevelMode = nil
	f.p.Configuration = LinkDesktopFreeTextBoxConfigurationSteps{}
	if err := LinkDesktopFreeTextBoxCreateChildControls(f.p, f.owner); err != nil || !f.added {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxCreateFailurePrefixIncrement(t *testing.T) {
	want := []string{"mshtml", "theme", "controls", "write-mshtml", "literal:mshtml", "add:literal:mshtml"}
	for index, stage := range want {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.mshtml = true
		f.failAt = stage
		if err := LinkDesktopFreeTextBoxCreateChildControls(f.p, f.owner); err != f.failure || f.added || !reflect.DeepEqual(f.trace, want[:index+1]) {
			t.Fatal(stage, err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCreateControlsBeforeMissingWriterIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.mshtml = true
	f.p.WriteMshtmlEditor = nil
	if err := LinkDesktopFreeTextBoxCreateChildControls(f.p, f.owner); err == nil || !reflect.DeepEqual(f.trace, []string{"mshtml", "theme", "controls"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxSaveAlwaysFreshThreeNullSlotsIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.ButtonStyle = nil
	f.p.ScrollbarStyle = nil
	f.p.SaveStyleViewState = nil
	first, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
	if err != nil || !reflect.DeepEqual(first.(*LinkDesktopFreeTextBoxViewStateArray).Values, []any{nil, nil, nil}) || !reflect.DeepEqual(f.trace, []string{"base-save", "new-array:3", "set:0", "set:1", "set:2"}) {
		t.Fatal(first, err, f.trace)
	}
	second, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
	if err != nil || first == second || f.owner.Button != nil || f.owner.Scrollbar != nil {
		t.Fatal(second, err, f.owner)
	}
}

func TestLinkDesktopFreeTextBoxSaveBaseButtonScrollbarOrderIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	f.base = "base-state"
	result, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
	if err != nil || !reflect.DeepEqual(result.(*LinkDesktopFreeTextBoxViewStateArray).Values, state.Values) || !reflect.DeepEqual(f.trace, []string{"base-save", "save:button", "save:scrollbar", "new-array:3", "set:0", "set:1", "set:2"}) {
		t.Fatal(result, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxSaveObservesBaseAndButtonMutationIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.BaseSaveViewState = func() (any, error) {
		f.owner.Button = &LinkDesktopFreeTextBoxDerivedStyle{Kind: "button"}
		return "base", f.step("base-save")
	}
	f.p.SaveStyleViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle) (any, error) {
		if style == f.owner.Button {
			f.owner.Scrollbar = &LinkDesktopFreeTextBoxDerivedStyle{Kind: "new-scrollbar"}
			return "button", f.step("save:button")
		}
		return "new-scrollbar", f.step("save:" + style.Kind)
	}
	result, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
	if err != nil || !reflect.DeepEqual(result.(*LinkDesktopFreeTextBoxViewStateArray).Values, []any{"base", "button", "new-scrollbar"}) {
		t.Fatal(result, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxSaveFailureKeepsPriorArrayWritesIncrement(t *testing.T) {
	want := []string{"base-save", "save:button", "save:scrollbar", "new-array:3", "set:0", "set:1", "set:2"}
	for index, stage := range want {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.state()
		f.base = "base-state"
		f.failAt = stage
		result, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
		if result != nil || err != f.failure || !reflect.DeepEqual(f.trace, want[:index+1]) {
			t.Fatal(stage, result, err, f.trace)
		}
		if index >= 4 {
			for slot := 0; slot < 3; slot++ {
				if (f.array.Values[slot] != nil) != (slot < index-4) {
					t.Fatal(stage, f.array.Values)
				}
			}
		} else if f.array != nil {
			t.Fatal(stage, f.array)
		}
	}
}

func TestLinkDesktopFreeTextBoxSaveDefaultTypedArrayIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.NewObjectArray = nil
	f.p.SetObjectArrayElement = nil
	f.base = "base"
	result, err := LinkDesktopFreeTextBoxSaveViewState(f.p, f.owner)
	if err != nil || !reflect.DeepEqual(result.(*LinkDesktopFreeTextBoxViewStateArray).Values, []any{"base", nil, nil}) || !reflect.DeepEqual(f.trace, []string{"base-save"}) {
		t.Fatal(result, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateNullSkipsEveryAdapterIncrement(t *testing.T) {
	if err := LinkDesktopFreeTextBoxLoadViewState(LinkDesktopFreeTextBoxLifecycleSteps{}, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateRequiresActualCastIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, "opaque-wire-node"); err != f.failure || !reflect.DeepEqual(f.trace, []string{"cast"}) {
		t.Fatal(err, f.trace)
	}
	f.p.CastObjectArray = nil
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, f.state()); err == nil {
		t.Fatal("missing cast accepted")
	}
}

func TestLinkDesktopFreeTextBoxLoadStateRepeatedReadAndStyleReceiverOrderIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != nil || !reflect.DeepEqual(f.loaded, state.Values) || !reflect.DeepEqual(f.trace, []string{"cast", "read:0", "read:0", "base-load", "read:1", "button-get", "read:1", "load:button", "read:2", "scrollbar-get", "read:2", "load:scrollbar"}) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateNullSlotsDoNotCreateStylesIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.p.ButtonStyle = nil
	f.p.ScrollbarStyle = nil
	f.p.BaseLoadViewState = nil
	f.p.LoadStyleViewState = nil
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, &LinkDesktopFreeTextBoxViewStateArray{Values: make([]any, 3)}); err != nil || !reflect.DeepEqual(f.trace, []string{"cast", "read:0", "read:1", "read:2"}) || f.owner.Button != nil || f.owner.Scrollbar != nil {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateStyleGetterMutatesSecondReadToNullIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	f.p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
		state.Values[1] = nil
		return f.owner.Button, f.step("button-get")
	}
	f.p.ScrollbarStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
		state.Values[2] = nil
		return f.owner.Scrollbar, f.step("scrollbar-get")
	}
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != nil || !reflect.DeepEqual(f.loaded, []any{"base-state", nil, nil}) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateBaseMutationAffectsLaterSlotsIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	original := f.p.BaseLoadViewState
	f.p.BaseLoadViewState = func(saved any) error {
		state.Values[1] = nil
		state.Values[2] = "changed-scrollbar"
		return original(saved)
	}
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != nil || !reflect.DeepEqual(f.loaded, []any{"base-state", "changed-scrollbar"}) || !reflect.DeepEqual(f.trace, []string{"cast", "read:0", "read:0", "base-load", "read:1", "read:2", "scrollbar-get", "read:2", "load:scrollbar"}) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateSecondBaseReadCanChangeIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	original := f.p.ObjectArrayElement
	reads := 0
	f.p.ObjectArrayElement = func(array any, index int32) (any, error) {
		value, err := original(array, index)
		if index == 0 {
			reads++
			if reads == 1 {
				state.Values[0] = nil
			}
		}
		return value, err
	}
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != nil || !reflect.DeepEqual(f.loaded, []any{nil, "button-state", "scrollbar-state"}) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateShortArrayFailsAfterEarlierLoadsIncrement(t *testing.T) {
	for length := 0; length < 3; length++ {
		f := desktopFTBLifecycleIncrementFixtureNew()
		state := f.state()
		state.Values = state.Values[:length]
		err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state)
		if err != f.failure || !reflect.DeepEqual(f.loaded, state.Values) && !(length == 0 && len(f.loaded) == 0) || f.trace[len(f.trace)-1] != "read:"+strconv.Itoa(length) {
			t.Fatal(length, err, f.trace, f.loaded)
		}
	}
}

func TestLinkDesktopFreeTextBoxLoadStateFailurePreservesPrefixIncrement(t *testing.T) {
	want := []string{"cast", "read:0", "read:0", "base-load", "read:1", "button-get", "read:1", "load:button", "read:2", "scrollbar-get", "read:2", "load:scrollbar"}
	for index := range want {
		f := desktopFTBLifecycleIncrementFixtureNew()
		state := f.state()
		stage := 0
		// Inject by ordinal so the repeated reads have independent failures.
		wrap := func() error {
			current := stage
			stage++
			if current == index {
				return f.failure
			}
			return nil
		}
		f.p.CastObjectArray = func(saved any) (any, error) { f.step("cast"); return saved, wrap() }
		f.p.ObjectArrayElement = func(array any, slot int32) (any, error) {
			f.step("read:" + strconv.Itoa(int(slot)))
			return state.Values[slot], wrap()
		}
		f.p.BaseLoadViewState = func(saved any) error {
			f.step("base-load")
			if err := wrap(); err != nil {
				return err
			}
			f.loaded = append(f.loaded, saved)
			return nil
		}
		f.p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
			f.step("button-get")
			return f.owner.Button, wrap()
		}
		f.p.ScrollbarStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
			f.step("scrollbar-get")
			return f.owner.Scrollbar, wrap()
		}
		f.p.LoadStyleViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle, saved any) error {
			f.step("load:" + style.Kind)
			if err := wrap(); err != nil {
				return err
			}
			f.loaded = append(f.loaded, saved)
			return nil
		}
		completed := 0
		for _, loadAt := range []int{3, 7, 11} {
			if loadAt < index {
				completed++
			}
		}
		if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != f.failure || !reflect.DeepEqual(f.trace, want[:index+1]) || len(f.loaded) != completed {
			t.Fatal(index, err, f.trace, f.loaded)
		}
	}
}

func TestLinkDesktopFreeTextBoxLoadStateArrayCovarianceAdapterIdentityIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	base := "base"
	actual := &struct{ Values []*string }{Values: []*string{&base, nil, nil}}
	f.p.CastObjectArray = func(saved any) (any, error) {
		if saved != actual {
			t.Fatal(saved)
		}
		return saved, f.step("cast-covariant")
	}
	f.p.ObjectArrayElement = func(array any, index int32) (any, error) {
		if array != actual {
			t.Fatal(array)
		}
		if index == 0 {
			return *actual.Values[0], f.step("read:0")
		}
		return nil, f.step("read:" + strconv.Itoa(int(index)))
	}
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, actual); err != nil || !reflect.DeepEqual(f.loaded, []any{"base"}) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateCachedStyleFallbackIdentityIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := f.state()
	f.p.ButtonStyle, f.p.ScrollbarStyle = nil, nil
	f.p.LoadStyleViewState = func(style *LinkDesktopFreeTextBoxDerivedStyle, saved any) error {
		if saved == "button-state" && style != f.owner.Button || saved == "scrollbar-state" && style != f.owner.Scrollbar {
			t.Fatal(style, saved)
		}
		f.loaded = append(f.loaded, saved)
		return nil
	}
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != nil || !reflect.DeepEqual(f.loaded, state.Values) {
		t.Fatal(err, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxLoadStateGetterFailureRetainsCacheIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	state := &LinkDesktopFreeTextBoxViewStateArray{Values: []any{nil, "button-state", nil}}
	f.p.ButtonStyle = func() (*LinkDesktopFreeTextBoxDerivedStyle, error) {
		f.owner.Button = &LinkDesktopFreeTextBoxDerivedStyle{Kind: "created-before-tracking-failure"}
		return nil, f.step("getter-failure")
	}
	f.failAt = "getter-failure"
	if err := LinkDesktopFreeTextBoxLoadViewState(f.p, f.owner, state); err != f.failure || f.owner.Button == nil || len(f.loaded) != 0 || !reflect.DeepEqual(f.trace, []string{"cast", "read:0", "read:1", "getter-failure"}) {
		t.Fatal(err, f.owner, f.trace, f.loaded)
	}
}

func TestLinkDesktopFreeTextBoxSaveMissingOwnerAfterBaseIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	if result, err := LinkDesktopFreeTextBoxSaveViewState(f.p, nil); result != nil || err == nil || !reflect.DeepEqual(f.trace, []string{"base-save"}) {
		t.Fatal(result, err, f.trace)
	}
}

func TestLinkDesktopFreeTextBoxLoadMissingExceptionAdapterIsNotSuccessIncrement(t *testing.T) {
	for _, callback := range []func(legacy.Text) error{nil, func(legacy.Text) error { return nil }} {
		f := desktopFTBLifecycleIncrementFixtureNew()
		f.id = nil
		f.p.NewException = callback
		if err := LinkDesktopFreeTextBoxOnLoad(f.p); err == nil || !reflect.DeepEqual(f.trace, []string{"id"}) {
			t.Fatal(err, f.trace)
		}
	}
}

func TestLinkDesktopFreeTextBoxCreateConcreteThemeFallbackIncrement(t *testing.T) {
	f := desktopFTBLifecycleIncrementFixtureNew()
	f.mshtml = true
	f.p.SetButtonStyle = nil
	f.p.Theme.Styles.Configuration = LinkDesktopFreeTextBoxConfigurationSteps{
		ViewState: func() (any, error) { return "bag", f.step("theme-state") },
		StateItem: func(bag any, key legacy.Text) (any, error) {
			if bag != "bag" || key.String() != "ToolbarType" {
				t.Fatal(bag, key)
			}
			return nil, f.step("theme-item")
		},
	}
	if err := LinkDesktopFreeTextBoxCreateChildControls(f.p, f.owner); err != nil || !f.added || f.owner.Button != nil || !reflect.DeepEqual(f.trace, []string{"mshtml", "theme-state", "theme-item", "controls", "write-mshtml", "literal:mshtml", "add:literal:mshtml"}) {
		t.Fatal(err, f.trace, f.owner)
	}
}
