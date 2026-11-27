package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopFormAttributeWriterIncrementTable struct {
	values map[string]any
}

type desktopFormAttributeWriterIncrementFixture struct {
	p           LinkDesktopXhtmlFormAttributeWriterSteps
	outer, form *desktopFormAttributeWriterIncrementTable
	wantWriter  any
	trace       []string
	fieldReads  int
	keyError    error
	castError   error
	fieldError  error
}

// These tables/casts/errors are declared fixtures, not CLR Hashtable oracles.
func desktopFormAttributeWriterIncrementNew() *desktopFormAttributeWriterIncrementFixture {
	f := &desktopFormAttributeWriterIncrementFixture{
		form: &desktopFormAttributeWriterIncrementTable{values: map[string]any{}}, wantWriter: "writer",
		keyError: errors.New("fixture ArgumentNullException"), castError: errors.New("fixture InvalidCastException"),
	}
	f.outer = &desktopFormAttributeWriterIncrementTable{values: map[string]any{"form": f.form}}
	f.p = LinkDesktopXhtmlFormAttributeWriterSteps{Writer: "writer"}
	f.p.ElementSpecificAttributesField = func(writer any) (any, error) {
		if writer != f.wantWriter {
			panic("stale Xhtml writer")
		}
		f.fieldReads++
		f.trace = append(f.trace, "field")
		return f.outer, f.fieldError
	}
	f.p.HashtableItem = func(table any, key legacy.Text) (any, error) {
		if key == nil {
			f.trace = append(f.trace, "item:null")
			return nil, f.keyError
		}
		name := key.String()
		if table == f.outer {
			f.trace = append(f.trace, "outer:"+name)
		} else {
			f.trace = append(f.trace, "form:"+name)
		}
		return table.(*desktopFormAttributeWriterIncrementTable).values[name], nil
	}
	f.p.CastHashtable = func(value any) (any, error) {
		f.trace = append(f.trace, "cast")
		if value == nil {
			return nil, nil
		}
		if _, ok := value.(*desktopFormAttributeWriterIncrementTable); !ok {
			return nil, f.castError
		}
		return value, nil
	}
	return f
}

func TestDesktopFormAttributeWriterIncrementBaseDoesNotInspectName(t *testing.T) {
	w := &LinkDesktopHtmlTextWriter{}
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, nil)
	for _, name := range []legacy.Text{nil, {}, {'n', 'a', 'm', 'e'}, {0xd800, 0xdc00}, {'"', '&', '<'}} {
		valid, err := p.IsValidFormAttribute(w, name)
		if !valid || err != nil {
			t.Fatal(name, valid, err)
		}
	}
}

func TestDesktopFormAttributeWriterIncrementExplicitBaseDoesNotReadWriterFields(t *testing.T) {
	w := &LinkDesktopHtmlTextWriter{isDescendant: true}
	w.Host.Sink = func(any, string, string, ...any) error { t.Fatal("base method inspected host"); return nil }
	valid, err := w.BaseIsValidFormAttribute(nil)
	if !valid || err != nil {
		t.Fatal(valid, err)
	}
}

func TestDesktopFormAttributeWriterIncrementUnresolvedDescendantIsPending(t *testing.T) {
	w := &LinkDesktopHtmlTextWriter{isDescendant: true}
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, nil)
	valid, err := p.IsValidFormAttribute(w, legacy.TextFromString("method"))
	if valid || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal(valid, err)
	}
}

func TestDesktopFormAttributeWriterIncrementResolvedInheritedBaseIsExplicit(t *testing.T) {
	w := &LinkDesktopHtmlTextWriter{isDescendant: true}
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, func(actual *LinkDesktopHtmlTextWriter, name legacy.Text) (bool, error) {
		if actual != w {
			t.Fatal(actual)
		}
		return actual.BaseIsValidFormAttribute(name)
	})
	valid, err := p.IsValidFormAttribute(w, nil)
	if !valid || err != nil {
		t.Fatal(valid, err)
	}
}

func TestDesktopFormAttributeWriterIncrementPreservesExistingVirtualProvider(t *testing.T) {
	calls := 0
	p := LinkDesktopHtmlFormAttributesSteps{IsValidFormAttribute: func(writer any, name legacy.Text) (bool, error) {
		calls++
		if writer != "host-writer" || name != nil {
			t.Fatal(writer, name)
		}
		return false, nil
	}}
	p = LinkDesktopHtmlFormAttributeWriterSteps(p, func(*LinkDesktopHtmlTextWriter, legacy.Text) (bool, error) {
		t.Fatal("replaced actual provider")
		return true, nil
	})
	valid, err := p.IsValidFormAttribute("host-writer", nil)
	if valid || err != nil || calls != 1 {
		t.Fatal(valid, err, calls)
	}
}

func TestDesktopFormAttributeWriterIncrementDispatcherReceivesActualNameAndWriter(t *testing.T) {
	w := &LinkDesktopHtmlTextWriter{}
	name := legacy.Text{0xd800, 'x', 0xdc00}
	failure := errors.New("derived slot")
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, func(actual *LinkDesktopHtmlTextWriter, value legacy.Text) (bool, error) {
		if actual != w || &value[0] != &name[0] || !reflect.DeepEqual(value, name) {
			t.Fatal(actual, value)
		}
		return false, failure
	})
	valid, err := p.IsValidFormAttribute(w, name)
	if valid || err != failure {
		t.Fatal(valid, err)
	}
}

func TestDesktopFormAttributeWriterIncrementUnboundWriterDoesNotEnterDispatcher(t *testing.T) {
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, func(*LinkDesktopHtmlTextWriter, legacy.Text) (bool, error) {
		t.Fatal("entered dispatcher without bound writer")
		return true, nil
	})
	for _, writer := range []any{nil, "writer", (*LinkDesktopHtmlTextWriter)(nil)} {
		valid, err := p.IsValidFormAttribute(writer, nil)
		if valid || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
			t.Fatal(writer, valid, err)
		}
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlUsesFormTableAndObjectPresence(t *testing.T) {
	for _, value := range []any{false, int32(0), "", legacy.Text{}, struct{}{}, &struct{}{}} {
		f := desktopFormAttributeWriterIncrementNew()
		f.form.values["x"] = value
		valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("x"))
		if !valid || err != nil || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast", "form:x"}) {
			t.Fatal(value, valid, err, f.trace)
		}
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlNullAttributeValueIsFalse(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.form.values["x"] = nil
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("x"))
	if valid || err != nil || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast", "form:x"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlNullFormStillCastsBeforeSkippingKey(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.outer.values["form"] = nil
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil)
	if valid || err != nil || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlInvalidFormCastDoesNotFallback(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.outer.values["form"] = false
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("name"))
	if valid || err != f.castError || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlNullNameReachesHashtableError(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil)
	if valid || err != f.keyError || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast", "item:null"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlFieldErrorStopsBeforeTable(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.fieldError = errors.New("field read")
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil)
	if valid || err != f.fieldError || !reflect.DeepEqual(f.trace, []string{"field"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlNullOuterDoesNotShortCircuitLookup(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	failure := errors.New("null outer Hashtable")
	f.p.ElementSpecificAttributesField = func(any) (any, error) { return nil, nil }
	f.p.HashtableItem = func(table any, key legacy.Text) (any, error) {
		if table != nil || key.String() != "form" {
			t.Fatal(table, key)
		}
		return nil, failure
	}
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("x"))
	if valid || err != failure || len(f.trace) != 0 {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlOuterErrorIgnoresReturnedValue(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	failure := errors.New("outer lookup")
	f.p.HashtableItem = func(any, legacy.Text) (any, error) { return f.form, failure }
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("name"))
	if valid || err != failure || !reflect.DeepEqual(f.trace, []string{"field"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlInnerErrorIgnoresReturnedObject(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	failure := errors.New("attribute lookup")
	raw := f.p.HashtableItem
	f.p.HashtableItem = func(table any, key legacy.Text) (any, error) {
		if table == f.form {
			return false, failure
		}
		return raw(table, key)
	}
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("method"))
	if valid || err != failure || !reflect.DeepEqual(f.trace, []string{"field", "outer:form", "cast"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlReadsCurrentFieldAndTableEachCall(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.form.values["name"] = true
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("name"))
	if !valid || err != nil {
		t.Fatal(valid, err)
	}
	f.outer = &desktopFormAttributeWriterIncrementTable{values: map[string]any{"form": nil}}
	valid, err = ReadLinkDesktopXhtmlFormAttribute(f.p, legacy.TextFromString("name"))
	if valid || err != nil || f.fieldReads != 2 {
		t.Fatal(valid, err, f.fieldReads)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlKeepsNameUnitsWithoutNormalizing(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	name := legacy.Text{0xd800, 'N', 'a', 0xdc00}
	raw := f.p.HashtableItem
	f.p.HashtableItem = func(table any, key legacy.Text) (any, error) {
		if table == f.form {
			if !reflect.DeepEqual(key, name) || &key[0] != &name[0] {
				t.Fatal(key)
			}
			return struct{}{}, nil
		}
		return raw(table, key)
	}
	valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, name)
	if !valid || err != nil {
		t.Fatal(valid, err)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlMissingProvidersFailAtOriginalPosition(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	f.p.ElementSpecificAttributesField = nil
	if valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil); valid || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.trace) != 0 {
		t.Fatal(valid, err, f.trace)
	}
	f = desktopFormAttributeWriterIncrementNew()
	f.p.HashtableItem = nil
	if valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil); valid || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"field"}) {
		t.Fatal(valid, err, f.trace)
	}
	f = desktopFormAttributeWriterIncrementNew()
	f.outer.values["form"] = nil
	f.p.CastHashtable = nil
	if valid, err := ReadLinkDesktopXhtmlFormAttribute(f.p, nil); valid || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"field", "outer:form"}) {
		t.Fatal(valid, err, f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementXhtmlDispatcherUsesActualWriterNotTemplate(t *testing.T) {
	f := desktopFormAttributeWriterIncrementNew()
	w := &LinkDesktopHtmlTextWriter{isDescendant: true}
	f.wantWriter = w
	f.p.Writer = "stale-template"
	f.form.values["method"] = int32(0)
	p := LinkDesktopHtmlFormAttributeWriterSteps(LinkDesktopHtmlFormAttributesSteps{}, LinkDesktopXhtmlFormAttributeWriterDispatcher(f.p))
	valid, err := p.IsValidFormAttribute(w, legacy.TextFromString("method"))
	if !valid || err != nil || f.p.Writer != "stale-template" {
		t.Fatal(valid, err, f.p.Writer)
	}
}

func TestDesktopFormAttributeWriterIncrementActualBaseFormUsesProductionPipeline(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	a.p.IsValidFormAttribute = nil
	a.p = LinkDesktopHtmlFormAttributeWriterSteps(a.p, nil)
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	want := "<form name=\"name\" method=\"post\" action=\"addUser.aspx?siteid=1\">body</form>"
	if err != nil || f.w.output.String() != want || f.uniqueReads != 2 {
		t.Fatal(err, f.w.output.String(), f.trace)
	}
}

func TestDesktopFormAttributeWriterIncrementActualXhtmlRemovalAndNameGate(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	f.w.w.isDescendant = true
	x := desktopFormAttributeWriterIncrementNew()
	x.wantWriter = f.w.w
	x.form.values["method"], x.form.values["action"] = false, struct{}{}
	a.keys = []any{legacy.TextFromString("bad"), legacy.TextFromString("name"), legacy.TextFromString("method"), legacy.TextFromString("action")}
	a.p.IsValidFormAttribute = nil
	a.p = LinkDesktopHtmlFormAttributeWriterSteps(a.p, LinkDesktopXhtmlFormAttributeWriterDispatcher(x.p))
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	want := "<form method=\"post\" action=\"addUser.aspx?siteid=1\">body</form>"
	removed := []legacy.Text{legacy.TextFromString("bad"), legacy.TextFromString("name"), legacy.TextFromString("method"), legacy.TextFromString("action")}
	if err != nil || f.w.output.String() != want || !reflect.DeepEqual(a.removed, removed) || x.fieldReads != 5 {
		t.Fatal(err, f.w.output.String(), a.removed, x.fieldReads)
	}
}

func TestDesktopFormAttributeWriterIncrementActualLookupFailureKeepsInvalidListButNoRemoval(t *testing.T) {
	f, a := desktopHtmlContainerPipelineIncrementForm(t)
	f.w.w.isDescendant = true
	x := desktopFormAttributeWriterIncrementNew()
	x.wantWriter = f.w.w
	failure := errors.New("second field")
	raw := x.p.ElementSpecificAttributesField
	x.p.ElementSpecificAttributesField = func(writer any) (any, error) {
		if x.fieldReads == 1 {
			return nil, failure
		}
		return raw(writer)
	}
	a.keys = []any{legacy.TextFromString("bad"), legacy.TextFromString("method")}
	a.p.IsValidFormAttribute = nil
	a.p = LinkDesktopHtmlFormAttributeWriterSteps(a.p, LinkDesktopXhtmlFormAttributeWriterDispatcher(x.p))
	err := LinkDesktopHtmlFormBaseRenderer(f.p, a.p)("control", f.w.w)
	if err != failure || f.w.output.String() != "<form" || !reflect.DeepEqual(a.invalid, []legacy.Text{legacy.TextFromString("bad")}) || len(a.removed) != 0 || desktopStyleIncrementCount(a.h.trace, "effect:dispose:keys") != 1 {
		t.Fatal(err, f.w.output.String(), a.invalid, a.removed, a.h.trace)
	}
}
