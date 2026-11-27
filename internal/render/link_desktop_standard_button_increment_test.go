package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopStandardButtonIncrementOptions struct {
	target any
	fields map[string]any
}

type desktopStandardButtonIncrementFixture struct {
	p                             LinkDesktopStandardButtonRenderSteps
	control                       *struct{ ID string }
	options                       *desktopStandardButtonIncrementOptions
	override                      any
	trace                         []string
	failure                       error
	failOrdinal                   int
	booleans                      map[string]bool
	texts                         map[string]legacy.Text
	id, onclick, postback         legacy.Text
	pages, attributes, registered int
	removed                       bool
	validatorCount                int32
	added                         map[int32]legacy.Text
}

func desktopStandardButtonIncrementFixtureNew() *desktopStandardButtonIncrementFixture {
	f := &desktopStandardButtonIncrementFixture{
		control: &struct{ ID string }{ID: "bt_ok"}, failure: errors.New("button increment failure"), failOrdinal: -1,
		booleans: map[string]bool{"UseSubmitBehavior": true, "IsEnabled": true, "Enabled": true, "CausesValidation": true},
		texts:    map[string]legacy.Text{"Text": legacy.TextFromString("caption"), "OnClientClick": legacy.TextFromString("CheckSave()"), "ValidationGroup": legacy.TextFromString("group"), "PostBackUrl": {}},
		id:       legacy.TextFromString("bt_ok"), postback: legacy.TextFromString("postback;"), added: map[int32]legacy.Text{},
	}
	f.options = &desktopStandardButtonIncrementOptions{target: f.control, fields: map[string]any{}}
	f.override = f.options
	f.p = LinkDesktopStandardButtonRenderSteps{
		Control: f.control, Writer: "writer",
		Page: func(control any) (any, error) {
			if control != f.control {
				panic("wrong button")
			}
			f.pages++
			return "page" + strconv.Itoa(f.pages), f.step("page")
		},
		VerifyRenderingInServerForm: func(page, control any) error {
			if control != f.control {
				panic("verify identity")
			}
			return f.step("verify:" + page.(string))
		},
		Boolean: func(control any, property string) (bool, error) {
			return f.booleans[property], f.step("bool:" + property)
		},
		Text: func(control any, property string) (legacy.Text, error) {
			return f.texts[property], f.step("text:" + property)
		},
		UniqueID: func(control any) (legacy.Text, error) { return f.id, f.step("unique") },
		Attributes: func(control any) (any, error) {
			f.attributes++
			return "attrs" + strconv.Itoa(f.attributes), f.step("attributes")
		},
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			return f.onclick, f.step("attribute:" + attributes.(string) + ":" + key.String())
		},
		RemoveAttribute: func(attributes any, key legacy.Text) error {
			if err := f.step("remove:" + attributes.(string) + ":" + key.String()); err != nil {
				return err
			}
			f.removed = true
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
		StringConcat: func(left, right legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, left...), right...), f.step("concat")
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
		MergeScript: func(first, second legacy.Text) (legacy.Text, error) {
			return append(append(legacy.Text{}, first...), second...), f.step("merge")
		},
		ClientScript: func(page any) (any, error) { return "client:" + page.(string), f.step("client:" + page.(string)) },
		GetPostBackEventReference: func(client, options any, register bool) (legacy.Text, error) {
			if register || options != f.override {
				panic("button false reference/options")
			}
			return f.postback, f.step("get-reference:" + client.(string))
		},
		RegisterForEventValidation: func(client, options any) error {
			if options != f.override {
				panic("register options identity")
			}
			if err := f.step("register:" + client.(string)); err != nil {
				return err
			}
			f.registered++
			return nil
		},
		GetPostBackOptions: func() (any, error) { return f.override, f.step("get-options") },
		NewPostBackOptions: func(control any, argument legacy.Text) (any, error) {
			if control != f.control || argument == nil || len(argument) != 0 {
				panic("constructor identity")
			}
			return f.options, f.step("new-options")
		},
		SetOptionBoolean: func(options any, property string, value bool) error {
			if options != f.options {
				panic("set bool options")
			}
			if err := f.step("set-bool:" + property + ":" + strconv.FormatBool(value)); err != nil {
				return err
			}
			f.options.fields[property] = value
			return nil
		},
		SetOptionText: func(options any, property string, value legacy.Text) error {
			if options != f.options {
				panic("set text options")
			}
			if err := f.step("set-text:" + property); err != nil {
				return err
			}
			f.options.fields[property] = value
			return nil
		},
		TargetControl: func(options any) (any, error) {
			return options.(*desktopStandardButtonIncrementOptions).target, f.step("target")
		},
		SameControl: func(left, right any) (bool, error) { return left == right, f.step("same-control") },
		GetValidators: func(page any, group legacy.Text) (any, error) {
			return "validators", f.step("validators:" + page.(string) + ":" + group.String())
		},
		ValidatorCount: func(validators any) (int32, error) {
			if validators != "validators" {
				panic("validators identity")
			}
			return f.validatorCount, f.step("validator-count")
		},
		ResolveClientURL: func(control any, url legacy.Text) (legacy.Text, error) {
			if control != f.control {
				panic("resolve identity")
			}
			return append(legacy.TextFromString("resolved:"), url...), f.step("resolve:" + url.String())
		},
		URLPathEncode: func(url legacy.Text) (legacy.Text, error) {
			return append(legacy.TextFromString("encoded:"), url...), f.step("url-encode")
		},
		BaseAddAttributesToRender: func(control, writer any) error {
			if control != f.control || writer != "writer" {
				panic("base identity")
			}
			return f.step("base")
		},
	}
	f.p.Output = LinkDesktopStandardControlWriterSteps{
		AddAttribute: func(writer any, attribute int32, value legacy.Text) error {
			if writer != "writer" {
				panic("writer identity")
			}
			if err := f.step("add:" + strconv.Itoa(int(attribute)) + ":" + value.String()); err != nil {
				return err
			}
			f.added[attribute] = value
			return nil
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			if writer != "writer" || encode {
				panic("language overload")
			}
			return f.step("named:" + name.String() + ":" + value.String())
		},
	}
	return f
}

func (f *desktopStandardButtonIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}

func TestLinkDesktopButtonAttributesExactOrderIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || !reflect.DeepEqual(f.trace, []string{"bool:UseSubmitBehavior", "page", "page", "verify:page2", "add:35:submit", "get-options", "unique", "target", "same-control", "add:20:bt_ok", "text:Text", "add:37:caption", "bool:IsEnabled", "text:OnClientClick", "semicolon", "bool:HasAttributes", "page", "page", "client:page4", "get-reference:client:page4", "merge", "page", "page", "client:page6", "register:client:page6", "length", "add:23:CheckSave();postback;", "bool:EnableLegacyRendering", "bool:Enabled", "base"}) || f.registered != 1 {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopButtonAttributesSubmitTypeUsesFirstGetterIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	original := f.p.Boolean
	f.p.Boolean = func(control any, property string) (bool, error) {
		value, err := original(control, property)
		if property == "UseSubmitBehavior" {
			f.booleans[property] = false
		}
		return value, err
	}
	f.p.GetPostBackOptions = func() (any, error) {
		if f.booleans["UseSubmitBehavior"] {
			t.Fatal("mutation missing")
		}
		return f.options, f.step("get-options")
	}
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.added[35].String() != "submit" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopButtonAttributesNonSubmitTypeIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["UseSubmitBehavior"] = false
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.added[35].String() != "button" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopButtonAttributesNameNullEmptyAndTargetIdentityIncrement(t *testing.T) {
	for _, entry := range []struct {
		id                      legacy.Text
		nilOptions, otherTarget bool
		wantName                bool
	}{{nil, false, false, false}, {legacy.Text{}, false, false, true}, {legacy.TextFromString("x"), true, false, true}, {legacy.TextFromString("x"), false, true, false}} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.id = entry.id
		if entry.nilOptions {
			f.override = nil
			f.p.TargetControl = nil
			f.p.SameControl = nil
		}
		if entry.otherTarget {
			f.options.target = &struct{ ID string }{ID: "other"}
		}
		if err := AddLinkDesktopButtonAttributes(f.p); err != nil {
			t.Fatal(err, f.trace)
		}
		_, added := f.added[20]
		if added != entry.wantName {
			t.Fatal(entry, f.trace, f.added)
		}
	}
}

func TestLinkDesktopButtonAttributesNullNameDoesNotNeedTargetAdapterIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.id = nil
	f.p.TargetControl = nil
	f.p.SameControl = nil
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopButtonAttributesReferenceIdentityAdapterNotGoStructuralEqualityIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	target := map[string]int{"id": 1}
	f.options.target = target
	f.p.SameControl = func(left, right any) (bool, error) {
		if left.(map[string]int)["id"] != 1 || right != f.control {
			t.Fatal(left, right)
		}
		return false, f.step("same-control")
	}
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil {
		t.Fatal(err, f.trace)
	}
	if _, exists := f.added[20]; exists {
		t.Fatal(f.added)
	}
}

func TestLinkDesktopButtonAttributesTextRawValueNotChildContentIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	raw := legacy.Text{'<', '&', 0xd800}
	f.texts["Text"] = raw
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || !reflect.DeepEqual(f.added[37], raw) {
		t.Fatal(err, f.added)
	}
	if err := RenderLinkDesktopButtonContents(LinkDesktopStandardButtonRenderSteps{}); err != nil {
		t.Fatal(err)
	}
}

func TestLinkDesktopButtonAttributesOnclickMergeAndFreshRemovalIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["HasAttributes"] = true
	f.booleans["EnableLegacyRendering"] = true
	f.onclick = legacy.TextFromString("custom()")
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || !f.removed || f.attributes != 2 || f.added[23].String() != "CheckSave();custom();postback;" {
		t.Fatal(err, f.trace, f.added)
	}
	if !reflect.DeepEqual(f.trace[16:22], []string{"attributes", "attribute:attrs1:onclick", "semicolon", "concat", "attributes", "remove:attrs2:onclick"}) {
		t.Fatal(f.trace)
	}
	if f.trace[len(f.trace)-3] != "named:language:javascript" {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopButtonAttributesExistingOnclickNullEmptyDistinctIncrement(t *testing.T) {
	for _, onclick := range []legacy.Text{nil, {}} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.booleans["HasAttributes"] = true
		f.onclick = onclick
		if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.removed != (onclick != nil) || f.attributes != map[bool]int{true: 2, false: 1}[onclick != nil] {
			t.Fatal(onclick, err, f.trace)
		}
	}
}

func TestLinkDesktopButtonAttributesPostbackNullEmptyMergeDistinctIncrement(t *testing.T) {
	for _, postback := range []legacy.Text{nil, {}} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.postback = postback
		if err := AddLinkDesktopButtonAttributes(f.p); err != nil {
			t.Fatal(err, f.trace)
		}
		merged := false
		for _, stage := range f.trace {
			merged = merged || stage == "merge"
		}
		if merged != (postback != nil) {
			t.Fatal(postback, f.trace)
		}
	}
}

func TestLinkDesktopButtonAttributesDisabledStillRegistersOptionsIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["IsEnabled"] = false
	f.p.EnsureEndWithSemiColon = nil
	f.p.GetPostBackEventReference = nil
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.registered != 1 || f.added[13].String() != "disabled" {
		t.Fatal(err, f.trace, f.added)
	}
	if _, exists := f.added[23]; exists {
		t.Fatal(f.added)
	}
}

func TestLinkDesktopButtonAttributesEnabledFreshButIsEnabledCachedIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["IsEnabled"] = false
	f.booleans["Enabled"] = false
	original := f.p.RegisterForEventValidation
	f.p.RegisterForEventValidation = func(client, options any) error {
		f.booleans["Enabled"] = true
		f.booleans["IsEnabled"] = true
		return original(client, options)
	}
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.added[13].String() != "disabled" {
		t.Fatal(err, f.trace, f.added)
	}
	count := 0
	for _, stage := range f.trace {
		if stage == "bool:IsEnabled" {
			count++
		}
	}
	if count != 1 {
		t.Fatal(f.trace)
	}
}

func TestLinkDesktopButtonAttributesEmptyScriptSkipsLegacyRenderingIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.texts["OnClientClick"] = legacy.Text{}
	f.postback = nil
	original := f.p.Boolean
	f.p.Boolean = func(control any, property string) (bool, error) {
		if property == "EnableLegacyRendering" {
			t.Fatal("unreachable legacy getter")
		}
		return original(control, property)
	}
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.registered != 1 {
		t.Fatal(err, f.trace)
	}
	if _, exists := f.added[23]; exists {
		t.Fatal(f.added)
	}
}

func TestLinkDesktopButtonAttributesNoPageSkipsVerificationAndRegistrationIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.p.Page = func(control any) (any, error) { return nil, f.step("page-null") }
	f.p.VerifyRenderingInServerForm = nil
	f.p.GetPostBackEventReference = nil
	f.p.RegisterForEventValidation = nil
	f.p.ClientScript = nil
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.registered != 0 || f.added[23].String() != "CheckSave();" {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopButtonAttributesFreshPageNullReachesVerifierIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	calls := 0
	f.p.Page = func(control any) (any, error) {
		calls++
		if calls == 1 {
			return "first", f.step("page-first")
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
	if err := AddLinkDesktopButtonAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, []string{"bool:UseSubmitBehavior", "page-first", "page-second-null", "verify-null"}) {
		t.Fatal(err, f.trace)
	}
}

func TestLinkDesktopButtonAttributesNullMergedScriptFailsAfterRegistrationIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.p.MergeScript = func(first, second legacy.Text) (legacy.Text, error) { return nil, f.step("merge") }
	if err := AddLinkDesktopButtonAttributes(f.p); err != f.failure || f.registered != 1 || f.trace[len(f.trace)-1] != "length" {
		t.Fatal(err, f.trace, f.registered)
	}
}

func TestLinkDesktopButtonAttributesUTF16ConcatFallbackIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["HasAttributes"] = true
	f.onclick = legacy.Text{0xd800, '&'}
	f.texts["OnClientClick"] = nil
	f.postback = nil
	f.p.StringConcat = nil
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || !reflect.DeepEqual(f.added[23], legacy.Text{0xd800, '&', ';'}) {
		t.Fatal(err, f.trace, f.added)
	}
}

func TestLinkDesktopButtonAttributesFailurePreservesEveryPrefixIncrement(t *testing.T) {
	setup := func() *desktopStandardButtonIncrementFixture {
		f := desktopStandardButtonIncrementFixtureNew()
		f.booleans["HasAttributes"], f.booleans["EnableLegacyRendering"] = true, true
		f.onclick = legacy.TextFromString("custom()")
		return f
	}
	baseline := setup()
	if err := AddLinkDesktopButtonAttributes(baseline.p); err != nil {
		t.Fatal(err)
	}
	removeAt, registerAt := -1, -1
	for index, stage := range baseline.trace {
		if stage == "remove:attrs2:onclick" {
			removeAt = index
		}
		if stage == "register:client:page6" {
			registerAt = index
		}
	}
	for ordinal := range baseline.trace {
		f := setup()
		f.failOrdinal = ordinal
		if err := AddLinkDesktopButtonAttributes(f.p); err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) || f.removed != (ordinal > removeAt) || f.registered != map[bool]int{true: 1, false: 0}[ordinal > registerAt] {
			t.Fatal(ordinal, err, f.trace, f.removed, f.registered)
		}
		for attr := range f.added {
			stage := "add:" + strconv.Itoa(int(attr)) + ":" + f.added[attr].String()
			found := -1
			for index, name := range baseline.trace {
				if name == stage {
					found = index
				}
			}
			if found < 0 || found >= ordinal {
				t.Fatal(ordinal, attr, f.added)
			}
		}
	}
}

func TestLinkDesktopButtonOptionsNoPageReturnsInitialClientSubmitFalseIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.p.Page = func(control any) (any, error) { return nil, f.step("page-null") }
	f.p.Boolean = nil
	f.p.Text = nil
	options, err := GetLinkDesktopButtonPostBackOptions(f.p)
	if err != nil || options != f.options || !reflect.DeepEqual(f.options.fields, map[string]any{"ClientSubmit": false}) || !reflect.DeepEqual(f.trace, []string{"new-options", "set-bool:ClientSubmit:false", "page-null"}) {
		t.Fatal(options, err, f.trace, f.options)
	}
}

func TestLinkDesktopButtonOptionsValidationCountGateIncrement(t *testing.T) {
	for _, count := range []int32{-1, 0, 1, 5} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.validatorCount = count
		options, err := GetLinkDesktopButtonPostBackOptions(f.p)
		_, validated := f.options.fields["PerformValidation"]
		if err != nil || options != f.options || validated != (count > 0) || f.options.fields["ClientSubmit"] != false {
			t.Fatal(count, options, err, f.options, f.trace)
		}
	}
}

func TestLinkDesktopButtonOptionsValidationGroupFreshTwiceIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.validatorCount = 1
	reads := 0
	original := f.p.Text
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		if property == "ValidationGroup" {
			reads++
			return legacy.TextFromString("group" + strconv.Itoa(reads)), f.step("text:" + property)
		}
		return original(control, property)
	}
	options, err := GetLinkDesktopButtonPostBackOptions(f.p)
	if err != nil || options != f.options || reads != 2 || f.options.fields["ValidationGroup"].(legacy.Text).String() != "group2" || !reflect.DeepEqual(f.trace[:10], []string{"new-options", "set-bool:ClientSubmit:false", "page", "bool:CausesValidation", "page", "text:ValidationGroup", "validators:page2:group1", "validator-count", "set-bool:PerformValidation:true", "text:ValidationGroup"}) {
		t.Fatal(options, err, f.trace, f.options)
	}
}

func TestLinkDesktopButtonOptionsNoValidationDoesNotReadValidatorsIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.booleans["CausesValidation"] = false
	f.p.GetValidators = nil
	f.p.ValidatorCount = nil
	f.p.SetOptionText = nil
	if options, err := GetLinkDesktopButtonPostBackOptions(f.p); err != nil || options != f.options || len(f.options.fields) != 1 {
		t.Fatal(options, err, f.trace, f.options)
	}
}

func TestLinkDesktopButtonOptionsPostbackURLNullEmptySkipsResolveIncrement(t *testing.T) {
	for _, url := range []legacy.Text{nil, {}} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.texts["PostBackUrl"] = url
		f.p.ResolveClientURL = nil
		f.p.URLPathEncode = nil
		if options, err := GetLinkDesktopButtonPostBackOptions(f.p); err != nil || options != f.options {
			t.Fatal(url, options, err, f.trace)
		}
		if _, exists := f.options.fields["ActionUrl"]; exists {
			t.Fatal(f.options)
		}
	}
}

func TestLinkDesktopButtonOptionsPostbackURLSecondReadBeforeResolveIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	reads := 0
	original := f.p.Text
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		if property == "PostBackUrl" {
			reads++
			return legacy.TextFromString("url" + strconv.Itoa(reads)), f.step("text:" + property)
		}
		return original(control, property)
	}
	options, err := GetLinkDesktopButtonPostBackOptions(f.p)
	if err != nil || options != f.options || reads != 2 || f.options.fields["ActionUrl"].(legacy.Text).String() != "encoded:resolved:url2" {
		t.Fatal(options, err, f.trace, f.options)
	}
}

func TestLinkDesktopButtonOptionsPostbackURLSecondReadCanBecomeNullIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	reads := 0
	original := f.p.Text
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		if property == "PostBackUrl" {
			reads++
			if reads == 1 {
				return legacy.TextFromString("url"), f.step("text:" + property)
			}
			return nil, f.step("text:" + property)
		}
		return original(control, property)
	}
	f.p.ResolveClientURL = func(control any, url legacy.Text) (legacy.Text, error) {
		if url != nil {
			t.Fatal(url)
		}
		f.step("resolve-null")
		return nil, f.failure
	}
	if options, err := GetLinkDesktopButtonPostBackOptions(f.p); options != nil || err != f.failure || f.options.fields["ClientSubmit"] != false || f.trace[len(f.trace)-1] != "resolve-null" {
		t.Fatal(options, err, f.trace, f.options)
	}
}

func TestLinkDesktopButtonOptionsClientSubmitInverseFreshGetterIncrement(t *testing.T) {
	for _, submit := range []bool{false, true} {
		f := desktopStandardButtonIncrementFixtureNew()
		f.booleans["UseSubmitBehavior"] = submit
		if options, err := GetLinkDesktopButtonPostBackOptions(f.p); err != nil || options != f.options || f.options.fields["ClientSubmit"] != !submit {
			t.Fatal(submit, options, err, f.trace, f.options)
		}
	}
}

func TestLinkDesktopButtonOptionsFailurePreservesFieldPrefixIncrement(t *testing.T) {
	setup := func() *desktopStandardButtonIncrementFixture {
		f := desktopStandardButtonIncrementFixtureNew()
		f.validatorCount = 1
		f.booleans["UseSubmitBehavior"] = false
		f.texts["PostBackUrl"] = legacy.TextFromString("url")
		return f
	}
	baseline := setup()
	if _, err := GetLinkDesktopButtonPostBackOptions(baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.trace {
		f := setup()
		f.failOrdinal = ordinal
		if options, err := GetLinkDesktopButtonPostBackOptions(f.p); options != nil || err != f.failure || !reflect.DeepEqual(f.trace, baseline.trace[:ordinal+1]) {
			t.Fatal(ordinal, options, err, f.trace)
		}
		want := map[string]any{}
		for _, stage := range baseline.trace[:ordinal] {
			switch stage {
			case "set-bool:ClientSubmit:false":
				want["ClientSubmit"] = false
			case "set-bool:ClientSubmit:true":
				want["ClientSubmit"] = true
			case "set-bool:PerformValidation:true":
				want["PerformValidation"] = true
			case "set-text:ValidationGroup":
				want["ValidationGroup"] = legacy.TextFromString("group")
			case "set-text:ActionUrl":
				want["ActionUrl"] = legacy.TextFromString("encoded:resolved:url")
			}
		}
		if !reflect.DeepEqual(f.options.fields, want) {
			t.Fatal(ordinal, f.options.fields, want)
		}
	}
}

func TestLinkDesktopButtonAttributesDefaultOptionsFallbackIsIndependentIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.p.GetPostBackOptions = nil
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || f.options.fields["ClientSubmit"] != false || f.added[35].String() != "submit" || f.registered != 1 {
		t.Fatal(err, f.trace, f.options, f.added)
	}
}

func TestLinkDesktopButtonAttributesFallbackMayChangeFreshSubmitWithoutChangingTypeIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	f.p.GetPostBackOptions = nil
	reads := 0
	original := f.p.Boolean
	f.p.Boolean = func(control any, property string) (bool, error) {
		if property == "UseSubmitBehavior" {
			reads++
			return reads == 1, f.step("bool:" + property)
		}
		return original(control, property)
	}
	if err := AddLinkDesktopButtonAttributes(f.p); err != nil || reads != 2 || f.added[35].String() != "submit" || f.options.fields["ClientSubmit"] != true {
		t.Fatal(err, f.trace, f.options, f.added)
	}
}

func TestLinkDesktopButtonAttributesMissingAdaptersRemainPendingIncrement(t *testing.T) {
	for _, clear := range []func(*LinkDesktopStandardButtonRenderSteps){func(p *LinkDesktopStandardButtonRenderSteps) { p.Boolean = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.Page = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.Output.AddAttribute = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.SameControl = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.StringLength = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.RegisterForEventValidation = nil }, func(p *LinkDesktopStandardButtonRenderSteps) { p.BaseAddAttributesToRender = nil }} {
		f := desktopStandardButtonIncrementFixtureNew()
		clear(&f.p)
		if err := AddLinkDesktopButtonAttributes(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(err, f.trace)
		}
	}
}

func TestLinkDesktopButtonOptionsFreshNullPageReachesValidatorsIncrement(t *testing.T) {
	f := desktopStandardButtonIncrementFixtureNew()
	calls := 0
	f.p.Page = func(control any) (any, error) {
		calls++
		if calls == 1 {
			return "first", f.step("page-first")
		}
		return nil, f.step("page-second-null")
	}
	f.p.GetValidators = func(page any, group legacy.Text) (any, error) {
		if page != nil {
			t.Fatal(page)
		}
		f.step("validators-null")
		return nil, f.failure
	}
	if options, err := GetLinkDesktopButtonPostBackOptions(f.p); options != nil || err != f.failure || f.options.fields["ClientSubmit"] != false {
		t.Fatal(options, err, f.trace, f.options)
	}
}
