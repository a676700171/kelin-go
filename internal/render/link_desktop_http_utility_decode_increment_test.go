package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic string/parser/writer/table providers; NOT CLR culture/parse oracles.
type desktopHtmlDecodeIncrementError struct{ kind string }

func (e *desktopHtmlDecodeIncrementError) Error() string { return e.kind }

type desktopHtmlDecodeIncrementBuilder struct{ output legacy.Text }
type desktopHtmlDecodeIncrementWriter struct {
	builder *desktopHtmlDecodeIncrementBuilder
}
type desktopHtmlDecodeIncrementFixture struct {
	p      LinkDesktopHtmlDecodeSteps
	events []string
	output legacy.Text
	ending []uint16
	hook   func(string) error
	parsed func(legacy.Text, *int32) (int32, error)
}

func (f *desktopHtmlDecodeIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopHtmlDecodeIncrementNew(t *testing.T) *desktopHtmlDecodeIncrementFixture {
	t.Helper()
	f := &desktopHtmlDecodeIncrementFixture{output: legacy.Text{}, ending: []uint16{';', '&'}}
	f.parsed = func(value legacy.Text, styles *int32) (int32, error) {
		if styles != nil {
			if *styles != 512 {
				t.Fatal(*styles)
			}
			switch value.String() {
			case "41":
				return 65, nil
			case "FFFFFFFF":
				return -1, nil
			case "110000":
				return 0x110000, nil
			}
		} else {
			switch value.String() {
			case "65":
				return 65, nil
			case "0":
				return 0, nil
			case "-1":
				return -1, nil
			case "65536":
				return 65536, nil
			case "128512":
				return 128512, nil
			case "2147483648":
				return 0, &desktopHtmlDecodeIncrementError{"OverflowException"}
			}
		}
		return 0, &desktopHtmlDecodeIncrementError{"FormatException"}
	}
	f.p = LinkDesktopHtmlDecodeSteps{
		StringIndexOfChar: func(value legacy.Text, ch uint16) (int32, error) {
			if ch != '&' {
				t.Fatal(ch)
			}
			if err := f.step("index"); err != nil {
				return 0, err
			}
			for i, v := range value {
				if v == ch {
					return int32(i), nil
				}
			}
			return -1, nil
		},
		StringIndexOfAny: func(value legacy.Text, characters any, start int32) (int32, error) {
			if err := f.step("index-any"); err != nil {
				return 0, err
			}
			for i := int(start); i < len(value); i++ {
				for _, ch := range characters.([]uint16) {
					if value[i] == ch {
						return int32(i), nil
					}
				}
			}
			return -1, nil
		},
		StringLength: func(value legacy.Text) (int32, error) { return int32(len(value)), f.step("length") },
		StringChar: func(value legacy.Text, index int32) (uint16, error) {
			if err := f.step("char"); err != nil {
				return 0, err
			}
			if index < 0 || index >= int32(len(value)) {
				return 0, &desktopHtmlDecodeIncrementError{"IndexOutOfRangeException"}
			}
			return value[index], nil
		},
		StringSubstring: func(value legacy.Text, start, count int32) (legacy.Text, error) {
			if err := f.step("substring-range"); err != nil {
				return nil, err
			}
			return append(legacy.Text{}, value[start:start+count]...), nil
		},
		StringSubstringFrom: func(value legacy.Text, start int32) (legacy.Text, error) {
			if err := f.step("substring-from"); err != nil {
				return nil, err
			}
			return append(legacy.Text{}, value[start:]...), nil
		},
		EndingCharacters: func() (any, error) { return f.ending, f.step("ending-field") },
		ParseInt32: func(value legacy.Text, styles *int32) (int32, error) {
			kind := "decimal"
			if styles != nil {
				kind = "hex"
			}
			if err := f.step("parse:" + kind); err != nil {
				return 0, err
			}
			return f.parsed(value, styles)
		},
		ExceptionMatches: func(err error, typ string) (bool, error) {
			if matchErr := f.step("catch:" + typ); matchErr != nil {
				return false, matchErr
			}
			e, ok := err.(*desktopHtmlDecodeIncrementError)
			return ok && (typ == "System."+e.kind || typ == "System.ArgumentException" && e.kind == "ArgumentNullException"), nil
		},
		EntityLookup: func(name legacy.Text) (uint16, error) {
			if err := f.step("lookup:" + name.String()); err != nil {
				return 0, err
			}
			switch name.String() {
			case "amp":
				return '&', nil
			case "lt":
				return '<', nil
			case "quot":
				return '"', nil
			}
			return 0, nil
		},
		NewStringBuilder: func() (any, error) {
			return &desktopHtmlDecodeIncrementBuilder{output: legacy.Text{}}, f.step("builder")
		},
		NewStringWriter: func(builder any) (any, error) {
			return &desktopHtmlDecodeIncrementWriter{builder.(*desktopHtmlDecodeIncrementBuilder)}, f.step("writer")
		},
		BuilderToString: func(builder any) (legacy.Text, error) {
			return append(legacy.Text{}, builder.(*desktopHtmlDecodeIncrementBuilder).output...), f.step("to-string")
		},
	}
	f.p.WriteText = func(writer any, value legacy.Text) error {
		if err := f.step("write-string"); err != nil {
			return err
		}
		if writer == nil {
			return &desktopHtmlDecodeIncrementError{"NullReferenceException"}
		}
		if w, ok := writer.(*desktopHtmlDecodeIncrementWriter); ok {
			w.builder.output = append(w.builder.output, value...)
		} else {
			f.output = append(f.output, value...)
		}
		return nil
	}
	f.p.WriteChar = func(writer any, value uint16) error {
		if err := f.step("write-char"); err != nil {
			return err
		}
		if writer == nil {
			return &desktopHtmlDecodeIncrementError{"NullReferenceException"}
		}
		if w, ok := writer.(*desktopHtmlDecodeIncrementWriter); ok {
			w.builder.output = append(w.builder.output, value)
		} else {
			f.output = append(f.output, value)
		}
		return nil
	}
	return f
}
func desktopHtmlDecodeIncrementTrace(t *testing.T, f *desktopHtmlDecodeIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func TestDesktopHtmlDecodeIncrementNullOverloadsTouchNothing(t *testing.T) {
	p := LinkDesktopHtmlDecodeSteps{}
	if value, err := DecodeLinkDesktopHtml(p, nil); value != nil || err != nil {
		t.Fatal(value, err)
	}
	if err := DecodeLinkDesktopHtmlTo(p, nil, nil); err != nil {
		t.Fatal(err)
	}
}
func TestDesktopHtmlDecodeIncrementNoAmpStringReturnsSameArray(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	input := legacy.Text{'<', 0xD800}
	value, err := DecodeLinkDesktopHtml(f.p, input)
	if err != nil || &value[0] != &input[0] {
		t.Fatal(value, err)
	}
	desktopHtmlDecodeIncrementTrace(t, f, "index")
}
func TestDesktopHtmlDecodeIncrementNoAmpWriterUsesStringEvenEmpty(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.Text{}, nil); err == nil {
		t.Fatal("nil writer accepted")
	}
	desktopHtmlDecodeIncrementTrace(t, f, "index", "write-string")
}
func TestDesktopHtmlDecodeIncrementMalformedNumericSkipsHash(t *testing.T) {
	for _, pair := range [][2]string{{"&#oops;", "&oops;"}, {"&#x;", "&x;"}, {"&#XGG;", "&XGG;"}, {"&#;", "&#;"}} {
		f := desktopHtmlDecodeIncrementNew(t)
		if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString(pair[0]), "writer"); err != nil || f.output.String() != pair[1] {
			t.Fatal(pair, err, f.output.String())
		}
	}
}
func TestDesktopHtmlDecodeIncrementNumericInt32TruncatesToOneRawChar(t *testing.T) {
	for _, pair := range []struct {
		input string
		want  uint16
	}{
		{"&#0;", 0}, {"&#-1;", 0xFFFF}, {"&#65536;", 0}, {"&#128512;", 0xF600}, {"&#xFFFFFFFF;", 0xFFFF}, {"&#X110000;", 0},
	} {
		f := desktopHtmlDecodeIncrementNew(t)
		if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString(pair.input), "writer"); err != nil || !reflect.DeepEqual(f.output, legacy.Text{pair.want}) {
			t.Fatal(pair, err, f.output)
		}
	}
}
func TestDesktopHtmlDecodeIncrementNumericOverflowPropagatesWithPrefix(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("pre&#2147483648;tail"), "writer")
	e, ok := err.(*desktopHtmlDecodeIncrementError)
	if !ok || e.kind != "OverflowException" || f.output.String() != "pre" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopHtmlDecodeIncrementNumericArgumentDerivedCaught(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	f.parsed = func(legacy.Text, *int32) (int32, error) {
		return 0, &desktopHtmlDecodeIncrementError{"ArgumentNullException"}
	}
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&#65;"), "writer"); err != nil || f.output.String() != "&65;" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopHtmlDecodeIncrementNumericSubstringInsideCatch(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	f.p.StringSubstringFrom = func(legacy.Text, int32) (legacy.Text, error) {
		return nil, &desktopHtmlDecodeIncrementError{"ArgumentNullException"}
	}
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&#65;"), "writer"); err != nil || f.output.String() != "&65;" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopHtmlDecodeIncrementEntityExtractionOutsideCatch(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	want := &desktopHtmlDecodeIncrementError{"ArgumentNullException"}
	f.p.StringSubstring = func(legacy.Text, int32, int32) (legacy.Text, error) { return nil, want }
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&#65;"), "writer"); err != want || len(f.output) != 0 {
		t.Fatal(err, f.output)
	}
	for _, stage := range f.events {
		if len(stage) >= 6 && stage[:6] == "catch:" {
			t.Fatal(stage)
		}
	}
}
func TestDesktopHtmlDecodeIncrementNamedUnknownUsesThreeWrites(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&apos;"), "writer"); err != nil || f.output.String() != "&apos;" {
		t.Fatal(err, f.output)
	}
	desktopHtmlDecodeIncrementTrace(t, f, "index", "length", "char", "ending-field", "index-any", "char", "substring-range", "length", "char", "lookup:apos", "write-char", "write-string", "write-char")
}
func TestDesktopHtmlDecodeIncrementKnownNamesAreCaseSensitiveAndSinglePass(t *testing.T) {
	for _, pair := range [][2]string{{"&amp;lt;", "&lt;"}, {"&AMP;", "&AMP;"}, {"&lt;", "<"}, {"&a&amp;", "&a&"}, {"&amp", "&amp"}, {"&;", "&;"}} {
		f := desktopHtmlDecodeIncrementNew(t)
		if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString(pair[0]), "writer"); err != nil || f.output.String() != pair[1] {
			t.Fatal(pair, err, f.output.String())
		}
	}
}
func TestDesktopHtmlDecodeIncrementStringBuilderWriterAndResultOrder(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	value, err := DecodeLinkDesktopHtml(f.p, legacy.TextFromString("&#65;"))
	if err != nil || value.String() != "A" || len(f.output) != 0 {
		t.Fatal(value, err, f.output)
	}
	if !reflect.DeepEqual(f.events[:4], []string{"index", "builder", "writer", "index"}) || f.events[len(f.events)-1] != "to-string" {
		t.Fatal(f.events)
	}
}
func TestDesktopHtmlDecodeIncrementWriterErrorIsNeverNumericCaught(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	want := &desktopHtmlDecodeIncrementError{"FormatException"}
	f.hook = func(stage string) error {
		if stage == "write-char" {
			return want
		}
		return nil
	}
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&#65;"), "writer"); err != want {
		t.Fatal(err)
	}
	for _, stage := range f.events {
		if len(stage) >= 6 && stage[:6] == "catch:" {
			t.Fatal(stage)
		}
	}
}
func TestDesktopHtmlDecodeIncrementUnknownWriteFailureKeepsPrefix(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	want := errors.New("synthetic string sink failure")
	f.hook = func(stage string) error {
		if stage == "write-string" {
			return want
		}
		return nil
	}
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&unknown;"), "writer"); err != want || f.output.String() != "&" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopHtmlDecodeIncrementEndingArrayLiveFieldIsNotHardcoded(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	f.ending = []uint16{'!'}
	if err := DecodeLinkDesktopHtmlTo(f.p, legacy.TextFromString("&amp;"), "writer"); err != nil || f.output.String() != "&amp;" {
		t.Fatal(err, f.output)
	}
	for _, stage := range f.events {
		if stage == "lookup:amp" {
			t.Fatal("ignored actual ending array")
		}
	}
}
func TestDesktopHtmlDecodeIncrementContentBindingRetainsVirtualInnerHtml(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	control := &struct{ value int }{3}
	calls := []string{}
	p := LinkDesktopHtmlContentRenderSteps{Control: control,
		InnerHtml: func(owner any) (legacy.Text, error) {
			if owner != control {
				t.Fatal(owner)
			}
			calls = append(calls, "inner")
			return legacy.TextFromString("&amp;"), nil
		},
		HasControls: func(any) (bool, error) { calls = append(calls, "has"); return true, nil },
	}
	p = LinkDesktopHtmlContentDecodeSteps(p, f.p)
	value, err := ReadLinkDesktopHtmlContainerInnerText(p)
	if err != nil || value.String() != "&" {
		t.Fatal(value, err)
	}
	if _, err := p.HasControls(control); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"inner", "has"}) {
		t.Fatal(calls)
	}
}
func TestDesktopHtmlDecodeIncrementTextWriterBindingExactOverloadsAndOwner(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	calls := []string{}
	writer := &struct{ marker int }{4}
	p := LinkDesktopHtmlDecodeTextWriterSteps(f.p, func(owner any, method, signature string, args ...any) error {
		if owner != writer || method != "Write" || len(args) != 1 {
			t.Fatal(owner, method, args)
		}
		calls = append(calls, signature)
		return nil
	})
	if err := DecodeLinkDesktopHtmlTo(p, legacy.TextFromString("&apos;"), writer); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"20010103", "2001010E", "20010103"}) {
		t.Fatal(calls)
	}
}

type desktopHtmlDecodeIncrementCharBox struct{ value uint16 }
type desktopHtmlDecodeIncrementTable struct{ values map[string]any }
type desktopHtmlDecodeIncrementEntityFixture struct {
	p                   LinkDesktopHtmlDecodeEntitySteps
	table, created      *desktopHtmlDecodeIncrementTable
	array, pendingArray []legacy.Text
	lock                any
	events              []string
	hook                func(string) error
	failure             error
}

func (f *desktopHtmlDecodeIncrementEntityFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopHtmlDecodeIncrementEntityNew(t *testing.T) *desktopHtmlDecodeIncrementEntityFixture {
	t.Helper()
	f := &desktopHtmlDecodeIncrementEntityFixture{
		array: []legacy.Text{legacy.TextFromString("&-amp"), legacy.TextFromString("\"-quot")},
		lock:  &struct{ marker int }{5}, failure: errors.New("synthetic entity failure"),
	}
	f.p = LinkDesktopHtmlDecodeEntitySteps{
		TableField: func() (any, error) {
			var value any
			if f.table != nil {
				value = f.table
			}
			return value, f.step("table")
		},
		StoreTable: func(table any) error {
			f.table = table.(*desktopHtmlDecodeIncrementTable)
			return f.step("store-table")
		},
		LockField:    func() (any, error) { value := f.lock; return value, f.step("lock") },
		MonitorEnter: func(lock any) error { return f.step("enter") },
		MonitorExit:  func(lock any) error { return f.step("exit") },
		NewHashtable: func() (any, error) {
			f.created = &desktopHtmlDecodeIncrementTable{values: map[string]any{}}
			return f.created, f.step("new-table")
		},
		EntitiesList: func() (any, error) { return f.array, f.step("list") },
		ArrayLength:  func(array any) (int32, error) { return int32(len(array.([]legacy.Text))), f.step("array-length") },
		StringElement: func(array any, index int32) (legacy.Text, error) {
			value := array.([]legacy.Text)[index]
			return value, f.step("array-item")
		},
		StringSubstringFrom: func(value legacy.Text, start int32) (legacy.Text, error) {
			return append(legacy.Text{}, value[start:]...), f.step("key")
		},
		StringChar: func(value legacy.Text, index int32) (uint16, error) { return value[index], f.step("char") },
		BoxChar:    func(value uint16) (any, error) { return desktopHtmlDecodeIncrementCharBox{value}, f.step("box") },
		HashtableSet: func(table any, key legacy.Text, value any) error {
			table.(*desktopHtmlDecodeIncrementTable).values[key.String()] = value
			return f.step("set:" + key.String())
		},
		HashtableGet: func(table any, key legacy.Text) (any, error) {
			if err := f.step("get:" + key.String()); err != nil {
				return nil, err
			}
			if table == nil {
				return nil, f.failure
			}
			return table.(*desktopHtmlDecodeIncrementTable).values[key.String()], nil
		},
		UnboxChar: func(value any) (uint16, error) {
			if err := f.step("unbox"); err != nil {
				return 0, err
			}
			box, ok := value.(desktopHtmlDecodeIncrementCharBox)
			if !ok {
				return 0, f.failure
			}
			return box.value, nil
		},
		NewObject: func() (any, error) { return &struct{ marker int }{6}, f.step("new-lock") },
		StoreLock: func(lock any) error { f.lock = lock; return f.step("store-lock") },
		NewStringArray: func(length int32) (any, error) {
			if length != 252 {
				t.Fatal(length)
			}
			f.pendingArray = make([]legacy.Text, length)
			return f.pendingArray, f.step("new-array")
		},
		EntityLiteral: func(index int32) (legacy.Text, error) {
			unit, name, err := LinkDesktopHtmlDecodeEntityLiteralDescriptor(index)
			if err != nil {
				return nil, err
			}
			value := append(legacy.Text{unit, '-'}, legacy.TextFromString(name)...)
			return value, f.step("literal:" + strconv.Itoa(int(index)))
		},
		SetStringElement: func(array any, index int32, value legacy.Text) error {
			array.([]legacy.Text)[index] = value
			return f.step("element:" + strconv.Itoa(int(index)))
		},
		StoreEntitiesList: func(array any) error { f.array = array.([]legacy.Text); return f.step("store-list") },
	}
	return f
}
func desktopHtmlDecodeIncrementEntityTrace(t *testing.T, f *desktopHtmlDecodeIncrementEntityFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func TestDesktopHtmlDecodeIncrementEntityLazyFillPublishExitFreshGet(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	value, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != nil || value != '&' || f.table != f.created {
		t.Fatal(value, err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "lock", "enter", "table", "new-table", "list",
		"array-length", "array-item", "key", "char", "box", "set:amp",
		"array-length", "array-item", "key", "char", "box", "set:quot",
		"array-length", "store-table", "exit", "table", "get:amp", "unbox")
}
func TestDesktopHtmlDecodeIncrementEntityExistingTableRereadWithoutLock(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	first := &desktopHtmlDecodeIncrementTable{values: map[string]any{"amp": desktopHtmlDecodeIncrementCharBox{'a'}}}
	second := &desktopHtmlDecodeIncrementTable{values: map[string]any{"amp": desktopHtmlDecodeIncrementCharBox{'b'}}}
	f.table = first
	f.hook = func(stage string) error {
		if stage == "table" {
			f.table = second
		}
		return nil
	}
	value, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != nil || value != 'b' {
		t.Fatal(value, err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "table", "get:amp", "unbox")
}
func TestDesktopHtmlDecodeIncrementEntityInsideLockHitStillExits(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	cached := &desktopHtmlDecodeIncrementTable{values: map[string]any{"amp": desktopHtmlDecodeIncrementCharBox{'c'}}}
	f.hook = func(stage string) error {
		if stage == "enter" {
			f.table = cached
		}
		return nil
	}
	value, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != nil || value != 'c' || f.created != nil {
		t.Fatal(value, err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "lock", "enter", "table", "exit", "table", "get:amp", "unbox")
}
func TestDesktopHtmlDecodeIncrementEntityEnterFailureDoesNotExit(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	f.hook = func(stage string) error {
		if stage == "enter" {
			return f.failure
		}
		return nil
	}
	_, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "lock", "enter")
}
func TestDesktopHtmlDecodeIncrementEntityFailureKeepsUnpublishedPartialTable(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	f.hook = func(stage string) error {
		if stage == "set:amp" {
			return f.failure
		}
		return nil
	}
	_, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != f.failure || f.table != nil || len(f.created.values) != 1 || f.events[len(f.events)-1] != "exit" {
		t.Fatal(err, f.table, f.events)
	}
}
func TestDesktopHtmlDecodeIncrementEntityExitOverridesFillFailure(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	exitErr := errors.New("synthetic exit error")
	f.hook = func(stage string) error {
		if stage == "key" {
			return f.failure
		}
		if stage == "exit" {
			return exitErr
		}
		return nil
	}
	_, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != exitErr || f.table != nil {
		t.Fatal(err, f.table)
	}
}
func TestDesktopHtmlDecodeIncrementEntityExitUsesCapturedLock(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	original := f.lock
	f.p.MonitorEnter = func(lock any) error {
		if lock != original {
			t.Fatal(lock)
		}
		f.lock = &struct{ marker int }{7}
		return nil
	}
	f.p.MonitorExit = func(lock any) error {
		if lock != original {
			t.Fatal(lock)
		}
		return nil
	}
	if _, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp")); err != nil {
		t.Fatal(err)
	}
}
func TestDesktopHtmlDecodeIncrementEntityFreshTableAfterExitCanBeNull(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	f.hook = func(stage string) error {
		if stage == "exit" {
			f.table = nil
		}
		return nil
	}
	_, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != f.failure || f.events[len(f.events)-1] != "get:amp" {
		t.Fatal(err, f.events)
	}
}
func TestDesktopHtmlDecodeIncrementEntityMissingReturnsZeroWrongBoxThrows(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	f.table = &desktopHtmlDecodeIncrementTable{values: map[string]any{"amp": int32(38)}}
	value, err := LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("missing"))
	if err != nil || value != 0 {
		t.Fatal(value, err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "table", "get:missing")
	f.events = nil
	_, err = LookupLinkDesktopHtmlEntity(f.p, legacy.TextFromString("amp"))
	if err != f.failure {
		t.Fatal(err)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "table", "table", "get:amp", "unbox")
}
func TestDesktopHtmlDecodeIncrementEntityCtor252OrderedLiteralsAndPublication(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	if err := InitializeLinkDesktopHtmlEntities(f.p); err != nil || len(f.array) != 252 || f.table != nil {
		t.Fatal(err, len(f.array))
	}
	if !reflect.DeepEqual(f.events[:5], []string{"new-lock", "store-lock", "new-array", "literal:0", "element:0"}) || f.events[len(f.events)-1] != "store-list" {
		t.Fatal(f.events[:5], f.events[len(f.events)-1])
	}
	for index, value := range f.array {
		ch, name, err := LinkDesktopHtmlDecodeEntityLiteralDescriptor(int32(index))
		want := append(legacy.Text{ch, '-'}, legacy.TextFromString(name)...)
		if err != nil || !reflect.DeepEqual(value, want) {
			t.Fatal(index, value, want, err)
		}
	}
}
func TestDesktopHtmlDecodeIncrementEntityCtorFailureRetainsLockNoListPublication(t *testing.T) {
	f := desktopHtmlDecodeIncrementEntityNew(t)
	original := f.array
	f.hook = func(stage string) error {
		if stage == "element:0" {
			return f.failure
		}
		return nil
	}
	if err := InitializeLinkDesktopHtmlEntities(f.p); err != f.failure || len(f.array) != len(original) || f.pendingArray[0] == nil {
		t.Fatal(err, f.array)
	}
	desktopHtmlDecodeIncrementEntityTrace(t, f, "new-lock", "store-lock", "new-array", "literal:0", "element:0")
}
func TestDesktopHtmlDecodeIncrementEndingCtorExactOrderAndOwner(t *testing.T) {
	var published any
	calls := []string{}
	p := LinkDesktopHtmlDecodeEndingCharacterSteps{
		NewCharArray: func(length int32) (any, error) {
			if length != 2 {
				t.Fatal(length)
			}
			calls = append(calls, "new")
			return make([]uint16, length), nil
		},
		SetCharElement: func(array any, index int32, ch uint16) error {
			calls = append(calls, strconv.Itoa(int(index)))
			array.([]uint16)[index] = ch
			return nil
		},
		StoreEndingCharacters: func(array any) error { published = array; calls = append(calls, "store"); return nil },
	}
	if err := InitializeLinkDesktopHtmlDecodeEndingCharacters(p); err != nil || !reflect.DeepEqual(published, []uint16{';', '&'}) || !reflect.DeepEqual(calls, []string{"new", "0", "1", "store"}) {
		t.Fatal(err, published, calls)
	}
}
func TestDesktopHtmlDecodeIncrementCompleteNamedTableSourceBinding(t *testing.T) {
	f := desktopHtmlDecodeIncrementNew(t)
	entity := desktopHtmlDecodeIncrementEntityNew(t)
	if err := InitializeLinkDesktopHtmlEntities(entity.p); err != nil {
		t.Fatal(err)
	}
	p := LinkDesktopHtmlDecodeWithEntities(f.p, entity.p)
	for _, pair := range []struct {
		input string
		want  legacy.Text
	}{
		{"&nbsp;", legacy.Text{160}}, {"&Alpha;", legacy.Text{0x0391}}, {"&alpha;", legacy.Text{0x03B1}}, {"&apos;", legacy.TextFromString("&apos;")},
	} {
		f.output = legacy.Text{}
		if err := DecodeLinkDesktopHtmlTo(p, legacy.TextFromString(pair.input), "writer"); err != nil || !reflect.DeepEqual(f.output, pair.want) {
			t.Fatal(pair, err, f.output)
		}
	}
}
func TestDesktopHtmlDecodeIncrementMissingHostOperationsStayPending(t *testing.T) {
	if _, err := DecodeLinkDesktopHtml(LinkDesktopHtmlDecodeSteps{}, legacy.Text{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if _, err := LookupLinkDesktopHtmlEntity(LinkDesktopHtmlDecodeEntitySteps{}, legacy.TextFromString("amp")); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	if err := InitializeLinkDesktopHtmlEntities(LinkDesktopHtmlDecodeEntitySteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
