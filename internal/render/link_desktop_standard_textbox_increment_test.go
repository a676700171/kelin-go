package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopStandardTextBoxIncrementFixture struct {
	p                                                                   LinkDesktopStandardTextBoxRenderSteps
	trace                                                               []string
	failure                                                             error
	failOrdinal                                                         int
	ints                                                                map[string]int32
	booleans                                                            map[string]bool
	texts, attributes                                                   map[string]legacy.Text
	added                                                               map[int32]legacy.Text
	named                                                               map[string]legacy.Text
	options                                                             map[string]any
	id, capability, enumName                                            legacy.Text
	pageNull, contextNull, javascript, formPresent                      bool
	pages, contexts, attributeReads, references, registrations, encodes int
	removed                                                             []string
}

func desktopStandardTextBoxIncrementFixtureNew() *desktopStandardTextBoxIncrementFixture {
	f := &desktopStandardTextBoxIncrementFixture{
		failure: errors.New("textbox increment failure"), failOrdinal: -1, ints: map[string]int32{},
		booleans:   map[string]bool{"Enabled": true, "IsEnabled": true, "Wrap": true},
		texts:      map[string]legacy.Text{"Text": legacy.TextFromString("hello"), "ValidationGroup": legacy.TextFromString("group")},
		attributes: map[string]legacy.Text{}, added: map[int32]legacy.Text{}, named: map[string]legacy.Text{}, options: map[string]any{},
		id: legacy.TextFromString("tb_title"), capability: legacy.TextFromString("true"), enumName: legacy.TextFromString("DisplayName"), javascript: true, formPresent: true,
	}
	f.p = LinkDesktopStandardTextBoxRenderSteps{
		Control: "control", Writer: "writer",
		Page: func(control any) (any, error) {
			if control != "control" {
				panic("textbox control identity")
			}
			f.pages++
			err := f.step("page")
			if f.pageNull {
				return nil, err
			}
			return "page" + strconv.Itoa(f.pages), err
		},
		VerifyRenderingInServerForm: func(page, control any) error { return f.step("verify:" + page.(string)) },
		UniqueID:                    func(control any) (legacy.Text, error) { return f.id, f.step("unique") },
		Int32:                       func(control any, property string) (int32, error) { return f.ints[property], f.step("int:" + property) },
		Boolean: func(control any, property string) (bool, error) {
			return f.booleans[property], f.step("bool:" + property)
		},
		Text: func(control any, property string) (legacy.Text, error) {
			return f.texts[property], f.step("text:" + property)
		},
		InvariantInfo: func() (any, error) { return "invariant", f.step("invariant") },
		Int32ToString: func(value int32, provider any) (legacy.Text, error) {
			if provider != "invariant" {
				panic("provider identity")
			}
			return legacy.TextFromString(strconv.Itoa(int(value))), f.step("int-string:" + strconv.Itoa(int(value)))
		},
		StringLength: func(text legacy.Text) (int32, error) {
			if err := f.step("length"); err != nil {
				return 0, err
			}
			if text == nil {
				return 0, f.failure
			}
			return int32(len(text)), nil
		},
		StringEqual: func(left, right legacy.Text) (bool, error) {
			return (left == nil) == (right == nil) && reflect.DeepEqual(left, right), f.step("equal")
		},
		StringConcat: func(left, right legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, left...), right...), f.step("concat")
		},
		StartsWith: func(value, prefix legacy.Text, comparison int32) (bool, error) {
			if comparison != 4 {
				panic("ordinal comparison")
			}
			if err := f.step("starts:" + prefix.String()); err != nil {
				return false, err
			}
			if value == nil {
				return false, f.failure
			}
			return len(value) >= len(prefix) && reflect.DeepEqual(value[:len(prefix)], prefix), nil
		},
		StringInsert: func(value legacy.Text, index int32, insertion legacy.Text) (legacy.Text, error) {
			if err := f.step("insert:" + strconv.Itoa(int(index))); err != nil {
				return nil, err
			}
			if value == nil || index < 0 || int(index) > len(value) {
				return nil, f.failure
			}
			result := append(append(legacy.Text{}, value[:index]...), insertion...)
			return append(result, value[index:]...), nil
		},
		Context: func(control any) (any, error) {
			f.contexts++
			err := f.step("context")
			if f.contextNull {
				return nil, err
			}
			return "context" + strconv.Itoa(f.contexts), err
		},
		Request: func(context any) (any, error) {
			return "request:" + context.(string), f.step("request:" + context.(string))
		},
		Browser: func(request any) (any, error) { return "browser", f.step("browser") },
		CapabilityItem: func(browser any, key legacy.Text) (legacy.Text, error) {
			if browser != "browser" || key.String() != "supportsVCard" {
				panic("capability identity")
			}
			return f.capability, f.step("capability")
		},
		AutoCompleteTypeObject: func() (any, error) { return "AutoCompleteType", f.step("type-handle") },
		BoxAutoCompleteType:    func(value int32) (any, error) { return value, f.step("box:" + strconv.Itoa(int(value))) },
		EnumFormat: func(typeObject, boxed any, format legacy.Text) (legacy.Text, error) {
			if typeObject != "AutoCompleteType" || format.String() != "G" {
				panic("enum identity")
			}
			return f.enumName, f.step("enum-format")
		},
		ClientSupportsJavaScript: func(page any) (bool, error) { return f.javascript, f.step("javascript:" + page.(string)) },
		Attributes: func(control any) (any, error) {
			f.attributeReads++
			return "attrs" + strconv.Itoa(f.attributeReads), f.step("attributes")
		},
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			return f.attributes[key.String()], f.step("attribute:" + attributes.(string) + ":" + key.String())
		},
		RemoveAttribute: func(attributes any, key legacy.Text) error {
			if err := f.step("remove:" + attributes.(string) + ":" + key.String()); err != nil {
				return err
			}
			f.removed = append(f.removed, key.String())
			delete(f.attributes, key.String())
			return nil
		},
		EnsureEndWithSemiColon: func(text legacy.Text) (legacy.Text, error) {
			if err := f.step("semicolon"); err != nil {
				return nil, err
			}
			if len(text) == 0 {
				return legacy.Text{}, nil
			}
			return append(append(legacy.Text{}, text...), ';'), nil
		},
		NewPostBackOptions: func(control any, argument legacy.Text) (any, error) {
			if control != "control" || argument == nil || len(argument) != 0 {
				panic("textbox options constructor")
			}
			return "options", f.step("new-options")
		},
		SetOptionBoolean: func(options any, property string, value bool) error {
			if options != "options" || !value {
				panic("options bool identity")
			}
			if err := f.step("set-bool:" + property); err != nil {
				return err
			}
			f.options[property] = value
			return nil
		},
		SetOptionText: func(options any, property string, value legacy.Text) error {
			if options != "options" {
				panic("options text identity")
			}
			if err := f.step("set-text:" + property); err != nil {
				return err
			}
			f.options[property] = value
			return nil
		},
		Form: func(page any) (any, error) {
			err := f.step("form:" + page.(string))
			if !f.formPresent {
				return nil, err
			}
			return "form", err
		},
		ClientScript: func(page any) (any, error) { return "client:" + page.(string), f.step("client:" + page.(string)) },
		GetPostBackEventReference: func(client, options any, register bool) (legacy.Text, error) {
			if options != "options" || !register {
				panic("textbox true reference")
			}
			if err := f.step("get-reference:" + client.(string)); err != nil {
				return nil, err
			}
			f.references++
			return legacy.TextFromString("postback;"), nil
		},
		RegisterForEventValidation: func(client any, id, argument legacy.Text) error {
			if argument == nil || len(argument) != 0 {
				panic("textbox empty registration")
			}
			if err := f.step("register:" + client.(string) + ":" + id.String()); err != nil {
				return err
			}
			f.registrations++
			return nil
		},
		MergeScript: func(first, second legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, first...), second...), f.step("merge")
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text) error {
			if err := f.step("named-default:" + name.String()); err != nil {
				return err
			}
			f.named[name.String()] = value
			return nil
		},
		BaseAddAttributesToRender: func(control, writer any) error { return f.step("base") },
		RenderBeginTag:            func(control, writer any) error { return f.step("begin") },
		RenderEndTag:              func(control, writer any) error { return f.step("end") },
	}
	f.p.Output = LinkDesktopStandardControlWriterSteps{
		AddAttribute: func(writer any, attribute int32, value legacy.Text) error {
			if writer != "writer" {
				panic("textbox writer identity")
			}
			if err := f.step("add:" + strconv.Itoa(int(attribute)) + ":" + value.String()); err != nil {
				return err
			}
			f.added[attribute] = value
			return nil
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			if encode {
				panic("language overload")
			}
			if err := f.step("named-false:" + name.String()); err != nil {
				return err
			}
			f.named[name.String()] = value
			return nil
		},
		HtmlEncode: func(text legacy.Text, writer any) error {
			if err := f.step("html-encode"); err != nil {
				return err
			}
			f.encodes++
			return nil
		},
	}
	return f
}

func (f *desktopStandardTextBoxIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}

func TestLinkDesktopTextBoxAttributesDefaultSingleLineExactOrderIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"page", "verify:page1", "unique", "add:20:tb_title", "int:TextMode", "add:35:text", "int:AutoCompleteType", "text:Text", "length", "add:37:hello", "int:MaxLength", "int:Columns", "bool:ReadOnly", "bool:AutoPostBack", "client:page1", "unique", "register:client:page1:tb_title", "bool:Enabled", "bool:IsEnabled", "base"}) || f.pages != 1 || f.registrations != 1 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesNullEmptyNameDistinctIncrement(t *testing.T) {
	for _, id := range []legacy.Text{nil, {}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.id = id
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
			t.Fatal(err, f.trace)
		}
		_, exists := f.added[20]
		if exists != (id != nil) || f.registrations != 1 {
			t.Fatal(id, f.added, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxAttributesFreshRegistrationIDAfterNameIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	reads := 0
	f.p.UniqueID = func(control any) (legacy.Text, error) {
		reads++
		return legacy.TextFromString("id" + strconv.Itoa(reads)), f.step("unique")
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[20].String() != "id1" || f.trace[len(f.trace)-4] != "register:client:page1:id2" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAttributesCachedPageIdentitySurvivesMutationIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	original := f.p.VerifyRenderingInServerForm
	f.p.VerifyRenderingInServerForm = func(page, control any) error { f.pageNull = true; return original(page, control) }
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.pages != 1 || f.registrations != 1 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesNullPageSkipsVerificationAndRegisterIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.pageNull = true
	f.p.VerifyRenderingInServerForm = nil
	f.p.ClientScript = nil
	f.p.RegisterForEventValidation = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.registrations != 0 || f.pages != 1 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesEmptyValueOmittedAndRawUTF16PreservedIncrement(t *testing.T) {
	for _, text := range []legacy.Text{{}, {'<', '&', 0xd800}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.texts["Text"] = text
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
			t.Fatal(err, f.trace)
		}
		value, exists := f.added[37]
		if exists != (len(text) > 0) || exists && !reflect.DeepEqual(value, text) || f.encodes != 0 {
			t.Fatal(text, f.added, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxAttributesNullTextReachesLengthFailureIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.texts["Text"] = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != f.failure || f.trace[len(f.trace)-1] != "length" || f.registrations != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesPasswordNeverReadsTextOrAutocompleteIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 2
	f.p.Text = nil
	f.p.StringLength = nil
	f.p.Context = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[35].String() != "password" {
		t.Fatal(err, f.trace, f.added)
	}
	if _, exists := f.added[37]; exists {
		t.Fatal(f.added)
	}
}

func TestLinkDesktopTextBoxAttributesUnknownModeStillMaxlengthAndSizeIncrement(t *testing.T) {
	for _, mode := range []int32{-1, 3, 99} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["TextMode"] = mode
		f.ints["MaxLength"] = 17
		f.ints["Columns"] = 8
		f.p.Text = nil
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[18].String() != "17" || f.added[29].String() != "8" {
			t.Fatal(mode, err, f.trace, f.added)
		}
		if _, exists := f.added[35]; exists {
			t.Fatal(f.added)
		}
	}
}

func TestLinkDesktopTextBoxAttributesInvariantNumberOrderIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["MaxLength"] = 17
	f.ints["Columns"] = 8
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace[10:18], []string{"int:MaxLength", "invariant", "int-string:17", "add:18:17", "int:Columns", "invariant", "int-string:8", "add:29:8"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesMultilineModernDefaultsOnlyZeroIncrement(t *testing.T) {
	for _, entry := range []struct {
		rows, cols         int32
		wantRows, wantCols string
	}{{0, 0, "2", "20"}, {-1, -1, "", ""}, {3, 4, "3", "4"}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["TextMode"] = 1
		f.ints["Rows"], f.ints["Columns"] = entry.rows, entry.cols
		f.p.Text = nil
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[25].String() != entry.wantRows || f.added[11].String() != entry.wantCols {
			t.Fatal(entry, err, f.trace, f.added)
		}
	}
}

func TestLinkDesktopTextBoxAttributesMultilineLegacyZeroNoDefaultsIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	f.booleans["EnableLegacyRendering"] = true
	f.p.InvariantInfo = nil
	f.p.Int32ToString = nil
	f.p.Text = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
	if _, exists := f.added[25]; exists {
		t.Fatal(f.added)
	}
	if _, exists := f.added[11]; exists {
		t.Fatal(f.added)
	}
}

func TestLinkDesktopTextBoxAttributesMultilineWrapAndNoMaxlengthIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	f.booleans["Wrap"] = false
	original := f.p.Int32
	f.p.Int32 = func(control any, property string) (int32, error) {
		if property == "MaxLength" {
			t.Fatal("multiline maxlength read")
		}
		return original(control, property)
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[39].String() != "off" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAttributesReadonlyAndDisabledStillAutoScriptIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["ReadOnly"], f.booleans["AutoPostBack"] = true, true
	f.booleans["IsEnabled"] = false
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.references != 1 || f.registrations != 0 || f.added[24].String() != "readonly" || f.added[13].String() != "disabled" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAttributesEnabledFalseSkipsIsEnabledIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["Enabled"] = false
	original := f.p.Boolean
	f.p.Boolean = func(control any, property string) (bool, error) {
		if property == "IsEnabled" {
			t.Fatal("IsEnabled must short circuit")
		}
		return original(control, property)
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesAutoWithoutJavaScriptStillRegistersIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	f.javascript = false
	f.p.NewPostBackOptions = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.references != 0 || f.registrations != 1 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesAutoPostbackUsesCachedPageExactOrderIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"], f.booleans["CausesValidation"], f.booleans["HasAttributes"], f.booleans["EnableLegacyRendering"] = true, true, true, true
	f.attributes["onchange"] = legacy.TextFromString("changed()")
	f.attributes["onkeypress"] = legacy.TextFromString("keyRaw()")
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.pages != 1 || f.references != 1 || f.registrations != 0 || !reflect.DeepEqual(f.removed, []string{"onchange", "onkeypress"}) {
		t.Fatal(err, f.trace, f.options)
	}
	if !reflect.DeepEqual(f.trace[13:43], []string{"bool:AutoPostBack", "javascript:page1", "bool:HasAttributes", "attributes", "attribute:attrs1:onchange", "semicolon", "attributes", "remove:attrs2:onchange", "new-options", "bool:CausesValidation", "set-bool:PerformValidation", "text:ValidationGroup", "set-text:ValidationGroup", "form:page1", "set-bool:AutoPostBack", "client:page1", "get-reference:client:page1", "merge", "add:22:changed();postback;", "bool:HasAttributes", "attributes", "attribute:attrs3:onkeypress", "concat", "attributes", "remove:attrs4:onkeypress", "named-default:onkeypress", "bool:EnableLegacyRendering", "named-false:language", "bool:Enabled", "bool:IsEnabled"}) {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesOnkeypressRawConcatWithoutSemicolonIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"], f.booleans["HasAttributes"] = true, true
	raw := legacy.Text{0xd800, '&'}
	f.attributes["onkeypress"] = raw
	f.p.EnsureEndWithSemiColon = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
	want := append(legacy.TextFromString("if (WebForm_TextBoxKeyHandler(event) == false) return false;"), raw...)
	if !reflect.DeepEqual(f.named["onkeypress"], want) {
		t.Fatal(f.named)
	}
}

func TestLinkDesktopTextBoxAttributesMultilineAutoSkipsKeypressOnlyIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"] = 1
	f.booleans["AutoPostBack"], f.booleans["EnableLegacyRendering"] = true, true
	f.p.AddNamedAttribute = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.references != 1 || f.named["language"].String() != "javascript" {
		t.Fatal(err, f.trace, f.named)
	}
	if _, exists := f.named["onkeypress"]; exists {
		t.Fatal(f.named)
	}
}

func TestLinkDesktopTextBoxAttributesAutoNoFormOrValidationSkipsSettersIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	f.formPresent = false
	f.p.SetOptionBoolean = nil
	f.p.SetOptionText = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || len(f.options) != 0 {
		t.Fatal(err, f.trace, f.options)
	}
}

func TestLinkDesktopTextBoxAutocompleteNoneSkipsContextIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.Context = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.contexts != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAutocompleteNullContextStopsAfterFirstReadIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["AutoCompleteType"] = 5
	f.contextNull = true
	f.p.Request = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.contexts != 1 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAutocompleteSupportFlagExactCaseAndNullIncrement(t *testing.T) {
	for _, capability := range []legacy.Text{nil, {}, legacy.TextFromString("True"), legacy.TextFromString("false")} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["AutoCompleteType"] = 5
		f.capability = capability
		f.p.AutoCompleteTypeObject = nil
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.contexts != 2 {
			t.Fatal(capability, err, f.trace)
		}
		if _, exists := f.added[53]; exists {
			t.Fatal(f.added)
		}
	}
}

func TestLinkDesktopTextBoxAutocompleteSpecialFourBranchesIncrement(t *testing.T) {
	for _, entry := range []struct {
		value, attr int32
		literal     string
		reads       int
	}{{1, 41, "off", 2}, {31, 53, "search", 3}, {10, 53, "HomeCountry", 4}, {24, 53, "BusinessCountry", 5}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["AutoCompleteType"] = entry.value
		f.p.AutoCompleteTypeObject = nil
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[entry.attr].String() != entry.literal || f.contexts != 2 {
			t.Fatal(entry, err, f.trace, f.added)
		}
		reads := 0
		for _, stage := range f.trace {
			if stage == "int:AutoCompleteType" {
				reads++
			}
		}
		if reads != entry.reads {
			t.Fatal(entry, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxAutocompleteFreshComparisonsCanChangeEnumIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	values := []int32{2, 2, 31}
	reads := 0
	original := f.p.Int32
	f.p.Int32 = func(control any, property string) (int32, error) {
		if property == "AutoCompleteType" {
			value := values[reads]
			reads++
			return value, f.step("int:" + property)
		}
		return original(control, property)
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || reads != 3 || f.added[53].String() != "search" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAutocompleteFormattedPrefixAndInsertionIncrement(t *testing.T) {
	for _, entry := range []struct {
		name, want string
		value      int32
	}{{"BusinessPhone", "vCard.Business.Phone", 26}, {"HomePhone", "vCard.Home.Phone", 12}, {"Homepage", "vCard.Home.page", 16}, {"DisplayName", "vCard.DisplayName", 5}, {"999", "vCard.999", 999}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["AutoCompleteType"] = entry.value
		f.enumName = legacy.TextFromString(entry.name)
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[53].String() != entry.want {
			t.Fatal(entry, err, f.trace, f.added)
		}
	}
}

func TestLinkDesktopTextBoxAutocompleteTypeBeforeFinalFreshEnumGetterIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["AutoCompleteType"] = 5
	f.p.AutoCompleteTypeObject = func() (any, error) {
		f.ints["AutoCompleteType"] = 26
		f.enumName = legacy.TextFromString("BusinessPhone")
		return "AutoCompleteType", f.step("type-handle")
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[53].String() != "vCard.Business.Phone" {
		t.Fatal(err, f.trace)
	}
	at := -1
	for index, stage := range f.trace {
		if stage == "type-handle" {
			at = index
		}
	}
	if at < 0 || !reflect.DeepEqual(f.trace[at:at+4], []string{"type-handle", "int:AutoCompleteType", "box:26", "enum-format"}) {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopTextBoxAutocompleteFreshContextNullReachesRequestIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["AutoCompleteType"] = 5
	reads := 0
	f.p.Context = func(control any) (any, error) {
		reads++
		if reads == 1 {
			return "context-first", f.step("context")
		}
		return nil, f.step("context")
	}
	f.p.Request = func(context any) (any, error) {
		if context != nil {
			t.Fatal(context)
		}
		f.step("request-null")
		return nil, f.failure
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != f.failure || reads != 2 || f.trace[len(f.trace)-1] != "request-null" {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxAutocompleteUTF16ConcatFallbackIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["AutoCompleteType"] = 5
	f.enumName = legacy.Text{0xd800, '&'}
	f.p.StringConcat = nil
	f.p.StringEqual = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || !reflect.DeepEqual(f.added[53], append(legacy.TextFromString("vCard."), f.enumName...)) {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAttributesAllAutoSideEffectFailurePrefixesIncrement(t *testing.T) {
	setup := func() *desktopStandardTextBoxIncrementFixture {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.booleans["AutoPostBack"], f.booleans["HasAttributes"], f.booleans["CausesValidation"], f.booleans["EnableLegacyRendering"] = true, true, true, true
		f.attributes["onchange"] = legacy.TextFromString("changed()")
		f.attributes["onkeypress"] = legacy.TextFromString("keyRaw()")
		return f
	}
	baseline := setup()
	if err := AddLinkDesktopTextBoxAttributes(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := setup()
		f.failOrdinal = ordinal
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, err, f.trace)
		}
		var wantRemoved []string
		referenceCount := 0
		for _, stage := range baseline.trace[:ordinal] {
			switch stage {
			case "remove:attrs2:onchange":
				wantRemoved = append(wantRemoved, "onchange")
			case "remove:attrs4:onkeypress":
				wantRemoved = append(wantRemoved, "onkeypress")
			case "get-reference:client:page1":
				referenceCount++
			}
		}
		if !reflect.DeepEqual(f.removed, wantRemoved) || f.references != referenceCount {
			t.Fatal(ordinal, f.removed, wantRemoved, f.references)
		}
	}
}

func TestLinkDesktopTextBoxAttributesAllAutocompleteFailurePrefixesIncrement(t *testing.T) {
	setup := func() *desktopStandardTextBoxIncrementFixture {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["AutoCompleteType"] = 26
		f.enumName = legacy.TextFromString("BusinessPhone")
		return f
	}
	baseline := setup()
	if err := AddLinkDesktopTextBoxAttributes(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := setup()
		f.failOrdinal = ordinal
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, err, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxRenderModeBranchesIncrement(t *testing.T) {
	for _, mode := range []int32{0, 1, 2, 99} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["TextMode"] = mode
		if err := RenderLinkDesktopTextBox(f.p); err != nil || f.encodes != map[bool]int{true: 1, false: 0}[mode == 1] {
			t.Fatal(mode, err, f.trace)
		}
		want := []string{"begin", "int:TextMode", "end"}
		if mode == 1 {
			want = []string{"begin", "int:TextMode", "text:Text", "html-encode", "end"}
		}
		if !reflect.DeepEqual(f.trace, want) {
			t.Fatal(mode, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxRenderBeginTagMutatesModeBeforeFreshReadIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.p.RenderBeginTag = func(control, writer any) error {
		if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil {
			return err
		}
		f.ints["TextMode"] = 1
		return f.step("begin-finished")
	}
	if err := RenderLinkDesktopTextBox(f.p); err != nil || f.encodes != 1 || !reflect.DeepEqual(f.trace[len(f.trace)-5:], []string{"begin-finished", "int:TextMode", "text:Text", "html-encode", "end"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopTextBoxRenderRawUTF16AndNullEncoderArgumentsIncrement(t *testing.T) {
	for _, text := range []legacy.Text{nil, {}, {'<', '&', 0xd800}} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["TextMode"] = 1
		f.texts["Text"] = text
		f.p.Output.HtmlEncode = func(actual legacy.Text, writer any) error {
			if !reflect.DeepEqual(actual, text) || writer != "writer" {
				t.Fatal(actual, writer)
			}
			return f.step("encoder")
		}
		if err := RenderLinkDesktopTextBox(f.p); err != nil {
			t.Fatal(err, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxRenderFailureKeepsPrefixAndSkipsEndTagIncrement(t *testing.T) {
	baseline := desktopStandardTextBoxIncrementFixtureNew()
	baseline.ints["TextMode"] = 1
	if err := RenderLinkDesktopTextBox(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := desktopStandardTextBoxIncrementFixtureNew()
		f.ints["TextMode"] = 1
		f.failOrdinal = ordinal
		if err := RenderLinkDesktopTextBox(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, err, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxAttributesMissingAdaptersRemainPendingIncrement(t *testing.T) {
	for _, clear := range []func(*LinkDesktopStandardTextBoxRenderSteps){func(p *LinkDesktopStandardTextBoxRenderSteps) { p.Page = nil }, func(p *LinkDesktopStandardTextBoxRenderSteps) { p.UniqueID = nil }, func(p *LinkDesktopStandardTextBoxRenderSteps) { p.Int32 = nil }, func(p *LinkDesktopStandardTextBoxRenderSteps) { p.StringLength = nil }, func(p *LinkDesktopStandardTextBoxRenderSteps) { p.RegisterForEventValidation = nil }, func(p *LinkDesktopStandardTextBoxRenderSteps) { p.BaseAddAttributesToRender = nil }} {
		f := desktopStandardTextBoxIncrementFixtureNew()
		clear(&f.p)
		if err := AddLinkDesktopTextBoxAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err, f.trace)
		}
	}
}

func TestLinkDesktopTextBoxAttributesModeRemainsCachedDuringAutoMutationIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	original := f.p.NewPostBackOptions
	f.p.NewPostBackOptions = func(control any, argument legacy.Text) (any, error) {
		f.ints["TextMode"] = 1
		return original(control, argument)
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || len(f.named["onkeypress"]) == 0 {
		t.Fatal(err, f.trace, f.named)
	}
	reads := 0
	for _, stage := range f.trace {
		if stage == "int:TextMode" {
			reads++
		}
	}
	if reads != 1 {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopTextBoxAttributesInvariantProviderDoesNotRereadCachedDimensionsIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["TextMode"], f.ints["Rows"], f.ints["Columns"] = 1, 3, 4
	f.p.InvariantInfo = func() (any, error) {
		f.ints["Rows"], f.ints["Columns"] = 99, 88
		return "invariant", f.step("invariant")
	}
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != nil || f.added[25].String() != "3" || f.added[11].String() != "4" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopTextBoxAutocompleteNullFormattedNameReachesOriginalStartsWithFailureIncrement(t *testing.T) {
	f := desktopStandardTextBoxIncrementFixtureNew()
	f.ints["AutoCompleteType"] = 5
	f.enumName = nil
	if err := AddLinkDesktopTextBoxAttributes(f.p); err != f.failure || f.trace[len(f.trace)-1] != "starts:Business" {
		t.Fatal(err, f.trace)
	}
}
