package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic raw arrays/builders and callbacks, not a CLR object/state oracle.
type desktopDataBoundLiteralIncrementArray struct {
	name   string
	values []legacy.Text
}
type desktopDataBoundLiteralIncrementControl struct {
	static, bound *desktopDataBoundLiteralIncrementArray
}
type desktopDataBoundLiteralIncrementBuilder struct{ text legacy.Text }
type desktopDataBoundLiteralIncrementFixture struct {
	p            LinkDesktopDataBoundLiteralRenderSteps
	control      *desktopDataBoundLiteralIncrementControl
	s, b         *desktopDataBoundLiteralIncrementArray
	builder      *desktopDataBoundLiteralIncrementBuilder
	appendReturn any
	events       []string
	writes       []legacy.Text
	output       legacy.Text
	hook         func(string) error
	failure      error
}

func (f *desktopDataBoundLiteralIncrementFixture) step(stage string) error {
	f.events = append(f.events, stage)
	if f.hook != nil {
		return f.hook(stage)
	}
	return nil
}
func desktopDataBoundLiteralIncrementNew(t *testing.T) *desktopDataBoundLiteralIncrementFixture {
	t.Helper()
	f := &desktopDataBoundLiteralIncrementFixture{
		s: &desktopDataBoundLiteralIncrementArray{name: "S"}, b: &desktopDataBoundLiteralIncrementArray{name: "B"},
		output: legacy.Text{}, failure: errors.New("synthetic DataBoundLiteral failure"),
	}
	f.control = &desktopDataBoundLiteralIncrementControl{static: f.s, bound: f.b}
	field := func(control any, bound bool) (any, error) {
		c := control.(*desktopDataBoundLiteralIncrementControl)
		array := c.static
		name := "static-field"
		if bound {
			array = c.bound
			name = "bound-field"
		}
		var value any
		if array != nil {
			value = array
		}
		return value, f.step(name)
	}
	f.p = LinkDesktopDataBoundLiteralRenderSteps{
		Control: f.control, Writer: "writer",
		StaticLiteralsField:   func(control any) (any, error) { return field(control, false) },
		DataBoundLiteralField: func(control any) (any, error) { return field(control, true) },
		ArrayLength: func(array any) (int32, error) {
			if array == nil {
				return 0, f.failure
			}
			a := array.(*desktopDataBoundLiteralIncrementArray)
			length := int32(len(a.values))
			return length, f.step("len:" + a.name)
		},
		StringElement: func(array any, index int32) (legacy.Text, error) {
			if array == nil {
				return nil, f.failure
			}
			a := array.(*desktopDataBoundLiteralIncrementArray)
			stage := "item:" + a.name + ":" + strconv.Itoa(int(index))
			if index < 0 || index >= int32(len(a.values)) {
				if err := f.step(stage); err != nil {
					return nil, err
				}
				return nil, f.failure
			}
			value := a.values[index]
			return value, f.step(stage)
		},
		NewStringBuilder: func() (any, error) {
			if err := f.step("builder"); err != nil {
				return nil, err
			}
			f.builder = &desktopDataBoundLiteralIncrementBuilder{text: legacy.Text{}}
			return f.builder, nil
		},
		BuilderAppend: func(builder any, value legacy.Text) (any, error) {
			if builder != f.builder {
				t.Fatal("wrong cached builder", builder)
			}
			builder.(*desktopDataBoundLiteralIncrementBuilder).text = append(builder.(*desktopDataBoundLiteralIncrementBuilder).text, value...)
			err := f.step("append")
			if f.appendReturn != nil {
				return f.appendReturn, err
			}
			return builder, err
		},
		BuilderToString: func(builder any) (legacy.Text, error) {
			if builder != f.builder {
				t.Fatal("wrong ToString builder", builder)
			}
			return append(legacy.Text{}, builder.(*desktopDataBoundLiteralIncrementBuilder).text...), f.step("to-string")
		},
		WriteText: func(writer any, value legacy.Text) error {
			if writer != "writer" {
				t.Fatal("wrong writer", writer)
			}
			f.writes = append(f.writes, value)
			f.output = append(f.output, value...)
			return f.step("write")
		},
	}
	return f
}
func desktopDataBoundLiteralIncrementTrace(t *testing.T, f *desktopDataBoundLiteralIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func TestDesktopDataBoundLiteralIncrementTextInterleavesRawValues(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("<S0>"), legacy.TextFromString("S1")}
	f.b.values = []legacy.Text{legacy.TextFromString("&B0;")}
	value, err := ReadLinkDesktopDataBoundLiteralText(f.p)
	if err != nil || value.String() != "<S0>&B0;S1" || len(f.writes) != 0 {
		t.Fatal(value, err, f.writes)
	}
	desktopDataBoundLiteralIncrementTrace(t, f,
		"builder", "bound-field", "len:B", "static-field", "len:S", "static-field", "item:S:0", "static-field", "item:S:0", "append",
		"bound-field", "item:B:0", "bound-field", "item:B:0", "append",
		"static-field", "len:S", "static-field", "item:S:1", "static-field", "item:S:1", "append", "static-field", "len:S", "to-string")
}
func TestDesktopDataBoundLiteralIncrementRenderDoesNotAllocateBuilder(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S")}
	f.b.values = []legacy.Text{legacy.TextFromString("B")}
	f.p.NewStringBuilder, f.p.BuilderAppend, f.p.BuilderToString = nil, nil, nil
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || f.output.String() != "SB" {
		t.Fatal(err, f.output)
	}
	if f.builder != nil {
		t.Fatal("unexpected builder")
	}
}
func TestDesktopDataBoundLiteralIncrementTextEmptyStillAllocatesAndReturnsEmpty(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	value, err := ReadLinkDesktopDataBoundLiteralText(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "builder", "bound-field", "len:B", "static-field", "len:S", "to-string")
}
func TestDesktopDataBoundLiteralIncrementNullArraysDoNotDefaultEmpty(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.control.bound = nil
	if _, err := ReadLinkDesktopDataBoundLiteralText(f.p); err != f.failure || f.builder == nil {
		t.Fatal(err, f.builder)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "builder", "bound-field")
	f = desktopDataBoundLiteralIncrementNew(t)
	f.control.static = nil
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != f.failure {
		t.Fatal(err)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "bound-field", "len:B", "static-field")
}
func TestDesktopDataBoundLiteralIncrementNullSkipsButEmptyEmits(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{nil, legacy.Text{}}
	f.b.values = []legacy.Text{nil, legacy.Text{}}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || len(f.writes) != 2 || f.writes[0] == nil || f.writes[1] == nil {
		t.Fatal(err, f.writes)
	}
}
func TestDesktopDataBoundLiteralIncrementStaticGateFreshFieldReturnsNullToWrite(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("old")}
	second := &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{nil}}
	f.hook = func(stage string) error {
		if stage == "item:S:0" {
			f.control.static = second
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || len(f.writes) != 1 || f.writes[0] != nil {
		t.Fatal(err, f.writes)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "bound-field", "len:B", "static-field", "len:S", "static-field", "item:S:0", "static-field", "item:N:0", "write", "static-field", "len:N")
}
func TestDesktopDataBoundLiteralIncrementBoundGateFreshFieldReturnsNullToAppend(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{nil}
	f.b.values = []legacy.Text{legacy.TextFromString("old")}
	second := &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{nil}}
	f.hook = func(stage string) error {
		if stage == "item:B:0" {
			f.control.bound = second
		}
		return nil
	}
	value, err := ReadLinkDesktopDataBoundLiteralText(f.p)
	if err != nil || value == nil || len(value) != 0 {
		t.Fatal(value, err)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "builder", "bound-field", "len:B", "static-field", "len:S", "static-field", "item:S:0", "bound-field", "item:B:0", "bound-field", "item:N:0", "append", "static-field", "len:S", "to-string")
}
func TestDesktopDataBoundLiteralIncrementBoundLengthCachedDoesNotExpand(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S0"), legacy.TextFromString("S1")}
	f.b.values = []legacy.Text{legacy.TextFromString("B0")}
	second := &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{legacy.TextFromString("new"), legacy.TextFromString("extra")}}
	f.hook = func(stage string) error {
		if stage == "write" {
			f.control.bound = second
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || f.output.String() != "S0newS1" {
		t.Fatal(err, f.output)
	}
	for _, stage := range f.events {
		if stage == "item:N:1" || stage == "len:N" {
			t.Fatal("recached bound length", stage)
		}
	}
}
func TestDesktopDataBoundLiteralIncrementStaticGrowthExtendsLiveLoop(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("first")}
	second := &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{nil, legacy.TextFromString("second")}}
	f.hook = func(stage string) error {
		if stage == "write" {
			f.control.static = second
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || f.output.String() != "firstsecond" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopDataBoundLiteralIncrementStaticShrinkStopsWithoutSnapshot(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("first"), legacy.TextFromString("second")}
	f.hook = func(stage string) error {
		if stage == "write" {
			f.control.static = &desktopDataBoundLiteralIncrementArray{name: "N"}
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || f.output.String() != "first" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopDataBoundLiteralIncrementBoundShrinkPreservesEarlierOutput(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S")}
	f.b.values = []legacy.Text{legacy.TextFromString("B")}
	f.hook = func(stage string) error {
		if stage == "write" {
			f.control.bound = &desktopDataBoundLiteralIncrementArray{name: "N"}
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != f.failure || f.output.String() != "S" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopDataBoundLiteralIncrementAppendReturnIgnored(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S")}
	f.appendReturn = &desktopDataBoundLiteralIncrementBuilder{text: legacy.TextFromString("other")}
	value, err := ReadLinkDesktopDataBoundLiteralText(f.p)
	if err != nil || value.String() != "S" {
		t.Fatal(value, err)
	}
}
func TestDesktopDataBoundLiteralIncrementBoundBeyondStaticsNotRendered(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.b.values = []legacy.Text{legacy.TextFromString("ignored")}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != nil || len(f.writes) != 0 {
		t.Fatal(err, f.writes)
	}
	desktopDataBoundLiteralIncrementTrace(t, f, "bound-field", "len:B", "static-field", "len:S")
}
func TestDesktopDataBoundLiteralIncrementTextErrorsStopBeforeToString(t *testing.T) {
	baseline := desktopDataBoundLiteralIncrementNew(t)
	baseline.s.values = []legacy.Text{legacy.TextFromString("S")}
	baseline.b.values = []legacy.Text{legacy.TextFromString("B")}
	if _, err := ReadLinkDesktopDataBoundLiteralText(baseline.p); err != nil {
		t.Fatal(err)
	}
	for index := range baseline.events {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			f := desktopDataBoundLiteralIncrementNew(t)
			f.s.values = baseline.s.values
			f.b.values = baseline.b.values
			f.hook = func(stage string) error {
				if len(f.events) == index+1 {
					return f.failure
				}
				return nil
			}
			if _, err := ReadLinkDesktopDataBoundLiteralText(f.p); err != f.failure {
				t.Fatal(err)
			}
			desktopDataBoundLiteralIncrementTrace(t, f, baseline.events[:index+1]...)
		})
	}
}
func TestDesktopDataBoundLiteralIncrementRenderErrorsKeepEmissionPrefix(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S")}
	f.b.values = []legacy.Text{legacy.TextFromString("B")}
	f.hook = func(stage string) error {
		if stage == "write" {
			return f.failure
		}
		return nil
	}
	if err := RenderLinkDesktopDataBoundLiteral(f.p); err != f.failure || f.output.String() != "S" {
		t.Fatal(err, f.output)
	}
}
func TestDesktopDataBoundLiteralIncrementRawSurrogateNotEncoded(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.Text{'&', '<', 0xD800}}
	value, err := ReadLinkDesktopDataBoundLiteralText(f.p)
	if err != nil || !reflect.DeepEqual(value, f.s.values[0]) {
		t.Fatal(value, err)
	}
}
func TestDesktopDataBoundLiteralIncrementFactoriesUseLiveControlAndWriter(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	other := &desktopDataBoundLiteralIncrementControl{static: &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{legacy.TextFromString("other")}}, bound: f.b}
	value, err := LinkDesktopDataBoundLiteralTextReader(f.p)(other)
	if err != nil || value.String() != "other" || f.p.Control != f.control {
		t.Fatal(value, err)
	}
	f.p.WriteText = func(writer any, value legacy.Text) error {
		if writer != "live-writer" || value.String() != "other" {
			t.Fatal(writer, value)
		}
		return nil
	}
	if err := LinkDesktopDataBoundLiteralRenderer(f.p)(other, "live-writer"); err != nil {
		t.Fatal(err)
	}
}
func TestDesktopDataBoundLiteralIncrementMissingCallbacksStayPending(t *testing.T) {
	if _, err := ReadLinkDesktopDataBoundLiteralText(LinkDesktopDataBoundLiteralRenderSteps{}); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
	f := desktopDataBoundLiteralIncrementNew(t)
	f.p.ArrayLength = nil
	if err := RenderLinkDesktopDataBoundLiteral(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}

func TestDesktopDataBoundLiteralIncrementActualInnerHtmlUsesFreshCastedOwner(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("old")}
	other := &desktopDataBoundLiteralIncrementControl{
		static: &desktopDataBoundLiteralIncrementArray{name: "N", values: []legacy.Text{legacy.TextFromString("new<"), legacy.TextFromString(">")}},
		bound:  &desktopDataBoundLiteralIncrementArray{name: "NB", values: []legacy.Text{legacy.TextFromString("&")}},
	}
	content := desktopHtmlContentIncrementNew(t)
	content.c.has = true
	content.a.count = 1
	content.a.item = f.control
	content.p.AsDataBoundLiteralControl = func(value any) (any, error) {
		if _, ok := value.(*desktopDataBoundLiteralIncrementControl); !ok {
			return nil, nil
		}
		return value, content.step("isinst-bound")
	}
	content.p.CastDataBoundLiteralControl = func(value any) (any, error) {
		if _, ok := value.(*desktopDataBoundLiteralIncrementControl); !ok {
			return nil, content.failure
		}
		return value, content.step("cast-bound")
	}
	content.hook = func(stage string) error {
		if stage == "isinst-bound" {
			content.a.item = other
		}
		return nil
	}
	p := LinkDesktopHtmlContentDataBoundLiteralSteps(content.p, f.p)
	value, err := ReadLinkDesktopHtmlContainerInnerHtml(p)
	if err != nil || value.String() != "new<&>" {
		t.Fatal(value, err)
	}
	desktopHtmlContentIncrementTrace(t, content, "is-literal", "has", "controls:a", "count:a", "controls:a", "item:a", "isinst-bound", "controls:a", "item:a", "cast-bound")
}
func TestDesktopDataBoundLiteralIncrementActualTitleChildStreamsRawSegments(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S<"), legacy.TextFromString(">")}
	f.b.values = []legacy.Text{legacy.TextFromString("&B")}
	writer, output := desktopHtmlContentIncrementActualWriter(t)
	childRenderer := LinkDesktopDataBoundLiteralRenderer(LinkDesktopDataBoundLiteralHtmlWriterSteps(f.p))
	title := desktopHtmlContentIncrementNew(t)
	title.c.has = true
	title.p.TitleTextField = nil
	title.p.RenderChildren = func(control, actualWriter any) error {
		if control != title.c || actualWriter != writer {
			t.Fatal(control, actualWriter)
		}
		return childRenderer(f.control, actualWriter)
	}
	p := LinkDesktopHtmlContentHtmlWriterSteps(title.p)
	p.Writer = writer
	if err := RenderLinkDesktopHtmlTitle(p); err != nil || output.String() != "<title>\r\n\tS<&B>\r\n</title>" || f.builder != nil {
		t.Fatal(err, output.String(), f.builder)
	}
}
func TestDesktopDataBoundLiteralIncrementActualTitleChildFailurePreservesPrefix(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	f.s.values = []legacy.Text{legacy.TextFromString("S")}
	f.b.values = []legacy.Text{legacy.TextFromString("B")}
	f.hook = func(stage string) error {
		if stage == "item:B:0" {
			f.control.bound = &desktopDataBoundLiteralIncrementArray{name: "N"}
		}
		return nil
	}
	writer, output := desktopHtmlContentIncrementActualWriter(t)
	childRenderer := LinkDesktopDataBoundLiteralRenderer(LinkDesktopDataBoundLiteralHtmlWriterSteps(f.p))
	title := desktopHtmlContentIncrementNew(t)
	title.c.has = true
	title.p.RenderChildren = func(control, actualWriter any) error { return childRenderer(f.control, actualWriter) }
	p := LinkDesktopHtmlContentHtmlWriterSteps(title.p)
	p.Writer = writer
	if err := RenderLinkDesktopHtmlTitle(p); err != f.failure || output.String() != "<title>\r\n\tS" || writer.endTagCount != 1 {
		t.Fatal(err, output.String(), writer.endTagCount)
	}
}
func TestDesktopDataBoundLiteralIncrementActualWriterNilOnlyFailsWhenCalled(t *testing.T) {
	f := desktopDataBoundLiteralIncrementNew(t)
	p := LinkDesktopDataBoundLiteralHtmlWriterSteps(f.p)
	p.Writer = nil
	if err := RenderLinkDesktopDataBoundLiteral(p); err != nil {
		t.Fatal(err)
	}
	f.s.values = []legacy.Text{legacy.Text{}}
	if err := RenderLinkDesktopDataBoundLiteral(p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(err)
	}
}
