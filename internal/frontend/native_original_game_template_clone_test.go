package frontend

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"testing"
)

// Synthetic source/renderer regression only; no real ToWML, game, DB or account.
func originalGameCloneExercise(build, render func(io.Writer) error, base *template.Template) error {
	var previous []byte
	for i := 0; i < 3; i++ {
		var source bytes.Buffer
		if err := build(&source); err != nil {
			return fmt.Errorf("source attempt %d: %w", i, err)
		}
		if source.Len() == 0 {
			return fmt.Errorf("source attempt %d produced no original body", i)
		}
		if i != 0 && !bytes.Equal(source.Bytes(), previous) {
			return fmt.Errorf("original source changed between equivalent attempts")
		}
		previous = append(previous[:0], source.Bytes()...)
		if _, err := base.Clone(); err != nil {
			return fmt.Errorf("source consumed shared template: %w", err)
		}
		var page bytes.Buffer
		if err := render(&page); err != nil {
			return fmt.Errorf("final renderer attempt %d: %w", i, err)
		}
		if page.Len() == 0 {
			return fmt.Errorf("final renderer produced no document")
		}
		if _, err := base.Clone(); err != nil {
			return fmt.Errorf("final renderer consumed shared template: %w", err)
		}
	}
	return nil
}

func TestNativeGamesDirectorySourceKeepsSharedTemplateUnexecuted(t *testing.T) {
	v := nativeGamesDirectoryTestView()
	build := func(w io.Writer) error {
		return NativeGamesDirectoryConversionSource(w, v, NativeGamesDirectorySourceSlots{})
	}
	render := func(w io.Writer) error { return RenderNativeGamesDirectory(w, v) }
	if err := originalGameCloneExercise(build, render, nativeGamesDirectoryTemplate); err != nil {
		t.Fatal(err)
	}
}

func TestNativeWaBaoSourceKeepsSharedTemplateUnexecuted(t *testing.T) {
	for _, page := range []WaBaoPage{WaBaoIndex, WaBaoHistory} {
		v := waBaoFixture(page)
		build := func(w io.Writer) error {
			return NativeWaBaoConversionSource(w, v, WaBaoOriginalBodySource{})
		}
		render := func(w io.Writer) error { return RenderWaBaoPage(w, v) }
		if err := originalGameCloneExercise(build, render, waBaoTemplate); err != nil {
			t.Fatal(page, err)
		}
	}
}

func TestNativeGamesChatSourceKeepsSharedTemplateUnexecuted(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4"} {
		v := gamesChatConversationVersionFixture(version, "0")
		source := GamesChatOriginalBodySource{GameName: v.Conversation.GameName}
		build := func(w io.Writer) error { return NativeGamesChatConversationSource(w, v, source) }
		render := func(w io.Writer) error { return RenderGamesChatPage(w, v) }
		if err := originalGameCloneExercise(build, render, gamesChatTemplate); err != nil {
			t.Fatal(version, err)
		}
	}
}

func TestNativeOriginalGameSourceAndRenderConcurrentCloneIsolation(t *testing.T) {
	errors := make(chan error, 12)
	for i := 0; i < cap(errors); i++ {
		go func(kind int) {
			switch kind % 3 {
			case 0:
				v := nativeGamesDirectoryTestView()
				errors <- originalGameCloneExercise(func(w io.Writer) error {
					return NativeGamesDirectoryConversionSource(w, v, NativeGamesDirectorySourceSlots{})
				}, func(w io.Writer) error { return RenderNativeGamesDirectory(w, v) }, nativeGamesDirectoryTemplate)
			case 1:
				v := waBaoFixture(WaBaoHistory)
				errors <- originalGameCloneExercise(func(w io.Writer) error {
					return NativeWaBaoConversionSource(w, v, WaBaoOriginalBodySource{})
				}, func(w io.Writer) error { return RenderWaBaoPage(w, v) }, waBaoTemplate)
			case 2:
				v := gamesChatConversationVersionFixture("3", "0")
				source := GamesChatOriginalBodySource{GameName: v.Conversation.GameName}
				errors <- originalGameCloneExercise(func(w io.Writer) error {
					return NativeGamesChatConversationSource(w, v, source)
				}, func(w io.Writer) error { return RenderGamesChatPage(w, v) }, gamesChatTemplate)
			}
		}(i)
	}
	for i := 0; i < cap(errors); i++ {
		if err := <-errors; err != nil {
			t.Error(err)
		}
	}
}
