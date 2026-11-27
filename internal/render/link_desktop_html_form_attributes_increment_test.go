package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopHtmlFormAttrsIncrementEnumerator struct {
	tag      string
	position int
	values   []any
}
type desktopHtmlFormAttrsIncrementWrite struct {
	name              string
	value             legacy.Text
	encoded, explicit bool
}
type desktopHtmlFormAttrsIncrementFixture struct {
	h                                                         *desktopHtmlHeadFormIncrementFixture
	p                                                         LinkDesktopHtmlFormAttributesSteps
	keys                                                      []any
	invalid                                                   []legacy.Text
	valid                                                     map[string]bool
	attributes, texts                                         map[string]legacy.Text
	major                                                     map[string]int32
	xhtml                                                     int32
	legacyRendering, requestNull, supportsJS, buttonInterface bool
	disposable                                                map[string]bool
	errorsAt                                                  map[string]error
	findValues                                                []any
	findReads, attributeReads, requestReads                   int
	removed                                                   []legacy.Text
	writes                                                    []desktopHtmlFormAttrsIncrementWrite
	registered, defaultRegistered                             legacy.Text
	defaultOwner                                              any
	invalidDefaultError                                       error
}

func desktopHtmlFormAttrsIncrementFixtureNew() *desktopHtmlFormAttrsIncrementFixture {
	h := desktopHtmlHeadFormIncrementFixtureNew()
	f := &desktopHtmlFormAttrsIncrementFixture{
		h: h, valid: map[string]bool{}, attributes: map[string]legacy.Text{}, texts: map[string]legacy.Text{"Name": legacy.TextFromString("name"), "Method": legacy.TextFromString("post"), "DefaultButton": legacy.Text{}},
		major: map[string]int32{"EcmaScriptVersion": 1, "W3CDomVersion": 0}, supportsJS: true, buttonInterface: true,
		disposable: map[string]bool{"keys": true, "invalid": true}, errorsAt: map[string]error{}, findValues: []any{"button"}, invalidDefaultError: errors.New("native invalid default button"),
	}
	f.p = LinkDesktopHtmlFormAttributesSteps{
		Host:         h.p,
		NewArrayList: func() (any, error) { return "invalid-list", f.step("new-list") },
		ArrayListAdd: func(list any, value legacy.Text) (int32, error) {
			if list != "invalid-list" {
				panic("invalid list identity")
			}
			if err := f.effect("effect:list-add"); err != nil {
				return 0, err
			}
			f.invalid = append(f.invalid, desktopHtmlHeadFormIncrementClone(value))
			return int32(len(f.invalid) - 1), nil
		},
		ArrayListEnumerator: func(list any) (any, error) {
			if list != "invalid-list" {
				panic("invalid list identity")
			}
			values := make([]any, len(f.invalid))
			for i, v := range f.invalid {
				values[i] = v
			}
			return &desktopHtmlFormAttrsIncrementEnumerator{tag: "invalid", position: -1, values: values}, f.step("enum:invalid")
		},
		AttributeKeys: func(attributes any) (any, error) {
			if attributes != "attributes" {
				panic("attributes identity")
			}
			return "keys", f.step("keys")
		},
		GetEnumerator: func(keys any) (any, error) {
			if keys != "keys" {
				panic("keys identity")
			}
			return &desktopHtmlFormAttrsIncrementEnumerator{tag: "keys", position: -1, values: f.keys}, f.step("enum:keys")
		},
		MoveNext: func(enumerator any) (bool, error) {
			e := enumerator.(*desktopHtmlFormAttrsIncrementEnumerator)
			if err := f.step("move:" + e.tag); err != nil {
				return false, err
			}
			e.position++
			return e.position < len(e.values), nil
		},
		Current: func(enumerator any) (any, error) {
			e := enumerator.(*desktopHtmlFormAttrsIncrementEnumerator)
			return e.values[e.position], f.step("current:" + e.tag)
		},
		CastString: func(value any) (legacy.Text, error) {
			if err := f.step("cast"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, h.failure
			}
			return text, nil
		},
		AsDisposable: func(enumerator any) (any, error) {
			e := enumerator.(*desktopHtmlFormAttrsIncrementEnumerator)
			err := f.step("as-disposable:" + e.tag)
			if !f.disposable[e.tag] {
				return nil, err
			}
			return e, err
		},
		Dispose: func(disposable any) error {
			e := disposable.(*desktopHtmlFormAttrsIncrementEnumerator)
			return f.effect("effect:dispose:" + e.tag)
		},
		IsValidFormAttribute: func(writer any, name legacy.Text) (bool, error) {
			h.writer(writer)
			valid, ok := f.valid[name.String()]
			if !ok {
				valid = true
			}
			return valid, f.step("valid:" + name.String())
		},
		AttributeItem: func(attributes any, name legacy.Text) (legacy.Text, error) {
			if attributes != "attributes" {
				panic("fresh attributes")
			}
			return f.attributes[name.String()], f.step("item:" + name.String())
		},
		RemoveAttribute: func(attributes any, name legacy.Text) error {
			if attributes != "attributes" {
				panic("fresh removal owner")
			}
			if err := f.effect("effect:remove:" + name.String()); err != nil {
				return err
			}
			f.removed = append(f.removed, desktopHtmlHeadFormIncrementClone(name))
			delete(f.attributes, name.String())
			return nil
		},
		EnableLegacyRendering: func(control any) (bool, error) {
			h.control(control)
			return f.legacyRendering, f.step("legacy-rendering")
		},
		Text: func(control any, property string) (legacy.Text, error) {
			h.control(control)
			return f.texts[property], f.step("form-text:" + property)
		},
		GetActionAttribute: func(control any) (legacy.Text, error) {
			h.control(control)
			return legacy.TextFromString("addUser.aspx?siteid=1"), f.step("action-getter")
		},
		WriteEncodedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			h.writer(writer)
			if err := f.effect("effect:write-explicit:" + name.String()); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopHtmlFormAttrsIncrementWrite{name: name.String(), value: desktopHtmlHeadFormIncrementClone(value), explicit: true, encoded: encode})
			return nil
		},
		RequestInternal: func(page any) (any, error) {
			f.requestReads++
			err := f.step("request-internal")
			if f.requestNull {
				return nil, err
			}
			return "request", err
		},
		BrowserVersion: func(browser any, property string) (any, error) {
			if browser != "browser" {
				panic("browser identity")
			}
			return property, f.step("version:" + property)
		},
		VersionMajor: func(version any) (int32, error) {
			return f.major[version.(string)], f.step("major:" + version.(string))
		},
		XhtmlConformanceMode: func(page any) (int32, error) { return f.xhtml, f.step("xhtml:" + page.(string)) },
		PageText: func(page any, property string) (legacy.Text, error) {
			if property != "ClientOnSubmitEvent" {
				panic("page text property")
			}
			return f.attributes["page-script"], f.step("page-script:" + page.(string))
		},
		StringIsNullOrEmpty: func(value legacy.Text) (bool, error) { return len(value) == 0, f.step("null-or-empty") },
		StringLength: func(value legacy.Text) (int32, error) {
			if err := f.step("length"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, h.failure
			}
			return int32(len(value)), nil
		},
		StringEndsWithChar: func(value legacy.Text, ch uint16) (bool, error) {
			if ch != 59 {
				panic("semicolon char")
			}
			return len(value) > 0 && value[len(value)-1] == ch, f.step("ends-semicolon")
		},
		StringConcat: func(left, right legacy.Text) (legacy.Text, error) {
			return append(desktopHtmlHeadFormIncrementClone(left), right...), f.step("concat")
		},
		CurrentCulture: func() (any, error) { return "current-culture", f.step("current-culture") },
		StringToLower: func(value legacy.Text, culture any) (legacy.Text, error) {
			if culture != "current-culture" {
				panic("current culture identity")
			}
			return legacy.TextFromString(strings.ToLower(value.String())), f.step("lower:" + value.String())
		},
		StringContains: func(value, needle legacy.Text) (bool, error) {
			if needle.String() != "javascript" {
				panic("contains literal")
			}
			return strings.Contains(value.String(), needle.String()), f.step("contains")
		},
		ClientSupportsJavaScript: func(page any) (bool, error) { return f.supportsJS, f.step("supports-js:" + page.(string)) },
		RegisterOnSubmitStatement: func(client, typ any, key, script legacy.Text) error {
			if client != "client" || typ != "form-type" || key.String() != "OnSubmitScript" {
				panic("onsubmit registration")
			}
			if err := f.effect("effect:register-onsubmit"); err != nil {
				return err
			}
			f.registered = desktopHtmlHeadFormIncrementClone(script)
			return nil
		},
		FindControl: func(owner any, id legacy.Text) (any, error) {
			i := f.findReads
			f.findReads++
			if i >= len(f.findValues) {
				i = len(f.findValues) - 1
			}
			return f.findValues[i], f.step("find:" + owner.(string) + ":" + id.String())
		},
		NewCharArray: func(length int32) (any, error) {
			if length != 2 {
				panic("char array length")
			}
			return make([]uint16, length), f.step("new-chars")
		},
		SetCharElement: func(array any, index int32, ch uint16) error {
			if err := f.effect("effect:char:" + strconv.Itoa(int(index))); err != nil {
				return err
			}
			array.([]uint16)[index] = ch
			return nil
		},
		StringIndexOfAny: func(value legacy.Text, chars any) (int32, error) {
			if !reflect.DeepEqual(chars, []uint16{36, 58}) {
				panic("default button separators")
			}
			if err := f.step("index-any"); err != nil {
				return 0, err
			}
			for i, ch := range value {
				if ch == 36 || ch == 58 {
					return int32(i), nil
				}
			}
			return -1, nil
		},
		AsButtonControl: func(control any) (any, error) {
			err := f.step("as-button")
			if !f.buttonInterface || control == nil {
				return nil, err
			}
			return "interface-not-control", err
		},
		RegisterDefaultButtonScript: func(client, control, writer any, useAddAttribute bool) error {
			h.writer(writer)
			if client != "client" || useAddAttribute {
				panic("default button flags")
			}
			if err := f.effect("effect:register-default"); err != nil {
				return err
			}
			f.defaultOwner = control
			return nil
		},
		NewObjectArray: func(length int32) (any, error) {
			if length != 1 {
				panic("error object array length")
			}
			return make([]legacy.Text, length), f.step("new-objects")
		},
		SetObjectElement: func(array any, index int32, value legacy.Text) error {
			if index != 0 {
				panic("error array index")
			}
			if err := f.effect("effect:object:0"); err != nil {
				return err
			}
			array.([]legacy.Text)[index] = desktopHtmlHeadFormIncrementClone(value)
			return nil
		},
		ResourceString: func(key legacy.Text, args any) (legacy.Text, error) {
			if key.String() != "HtmlForm_OnlyIButtonControlCanBeDefaultButton" {
				panic("default button resource")
			}
			return legacy.TextFromString("invalid-default:" + args.([]legacy.Text)[0].String()), f.step("error-resource")
		},
		ThrowInvalidDefaultButton: func(message legacy.Text) error {
			if err := f.step("throw-default"); err != nil {
				return err
			}
			if !strings.HasPrefix(message.String(), "invalid-default:") {
				panic("default button message")
			}
			return f.invalidDefaultError
		},
		EnsureID: func(control any) error { h.control(control); return f.effect("effect:ensure-id") },
	}
	f.p.Host.Attributes = func(control any) (any, error) {
		h.control(control)
		f.attributeReads++
		return "attributes", f.step("attributes")
	}
	f.p.Host.WriteAttribute = func(writer any, name, value legacy.Text) error {
		h.writer(writer)
		if err := f.effect("effect:write:" + name.String()); err != nil {
			return err
		}
		f.writes = append(f.writes, desktopHtmlFormAttrsIncrementWrite{name: name.String(), value: desktopHtmlHeadFormIncrementClone(value)})
		return nil
	}
	return f
}
func (f *desktopHtmlFormAttrsIncrementFixture) step(stage string) error {
	if err := f.h.step(stage); err != nil {
		return err
	}
	return f.errorsAt[stage]
}
func (f *desktopHtmlFormAttrsIncrementFixture) effect(stage string) error {
	if err := f.step(stage); err != nil {
		return err
	}
	f.h.effects = append(f.h.effects, stage)
	return nil
}
func desktopHtmlFormAttrsIncrementFull() *desktopHtmlFormAttrsIncrementFixture {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.keys = []any{legacy.TextFromString("bad"), legacy.TextFromString("method")}
	f.valid["bad"] = false
	f.attributes["bad"] = legacy.TextFromString("discard")
	f.attributes["onsubmit"] = legacy.TextFromString("first()")
	f.attributes["page-script"] = legacy.TextFromString("return main()")
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("body$save")
	f.findValues = []any{nil, "button"}
	f.legacyRendering = true
	return f
}
func desktopHtmlFormAttrsIncrementRun(t *testing.T, f *desktopHtmlFormAttrsIncrementFixture) {
	t.Helper()
	desktopHtmlHeadFormIncrementMust(t, RenderLinkDesktopHtmlFormAttributes(f.p))
}
func desktopHtmlFormAttrsIncrementLookupWrite(f *desktopHtmlFormAttrsIncrementFixture, name string) *desktopHtmlFormAttrsIncrementWrite {
	for i := range f.writes {
		if f.writes[i].name == name {
			return &f.writes[i]
		}
	}
	return nil
}
func desktopHtmlFormAttrsIncrementRemoved(f *desktopHtmlFormAttrsIncrementFixture, name string) bool {
	for _, s := range f.removed {
		if s.String() == name {
			return true
		}
	}
	return false
}

func TestLinkDesktopHtmlFormAttrsIncrementDefaultOrder(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	desktopHtmlFormAttrsIncrementRun(t, f)
	desktopHtmlHeadFormIncrementTrace(t, f.h, []string{"new-list", "attributes", "keys", "enum:keys", "move:keys", "as-disposable:keys", "effect:dispose:keys", "enum:invalid", "move:invalid", "as-disposable:invalid", "effect:dispose:invalid", "legacy-rendering", "page:1", "valid:name", "request-internal", "request-internal", "browser", "version:W3CDomVersion", "major:W3CDomVersion", "form-text:Name", "effect:write:name", "attributes", "effect:remove:name", "form-text:Method", "effect:write:method", "attributes", "effect:remove:method", "action-getter", "effect:write-explicit:action", "attributes", "effect:remove:action", "page-script:page1", "null-or-empty", "request-internal", "request-internal", "browser", "version:EcmaScriptVersion", "major:EcmaScriptVersion", "request-internal", "browser", "version:W3CDomVersion", "major:W3CDomVersion", "effect:ensure-id", "view-state", "effect:remove-state", "text:ID", "text:ClientID", "effect:write:id", "attributes", "effect:attribute-collection"})
	if f.h.pageReads != 1 || f.requestReads != 5 || !f.h.removedState {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementInvalidKeysCollectedThenRemoved(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.keys = []any{legacy.TextFromString("b"), legacy.TextFromString("ok"), legacy.TextFromString("a")}
	f.valid["b"], f.valid["a"] = false, false
	desktopHtmlFormAttrsIncrementRun(t, f)
	if len(f.removed) < 2 || f.removed[0].String() != "b" || f.removed[1].String() != "a" {
		t.Fatal(f.removed)
	}
	firstDispose, firstRemove := -1, -1
	for i, s := range f.h.trace {
		if s == "effect:dispose:keys" {
			firstDispose = i
		}
		if s == "effect:remove:b" {
			firstRemove = i
		}
	}
	if firstDispose < 0 || firstRemove <= firstDispose {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNonDisposableEnumerators(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.disposable["keys"], f.disposable["invalid"] = false, false
	f.p.Dispose = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlHeadFormIncrementHas(f.h, "effect:dispose:keys") || desktopHtmlHeadFormIncrementHas(f.h, "effect:dispose:invalid") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementAcquisitionFailureHasNoFinally(t *testing.T) {
	for _, stage := range []string{"new-list", "attributes", "keys", "enum:keys", "enum:invalid"} {
		t.Run(stage, func(t *testing.T) {
			f := desktopHtmlFormAttrsIncrementFixtureNew()
			f.errorsAt[stage] = f.h.failure
			err := RenderLinkDesktopHtmlFormAttributes(f.p)
			if !errors.Is(err, f.h.failure) {
				t.Fatal(err)
			}
			if stage != "enum:invalid" && desktopHtmlHeadFormIncrementHas(f.h, "as-disposable:keys") {
				t.Fatal(f.h.trace)
			}
			if desktopHtmlHeadFormIncrementHas(f.h, "as-disposable:invalid") {
				t.Fatal(f.h.trace)
			}
		})
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementFirstCastFailureStillDisposes(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.keys = []any{int32(9)}
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.h.failure) || f.h.trace[len(f.h.trace)-1] != "effect:dispose:keys" || desktopHtmlHeadFormIncrementHas(f.h, "enum:invalid") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementFinallyErrorReplacesBody(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	body, cleanup := errors.New("body"), errors.New("cleanup")
	f.errorsAt["move:keys"] = body
	f.errorsAt["effect:dispose:keys"] = cleanup
	err := RenderLinkDesktopHtmlFormAttributes(f.p)
	if !errors.Is(err, cleanup) || errors.Is(err, body) {
		t.Fatal(err)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementSecondFinallyPreservesEarlierRemoval(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.keys = []any{legacy.TextFromString("a"), legacy.TextFromString("b")}
	f.valid["a"], f.valid["b"] = false, false
	body, cleanup := errors.New("remove"), errors.New("dispose")
	f.errorsAt["effect:remove:b"] = body
	f.errorsAt["effect:dispose:invalid"] = cleanup
	err := RenderLinkDesktopHtmlFormAttributes(f.p)
	if !errors.Is(err, cleanup) || errors.Is(err, body) || !desktopHtmlFormAttrsIncrementRemoved(f, "a") || desktopHtmlFormAttrsIncrementRemoved(f, "b") {
		t.Fatal(err, f.h.trace, f.removed)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNameInvalidSkipsWriterAndRemoval(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.valid["name"] = false
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "name") != nil || desktopHtmlFormAttrsIncrementRemoved(f, "name") {
		t.Fatal(f.writes, f.removed)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNullPageStillMethodActionAndBase(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.h.pageNull = true
	f.p.RequestInternal = nil
	f.p.PageText = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "name") != nil || !desktopHtmlFormAttrsIncrementRemoved(f, "name") || len(f.writes) != 3 {
		t.Fatal(f.writes, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNullRequestSkipsNameAndDefault(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.requestNull = true
	f.p.BrowserVersion = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.requestReads != 2 || desktopHtmlFormAttrsIncrementLookupWrite(f, "name") != nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementXhtmlStrictSuppressesName(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.xhtml = 2
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "name") != nil || !desktopHtmlFormAttrsIncrementRemoved(f, "name") {
		t.Fatal(f.writes, f.removed)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNameMajorUsesZeroNotPositive(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = -1
	f.xhtml = 2
	desktopHtmlFormAttrsIncrementRun(t, f)
	if !desktopHtmlHeadFormIncrementHas(f.h, "xhtml:page1") || desktopHtmlFormAttrsIncrementLookupWrite(f, "name") != nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementActionAndLanguageOverloads(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFull()
	desktopHtmlFormAttrsIncrementRun(t, f)
	action, language := desktopHtmlFormAttrsIncrementLookupWrite(f, "action"), desktopHtmlFormAttrsIncrementLookupWrite(f, "language")
	if action == nil || !action.explicit || !action.encoded || language == nil || !language.explicit || language.encoded {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementMethodNullAndEmptyKept(t *testing.T) {
	for _, v := range []legacy.Text{nil, {}} {
		f := desktopHtmlFormAttrsIncrementFixtureNew()
		f.texts["Method"] = v
		desktopHtmlFormAttrsIncrementRun(t, f)
		if w := desktopHtmlFormAttrsIncrementLookupWrite(f, "method"); w == nil || !reflect.DeepEqual(w.value, v) {
			t.Fatal(f.writes)
		}
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementRawUTF16Writes(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	raw := legacy.Text{0xd800, 0, 0xdc00}
	f.texts["Name"], f.texts["Method"] = raw, raw
	desktopHtmlFormAttrsIncrementRun(t, f)
	if !reflect.DeepEqual(desktopHtmlFormAttrsIncrementLookupWrite(f, "name").value, raw) || !reflect.DeepEqual(desktopHtmlFormAttrsIncrementLookupWrite(f, "method").value, raw) {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementEmptyPageScriptLeavesUserOnsubmit(t *testing.T) {
	for _, v := range []legacy.Text{nil, {}} {
		f := desktopHtmlFormAttrsIncrementFixtureNew()
		f.attributes["onsubmit"] = legacy.TextFromString("user()")
		f.attributes["page-script"] = v
		desktopHtmlFormAttrsIncrementRun(t, f)
		if desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") || desktopHtmlHeadFormIncrementHas(f.h, "item:onsubmit") {
			t.Fatal(f.h.trace)
		}
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNullUserOnsubmitOnlyPageScript(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("page()")
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.registered != nil || desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") || desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit").value.String() != "page()" {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementEmptyUserOnsubmitNotRemoved(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("page()")
	f.attributes["onsubmit"] = legacy.Text{}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") || f.registered != nil || !desktopHtmlHeadFormIncrementHas(f.h, "length") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementUserOnsubmitFreshSecondLookup(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("page()")
	reads := 0
	f.p.AttributeItem = func(attributes any, name legacy.Text) (legacy.Text, error) {
		reads++
		if reads == 1 {
			return legacy.TextFromString("initial()"), f.step("item:onsubmit")
		}
		return legacy.TextFromString("fresh()"), f.step("item:onsubmit")
	}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.registered.String() != "fresh();" || reads != 2 {
		t.Fatal(f.registered, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementSecondLookupNullThrows(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("page()")
	reads := 0
	f.p.AttributeItem = func(attributes any, name legacy.Text) (legacy.Text, error) {
		reads++
		if reads == 1 {
			return legacy.Text{}, f.step("item:onsubmit")
		}
		return nil, f.step("item:onsubmit")
	}
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.h.failure) || reads != 2 || desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementSemicolonIsNotDuplicated(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("page()")
	f.attributes["onsubmit"] = legacy.TextFromString("user();")
	f.p.StringConcat = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.registered.String() != "user();" {
		t.Fatal(f.registered)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNoJSStillAllowsNonJavascript(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.supportsJS = false
	f.attributes["page-script"] = legacy.TextFromString("return x()")
	f.attributes["onsubmit"] = legacy.TextFromString("first()")
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.registered.String() != "first();" || desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit") == nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementSuppressedUserScriptStillRemoved(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.supportsJS = false
	f.attributes["page-script"] = legacy.TextFromString("normal()")
	f.attributes["onsubmit"] = legacy.TextFromString("JavaScript:bad()")
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.registered != nil || !desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") || desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit") == nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementSuppressedPageScriptHasNoLanguage(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.supportsJS = false
	f.legacyRendering = true
	f.attributes["page-script"] = legacy.TextFromString("JAVASCRIPT:page()")
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "language") != nil || desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit") != nil {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementJSGetterIsFreshForEachScript(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.attributes["page-script"] = legacy.TextFromString("javascript:page()")
	f.attributes["onsubmit"] = legacy.TextFromString("user()")
	calls := 0
	f.p.ClientSupportsJavaScript = func(page any) (bool, error) { calls++; return calls == 1, f.step("supports-js:" + page.(string)) }
	desktopHtmlFormAttrsIncrementRun(t, f)
	if calls != 2 || f.registered == nil || desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit") != nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementPageScriptAndLegacyFlagAreCached(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.legacyRendering = true
	f.attributes["page-script"] = legacy.TextFromString("original()")
	f.attributes["onsubmit"] = legacy.TextFromString("user()")
	base := f.p.RegisterOnSubmitStatement
	f.p.RegisterOnSubmitStatement = func(client, typ any, key, script legacy.Text) error {
		f.attributes["page-script"] = legacy.TextFromString("mutated()")
		f.legacyRendering = false
		return base(client, typ, key, script)
	}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "onsubmit").value.String() != "original()" || desktopHtmlFormAttrsIncrementLookupWrite(f, "language") == nil {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementRegistrationFailureKeepsUserAttribute(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFull()
	f.errorsAt["effect:register-onsubmit"] = f.h.failure
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.h.failure) || desktopHtmlFormAttrsIncrementRemoved(f, "onsubmit") || f.registered != nil {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementDefaultEmptySkipsLookup(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.p.FindControl = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.findReads != 0 {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementDefaultCapabilitiesMustBePositive(t *testing.T) {
	for _, property := range []string{"EcmaScriptVersion", "W3CDomVersion"} {
		for _, v := range []int32{0, -1} {
			f := desktopHtmlFormAttrsIncrementFixtureNew()
			f.major["W3CDomVersion"] = 1
			f.major[property] = v
			f.texts["DefaultButton"] = nil
			desktopHtmlFormAttrsIncrementRun(t, f)
			if desktopHtmlHeadFormIncrementHas(f.h, "form-text:DefaultButton") {
				t.Fatal(f.h.trace)
			}
		}
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementDefaultFoundUsesOriginalControl(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("save")
	f.p.NewCharArray = nil
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.defaultOwner != "button" || f.h.pageReads != 1 {
		t.Fatal(f.defaultOwner, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementDefaultFallbackUsesFreshPagesCachedRegistrationPage(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFull()
	desktopHtmlFormAttrsIncrementRun(t, f)
	if f.h.pageReads != 3 || !desktopHtmlHeadFormIncrementHas(f.h, "find:page3:body$save") || f.defaultOwner != "button" {
		t.Fatal(f.h.trace)
	}
	if desktopHtmlHeadFormIncrementHas(f.h, "client-script:page3") {
		t.Fatal("registration used fresh Page instead of cached Page")
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementDefaultGettersStayFresh(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFull()
	calls := 0
	base := f.p.Text
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		if property != "DefaultButton" {
			return base(control, property)
		}
		calls++
		ids := []string{"lengthOnly", "first", "contains:colon", "final$button"}
		return legacy.TextFromString(ids[calls-1]), f.step("form-text:DefaultButton")
	}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if calls != 4 || !desktopHtmlHeadFormIncrementHas(f.h, "find:control:first") || !desktopHtmlHeadFormIncrementHas(f.h, "find:page3:final$button") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementUnqualifiedDefaultHasNoPageLookup(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("missing")
	f.findValues = []any{nil}
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.invalidDefaultError) || f.findReads != 1 || f.h.pageReads != 2 || desktopHtmlHeadFormIncrementHas(f.h, "effect:ensure-id") {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementNullFreshPageSkipsSeparatorArray(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("a$b")
	f.findValues = []any{nil}
	reads := 0
	base := f.p.Host.Page
	f.p.Host.Page = func(control any) (any, error) {
		reads++
		if reads == 2 {
			return nil, f.step("page:2")
		}
		return base(control)
	}
	f.p.NewCharArray = nil
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.invalidDefaultError) {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementInvalidDefaultUsesIDAfterObjectAllocation(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("save")
	f.buttonInterface = false
	err := RenderLinkDesktopHtmlFormAttributes(f.p)
	if !errors.Is(err, f.invalidDefaultError) {
		t.Fatal(err)
	}
	tail := []string{"as-button", "new-objects", "text:ID", "effect:object:0", "error-resource", "throw-default"}
	desktopHtmlHeadFormIncrementTrace(t, &desktopHtmlHeadFormIncrementFixture{trace: f.h.trace[len(f.h.trace)-len(tail):]}, tail)
}
func TestLinkDesktopHtmlFormAttrsIncrementInvalidDefaultAdapterMustThrow(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.major["W3CDomVersion"] = 1
	f.texts["DefaultButton"] = legacy.TextFromString("save")
	f.buttonInterface = false
	f.p.ThrowInvalidDefaultButton = func(message legacy.Text) error { return nil }
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), ErrLinkDesktopAddUserRenderPending) {
		t.Fatal("nil exception accepted")
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementEnsureIDPrecedesBaseStateAndID(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.h.texts["ID"] = nil
	f.p.EnsureID = func(control any) error {
		if err := f.effect("effect:ensure-id"); err != nil {
			return err
		}
		f.h.texts["ID"] = legacy.TextFromString("assigned")
		return nil
	}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "id") == nil {
		t.Fatal(f.writes, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementMethodWriteFailureDoesNotRemoveMethod(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	f.errorsAt["effect:write:method"] = f.h.failure
	if !errors.Is(RenderLinkDesktopHtmlFormAttributes(f.p), f.h.failure) || desktopHtmlFormAttrsIncrementRemoved(f, "method") || !desktopHtmlFormAttrsIncrementRemoved(f, "name") {
		t.Fatal(f.h.trace)
	}
}

func desktopHtmlFormAttrsIncrementPrefixes(t *testing.T, makeFixture func() *desktopHtmlFormAttrsIncrementFixture) {
	t.Helper()
	baseline := makeFixture()
	desktopHtmlFormAttrsIncrementRun(t, baseline)
	type region struct {
		acquire, cleanup int
		tag              string
	}
	regions := []region{{tag: "keys", acquire: -1, cleanup: -1}, {tag: "invalid", acquire: -1, cleanup: -1}}
	for j := range regions {
		for i, s := range baseline.h.trace {
			if s == "enum:"+regions[j].tag {
				regions[j].acquire = i
			}
			if s == "as-disposable:"+regions[j].tag {
				regions[j].cleanup = i
			}
		}
	}
	for i := range baseline.h.trace {
		t.Run(strconv.Itoa(i)+"-"+baseline.h.trace[i], func(t *testing.T) {
			f := makeFixture()
			f.h.failOrdinal = i
			if err := RenderLinkDesktopHtmlFormAttributes(f.p); !errors.Is(err, f.h.failure) {
				t.Fatal(err)
			}
			want := append([]string{}, baseline.h.trace[:i+1]...)
			for _, r := range regions {
				if i > r.acquire && i < r.cleanup {
					want = append(want, "as-disposable:"+r.tag)
					if f.disposable[r.tag] {
						want = append(want, "effect:dispose:"+r.tag)
					}
				}
			}
			desktopHtmlHeadFormIncrementTrace(t, f.h, want)
			var effects []string
			for j, s := range want {
				if j != i && strings.HasPrefix(s, "effect:") {
					effects = append(effects, s)
				}
			}
			if !reflect.DeepEqual(f.h.effects, effects) {
				t.Fatal(f.h.effects, effects)
			}
		})
	}
}
func TestLinkDesktopHtmlFormAttrsIncrementEveryFailurePrefix(t *testing.T) {
	desktopHtmlFormAttrsIncrementPrefixes(t, desktopHtmlFormAttrsIncrementFull)
}
func TestLinkDesktopHtmlFormAttrsIncrementNoJSFailurePrefixes(t *testing.T) {
	desktopHtmlFormAttrsIncrementPrefixes(t, func() *desktopHtmlFormAttrsIncrementFixture {
		f := desktopHtmlFormAttrsIncrementFull()
		f.supportsJS = false
		return f
	})
}
func TestLinkDesktopHtmlFormAttrsIncrementMissingCallbacksRemainPending(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*desktopHtmlFormAttrsIncrementFixture)
	}{
		{"list", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.NewArrayList = nil }},
		{"keys", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.AttributeKeys = nil }},
		{"cast", func(f *desktopHtmlFormAttrsIncrementFixture) {
			f.keys = []any{legacy.TextFromString("a")}
			f.p.CastString = nil
		}},
		{"finally", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.AsDisposable = nil }},
		{"dispose", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.Dispose = nil }},
		{"legacy", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.EnableLegacyRendering = nil }},
		{"action", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.GetActionAttribute = nil }},
		{"encoded", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.WriteEncodedAttribute = nil }},
		{"string-length", func(f *desktopHtmlFormAttrsIncrementFixture) { f.major["W3CDomVersion"] = 1; f.p.StringLength = nil }},
		{"ensure-id", func(f *desktopHtmlFormAttrsIncrementFixture) { f.p.EnsureID = nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := desktopHtmlFormAttrsIncrementFixtureNew()
			c.configure(f)
			err := RenderLinkDesktopHtmlFormAttributes(f.p)
			if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
				t.Fatal(err)
			}
		})
	}
}
