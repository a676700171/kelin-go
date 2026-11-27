package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopStandardListIncrementItem struct {
	enabled, selected, attributes bool
	text                          legacy.Text
	values                        int
}
type desktopStandardListIncrementFixture struct {
	p                     LinkDesktopStandardListRenderSteps
	trace                 []string
	failure               error
	failOrdinal           int
	pages, attributeReads int
	booleans              map[string]bool
	id, change            legacy.Text
	items                 []*desktopStandardListIncrementItem
	options               map[string]any
	registered            []legacy.Text
	output                legacy.Text
	removed               bool
}

func desktopStandardListIncrementFixtureNew() *desktopStandardListIncrementFixture {
	f := &desktopStandardListIncrementFixture{failure: errors.New("standard control increment failure"), failOrdinal: -1, id: legacy.TextFromString("ddl_type"), booleans: map[string]bool{"Enabled": true, "IsEnabled": true}, options: map[string]any{}, items: []*desktopStandardListIncrementItem{{enabled: true, text: legacy.TextFromString("label")}}}
	f.p = LinkDesktopStandardListRenderSteps{
		Control: "control", Writer: "writer",
		Page: func(control any) (any, error) {
			if control != "control" {
				desktopStandardListIncrementPanic("control")
			}
			f.pages++
			return "page" + strconv.Itoa(f.pages), f.step("page")
		},
		VerifyRenderingInServerForm: func(page, control any) error { return f.step("verify:" + page.(string)) },
		UniqueID:                    func(control any) (legacy.Text, error) { return f.id, f.step("unique") },
		Boolean: func(control any, property string) (bool, error) {
			return f.booleans[property], f.step("bool:" + property)
		},
		Text: func(control any, property string) (legacy.Text, error) {
			return legacy.TextFromString("group"), f.step("text:" + property)
		},
		ClientSupportsJavaScript: func(page any) (bool, error) { return true, f.step("javascript:" + page.(string)) },
		Form:                     func(page any) (any, error) { return "form", f.step("form:" + page.(string)) },
		ClientScript:             func(page any) (any, error) { return "client:" + page.(string), f.step("client:" + page.(string)) },
		Attributes: func(control any) (any, error) {
			f.attributeReads++
			return "attrs" + strconv.Itoa(f.attributeReads), f.step("attributes")
		},
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			return f.change, f.step("attribute:" + attributes.(string) + ":" + key.String())
		},
		RemoveAttribute: func(attributes any, key legacy.Text) error {
			if err := f.step("remove:" + attributes.(string) + ":" + key.String()); err != nil {
				return err
			}
			f.removed = true
			return nil
		},
		EnsureEndWithSemiColon: func(text legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, text...), ';'), f.step("semicolon")
		},
		MergeScript: func(first, second legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, first...), second...), f.step("merge")
		},
		NewPostBackOptions: func(control any, argument legacy.Text) (any, error) {
			if control != "control" || argument == nil || len(argument) != 0 {
				desktopStandardListIncrementPanic("options arguments")
			}
			return "options", f.step("new-options")
		},
		SetOptionBoolean: func(options any, property string, value bool) error {
			if options != "options" || !value {
				desktopStandardListIncrementPanic("options boolean")
			}
			if err := f.step("option-bool:" + property); err != nil {
				return err
			}
			f.options[property] = value
			return nil
		},
		SetOptionText: func(options any, property string, value legacy.Text) error {
			if options != "options" {
				desktopStandardListIncrementPanic("options identity")
			}
			if err := f.step("option-text:" + property); err != nil {
				return err
			}
			f.options[property] = value
			return nil
		},
		GetPostBackEventReference: func(client, options any, register bool) (legacy.Text, error) {
			if options != "options" || !register {
				desktopStandardListIncrementPanic("postback identity")
			}
			return legacy.TextFromString("postback;"), f.step("get-postback:" + client.(string))
		},
		BaseAddAttributesToRender: func(control, writer any) error { return f.step("base-attributes") },
		Items:                     func(control any) (any, error) { return "items", f.step("items") },
		Count: func(items any) (int32, error) {
			if items != "items" {
				desktopStandardListIncrementPanic("items identity")
			}
			return int32(len(f.items)), f.step("count")
		},
		Item: func(items any, index int32) (any, error) {
			if err := f.step("item:" + strconv.Itoa(int(index))); err != nil {
				return nil, err
			}
			if int(index) >= len(f.items) {
				return nil, f.failure
			}
			return f.items[index], nil
		},
		ItemBoolean: func(item any, property string) (bool, error) {
			i := item.(*desktopStandardListIncrementItem)
			values := map[string]bool{"Enabled": i.enabled, "Selected": i.selected, "HasAttributes": i.attributes}
			return values[property], f.step("item-bool:" + property)
		},
		ItemValue: func(item any) (legacy.Text, error) {
			i := item.(*desktopStandardListIncrementItem)
			i.values++
			return legacy.TextFromString("value" + strconv.Itoa(i.values)), f.step("value:" + strconv.Itoa(i.values))
		},
		ItemText: func(item any) (legacy.Text, error) {
			return item.(*desktopStandardListIncrementItem).text, f.step("item-text")
		},
		ItemAttributes:       func(item any) (any, error) { return "item-attributes", f.step("item-attributes") },
		RenderItemAttributes: func(attributes, writer any) error { return f.step("render-item-attributes") },
		VerifyMultiSelect:    func(control any) error { return f.step("verify-multiple") },
		RegisterForEventValidation: func(client any, id, value legacy.Text) error {
			if !reflect.DeepEqual(id, f.id) {
				desktopStandardListIncrementPanic("unique id")
			}
			if err := f.step("register:" + client.(string) + ":" + value.String()); err != nil {
				return err
			}
			f.registered = append(f.registered, value)
			return nil
		},
	}
	f.p.Output = LinkDesktopStandardControlWriterSteps{
		AddAttribute: func(writer any, attribute int32, value legacy.Text) error {
			return f.step("add:" + strconv.Itoa(int(attribute)) + ":" + value.String())
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			if encode {
				desktopStandardListIncrementPanic("named encoding")
			}
			return f.step("add-named:" + name.String() + ":" + value.String())
		},
		WriteBeginTag: func(writer any, tag legacy.Text) error { return f.write("begin:"+tag.String(), "<"+tag.String()) },
		WriteAttribute: func(writer any, name, value legacy.Text) error {
			return f.write("write-attribute:"+name.String(), " "+name.String()+"=\""+value.String()+"\"")
		},
		WriteEncodedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			if !encode {
				desktopStandardListIncrementPanic("attribute encoding")
			}
			return f.write("write-encoded:"+value.String(), " "+name.String()+"=\""+value.String()+"\"")
		},
		WriteChar: func(writer any, value uint16) error {
			if value != '>' {
				desktopStandardListIncrementPanic("write char")
			}
			return f.write("char", ">")
		},
		HtmlEncode:  func(text legacy.Text, writer any) error { return f.write("html-encode", "[fixture-encoded]") },
		WriteEndTag: func(writer any, tag legacy.Text) error { return f.write("end:"+tag.String(), "</"+tag.String()+">") },
		WriteLine:   func(writer any) error { return f.write("line", "\r\n") },
	}
	return f
}

func desktopStandardListIncrementPanic(stage string) {
	panic("standard list fixture identity: " + stage)
}
func (f *desktopStandardListIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}
func (f *desktopStandardListIncrementFixture) write(stage, value string) error {
	if err := f.step(stage); err != nil {
		return err
	}
	f.output = append(f.output, legacy.TextFromString(value)...)
	return nil
}

func TestLinkDesktopDropDownNameBeforeListAttributesIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	if err := AddLinkDesktopDropDownListAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"unique", "add:20:ddl_type", "page", "page", "verify:page2", "bool:IsMultiSelectInternal", "bool:AutoPostBack", "bool:Enabled", "bool:IsEnabled", "base-attributes"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopDropDownNullAndEmptyNameDistinctIncrement(t *testing.T) {
	for _, id := range []legacy.Text{nil, {}} {
		f := desktopStandardListIncrementFixtureNew()
		f.id = id
		if err := AddLinkDesktopDropDownListAttributes(f.p); err != nil {
			t.Fatal(err)
		}
		added := f.trace[1] == "add:20:"
		if added != (id != nil) {
			t.Fatal(id, f.trace)
		}
	}
}

func TestLinkDesktopListAttributesNullPageSkipsVerificationIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.p.Page = func(control any) (any, error) { return nil, f.step("page-null") }
	f.p.VerifyRenderingInServerForm = nil
	if err := AddLinkDesktopListControlAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"page-null", "bool:IsMultiSelectInternal", "bool:AutoPostBack", "bool:Enabled", "bool:IsEnabled", "base-attributes"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListAttributesMultipleAndInheritedDisabledIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.booleans["IsMultiSelectInternal"] = true
	f.booleans["IsEnabled"] = false
	if err := AddLinkDesktopListControlAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"page", "page", "verify:page2", "bool:IsMultiSelectInternal", "add:19:multiple", "bool:AutoPostBack", "bool:Enabled", "bool:IsEnabled", "add:13:disabled", "base-attributes"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListAttributesDisabledSkipsIsEnabledIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.booleans["Enabled"] = false
	if err := AddLinkDesktopListControlAttributes(f.p); err != nil || f.trace[len(f.trace)-2] != "bool:Enabled" {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListAttributesAutoPostbackExactOrderIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	for _, key := range []string{"AutoPostBack", "HasAttributes", "CausesValidation", "EnableLegacyRendering"} {
		f.booleans[key] = true
	}
	f.change = legacy.TextFromString("custom()")
	if err := AddLinkDesktopDropDownListAttributes(f.p); err != nil || !f.removed || !reflect.DeepEqual(f.trace, []string{"unique", "add:20:ddl_type", "page", "page", "verify:page2", "bool:IsMultiSelectInternal", "bool:AutoPostBack", "page", "page", "javascript:page4", "bool:HasAttributes", "attributes", "attribute:attrs1:onchange", "semicolon", "attributes", "remove:attrs2:onchange", "new-options", "bool:CausesValidation", "option-bool:PerformValidation", "text:ValidationGroup", "option-text:ValidationGroup", "page", "form:page5", "option-bool:AutoPostBack", "page", "client:page6", "get-postback:client:page6", "merge", "add:22:custom();postback;", "bool:EnableLegacyRendering", "add-named:language:javascript", "bool:Enabled", "bool:IsEnabled", "base-attributes"}) {
		t.Fatal(err, f.trace, f.options)
	}
}

func TestLinkDesktopListAttributesAutoPostbackWithoutFormOrValidationIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	f.p.Form = func(page any) (any, error) { return nil, f.step("form-null") }
	f.p.SetOptionBoolean = nil
	f.p.SetOptionText = nil
	f.p.Text = nil
	f.p.Attributes = nil
	if err := AddLinkDesktopListControlAttributes(f.p); err != nil || len(f.options) != 0 || f.removed {
		t.Fatal(err, f.trace, f.options)
	}
}

func TestLinkDesktopListAttributesExistingEmptyOnchangeStillRemovedIncrement(t *testing.T) {
	for _, change := range []legacy.Text{nil, {}} {
		f := desktopStandardListIncrementFixtureNew()
		f.booleans["AutoPostBack"], f.booleans["HasAttributes"] = true, true
		f.change = change
		if err := AddLinkDesktopListControlAttributes(f.p); err != nil || f.removed != (change != nil) || f.attributeReads != map[bool]int{true: 2, false: 1}[change != nil] {
			t.Fatal(change, err, f.trace)
		}
	}
}

func TestLinkDesktopListAttributesAutoPostbackNoJavaScriptSkipsOptionsIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.booleans["AutoPostBack"] = true
	f.p.NewPostBackOptions = nil
	f.p.ClientSupportsJavaScript = func(page any) (bool, error) { return false, f.step("no-javascript") }
	if err := AddLinkDesktopListControlAttributes(f.p); err != nil || f.removed || len(f.options) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListAttributesFreshPageCanBecomeNullIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	calls := 0
	f.p.Page = func(control any) (any, error) {
		calls++
		if calls == 1 {
			return "page-first", f.step("page-first")
		}
		return nil, f.step("page-second-null")
	}
	f.p.VerifyRenderingInServerForm = func(page, control any) error {
		if page != nil {
			t.Fatal(page)
		}
		f.step("verify-null")
		return f.failure
	}
	if err := AddLinkDesktopListControlAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, []string{"page-first", "page-second-null", "verify-null"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListAttributesFailurePreservesEveryPrefixIncrement(t *testing.T) {
	setup := func() *desktopStandardListIncrementFixture {
		f := desktopStandardListIncrementFixtureNew()
		for _, key := range []string{"AutoPostBack", "HasAttributes", "CausesValidation", "EnableLegacyRendering"} {
			f.booleans[key] = true
		}
		f.change = legacy.TextFromString("custom()")
		return f
	}
	baseline := setup()
	if err := AddLinkDesktopDropDownListAttributes(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := setup()
		f.failOrdinal = ordinal
		if err := AddLinkDesktopDropDownListAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, err, f.trace)
		}
		removeIndex := -1
		for index, stage := range baseline.trace {
			if stage == "remove:attrs2:onchange" {
				removeIndex = index
			}
		}
		if f.removed != (ordinal > removeIndex) {
			t.Fatal(ordinal, f.removed)
		}
	}
}

func TestLinkDesktopListContentsExactOrderFreshValueRegistrationIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"items", "count", "item:0", "item-bool:Enabled", "begin:option", "item-bool:Selected", "value:1", "write-encoded:value1", "item-bool:HasAttributes", "page", "page", "client:page2", "unique", "value:2", "register:client:page2:value2", "char", "item-text", "html-encode", "end:option", "line"}) || len(f.registered) != 1 || f.registered[0].String() != "value2" {
		t.Fatal(err, f.trace, f.registered)
	}
}

func TestLinkDesktopListContentsEmptySkipsPageAndWriterIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items = nil
	f.p.Page = nil
	f.p.Output = LinkDesktopStandardControlWriterSteps{}
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"items", "count"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListContentsDisabledItemsDoNotRenderOrRegisterIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items[0].enabled = false
	f.items[0].selected = true
	f.p.Page = nil
	f.p.Output = LinkDesktopStandardControlWriterSteps{}
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || len(f.output) != 0 || len(f.registered) != 0 || !reflect.DeepEqual(f.trace, []string{"items", "count", "item:0", "item-bool:Enabled"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListContentsItemAttributesBeforeRegistrationIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items[0].attributes = true
	f.items[0].selected = true
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || !reflect.DeepEqual(f.trace[:13], []string{"items", "count", "item:0", "item-bool:Enabled", "begin:option", "item-bool:Selected", "write-attribute:selected", "value:1", "write-encoded:value1", "item-bool:HasAttributes", "item-attributes", "render-item-attributes", "page"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListContentsSecondSelectedVerifiesAfterBeginTagIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items[0].selected = true
	f.items = append(f.items, &desktopStandardListIncrementItem{enabled: true, selected: true})
	f.p.VerifyMultiSelect = func(control any) error { f.step("verify-multiple"); return f.failure }
	if err := RenderLinkDesktopListControlContents(f.p); err != f.failure || len(f.registered) != 1 || f.output.String()[len(f.output.String())-7:] != "<option" || !reflect.DeepEqual(f.trace[len(f.trace)-3:], []string{"begin:option", "item-bool:Selected", "verify-multiple"}) {
		t.Fatal(err, f.trace, f.output)
	}
}

func TestLinkDesktopListContentsDisabledSelectedDoesNotCountForVerifyIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items[0].enabled = false
	f.items[0].selected = true
	f.items = append(f.items, &desktopStandardListIncrementItem{enabled: true, selected: true})
	f.p.VerifyMultiSelect = nil
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || len(f.registered) != 1 {
		t.Fatal(err, f.trace, f.registered)
	}
}

func TestLinkDesktopListContentsMultipleSelectionAllowedByVirtualCallbackIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items[0].selected = true
	f.items = append(f.items, &desktopStandardListIncrementItem{enabled: true, selected: true})
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || len(f.registered) != 2 {
		t.Fatal(err, f.trace, f.registered)
	}
	count := 0
	for _, stage := range f.trace {
		if stage == "verify-multiple" {
			count++
		}
	}
	if count != 1 {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopListContentsCountCapturedBeforeCollectionGrowthIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	original := f.p.Item
	f.p.Item = func(items any, index int32) (any, error) {
		f.items = append(f.items, &desktopStandardListIncrementItem{enabled: true})
		return original(items, index)
	}
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || len(f.items) != 2 || len(f.registered) != 1 {
		t.Fatal(err, f.trace, f.items)
	}
}

func TestLinkDesktopListContentsCollectionShrinkFailsAfterPriorOptionIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.items = append(f.items, &desktopStandardListIncrementItem{enabled: true})
	original := f.p.Output.WriteLine
	f.p.Output.WriteLine = func(writer any) error { f.items = f.items[:1]; return original(writer) }
	if err := RenderLinkDesktopListControlContents(f.p); err != f.failure || len(f.registered) != 1 || f.trace[len(f.trace)-1] != "item:1" {
		t.Fatal(err, f.trace, f.registered)
	}
}

func TestLinkDesktopListContentsNullPageSkipsSecondValueAndRegistrationIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.p.Page = func(control any) (any, error) { return nil, f.step("page-null") }
	f.p.RegisterForEventValidation = nil
	f.p.ClientScript = nil
	f.p.UniqueID = nil
	if err := RenderLinkDesktopListControlContents(f.p); err != nil || f.items[0].values != 1 || len(f.registered) != 0 {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListContentsTextPassesRawUTF16ToHtmlEncoderIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	raw := legacy.Text{'<', '&', 0xd800}
	f.items[0].text = raw
	f.p.Output.HtmlEncode = func(text legacy.Text, writer any) error {
		if !reflect.DeepEqual(text, raw) || writer != "writer" {
			t.Fatal(text, writer)
		}
		return f.step("raw-encoder")
	}
	if err := RenderLinkDesktopListControlContents(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopListContentsFailurePreservesOutputAndRegistrationPrefixIncrement(t *testing.T) {
	baseline := desktopStandardListIncrementFixtureNew()
	if err := RenderLinkDesktopListControlContents(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := desktopStandardListIncrementFixtureNew()
		f.failOrdinal = ordinal
		if err := RenderLinkDesktopListControlContents(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) || len(f.registered) != map[bool]int{true: 1, false: 0}[ordinal > 14] {
			t.Fatal(ordinal, err, f.trace, f.registered)
		}
		if ordinal > 4 && len(f.output) == 0 {
			t.Fatal(ordinal, f.output)
		}
	}
}

func TestLinkDesktopListContentsNoRollbackWhenEncoderFailsIncrement(t *testing.T) {
	f := desktopStandardListIncrementFixtureNew()
	f.p.Output.HtmlEncode = func(text legacy.Text, writer any) error { f.step("encode-fail"); return f.failure }
	if err := RenderLinkDesktopListControlContents(f.p); err != f.failure || len(f.registered) != 1 || f.output.String() != "<option value=\"value1\">" {
		t.Fatal(err, f.trace, f.output, f.registered)
	}
}

func TestLinkDesktopListContentsMissingAdaptersAreNotSuccessfulEmptyOutputIncrement(t *testing.T) {
	for _, clear := range []func(*LinkDesktopStandardListRenderSteps){func(p *LinkDesktopStandardListRenderSteps) { p.Items = nil }, func(p *LinkDesktopStandardListRenderSteps) { p.Count = nil }, func(p *LinkDesktopStandardListRenderSteps) { p.Output.WriteBeginTag = nil }, func(p *LinkDesktopStandardListRenderSteps) { p.Output.HtmlEncode = nil }, func(p *LinkDesktopStandardListRenderSteps) { p.RegisterForEventValidation = nil }} {
		f := desktopStandardListIncrementFixtureNew()
		clear(&f.p)
		if err := RenderLinkDesktopListControlContents(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err, f.trace)
		}
	}
}
