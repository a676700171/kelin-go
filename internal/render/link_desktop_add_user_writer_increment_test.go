package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic raw writer and wrapper callbacks, not HTTP/CLR response oracles.
type desktopAddUserWriterIncrementFixture struct {
	p       LinkDesktopAddUserWriterSteps
	output  legacy.Text
	writes  []legacy.Text
	writers []any
	events  []string
	failure error
	hook    func(string) error
}

func (f *desktopAddUserWriterIncrementFixture) step(name string) error {
	f.events = append(f.events, name)
	if f.hook != nil {
		return f.hook(name)
	}
	return nil
}

func desktopAddUserWriterIncrementNew() *desktopAddUserWriterIncrementFixture {
	f := &desktopAddUserWriterIncrementFixture{failure: errors.New("synthetic direct addUser writer failure")}
	f.p.Writer = "writer"
	f.p.WriteText = func(writer any, value legacy.Text) error {
		stored := value
		if stored != nil {
			stored = append(legacy.Text{}, value...)
		}
		f.writes = append(f.writes, stored)
		f.writers = append(f.writers, writer)
		f.output = append(f.output, value...)
		return f.step("write")
	}
	wrap := func(name string) func(any, func(any) error) error {
		return func(writer any, children func(any) error) error {
			if err := f.step(name + ":begin"); err != nil {
				return err
			}
			if err := f.p.write(writer, legacy.TextFromString("<"+name+">")); err != nil {
				return err
			}
			if err := children(writer); err != nil {
				return err
			}
			if err := f.step(name + ":end"); err != nil {
				return err
			}
			return f.p.write(writer, legacy.TextFromString("</"+name+">"))
		}
	}
	render := func(name string) func(any) error {
		return func(writer any) error {
			if err := f.step(name); err != nil {
				return err
			}
			return f.p.write(writer, legacy.TextFromString("["+name+"]"))
		}
	}
	f.p.Head, f.p.HtmlForm = wrap("head"), wrap("form")
	f.p.Title, f.p.URL, f.p.Category = render("title"), render("url"), render("category")
	f.p.Editor, f.p.Save, f.p.Back = render("editor"), render("save"), render("back")
	f.p.LoadPageTime = func() (legacy.Text, error) { return legacy.TextFromString("[timer]"), f.step("timer") }
	return f
}

func desktopAddUserWriterIncrementStages(f *desktopAddUserWriterIncrementFixture) []string {
	stages := []string{}
	for _, stage := range f.events {
		if stage != "write" {
			stages = append(stages, stage)
		}
	}
	return stages
}

func TestDesktopAddUserWriterIncrementSuccessMatchesPinnedBufferedSourceProgram(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	want, err := RenderLinkDesktopAddUser(LinkDesktopAddUserPage{}, desktopAddUserIncrementSteps(nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil || !reflect.DeepEqual(f.output, want) {
		t.Fatal(err, f.output, want)
	}
	if !reflect.DeepEqual(desktopAddUserWriterIncrementStages(f), []string{"head:begin", "head:end", "form:begin", "title", "url", "category", "editor", "save", "back", "timer", "form:end"}) {
		t.Fatal(f.events)
	}
	for _, writer := range f.writers {
		if writer != "writer" {
			t.Fatal(writer)
		}
	}
}

func TestDesktopAddUserWriterIncrementHeadFailureRetainsEarlierPageLiteral(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Head = func(any, func(any) error) error { return f.failure }
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure || !reflect.DeepEqual(f.output, linkDesktopAddUserParts.beforeHead) || len(f.writes) != 1 {
		t.Fatal(err, f.output, f.events)
	}
}

func TestDesktopAddUserWriterIncrementMissingHeadIsPendingAfterPrefix(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Head = nil
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.output, linkDesktopAddUserParts.beforeHead) {
		t.Fatal(err, f.output)
	}
}

func TestDesktopAddUserWriterIncrementFormFailureRetainsCompletedHead(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.HtmlForm = func(any, func(any) error) error { return f.failure }
	err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p)
	want := append(legacy.Text{}, linkDesktopAddUserParts.beforeHead...)
	want = append(want, legacy.TextFromString("<head>")...)
	want = append(want, linkDesktopAddUserParts.headBody...)
	want = append(want, legacy.TextFromString("</head>")...)
	want = append(want, linkDesktopAddUserParts.betweenHeadForm...)
	if err != f.failure || !reflect.DeepEqual(f.output, want) {
		t.Fatal(err, f.output, want)
	}
}

func TestDesktopAddUserWriterIncrementMissingFormPreservesHeadPrefix(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.HtmlForm = nil
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || desktopStyleIncrementCount(f.events, "head:end") != 1 || desktopStyleIncrementCount(f.events, "title") != 0 {
		t.Fatal(err, f.events)
	}
}

func TestDesktopAddUserWriterIncrementEachControlFailureStopsAtSourceProgramPosition(t *testing.T) {
	for index, name := range []string{"title", "url", "category", "editor", "save", "back"} {
		f := desktopAddUserWriterIncrementNew()
		f.hook = func(stage string) error {
			if stage == name {
				return f.failure
			}
			return nil
		}
		if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure {
			t.Fatal(name, err)
		}
		want := []string{"head:begin", "head:end", "form:begin"}
		want = append(want, []string{"title", "url", "category", "editor", "save", "back"}[:index+1]...)
		if !reflect.DeepEqual(desktopAddUserWriterIncrementStages(f), want) || desktopAddUserIncrementContains(f.output, legacy.TextFromString("</form>")) {
			t.Fatal(name, f.events, f.output)
		}
		if !reflect.DeepEqual(f.writes[len(f.writes)-1], linkDesktopAddUserParts.body.literals[index]) {
			t.Fatal(name, "missing prior literal")
		}
	}
}

func TestDesktopAddUserWriterIncrementPartialControlWriteIsNotRolledBack(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Editor = func(writer any) error {
		if err := f.p.write(writer, legacy.TextFromString("partial-editor")); err != nil {
			return err
		}
		return f.failure
	}
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure || !desktopAddUserIncrementContains(f.output, legacy.TextFromString("partial-editor")) || desktopStyleIncrementCount(f.events, "save") != 0 || desktopStyleIncrementCount(f.events, "form:end") != 0 {
		t.Fatal(err, f.output, f.events)
	}
}

func TestDesktopAddUserWriterIncrementMissingControlDoesNotPreflightLaterStages(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Save = nil
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || desktopStyleIncrementCount(f.events, "editor") != 1 || desktopStyleIncrementCount(f.events, "back") != 0 || !reflect.DeepEqual(f.writes[len(f.writes)-1], linkDesktopAddUserParts.body.literals[4]) {
		t.Fatal(err, f.output, f.events)
	}
}

func TestDesktopAddUserWriterIncrementEveryWriteFailureRetainsCommittedPrefix(t *testing.T) {
	baseline := desktopAddUserWriterIncrementNew()
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, baseline.p); err != nil {
		t.Fatal(err)
	}
	for ordinal := range baseline.writes {
		f := desktopAddUserWriterIncrementNew()
		writes := 0
		f.hook = func(stage string) error {
			if stage == "write" {
				writes++
				if writes == ordinal+1 {
					return f.failure
				}
			}
			return nil
		}
		if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure {
			t.Fatal(ordinal, err)
		}
		want := legacy.Text{}
		for _, value := range baseline.writes[:ordinal+1] {
			want = append(want, value...)
		}
		if !reflect.DeepEqual(f.output, want) || len(f.writes) != ordinal+1 {
			t.Fatal(ordinal, f.output, want)
		}
	}
}

func TestDesktopAddUserWriterIncrementTimerErrorDoesNotWriteItsReturnedValue(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.LoadPageTime = func() (legacy.Text, error) { return legacy.TextFromString("should-not-appear"), f.failure }
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure || desktopAddUserIncrementContains(f.output, legacy.TextFromString("should-not-appear")) || desktopStyleIncrementCount(f.events, "form:end") != 0 || !reflect.DeepEqual(f.writes[len(f.writes)-1], linkDesktopAddUserParts.body.literals[6]) {
		t.Fatal(err, f.output, f.events)
	}
}

func TestDesktopAddUserWriterIncrementTimerFallbackPreservesNullAndEmpty(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}, {'T', 0xd800}} {
		f := desktopAddUserWriterIncrementNew()
		f.p.LoadPageTime = nil
		if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{LoadPageTime: value}, f.p); err != nil {
			t.Fatal(err)
		}
		// Timer is followed by tail, close-form and after-form writes.
		got := f.writes[len(f.writes)-4]
		if (got == nil) != (value == nil) || !reflect.DeepEqual(got, value) {
			t.Fatal(got, value)
		}
	}
}

func TestDesktopAddUserWriterIncrementTemplateAndGetterValuesAreIsolated(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	before := append(legacy.Text{}, linkDesktopAddUserParts.beforeHead...)
	value := legacy.Text{'T', 0xd800}
	f.p.LoadPageTime = func() (legacy.Text, error) { return value, nil }
	raw := f.p.WriteText
	f.p.WriteText = func(writer any, text legacy.Text) error {
		err := raw(writer, text)
		if len(text) > 0 {
			text[0] = 'X'
		}
		return err
	}
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil || !reflect.DeepEqual(before, linkDesktopAddUserParts.beforeHead) || value[0] != 'T' {
		t.Fatal(err, value, linkDesktopAddUserParts.beforeHead)
	}
}

func TestDesktopAddUserWriterIncrementWrappersCanRedirectActualChildWriter(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Head = func(writer any, children func(any) error) error {
		if writer != "writer" {
			t.Fatal(writer)
		}
		return children("head-writer")
	}
	f.p.HtmlForm = func(writer any, children func(any) error) error { return children("form-writer") }
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil || f.writers[0] != "writer" || f.writers[1] != "head-writer" || f.writers[2] != "writer" || f.writers[3] != "form-writer" || f.writers[len(f.writers)-1] != "writer" {
		t.Fatal(err, f.writers)
	}
}

func TestDesktopAddUserWriterIncrementDoesNotReplaySuppressedWrapperChildren(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.HtmlForm = func(any, func(any) error) error { return nil }
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil || desktopStyleIncrementCount(f.events, "title") != 0 || desktopStyleIncrementCount(f.events, "timer") != 0 || !reflect.DeepEqual(f.writes[len(f.writes)-1], linkDesktopAddUserParts.afterForm) {
		t.Fatal(err, f.events)
	}
}

func TestDesktopAddUserWriterIncrementDoesNotReplaceWrapperExceptionHandling(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.Title = func(any) error { return f.failure }
	f.p.HtmlForm = func(writer any, children func(any) error) error {
		if err := children(writer); err != f.failure {
			t.Fatal(err)
		}
		return nil
	}
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil || desktopStyleIncrementCount(f.events, "url") != 0 || !reflect.DeepEqual(f.writes[len(f.writes)-1], linkDesktopAddUserParts.afterForm) {
		t.Fatal(err, f.events)
	}
}

func TestDesktopAddUserWriterIncrementMissingWriterIsPendingBeforeWrappers(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	f.p.WriteText = nil
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || len(f.events) != 0 {
		t.Fatal(err, f.events)
	}
}

func TestDesktopAddUserWriterIncrementConcreteWriterMatchesRawSourceProgram(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	f.p = LinkDesktopAddUserHtmlWriterSteps(f.p)
	f.p.Writer = w.w
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != nil {
		t.Fatal(err)
	}
	want, err := RenderLinkDesktopAddUser(LinkDesktopAddUserPage{}, desktopAddUserIncrementSteps(nil))
	if err != nil || !reflect.DeepEqual(w.output, want) {
		t.Fatal(err, w.output, want)
	}
}

func TestDesktopAddUserWriterIncrementConcreteWriterPreservesPartialControl(t *testing.T) {
	f := desktopAddUserWriterIncrementNew()
	w := desktopHtmlWriterIncrementNew(t, false)
	f.p = LinkDesktopAddUserHtmlWriterSteps(f.p)
	f.p.Writer = w.w
	f.p.Editor = func(writer any) error {
		if err := f.p.write(writer, legacy.Text{0xd800, '<', '&'}); err != nil {
			return err
		}
		return f.failure
	}
	if err := RenderLinkDesktopAddUserToWriter(LinkDesktopAddUserPage{}, f.p); err != f.failure || !desktopAddUserIncrementContains(w.output, legacy.Text{0xd800, '<', '&'}) || desktopStyleIncrementCount(f.events, "save") != 0 {
		t.Fatal(err, w.output, f.events)
	}
}
