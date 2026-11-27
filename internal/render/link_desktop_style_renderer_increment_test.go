package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Ordered tagged dictionaries/captures are synthetic tracing fixtures. They
// deliberately do not claim CLR HybridDictionary equality/order/Regex fidelity.
type desktopStyleIncrementKey struct {
	kind  string
	value int32
}
type desktopStyleIncrementEntry struct {
	key   any
	value legacy.Text
}
type desktopStyleIncrementDictionary struct {
	label       string
	insensitive bool
	entries     []desktopStyleIncrementEntry
}
type desktopStyleIncrementKeys struct {
	dictionary *desktopStyleIncrementDictionary
}
type desktopStyleIncrementEnumerator struct {
	dictionary *desktopStyleIncrementDictionary
	keys       bool
	position   int
}
type desktopStyleIncrementCaptures struct {
	label  string
	values []legacy.Text
}
type desktopStyleIncrementStringWriter struct{ output legacy.Text }
type desktopStyleIncrementCssWriter struct {
	inner *desktopStyleIncrementStringWriter
}
type desktopStyleIncrementHtmlWrite struct {
	target      any
	key         int32
	name, value legacy.Text
	enum        bool
}
type desktopStyleIncrementCssFixture struct {
	c                             *LinkDesktopCssStyleCollection
	host                          LinkDesktopCssStyleCollectionHost
	events                        []string
	hook                          func(string) error
	disposable                    map[string]bool
	newDictionaries               int
	capturesNames, capturesValues *desktopStyleIncrementCaptures
	matchSuccess                  bool
	state                         map[string]legacy.Text
	htmlWrites                    []desktopStyleIncrementHtmlWrite
	strings                       []*desktopStyleIncrementStringWriter
	lastArray                     *[]legacy.Text
}

func desktopStyleIncrementText(s string) legacy.Text { return legacy.TextFromString(s) }
func desktopStyleIncrementOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func desktopStyleIncrementCount(events []string, stage string) int {
	n := 0
	for _, e := range events {
		if e == stage {
			n++
		}
	}
	return n
}
func desktopStyleIncrementException(t *testing.T, err error, kind, parameter string) {
	t.Helper()
	var e *LinkDesktopHtmlTextWriterException
	if !errors.As(err, &e) || e.Kind != kind || e.Parameter != parameter {
		t.Fatalf("exception=%#v want=%s/%s", err, kind, parameter)
	}
}
func (f *desktopStyleIncrementCssFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopStyleIncrementKeyEqual(a, b any, insensitive bool) bool {
	at, aok := a.(legacy.Text)
	bt, bok := b.(legacy.Text)
	if aok && bok {
		if insensitive {
			return strings.EqualFold(at.String(), bt.String())
		}
		return reflect.DeepEqual(at, bt)
	}
	ak, aok := a.(desktopStyleIncrementKey)
	bk, bok := b.(desktopStyleIncrementKey)
	return aok && bok && ak == bk
}
func desktopStyleIncrementFind(d *desktopStyleIncrementDictionary, key any) int {
	for i, e := range d.entries {
		if desktopStyleIncrementKeyEqual(e.key, key, d.insensitive) {
			return i
		}
	}
	return -1
}
func desktopStyleIncrementCssNew(t *testing.T, state any) *desktopStyleIncrementCssFixture {
	t.Helper()
	f := &desktopStyleIncrementCssFixture{disposable: map[string]bool{}, state: map[string]legacy.Text{}, matchSuccess: true, capturesNames: &desktopStyleIncrementCaptures{label: "names", values: []legacy.Text{}}, capturesValues: &desktopStyleIncrementCaptures{label: "values", values: []legacy.Text{}}}
	helper := &LinkDesktopHtmlTextWriter{Host: LinkDesktopHtmlTextWriterHost{
		Sink: func(inner any, method, sig string, args ...any) error {
			target := inner.(*desktopStyleIncrementStringWriter)
			if err := f.step("sink:" + method + ":" + sig); err != nil {
				return err
			}
			if len(args) == 1 {
				switch value := args[0].(type) {
				case legacy.Text:
					target.output = append(target.output, value...)
				case uint16:
					target.output = append(target.output, value)
				}
			}
			return nil
		},
		CssStartsWith: func(value, prefix legacy.Text) (bool, error) {
			return linkDesktopHtmlWriterStartsOrdinal(value, prefix), nil
		},
		CssEndsWith: func(value legacy.Text, suffix uint16) (bool, error) {
			return len(value) > 0 && value[len(value)-1] == suffix, nil
		},
		Trim: func(value legacy.Text) (legacy.Text, error) {
			return desktopStyleIncrementText(strings.Trim(value.String(), " ")), nil
		},
		UrlPathEncode: func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}}
	f.host = LinkDesktopCssStyleCollectionHost{
		NewHybridDictionary: func(hasArg, insensitive bool) (any, error) {
			label := "new-int"
			if hasArg {
				label = "new-name"
				if !insensitive {
					t.Fatal("named dictionary not case insensitive")
				}
			} else if insensitive {
				t.Fatal("enum dictionary ctor unexpectedly takes bool")
			}
			if err := f.step(label); err != nil {
				return nil, err
			}
			f.newDictionaries++
			return &desktopStyleIncrementDictionary{label: label + ":" + string(rune('0'+f.newDictionaries)), insensitive: insensitive}, nil
		},
		DictionaryCount: func(dictionary any) (int32, error) {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("count:" + d.label); err != nil {
				return 0, err
			}
			return int32(len(d.entries)), nil
		},
		DictionaryItem: func(dictionary, key any) (any, error) {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("item:" + d.label); err != nil {
				return nil, err
			}
			i := desktopStyleIncrementFind(d, key)
			if i < 0 || d.entries[i].value == nil {
				return nil, nil
			}
			return d.entries[i].value, nil
		},
		DictionarySet: func(dictionary, key any, value legacy.Text) error {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("set:" + d.label); err != nil {
				return err
			}
			i := desktopStyleIncrementFind(d, key)
			if i < 0 {
				d.entries = append(d.entries, desktopStyleIncrementEntry{key: key, value: value})
			} else {
				d.entries[i].value = value
			}
			return nil
		},
		DictionaryRemove: func(dictionary, key any) error {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("remove:" + d.label); err != nil {
				return err
			}
			i := desktopStyleIncrementFind(d, key)
			if i >= 0 {
				d.entries = append(d.entries[:i], d.entries[i+1:]...)
			}
			return nil
		},
		DictionaryKeys: func(dictionary any) (any, error) {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("keys:" + d.label); err != nil {
				return nil, err
			}
			return &desktopStyleIncrementKeys{dictionary: d}, nil
		},
		DictionaryEnumerator: func(dictionary any) (any, error) {
			d := dictionary.(*desktopStyleIncrementDictionary)
			if err := f.step("enum:" + d.label); err != nil {
				return nil, err
			}
			return &desktopStyleIncrementEnumerator{dictionary: d, position: -1}, nil
		},
		EnumerableEnumerator: func(keys any) (any, error) {
			d := keys.(*desktopStyleIncrementKeys).dictionary
			if err := f.step("enum-keys:" + d.label); err != nil {
				return nil, err
			}
			return &desktopStyleIncrementEnumerator{dictionary: d, position: -1, keys: true}, nil
		},
		MoveNext: func(enumerator any) (bool, error) {
			e := enumerator.(*desktopStyleIncrementEnumerator)
			if err := f.step("move:" + e.dictionary.label); err != nil {
				return false, err
			}
			e.position++
			return e.position < len(e.dictionary.entries), nil
		},
		Current: func(enumerator any) (any, error) {
			e := enumerator.(*desktopStyleIncrementEnumerator)
			if err := f.step("current:" + e.dictionary.label); err != nil {
				return nil, err
			}
			if e.keys {
				return e.dictionary.entries[e.position].key, nil
			}
			return e.dictionary.entries[e.position], nil
		},
		UnboxDictionaryEntry: func(value any) (any, error) {
			if err := f.step("unbox-entry"); err != nil {
				return nil, err
			}
			if _, ok := value.(desktopStyleIncrementEntry); !ok {
				return nil, errors.New("synthetic entry cast")
			}
			return value, nil
		},
		EntryKey: func(entry any) (any, error) {
			if err := f.step("entry-key"); err != nil {
				return nil, err
			}
			return entry.(desktopStyleIncrementEntry).key, nil
		},
		EntryValue: func(entry any) (any, error) {
			if err := f.step("entry-value"); err != nil {
				return nil, err
			}
			value := entry.(desktopStyleIncrementEntry).value
			if value == nil {
				return nil, nil
			}
			return value, nil
		},
		AsDisposable: func(enumerator any) (any, error) {
			e := enumerator.(*desktopStyleIncrementEnumerator)
			if err := f.step("as-disposable:" + e.dictionary.label); err != nil {
				return nil, err
			}
			if on, ok := f.disposable[e.dictionary.label]; ok && !on {
				return nil, nil
			}
			return e, nil
		},
		Dispose: func(disposable any) error {
			return f.step("dispose:" + disposable.(*desktopStyleIncrementEnumerator).dictionary.label)
		},
		CastString: func(value any) (legacy.Text, error) {
			if err := f.step("cast-string"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			if text, ok := value.(legacy.Text); ok {
				return text, nil
			}
			return nil, errors.New("synthetic string cast")
		},
		BoxInt32: func(key int32) (any, error) {
			if err := f.step("box-int"); err != nil {
				return nil, err
			}
			return desktopStyleIncrementKey{kind: "int", value: key}, nil
		},
		BoxStyle: func(key int32) (any, error) {
			if err := f.step("box-style"); err != nil {
				return nil, err
			}
			return desktopStyleIncrementKey{kind: "enum", value: key}, nil
		},
		UnboxStyle: func(value any) (int32, error) {
			if err := f.step("unbox-style"); err != nil {
				return 0, err
			}
			key, ok := value.(desktopStyleIncrementKey)
			if !ok {
				return 0, errors.New("synthetic enum cast")
			}
			return key.value, nil
		},
		LowerInvariant: func(value legacy.Text) (legacy.Text, error) {
			if err := f.step("lower"); err != nil {
				return nil, err
			}
			return desktopStyleIncrementText(strings.ToLower(value.String())), nil
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if err := f.step("state-get:" + state.(string)); err != nil {
				return nil, err
			}
			value := f.state[state.(string)+":"+key.String()]
			if value == nil {
				return nil, nil
			}
			return value, nil
		},
		StateSet: func(state any, key, value legacy.Text) error {
			if err := f.step("state-set:" + state.(string)); err != nil {
				return err
			}
			f.state[state.(string)+":"+key.String()] = value
			return nil
		},
		StateRemove: func(state any, key legacy.Text) error {
			if err := f.step("state-remove:" + state.(string)); err != nil {
				return err
			}
			delete(f.state, state.(string)+":"+key.String())
			return nil
		},
		NewStringArray: func(length int32) (any, error) {
			if err := f.step("new-array"); err != nil {
				return nil, err
			}
			v := make([]legacy.Text, length)
			f.lastArray = &v
			return &v, nil
		},
		StringArraySet: func(array any, index int32, value legacy.Text) error {
			if err := f.step("array-set"); err != nil {
				return err
			}
			target := array.(*[]legacy.Text)
			if index < 0 || index >= int32(len(*target)) {
				return linkDesktopHtmlWriterIndexError()
			}
			(*target)[index] = value
			return nil
		},
		Regex: "regex",
		RegexMatch: func(regex any, value legacy.Text, start int32) (any, error) {
			if regex != "regex" || start != 0 {
				t.Fatal("regex identity/start")
			}
			if err := f.step("regex-match"); err != nil {
				return nil, err
			}
			return "match", nil
		},
		MatchSuccess: func(match any) (bool, error) {
			if err := f.step("match-success"); err != nil {
				return false, err
			}
			return f.matchSuccess, nil
		},
		MatchGroups: func(match any) (any, error) {
			if err := f.step("match-groups"); err != nil {
				return nil, err
			}
			return "groups", nil
		},
		GroupItem: func(groups any, name legacy.Text) (any, error) {
			if err := f.step("group:" + name.String()); err != nil {
				return nil, err
			}
			return name.String(), nil
		},
		GroupCaptures: func(group any) (any, error) {
			if err := f.step("captures:" + group.(string)); err != nil {
				return nil, err
			}
			if group == "stylename" {
				return f.capturesNames, nil
			}
			return f.capturesValues, nil
		},
		CaptureCount: func(captures any) (int32, error) {
			c := captures.(*desktopStyleIncrementCaptures)
			if err := f.step("capture-count:" + c.label); err != nil {
				return 0, err
			}
			return int32(len(c.values)), nil
		},
		CaptureItem: func(captures any, index int32) (any, error) {
			c := captures.(*desktopStyleIncrementCaptures)
			if err := f.step("capture-item:" + c.label); err != nil {
				return nil, err
			}
			if index < 0 || index >= int32(len(c.values)) {
				return nil, linkDesktopHtmlWriterIndexError()
			}
			return c.values[index], nil
		},
		CaptureToString: func(capture any) (legacy.Text, error) {
			if err := f.step("capture-string"); err != nil {
				return nil, err
			}
			return capture.(legacy.Text), nil
		},
		NewStringWriter: func() (any, error) {
			if err := f.step("new-string-writer"); err != nil {
				return nil, err
			}
			w := &desktopStyleIncrementStringWriter{output: legacy.Text{}}
			f.strings = append(f.strings, w)
			return w, nil
		},
		NewCssTextWriter: func(inner any) (any, error) {
			if err := f.step("new-css-writer"); err != nil {
				return nil, err
			}
			return &desktopStyleIncrementCssWriter{inner: inner.(*desktopStyleIncrementStringWriter)}, nil
		},
		StringWriterToString: func(inner any) (legacy.Text, error) {
			if err := f.step("string-writer-text"); err != nil {
				return nil, err
			}
			return inner.(*desktopStyleIncrementStringWriter).output, nil
		},
		CssWriteNamedAttribute: func(writer any, name, value legacy.Text) error {
			if err := f.step("css-named"); err != nil {
				return err
			}
			key, err := f.c.styleKey(name)
			if err != nil {
				return err
			}
			return helper.WriteCSSAttribute(writer.(*desktopStyleIncrementCssWriter).inner, key, name, value)
		},
		CssWriteStyleAttribute: func(writer any, key int32, value legacy.Text) error {
			if err := f.step("css-enum"); err != nil {
				return err
			}
			return helper.WriteCSSAttribute(writer.(*desktopStyleIncrementCssWriter).inner, key, linkDesktopCssCollectionStyleName(key), value)
		},
		HtmlAddNamedStyleAttribute: func(writer any, name, value legacy.Text) error {
			if err := f.step("html-named"); err != nil {
				return err
			}
			f.htmlWrites = append(f.htmlWrites, desktopStyleIncrementHtmlWrite{target: writer, name: name, value: value})
			if w, ok := writer.(*LinkDesktopHtmlTextWriter); ok {
				return w.AddNamedStyleAttribute(name, value)
			}
			return nil
		},
		HtmlAddStyleAttribute: func(writer any, key int32, value legacy.Text) error {
			if err := f.step("html-enum"); err != nil {
				return err
			}
			f.htmlWrites = append(f.htmlWrites, desktopStyleIncrementHtmlWrite{target: writer, key: key, value: value, enum: true})
			if w, ok := writer.(*LinkDesktopHtmlTextWriter); ok {
				return w.AddStyleAttribute(key, value)
			}
			return nil
		},
	}
	f.c = NewLinkDesktopCssStyleCollection(f.host, state)
	return f
}
func desktopStyleIncrementDictionaryNew(label string, entries ...desktopStyleIncrementEntry) *desktopStyleIncrementDictionary {
	return &desktopStyleIncrementDictionary{label: label, entries: entries}
}
func desktopStyleIncrementNamed(key, value string) desktopStyleIncrementEntry {
	return desktopStyleIncrementEntry{key: desktopStyleIncrementText(key), value: desktopStyleIncrementText(value)}
}
func desktopStyleIncrementEnum(key int32, value string) desktopStyleIncrementEntry {
	return desktopStyleIncrementEntry{key: desktopStyleIncrementKey{kind: "int", value: key}, value: desktopStyleIncrementText(value)}
}

type desktopStyleIncrementUnit struct {
	empty bool
	value float64
	text  legacy.Text
}
type desktopStyleIncrementColor struct {
	empty bool
	text  legacy.Text
}
type desktopStyleIncrementFont struct {
	names []legacy.Text
	size  *desktopStyleIncrementUnit
	flags map[string]bool
}
type desktopStyleIncrementFixture struct {
	css             *desktopStyleIncrementCssFixture
	p               LinkDesktopStyleRenderSteps
	bits            int32
	bitReads        int
	registered      []legacy.Text
	registeredReads int
	state           map[string]any
	currentState    string
	border          int32
	borderWidth     *desktopStyleIncrementUnit
	font            *desktopStyleIncrementFont
	events          []string
	hook            func(string) error
	writer          any
	attributes      []legacy.Text
}

func (f *desktopStyleIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopStyleIncrementNew(t *testing.T) *desktopStyleIncrementFixture {
	t.Helper()
	f := &desktopStyleIncrementFixture{css: desktopStyleIncrementCssNew(t, nil), state: map[string]any{}, currentState: "bag", registered: []legacy.Text{nil}, borderWidth: &desktopStyleIncrementUnit{empty: true}, font: &desktopStyleIncrementFont{names: []legacy.Text{}, size: &desktopStyleIncrementUnit{empty: true}, flags: map[string]bool{}}, writer: "html"}
	f.p = LinkDesktopStyleRenderSteps{
		Style: "style", Writer: f.writer, Resolver: "resolver", CollectionHost: f.css.host,
		SetBits: func(style any) (int32, error) {
			if style != "style" {
				t.Fatal("style owner")
			}
			if err := f.step("bits"); err != nil {
				return 0, err
			}
			f.bitReads++
			return f.bits, nil
		},
		ViewState: func(style any) (any, error) {
			if err := f.step("view-state"); err != nil {
				return nil, err
			}
			return f.currentState, nil
		},
		StateItem: func(state any, key legacy.Text) (any, error) {
			if err := f.step("item:" + state.(string) + ":" + key.String()); err != nil {
				return nil, err
			}
			return f.state[state.(string)+":"+key.String()], nil
		},
		CastString: func(value any) (legacy.Text, error) {
			if err := f.step("cast-string"); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, nil
			}
			text, ok := value.(legacy.Text)
			if !ok {
				return nil, errors.New("style synthetic string cast")
			}
			return text, nil
		},
		RegisteredCssClass: func(style any) (legacy.Text, error) {
			if err := f.step("registered"); err != nil {
				return nil, err
			}
			i := f.registeredReads
			f.registeredReads++
			if i >= len(f.registered) {
				i = len(f.registered) - 1
			}
			return f.registered[i], nil
		},
		Unbox: func(value any, typeName string) (any, error) {
			if err := f.step("unbox:" + typeName); err != nil {
				return nil, err
			}
			if value == nil {
				return nil, errors.New("synthetic unbox null")
			}
			return value, nil
		},
		ColorIsEmpty: func(color any) (bool, error) {
			if err := f.step("color-empty"); err != nil {
				return false, err
			}
			return color.(*desktopStyleIncrementColor).empty, nil
		},
		ColorToHtml: func(color any) (legacy.Text, error) {
			if err := f.step("color-html"); err != nil {
				return nil, err
			}
			return color.(*desktopStyleIncrementColor).text, nil
		},
		BorderStyle: func(style any) (int32, error) {
			if err := f.step("border-style"); err != nil {
				return 0, err
			}
			return f.border, nil
		},
		BorderWidth: func(style any) (any, error) {
			if err := f.step("border-width"); err != nil {
				return nil, err
			}
			return f.borderWidth, nil
		},
		UnitIsEmpty: func(unit any) (bool, error) {
			if err := f.step("unit-empty"); err != nil {
				return false, err
			}
			return unit.(*desktopStyleIncrementUnit).empty, nil
		},
		UnitValue: func(unit any) (float64, error) {
			if err := f.step("unit-value"); err != nil {
				return 0, err
			}
			return unit.(*desktopStyleIncrementUnit).value, nil
		},
		UnitToString: func(unit, provider any) (legacy.Text, error) {
			if provider != "invariant" {
				t.Fatal("wrong provider")
			}
			if err := f.step("unit-text"); err != nil {
				return nil, err
			}
			return unit.(*desktopStyleIncrementUnit).text, nil
		},
		InvariantCulture: func() (any, error) {
			if err := f.step("invariant"); err != nil {
				return nil, err
			}
			return "invariant", nil
		},
		Font: func(style any) (any, error) {
			if err := f.step("font"); err != nil {
				return nil, err
			}
			return f.font, nil
		},
		FontNames: func(font any) ([]legacy.Text, error) {
			if err := f.step("font-names"); err != nil {
				return nil, err
			}
			return font.(*desktopStyleIncrementFont).names, nil
		},
		FontSize: func(font any) (any, error) {
			if err := f.step("font-size"); err != nil {
				return nil, err
			}
			return font.(*desktopStyleIncrementFont).size, nil
		},
		FontUnitIsEmpty: func(size any) (bool, error) {
			if err := f.step("font-unit-empty"); err != nil {
				return false, err
			}
			return size.(*desktopStyleIncrementUnit).empty, nil
		},
		FontUnitToString: func(size, provider any) (legacy.Text, error) {
			if provider != "invariant" {
				t.Fatal("wrong font provider")
			}
			if err := f.step("font-unit-text"); err != nil {
				return nil, err
			}
			return size.(*desktopStyleIncrementUnit).text, nil
		},
		FontBoolean: func(font any, property string) (bool, error) {
			if err := f.step("font:" + property); err != nil {
				return false, err
			}
			return font.(*desktopStyleIncrementFont).flags[property], nil
		},
		InvariantCharToString: func(value uint16) (legacy.Text, error) {
			if err := f.step("char-invariant"); err != nil {
				return nil, err
			}
			return legacy.Text{value}, nil
		},
		AddWriterAttribute: func(writer any, key int32, value legacy.Text) error {
			if writer != f.p.Writer || key != 10 {
				t.Fatal("class writer/key")
			}
			if err := f.step("writer-class"); err != nil {
				return err
			}
			f.attributes = append(f.attributes, value)
			return nil
		},
	}
	return f
}
func desktopStyleIncrementFilled(t *testing.T, f *desktopStyleIncrementFixture) *LinkDesktopCssStyleCollection {
	t.Helper()
	collection, err := GetLinkDesktopStyleAttributes(f.p, f.p.Resolver)
	desktopStyleIncrementOK(t, err)
	return collection
}
func desktopStyleIncrementItems(t *testing.T, c *LinkDesktopCssStyleCollection) map[int32]legacy.Text {
	t.Helper()
	values := map[int32]legacy.Text{}
	if c.intTable != nil {
		for _, entry := range c.intTable.(*desktopStyleIncrementDictionary).entries {
			key := entry.key.(desktopStyleIncrementKey)
			if key.kind != "int" {
				t.Fatal("enum set not boxed Int32")
			}
			values[key.value] = entry.value
		}
	}
	return values
}

func TestDesktopStyleIncrementRegisteredClassSuppressesInline(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 2
	f.state["bag:CssClass"] = desktopStyleIncrementText("custom")
	f.registered = []legacy.Text{desktopStyleIncrementText("registered")}
	f.p.FillStyleAttributes = func(any, *LinkDesktopCssStyleCollection, any) error {
		t.Fatal("registered class eagerly built inline")
		return nil
	}
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributesForOwner(f.p))
	if len(f.attributes) != 1 || f.attributes[0].String() != "custom registered" || f.registeredReads != 2 {
		t.Fatal(f.attributes, f.registeredReads)
	}
}
func TestDesktopStyleIncrementRegisteredClassFreshNullAndEmptyGate(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.registered = []legacy.Text{desktopStyleIncrementText("gate"), nil}
	desktopStyleIncrementException(t, AddLinkDesktopStyleAttributesForOwner(f.p), "NullReferenceException", "")
	if len(f.attributes) != 0 {
		t.Fatal("null fresh class written")
	}
	g := desktopStyleIncrementNew(t)
	g.bits = 2
	g.state["bag:CssClass"] = desktopStyleIncrementText("own")
	g.registered = []legacy.Text{desktopStyleIncrementText("gate"), nil}
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributesForOwner(g.p))
	if g.attributes[0].String() != "own " {
		t.Fatal("Concat null normalized incorrectly", g.attributes)
	}
}
func TestDesktopStyleIncrementClassStateGetterNotProperty(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 2
	f.state["bag:CssClass"] = nil
	f.registered = []legacy.Text{desktopStyleIncrementText("r")}
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributesForOwner(f.p))
	if !reflect.DeepEqual(f.events, []string{"bits", "view-state", "item:bag:CssClass", "cast-string", "registered", "registered", "writer-class"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopStyleIncrementOneArgumentVirtualOwnerNull(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.p.AddAttributesToRender = func(style, writer, owner any) error {
		if style != "style" || writer != "html" || owner != nil {
			t.Fatal(style, writer, owner)
		}
		return nil
	}
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributes(f.p))
	if len(f.events) != 0 {
		t.Fatal("virtual wrapper executed base first")
	}
	f.p.AddAttributesToRender = nil
	f.p.FillStyleAttributes = func(style any, c *LinkDesktopCssStyleCollection, resolver any) error {
		if resolver != nil {
			t.Fatal("one-arg wrapper retained supplied resolver")
		}
		return nil
	}
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributes(f.p))
}
func TestDesktopStyleIncrementGetAttributesNewLocalCollectionVirtualFill(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	var captured *LinkDesktopCssStyleCollection
	f.p.FillStyleAttributes = func(style any, c *LinkDesktopCssStyleCollection, resolver any) error {
		if c.state != nil || c.style != nil || c.table != nil || c.intTable != nil || style != "style" || resolver != "resolver" {
			t.Fatal("wrong local ctor/fill owner")
		}
		captured = c
		return nil
	}
	c, err := GetLinkDesktopStyleAttributes(f.p, "resolver")
	desktopStyleIncrementOK(t, err)
	if c != captured {
		t.Fatal("filled collection replaced")
	}
}
func TestDesktopStyleIncrementFillCachedStateFreshBitsAndColorOrder(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 4 | 8 | 16
	f.state["bag:ForeColor"] = &desktopStyleIncrementColor{text: desktopStyleIncrementText("red")}
	f.state["bag:BackColor"] = &desktopStyleIncrementColor{text: desktopStyleIncrementText("blue")}
	f.state["bag:BorderColor"] = &desktopStyleIncrementColor{text: desktopStyleIncrementText("green")}
	f.hook = func(stage string) error {
		if stage == "color-html" {
			f.currentState = "other"
		}
		return nil
	}
	c := desktopStyleIncrementFilled(t, f)
	items := desktopStyleIncrementItems(t, c)
	if items[6].String() != "red" || items[0].String() != "blue" || items[3].String() != "green" || desktopStyleIncrementCount(f.events, "view-state") != 1 {
		t.Fatal(items, f.events)
	}
	want := []int32{6, 0, 3}
	got := []int32{}
	for _, entry := range c.intTable.(*desktopStyleIncrementDictionary).entries {
		got = append(got, entry.key.(desktopStyleIncrementKey).value)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("color enqueue order", got)
	}
	for _, event := range f.events {
		if strings.HasPrefix(event, "item:other:") {
			t.Fatal("state not cached", f.events)
		}
	}
}
func TestDesktopStyleIncrementEmptyColorAndLaterFailureKeepEarlier(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 4 | 8
	f.state["bag:ForeColor"] = &desktopStyleIncrementColor{text: desktopStyleIncrementText("red")}
	f.state["bag:BackColor"] = &desktopStyleIncrementColor{empty: true}
	c := desktopStyleIncrementFilled(t, f)
	if len(desktopStyleIncrementItems(t, c)) != 1 || desktopStyleIncrementCount(f.events, "color-html") != 1 {
		t.Fatal("empty color rendered")
	}
	fail := errors.New("back color read")
	f.hook = func(stage string) error {
		if stage == "item:bag:BackColor" {
			return fail
		}
		return nil
	}
	c = NewLinkDesktopCssStyleCollection(f.css.host, nil)
	if !errors.Is(FillLinkDesktopStyleAttributes(f.p, c, "ignored"), fail) || desktopStyleIncrementItems(t, c)[6].String() != "red" {
		t.Fatal("failed fill rolled back earlier CSS")
	}
}
func TestDesktopStyleIncrementBorderDefaultsAndCase(t *testing.T) {
	for _, test := range []struct {
		border int32
		empty  bool
		value  float64
		want   string
		has    bool
	}{{0, false, 2, "solid", true}, {0, false, 0, "", false}, {4, false, 2, "Solid", true}, {4, true, 0, "Solid", true}, {0, true, 0, "", false}, {1, true, 0, "None", true}} {
		f := desktopStyleIncrementNew(t)
		f.border = test.border
		f.borderWidth = &desktopStyleIncrementUnit{empty: test.empty, value: test.value, text: desktopStyleIncrementText("2px")}
		c := desktopStyleIncrementFilled(t, f)
		items := desktopStyleIncrementItems(t, c)
		value, has := items[4]
		if has != test.has || value.String() != test.want {
			t.Fatalf("border case=%#v items=%#v", test, items)
		}
		if test.empty && desktopStyleIncrementCount(f.events, "unit-value") != 0 {
			t.Fatal("empty unit read Value")
		}
	}
}
func TestDesktopStyleIncrementInvalidBorderAfterWidthAdd(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.border = 99
	f.borderWidth = &desktopStyleIncrementUnit{text: desktopStyleIncrementText("3px"), value: 3}
	c := NewLinkDesktopCssStyleCollection(f.css.host, nil)
	desktopStyleIncrementException(t, FillLinkDesktopStyleAttributes(f.p, c, nil), "IndexOutOfRangeException", "")
	if desktopStyleIncrementItems(t, c)[5].String() != "3px" || desktopStyleIncrementCount(f.events, "font") != 0 {
		t.Fatal("width mutation rollback or font read")
	}
}
func TestDesktopStyleIncrementFormatStringArrayNullSingleAndJoin(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	_, err := FormatLinkDesktopStyleStringArray(f.p, nil, ',')
	desktopStyleIncrementException(t, err, "NullReferenceException", "")
	got, err := FormatLinkDesktopStyleStringArray(f.p, []legacy.Text{}, ',')
	desktopStyleIncrementOK(t, err)
	if got == nil || len(got) != 0 {
		t.Fatal(got)
	}
	got, err = FormatLinkDesktopStyleStringArray(f.p, []legacy.Text{nil}, ',')
	desktopStyleIncrementOK(t, err)
	if got != nil {
		t.Fatal(got)
	}
	values := []legacy.Text{desktopStyleIncrementText("one"), nil, desktopStyleIncrementText("three")}
	f.p.InvariantCharToString = func(value uint16) (legacy.Text, error) {
		values[2] = desktopStyleIncrementText("changed")
		return legacy.Text{value}, nil
	}
	got, err = FormatLinkDesktopStyleStringArray(f.p, values, ',')
	desktopStyleIncrementOK(t, err)
	if got.String() != "one,,changed" {
		t.Fatal(got)
	}
}
func TestDesktopStyleIncrementFontNamesSizeAndFalseFlags(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 2048 | 4096
	f.font.names = []legacy.Text{desktopStyleIncrementText("A"), desktopStyleIncrementText("B")}
	f.font.size = &desktopStyleIncrementUnit{text: desktopStyleIncrementText("12pt")}
	c := desktopStyleIncrementFilled(t, f)
	items := desktopStyleIncrementItems(t, c)
	if items[7].String() != "A,B" || items[8].String() != "12pt" || items[10].String() != "normal" || items[9].String() != "normal" {
		t.Fatal(items)
	}
	if desktopStyleIncrementCount(f.events, "font") != 1 || desktopStyleIncrementCount(f.events, "char-invariant") != 1 || desktopStyleIncrementCount(f.events, "font-unit-text") != 1 {
		t.Fatal(f.events)
	}
}
func TestDesktopStyleIncrementFontNullNamesFailsBeforeSize(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.font.names = nil
	c := NewLinkDesktopCssStyleCollection(f.css.host, nil)
	desktopStyleIncrementException(t, FillLinkDesktopStyleAttributes(f.p, c, nil), "NullReferenceException", "")
	if desktopStyleIncrementCount(f.events, "font-size") != 0 {
		t.Fatal("size read after null array")
	}
}
func TestDesktopStyleIncrementFontCachedAcrossLaterOwnerChanges(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 2048
	f.font.flags["Bold"] = true
	old := f.font
	f.hook = func(stage string) error {
		if stage == "font-names" {
			f.font = &desktopStyleIncrementFont{names: []legacy.Text{}, size: &desktopStyleIncrementUnit{empty: true}, flags: map[string]bool{}}
		}
		return nil
	}
	c := desktopStyleIncrementFilled(t, f)
	if desktopStyleIncrementItems(t, c)[10].String() != "bold" || !old.flags["Bold"] {
		t.Fatal("font object read fresh instead of cached")
	}
}
func TestDesktopStyleIncrementDecorationWhitespaceAndShortCircuit(t *testing.T) {
	for _, flags := range []map[string]bool{{"Overline": true}, {"Strikeout": true}, {"Underline": true, "Overline": true, "Strikeout": true}} {
		f := desktopStyleIncrementNew(t)
		f.font.flags = flags
		c := desktopStyleIncrementFilled(t, f)
		value := desktopStyleIncrementItems(t, c)[12].String()
		want := ""
		if flags["Underline"] {
			want = "underline"
		}
		if flags["Overline"] {
			want += " overline"
		}
		if flags["Strikeout"] {
			want += " line-through"
		}
		if value != want || f.bitReads != 7 {
			t.Fatal("decoration trimmed or extra false-flag tests", value, f.bitReads)
		}
	}
	for _, mask := range []int32{8192, 16384, 32768} {
		f := desktopStyleIncrementNew(t)
		f.bits = mask
		c := desktopStyleIncrementFilled(t, f)
		if desktopStyleIncrementItems(t, c)[12].String() != "none" {
			t.Fatal("explicit false decoration omitted")
		}
		want := 8
		if mask == 16384 {
			want = 9
		}
		if mask == 32768 {
			want = 10
		}
		if f.bitReads != want {
			t.Fatal("none flags not short-circuited", f.bitReads, want)
		}
	}
}
func TestDesktopStyleIncrementDimensionsUseCachedStateAndInvariant(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 128 | 256
	f.state["bag:Height"] = &desktopStyleIncrementUnit{text: desktopStyleIncrementText("40%")}
	f.state["bag:Width"] = &desktopStyleIncrementUnit{text: desktopStyleIncrementText("80px")}
	c := desktopStyleIncrementFilled(t, f)
	items := desktopStyleIncrementItems(t, c)
	if items[11].String() != "40%" || items[13].String() != "80px" || desktopStyleIncrementCount(f.events, "invariant") != 2 || desktopStyleIncrementCount(f.events, "unbox:System.Web.UI.WebControls.Unit") != 2 {
		t.Fatal(items, f.events)
	}
}
func TestDesktopStyleIncrementDefaultReadsAllFontDecorationEvenNoBits(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	c := desktopStyleIncrementFilled(t, f)
	if c.table != nil || c.intTable != nil || desktopStyleIncrementCount(f.events, "border-style") != 1 || desktopStyleIncrementCount(f.events, "font:Underline") != 1 || desktopStyleIncrementCount(f.events, "font:Overline") != 1 || desktopStyleIncrementCount(f.events, "font:Strikeout") != 1 || desktopStyleIncrementCount(f.events, "font:Bold") != 0 {
		t.Fatal("eager skip changed base calls", f.events)
	}
}
func TestDesktopStyleIncrementMissingBasePrerequisiteRemainsPending(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.p.BorderWidth = nil
	c := NewLinkDesktopCssStyleCollection(f.css.host, nil)
	if err := FillLinkDesktopStyleAttributes(f.p, c, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if desktopStyleIncrementCount(f.events, "font") != 0 {
		t.Fatal("pending prerequisite skipped")
	}
}
func TestDesktopCssStyleIncrementSetValueOnlyClearsNamedTable(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	names := desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	ints := desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	f.c.table = names
	f.c.intTable = ints
	desktopStyleIncrementOK(t, f.c.SetValue(desktopStyleIncrementText("raw")))
	if f.c.table != nil || f.c.intTable != ints || f.c.style.String() != "raw" || len(f.events) != 0 {
		t.Fatal("SetValue cleared enum table or parsed")
	}
	desktopStyleIncrementOK(t, f.c.RenderHTML("html"))
	if len(f.htmlWrites) != 1 || f.htmlWrites[0].key != 6 || desktopStyleIncrementCount(f.events, "regex-match") != 0 {
		t.Fatal("Render auto parsed raw")
	}
}
func TestDesktopCssStyleIncrementRawValueRenderDoesNotParse(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	desktopStyleIncrementOK(t, f.c.SetValue(desktopStyleIncrementText("color:red")))
	f.c.Host.RegexMatch = nil
	f.c.Host.NewHybridDictionary = nil
	desktopStyleIncrementOK(t, f.c.RenderHTML("html"))
	desktopStyleIncrementOK(t, f.c.RenderCSS("css"))
	value, err := f.c.GetValue()
	desktopStyleIncrementOK(t, err)
	if value.String() != "color:red" || len(f.events) != 0 {
		t.Fatal("raw value rendered or reparsed")
	}
}
func TestDesktopCssStyleIncrementAddNameRejectsNullAndEmptyBeforeParse(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	for _, name := range []legacy.Text{nil, {}} {
		desktopStyleIncrementException(t, f.c.AddNamed(name, nil), "ArgumentNullException", "key")
	}
	if f.c.table != nil || len(f.events) != 0 {
		t.Fatal("invalid name allocated/parsed")
	}
}
func TestDesktopCssStyleIncrementAddStyleIntBoxAndNameRemovalEnumBox(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	desktopStyleIncrementOK(t, f.c.AddStyle(6, desktopStyleIncrementText("red")))
	f.events = nil
	desktopStyleIncrementOK(t, f.c.AddNamed(desktopStyleIncrementText("color"), desktopStyleIncrementText("blue")))
	if !reflect.DeepEqual(f.events, []string{"set:new-name:2", "lower", "box-style", "remove:new-int:1"}) {
		t.Fatal("boxed-key call chain", f.events)
	}
	if len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 1 {
		t.Fatal("synthetic typed keys were collapsed; this fixture is not a CLR equality oracle")
	}
	value, err := f.c.GetStyleItem(6)
	desktopStyleIncrementOK(t, err)
	if value.String() != "red" {
		t.Fatal(value)
	}
}
func TestDesktopCssStyleIncrementAddEnumInvalidKeyCommitsBeforeNameGate(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("old")
	desktopStyleIncrementOK(t, f.c.AddStyle(999, nil))
	if f.c.table != nil || f.c.style != nil || len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 1 || !reflect.DeepEqual(f.events, []string{"new-int", "box-int", "set:new-int:1"}) {
		t.Fatal("invalid enum skipped or parsed", f.events)
	}
}
func TestDesktopCssStyleIncrementParseAllocatesBeforeStateAndRetainsFailure(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, "s")
	old := desktopStyleIncrementDictionaryNew("old")
	f.c.table = old
	fail := errors.New("state cast")
	f.hook = func(stage string) error {
		if stage == "state-get:s" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.ParseString(), fail) || f.c.table == nil || f.c.table == old || f.c.table.(*desktopStyleIncrementDictionary).insensitive != true {
		t.Fatal("parse allocation rolled back")
	}
	if !reflect.DeepEqual(f.events, []string{"new-name", "state-get:s"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopCssStyleIncrementParseCapturesOrderedNotSplit(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("opaque-fixture")
	f.capturesNames.values = []legacy.Text{desktopStyleIncrementText(" a "), desktopStyleIncrementText("a"), desktopStyleIncrementText("a")}
	f.capturesValues.values = []legacy.Text{desktopStyleIncrementText("one;quoted"), legacy.Text{}, desktopStyleIncrementText("last")}
	desktopStyleIncrementOK(t, f.c.ParseString())
	d := f.c.table.(*desktopStyleIncrementDictionary)
	if len(d.entries) != 2 || d.entries[0].key.(legacy.Text).String() != " a " || d.entries[0].value.String() != "one;quoted" || d.entries[1].value.String() != "last" {
		t.Fatal("capture content normalized", d.entries)
	}
	if desktopStyleIncrementCount(f.events, "match-groups") != 2 || desktopStyleIncrementCount(f.events, "capture-count:names") != 4 {
		t.Fatal(f.events)
	}
}
func TestDesktopCssStyleIncrementParseFreshCaptureCountAndPartialFailure(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("raw")
	f.capturesNames.values = []legacy.Text{desktopStyleIncrementText("a")}
	f.capturesValues.values = []legacy.Text{desktopStyleIncrementText("1")}
	calls := 0
	f.hook = func(stage string) error {
		if strings.HasPrefix(stage, "set:new-name") {
			calls++
			if calls == 1 {
				f.capturesNames.values = append(f.capturesNames.values, desktopStyleIncrementText("b"))
				f.capturesValues.values = append(f.capturesValues.values, desktopStyleIncrementText("2"))
			}
		}
		return nil
	}
	desktopStyleIncrementOK(t, f.c.ParseString())
	if len(f.c.table.(*desktopStyleIncrementDictionary).entries) != 2 {
		t.Fatal("captures count snapshotted")
	}
	g := desktopStyleIncrementCssNew(t, nil)
	g.c.style = desktopStyleIncrementText("raw")
	g.capturesNames.values = []legacy.Text{desktopStyleIncrementText("a"), desktopStyleIncrementText("b")}
	g.capturesValues.values = []legacy.Text{desktopStyleIncrementText("1")}
	desktopStyleIncrementException(t, g.c.ParseString(), "IndexOutOfRangeException", "")
	if len(g.c.table.(*desktopStyleIncrementDictionary).entries) != 1 {
		t.Fatal("parse failure rolled back first capture")
	}
}
func TestDesktopCssStyleIncrementFailedRegexLeavesAllocatedEmptyTable(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("bad")
	f.matchSuccess = false
	desktopStyleIncrementOK(t, f.c.ParseString())
	if f.c.table == nil || len(f.c.table.(*desktopStyleIncrementDictionary).entries) != 0 || desktopStyleIncrementCount(f.events, "match-groups") != 0 {
		t.Fatal("unsuccessful match consumed captures")
	}
}
func TestDesktopCssStyleIncrementGetNameNullFallbackOnly(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("color", ""))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	value, err := f.c.GetNamedItem(desktopStyleIncrementText("color"))
	desktopStyleIncrementOK(t, err)
	if value == nil || len(value) != 0 || desktopStyleIncrementCount(f.events, "lower") != 0 {
		t.Fatal("empty named value incorrectly fell back")
	}
	f.c.table.(*desktopStyleIncrementDictionary).entries[0].value = nil
	f.events = nil
	value, err = f.c.GetNamedItem(desktopStyleIncrementText("color"))
	desktopStyleIncrementOK(t, err)
	if value.String() != "red" || desktopStyleIncrementCount(f.events, "box-int") != 1 {
		t.Fatal("null fallback missing", f.events)
	}
}
func TestDesktopCssStyleIncrementRemoveNamedNullDoesNothing(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementEntry{key: desktopStyleIncrementText("x")})
	f.c.style = desktopStyleIncrementText("cached")
	desktopStyleIncrementOK(t, f.c.RemoveNamed(desktopStyleIncrementText("x")))
	if len(f.c.table.(*desktopStyleIncrementDictionary).entries) != 1 || f.c.style.String() != "cached" || desktopStyleIncrementCount(f.events, "remove:names") != 0 {
		t.Fatal("Remove null-valued entry was changed")
	}
}
func TestDesktopCssStyleIncrementStateSetFailureDoesNotClearCaches(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, "s")
	table := desktopStyleIncrementDictionaryNew("names")
	f.c.table = table
	f.c.style = desktopStyleIncrementText("old")
	fail := errors.New("state set")
	f.hook = func(stage string) error {
		if stage == "state-set:s" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.SetValue(desktopStyleIncrementText("new")), fail) || f.c.table != table || f.c.style.String() != "old" {
		t.Fatal("SetValue failure cleared fields")
	}
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	if !errors.Is(f.c.RemoveStyle(6), fail) || len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 0 || f.c.style.String() != "old" {
		t.Fatal("remove mutation rollback/cache cleanup")
	}
}
func TestDesktopCssStyleIncrementClearFailureLeavesStyleButClearsTables(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, "s")
	f.c.table = desktopStyleIncrementDictionaryNew("names")
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints")
	f.c.style = desktopStyleIncrementText("old")
	fail := errors.New("remove state")
	f.hook = func(stage string) error {
		if stage == "state-remove:s" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.Clear(), fail) || f.c.table != nil || f.c.intTable != nil || f.c.style.String() != "old" {
		t.Fatal("Clear failure transactionally rolled back")
	}
}
func TestDesktopCssStyleIncrementRenderNamedThenEnumAndFinally(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	desktopStyleIncrementOK(t, f.c.RenderHTML("html"))
	if len(f.htmlWrites) != 2 || f.htmlWrites[0].enum || !f.htmlWrites[1].enum || f.htmlWrites[0].target != "html" || f.htmlWrites[1].key != 6 {
		t.Fatal(f.htmlWrites)
	}
	disposeIndex := -1
	intCountIndex := -1
	for i, event := range f.events {
		if event == "dispose:names" {
			disposeIndex = i
		}
		if event == "count:ints" {
			intCountIndex = i
		}
	}
	if disposeIndex < 0 || intCountIndex <= disposeIndex {
		t.Fatal("enum phase started before named finally", f.events)
	}
}
func TestDesktopCssStyleIncrementRenderErrorDisposeReplacesAndStopsNext(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	body := errors.New("body")
	cleanup := errors.New("cleanup")
	f.hook = func(stage string) error {
		if stage == "html-named" {
			return body
		}
		if stage == "dispose:names" {
			return cleanup
		}
		return nil
	}
	if !errors.Is(f.c.RenderHTML("html"), cleanup) || desktopStyleIncrementCount(f.events, "count:ints") != 0 {
		t.Fatal("finally error/second phase")
	}
}
func TestDesktopCssStyleIncrementEnumeratorAcquireFailureNotDisposed(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	fail := errors.New("acquire")
	f.hook = func(stage string) error {
		if stage == "enum:names" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.RenderHTML("html"), fail) || desktopStyleIncrementCount(f.events, "as-disposable:names") != 0 {
		t.Fatal("acquisition entered protected region")
	}
}
func TestDesktopCssStyleIncrementNonDisposableKeepsOriginalFailure(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	f.disposable["names"] = false
	fail := errors.New("cast")
	f.hook = func(stage string) error {
		if stage == "cast-string" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.RenderHTML("html"), fail) || desktopStyleIncrementCount(f.events, "dispose:names") != 0 || desktopStyleIncrementCount(f.events, "entry-value") != 0 {
		t.Fatal("cast/disposable order")
	}
}
func TestDesktopCssStyleIncrementRenderFreshEnumFieldAfterCleanup(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	old := desktopStyleIncrementDictionaryNew("old", desktopStyleIncrementEnum(6, "old"))
	fresh := desktopStyleIncrementDictionaryNew("fresh", desktopStyleIncrementEnum(6, "new"))
	f.c.intTable = old
	f.hook = func(stage string) error {
		if stage == "dispose:names" {
			f.c.intTable = fresh
		}
		return nil
	}
	desktopStyleIncrementOK(t, f.c.RenderHTML("html"))
	if f.htmlWrites[1].value.String() != "new" || desktopStyleIncrementCount(f.events, "count:old") != 0 {
		t.Fatal("enum table snapshotted")
	}
}
func TestDesktopCssStyleIncrementGetKeysIdentityOrNewArrayAndTwoFinally(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	names := desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("custom", "v"))
	f.c.table = names
	value, err := f.c.GetKeys()
	desktopStyleIncrementOK(t, err)
	if value.(*desktopStyleIncrementKeys).dictionary != names || desktopStyleIncrementCount(f.events, "new-array") != 0 {
		t.Fatal("named keys identity replaced")
	}
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	f.events = nil
	value, err = f.c.GetKeys()
	desktopStyleIncrementOK(t, err)
	keys := *value.(*[]legacy.Text)
	if len(keys) != 2 || keys[0].String() != "custom" || keys[1].String() != "color" || desktopStyleIncrementCount(f.events, "dispose:names") != 1 || desktopStyleIncrementCount(f.events, "dispose:ints") != 1 {
		t.Fatal(keys, f.events)
	}
}
func TestDesktopCssStyleIncrementGetKeysOverflowKeepsWrittenArray(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	names := desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("one", "1"))
	ints := desktopStyleIncrementDictionaryNew("ints")
	f.c.table = names
	f.c.intTable = ints
	f.hook = func(stage string) error {
		if stage == "enum-keys:ints" {
			ints.entries = append(ints.entries, desktopStyleIncrementEnum(6, "red"))
		}
		return nil
	}
	_, err := f.c.GetKeys()
	desktopStyleIncrementException(t, err, "IndexOutOfRangeException", "")
	if f.lastArray == nil || (*f.lastArray)[0].String() != "one" || desktopStyleIncrementCount(f.events, "dispose:ints") != 1 {
		t.Fatal("array partial output/finally lost")
	}
}
func TestDesktopCssStyleIncrementBuildStringEmptyIsNullNoWriter(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names")
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints")
	value, err := f.c.BuildString()
	desktopStyleIncrementOK(t, err)
	if value != nil || len(f.strings) != 0 {
		t.Fatal("empty collection became empty string/writer")
	}
}
func TestDesktopCssStyleIncrementBuildStringAndGetValueCache(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("custom", "x"))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	value, err := f.c.GetValue()
	desktopStyleIncrementOK(t, err)
	if value.String() != "custom:x;color:red;" || len(f.strings) != 1 {
		t.Fatal(value)
	}
	f.events = nil
	value, err = f.c.GetValue()
	desktopStyleIncrementOK(t, err)
	if value.String() != "custom:x;color:red;" || len(f.events) != 0 {
		t.Fatal("cache rebuilt")
	}
}
func TestDesktopCssStyleIncrementStateCommitTargetCapturedBeforeBuild(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, "old")
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	f.c.style = desktopStyleIncrementText("cached")
	f.hook = func(stage string) error {
		if stage == "new-string-writer" {
			f.c.state = "fresh"
		}
		return nil
	}
	desktopStyleIncrementOK(t, f.c.AddNamed(desktopStyleIncrementText("y"), desktopStyleIncrementText("2")))
	if f.state["old:style"].String() != "x:1;y:2;" || f.state["fresh:style"] != nil || f.c.style != nil {
		t.Fatal("state target reloaded after BuildString")
	}
}
func TestDesktopCssStyleIncrementCurrentStateValueDoesNotBuild(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, "s")
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	f.state["s:style"] = desktopStyleIncrementText("current")
	value, err := f.c.GetValue()
	desktopStyleIncrementOK(t, err)
	if value.String() != "current" || len(f.strings) != 0 || !reflect.DeepEqual(f.events, []string{"state-get:s", "cast-string"}) {
		t.Fatal(f.events)
	}
}
func TestDesktopStyleIncrementConcreteWriterEndToEndSourceContract(t *testing.T) {
	f := desktopStyleIncrementNew(t)
	f.bits = 4 | 2048
	f.state["bag:ForeColor"] = &desktopStyleIncrementColor{text: desktopStyleIncrementText("red")}
	f.font.flags["Bold"] = true
	f.borderWidth = &desktopStyleIncrementUnit{text: desktopStyleIncrementText("1px"), value: 1}
	output := legacy.Text{}
	writer, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		LowerInvariant: func(value legacy.Text) (legacy.Text, error) {
			return desktopStyleIncrementText(strings.ToLower(value.String())), nil
		},
		HtmlAttributeEncode: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		Sink: func(inner any, method, sig string, args ...any) error {
			if inner != "inner" {
				t.Fatal("inner identity")
			}
			if len(args) == 1 {
				switch v := args[0].(type) {
				case legacy.Text:
					output = append(output, v...)
				case uint16:
					output = append(output, v)
				}
			}
			return nil
		},
	}, "inner", legacy.Text{9}, false)
	desktopStyleIncrementOK(t, err)
	f.p.Writer = writer
	desktopStyleIncrementOK(t, AddLinkDesktopStyleAttributesForOwner(f.p))
	if writer.styleCount != 4 {
		t.Fatal("fill -> collection -> concrete writer queue missing", writer.styleCount)
	}
	desktopStyleIncrementOK(t, writer.RenderBeginTag(76))
	desktopStyleIncrementOK(t, writer.RenderEndTag())
	if output.String() != "<span style=\"color:red;border-width:1px;border-style:solid;font-weight:bold;\"></span>" {
		t.Fatal(output.String())
	}
}

func TestDesktopCssStyleIncrementMissingCaptureAdapterKeepsEarlierCalls(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("raw")
	f.c.Host.GroupCaptures = nil
	if err := f.c.ParseString(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if desktopStyleIncrementCount(f.events, "match-groups") != 1 || desktopStyleIncrementCount(f.events, "group:stylename") != 1 || f.c.table == nil {
		t.Fatal("missing adapter skipped earlier operations", f.events)
	}
}

func TestDesktopCssStyleIncrementNilConstructorOwnerRemainsPending(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.Host.NewHybridDictionary = func(bool, bool) (any, error) { return nil, nil }
	if err := f.c.AddStyle(6, nil); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if f.c.intTable != nil || desktopStyleIncrementCount(f.events, "box-int") != 0 {
		t.Fatal("invalid constructor owner consumed key")
	}
	if err := f.c.ParseString(); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopCssStyleIncrementRenderCountThenFreshEnumeratorTarget(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	old := desktopStyleIncrementDictionaryNew("old", desktopStyleIncrementNamed("x", "old"))
	fresh := desktopStyleIncrementDictionaryNew("fresh", desktopStyleIncrementNamed("y", "new"))
	f.c.table = old
	f.hook = func(stage string) error {
		if stage == "count:old" {
			f.c.table = fresh
		}
		return nil
	}
	desktopStyleIncrementOK(t, f.c.RenderHTML("html"))
	if len(f.htmlWrites) != 1 || f.htmlWrites[0].name.String() != "y" || desktopStyleIncrementCount(f.events, "enum:old") != 0 {
		t.Fatal("count target was reused for enumerator", f.events)
	}
}

func TestDesktopCssStyleIncrementGetCountParseThenUncheckedSum(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	desktopStyleIncrementOK(t, f.c.AddStyle(999, desktopStyleIncrementText("v")))
	if f.c.table != nil {
		t.Fatal("invalid enum unexpectedly parsed named table")
	}
	count, err := f.c.GetCount()
	desktopStyleIncrementOK(t, err)
	if count != 1 || f.c.table == nil || desktopStyleIncrementCount(f.events, "new-name") != 1 {
		t.Fatal("Count did not materialize named dictionary")
	}
	f.c.Host.DictionaryCount = func(dictionary any) (int32, error) {
		if dictionary == f.c.table {
			return 2147483647, nil
		}
		return 1, nil
	}
	count, err = f.c.GetCount()
	desktopStyleIncrementOK(t, err)
	if count != -2147483648 {
		t.Fatal("unchecked Int32 addition widened", count)
	}
}

func TestDesktopCssStyleIncrementNamedBoxFailureKeepsWrittenNameAndCache(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names")
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	f.c.style = desktopStyleIncrementText("cached")
	fail := errors.New("box enum")
	f.hook = func(stage string) error {
		if stage == "box-style" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.AddNamed(desktopStyleIncrementText("color"), desktopStyleIncrementText("blue")), fail) {
		t.Fatal("box failure lost")
	}
	if len(f.c.table.(*desktopStyleIncrementDictionary).entries) != 1 || f.c.style.String() != "cached" || len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 1 {
		t.Fatal("named insertion rolled back or cache cleared early")
	}
}

func TestDesktopCssStyleIncrementEnumParseFailureKeepsNumericMutation(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.style = desktopStyleIncrementText("raw")
	fail := errors.New("regex adapter")
	f.hook = func(stage string) error {
		if stage == "regex-match" {
			return fail
		}
		return nil
	}
	if !errors.Is(f.c.AddStyle(6, desktopStyleIncrementText("red")), fail) {
		t.Fatal("parse failure lost")
	}
	if len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 1 || f.c.table == nil || f.c.style.String() != "raw" {
		t.Fatal("enum add/parse failure mutation order")
	}
}

func TestDesktopCssStyleIncrementGetKeysSecondAcquireFailureAfterFirstFinally(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("one", "1"))
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", desktopStyleIncrementEnum(6, "red"))
	fail := errors.New("second keys acquire")
	f.hook = func(stage string) error {
		if stage == "enum-keys:ints" {
			return fail
		}
		return nil
	}
	if _, err := f.c.GetKeys(); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if desktopStyleIncrementCount(f.events, "dispose:names") != 1 || desktopStyleIncrementCount(f.events, "as-disposable:ints") != 0 || f.lastArray == nil || (*f.lastArray)[0].String() != "one" {
		t.Fatal("second acquisition entered finally or erased first writes", f.events)
	}
}

func TestDesktopCssStyleIncrementBuildFailureDoesNotDisposeStringWriter(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	f.c.table = desktopStyleIncrementDictionaryNew("names", desktopStyleIncrementNamed("x", "1"))
	fail := errors.New("css ctor")
	f.hook = func(stage string) error {
		if stage == "new-css-writer" {
			return fail
		}
		return nil
	}
	if _, err := f.c.BuildString(); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if len(f.strings) != 1 || desktopStyleIncrementCount(f.events, "enum:names") != 0 || f.c.style != nil {
		t.Fatal("BuildString changed ctor ordering or cached failure")
	}
}

func TestDesktopCssStyleIncrementConcreteWriterQueueFailureRunsFinally(t *testing.T) {
	f := desktopStyleIncrementCssNew(t, nil)
	entries := []desktopStyleIncrementEntry{}
	for key := int32(0); key < 21; key++ {
		entries = append(entries, desktopStyleIncrementEnum(key, "v"))
	}
	f.c.intTable = desktopStyleIncrementDictionaryNew("ints", entries...)
	writer, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter:        func(any) (any, error) { return nil, nil },
		HtmlAttributeEncode: func(value legacy.Text) (legacy.Text, error) { return value, nil },
	}, "inner", legacy.Text{9}, false)
	desktopStyleIncrementOK(t, err)
	desktopStyleIncrementException(t, f.c.RenderHTML(writer), "IndexOutOfRangeException", "")
	if writer.styleCount != 20 || len(f.c.intTable.(*desktopStyleIncrementDictionary).entries) != 21 || desktopStyleIncrementCount(f.events, "dispose:ints") != 1 {
		t.Fatal("collection render swallowed writer queue error or skipped finally")
	}
}
