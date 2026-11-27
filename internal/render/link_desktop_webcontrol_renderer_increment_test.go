package render

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopWebControlIncrementWrite struct {
	kind        string
	key         int32
	name, value legacy.Text
}

type desktopWebControlIncrementFixture struct {
	p                         LinkDesktopWebControlRenderSteps
	trace                     []string
	failure                   error
	failOrdinal               int
	texts                     map[string]legacy.Text
	booleans                  map[string]bool
	ints                      map[string]int32
	flags                     map[int32]bool
	emptyUnits                map[string]bool
	hasAttributes, styleEmpty bool
	keys                      []any
	values                    []legacy.Text
	position                  int
	tagKeys                   []int32
	tagReads, styleReads      int
	storedKey                 int32
	storedName, enumName      legacy.Text
	writes                    []desktopWebControlIncrementWrite
}

func desktopWebControlIncrementText(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func desktopWebControlIncrementFixtureNew() *desktopWebControlIncrementFixture {
	f := &desktopWebControlIncrementFixture{
		failure: errors.New("webcontrol increment failure"), failOrdinal: -1,
		texts: map[string]legacy.Text{}, booleans: map[string]bool{"Enabled": true},
		ints: map[string]int32{}, flags: map[int32]bool{},
		emptyUnits: map[string]bool{"BorderWidth": true, "Height": true, "Width": true},
		tagKeys:    []int32{2}, storedKey: 2, enumName: legacy.TextFromString("SPAN"), position: -1,
	}
	f.p = LinkDesktopWebControlRenderSteps{
		Control: "control", Writer: "writer",
		Text: func(control any, property string) (legacy.Text, error) {
			f.control(control)
			return f.texts[property], f.step("text:" + property)
		},
		Boolean: func(control any, property string) (bool, error) {
			f.control(control)
			return f.booleans[property], f.step("bool:" + property)
		},
		Int32: func(control any, property string) (int32, error) {
			f.control(control)
			return f.ints[property], f.step("int:" + property)
		},
		WebControlFlag: func(control any, mask int32) (bool, error) {
			f.control(control)
			return f.flags[mask], f.step("flag:" + strconv.Itoa(int(mask)))
		},
		HasAttributeState: func(control any) (bool, error) { f.control(control); return f.hasAttributes, f.step("attr-state") },
		StringLength: func(value legacy.Text) (int32, error) {
			if err := f.step("length"); err != nil {
				return 0, err
			}
			if value == nil {
				return 0, f.failure
			}
			return int32(len(value)), nil
		},
		InvariantInfo: func() (any, error) { return "number-invariant", f.step("invariant-info") },
		Int32ToString: func(value int32, provider any) (legacy.Text, error) {
			if provider != "number-invariant" {
				panic("number provider")
			}
			return legacy.TextFromString(strconv.Itoa(int(value))), f.step("int-string:" + strconv.Itoa(int(value)))
		},
		TagKey: func(control any) (int32, error) {
			f.control(control)
			i := f.tagReads
			f.tagReads++
			if i >= len(f.tagKeys) {
				i = len(f.tagKeys) - 1
			}
			return f.tagKeys[i], f.step("tag-key")
		},
		TagName:       func(control any) (legacy.Text, error) { f.control(control); return f.storedName, f.step("tag-name") },
		StoredTagKey:  func(control any) (int32, error) { f.control(control); return f.storedKey, f.step("field-key") },
		StoredTagName: func(control any) (legacy.Text, error) { f.control(control); return f.storedName, f.step("field-name") },
		StoreTagName: func(control any, value legacy.Text) error {
			f.control(control)
			if err := f.step("store-name"); err != nil {
				return err
			}
			f.storedName = desktopWebControlIncrementText(value)
			return nil
		},
		HtmlTextWriterTagType: func() (any, error) { return "tag-type", f.step("tag-type") },
		BoxTagKey:             func(value int32) (any, error) { return value, f.step("box:" + strconv.Itoa(int(value))) },
		EnumFormat: func(typ, boxed any, format legacy.Text) (legacy.Text, error) {
			if typ != "tag-type" || format.String() != "G" {
				panic("enum format arguments")
			}
			return f.enumName, f.step("format:" + strconv.Itoa(int(boxed.(int32))))
		},
		InvariantCulture: func() (any, error) { return "culture-invariant", f.step("invariant-culture") },
		StringToLower: func(value legacy.Text, culture any) (legacy.Text, error) {
			if culture != "culture-invariant" {
				panic("culture provider")
			}
			if err := f.step("lower"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, f.failure
			}
			// A fixture operation, not a proof of CLR Unicode/culture behavior.
			return legacy.TextFromString(strings.ToLower(value.String())), nil
		},
		Unit: func(control any, property string) (any, error) {
			f.control(control)
			return property, f.step("unit:" + property)
		},
		UnitIsEmpty: func(unit any) (bool, error) {
			return f.emptyUnits[unit.(string)], f.step("unit-empty:" + unit.(string))
		},
		ControlStyle: func(control any) (any, error) {
			f.control(control)
			f.styleReads++
			return "style" + strconv.Itoa(f.styleReads), f.step("style")
		},
		StyleIsEmpty: func(style any) (bool, error) { return f.styleEmpty, f.step("style-empty:" + style.(string)) },
		StyleAddAttributesToRender: func(style, writer, control any) error {
			f.writer(writer)
			f.control(control)
			return f.step("style-add:" + style.(string))
		},
		Attributes: func(control any) (any, error) { f.control(control); return "attributes", f.step("attributes") },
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
			return "enumerator", f.step("enumerator")
		},
		MoveNext: func(enumerator any) (bool, error) {
			if enumerator != "enumerator" {
				panic("enumerator identity")
			}
			if err := f.step("move"); err != nil {
				return false, err
			}
			f.position++
			return f.position < len(f.keys), nil
		},
		Current: func(enumerator any) (any, error) {
			if enumerator != "enumerator" {
				panic("enumerator identity")
			}
			return f.keys[f.position], f.step("current")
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
				return nil, f.failure
			}
			return text, nil
		},
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			if attributes != "attributes" {
				panic("cached attributes")
			}
			return f.values[f.position], f.step("item:" + key.String())
		},
		AddAttribute: func(writer any, key int32, value legacy.Text) error {
			f.writer(writer)
			if err := f.step("add:" + strconv.Itoa(int(key))); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopWebControlIncrementWrite{kind: "enum", key: key, value: desktopWebControlIncrementText(value)})
			return nil
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text) error {
			f.writer(writer)
			if err := f.step("named:" + name.String()); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopWebControlIncrementWrite{kind: "named", name: desktopWebControlIncrementText(name), value: desktopWebControlIncrementText(value)})
			return nil
		},
		AddStyleAttribute: func(writer any, key int32, value legacy.Text) error {
			f.writer(writer)
			if err := f.step("style-attr:" + strconv.Itoa(int(key))); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopWebControlIncrementWrite{kind: "style", key: key, value: desktopWebControlIncrementText(value)})
			return nil
		},
		BeginEnumTag: func(writer any, key int32) error {
			f.writer(writer)
			if err := f.step("begin-enum:" + strconv.Itoa(int(key))); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopWebControlIncrementWrite{kind: "begin-enum", key: key})
			return nil
		},
		BeginNamedTag: func(writer any, name legacy.Text) error {
			f.writer(writer)
			if err := f.step("begin-name"); err != nil {
				return err
			}
			f.writes = append(f.writes, desktopWebControlIncrementWrite{kind: "begin-name", name: desktopWebControlIncrementText(name)})
			return nil
		},
		EndTag:         func(writer any) error { f.writer(writer); return f.step("end") },
		RenderChildren: func(control, writer any) error { f.control(control); f.writer(writer); return f.step("children") },
	}
	f.p.AddAttributesToRender = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return AddLinkDesktopWebControlAttributes(f.p)
	}
	f.p.RenderBeginTag = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopWebControlBeginTag(f.p)
	}
	f.p.RenderContents = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopWebControlContents(f.p)
	}
	f.p.RenderEndTag = func(control, writer any) error {
		f.control(control)
		f.writer(writer)
		return RenderLinkDesktopWebControlEndTag(f.p)
	}
	return f
}

func (f *desktopWebControlIncrementFixture) control(control any) {
	if control != "control" {
		panic("control identity")
	}
}
func (f *desktopWebControlIncrementFixture) writer(writer any) {
	if writer != "writer" {
		panic("writer identity")
	}
}
func (f *desktopWebControlIncrementFixture) step(stage string) error {
	f.trace = append(f.trace, stage)
	if len(f.trace)-1 == f.failOrdinal {
		return f.failure
	}
	return nil
}
func desktopWebControlIncrementTrace(t *testing.T, f *desktopWebControlIncrementFixture, want []string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("trace = %#v; want %#v", f.trace, want)
	}
}
func desktopWebControlIncrementMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopWebControlIncrementHas(f *desktopWebControlIncrementFixture, stage string) bool {
	for _, s := range f.trace {
		if s == stage {
			return true
		}
	}
	return false
}

func desktopWebControlIncrementFull() *desktopWebControlIncrementFixture {
	f := desktopWebControlIncrementFixtureNew()
	f.texts["ID"] = legacy.TextFromString("id")
	f.texts["ClientID"] = legacy.TextFromString("parent_id")
	f.texts["AccessKey"] = legacy.TextFromString("a")
	f.texts["ToolTip"] = legacy.TextFromString("tip")
	f.flags[4], f.flags[16], f.flags[8] = true, true, true
	f.booleans["Enabled"], f.booleans["ControlStyleCreated"] = false, true
	f.ints["TabIndex"] = -7
	f.tagKeys = []int32{76}
	f.emptyUnits["Width"] = false
	f.hasAttributes = true
	f.keys = []any{legacy.TextFromString("Z"), legacy.TextFromString("a")}
	f.values = []legacy.Text{legacy.TextFromString("one"), legacy.TextFromString("two")}
	return f
}

func desktopWebControlIncrementPrefixes(t *testing.T, makeFixture func() *desktopWebControlIncrementFixture, run func(LinkDesktopWebControlRenderSteps) error) {
	t.Helper()
	baseline := makeFixture()
	desktopWebControlIncrementMust(t, run(baseline.p))
	for i := range baseline.trace {
		t.Run(strconv.Itoa(i)+"-"+baseline.trace[i], func(t *testing.T) {
			f := makeFixture()
			f.failOrdinal = i
			if err := run(f.p); !errors.Is(err, f.failure) {
				t.Fatalf("failure = %v", err)
			}
			desktopWebControlIncrementTrace(t, f, baseline.trace[:i+1])
			committed := 0
			for _, stage := range baseline.trace[:i] {
				if strings.HasPrefix(stage, "add:") || strings.HasPrefix(stage, "named:") || strings.HasPrefix(stage, "style-attr:") || strings.HasPrefix(stage, "begin-enum:") || stage == "begin-name" {
					committed++
				}
			}
			var wantWrites []desktopWebControlIncrementWrite
			if committed != 0 {
				wantWrites = baseline.writes[:committed]
			}
			if !reflect.DeepEqual(f.writes, wantWrites) {
				t.Fatal("partial writer output changed")
			}
		})
	}
}

func TestLinkDesktopWebControlIncrementDefaultAttributes(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"text:ID", "flag:4", "bool:Enabled", "flag:16", "flag:8", "tag-key", "tag-key", "bool:ControlStyleCreated", "attr-state"})
	if len(f.writes) != 0 {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementAllAttributesOrder(t *testing.T) {
	f := desktopWebControlIncrementFull()
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"text:ID", "text:ClientID", "add:17", "flag:4", "text:AccessKey", "length", "add:0", "bool:Enabled", "add:13", "flag:16", "int:TabIndex", "invariant-info", "int-string:-7", "add:32", "flag:8", "text:ToolTip", "length", "add:34", "tag-key", "bool:RequiresLegacyRendering", "int:BorderStyle", "unit:BorderWidth", "unit-empty:BorderWidth", "unit:Height", "unit-empty:Height", "unit:Width", "unit-empty:Width", "style-attr:18", "bool:ControlStyleCreated", "style", "style-empty:style1", "style", "style-add:style2", "attr-state", "attributes", "keys", "enumerator", "move", "current", "cast", "item:Z", "named:Z", "move", "current", "cast", "item:a", "named:a", "move"})
	if len(f.writes) != 8 || f.writes[3].value.String() != "-7" || f.writes[5].kind != "style" {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementNullIDSkipsClient(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.texts["ClientID"] = legacy.TextFromString("not-used")
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if desktopWebControlIncrementHas(f, "text:ClientID") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementEmptyIDAddsNullClient(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.texts["ID"] = legacy.Text{}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 1 || f.writes[0].key != 17 || f.writes[0].value != nil {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementFlagsReadFresh(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.texts["ToolTip"] = legacy.TextFromString("tip")
	base := f.p.Boolean
	f.p.Boolean = func(control any, property string) (bool, error) {
		if property == "Enabled" {
			f.flags[8] = true
		}
		return base(control, property)
	}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 1 || f.writes[0].key != 34 {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementEmptyFlaggedText(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.flags[4], f.flags[8] = true, true
	f.texts["AccessKey"], f.texts["ToolTip"] = legacy.Text{}, legacy.Text{}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 0 {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementNullAccessKeyFailure(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.flags[4] = true
	if !errors.Is(AddLinkDesktopWebControlAttributes(f.p), f.failure) {
		t.Fatal("missing null Length failure")
	}
	desktopWebControlIncrementTrace(t, f, []string{"text:ID", "flag:4", "text:AccessKey", "length"})
}
func TestLinkDesktopWebControlIncrementNullToolTipKeepsDisabled(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.flags[8] = true
	f.booleans["Enabled"] = false
	if !errors.Is(AddLinkDesktopWebControlAttributes(f.p), f.failure) {
		t.Fatal("missing null tooltip failure")
	}
	if len(f.writes) != 1 || f.writes[0].key != 13 || f.trace[len(f.trace)-1] != "length" {
		t.Fatal(f.writes, f.trace)
	}
}
func TestLinkDesktopWebControlIncrementEnabledNotAncestorGate(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.booleans["IsEnabled"] = false
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 0 || desktopWebControlIncrementHas(f, "bool:IsEnabled") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementZeroTabIndexSkipsProvider(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.flags[16] = true
	f.p.InvariantInfo = nil
	f.p.Int32ToString = nil
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 0 {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementTabIndexSignedBoundary(t *testing.T) {
	for _, index := range []int32{-32768, 32767} {
		t.Run(strconv.Itoa(int(index)), func(t *testing.T) {
			f := desktopWebControlIncrementFixtureNew()
			f.flags[16] = true
			f.ints["TabIndex"] = index
			desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
			if len(f.writes) != 1 || f.writes[0].value.String() != strconv.Itoa(int(index)) {
				t.Fatal(f.writes)
			}
		})
	}
}
func TestLinkDesktopWebControlIncrementFirstSpanSkipsSecondTag(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{76, 2}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if f.tagReads != 1 || !desktopWebControlIncrementHas(f, "bool:RequiresLegacyRendering") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementSecondAnchorTriggersInline(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{2, 1}
	f.ints["BorderStyle"] = 1
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if f.tagReads != 2 || len(f.writes) != 1 || f.writes[0].key != 18 {
		t.Fatal(f.trace, f.writes)
	}
}
func TestLinkDesktopWebControlIncrementFirstAnchorIsNotCached(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{1, 2}
	f.ints["BorderStyle"] = 1
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 0 || desktopWebControlIncrementHas(f, "bool:RequiresLegacyRendering") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementLegacyInlineGate(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.booleans["RequiresLegacyRendering"], f.booleans["EnableLegacyRendering"] = true, true
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlDisplayInlineBlock(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"bool:RequiresLegacyRendering", "bool:EnableLegacyRendering"})
}
func TestLinkDesktopWebControlIncrementNonRequiredSkipsLegacyGetter(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.booleans["EnableLegacyRendering"] = true
	f.ints["BorderStyle"] = -1
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlDisplayInlineBlock(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"bool:RequiresLegacyRendering", "int:BorderStyle", "style-attr:18"})
}
func TestLinkDesktopWebControlIncrementUnitsShortCircuit(t *testing.T) {
	for _, property := range []string{"BorderWidth", "Height", "Width"} {
		t.Run(property, func(t *testing.T) {
			f := desktopWebControlIncrementFixtureNew()
			f.emptyUnits[property] = false
			desktopWebControlIncrementMust(t, AddLinkDesktopWebControlDisplayInlineBlock(f.p))
			want := []string{"bool:RequiresLegacyRendering", "int:BorderStyle"}
			for _, p := range []string{"BorderWidth", "Height", "Width"} {
				want = append(want, "unit:"+p, "unit-empty:"+p)
				if p == property {
					break
				}
			}
			want = append(want, "style-attr:18")
			desktopWebControlIncrementTrace(t, f, want)
		})
	}
}
func TestLinkDesktopWebControlIncrementEmptyUnitsNoInline(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.AddStyleAttribute = nil
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlDisplayInlineBlock(f.p))
	if len(f.writes) != 0 {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementInlineGetterCanCreateStyle(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{76}
	base := f.p.Unit
	f.p.Unit = func(control any, property string) (any, error) {
		f.booleans["ControlStyleCreated"] = true
		return base(control, property)
	}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if f.styleReads != 2 || !desktopWebControlIncrementHas(f, "style-add:style2") {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementEmptyStyleReadsOnce(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.booleans["ControlStyleCreated"] = true
	f.styleEmpty = true
	f.p.StyleAddAttributesToRender = nil
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if f.styleReads != 1 {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementAttributeEnumerationEmpty(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.hasAttributes = true
	f.p.Current = nil
	f.p.AddNamedAttribute = nil
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if f.position != 0 || f.trace[len(f.trace)-1] != "move" {
		t.Fatal(f.trace)
	}
}
func TestLinkDesktopWebControlIncrementAttributeRawOrderAndUTF16(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.hasAttributes = true
	f.keys = []any{legacy.TextFromString("id"), legacy.TextFromString("ID"), nil}
	f.values = []legacy.Text{legacy.Text{0xd800, 0, 0xdc00}, legacy.Text{}, nil}
	desktopWebControlIncrementMust(t, AddLinkDesktopWebControlAttributes(f.p))
	if len(f.writes) != 3 || !reflect.DeepEqual(f.writes[0].value, f.values[0]) || f.writes[1].value == nil || f.writes[2].name != nil || f.writes[2].value != nil {
		t.Fatal(f.writes)
	}
}
func TestLinkDesktopWebControlIncrementInvalidKeyCastRetainsPrefix(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.hasAttributes = true
	f.keys = []any{legacy.TextFromString("first"), int32(7)}
	f.values = []legacy.Text{legacy.TextFromString("value"), nil}
	if !errors.Is(AddLinkDesktopWebControlAttributes(f.p), f.failure) || len(f.writes) != 1 || f.trace[len(f.trace)-1] != "cast" {
		t.Fatal(f.trace, f.writes)
	}
}
func TestLinkDesktopWebControlIncrementStoredKeyIsRaw(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.storedKey = -999
	f.p.TagKey = nil
	key, err := GetLinkDesktopWebControlTagKey(f.p)
	desktopWebControlIncrementMust(t, err)
	if key != -999 {
		t.Fatal(key)
	}
	desktopWebControlIncrementTrace(t, f, []string{"field-key"})
}
func TestLinkDesktopWebControlIncrementTagNameEmptyIsCached(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.storedName = legacy.Text{}
	f.p.TagKey = nil
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name == nil || len(name) != 0 {
		t.Fatal(name)
	}
	desktopWebControlIncrementTrace(t, f, []string{"field-name", "field-name"})
}
func TestLinkDesktopWebControlIncrementTagNameFinalFieldIsFresh(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	reads := 0
	f.p.StoredTagName = func(control any) (legacy.Text, error) {
		reads++
		if reads == 1 {
			return legacy.TextFromString("initial"), f.step("field-name")
		}
		return legacy.TextFromString("final"), f.step("field-name")
	}
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name.String() != "final" {
		t.Fatal(name)
	}
}
func TestLinkDesktopWebControlIncrementTagNameZeroReturnsFreshField(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{0}
	base := f.p.TagKey
	f.p.TagKey = func(control any) (int32, error) { f.storedName = legacy.TextFromString("late"); return base(control) }
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name.String() != "late" {
		t.Fatal(name)
	}
	desktopWebControlIncrementTrace(t, f, []string{"field-name", "tag-key", "field-name"})
}
func TestLinkDesktopWebControlIncrementTagNameFormatFreshKey(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{76, -1}
	f.enumName = legacy.TextFromString("-1")
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name.String() != "-1" {
		t.Fatal(name)
	}
	desktopWebControlIncrementTrace(t, f, []string{"field-name", "tag-key", "tag-type", "tag-key", "box:-1", "format:-1", "invariant-culture", "lower", "store-name", "field-name"})
}
func TestLinkDesktopWebControlIncrementTagNameCacheWrittenAfterLower(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name.String() != "span" || f.storedName.String() != "span" {
		t.Fatal(name, f.storedName)
	}
	f.trace = nil
	f.p.TagKey = nil
	_, err = GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	desktopWebControlIncrementTrace(t, f, []string{"field-name", "field-name"})
}

func TestLinkDesktopWebControlIncrementTagTypeCanChangeSecondKey(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.tagKeys = []int32{76}
	f.p.HtmlTextWriterTagType = func() (any, error) { f.tagKeys = []int32{0}; return "tag-type", f.step("tag-type") }
	f.enumName = legacy.TextFromString("Unknown")
	name, err := GetLinkDesktopWebControlTagName(f.p)
	desktopWebControlIncrementMust(t, err)
	if name.String() != "unknown" || !desktopWebControlIncrementHas(f, "box:0") {
		t.Fatal(name, f.trace)
	}
}

func TestLinkDesktopWebControlIncrementTagNameCacheNotRolledBack(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	reads := 0
	f.p.StoredTagName = func(control any) (legacy.Text, error) {
		reads++
		if err := f.step("field-name"); err != nil {
			return nil, err
		}
		if reads == 2 {
			return nil, f.failure
		}
		return f.storedName, nil
	}
	_, err := GetLinkDesktopWebControlTagName(f.p)
	if !errors.Is(err, f.failure) || f.storedName.String() != "span" {
		t.Fatal(err, f.storedName, f.trace)
	}
}

func TestLinkDesktopWebControlIncrementTagNameFailedLowerDoesNotStore(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.StringToLower = func(value legacy.Text, culture any) (legacy.Text, error) { return nil, f.failure }
	_, err := GetLinkDesktopWebControlTagName(f.p)
	if !errors.Is(err, f.failure) || f.storedName != nil || desktopWebControlIncrementHas(f, "store-name") {
		t.Fatal(err, f.storedName, f.trace)
	}
}
func TestLinkDesktopWebControlIncrementBeginEnumAfterAttributes(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.AddAttributesToRender = func(control, writer any) error { f.tagKeys = []int32{777}; return f.step("override-attributes") }
	f.p.TagName = nil
	desktopWebControlIncrementMust(t, RenderLinkDesktopWebControlBeginTag(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"override-attributes", "tag-key", "begin-enum:777"})
}
func TestLinkDesktopWebControlIncrementBeginNamedPreservesNull(t *testing.T) {
	for _, name := range []legacy.Text{nil, {}, legacy.Text{0xd800}} {
		f := desktopWebControlIncrementFixtureNew()
		f.tagKeys = []int32{0}
		f.storedName = name
		f.p.AddAttributesToRender = func(control, writer any) error { return f.step("override-attributes") }
		f.p.BeginEnumTag = nil
		desktopWebControlIncrementMust(t, RenderLinkDesktopWebControlBeginTag(f.p))
		if len(f.writes) != 1 || !reflect.DeepEqual(f.writes[0].name, name) {
			t.Fatal(f.writes)
		}
		desktopWebControlIncrementTrace(t, f, []string{"override-attributes", "tag-key", "tag-name", "begin-name"})
	}
}
func TestLinkDesktopWebControlIncrementContentsDispatchesChildrenOnce(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.RenderContents = func(control, writer any) error { return f.failure }
	desktopWebControlIncrementMust(t, RenderLinkDesktopWebControlContents(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"children"})
}
func TestLinkDesktopWebControlIncrementRenderUsesVirtualStages(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.RenderBeginTag = func(control, writer any) error { f.control(control); f.writer(writer); return f.step("virtual-begin") }
	f.p.RenderContents = func(control, writer any) error { return f.step("virtual-contents") }
	f.p.RenderEndTag = func(control, writer any) error { return f.step("virtual-end") }
	desktopWebControlIncrementMust(t, RenderLinkDesktopWebControl(f.p))
	desktopWebControlIncrementTrace(t, f, []string{"virtual-begin", "virtual-contents", "virtual-end"})
}
func TestLinkDesktopWebControlIncrementRenderFailureDoesNotCloseTag(t *testing.T) {
	f := desktopWebControlIncrementFixtureNew()
	f.p.RenderContents = func(control, writer any) error { _ = f.step("failed-contents"); return f.failure }
	if !errors.Is(RenderLinkDesktopWebControl(f.p), f.failure) || desktopWebControlIncrementHas(f, "end") || len(f.writes) != 1 || f.writes[0].kind != "begin-enum" {
		t.Fatal(f.trace, f.writes)
	}
}
func TestLinkDesktopWebControlIncrementAttributesEveryFailurePrefix(t *testing.T) {
	desktopWebControlIncrementPrefixes(t, desktopWebControlIncrementFull, AddLinkDesktopWebControlAttributes)
}
func TestLinkDesktopWebControlIncrementInlineEveryFailurePrefix(t *testing.T) {
	desktopWebControlIncrementPrefixes(t, func() *desktopWebControlIncrementFixture {
		f := desktopWebControlIncrementFixtureNew()
		f.booleans["RequiresLegacyRendering"] = true
		f.emptyUnits["Width"] = false
		return f
	}, AddLinkDesktopWebControlDisplayInlineBlock)
}
func TestLinkDesktopWebControlIncrementTagNameEveryFailurePrefix(t *testing.T) {
	desktopWebControlIncrementPrefixes(t, desktopWebControlIncrementFixtureNew, func(p LinkDesktopWebControlRenderSteps) error {
		_, err := GetLinkDesktopWebControlTagName(p)
		return err
	})
}
func TestLinkDesktopWebControlIncrementBeginEveryFailurePrefix(t *testing.T) {
	for _, key := range []int32{0, 2} {
		t.Run(strconv.Itoa(int(key)), func(t *testing.T) {
			desktopWebControlIncrementPrefixes(t, func() *desktopWebControlIncrementFixture {
				f := desktopWebControlIncrementFixtureNew()
				f.tagKeys = []int32{key}
				return f
			}, RenderLinkDesktopWebControlBeginTag)
		})
	}
}
func TestLinkDesktopWebControlIncrementRenderEveryFailurePrefix(t *testing.T) {
	desktopWebControlIncrementPrefixes(t, desktopWebControlIncrementFull, RenderLinkDesktopWebControl)
}
func TestLinkDesktopWebControlIncrementMissingAdaptersStayPending(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*desktopWebControlIncrementFixture)
		run       func(LinkDesktopWebControlRenderSteps) error
	}{
		{"flag", func(f *desktopWebControlIncrementFixture) { f.p.WebControlFlag = nil }, AddLinkDesktopWebControlAttributes},
		{"id", func(f *desktopWebControlIncrementFixture) { f.p.Text = nil }, AddLinkDesktopWebControlAttributes},
		{"style", func(f *desktopWebControlIncrementFixture) {
			f.booleans["ControlStyleCreated"] = true
			f.p.ControlStyle = nil
		}, AddLinkDesktopWebControlAttributes},
		{"attribute-state", func(f *desktopWebControlIncrementFixture) { f.p.HasAttributeState = nil }, AddLinkDesktopWebControlAttributes},
		{"named-overload", func(f *desktopWebControlIncrementFixture) {
			f.hasAttributes = true
			f.keys = []any{legacy.TextFromString("name")}
			f.values = []legacy.Text{nil}
			f.p.AddNamedAttribute = nil
		}, AddLinkDesktopWebControlAttributes},
		{"inline", func(f *desktopWebControlIncrementFixture) { f.ints["BorderStyle"] = 1; f.p.AddStyleAttribute = nil }, AddLinkDesktopWebControlDisplayInlineBlock},
		{"begin-override", func(f *desktopWebControlIncrementFixture) { f.p.AddAttributesToRender = nil }, RenderLinkDesktopWebControlBeginTag},
		{"begin-enum", func(f *desktopWebControlIncrementFixture) { f.p.BeginEnumTag = nil }, RenderLinkDesktopWebControlBeginTag},
		{"begin-named", func(f *desktopWebControlIncrementFixture) { f.tagKeys = []int32{0}; f.p.BeginNamedTag = nil }, RenderLinkDesktopWebControlBeginTag},
		{"children", func(f *desktopWebControlIncrementFixture) { f.p.RenderChildren = nil }, RenderLinkDesktopWebControlContents},
		{"end", func(f *desktopWebControlIncrementFixture) { f.p.EndTag = nil }, RenderLinkDesktopWebControlEndTag},
		{"render-contents", func(f *desktopWebControlIncrementFixture) { f.p.RenderContents = nil }, RenderLinkDesktopWebControl},
		{"render-end", func(f *desktopWebControlIncrementFixture) { f.p.RenderEndTag = nil }, RenderLinkDesktopWebControl},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := desktopWebControlIncrementFixtureNew()
			c.configure(f)
			err := c.run(f.p)
			if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
				t.Fatalf("pending = %v", err)
			}
		})
	}
}
